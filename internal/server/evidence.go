package server

import (
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"strings"
)

type evidenceSet struct {
	runs, refs map[string]M
	byVariant  runIndex
}

// A rerun prompts review only within the same study and method.
type runIndex map[string][]string

func (idx runIndex) add(r M) string {
	study := S(r, "study") + "/"
	key, variant := study+S(r, "run"), study+S(r, "variant")
	idx[variant] = append(idx[variant], key)
	return key
}

func (idx runIndex) unseen(c M) []string {
	matches := map[string]bool{}
	for _, v := range Arr(c["runs"]) {
		r := Obj(v)
		for _, key := range idx[S(r, "study")+"/"+S(r, "variant")] {
			matches[key] = true
		}
	}
	for _, key := range Arr(c["seen"]) {
		delete(matches, Str(key))
	}
	return keys(matches)
}

func (a *app) evidenceSet(d db, project string) evidenceSet {
	e := evidenceSet{map[string]M{}, map[string]M{}, runIndex{}}
	for _, s := range d.all("SELECT data FROM studies WHERE json_extract(data,'$.project')=? ORDER BY id", project) {
		for _, r := range selected(d, S(s, "study")) {
			k := e.byVariant.add(r)
			complete := text(r, "command", 4000, false) != "" && text(r, "environment", 4000, false) != "" &&
				text(r, "datasetVersion", 500, false) != "" && !strings.HasSuffix(S(r, "code"), " (dirty)")
			e.runs[k] = Merge(Pick(s, "dataset metric unit"), Pick(r, "study run variant rev score code updated"), M{"key": k, "complete": complete})
		}
	}
	for _, p := range a.lib.items() {
		if p["archived"] != true {
			e.refs[S(p, "id")] = Pick(p, "id title key rev doi arxiv year")
		}
	}
	return e
}

func (e evidenceSet) token() string { return digest(A{e.runs, e.refs}) }

// Normalize only cited files, once per check. Keep the original bytes for editing and hashes.
func (t tree) claimLocator() func(M) int {
	files := map[string]string{}
	return func(c M) int {
		file, quote := S(c, "file"), S(c, "quote")
		if quote == "" {
			return 0
		}
		src, ok := files[file]
		if !ok {
			src = strings.ReplaceAll(S(t.text, file), "\r\n", "\n")
			files[file] = src
		}
		i := strings.Index(src, quote)
		if i < 0 || strings.Contains(src[i+1:], quote) {
			return 0
		}
		return 1 + strings.Count(src[:i], "\n")
	}
}

func (e evidenceSet) claim(d db, id string, x M, t tree) M {
	old := d.entry("claim", id, S(x, "id"))
	if x["archived"] == true {
		Check(old != nil)
		return d.saveEntry("claim", id, x, Merge(old, M{"archived": true}))
	}
	fresh(x["hash"] == t.hash && x["token"] == e.token(), "原稿・実験・文献が更新されました。再読込して根拠を確認してください")
	c := M{
		"title": text(x, "title", 400, true), "note": text(x, "note", 3000, false),
		"file": text(x, "file", 1024, false), "quote": text(x, "quote", 3000, false), "hash": t.hash,
	}
	if c["file"] != "" || c["quote"] != "" {
		Check(Match(`(?i)\.tex$`, S(c, "file")) && t.claimLocator()(c) > 0, "TeX 内で一意に見つかる引用部分を指定してください")
	}
	for k, catalog := range map[string]map[string]M{"runs": e.runs, "refs": e.refs} {
		items := A{}
		for _, key := range distinct(x[k], 100) {
			Check(catalog[key] != nil, "根拠が見つかりません")
			items = append(items, catalog[key])
		}
		c[k] = items
	}
	c["seen"] = e.byVariant.unseen(c)
	return d.saveEntry("claim", id, x, c)
}

func (e evidenceSet) check(d db, id string, t tree) ([]M, M) {
	claims := d.desk("claim", id)
	locate := t.claimLocator()
	warnings := []string{}
	n := 0
	for _, c := range claims {
		if c["archived"] == true {
			continue
		}
		n++
		issues := []string{}
		line := locate(c)
		if c["file"] == "" {
			issues = append(issues, "本文未指定")
		} else if line == 0 {
			issues = append(issues, "引用部分が変更・削除されたか複数あります")
		}
		runs, refs := Arr(c["runs"]), Arr(c["refs"])
		if len(runs)+len(refs) == 0 {
			issues = append(issues, "根拠未登録")
		}
		for _, v := range refs {
			r := Obj(v)
			if e.refs[S(r, "id")]["rev"] != r["rev"] {
				issues = append(issues, "文献を再確認 · "+S(r, "key"))
			}
		}
		for _, v := range runs {
			r := Obj(v)
			k := S(r, "key")
			if e.runs[k]["rev"] != r["rev"] {
				issues = append(issues, "実行の更新・連携解除 · "+k)
			}
		}
		for _, k := range e.byVariant.unseen(c) {
			r := e.runs[k]
			issues = append(issues, fmt.Sprint("同じ手法の新しい実行 · ", k, " · ", r["metric"], " ", r["score"], r["unit"]))
		}
		delete(c, "seen")
		c["line"], c["issues"] = line, issues
		for _, msg := range issues {
			warnings = append(warnings, fmt.Sprintf("%s · %s · %s", c["title"], c["file"], msg))
		}
	}
	status := "ok"
	if n == 0 {
		status = "skip"
	} else if len(warnings) > 0 {
		status = "warn"
	}
	return claims, group("主張と根拠", status, fmt.Sprintf("登録した主張 %d 件 · 要確認 %d 項目", n, len(warnings)), warnings)
}

