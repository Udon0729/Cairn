package server

import (
	"bytes"
	. "github.com/Udon0729/Cairn/internal/wire"
	"net/http"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"
)

func (a *app) projects(refresh bool) []M {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	if refresh || time.Now().After(a.until) {
		ps := a.ce.projects()
		for _, p := range ps {
			Must(os.MkdirAll(a.root(S(p, "id")), 0700))
		}
		a.index = ps
		a.until = time.Now().Add(5 * time.Second)
	}
	return a.index
}

func (a *app) ownedProject(id string, refresh bool) M {
	checkID(id)
	for _, p := range a.projects(refresh) {
		if p["id"] == id {
			return p
		}
	}
	return nil
}

func (a *app) project(id string, refresh bool) M {
	p := a.ownedProject(id, refresh)
	Check(p != nil, "プロジェクトが見つかりません")
	return p
}

func (a *app) root(id string) string { checkID(id); return a.dir + "/" + id }

func (a *app) notify(msg string) {
	defer Guard("ntfy")
	topic := S(a.config, "topic")
	if !Match("^[A-Za-z0-9_-]{16,64}$", topic) {
		return
	}
	req := Take(http.NewRequest("POST", "http://127.0.0.1:2586/"+topic, strings.NewReader("Cairn · "+msg)))
	req.Header.Set("Click", S(a.config, "origin")+"/papers/")
	c := http.Client{Timeout: 3 * time.Second, CheckRedirect: noRedirect}
	Take(c.Do(req)).Body.Close()
}

func meta(path string) M {
	return Merge(M{
		"revision": 0,
		"phase":    "執筆中",
		"due":      "",
		"tags":     "",
		"note":     "",
		"star":     false,
		"cloud":    "",
		"agent":    false,
	}, Obj(load(path+"/meta.json", nil)))
}

func build(path string) M {
	b := Obj(load(path+"/build.json", nil))
	if b != nil && !Has(b, "diagnostics") {
		warnings := []string{}
		for _, s := range Arr(b["warnings"]) {
			warnings = append(warnings, Str(s))
		}
		return Merge(b, diagnostics(strings.Join(warnings, "\n"), b["ok"] == true))
	}
	return b
}

func history(path string) A { return Arr(load(path+"/history.json", A{})) }

func proposal(path string) M { return Obj(load(path+"/proposal.json", nil)) }

func (a *app) settings(id string) M {
	v := meta(a.root(id))
	link := S(a.git.row("SELECT cloud FROM links WHERE id=?", id), "cloud")
	v["gitLinked"] = link != ""
	if link != "" {
		v["cloud"] = link
	}
	return v
}

func (a *app) list(mode string, refresh bool) []M {
	out := []M{}
	for _, p := range a.projects(refresh) {
		id := S(p, "id")
		path := a.root(id)
		v := a.settings(id)
		switch mode {
		case "agent":
			if v["agent"] == true {
				out = append(out, Pick(p, "id name"))
			}
		case "choices":
			out = append(out, Merge(Pick(p, "id name"), Pick(v, "phase due")))
		default:
			_, busy := a.locks.Load(id)
			out = append(out, Merge(p, v, M{"backups": history(path), "build": build(path), "proposal": proposal(path)["summary"], "busy": busy}))
		}
	}
	return out
}

func space(path string, n int) {
	var s syscall.Statfs_t
	Must(syscall.Statfs(path, &s))
	Check(s.Bavail*uint64(s.Bsize) > uint64(n)+(1<<30), "保存先の空き容量が不足しています")
}

func (a *app) snapshot(id string) tree {
	path := a.root(id)
	b := a.ce.source(id)
	t := source(b)
	items := history(path)
	if Obj(head(items))["hash"] != t.hash {
		space(path, len(b))
		key := ID()
		Store(path+"/"+key+".zip", b)
		save(path+"/history.json", append(A{M{"key": key, "date": Now(), "hash": t.hash, "size": len(b)}}, items...))
	}
	return t
}

func saved(path, hash string) tree {
	item := find(history(path), "hash", hash)
	Check(item != nil, "この版のソースが見つかりません")
	t := source(Read(path + "/" + S(item, "key") + ".zip"))
	Check(t.hash == hash)
	return t
}

func (a *app) checkSource(id string, t tree) {
	fresh(source(a.ce.source(id)).hash == t.hash, "生成中に原稿が更新されました。もう一度実行してください")
}

