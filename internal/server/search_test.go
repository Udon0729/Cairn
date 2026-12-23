package server

import (
	"database/sql"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"strings"
	"testing"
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
