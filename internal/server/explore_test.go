package server

import (
	. "github.com/Udon0729/Cairn/internal/wire"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func seedExploration(a *app) M {
	return seedFor(a, "local", nil)
}

func seedFor(a *app, actor string, scope M) M {
	add := func(x M) any {
		return Obj(a.explore(wire(Merge(M{"op": "save", "origin": "録音の照合", "tags": A{"時刻推定"}}, x, scope)), actor))["id"]
	}
	q := add(M{"kind": "question", "title": "字幕のずれを局所化できるか", "value": "修正する区間を減らす", "need": "同期のずれを捉える"})
	other := add(M{"kind": "question", "title": "複数の観測機の時計を校正できるか", "value": "同時発生の判定が変わる", "need": "異なる標本間の整列", "tags": A{"時刻推定", "ドリフト検出"}})
	tool := add(M{"kind": "tool", "title": "区間照合器", "input": "時系列", "capability": "遅延を区間別に測る", "limits": "共通の信号が必要"})
	part := M{"id": tool, "role": "発話と字幕を整列", "other": other, "transfer": "同期信号の遅れを測る", "obstacle": "異なる周期で記録される"}
	return M{"op": "propose", "seed": tool, "question": q, "parts": A{part}, "prior": "固定オフセット補正", "advantage": "局所的な再同期", "baseline": "先頭だけを合わせる", "tradeoff": "計算量が増える", "hypothesis": "時計が遅れる", "prediction": "ずれが線形に増大", "rival": "欠落区間がある", "counter": "一箇所で跳ぶ", "test": "三区間のずれを比較", "negative": "補正不要な区間を特定"}
}

func TestExploreCycle(t *testing.T) {
	a := fixture(t, nil)
	run := func(x M, actor string) M { return wire(Obj(a.explore(wire(x), actor))) }
	local := func(x M) M { return run(x, "local") }
	owner := func(x M) M { return run(x, "web") }
	act := func(op string, x M) M {
		return Obj(a.experiment(a.exp, op, wire(Merge(M{"study": "sync"}, x)), "local"))
	}
	act("create", M{"question": "字幕", "dataset": "dev", "metric": "lag"})
	start := M{"study": "sync", "run": "one", "base": 0, "host": "local", "config": "seed=1", "variant": "shift", "directory": "dir"}
	rejects(t, func() { act("record", start) })
	batch := act("sync", M{"actions": A{M{"action": "record", "data": start}}})
	require(t, N(Obj(Arr(batch["results"])[0])["status"]) == 400)
	rejects(t, func() { act("record", Merge(start, M{"state": "running", "log": "log", "started": Now()})) })
	x := seedExploration(a)
	brief := M{"op": "brief", "seed": x["seed"]}
	b := local(brief)
	require(t, len(Arr(b["matches"])) == 2 && len(Arr(local(M{"op": "brief", "seed": x["question"]})["matches"])) == 1)
	rejects(t, func() { local(x) })
	x["token"] = b["token"]
	rejects(t, func() { local(Merge(x, M{"counter": x["prediction"]})) })
	rejects(t, func() { local(Merge(x, M{"parts": A{Merge(Obj(Arr(x["parts"])[0]), M{"other": x["question"]})}})) })
	require(t, Obj(Arr(b["studies"])[0])["study"] == "sync")
	x["study"], x["studyRev"] = "sync", 1
	rejects(t, func() { local(Merge(x, M{"studyRev": 2})) })
	require(t, len(a.exp.desk("proposal", "")) == 0)
	p := local(x)
	require(t, p["state"] == "active" && act("report", nil)["gate"] == "active")
	rejects(t, func() { local(x) })
	rejects(t, func() { local(M{"op": "decide", "id": p["id"], "rev": 1, "decision": "approved"}) })
	act("record", start)
	act("record", M{"run": "one", "base": 1, "state": "failed", "summary": "入力不足", "next": "時刻を調べる"})
	require(t, act("report", nil)["gate"] == "interpret")
	next := Merge(start, M{"run": "two"})
	rejects(t, func() { act("record", next) })
	inspect := M{"op": "inspect", "plan": p["id"]}
	analysis := M{"op": "interpret", "plan": p["id"], "token": local(inspect)["token"], "outcome": "hypothesis", "title": "局所的なずれ", "assessment": "先頭のみでは不十分", "uncertainty": "マイクの遅れ", "tags": A{"時刻推定"}, "input": "信号", "capability": "誤差の切り分け", "limits": "基準音が必要", "reuse": M{Str(x["seed"]): M{"learned": "区間ごとに誤差が異なる", "next": "別の機器で標準音を比較"}}}
	rejects(t, func() { local(analysis) })
	// Late evidence must always be ingestible, but invalidates the previous reading.
	act("record", Merge(next, M{"code": "abc", "log": "log", "result": "file", "summary": "ok", "expected": 2, "actual": 2, "exitCode": 0, "missing": 0, "started": Now(), "ended": Now(), "score": 3, "state": "completed"}))
	rejects(t, func() { local(analysis) })
	analysis["token"] = local(inspect)["token"]
	rejects(t, func() { local(Merge(analysis, M{"reuse": M{}})) })
	f := local(analysis)
	require(t, f["state"] == "recorded" && f["editor"] == "local" && f["concept"] != nil && act("report", nil)["gate"] == "recorded")
	rejects(t, func() { local(analysis) })
	rejects(t, func() { local(M{"op": "validate", "id": f["id"], "rev": f["rev"], "decision": "approved"}) })
	require(t, len(Arr(local(M{"op": "board"})["items"])) == 4)
	require(t, Obj(local(M{"op": "brief", "seed": f["concept"]})["seed"])["kind"] == "observation")
	act("render", nil)
	act("record", M{"run": "two", "base": 1, "summary": "文脈を追記"})
	rejects(t, func() { act("render", nil) })
	rejects(t, func() { local(analysis) })
	analysis["token"] = local(inspect)["token"]
	local(analysis)
	require(t, len(Arr(owner(M{"op": "board"})["items"])) == 5)
	act("render", nil)
	act("record", Merge(start, M{"run": "three"}))
	act("record", M{"run": "two", "base": 2, "next": "追試"})
	rejects(t, func() { act("render", nil) })
}

func TestExploreBoundary(t *testing.T) {
	a := fixture(t, nil)
	a.until = time.Now().Add(time.Hour)
	topic := a.exp.saveEntry("topic", "", M{"rev": 0}, M{"title": "private topic"})
	v := M{"op": "save", "kind": "metric", "title": "private metric", "origin": "trace", "tags": A{"duration"}, "capability": "measure delay", "input": "sample", "limits": "low resolution", "sources": A{"topic:" + S(topic, "id")}}
	web := func(x M) M { return Obj(a.explore(wire(x), "web")) }
	local := func(x M) M { return Obj(a.explore(wire(x), "local")) }
	item := web(v)
	board := M{"op": "board"}
	require(t, !strings.Contains(JSON(local(board)), "private"))
	edit := Merge(v, M{"id": item["id"], "rev": 1, "shared": true})
	rejects(t, func() { local(edit) })
	web(edit)
	rejects(t, func() { web(edit) })
	require(t, !strings.Contains(JSON(local(board)), S(topic, "id")))
	x := seedExploration(a)
	x["token"] = local(M{"op": "brief", "seed": x["seed"]})["token"]
	p := local(x)
	web(M{"op": "access", "id": x["seed"], "rev": 1, "archived": true})
	rejects(t, func() { local(x) })
	rejects(t, func() {
		web(M{"op": "bind", "id": p["id"], "rev": 1, "study": "sync", "studyRev": 1, "token": x["token"]})
	})
	require(t, !strings.Contains(JSON(local(board)), Str(p["id"])) && len(a.explore(M{"op": "history", "id": item["id"]}, "web").([]M)) == 2)
	for _, actor := range []string{"local", "lab"} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(JSON(M{"op": "explore", "json": JSON(board)})))
		w := httptest.NewRecorder()
		a.agent(actor).ServeHTTP(w, r)
		require(t, (w.Code == 200) == (actor == "local"))
	}
}

