package server

import (
	"cmp"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"net/url"
	"slices"
	"strings"
)

const catalogFields = "id key title authors year doi arxiv"

func (d db) items() []M { return d.all("SELECT data FROM items ORDER BY rowid DESC") }

func visible(p M) bool { return p["shared"] == true && p["archived"] != true }

func (d db) paper(id string, agent bool) M {
	p := d.get("SELECT data FROM items WHERE id=?", id)
	Check(p != nil && (!agent || visible(p)), "文献を利用できません")
	return p
}

func (d db) put(p M) M {
	p["rev"] = N(p["rev"]) + 1
	d.exec("INSERT INTO items VALUES(?,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data", p["id"], JSON(p))
	return p
}

func normText(s string) string { return strings.Join(strings.Fields(normalized(s)), " ") }

var nonTitle = re(`[^\pL\pN]`)
var relatedWords = re(`[\pL\d]{3,}`)

func titleID(p M) string { return nonTitle.ReplaceAllString(normalized(S(p, "title")), "") }

func metadata(x M) M {
	p := M{}
	for _, k := range strings.Fields("title authors venue year volume pages abstract doi arxiv version key type") {
		limit := map[string]int{"abstract": 30000, "authors": 20000, "title": 2000}[k]
		if limit == 0 {
			limit = 500
		}
		p[k] = text(x, k, limit, k == "title")
	}
	Check(Match(`^(?:\d{4})?$`, S(p, "year")), "出版年を確認してください")
	if s := S(p, "doi"); s != "" {
		p["doi"] = identify(s)["doi"]
		Check(S(p, "doi") != "")
	}
	if s := S(p, "arxiv"); s != "" {
		v := identify(s + S(p, "version"))
		Check(S(v, "arxiv") != "")
		p = Merge(p, v)
	} else {
		p["version"] = ""
	}
	if p["type"] == "" {
		p["type"] = "misc"
		if p["venue"] != "" {
			p["type"] = "article"
		}
	}
	Check(one(S(p, "type"), "article inproceedings book misc") && Match(`^[\w.:-]{0,100}$`, S(p, "key")))
	return p
}

func (d db) savePaper(x M, agent bool) M {
	id := S(x, "id")
	var prev M
	if id != "" {
		Check(!agent)
		prev = d.paper(id, false)
		Check(prev["rev"] == x["rev"], "文献が変更されています。開き直してください")
	}
	p := metadata(x)
	title := titleID(p)
	used, ids := M{}, M{}
	for _, o := range d.items() {
		if o["id"] == id {
			continue
		}
		used[S(o, "key")] = true
		ids[S(o, "id")] = true
		if p["doi"] != "" && p["doi"] == o["doi"] || p["arxiv"] != "" && strings.EqualFold(S(o, "arxiv"), S(p, "arxiv")) || title != "" && title == titleID(o) {
			Check(prev == nil, "同じ識別子またはタイトルの文献が既にあります")
			if agent && !visible(o) {
				return M{"duplicate": true}
			}
			return M{"duplicate": true, "id": o["id"]}
		}
	}
	if p["key"] == "" {
		family := strings.Split(strings.Split(strings.Split(S(p, "authors"), " and ")[0], ",")[0], " ")
		name := short(re(`[^a-zA-Z0-9]`).ReplaceAllString(family[len(family)-1], ""), 35)
		stem := first(name, "ref") + S(p, "year") + short(capture(`(?i)([a-z0-9]+)`, S(p, "title")), 15)
		p["key"] = stem
		for i := 2; Has(used, S(p, "key")); i++ {
			p["key"] = fmt.Sprint(stem, i)
		}
	}
	Check(!Has(used, S(p, "key")), "この引用キーは使用中です")
	state := first(S(x, "state"), "未読")
	Check(one(state, "未読 読書中 読了 引用予定"))
	links := []string{}
	if x["links"] != nil {
		links = distinct(x["links"], 100)
		for _, k := range links {
			Check(Has(ids, k))
		}
	}
	shared := agent || x["shared"] == true
	return Pick(d.put(Merge(M{"id": ID(), "summary": "", "created": wall()}, prev, p, M{
		"state":     state,
		"tags":      text(x, "tags", 500, false),
		"note":      text(x, "note", 20000, false),
		"star":      x["star"] == true,
		"shared":    shared,
		"shareText": !agent && shared && x["shareText"] == true,
		"links":     links,
	})), "id key")
}

