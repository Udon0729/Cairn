package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

func acceptsGzip(r *http.Request) bool {
	for part := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
		name, param, has := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			if !has {
				return true
			}
			weight, _ := strconv.ParseFloat(strings.TrimPrefix(strings.TrimSpace(param), "q="), 64)
			return weight > 0 && weight <= 1
		}
	}
	return false
}

var compressors = sync.Pool{New: func() any { return Take(gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)) }}

func compress(w io.Writer, data string) {
	z := compressors.Get().(*gzip.Writer)
	z.Reset(w)
	io.WriteString(z, data)
	z.Close()
	z.Reset(io.Discard)
	compressors.Put(z)
}

func sendWeb(w http.ResponseWriter, r *http.Request, v any) {
	if _, binary := v.([]byte); binary || v == nil {
		send(w, v)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	sendText(w, r, JSON(v))
}

func sendText(w http.ResponseWriter, r *http.Request, data string) {
	h := w.Header()
	if len(data) < 4096 || !acceptsGzip(r) {
		io.WriteString(w, data)
		return
	}
	h.Add("Vary", "Accept-Encoding")
	h.Set("Content-Encoding", "gzip")
	compress(w, data)
}

// Include only the first read of each workspace. A failed read leaves the normal
// API path available so the page can still show its controls and error message.
func (a *app) firstView(file string, r *http.Request) M {
	defer Guard("workspace first view")
	q := r.URL.Query()
	switch file {
	case "index.html":
		return M{"papers": a.list("web", false)}
	case "library.html":
		return M{"library": a.lib.search(nil, "web")}
	case "explore.html":
		return M{"board": a.readExploration("web", "board", "", "")}
	case "research.html":
		if !q.Has("event") {
			return M{"dashboard": a.research(M{"op": "dashboard"}), "choices": a.list("choices", false)}
		}
	case "experiments.html":
		view := M{"choices": a.list("choices", false)}
		a.experimentMu.Lock()
		defer a.experimentMu.Unlock()
		info := a.experiment(a.exp, "studies", nil, "web").(M)
		view["info"] = info
		for _, s := range info["studies"].([]M) {
			if project := q.Get("project"); project != "" && S(s, "project") != project {
				continue
			}
			if study := q.Get("study"); study != "" && study != S(s, "study") {
				continue
			}
			view["runs"] = a.experiment(a.exp, "runs", M{"study": s["study"]}, "web")
			break
		}
		return view
	case "projects.html":
		switch q.Get("tab") {
		case "backup":
			return M{"backup": a.backupStatus()}
		case "reviews", "submit", "evidence":
			return M{"choices": a.list("choices", false)}
		default:
			return M{"topics": a.topics(nil)}
		}
	}
	return nil
}

func (a *app) servePage(w http.ResponseWriter, r *http.Request, file, filename string) {
	page := string(Take(os.ReadFile(filename)))
	if r.Method == http.MethodGet {
		if data := a.firstView(file, r); data != nil {
			// json.Marshal escapes '<' in user text, including closing script tags.
			seed := `<script type="application/json" id="first-view">` + string(Take(json.Marshal(data))) + `</script>`
			page = strings.Replace(page, "</body>", seed+"</body>", 1)
		}
	}
	// Personalized HTML must never enter the static asset cache.
	w.Header().Set("Cache-Control", "private, no-store")
	sendText(w, r, page)
}

// Only paths on the static asset allowlist can populate this map.
var packed sync.Map

type asset struct {
	modified time.Time
	size     int64
	data     []byte
}

func serveAsset(w http.ResponseWriter, r *http.Request, file, filename string) {
	h := w.Header()
	h.Set("Cache-Control", "private, no-cache")
	if file == "ridge.svg" || file == "theme.js" || strings.HasPrefix(file, "icons/") || strings.HasPrefix(file, "pdfjs/") {
		h.Set("Cache-Control", "private, max-age=86400")
	}
	h.Add("Vary", "Accept-Encoding")
	info, err := os.Stat(filename)
	if err != nil || info.Size() < 1024 || !acceptsGzip(r) || r.Header.Get("Range") != "" {
		http.ServeFile(w, r, filename)
		return
	}
	value, _ := packed.Load(filename)
	a, _ := value.(asset)
	if a.size != info.Size() || !a.modified.Equal(info.ModTime()) {
		raw := Take(os.ReadFile(filename))
		var buf bytes.Buffer
		compress(&buf, string(raw))
		a = asset{info.ModTime(), info.Size(), buf.Bytes()}
		packed.Store(filename, a)
	}
	h.Set("Content-Encoding", "gzip")
	h.Set("ETag", fmt.Sprintf(`"%x-%x-gzip"`, a.modified.UnixNano(), a.size))
	h.Set("Content-Length", strconv.Itoa(len(a.data)))
	http.ServeContent(w, r, file, a.modified, bytes.NewReader(a.data))
}

// Keep only a bounded set of derived first pages in server memory. A PDF
// version has its own immutable path. Authorization runs before every hit.
type coverCache struct {
	mu     sync.Mutex
	images map[string][]byte
}

var rendering = make(chan struct{}, 2)

func (c *coverCache) image(r *http.Request, path string) []byte {
	c.mu.Lock()
	hit := c.images[path]
	c.mu.Unlock()
	if hit != nil {
		return hit
	}
	select {
	case rendering <- struct{}{}:
		defer func() { <-rendering }()
	case <-r.Context().Done():
		return nil
	}
	data := []byte(container(Read(path), "pdftoppm -f 1 -l 1 -scale-to 400 -singlefile -png -"))
	Check(bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) && len(data) < 1<<20)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.images == nil {
		c.images = map[string][]byte{}
	}
	if len(c.images) >= 64 {
		for key := range c.images {
			delete(c.images, key)
			break
		}
	}
	c.images[path] = data
	return data
}
