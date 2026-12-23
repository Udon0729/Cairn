package main

import (
	"compress/gzip"
	"database/sql"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func seedWorkspace(a *app) {
	a.until = time.Now().Add(time.Hour)
	a.lib.write(func(d db) any {
		for i := range 2000 {
			d.put(M{"id": fmt.Sprintf("paper-%d", i), "key": fmt.Sprint("demo", i), "title": fmt.Sprint("時系列の同期実験 Signal ", i), "authors": "Y. Example and A. Example", "year": "2026", "note": strings.Repeat("local note ", 25), "abstract": strings.Repeat("Timing error, ablation results and analysis. 学習データ ", 12), "tags": "index", "state": "未読", "shared": i%2 == 0})
		}
		return nil
	})
	a.exp.write(func(d db) any {
		for i := range 250 {
			id := fmt.Sprint("study-", i)
			d.exec("INSERT INTO studies VALUES(?,?)", id, JSON(M{"study": id, "rev": 1, "metric": "WER", "question": "字幕の実験 " + id, "dataset": "test", "unit": "%", "project": ""}))
			for j := range 20 {
				run := fmt.Sprint("run-", j)
				d.exec("INSERT INTO latest VALUES(?,?,?)", id, run, JSON(M{"study": id, "run": run, "rev": 1, "state": "completed", "score": j, "host": "test", "variant": "method", "summary": strings.Repeat("実行結果と分析 ", 8), "config": strings.Repeat("parameter=1 ", 24), "updated": "2026-01-01T00:00:00Z"}))
			}
		}
		for i := range 1200 {
			kind := "method"
			if i%3 == 0 {
				kind = "question"
			}
			d.exec("INSERT INTO desk_items VALUES(?,?,?,?)", fmt.Sprint("id-", i), "concept", "", JSON(M{"kind": kind, "id": fmt.Sprint("id-", i), "rev": 1, "title": fmt.Sprint("Timing 解析 ", i), "value": "同期を検証する", "need": "誤差を計測する", "origin": "音声データ", "input": "発話", "limits": "欠損", "tags": A{"同期", fmt.Sprint("tag-", i%20)}, "capability": "遅れの補正", "shared": true}))
		}
		return nil
	})
}

func BenchmarkWorkspace(b *testing.B) {
	a := newApp(b.TempDir(), nil)
	defer func() {
		for _, d := range []db{a.exp, a.lib, a.profiles, a.git} {
			d.query.(*sql.DB).Close()
		}
	}()
	seedWorkspace(a)
	for _, op := range []string{"catalog", "search", "dashboard", "studies", "board", "brief"} {
		b.Run(op, func(b *testing.B) {
			i := 0
			for b.Loop() {
				i++
				switch op {
				case "catalog":
					a.lib.search(nil, "web")
				case "search":
					a.lib.search(M{"q": fmt.Sprint("signal ", i%100)}, "web")
				case "dashboard":
					a.dashboard(M{"q": fmt.Sprint("study-", i%100)})
				case "studies":
					a.experiment(a.exp, "studies", nil, "web")
				case "board":
					a.explore(M{"op": "board"}, "web")
				case "brief":
					a.explore(M{"op": "brief", "seed": fmt.Sprint("id-", i%1200)}, "web")
				}
			}
		})
	}
}

func TestSearchSnapshot(t *testing.T) {
	a := fixture(t, nil)
	d := a.lib
	seedPages(d, 1, 2)
	p := d.paper("paper-000", false)
	p["note"] = "private"
	p["shareText"] = false
	d.put(p)
	check := func(actor, q string, n int) {
		t.Helper()
		if got := d.search(M{"q": q, "query": q}, actor)["total"]; got != n {
			t.Fatalf("%s search %q returned %v, want %d", actor, q, got, n)
		}
	}
	check("web", "private", 1)
	check("web", "needle", 1)
	check("local", "private", 0)
	check("local", "needle", 0)
	p["shareText"] = true
	d.put(p)
	check("local", "needle", 1)
	check("lab-a", "needle", 0)
	check("lab-a", "Paper", 1)
	other := openDB(a.dir, "library")
	defer other.query.(*sql.DB).Close()
	p["shared"] = false
	p["note"] = "changed"
	other.put(p)
	check("local", "needle", 0)
	check("lab-a", "Paper", 0)
	check("web", "private", 0)
	check("web", "changed", 1)
	rejects(t, func() {
		d.write(func(tx db) any {
			p["note"] = "rollback"
			tx.put(p)
			require(t, tx.search(M{"q": "rollback"}, "web")["total"] == 1)
			Fail(400, "abort")
			return nil
		})
	})
	check("web", "rollback", 0)
	check("web", "changed", 1)
}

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

func TestBriefSnapshot(t *testing.T) {
	a := fixture(t, nil)
	x := seedExploration(a)
	board := Obj(a.explore(M{"op": "board"}, "web"))
	brief := M{"op": "brief", "seed": x["seed"], "revision": board["revision"]}
	compact := Obj(a.explore(brief, "web"))
	require(t, compact["token"] != nil && !Has(compact, "matches"))
	require(t, Has(Obj(a.explore(brief, "local")), "matches"))
	full := Obj(a.explore(M{"op": "brief", "seed": x["seed"]}, "web"))
	require(t, compact["token"] == full["token"])
	a.explore(wire(M{"op": "access", "id": x["question"], "rev": 1, "archived": true}), "web")
	rejects(t, func() { a.explore(brief, "web") })
}
