package server

import (
	"bytes"
	"database/sql"
	. "github.com/Udon0729/Cairn/internal/wire"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Match the service working directory for public assets, ops helpers and built clients.
func TestMain(m *testing.M) {
	Must(os.Chdir("../.."))
	os.Exit(m.Run())
}

func fixture(t *testing.T, cfg M) *app {
	t.Helper()
	a := newApp(t.TempDir(), cfg)
	a.configureLabs([]string{"lab-a", "lab-b"})
	t.Cleanup(func() {
		for _, d := range []db{a.git, a.profiles, a.lib, a.exp} {
			d.query.(*sql.DB).Close()
		}
	})
	return a
}

func require(t *testing.T, ok bool) {
	t.Helper()
	if !ok {
		t.Fatal("unexpected result")
	}
}

func rejects(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if _, ok := recover().(Fault); !ok {
			t.Fatal("expected rejection")
		}
	}()
	fn()
}

func live(t *testing.T) (*app, string) {
	if os.Getenv("PAPERS_TEST_CE") != "1" {
		t.Skip("set PAPERS_TEST_CE=1 for disposable projects on local CE")
	}
	cfg := Parse(string(Read(Home() + "/.local/share/papers/config.json")))
	a := fixture(t, cfg)
	prefix := "Papers-test-" + ID()
	t.Cleanup(func() {
		for _, p := range a.projects(true) {
			if strings.HasPrefix(S(p, "name"), prefix) {
				a.ce.call(route(S(p, "id"))+"trash", M{})
			}
		}
	})
	return a, prefix
}