func (a *app) add(name, kind string, b []byte, compiler string, rename bool) M {
	name = strings.TrimSpace(name)
	Check(name != "" && len([]rune(name)) <= 100 && !Match(`[\\/\x00-\x1f]`, name) && one(kind, "ja en zip"), "原稿名を確認してください")
	if kind != "zip" {
		b = template(kind == "ja")
	}
	t := source(b)
	hasTeX := false
	for k := range t.files {
		if strings.HasSuffix(k, ".tex") {
			hasTeX = true
		}
		if compiler == "" && Match(`\\documentclass(?:\[[^\]]*\])?\{ltj(?:s|t)?(?:article|book|report)\}`, S(t.text, k)) {
			compiler = "lualatex"
		}
	}
	Check(hasTeX, "TeX ファイルを含む ZIP を選択してください")
	id := a.ce.create(name, b, compiler, rename)
	a.cacheMu.Lock()
	a.until = time.Time{}
	a.cacheMu.Unlock()
	return M{"id": id}
}

func versions(path string) A {
	file := path + "/pdf-history.json"
	if Exists(file) {
		return Arr(load(file, A{}))
	}
	b := build(path)
	latest := path + "/latest.pdf"
	if S(b, "pdfAt") == "" || !Exists(latest) {
		return A{}
	}
	v := M{"key": ID(), "date": b["pdfAt"], "size": Take(os.Stat(latest)).Size()}
	if b["ok"] == true {
		v = Merge(v, Pick(b, "pages hash"))
	}
	Must(os.Link(latest, path+"/"+S(v, "key")+".pdf"))
	save(file, A{v})
	return A{v}
}

func saveBuild(path string, t tree, o output) (M, M) {
	date := Now()
	ok := len(o.pdf) > 0
	result := Merge(findings(t, o), M{"date": date, "status": o.status, "ok": ok, "hash": t.hash, "pdfAt": build(path)["pdfAt"]})
	var v M
	if ok {
		Check(validPDF(o.pdf))
		space(path, len(o.pdf)+len(o.sourceMap))
		old := versions(path)
		key := ID()
		file := path + "/" + key
		result["pdfAt"] = date
		v = Merge(Pick(result, "date pages hash"), M{"key": key, "size": len(o.pdf)})
		if bytes.HasPrefix(o.sourceMap, []byte{31, 139}) {
			Store(file+".synctex.gz", o.sourceMap)
			v["sync"] = true
		}
		Store(file+".pdf", o.pdf)
		Must(os.Link(file+".pdf", file+".tmp"))
		save(path+"/pdf-history.json", append(A{v}, old...))
		Must(os.Rename(file+".tmp", path+"/latest.pdf"))
	}
	save(path+"/build.json", result)
	return result, v
}

func (a *app) compile(id string, t tree, policy, p M) M {
	path := a.root(id)
	o := a.ce.compile(id)
	var report M
	if policy != nil {
		pdf := inspect(o.pdf, policy["anonymous"] == true, p != nil)
		groups := audit(t, o, policy, pdf)
		report = M{"hash": t.hash, "profile": p, "policy": policy}
		if p != nil {
			compliance := []M{}
			for _, r := range Arr(p["rules"]) {
				compliance = append(compliance, assess(Obj(r), pdf, len(o.pdf), groups[len(groups)-1]))
			}
			report["compliance"] = compliance
			groups = append(groups[:1], groups[2:]...)
		}
		_, claims := a.evidenceSet(a.exp, id).check(a.exp, id, t)
		report["groups"] = append(groups, a.exp.auditResults(t), claims)
	}
	if policy != nil || o.sourceMap != nil {
		a.checkSource(id, t)
	}
	if p != nil {
		a.profiles.current(p, false)
	}
	result, v := saveBuild(path, t, o)
	if report == nil {
		if result["ok"] == true {
			go a.notify("PDF を生成しました")
		} else {
			go a.notify("コンパイルを確認してください")
		}
		return result
	}
	report["date"] = result["date"]
	report["version"] = v["key"]
	file := path + "/preflight.json"
	if old := Obj(load(file, nil)); old != nil && !Has(old, "key") {
		a.profiles.record(id, old)
	}
	a.profiles.record(id, report)
	save(file, report)
	return report
}

func previewName(p M, side string) string { return "preview-" + S(p, "key") + "-" + side + ".pdf" }

func removePreview(path string, p M) {
	if p != nil {
		for _, side := range []string{"original", "proposed"} {
			os.Remove(path + "/" + previewName(p, side))
		}
	}
}

func (a *app) preview(id string, t tree, x, change M) M {
	path := a.root(id)
	old := Obj(change["preview"])
	Check(contains(options(t, false)["mains"], S(x, "main")) && one(S(x, "compiler"), engines))
	if old["main"] == x["main"] && old["compiler"] == x["compiler"] && Exists(path+"/"+previewName(old, "original")) && Exists(path+"/"+previewName(old, "proposed")) {
		return old
	}
	defer exclusive(&a.previewMu)()
	v := Merge(Pick(x, "main compiler"), M{"key": ID()})
	before := render(t.files, x)
	t.files[S(change, "file")] = []byte(S(change, "text"))
	after := render(t.files, x)
	a.checkSource(id, t)
	space(path, len(before)+len(after))
	Store(path+"/"+previewName(v, "original"), before)
	Store(path+"/"+previewName(v, "proposed"), after)
	change["preview"] = v
	save(path+"/proposal.json", change)
	removePreview(path, old)
	return v
}