func (a *app) evidence(d db, id string, t tree, x M, op string) any {
	e := a.evidenceSet(d, id)
	if op == "claim" {
		return e.claim(d, id, x, t)
	}
	claims, check := e.check(d, id, t)
	var frozen map[string]M
	if op == "freeze" {
		frozen = map[string]M{}
	}
	audit, outputs := d.scanResults(t, frozen)
	path := a.root(id)
	report := Obj(load(path+"/preflight.json", nil))
	if report["hash"] != t.hash || S(report, "version") == "" {
		report = nil
	}
	catalog := e.token()
	review := digest(A{catalog, claims, check, audit, report["key"], t.hash})
	if op == "freeze" {
		fresh(x["review"] == review, "記録が変わりました。再読込してから固定してください")
		Check(report != nil && x["confirm"] == true, "現在の原稿で投稿前チェックを実行し、内容を確認してください")
		record := M{"check": check, "audit": audit, "outputs": outputs, "preflight": report}
		return a.freeze(d, id, t, claims, frozen, record, text(x, "title", 150, true))
	}
	tex, omitted := t.filter(`(?i)\.tex$`)
	events := d.rows(`SELECT j.study,j.run,j.rev,json_extract(j.data,'$.updated') AS date,json_extract(j.data,'$.state') AS state
       FROM journal j JOIN studies s ON s.id=j.study WHERE json_extract(s.data,'$.project')=? ORDER BY j.rowid DESC LIMIT 100`, id)
	reviews := d.rows(`SELECT json_extract(data,'$.updated') AS date,json_extract(data,'$.round') AS round,json_extract(data,'$.reviewer') AS reviewer FROM desk_items WHERE kind='review' AND project=?`, id)
	return M{
		"events": events, "reviews": reviews, "versions": versions(path), "backups": history(path),
		"hash": t.hash, "files": keys(tex), "omitted": omitted,
		"runs": e.runs, "refs": e.refs, "token": catalog,
		"claims": claims, "check": check, "audit": audit, "review": review,
		"report":   Pick(report, "date key version profile"),
		"releases": d.all("SELECT json_remove(data,'$.record') data FROM desk_items WHERE kind='release' AND project=? ORDER BY rowid DESC", id),
	}
}

// Pin existing immutable source and PDF files by key and digest. Copy the
// evidence itself so later notebook or library edits cannot change the record.
func (a *app) freeze(d db, id string, t tree, claims []M, runs map[string]M, record M, label string) M {
	report := Obj(record["preflight"])
	path := a.root(id)
	version := find(versions(path), "key", S(report, "version"))
	snapshot := find(history(path), "hash", t.hash)
	Check(version["hash"] == t.hash && snapshot != nil)
	pdf := Read(path + "/" + S(version, "key") + ".pdf")
	src := Read(path + "/" + S(snapshot, "key") + ".zip")
	Check(validPDF(pdf) && source(src).hash == t.hash)
	active := []M{}
	for _, c := range claims {
		if c["archived"] == true {
			continue
		}
		active = append(active, c)
		for _, r := range Arr(c["runs"]) {
			d.verifyRun(S(Obj(r), "study"), Obj(r), runs)
		}
	}
	record["claims"], record["runs"] = active, runs
	release := M{
		"id": ID(), "title": label, "updated": Now(),
		"source": snapshot["key"], "hash": t.hash, "pdf": version["key"],
		"pdfDigest": Hash(pdf), "zipDigest": Hash(src), "report": report["key"],
		"runs": len(runs), "claims": len(active),
	}
	raw := JSON(Merge(release, M{"record": record}))
	Check(len(raw) < 32<<20, "記録が大きすぎます")
	d.exec("INSERT INTO desk_items VALUES(?,'release',?,?)", release["id"], id, raw)
	return release
}

func (a *app) releaseZip(id, key string) []byte {
	v := a.exp.entry("release", id, key)
	Check(v != nil)
	path := a.root(id)
	pdf := Read(path + "/" + S(v, "pdf") + ".pdf")
	src := Read(path + "/" + S(v, "source") + ".zip")
	Check(Hash(pdf) == v["pdfDigest"] && Hash(src) == v["zipDigest"], "固定したファイルと一致しません")
	return pack(files{"manuscript.pdf": pdf, "source.zip": src, "record.json": []byte(JSON(v))})
}