func TestCEWorkspace(t *testing.T) {
	a, name := live(t)
	host := strings.TrimPrefix(S(a.config, "origin"), "https://")
	h := a.web()
	call := func(path string, v M, status int) any {
		t.Helper()
		method := "GET"
		if v != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, "https://"+host+"/papers/api"+path, strings.NewReader(JSON(v)))
		r.Header.Set("X-Papers", "1")
		r.Header.Set("Origin", S(a.config, "origin"))
		r.Header.Set("Tailscale-User-Login", S(a.config, "user"))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s got %d, expected %d, error %s", path, w.Code, status, short(w.Body.String(), 120))
		}
		if strings.HasSuffix(path, ".pdf") || strings.Contains(w.Header().Get("Content-Type"), "zip") {
			return w.Body.Bytes()
		}
		return Decode(w.Body.Bytes())
	}
	dir := t.TempDir()
	Must(os.Mkdir(dir+"/papers", 0700))
	l := Take(net.Listen("unix", dir+"/papers/agent.sock"))
	defer l.Close()
	go http.Serve(l, a.agent("local"))
	agent := func(tool string, x M, success bool) any {
		t.Helper()
		c := exec.Command(".local/bin/cairn-mcp")
		c.Env = append(os.Environ(), "XDG_RUNTIME_DIR="+dir)
		c.Stdin = strings.NewReader(JSON(M{"id": 1, "method": "tools/call", "params": M{"name": "cairn_" + tool, "arguments": x}}) + "\n")
		reply := Obj(Parse(string(Take(c.Output())))["result"])
		require(t, reply != nil && (reply["isError"] == true) != success)
		return Decode([]byte(S(Obj(head(reply["content"])), "text")))
	}
	id := S(Obj(call("/new?kind=ja&name="+name, M{}, 200)), "id")
	path := "/" + id + "/"
	get := func() M { return find(Arr(call("?refresh", nil, 200)), "id", id) }
	p := get()
	require(t, p["name"] == name)
	// Revisit the gateway's empty author list if CE gains Track Changes.
	editor := a.ce.call("/project/"+id, nil)
	require(t, bytes.Contains(editor, []byte(`<meta name="ol-hasTrackChangesFeature" data-type="boolean">`)))
	agent("read", M{"id": id}, false)
	require(t, find(Arr(agent("list", M{}, true)), "id", id) == nil)
	call(path+"meta", Merge(p, M{"agent": true}), 200)
	call(path+"meta", p, 400)
	read := func() M { return Obj(agent("read", M{"id": id}, true)) }
	data := read()
	file := "main.tex"
	src := S(Obj(data["files"]), file)
	require(t, strings.Contains(src, "論文タイトル"))
	x := M{
		"id":      id,
		"file":    file,
		"text":    strings.ReplaceAll(src, "論文タイトル", "日本語テスト"),
		"hash":    data["hash"],
		"summary": "Test",
	}
	agent("propose", Merge(x, M{"hash": "old"}), false)
	agent("propose", x, true)
	change := Obj(call(path+"proposal", nil, 200))
	preview := Merge(Pick(change, "key"), Pick(Obj(change["options"]), "main compiler"))
	call(path+"preview", Merge(preview, M{"key": "stale"}), 400)
	v := Obj(call(path+"preview", preview, 200))
	require(t, Obj(call(path+"preview", preview, 200))["key"] == v["key"])
	url := path + "preview-" + S(v, "key")
	before := call(url+"-original.pdf", nil, 200).([]byte)
	after := call(url+"-proposed.pdf", nil, 200).([]byte)
	require(t, validPDF(before) && validPDF(after) && !bytes.Equal(before, after))
	edit := "/" + S(Obj(call(path+"accept", Pick(change, "key"), 200)), "id") + "/"
	call(url+"-original.pdf", nil, 400)
	copy := "/" + S(Obj(call(path+"restore", Pick(Obj(head(get()["backups"])), "key"), 200)), "id") + "/"
	require(t, read()["hash"] == data["hash"])
	for _, project := range []string{edit, copy} {
		r := Obj(call(project+"compile", M{}, 200))
		require(t, r["ok"] == true && N(r["pages"]) == 1)
	}
	version := Obj(head(call(copy+"versions", nil, 200)))
	require(t, version["sync"] == true)
	key := Pick(version, "key")
	require(t, bytes.Equal(call(copy+"latest.pdf", nil, 200).([]byte), call(copy+S(key, "key")+".pdf", nil, 200).([]byte)))
	files := Obj(call(copy+"sync", Merge(key, M{"source": true}), 200))
	require(t, Obj(files["files"])[file] == src)
	line := strings.Count(strings.Split(src, "はじめに")[0], "\n") + 1
	point := M{"file": file, "line": line}
	box := Obj(call(copy+"sync", Merge(key, point), 200))
	pos := Obj(call(copy+"sync", Merge(key, M{"page": box["page"], "x": box["x"].(float64) + 5, "y": box["y"].(float64) + box["height"].(float64)/2}), 200))
	require(t, pos["file"] == file && N(pos["line"]) > 0)
	call(copy+"editor", Merge(point, Pick(files, "hash")), 200)
	refs := Obj(call(copy+"references", M{}, 200))
	call(copy+"bibliography", M{
		"file":    "references.bib",
		"hash":    refs["hash"],
		"text":    "@article{example,title={Test}}",
		"summary": "Add reference",
	}, 200)
	bib := Obj(call(copy+"proposal", nil, 200))
	withBib := "/" + S(Obj(call(copy+"accept", Pick(bib, "key"), 200)), "id") + "/"
	require(t, Has(Obj(Obj(call(withBib+"references", M{}, 200))["files"]), "references.bib"))
	report := Obj(call(edit+"preflight", M{"pageLimit": 1, "anonymous": true, "terms": "日本語テスト"}, 200))
	groups := Arr(report["groups"])
	require(t, Obj(groups[1])["state"] == "ok" && strings.Contains(JSON(groups[5]), "日本語テスト"))
	require(t, len(Arr(call(edit+"versions", nil, 200))) == 2)
	state := func() M { return Obj(call(edit+"evidence", M{}, 200)) }
	current := state()
	claim := Merge(Pick(current, "hash token"), M{"rev": 0, "file": file, "quote": "日本語テスト", "title": "Abstract", "runs": A{}, "refs": A{}})
	call(edit+"claim", claim, 200)
	freeze := M{"review": current["review"], "confirm": true, "title": "Fixture"}
	call(edit+"freeze", freeze, 409)
	freeze["review"] = state()["review"]
	release := Obj(call(edit+"freeze", freeze, 200))
	require(t, release["pdf"] == report["version"] && N(release["claims"]) == 1)
	zipName := "release-" + S(release, "id") + ".zip"
	call(copy+zipName, nil, 400)
	bundle := source(call(edit+zipName, nil, 200).([]byte))
	require(t, source(bundle.files["source.zip"]).hash == report["hash"] && validPDF(bundle.files["manuscript.pdf"]) && strings.Contains(string(bundle.files["record.json"]), "日本語テスト"))
	call("/library/save", M{"title": "Local fixture", "shared": true}, 200)
	paper := Obj(head(Obj(agent("library_search", M{"query": "fixture", "offset": "0"}, true))["items"]))
	require(t, paper != nil)
	ref := M{"paper": paper["id"], "page": "0"}
	agent("library_read", ref, true)
	a.lib.attach(Pick(paper, "id rev"), after)
	require(t, Obj(call("/library/search", M{"q": "日本語テスト"}, 200))["total"] == float64(1))
	agent("library_read", Merge(ref, M{"page": "1"}), false)
}

