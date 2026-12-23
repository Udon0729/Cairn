package server

import (
	. "github.com/Udon0729/Cairn/internal/wire"
	"strings"
)

func (d db) desk(kind, project string) []M {
	return d.all("SELECT data FROM desk_items WHERE kind=? AND project=? ORDER BY rowid DESC", kind, project)
}

func (d db) entry(kind, project, id string) M {
	if id == "" {
		return nil
	}
	v := d.get("SELECT data FROM desk_items WHERE kind=? AND project=? AND id=?", kind, project, id)
	Check(v != nil, "記録が見つかりません")
	return v
}

func (d db) saveEntry(kind, project string, x, v M) M {
	id, rev := S(x, "id"), N(x["rev"])
	Check(count(x["rev"]) && (id == "") == (rev == 0))
	if id == "" {
		id = ID()
	}
	v = Merge(v, M{"id": id, "rev": rev + 1, "updated": Now()})
	raw := JSON(v)
	Check(len([]rune(raw)) < 300000)
	if rev == 0 {
		d.exec("INSERT INTO desk_items VALUES(?,?,?,?)", id, kind, project, raw)
	} else {
		fresh(d.exec("UPDATE desk_items SET data=? WHERE id=? AND kind=? AND project=? AND json_extract(data,'$.rev')=?", raw, id, kind, project, rev) == 1)
	}
	return v
}

func (d db) comment(id string, x M, t tree) M {
	old := d.entry("review", id, S(x, "id"))
	f := text(x, "file", 1024, false)
	Check(one(S(x, "state"), "open draft resolved") && (f == "" || old["file"] == f || strings.HasSuffix(f, ".tex") && Has(t.text, f)))
	resolved := x["state"] == "resolved"
	var after any
	if resolved {
		after = first(S(old, "after"), t.hash)
	}
	return d.saveEntry("review", id, x, M{
		"round":    text(x, "round", 80, true),
		"reviewer": text(x, "reviewer", 100, true),
		"comment":  text(x, "comment", 12000, true),
		"file":     f,
		"location": text(x, "location", 300, false),
		"answer":   text(x, "answer", 16000, resolved),
		"state":    x["state"],
		"before":   first(S(old, "before"), t.hash),
		"after":    after,
	})
}

func (a *app) revisionDiff(id string, x M) M {
	old := a.exp.entry("review", id, S(x, "id"))
	Check(old != nil)
	path := a.root(id)
	var b tree
	if key := S(old, "after"); key != "" {
		b = saved(path, key)
	} else {
		b = a.snapshot(id)
	}
	before := saved(path, S(old, "before"))
	patch := ""
	for _, k := range keys(Merge(before.text, b.text)) {
		if strings.HasSuffix(k, ".tex") && (old["file"] == "" || old["file"] == k) {
			patch += diff(k, S(before.text, k), S(b.text, k))
			Check(len([]rune(patch)) <= 300000)
		}
	}
	return M{"patch": patch, "from": before.hash, "to": b.hash}
}

func (a *app) topics(x M) any {
	catalog := map[string][]M{
		"papers":  a.list("choices", false),
		"refs":    a.lib.library("choices", nil, nil, "web").([]M),
		"studies": a.exp.all("SELECT data FROM studies ORDER BY rowid DESC"),
	}
	if x == nil {
		catalog["topics"] = a.exp.desk("topic", "")
		return catalog
	}
	old := a.exp.entry("topic", "", S(x, "id"))
	tasks := Arr(x["tasks"])
	Check(tasks != nil && len(tasks) <= 300 && validDate(text(x, "due", 10, false)))
	v := M{
		"title":    text(x, "title", 150, true),
		"note":     text(x, "note", 4000, false),
		"due":      S(x, "due"),
		"archived": x["archived"] == true,
		"tasks":    tasks,
	}
	for i, item := range tasks {
		r := Object(item)
		Check(validDate(text(r, "due", 10, false)))
		tasks[i] = M{"title": text(r, "title", 400, true), "due": S(r, "due"), "done": r["done"] == true, "owner": text(r, "owner", 100, false), "handoff": text(r, "handoff", 500, false)}
	}
	for k, list := range catalog {
		allowed := M{}
		for _, p := range list {
			allowed[first(S(p, "id"), S(p, "study"))] = true
		}
		ids := distinct(x[k], 1000)
		for _, id := range ids {
			Check(Has(allowed, id) || contains(old[k], id))
		}
		v[k] = ids
	}
	return a.exp.saveEntry("topic", "", x, v)
}
