package main

import (
	"bytes"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func wire(v M) M { return Parse(JSON(v)) }

func TestRoles(t *testing.T) {
	a := fixture(t, M{"user": "me", "origin": "https://desk"})
	for _, c := range []struct {
		host, user, origin string
		ok                 bool
	}{{"desk", "me", "", true}, {"localhost", "me", "https://desk", true}, {"desk", "other", "", false}, {"desk", "me", "https://other", false}, {"other", "me", "", false}} {
		r := httptest.NewRequest("GET", "https://"+c.host+"/papers/", nil)
		r.Header.Set("Tailscale-User-Login", c.user)
		r.Header.Set("Origin", c.origin)
		require(t, a.allowed(r, "desk") == c.ok)
		r.Header.Set("Upgrade", "websocket")
		require(t, a.allowed(r, "desk") == (c.ok && c.origin != ""))
	}
	for _, actor := range []string{"lab-b", "lab-a", "local"} {
		for _, op := range strings.Fields("approve git meta agent-read profile-suggest library-summary library-read list") {
			if actor == "local" && one(op, "list agent-read") {
				continue
			}
			r := httptest.NewRequest("POST", "/", strings.NewReader(JSON(M{"op": op, "page": "1"})))
			w := httptest.NewRecorder()
			a.agent(actor).ServeHTTP(w, r)
			require(t, w.Code == 400)
		}
	}
}

func TestChangesUsers(t *testing.T) {
	a := fixture(t, M{"user": "me", "origin": "https://desk"})
	id := strings.Repeat("a", 24)
	a.index = []M{{"id": id}}
	a.until = time.Now().Add(time.Minute)
	handler := a.web()
	get := func(project, user string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://desk/project/"+project+"/changes/users", nil)
		r.Header.Set("Tailscale-User-Login", user)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	w := get(id, "me")
	require(t, w.Code == 200 && w.Body.String() == "[]")
	require(t, w.Header().Get("Content-Type") == "application/json; charset=utf-8")
	require(t, w.Header().Get("Cache-Control") == "no-store")
	require(t, get(id, "other").Code == 403)
	require(t, get(strings.Repeat("b", 24), "me").Code == 404)
	for _, path := range []string{"/project/bad/changes/users", route(id) + "changes/users/more", route(id) + "doc/d/changes/reject"} {
		require(t, !changesUsersPath.MatchString(path))
	}
}

func TestLease(t *testing.T) {
	f := newFeed()
	c := &reader{actor: "local", ch: make(chan string, 1)}
	f.clients["r"] = c
	r := httptest.NewRequest("POST", "/", nil)
	r.Header.Set("X-Experiment-Reader", "r")
	w := httptest.NewRecorder()
	f.grant(w, r, "lab-a")
	require(t, len(w.Header()) == 0)
	f.grant(w, r, "local")
	require(t, w.Header().Get("X-Experiment-Lease") == "0:1500")
	wait := f.invalidate(true)
	m := Parse(<-c.ch)
	done := make(chan struct{})
	go func() { wait(); close(done) }()
	select {
	case <-done:
		t.Fatal("early completion")
	case <-time.After(time.Millisecond * 5):
	}
	f.ack("local", "", S(m, "ticket"))
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("ack lost")
	}
	f.grant(w, r, "local")
	require(t, w.Header().Get("X-Experiment-Lease") == "1:1500")
	c.until = time.Now().Add(time.Millisecond * 10)
	f.invalidate(true)()
	require(t, len(f.pending) == 0)
}

func TestSource(t *testing.T) {
	f := files{"main.tex": []byte("hello"), "image.png": {0, 1, 2}}
	require(t, source(pack(f)).hash == makeTree(f).hash)
	for _, p := range []string{"../escape", "/abs", `a\b`, "a/__proto__/x", "constructor"} {
		rejects(t, func() { source(pack(files{p: {0}})) })
	}
	require(t, options(source(template(true)), false)["compiler"] == "lualatex" && options(source(template(false)), false)["compiler"] == "pdflatex")
	for _, s := range []string{"../", "/x", "a//b", "a./b", "a\\b", "a／b"} {
		rejects(t, func() { validate([]string{s}) })
	}
	rejects(t, func() { validate([]string{"Ａ.tex", "a.tex"}) })
	for _, f := range []string{
		"private/x.tex",
		"secret.pem",
		"data/a.tex",
		".env",
		"id_rsa",
		"x.py",
		"path/CLAUDE.md",
		"results/private.tex",
		"x.synctex.gz",
		"node_modules/foo.pdf",
		"GITTOKENPERSONAL.txt",
	} {
		require(t, excluded(f))
	}
	for _, u := range []string{
		"https://example.org/",
		"http://www.overleaf.com/project/" + strings.Repeat("1", 24),
		cloudPrefix + "abc",
		cloudPrefix + strings.Repeat("1", 24) + "/",
	} {
		require(t, !cloudOK(u))
	}
}

func TestVersions(t *testing.T) {
	p := t.TempDir()
	src := source(template(true))
	old := []byte("%PDF-original")
	Store(p+"/latest.pdf", old)
	save(p+"/build.json", M{"ok": false, "pdfAt": "previous"})
	v := Obj(head(versions(p)))
	require(t, v["hash"] == nil && bytes.Equal(Read(p+"/"+S(v, "key")+".pdf"), old))
	_, new := saveBuild(p, src, output{pdf: []byte("%PDF-new"), sourceMap: []byte{31, 139}, log: "Output written on main.pdf (2 pages)"})
	require(t, len(versions(p)) == 2 && new["sync"] == true && N(new["pages"]) == 2)
	rejects(t, func() { saveBuild(p, src, output{pdf: []byte("broken")}) })
	saveBuild(p, src, output{})
	require(t, len(versions(p)) == 2 && string(Read(p+"/latest.pdf")) == "%PDF-new")
}

func TestSubmission(t *testing.T) {
	f := source(template(false)).files
	f[".env"] = []byte("never")
	f["plot.pdf"] = []byte("image")
	f["data/raw.csv"] = []byte("private")
	src := makeTree(f)
	x := M{"main": "main.tex", "kind": "source", "files": A{"main.tex"}, "hash": src.hash, "confirm": true}
	opts := options(src, true)
	require(t, len(opts["excluded"].([]string)) == 2)
	require(t, len(source(submission(src, x)).files) == 1)
	for _, bad := range []M{
		{"hash": "old"},
		{"confirm": false},
		{"files": A{"main.tex", ".env"}},
		{"files": A{"main.tex", "main.tex"}},
		{"kind": "blind", "terms": ""},
	} {
		rejects(t, func() { submission(src, Merge(x, bad)) })
	}
	log := "Overfull \\hbox (0.56pt too wide)\n" + strings.Repeat("LaTeX Font Info: Kanji font shape undefined\n", 22) + "LaTeX Warning: Citation 'x' undefined\n"
	diag := diagnostics(log, true)["diagnostics"].([]M)
	require(t, len(diag) == 3 && diag[0]["level"] == "review" && diag[1]["level"] == "minor" && diag[2]["count"] == 22)
	src = makeTree(files{"main.tex": []byte("\\author{Example}\n% TODO example")})
	groups := audit(src, output{pdf: []byte("PDF"), log: log}, M{"pageLimit": 1, "anonymous": true, "terms": "Lab"}, M{"info": "Pages: 2", "text": "Lab"})
	for i, want := range []string{"ok", "error", "warn", "warn", "warn", "warn"} {
		require(t, groups[i]["state"] == want)
	}
}

func TestHumanConfirmation(t *testing.T) {
	d := fixture(t, nil).profiles
	rule := M{
		"kind":        "pages",
		"value":       "8",
		"url":         "https://example.org/rules",
		"section":     "2",
		"quote":       "Eight pages",
		"confirmedAt": "made up",
		"confirmedBy": "agent",
	}
	x := M{"venue": "ACL", "track": "long", "year": 2026, "stage": "initial", "rules": A{rule}}
	change := func(op string, fields M) M { return Obj(d.profile(wire(Merge(fields, M{"op": op})), "owner")) }
	pending := change("suggest", M{"json": JSON(x)})
	x["suggestion"] = pending["id"]
	v := change("draft", M{"data": x})
	delete(x, "suggestion")
	checkRule := func(v M, state string) {
		t.Helper()
		require(t, assess(Obj(head(v["rules"])), M{"info": "Pages: 9"}, 123, nil)["state"] == state)
	}
	checkRule(v, "unknown")
	rejects(t, func() { change("draft", M{"data": x}) })
	for k, value := range (M{"venue": "other", "track": "other", "year": 2027, "stage": "final"}) {
		other := Merge(x, M{k: value})
		rejects(t, func() { change("draft", M{"ref": v, "data": other}) })
		change("draft", M{"data": other})
	}
	confirmed := change("confirm", M{"ref": v, "indices": A{0}})
	checkRule(confirmed, "error")
	rejects(t, func() { d.current(v, false) })
	d.record("a", M{"profile": confirmed})
	checkRule(change("archive", M{"ref": confirmed}), "unknown")
	require(t, d.get("SELECT data FROM reports WHERE project='b'") == nil)
	delete(rule, "quote")
	x["venue"] = "another"
	missing := change("draft", M{"data": x})
	rejects(t, func() { change("confirm", M{"ref": missing, "indices": A{0}}) })
	for _, k := range []string{"sizeMB", "sizeMiB"} {
		v := assess(Merge(Obj(head(confirmed["rules"])), M{"kind": k, "value": "1"}), nil, 1024000, nil)
		require(t, (v["state"] == "ok") == (k == "sizeMiB"))
	}
}

func TestLibrary(t *testing.T) {
	d := fixture(t, nil).lib
	for _, id := range []string{
		"https://alphaxiv.org/abs/1706.03762v3",
		"https://arxiv.org/pdf/1706.03762.pdf",
		"10.48550/arXiv.1706.03762",
	} {
		require(t, identify(id)["arxiv"] == "1706.03762")
	}
	rejects(t, func() { identify("https://other/1706.03762") })
	record := atom([]byte(`<feed><entry><id>https://arxiv.org/abs/1706.03762v1</id><title>A&amp;B</title><author><name>Test</name></author></entry></feed>`))[0]
	p := Merge(record, M{"note": "secret", "summary": "test", "tags": "tag", "shared": true})
	v := d.savePaper(p, false)
	id := S(v, "id")
	require(t, strings.Contains(bib(d.paper(id, false)), `A\&B`))
	require(t, d.savePaper(p, false)["duplicate"] == true)
	d.indexPages(id, []string{"Text example"}, 1)
	d.put(Merge(d.paper(id, false), M{"pagesPDF": 1}))
	for _, term := range []string{"secret", "text", "ex"} {
		require(t, d.search(M{"q": term}, "web")["total"] == 1 && d.search(M{"query": term}, "local")["total"] == 0)
	}
	x := M{"page": "1", "paper": id}
	rejects(t, func() { d.library("library-read", x, nil, "local") })
	prev := d.paper(id, false)
	d.savePaper(Merge(prev, M{"shareText": true}), false)
	require(t, Obj(d.library("library-read", x, nil, "local"))["text"] == "Text example")
	rejects(t, func() { d.library("library-read", x, nil, "lab-a") })
	require(t, d.search(M{"query": "example"}, "lab-a")["total"] == 0)
	rejects(t, func() { d.savePaper(prev, false) })
	r := d.paper(id, false)
	rejects(t, func() { d.library("remove", r, nil, "web") })
	d.library("archive", r, nil, "web")
	require(t, d.savePaper(p, true)["id"] == nil)
	d.library("remove", d.paper(id, false), nil, "web")
	require(t, d.row("SELECT id FROM pages") == nil)
}

func TestExperiments(t *testing.T) {
	a := fixture(t, nil)
	d := a.exp
	study := "test"
	project := strings.Repeat("1", 24)
	act := func(op string, x M, actor string) M {
		return Obj(d.write(func(tx db) any { return a.experiment(tx, op, wire(Merge(M{"study": study}, x)), actor) }))
	}
	act("create", M{"question": "Question", "metric": "WER", "unit": "%", "dataset": "set", "project": project}, "web")
	rejects(t, func() { act("runs", nil, "lab-a") })
	act("settings", M{"lab": true, "base": 1, "project": project}, "web")
	require(t, !Has(act("runs", nil, "lab-a"), "project"))
	add := func(id string, seed, score int) M {
		return M{
			"run":       id,
			"variant":   "A&B",
			"config":    fmt.Sprintf("seed=%d", seed),
			"host":      "test",
			"directory": "dir",
			"code":      "HEAD",
			"state":     "completed",
			"started":   "2026-01-01T00:00:00Z",
			"ended":     "2026-01-01T00:01:00Z",
			"log":       "test",
			"result":    "r",
			"expected":  2,
			"actual":    2,
			"missing":   0,
			"exitCode":  0,
			"score":     score,
			"summary":   "test",
			"base":      0,
		}
	}
	first := add("a", 1, 1)
	rejects(t, func() { act("record", Merge(first, M{"actual": 1}), "local") })
	act("record", first, "local")
	act("record", M{"run": "a", "base": 1, "next": "more"}, "local")
	require(t, act("record", first, "local")["replayed"] == true)
	rejects(t, func() { act("record", M{"run": "a", "base": 2, "score": 9}, "local") })
	batch := A{}
	for _, r := range []M{add("a", 1, 5), {"run": "a", "base": 2, "next": "blocked"}, add("b", 2, 3)} {
		batch = append(batch, M{"action": "record", "data": Merge(r, M{"study": study})})
	}
	results := Arr(act("sync", M{"actions": batch}, "lab-a")["results"])
	for i, want := range []int{409, 400, 200} {
		require(t, N(Obj(results[i])["status"]) == want)
	}
	dash := a.dashboard(nil)
	require(t, N(Obj(dash["inbox"])["total"]) == 2)
	a.research(wire(M{
		"op":       "review",
		"project":  project,
		"study":    study,
		"run":      "a",
		"rev":      2,
		"version":  0,
		"analyzed": true,
		"included": true,
	}))
	require(t, a.dashboard(nil)["counts"].(map[string]int)["analysis"] == 1)
	v := act("render", M{"direction": "min"}, "local")
	row := v["rows"].([]M)[0]
	require(t, row["display"] == "2.00" && row["sd"] == "1.41" && row["best"] == true && strings.Contains(S(v, "table"), `A\&B`))
	x := M{"kind": "both", "output": v["id"]}
	body := S(d.insertResult(project, x, "% papers:insert"), "text")
	audit := func(s string) M { return d.auditResults(makeTree(files{"main.tex": []byte(s)})) }
	require(t, audit(body)["state"] == "ok" && audit(strings.Replace(body, "2.00", "9.00", 1))["state"] == "warn")
	require(t, audit("Value " + v["inline"].([]string)[0])["state"] == "ok")
	act("record", add("c", 2, 5), "local")
	rejects(t, func() { act("render", nil, "local") })
	rejects(t, func() { d.insertResult(project, x, "") })
	require(t, audit(body)["state"] == "warn")
	require(t, len(a.experiment(d, "chart", M{"study": study}, "web").([]M)) == 3)
}

func TestGit(t *testing.T) {
	d := fixture(t, nil).git
	open, git := localGit(t)
	r := open("")
	h, files := r.fetch(d)
	tip := S(h, "tip")
	require(t, h["branch"] == "main")
	remote := Merge(files, M{"extra.tex": d.item([]byte("outgoing"), "")})
	plan := M{"remote": remote, "actions": A{M{"path": "extra.tex", "push": true}}}
	candidate := r.commit(d, tip, plan)
	git("-C", "draft", "commit", "--allow-empty", "-m", "concurrent change")
	git("-C", "draft", "push", "origin", "main")
	rejects(t, func() { r.push("main", tip, candidate) })
	require(t, !strings.Contains(git("--git-dir=cloud.git", "ls-tree", "main"), "extra.tex"))
	item := func(s string) M { return d.item([]byte(s), "") }
	base := M{"a": item("1\n2\n3\n"), "gone": item("remove")}
	l := M{"a": item("A\n2\n3\n")}
	other := Merge(base, M{"a": item("1\n2\nB\n"), "secret.pem": item("no")})
	scan := M{"local": l, "remote": other, "rows": d.compare(l, other, base)}
	run := func(dir string, choices ...any) M { return d.plan(scan, M{"direction": dir, "choices": choices}) }
	v := run("both", M{"path": "a", "use": "merge"}, M{"path": "gone"})
	require(t, d.asText(Obj(v["local"])["a"]) == "A\n2\nB\n" && actions(v, "delete") == 1 && Has(Obj(v["base"]), "gone"))
	rejects(t, func() { run("both", M{"path": "secret.pem", "use": "remote"}) })
	rejects(t, func() { run("both", M{"path": "a", "use": "manual", "text": "<<<<<<< HEAD"}) })
	require(t, actions(run("pull", M{"path": "gone"}), "delete") == 0)
}

func TestArchive(t *testing.T) {
	a := fixture(t, nil)
	old, newID := strings.Repeat("1", 24), strings.Repeat("2", 24)
	p := a.root(old)
	Must(os.Mkdir(p, 0700))
	b := template(false)
	hash := source(b).hash
	key := ID()
	save(p+"/history.json", A{M{"hash": hash, "key": key}})
	Store(p+"/"+key+".zip", b)
	a.exp.exec("INSERT INTO studies VALUES(?,?)", "s", JSON(M{"study": "s", "lab": true, "project": old}))
	a.exp.vapid()
	a.exp.saveEntry("topic", "", M{"rev": 0}, M{"papers": A{old}})
	a.exp.saveEntry("claim", old, M{"rev": 0}, M{"title": "Result"})
	a.exp.revise("concept", M{"rev": 0}, M{"sources": A{"paper:" + old}, "shared": true}, "web")
	pdfKey := ID()
	Store(p+"/"+pdfKey+".pdf", []byte("%PDF-fixture"))
	save(p+"/pdf-history.json", A{M{"hash": hash, "key": pdfKey}})
	save(p+"/preflight.json", M{"hash": hash, "version": pdfKey, "key": ID()})
	view := Obj(a.evidence(a.exp, old, source(b), nil, "evidence"))
	release := Obj(a.evidence(a.exp, old, source(b), M{"review": view["review"], "confirm": true, "title": "round 1"}, "freeze"))
	original := a.releaseZip(old, S(release, "id"))
	dest := t.TempDir()
	archive(JSON(A{M{"id": old, "name": "test", "hash": hash}}), "create", a.dir, dest+"/a.zip")
	archive("", "unpack", dest+"/a.zip", dest+"/restored")
	remap(dest+"/restored", map[string]string{old: newID})
	d := openDB(dest+"/restored", "experiments")
	restored := &app{dir: dest + "/restored", exp: d}
	Must(os.Rename(restored.root(old), restored.root(newID)))
	require(t, d.desk("claim", newID)[0]["title"] == "Result" && bytes.Equal(original, restored.releaseZip(newID, S(release, "id"))))
	v := d.desk("concept", "")[0]
	require(t, v["shared"] == false && contains(v["sources"], "paper:"+newID) && contains(d.get("SELECT data FROM exploration_history")["sources"], "paper:"+newID))
	s := d.get("SELECT data FROM studies")
	require(t, s["project"] == newID && s["lab"] == false && d.row("SELECT * FROM push_config") == nil && slices.Contains(Arr(d.desk("topic", "")[0]["papers"]), any(newID)))
	rejects(t, func() { restore(a.dir, dest+"/a.zip", nil) })
}

func TestDesk(t *testing.T) {
	a := fixture(t, nil)
	id := strings.Repeat("a", 24)
	p := a.root(id)
	Must(os.Mkdir(p, 0700))
	a.index = []M{{"id": id, "name": "Fixture"}}
	a.until = time.Now().Add(time.Minute)
	x := M{"title": "topic", "rev": 0, "papers": A{id}, "refs": A{}, "studies": A{}, "tasks": A{M{"title": "one", "due": "2026-02-28", "owner": "agent-1", "handoff": "test next"}}}
	topic := Obj(a.topics(x))
	require(t, Obj(head(topic["tasks"]))["owner"] == "agent-1" && Obj(head(topic["tasks"]))["handoff"] == "test next")
	a.topics(wire(topic))
	rejects(t, func() { a.topics(wire(topic)) })
	rejects(t, func() { a.topics(Merge(x, M{"due": "2026-02-29"})) })
	history := A{}
	var review M
	for i, body := range []string{"before", "after"} {
		b := pack(files{"main.tex": []byte(body)})
		key := ID()
		Store(p+"/"+key+".zip", b)
		src := source(b)
		history = append(history, M{"hash": src.hash, "key": key})
		if i == 0 {
			review = a.exp.comment(id, M{"rev": 0, "round": "1", "reviewer": "R", "comment": "Improve", "file": "main.tex", "state": "open"}, src)
		} else {
			rejects(t, func() { a.exp.comment(id, Merge(review, M{"state": "resolved"}), src) })
			review = a.exp.comment(id, Merge(review, M{"state": "resolved", "answer": "Done"}), src)
		}
	}
	save(p+"/history.json", history)
	patch := S(a.revisionDiff(id, review), "patch")
	require(t, strings.Contains(patch, "-before") && strings.Contains(patch, "+after") && strings.Contains(diff("x", "x", "x\n"), "No newline"))
}

func TestDevice(t *testing.T) {
	a := fixture(t, nil)
	blank := wire(a.dashboard(nil))
	for _, k := range []string{"hosts", "rows"} {
		require(t, Arr(blank[k]) != nil)
	}
	d := a.exp
	for _, s := range []string{
		"https://example.org/",
		"http://push.apple.com/",
		"https://push.apple.com.evil.org/",
		"https://user@push.apple.com/",
		"https://fcm.googleapis.com:1234/",
	} {
		rejects(t, func() { endpoint(s) })
	}
	device := M{"endpoint": "https://push.apple.com/fake", "keys": M{"auth": strings.Repeat("a", 22), "p256dh": strings.Repeat("b", 87)}}
	key := a.device(M{"op": "device"})["publicKey"]
	a.device(Merge(device, M{"op": "subscribe"}))
	require(t, a.device(Merge(device, M{"op": "device"}))["subscribed"] == true)
	enqueue(d, "study", "run", 1, "failed")
	require(t, d.row("SELECT * FROM push_queue") != nil)
	evt := d.row("SELECT * FROM research_events")
	require(t, Obj(a.research(M{"op": "open", "id": evt["id"]}))["run"] == "run")
	enqueue(d, "study", "run", 2, "completed")
	a.research(M{"op": "seen", "through": evt["seq"]})
	require(t, N(Obj(a.dashboard(nil)["inbox"])["unread"]) == 1)
	a.device(Merge(device, M{"op": "unsubscribe"}))
	require(t, d.row("SELECT * FROM push_queue") == nil && a.device(M{"op": "device"})["publicKey"] == key)
}

func TestVerification(t *testing.T) {
	dir := t.TempDir()
	a, b := dir+"/a.zip", dir+"/b.zip"
	f := files{"main.tex": []byte("test"), "chapter.tex": []byte("本文"), "image.png": {1, 2}}
	Store(a, pack(f))
	Store(b, pack(f))
	run := func() M {
		out, err := exec.Command("python3", "-I", "cairn-local/verify-migration.py", "--main", "main.tex", a, b).Output()
		if err != nil && len(out) == 0 {
			t.Fatal(err)
		}
		return Parse(string(out))
	}
	require(t, run()["status"] == "match")
	delete(f, "chapter.tex")
	f["extra.bib"] = []byte{}
	f["image.png"][0]++
	Store(b, pack(f))
	v := run()
	require(t, head(v["missing"]) == "chapter.tex" && head(v["added"]) == "extra.bib" && head(v["changed"]) == "image.png")
}
