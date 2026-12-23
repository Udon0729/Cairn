package server

import (
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

func body(r *http.Request, n int64) []byte {
	b := Take(io.ReadAll(io.LimitReader(r.Body, n+1)))
	Check(int64(len(b)) <= n, "サイズ上限を超えています")
	return b
}

func payload(r *http.Request, n int64) M { return Object(Decode(body(r, n))) }

func send(w http.ResponseWriter, v any) {
	if v == nil {
		return
	}
	if b, ok := v.([]byte); ok {
		w.Write(b)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	fmt.Fprint(w, JSON(v))
}

func protect(w http.ResponseWriter) {
	if err := recover(); err != nil {
		f, ok := err.(Fault)
		if !ok {
			log.Printf("Cairn request failed (%T)", err)
			f = Fault{Status: 502, Message: "処理に失敗しました。Overleaf の状態を確認してください"}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(f.Status)
		send(w, M{"error": f.Message})
	}
}

func (a *app) agent(actor string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer protect(w)
		Check(actor == "local" || slices.Contains(a.labs, actor), "Unknown lab host")
		if r.Method == "GET" && r.URL.Path == "/experiment-feed" {
			a.feed.watch(w, r, actor)
			return
		}
		Check(r.Method == "POST")
		x := payload(r, 1<<20)
		op := S(x, "op")
		delete(x, "op")
		switch op {
		case "explore":
			send(w, a.explore(Parse(S(x, "json")), actor))
		case "experiment-ack":
			a.feed.ack(actor, S(x, "retire"), S(x, "ticket"))
			send(w, M{"ok": true})
		case "experiment":
			action, raw := S(x, "action"), S(x, "json")
			Check(len(raw) <= 32768 || action == "sync" && len(raw) <= 480<<10, "Experiment input too large")
			send(w, a.experimentRequest(w, r, action, Parse(raw), actor))
		default:
			if strings.HasPrefix(op, "library-") {
				send(w, a.lib.library(op, x, nil, actor))
				return
			}
			Check(actor == "local", "Lab access denied")
			switch op {
			case "list":
				send(w, a.list("agent", false))
			case "profile-suggest":
				send(w, a.profiles.profile(M{"op": "suggest", "json": x["json"]}, ""))
			default:
				Check(one(op, "agent-read agent-propose agent-cite agent-result-propose agent-result-audit"))
				id := S(x, "id")
				delete(x, "id")
				send(w, a.action(id, op, x))
			}
		}
	})
}

func (a *app) allowed(r *http.Request, host string) bool {
	h := r.Header
	origin := S(a.config, "origin")
	user := S(a.config, "user")
	if user == "" || len(h.Values("Tailscale-User-Login")) != 1 || h.Get("Tailscale-User-Login") != user || r.Host != "localhost" && r.Host != host {
		return false
	}
	if len(h.Values("Origin")) > 1 || h.Get("Origin") != "" && h.Get("Origin") != origin {
		return false
	}
	if h.Get("Upgrade") != "" && h.Get("Origin") != origin {
		return false
	}
	if r.Method != "GET" && r.Method != "HEAD" && h.Get("Origin") != origin && h.Get("Sec-Fetch-Site") != "same-origin" {
		return false
	}
	return !one(h.Get("Sec-Fetch-Site"), "cross-site same-site") || ((r.RequestURI == "/" || r.RequestURI == "/papers/" || r.RequestURI == "/cairn/") && h.Get("Sec-Fetch-Mode") == "navigate")
}

var changesUsersPath = re(`^/project/([a-f0-9]{24})/changes/users$`)

func (a *app) web() http.Handler {
	host := Take(url.Parse(S(a.config, "origin"))).Host
	proxy := httputil.NewSingleHostReverseProxy(Take(url.Parse(target)))
	proxy.ModifyResponse = func(res *http.Response) error {
		res.Header.Del("Set-Cookie")
		if res.Header.Get("Location") == "/login" {
			a.ce.expire()
		}
		return nil
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer protect(w)
		if !a.allowed(r, host) {
			http.Error(w, "Private workspace", 403)
			return
		}
		p := r.URL.Path
		if p == "/" || p == "/papers" || p == "/cairn" || p == "/cairn/" || p == "/project" && r.URL.RawQuery == "" && r.Header.Get("Sec-Fetch-Mode") == "navigate" {
			http.Redirect(w, r, "/papers/", 302)
			return
		}
		if file, ok := strings.CutPrefix(p, "/papers/"); ok {
			sendWeb(w, r, a.desk(w, r, file))
			return
		}
		// CE 6.3.4 requests extra Track Changes authors even without the
		// module. The editor adds the owner and members from the project model.
		if r.Method == http.MethodGet && r.URL.RawQuery == "" && r.Header.Get("Upgrade") == "" {
			if match := changesUsersPath.FindStringSubmatch(r.URL.EscapedPath()); match != nil {
				w.Header().Set("Cache-Control", "no-store")
				if a.ownedProject(match[1], false) == nil {
					http.NotFound(w, r)
					return
				}
				send(w, A{})
				return
			}
		}
		if Match(`(?i)^/(login|logout|register|admin|user/password)(/|$)`, path.Clean(p)) {
			http.Error(w, "Managed account", 403)
			return
		}
		r.Host = host
		for _, k := range []string{"Tailscale-User-Login", "Tailscale-User-Name", "Tailscale-User-Profile-Pic", "Authorization"} {
			r.Header.Del(k)
		}
		cookie, _ := a.ce.auth()
		r.Header.Set("Cookie", cookie)
		r.Header.Set("X-Forwarded-Proto", "https")
		proxy.ServeHTTP(w, r)
	})
}