func localGit(t *testing.T) (func(string) *repo, func(...string) string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid"}, args...)...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=file"}
		return strings.TrimSpace(string(Take(cmd.Output())))
	}
	git("init", "--bare", "--initial-branch=main", "cloud.git")
	git("clone", "cloud.git", "draft")
	Store(dir+"/draft/main.tex", []byte("\\documentclass{article}\n\\begin{document}Incoming\\end{document}\n"))
	git("-C", "draft", "add", ".")
	git("-C", "draft", "commit", "-m", "fixture")
	git("-C", "draft", "push", "origin", "main")
	return func(_ string) *repo {
		home := t.TempDir()
		return &repo{
			home,
			dir + "/cloud.git",
			[]string{
				"HOME=" + home,
				"PATH=" + os.Getenv("PATH"),
				"GIT_CONFIG_NOSYSTEM=1",
				"GIT_CONFIG_GLOBAL=/dev/null",
				"GIT_ALLOW_PROTOCOL=file",
			},
			time.Now().Add(3 * time.Minute),
		}
	}, git
}

func TestCEGit(t *testing.T) {
	a, name := live(t)
	open, git := localGit(t)
	cloud := cloudPrefix + strings.Repeat("0", 24)
	f := source(template(false)).files
	f["extra.tex"] = []byte("sent\n")
	f["private.txt"] = []byte("stay\n")
	id := S(a.add(name, "zip", pack(f), "", true), "id")
	a.action(id, "meta", Merge(meta(a.root(id)), M{"cloud": cloud}))
	run := func(op string, x M) M { return Obj(a.gitAction(id, Merge(x, M{"op": op}), open)) }
	scan := run("compare", nil)
	plan := run("plan", M{
		"key":       scan["key"],
		"choices":   A{M{"path": "main.tex", "use": "remote"}, M{"path": "extra.tex", "use": "local"}},
		"direction": "both",
		"main":      "main.tex",
		"compiler":  "pdflatex",
	})
	require(t, len(plan["pdfs"].([]string)) == 4)
	approval := M{"key": plan["key"], "confirm": true, "deletes": A{}, "cloud": cloud}
	rejects(t, func() { run("approve", Merge(approval, M{"confirm": false})) })
	job := run("approve", approval)
	require(t, job["phase"] == "switch")
	copy := S(job, "copy")
	require(t, git("--git-dir=cloud.git", "show", "main:extra.tex") == "sent" && !strings.Contains(git("--git-dir=cloud.git", "ls-tree", "main"), "private.txt"))
	require(t, run("approve", approval)["phase"] == "switch")
	require(t, run("recover", approval)["phase"] == "switch")
	a.action(copy, "meta", Merge(meta(a.root(copy)), M{"agent": true}))
	rejects(t, func() { run("switch", approval) })
	a.action(copy, "meta", Merge(meta(a.root(copy)), M{"agent": false}))
	result := run("switch", approval)
	require(t, result["phase"] == "verified" && a.git.link(copy)["enabled"] == true && a.git.link(id)["enabled"] != true)
	require(t, run("approve", approval)["phase"] == "verified" && a.snapshot(id).hash == makeTree(f).hash)
}