func titleTokens(x M) M {
	m := M{}
	for _, s := range relatedWords.FindAllString(normalized(S(x, "title")+" "+S(x, "tags")), -1) {
		if !one(s, "for and from with the using based via are that") {
			m[s] = true
		}
	}
	return m
}

func related(p M, items []M, cache M) []M {
	tokens := cached(cache, "titleTokens", func() []M {
		index := make([]M, len(items))
		for i, v := range items {
			index[i] = titleTokens(v)
		}
		return index
	})
	out := []M{}
	a := titleTokens(p)
	for i, o := range items {
		if o["id"] == p["id"] || o["archived"] == true {
			continue
		}
		b := tokens[i]
		n := 0
		for k := range a {
			if Has(b, k) {
				n++
			}
		}
		if n > 0 {
			out = append(out, Merge(Pick(o, "id title"), M{"score": float64(n) / float64(len(a)+len(b)-n)}))
		}
	}
	slices.SortStableFunc(out, func(a, b M) int { return cmp.Compare(b["score"].(float64), a["score"].(float64)) })
	return out[:min(len(out), 5)]
}

func (d db) pageHits(term string) map[string]M {
	// Trigrams need at least three characters. Stop shorter literal scans at the first hit per PDF.
	query, arg := `SELECT (SELECT rowid FROM pages WHERE rowid BETWEEN first_row AND last_row
		AND instr(body,?) ORDER BY rowid LIMIT 1) FROM page_ranges`, term
	if len([]rune(term)) >= 3 {
		// Group FTS hits by their PDF before loading page text to build snippets.
		query = `SELECT min(p.rowid) FROM pages p WHERE pages MATCH ?
			GROUP BY (SELECT max(first_row) FROM page_ranges WHERE first_row<=p.rowid)`
		arg = `"` + strings.ReplaceAll(term, `"`, `""`) + `"`
	}
	hits := map[string]M{}
	for _, h := range d.rows(`SELECT id,page,substr(body,max(1,instr(body,?)-55),length(?)+130) snippet
		FROM pages WHERE rowid IN (`+query+`)`, term, term, arg) {
		hits[S(h, "id")] = Pick(h, "page snippet")
	}
	return hits
}

func (d db) catalog(cache M) []M {
	return cached(cache, "items", d.items)
}

// Keep the same order and visibility of fields as the three search surfaces.
func searchText(items []M, scope string) []string {
	fields := "title authors year venue key arxiv doi abstract tags summary"
	if scope == "web" {
		fields += " note"
	} else if scope == "lab" {
		fields = catalogFields
	}
	keys := strings.Fields(fields)
	values := make([]string, len(keys))
	index := make([]string, len(items))
	for i, p := range items {
		if scope != "web" && !visible(p) {
			continue
		}
		for j, k := range keys {
			values[j] = S(p, k)
			if scope == "lab" && k == "authors" {
				values[j] = short(values[j], 200)
			}
		}
		index[i] = normText(strings.Join(values, " "))
	}
	return index
}

func (d db) search(x M, actor string) M {
	key, scope := "query", actor
	if actor == "web" {
		key = "q"
	} else if actor != "local" {
		scope = "lab"
	}
	term := normText(text(x, key, 150, false))
	offset := integer(x, "offset", 0)
	state := S(x, "state")
	return d.read(func(tx db, cache M) any {
		items := tx.catalog(cache)
		var hits map[string]M
		var index []string
		if term != "" {
			index = cached(cache, "text-"+scope, func() []string { return searchText(items, scope) })
			if scope != "lab" {
				// Reuse recent page matches while typing and paging. Limit retained snippets.
				pages := cached(cache, "hits", func() map[string]map[string]M { return map[string]map[string]M{} })
				hits = pages[term]
				if hits == nil {
					hits = tx.pageHits(term)
					if len(hits) <= 1000 {
						if len(pages) >= 8 {
							clear(pages)
						}
						pages[term] = hits
					}
				}
			}
		}
		out := []M{}
		total := 0
		for i, p := range items {
			if scope != "web" && !visible(p) || (p["archived"] == true) != (x["archived"] == true) || state == "重要" && p["star"] != true || state != "" && state != "重要" && p["state"] != state {
				continue
			}
			var hit M
			if scope == "web" || p["shareText"] == true {
				hit = hits[S(p, "id")]
			}
			if term != "" && hit == nil && !strings.Contains(index[i], term) {
				continue
			}
			total++
			if total <= offset || len(out) >= 40 {
				continue
			}
			v := Pick(p, catalogFields)
			v["authors"] = short(S(p, "authors"), 200)
			if scope != "lab" {
				v = Merge(v, Pick(p, "tags star state pagesPDF rev"), hit)
			}
			out = append(out, v)
		}
		return M{"total": total, "items": out}
	}).(M)
}