var assetRE = re(`^(?:index\.html|app\.js|theme\.js|style\.css|manifest\.webmanifest|sw\.js|mark\.svg|ridge\.svg|icon\.png|(?:versions|git|sync|references|library|profiles|experiments|research|projects|explore)\.(?:html|css|js)|source\.js|criteria\.js|alpha\.js|bibtex\.js|pixels\.js|icons/[\w-]+\.svg|pdfjs/(?:legacy/build/pdf(?:\.worker)?\.min\.mjs|cmaps/[\w-]+\.bcmap|standard_fonts/[\w-]+\.(?:pfb|ttf)|wasm/(?:jbig2|openjpeg)_nowasm_fallback\.js))$`)

func mutation(r *http.Request) { Check(r.Method == "POST" && r.Header.Get("X-Papers") == "1") }

func (a *app) desk(w http.ResponseWriter, r *http.Request, file string) any {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
	if file == "" {
		file = "index.html"
	}
	if assetRE.MatchString(file) {
		filename := "public/" + file
		if strings.HasPrefix(file, "icons/") {
			filename = ".local/assets/lucide-static/" + file
		}
		if k, ok := strings.CutPrefix(file, "pdfjs/"); ok {
			filename = ".local/assets/pdfjs-dist/" + k
		}
		mime := map[string]string{
			".html":        "text/html; charset=utf-8",
			".css":         "text/css",
			".js":          "text/javascript",
			".mjs":         "text/javascript",
			".svg":         "image/svg+xml",
			".png":         "image/png",
			".webmanifest": "application/manifest+json",
		}
		h.Set("Content-Type", first(mime[path.Ext(file)], "application/octet-stream"))
		if strings.HasSuffix(file, ".html") {
			a.servePage(w, r, file, filename)
			return nil
		}
		serveAsset(w, r, file, filename)
		return nil
	}
	q := r.URL.Query()
	read := r.Method == "GET" || r.Method == "HEAD"
	if !read {
		mutation(r)
	}
	switch file {
	case "api":
		Check(read)
		if q.Has("choices") {
			return a.list("choices", false)
		}
		return a.list("web", q.Has("refresh"))
	case "api/new":
		mutation(r)
		return a.add(q.Get("name"), q.Get("kind"), body(r, 32<<20), "", true)
	case "api/experiment-feed":
		Check(read)
		a.feed.watch(w, r, "web")
		return nil
	case "api/backup":
		if read {
			return a.backupStatus()
		}
		op := S(payload(r, 1024), "op")
		Check(one(op, "save download"))
		return a.backup(w, r, op == "save")
	case "api/explore":
		mutation(r)
		return a.explore(payload(r, 1<<20), "web")
	case "api/topics":
		if read {
			return a.topics(nil)
		}
		return a.topics(payload(r, 1<<20))
	case "api/research":
		mutation(r)
		return a.research(payload(r, 16384))
	case "api/experiments":
		mutation(r)
		x := payload(r, 65536)
		op := S(x, "op")
		delete(x, "op")
		return a.experimentRequest(w, r, op, x, "web")
	case "api/profiles":
		if read {
			return a.profiles.profile(M{"op": "list"}, "")
		}
		x := payload(r, 1<<20)
		Check(x["op"] != "suggest")
		return a.profiles.write(func(d db) any { return d.profile(x, S(a.config, "user")) })
	}
	if op, ok := strings.CutPrefix(file, "api/library/"); ok {
		if read {
			if op == "export.bib" {
				h.Set("Content-Type", "application/x-bibtex; charset=utf-8")
				h.Set("Content-Disposition", `attachment; filename="papers.bib"`)
				return a.lib.library(op, nil, nil, "web")
			}
			Check(Match(`^[a-f0-9-]{36}\.pdf$`, op))
			row := a.lib.row("SELECT pdf FROM documents WHERE id=?", strings.TrimSuffix(op, ".pdf"))
			Check(row != nil)
			h.Set("Content-Type", "application/pdf")
			h.Set("Content-Disposition", `inline; filename="paper.pdf"`)
			return row["pdf"]
		}
		if one(op, "attach inspect") && r.Header.Get("Content-Type") == "application/pdf" {
			return a.lib.library(op, M{"id": q.Get("id"), "rev": float64(N(q.Get("rev")))}, body(r, maxPDF), "web")
		}
		Check(!strings.HasPrefix(op, "library-"))
		return a.lib.library(op, payload(r, 1<<20), nil, "web")
	}
	m := re(`^api/([a-f0-9]{24})/([a-z0-9.-]+)$`).FindStringSubmatch(file)
	if m == nil {
		Fail(404, "Not found")
	}
	id, op := m[1], m[2]
	if read {
		if strings.HasSuffix(op, ".pdf") {
			h.Set("Content-Type", "application/pdf")
		} else if strings.HasSuffix(op, ".zip") {
			h.Set("Content-Type", "application/zip")
		}
		if pm := re(`^git-([a-f0-9]{64})-((?:local|remote)-(?:before|after))\.pdf$`).FindStringSubmatch(op); pm != nil {
			p := Obj(a.git.link(id)["plan"])
			Check(current(p) && p["key"] == pm[1] && Has(Obj(p["pdfs"]), pm[2]))
			return a.git.blob(S(Obj(p["pdfs"]), pm[2]))
		}
		return a.download(w, r, id, op)
	}
	if op == "git" {
		return a.gitAction(id, payload(r, 4<<20), remote)
	}
	if op == "cloud-check" {
		a.project(id, false)
		return checkCloud(S(payload(r, 1024), "cloud"))
	}
	Check(one(op, "evidence claim freeze package-options package comment revision-diff meta sync editor references bibliography result-propose result-audit snapshot restore compile accept dismiss preview preflight"))
	x := payload(r, 1<<20)
	v := a.action(id, op, x)
	if op == "package" {
		h.Set("Content-Type", "application/zip")
		h.Set("Content-Disposition", `attachment; filename="papers-`+S(x, "kind")+`.zip"`)
	}
	return v
}