func TestExplorationInboxAndCombinations(t *testing.T) {
	a := fixture(t, nil)
	local := func(x M) M { return wire(Obj(a.explore(wire(x), "local"))) }
	agent := func(op string, x M) M {
		return Obj(a.experiment(a.exp, op, wire(Merge(M{"study": "old"}, x)), "lab-a"))
	}
	agent("create", M{"question": "past study", "dataset": "set", "metric": "accuracy"})
	r := M{"run": "trial", "base": 0, "host": "fixture", "directory": "dir", "variant": "trial", "config": "seed=1"}
	rejects(t, func() { agent("record", r) })
	agent("record", Merge(r, M{"state": "cancelled", "summary": "clock skew", "next": "isolate source"}))
	board := M{"op": "board"}
	require(t, len(Arr(local(board)["inbox"])) == 1)
	p := seedExploration(a)
	record := M{"op": "save", "kind": "metric", "title": "区間差分", "input": "時計の差", "origin": "校正中の発見", "capability": "時間変化を測る", "limits": "二つ以上の観測点", "tags": A{"ドリフト検出"}}
	pin := M{"study": "old", "run": "trial", "rev": 1}
	rejects(t, func() { local(Merge(record, M{"evidence": A{Merge(pin, M{"rev": 2})}})) })
	asset := local(Merge(record, M{"evidence": A{pin}}))
	require(t, len(Arr(local(board)["inbox"])) == 0)
	agent("record", M{"run": "trial", "base": 1, "summary": "updated evidence"})
	require(t, len(Arr(local(board)["inbox"])) == 1)
	b := local(M{"op": "brief", "seed": p["seed"]})
	m := Obj(Arr(b["matches"])[0])
	require(t, contains(Obj(m["complements"])["ドリフト検出"], Str(asset["id"])))
	part := Obj(Arr(p["parts"])[0])
	extra := Merge(part, M{"id": asset["id"], "role": "変化率を比較"})
	p["parts"] = A{part, extra}
	p["token"] = b["token"]
	rejects(t, func() { local(p) })
	extra["transfer"] = "温度によるドリフトの比較"
	require(t, len(Obj(local(p)["pins"])) == 4)
	owner := func(x M) M { return wire(Obj(a.explore(wire(x), "web"))) }
	rejects(t, func() { owner(p) })
	p["token"] = owner(M{"op": "brief", "seed": p["seed"]})["token"]
	v := owner(p)
	require(t, v["shared"] == false && len(Arr(local(board)["plans"])) == 1)
	share := M{"op": "share-plan", "id": v["id"], "rev": 1, "shared": true}
	rejects(t, func() { local(share) })
	owner(share)
	require(t, len(Arr(local(board)["plans"])) == 2)
	owner(M{"op": "access", "id": p["seed"], "rev": 1, "shared": false})
	require(t, len(Arr(local(board)["plans"])) == 0)
	rejects(t, func() { owner(Merge(share, M{"rev": 2})) })
}