func (a *app) action(id, op string, x M) any {
	p := a.project(id, false)
	path := a.root(id)
	if op == "sync" {
		defer a.lock("sync" + id)()
		v := find(versions(path), "key", S(x, "key"))
		Check(v["sync"] == true, "この版には SyncTeX 情報がありません")
		t := saved(path, S(v, "hash"))
		files, _ := t.filter(`(?i)\.(tex|sty|cls)$`)
		if x["source"] == true {
			return M{"files": files, "hash": t.hash}
		}
		return locate(Read(path+"/"+S(v, "key")+".synctex.gz"), files, x)
	}
	defer a.lock(id)()
	settings := a.settings(id)
	change := proposal(path)
	if strings.HasPrefix(op, "agent-") {
		Check(settings["agent"] == true, "Agent access disabled")
	}
	if op == "meta" {
		Check(settings["gitLinked"] != true || x["cloud"] == settings["cloud"], "先に Git 同期を解除してください")
		Check(count(x["revision"]) && N(x["revision"]) == N(settings["revision"]), "別の画面で設定が変わりました")
		Check(one(S(x, "phase"), "執筆中 レビュー中 投稿済み 採択済み 保管") && validDate(text(x, "due", 10, false)))
		text(x, "tags", 150, false)
		text(x, "note", 4000, false)
		Check(S(x, "cloud") == "" || cloudOK(S(x, "cloud")))
		save(path+"/meta.json", M{
			"phase":    x["phase"],
			"tags":     S(x, "tags"),
			"note":     S(x, "note"),
			"due":      S(x, "due"),
			"cloud":    S(x, "cloud"),
			"revision": N(x["revision"]) + 1,
			"star":     x["star"] == true,
			"agent":    x["agent"] == true,
		})
		return M{}
	}
	if op == "restore" {
		item := find(history(path), "key", S(x, "key"))
		Check(item != nil)
		return a.add(short(S(p, "name"), 78)+" (復元 "+short(S(item, "date"), 10)+")", "zip", Read(path+"/"+S(item, "key")+".zip"), "", true)
	}
	if one(op, "accept preview dismiss") {
		Check(change != nil && change["key"] == x["key"], "修正案が変わりました。再確認してください")
	}
	dismiss := func() { Must(os.Remove(path + "/proposal.json")); removePreview(path, Obj(change["preview"])) }
	if op == "dismiss" {
		dismiss()
		return M{}
	}
	if op == "revision-diff" {
		return a.revisionDiff(id, x)
	}
	var policy, profile M
	if op == "preflight" {
		policy, profile = a.profiles.policy(x)
	}
	var t tree
	if op == "evidence" && x["refresh"] != true {
		last := Obj(head(history(path)))
		// Experiment events do not change the manuscript. Saving or freezing
		// always re-fetches CE and checks the hash from the review screen.
		if last != nil && (x["cached"] == true || S(p, "lastUpdated") <= S(last, "date")) {
			t = saved(path, S(last, "hash"))
		}
	}
	if t.hash == "" {
		t = a.snapshot(id)
	}
	file := S(x, "file")
	switch op {
	case "evidence", "claim", "freeze":
		return a.exp.write(func(d db) any { return a.evidence(d, id, t, x, op) })
	case "package-options":
		return options(t, true)
	case "package":
		b := submission(t, x)
		if x["kind"] != "source" {
			a.checkSource(id, t)
		}
		return b
	case "comment":
		return a.exp.comment(id, x, t)
	case "result-audit", "agent-result-audit":
		return a.exp.auditResults(t)
	case "editor":
		Check(x["hash"] == t.hash && validLine(t.text, file, x["line"]))
		return M{"doc": a.ce.document(id, file)}
	case "references":
		files, omit := t.filter(`(?i)\.(tex|bib)$`)
		return M{"hash": t.hash, "files": files, "omitted": omit}
	case "snapshot":
		return M{"hash": t.hash}
	case "compile", "preflight":
		return a.compile(id, t, policy, profile)
	case "agent-read":
		return M{"hash": t.hash, "files": t.text, "note": settings["note"], "build": build(path)}
	case "accept", "preview":
		Check(change["hash"] == t.hash, "原稿が更新されています。修正案を作り直してください")
		if op == "preview" {
			return a.preview(id, t, x, change)
		}
		file = S(change, "file")
		if gen := Obj(change["generated"]); gen != nil {
			Check(a.exp.insertResult(id, gen, S(t.text, file))["text"] == change["text"])
		}
		t.files[file] = []byte(S(change, "text"))
		result := a.add(short(S(p, "name"), 85)+" (修正案)", "zip", pack(t.files), S(Obj(change["preview"]), "compiler"), true)
		dismiss()
		return result
	case "agent-cite":
		ref := a.lib.paper(S(x, "paper"), true)
		key := S(ref, "key")
		pattern := re(`@\w+\s*[{(]\s*` + regexp.QuoteMeta(key) + `\s*,`)
		for k, b := range t.text {
			Check(!Match(`(?i)\.bib$`, k) || !pattern.MatchString(Str(b)), "同じ文献キーがすでにあります")
		}
		s := S(t.text, file)
		if s != "" {
			s += "\n\n"
		}
		x["text"] = s + bib(ref) + "\n"
		x["summary"] = "ライブラリから文献を追加（" + key + "）"
		op = "bibliography"
	case "agent-propose", "bibliography", "result-propose", "agent-result-propose":
	default:
		Fail(400, "Unknown operation")
	}
	Check(change == nil, "承認待ちの提案があります")
	Check(x["hash"] == t.hash, "原稿が更新されています。再取得してください")
	original := S(t.text, file)
	v := M{"key": ID(), "hash": t.hash, "file": file, "options": options(t, false)}
	if strings.HasSuffix(op, "result-propose") {
		Check(Match(`(?i)\.tex$`, file) && Has(t.text, file))
		v["generated"] = Pick(x, "output kind")
		x = Merge(x, a.exp.insertResult(id, x, original))
	}
	if op == "bibliography" {
		Check(Match(`(?i)\.bib$`, file))
	}
	Check(Has(t.text, file) || op == "bibliography" && file == "references.bib" && t.files[file] == nil)
	text(x, "text", 249999, false)
	s, ok := x["text"].(string)
	Check(ok && (original != s || !Has(t.text, file)))
	v["summary"] = text(x, "summary", 300, true)
	v["text"] = s
	patch := diff(file, original, s)
	Check(len([]rune(patch)) <= 200000 && patch != "", "差分が大きすぎます")
	v["diff"] = patch
	save(path+"/proposal.json", v)
	go a.notify("修正案が届きました")
	return M{"pending": true}
}