func (a *app) serve() {
	dir := Runtime() + "/papers"
	Must(os.MkdirAll(dir, 0700))
	info := Take(os.Lstat(dir))
	Check(info.IsDir() && info.Mode().Perm()&0077 == 0)
	a.configureLabs(readLabHosts(".local/lab-hosts"))
	sockets := append([]string{"web", "agent"}, a.labs...)
	errors := make(chan error, len(sockets))
	for _, name := range sockets {
		sock := dir + "/" + name + ".sock"
		if st, e := os.Lstat(sock); e == nil {
			Check(st.Mode()&os.ModeSocket != 0)
			Must(os.Remove(sock))
		}
		ln := Take(net.Listen("unix", sock))
		var h http.Handler
		switch name {
		case "web":
			h = a.web()
		case "agent":
			h = a.agent("local")
		default:
			h = a.agent(name)
		}
		srv := &http.Server{Handler: h, ReadHeaderTimeout: 15 * time.Second, IdleTimeout: 90 * time.Second}
		go func() { errors <- srv.Serve(ln) }()
	}
	each(time.Hour, time.Minute, "backup", a.daily)
	each(15*time.Second, 15*time.Second, "push", a.flush)
	each(15*time.Minute, 15*time.Second, "library", a.lib.poll)
	each(30*time.Minute, 2*time.Second, "snapshot", func() { a.backupAll(false); a.flush() })
	log.Print("Cairn ready")
	Must(<-errors)
}