func TestAutonomousBindingAndLegacyDrafts(t *testing.T) {
	a := fixture(t, nil)
	run := func(x M, actor string) M { return wire(Obj(a.explore(wire(x), actor))) }
	local := func(x M) M { return run(x, "local") }
	web := func(x M) M { return run(x, "web") }
	act := func(study, op string, data M, actor string) M {
		return Obj(a.experiment(a.exp, op, wire(Merge(data, M{"study": study})), actor))
	}
	setup := M{"question": "同期誤差", "dataset": "dev", "metric": "lag"}
	act("manual", "create", setup, "web")
	act("managed", "create", setup, "local")
	x := seedExploration(a)
	b := local(M{"op": "brief", "seed": x["seed"]})
	require(t, len(Arr(b["studies"])) == 1)
	x["token"] = b["token"]
	draft := local(x)
	bind := M{"op": "bind", "id": draft["id"], "rev": 1, "token": x["token"], "study": "managed", "studyRev": 1}
	rejects(t, func() { local(Merge(bind, M{"study": "manual"})) })
	rejects(t, func() { local(Merge(bind, M{"rev": 2})) })
	require(t, a.exp.studyPlan("managed") == nil)
	p := local(bind)
	rejects(t, func() { local(bind) })
	require(t, p["study"] == "managed" && p["state"] == "active")
	act("managed", "record", M{"run": "error", "base": 0, "host": "local", "directory": "d", "variant": "test", "config": "seed=1", "state": "failed", "summary": "clock issue", "next": "isolate"}, "local")
	// Existing human-reviewed plans and unreviewed findings must not need another decision.
	p["state"] = "approved"
	p["reason"] = "owner note"
	a.exp.revise("proposal", p, p, "web")
	a.exp.revise("finding", M{"rev": 0}, M{"plan": p["id"], "state": "pending", "runs": M{"error": 1}, "author": "web", "assessment": "private draft"}, "web")
	inspect := M{"op": "inspect", "plan": p["id"]}
	analysis := M{"op": "interpret", "plan": p["id"], "token": local(inspect)["token"], "outcome": "unclear", "title": "同期誤差", "assessment": "信号を観測できない", "uncertainty": "真のずれが未知", "tags": A{"時刻推定"}, "input": "音源", "capability": "欠落を検出", "limits": "無音に弱い", "reuse": M{Str(x["seed"]): M{"learned": "波形が必要", "next": "別の端末で録音する"}}}
	require(t, local(analysis)["state"] == "recorded")
	shared := JSON(local(M{"op": "board"}))
	require(t, !strings.Contains(shared, "private draft") && !strings.Contains(shared, "owner note"))
	latest := a.exp.studyPlan("managed")
	web(M{"op": "share-plan", "id": p["id"], "rev": latest["rev"], "shared": false})
	rejects(t, func() { local(inspect) })
	require(t, web(inspect)["unread"] == false)
}