func (tx db) indexPages(id string, pages []string, n int) {
	for i := range n {
		s := ""
		if i < len(pages) {
			s = pages[i]
		}
		tx.exec("INSERT INTO pages VALUES(?,?,?,?)", id, i+1, normText(s), s)
	}
	tx.exec("INSERT INTO page_ranges SELECT ?,max(rowid)-?+1,max(rowid) FROM pages", id, n)
}

func (d db) attach(x M, b []byte) M {
	id := S(x, "id")
	p := d.paper(id, false)
	Check(p["rev"] == x["rev"] && N(p["pagesPDF"]) == 0, "版または PDF の登録状態を確認してください")
	if b == nil {
		ax := S(p, "arxiv") + S(p, "version")
		Check(ax != "" && identify(ax)["arxiv"] == p["arxiv"])
		b = fetch("https://arxiv.org/pdf/"+ax, maxPDF)
	}
	Check(len(b) <= maxPDF && validPDF(b))
	pdf := inspect(b, true, false)
	n := N(capture(`(?m)^Pages:\s+(\d+)`, S(pdf, "info")))
	Check(n > 0 && n <= 3000, "PDF を解析できません")
	hash := Hash(b)
	d.write(func(tx db) any {
		Check(tx.paper(id, false)["rev"] == x["rev"] && tx.row("SELECT id FROM documents WHERE digest=?", hash) == nil, "この PDF は登録済みか文献が更新されています")
		tx.exec("INSERT INTO documents VALUES(?,?,?)", id, hash, b)
		tx.indexPages(id, strings.Split(S(pdf, "text"), "\f"), n)
		return tx.put(Merge(p, M{"pagesPDF": n, "indexed": strings.TrimSpace(S(pdf, "text")) != ""}))
	})
	return M{"id": id}
}

func (d db) watches() []M {
	a := d.rows("SELECT * FROM watches ORDER BY rowid DESC")
	for _, w := range a {
		w["results"] = Decode([]byte(S(w, "results")))
	}
	return a
}

func (d db) refresh(q string) {
	old := d.row("SELECT results FROM watches WHERE query=?", q)
	Check(old != nil)
	defer func() {
		if err := recover(); err != nil {
			d.exec("UPDATE watches SET checked=?,error=? WHERE query=?", wall(), "更新できませんでした", q)
			panic(err)
		}
	}()
	prev := Arr(Decode([]byte(S(old, "results"))))
	out := []M{}
	for _, p := range atom(fetch(arxivURL+"search_query="+url.QueryEscape(`all:"`+q+`"`)+"&sortBy=submittedDate&sortOrder=descending&max_results=10", 3<<20)) {
		out = append(out, Merge(Pick(p, "title arxiv published"), M{"fresh": find(prev, "arxiv", p["arxiv"]) == nil}))
	}
	d.exec("UPDATE watches SET checked=?,results=?,error=NULL WHERE query=?", wall(), JSON(out), q)
}

func (d db) poll() {
	for _, w := range d.watches() {
		if int(wall())-N(w["checked"]) > 21600000 {
			func() { defer Guard("watch"); d.refresh(S(w, "query")) }()
		}
	}
}