func (a *app) download(w http.ResponseWriter, r *http.Request, id, k string) any {
	a.project(id, false)
	path := a.root(id)
	switch k {
	case "cover.png":
		version := S(Obj(head(versions(path))), "key")
		Check(version != "")
		data := a.covers.image(r, path+"/"+version+".pdf")
		w.Header().Set("Content-Type", "image/png")
		return data
	case "reviews":
		return a.exp.desk("review", id)
	case "reports":
		return a.profiles.rows("SELECT key,json_extract(data,'$.date') date,json_extract(data,'$.profile.id') profile,json_extract(data,'$.profile.rev') rev FROM reports WHERE project=? ORDER BY rowid DESC", id)
	case "preflight":
		return load(path+"/preflight.json", M{})
	case "proposal":
		p := proposal(path)
		Check(p != nil)
		if p["options"] == nil {
			p["options"] = options(saved(path, S(p, "hash")), false)
		}
		return Pick(p, "key diff summary options preview")
	case "versions":
		return versions(path)
	}
	if key, ok := strings.CutPrefix(k, "release-"); ok && strings.HasSuffix(key, ".zip") {
		return a.releaseZip(id, strings.TrimSuffix(key, ".zip"))
	}
	if key, ok := strings.CutPrefix(k, "report-"); ok {
		v := a.profiles.get("SELECT data FROM reports WHERE project=? AND key=?", id, key)
		Check(v != nil)
		return v
	}
	if strings.HasPrefix(k, "preview-") {
		v := Obj(proposal(path)["preview"])
		Check(v != nil && (k == previewName(v, "original") || k == previewName(v, "proposed")))
	} else if strings.HasSuffix(k, ".pdf") {
		vs := versions(path)
		if k == "latest.pdf" {
			k = S(Obj(head(vs)), "key") + ".pdf"
		}
		Check(find(vs, "key", strings.TrimSuffix(k, ".pdf")) != nil)
	} else {
		Check(strings.HasSuffix(k, ".zip") && find(history(path), "key", strings.TrimSuffix(k, ".zip")) != nil)
	}
	// Let PDF viewers fetch individual byte ranges without buffering the whole file.
	f := Take(os.Open(path + "/" + k))
	defer f.Close()
	http.ServeContent(w, r, k, time.Time{}, f)
	return nil
}