func TestLabExploration(t *testing.T) {
	a := fixture(t, nil)
	call := func(actor string, x M) M { return wire(Obj(a.explore(wire(x), actor))) }
	act := func(actor, op, study string, x M) M {
		return wire(Obj(a.experiment(a.exp, op, wire(Merge(M{"study": study}, x)), actor)))
	}
	board := M{"op": "board"}
	setup := M{"question": "同期誤差", "dataset": "dev", "metric": "lag"}
	act("local", "create", "private", setup)
	act("lab-a", "create", "shared", setup)
	row := M{"run": "r", "base": 0, "host": "lab-a", "variant": "base", "directory": "dir", "config": "seed=1"}
	stop := Merge(row, M{"state": "failed", "summary": "private evidence", "next": "fix clock"})
	act("local", "record", "private", stop)
	private := seedExploration(a)
	rejects(t, func() { call("lab-a", M{"op": "brief", "seed": private["seed"]}) })
	rejects(t, func() { seedFor(a, "lab-b", M{"study": "private"}) })
	for _, host := range []string{"lab-a", "lab-b"} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(JSON(M{"op": "explore", "json": JSON(board)})))
		w := httptest.NewRecorder()
		a.agent(host).ServeHTTP(w, r)
		require(t, w.Code == 200 && w.Body.Len() > 0 && !strings.Contains(w.Body.String(), "private") && len(Arr(Parse(w.Body.String())["items"])) == 0)
		for _, op := range []string{"history", "sources", "access", "share-plan", "originals"} {
			rejects(t, func() { call(host, M{"op": op, "id": private["seed"]}) })
		}
	}
	scope := M{"study": "shared"}
	rejects(t, func() {
		seedFor(a, "lab-a", Merge(scope, M{"evidence": A{M{"study": "private", "run": "r", "rev": 1}}}))
	})
	x := seedFor(a, "lab-a", scope)
	brief := M{"op": "brief", "seed": x["seed"]}
	b := call("lab-b", brief)
	require(t, len(Arr(b["studies"])) == 1 && !strings.Contains(JSON(b), "private"))
	x["token"] = b["token"]
	rejects(t, func() { call("lab-a", x) })
	rejects(t, func() { call("lab-b", Merge(x, M{"study": "private", "studyRev": 1})) })
	draft := call("lab-b", x)
	bind := M{"op": "bind", "id": draft["id"], "rev": 1, "study": "shared", "studyRev": 1, "token": call("lab-a", brief)["token"]}
	rejects(t, func() { call("lab-a", Merge(bind, M{"study": "private"})) })
	plan := call("lab-a", bind)
	require(t, plan["state"] == "active")
	act("lab-b", "record", "shared", row)
	act("lab-b", "record", "shared", M{"run": "r", "base": 1, "state": "failed", "summary": "clock", "next": "fix"})
	require(t, len(Arr(call("lab-a", board)["inbox"])) == 1)
	inspect := M{"op": "inspect", "plan": plan["id"]}
	ctx := call("lab-b", inspect)
	require(t, len(Arr(ctx["originals"])) == 3 && len(Arr(ctx["rows"])) == 1)
	analysis := M{"op": "interpret", "plan": plan["id"], "token": ctx["token"], "outcome": "unclear", "title": "同期誤差", "assessment": "信号なし", "uncertainty": "真のずれが未知", "tags": A{"時刻推定"}, "input": "音源", "capability": "欠落を検出", "limits": "無音に弱い", "reuse": M{Str(x["seed"]): M{"learned": "波形が必要", "next": "別の端末で録音する"}}}
	rejects(t, func() { call("lab-a", analysis) })
	f := call("lab-b", analysis)
	require(t, act("lab-a", "report", "shared", nil)["gate"] == "recorded")
	for _, host := range []string{"lab-a", "lab-b", "local"} {
		require(t, strings.Contains(JSON(call(host, board)), Str(f["concept"])))
	}
	act("web", "settings", "shared", M{"base": 1, "lab": false})
	for _, host := range []string{"lab-a", "lab-b"} {
		for _, v := range call(host, board) {
			require(t, len(Arr(v)) == 0)
		}
		rejects(t, func() { call(host, inspect) })
		rejects(t, func() { call(host, brief) })
		rejects(t, func() { call(host, analysis) })
	}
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