func (d db) library(op string, x M, b []byte, actor string) any {
	id := S(x, "id")
	agent := actor != "web"
	lab := agent && actor != "local"
	if agent {
		Check(one(op, "library-read library-search library-import") || !lab && op == "library-summary")
		id = S(x, "paper")
	}
	switch op {
	case "library-search", "search":
		return d.search(x, actor)
	case "library-read":
		p := d.paper(id, true)
		v := Pick(p, catalogFields+" abstract version summary rev pagesPDF shareText")
		v["bib"] = bib(p)
		if lab {
			Check(x["page"] == "0")
			return Pick(v, catalogFields+" bib")
		}
		page := integer(x, "page", 0)
		if page > 0 {
			Check(p["shareText"] == true && page <= N(p["pagesPDF"]))
			v["text"] = d.row(`SELECT original FROM pages
				WHERE rowid=(SELECT first_row FROM page_ranges WHERE id=?)+?-1
				AND id=? AND page=?`, id, page, id, page)["original"]
		}
		return v
	case "library-import", "save":
		if agent {
			x = lookup(S(x, "identifier"))
		}
		return d.write(func(tx db) any { return tx.savePaper(x, agent) })
	case "lookup":
		return lookup(S(x, "input"))
	case "inspect":
		Check(validPDF(b))
		p := inspect(b, true, false)
		info := S(p, "info")
		Check(info != "")
		page, _, _ := strings.Cut(S(p, "text"), "\f")
		return M{
			"title":      strings.TrimSpace(capture(`(?m)^Title:[ \t]*(.+)$`, info)),
			"authors":    strings.TrimSpace(capture(`(?m)^Author:[ \t]*(.+)$`, info)),
			"suggestion": first(capture(`(?i)arXiv:\s*(\d{4}\.\d{4,5}(?:v\d+)?)`, page), strings.TrimRight(capture(`(?i)(10\.\d{4,9}/[-._;()/:A-Z0-9]+)`, page), ".,")),
		}
	case "detail":
		return d.read(func(tx db, cache M) any {
			p := tx.paper(id, false)
			return Merge(p, M{"bib": bib(p), "related": related(p, tx.catalog(cache), cache)})
		})
	case "choices":
		return d.read(func(tx db, cache M) any {
			return cached(cache, "choices", func() []M {
				out := []M{}
				for _, p := range tx.catalog(cache) {
					if p["archived"] != true {
						out = append(out, Pick(p, "id title key"))
					}
				}
				return out
			})
		})
	case "export.bib":
		bibtex := []string{}
		for _, p := range d.items() {
			if p["archived"] != true {
				bibtex = append(bibtex, bib(p))
			}
		}
		return []byte(strings.Join(bibtex, "\n\n") + "\n")
	case "attach":
		return d.attach(x, b)
	case "archive", "remove", "library-summary":
		return d.write(func(tx db) any {
			p := tx.paper(id, agent)
			if agent {
				Check(fmt.Sprint(p["rev"]) == x["revision"])
				p["summary"] = text(x, "summary", 12000, true)
				tx.put(p)
				return M{"saved": true}
			}
			Check(p["rev"] == x["rev"])
			if op == "archive" {
				p["archived"] = p["archived"] != true
				return tx.put(p)
			}
			Check(p["archived"] == true)
			for _, t := range strings.Fields("items documents pages page_ranges") {
				tx.exec("DELETE FROM "+t+" WHERE id=?", id)
			}
			for _, o := range tx.items() {
				if links := Arr(o["links"]); contains(links, id) {
					o["links"] = slices.DeleteFunc(links, func(v any) bool { return v == id })
					tx.put(o)
				}
			}
			return M{"removed": true}
		})
	case "watches":
		return d.watches()
	case "watch":
		q := text(x, "query", 100, true)
		Check(!Match(`["\x00-\x1f]`, q))
		if x["remove"] == true {
			d.exec("DELETE FROM watches WHERE query=?", q)
		} else {
			d.write(func(tx db) any {
				Check(len(tx.watches()) < 12 || tx.row("SELECT 1 FROM watches WHERE query=?", q) != nil)
				return tx.exec("INSERT OR IGNORE INTO watches VALUES (?,0,'[]',NULL)", q)
			})
			d.refresh(q)
		}
		return d.watches()
	}
	Fail(400, "Invalid library action")
	return nil
}
