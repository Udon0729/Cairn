package main

import (
	"database/sql"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func seedPages(d db, papers, pages int) {
	body := strings.Repeat("A common finding in this study. 日本語の研究結果を比較します。 ", 40)
	d.write(func(tx db) any {
		for i := range papers {
			id := fmt.Sprintf("paper-%03d", i)
			tx.exec("INSERT INTO documents VALUES(?,?,?)", id, id, []byte("%PDF-fixture"))
			tx.put(M{"id": id, "title": fmt.Sprint("Paper ", i), "pagesPDF": pages, "state": "未読", "shared": true, "shareText": true})
			texts := make([]string, pages)
			for page := 1; page <= pages; page++ {
				text := body
				if page == pages {
					text += " 最終頁 needle"
				}
				texts[page-1] = text
			}
			tx.indexPages(id, texts, pages)
		}
		return nil
	})
}

func BenchmarkLongPDFSearch(b *testing.B) {
	for _, size := range []struct{ papers, pages int }{{1, 30}, {1, 100}, {40, 60}} {
		b.Run(fmt.Sprintf("%dx%d", size.papers, size.pages), func(b *testing.B) {
			d := openDB(b.TempDir(), "library")
			defer d.query.(*sql.DB).Close()
			seedPages(d, size.papers, size.pages)
			for _, q := range []string{"common", "研究", "needle", "なし"} {
				b.Run(q, func(b *testing.B) {
					for b.Loop() {
						d.search(M{"q": q}, "web")
					}
				})
			}
		})
	}
}

func BenchmarkLongTeXClaims(b *testing.B) {
	d := openDB(b.TempDir(), "experiments")
	defer d.query.(*sql.DB).Close()
	var src strings.Builder
	d.write(func(tx db) any {
		for i := range 100 {
			line := fmt.Sprintf("Result %03d", i)
			src.WriteString(strings.Repeat("同じ段落のサンプルです。 Some TeX text.\r\n", 60) + line + "\r\n")
			tx.saveEntry("claim", "p", M{"rev": 0}, M{"title": line, "quote": line, "file": "main.tex"})
		}
		return nil
	})
	tree := makeTree(files{"main.tex": []byte(src.String())})
	for b.Loop() {
		evidenceSet{}.check(d, "p", tree)
	}
}

func TestLongPDFSearch(t *testing.T) {
	d := fixture(t, nil).lib
	seedPages(d, 42, 30)
	check := func() {
		for q, want := range map[string]int{"研究": 1, "究": 1, "common": 1, "ＣＯＭＭＯＮ": 1, "最終頁": 30, "終頁": 30, "needle": 30} {
			hits := d.search(M{"q": q, "offset": 40}, "web")
			items := hits["items"].([]M)
			require(t, hits["total"] == 42 && len(items) == 2 && items[0]["id"] == "paper-001")
			for _, item := range items {
				require(t, N(item["page"]) == want && strings.Contains(S(item, "snippet"), normText(q)))
			}
		}
		x := M{"page": "30", "paper": "paper-012"}
		require(t, strings.Contains(S(Obj(d.library("library-read", x, nil, "local")), "text"), "最終頁"))
		require(t, d.search(M{"q": "なし"}, "web")["total"] == 0)
		require(t, d.search(M{"query": "needle"}, "lab-b")["total"] == 0)
	}
	check()
	// Simulate an existing library created before the page range index.
	d.exec("DROP TABLE page_ranges")
	for range 2 {
		d.exec(string(Take(schemas.ReadFile("schema/library.sql"))))
		check()
	}
	id := "paper-012"
	archived := Obj(d.library("archive", d.paper(id, false), nil, "web"))
	require(t, d.search(M{"q": "研究"}, "web")["total"] == 41)
	require(t, d.search(M{"q": "終頁", "archived": true}, "web")["total"] == 1)
	d.library("remove", wire(archived), nil, "web")
	require(t, d.row("SELECT id FROM page_ranges WHERE id=?", id) == nil)
	require(t, len(d.pageHits("needle")) == 41 && len(d.pageHits("研究")) == 41)
}

func TestClaimLines(t *testing.T) {
	tree := makeTree(files{"a.tex": []byte("first\r\n本文\r\nlast\r\n本文"), "b.tex": []byte("本文")})
	locate := tree.claimLocator()
	for _, x := range []struct {
		file, quote string
		line        int
	}{
		{"a.tex", "本文\nlast", 2}, {"a.tex", "本文", 0}, {"b.tex", "本文", 1}, {"missing.tex", "本文", 0}, {"a.tex", "last", 3},
	} {
		require(t, locate(M{"file": x.file, "quote": x.quote}) == x.line)
	}
	require(t, strings.Contains(S(tree.text, "a.tex"), "\r\n"))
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
