package server

import (
	"bytes"
	. "github.com/Udon0729/Cairn/internal/wire"
	"os"
	"strings"
	"testing"
)

func TestEvidenceLifecycle(t *testing.T) {
	a := fixture(t, nil)
	id := strings.Repeat("a", 24)
	dir := a.root(id)
	Must(os.Mkdir(dir, 0700))
	d := a.exp
	act := func(op string, x M) M { return Obj(a.experiment(d, op, wire(Merge(x, M{"study": "s"})), "web")) }
	act("create", M{"project": id, "question": "Q", "dataset": "test", "metric": "accuracy", "unit": "%"})
	r := M{"run": "original", "base": 0, "variant": "model", "directory": "test", "host": "test", "config": "seed=1", "command": "train", "datasetVersion": "v1", "environment": "lock1", "code": "abc", "log": "log", "result": "file", "summary": "ok", "expected": 2, "actual": 2, "exitCode": 0, "missing": 0, "started": "2026-01-01T00:00:00Z", "ended": "2026-01-01T01:00:00Z", "score": 89.2, "state": "completed"}
	act("record", r)
	for _, k := range []string{"command", "datasetVersion", "environment"} {
		rejects(t, func() { act("record", M{"run": "original", "base": 1, k: "changed"}) })
	}
	ref := a.lib.savePaper(M{"title": "support"}, false)
	rendered := act("render", M{})
	body := "first\naccuracy 89.2%\n" + S(rendered, "table") + "\n" + S(rendered, "figure")
	src := pack(files{"main.tex": []byte(body)})
	tree := source(src)
	Store(dir+"/snapshot.zip", src)
	save(dir+"/history.json", A{M{"hash": tree.hash, "key": "snapshot"}})
	save(dir+"/pdf-history.json", A{M{"hash": tree.hash, "key": "pdf"}})
	Store(dir+"/pdf.pdf", []byte("%PDF-original"))
	call := func(op string, x M) M { return wire(Obj(a.evidence(d, id, tree, x, op))) }
	view := func() M { return call("evidence", nil) }
	v := view()
	freeze := M{"title": "round 1", "review": v["review"], "confirm": true}
	rejects(t, func() { call("freeze", freeze) })
	save(dir+"/preflight.json", M{"hash": tree.hash, "key": "report", "version": "pdf", "policy": M{"pageLimit": 8}})
	input := Merge(Pick(v, "hash token"), M{"title": "Accuracy", "file": "main.tex", "quote": "accuracy 89.2%", "rev": 0, "refs": A{ref["id"]}, "runs": A{"s/original"}})
	rejects(t, func() { call("claim", Merge(input, M{"quote": "missing"})) })
	rejects(t, func() { call("claim", Merge(input, M{"quote": "89.2"})) })
	rejects(t, func() { call("claim", Merge(input, M{"runs": A{"another/run"}})) })
	c := call("claim", input)
	v = view()
	require(t, Obj(v["check"])["state"] == "ok" && N(Obj(head(v["claims"]))["line"]) == 2)
	freeze["review"] = v["review"]
	release := call("freeze", freeze)
	key := S(release, "id")
	data := a.releaseZip(id, key)
	require(t, N(release["runs"]) == 1 && strings.Contains(string(source(data).files["record.json"]), "lock1"))
	act("record", Merge(r, M{"run": "another", "variant": "control"}))
	require(t, Obj(view()["check"])["state"] == "ok")
	act("record", Merge(r, M{"run": "retry", "score": 90.1, "datasetVersion": "v2", "config": "seed=2"}))
	rejects(t, func() { act("render", M{}) })
	v = view()
	affected := func(run string) int {
		return N(a.dashboard(M{"q": run})["rows"].([]M)[0]["affected"])
	}
	require(t, affected("retry") == 1 && affected("another") == 0 && affected("original") == 0)
	require(t, strings.Contains(JSON(v["claims"]), "90.1") && strings.Count(JSON(v["audit"]), "完了済み実行が変わりました") == 2)
	rejects(t, func() { call("freeze", freeze) })
	update := Merge(input, Pick(c, "id rev"))
	rejects(t, func() { call("claim", update) })
	update["token"] = v["token"]
	fresh := call("claim", update)
	require(t, Obj(view()["check"])["state"] == "ok" && affected("retry") == 0)
	rejects(t, func() { call("claim", update) })
	a.lib.put(Merge(a.lib.paper(S(ref, "id"), false), M{"archived": true}))
	require(t, strings.Contains(JSON(view()["check"]), "文献を再確認"))
	d.exec("DELETE FROM journal WHERE study='s' AND run='original'")
	v = view()
	require(t, Obj(v["audit"])["state"] == "warn")
	rejects(t, func() { call("freeze", Merge(freeze, M{"review": v["review"]})) })
	require(t, len(Arr(view()["releases"])) == 1)
	tree = makeTree(files{"main.tex": []byte("revised")})
	require(t, strings.Contains(JSON(view()["check"]), "引用部分") && len(Obj(view()["report"])) == 0)
	call("claim", Merge(Pick(fresh, "id rev"), M{"archived": true}))
	require(t, Obj(view()["check"])["state"] == "skip" && bytes.Equal(data, a.releaseZip(id, key)))
	Store(dir+"/pdf.pdf", []byte("%PDF-new"))
	rejects(t, func() { a.releaseZip(id, key) })
}

func TestRerunScope(t *testing.T) {
	idx := runIndex{}
	for _, study := range []string{"a", "b"} {
		for _, run := range []string{"old", "new"} {
			idx.add(M{"study": study, "run": run, "variant": "test"})
		}
	}
	ref := M{"study": "a", "variant": "test"}
	// Several seeds for one method still give one warning for each new run.
	keys := idx.unseen(M{"runs": A{ref, ref}, "seen": A{"a/old"}})
	require(t, len(keys) == 1 && keys[0] == "a/new")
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
