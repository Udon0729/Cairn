package server

import (
	"compress/gzip"
	. "github.com/Udon0729/Cairn/internal/wire"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWebDelivery(t *testing.T) {
	a := fixture(t, M{"user": "me", "origin": "https://desk"})
	id := strings.Repeat("a", 24)
	a.index = []M{{"id": id, "name": "Book"}}
	a.until = time.Now().Add(time.Minute)
	dir := a.root(id)
	Must(os.Mkdir(dir, 0700))
	save(dir+"/pdf-history.json", A{M{"key": "v1"}})
	a.covers.images = map[string][]byte{dir + "/v1.pdf": []byte("one"), dir + "/v2.pdf": []byte("two")}
	get := func(route, encoding, user, tag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://desk/papers/"+route, nil)
		r.Header.Set("Accept-Encoding", encoding)
		r.Header.Set("If-None-Match", tag)
		r.Header.Set("Tailscale-User-Login", user)
		w := httptest.NewRecorder()
		a.web().ServeHTTP(w, r)
		return w
	}
	plain := get("source.js", "gzip;q=0", "me", "")
	w := get("source.js", "br, gzip", "me", "")
	require(t, plain.Code == 200 && plain.Header().Get("Content-Encoding") == "" && w.Header().Get("Content-Encoding") == "gzip")
	unzip := func(w *httptest.ResponseRecorder) string {
		z := Take(gzip.NewReader(w.Body))
		defer z.Close()
		return string(Take(io.ReadAll(z)))
	}
	require(t, unzip(w) == plain.Body.String() && w.Header().Get("Cache-Control") == "private, no-cache")
	require(t, get("source.js", "gzip", "me", w.Header().Get("ETag")).Code == 304)
	art := get("ridge.svg", "gzip", "me", "")
	require(t, art.Code == 200 && art.Header().Get("Content-Type") == "image/svg+xml")
	require(t, strings.HasPrefix(unzip(art), "<svg") && art.Header().Get("Cache-Control") == "private, max-age=86400")
	a.index[0]["name"] = "</script><b>原稿名</b>"
	require(t, get("", "", "other", "").Code == 403)
	for file, key := range map[string]string{
		"": "papers", "library.html": "library", "research.html": "dashboard",
		"experiments.html": "info", "explore.html": "board", "projects.html": "topics",
		"projects.html?tab=reviews": "choices", "projects.html?tab=backup": "backup",
	} {
		page := get(file, "gzip", "me", "")
		require(t, page.Code == 200 && page.Header().Get("Cache-Control") == "private, no-store")
		html := page.Body.String()
		if page.Header().Get("Content-Encoding") == "gzip" {
			html = unzip(page)
		}
		_, tail, ok := strings.Cut(html, `<script type="application/json" id="first-view">`)
		if !ok {
			t.Fatalf("missing first view in %s", file)
		}
		data, _, _ := strings.Cut(tail, "</script>")
		require(t, !strings.Contains(data, "<") && Has(Parse(data), key))
		if file == "" {
			require(t, Obj(Arr(Parse(data)["papers"])[0])["name"] == a.index[0]["name"])
		}
	}
	a.index[0]["name"] = "Book"
	route := "api/" + id + "/cover.png"
	require(t, get(route, "gzip", "other", "").Code == 403)
	w = get(route, "gzip", "me", "")
	require(t, w.Body.String() == "one" && w.Header().Get("Cache-Control") == "no-store" && w.Header().Get("Content-Type") == "image/png")
	save(dir+"/pdf-history.json", A{M{"key": "v2"}, M{"key": "v1"}})
	require(t, get(route, "gzip", "me", "").Body.String() == "two")
	a.index[0]["name"] = strings.Repeat("ページ", 1200)
	w = get("api?choices", "gzip", "me", "")
	require(t, w.Header().Get("Cache-Control") == "no-store" && unzip(w) == get("api?choices", "", "me", "").Body.String())
}

func TestPDFRange(t *testing.T) {
	a := fixture(t, M{"user": "me", "origin": "https://desk"})
	id := strings.Repeat("a", 24)
	a.index = []M{{"id": id}}
	a.until = time.Now().Add(time.Minute)
	path := a.root(id)
	Must(os.Mkdir(path, 0700))
	save(path+"/pdf-history.json", A{M{"key": "v1"}})
	Store(path+"/v1.pdf", []byte("%PDF-abcdef"))
	get := func(user, name, bounds string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://desk/papers/api/"+id+"/"+name, nil)
		r.Header.Set("Tailscale-User-Login", user)
		r.Header.Set("Range", bounds)
		w := httptest.NewRecorder()
		a.web().ServeHTTP(w, r)
		return w
	}
	w := get("me", "v1.pdf", "bytes=5-7")
	require(t, w.Code == 206 && w.Body.String() == "abc" && w.Header().Get("Content-Range") == "bytes 5-7/11")
	require(t, get("other", "v1.pdf", "bytes=0-").Code == 403 && get("me", "v2.pdf", "bytes=0-").Code == 400)
	require(t, get("me", "v1.pdf", "bytes=20-").Code == 416)
}
