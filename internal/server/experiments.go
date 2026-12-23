package server

import (
	. "github.com/Udon0729/Cairn/internal/wire"
	"reflect"
	"strings"
	"time"
)

func slug(s string) string {
	Check(Match("^[a-z0-9][a-z0-9_-]{0,63}$", s), "Invalid study/run ID")
	return s
}

func validateRun(r, prev M) {
	for _, k := range strings.Fields("variant host directory config code log result summary next target reservation hardware command environment datasetVersion digest") {
		limit := 500
		if one(k, "config command environment") {
			limit = 4000
		} else if k == "summary" {
			limit = 3000
		}
		text(r, k, limit, one(k, "variant host directory config") || Has(r, k) && one(k, "code log result digest"))
	}
	if Has(r, "artifacts") {
		a := Arr(r["artifacts"])
		Check(a != nil && len(a) <= 60)
		for _, s := range a {
			text(M{"path": s}, "path", 300, true)
		}
	}
	if Has(r, "digest") {
		Check(Match("^[a-f0-9]{64}$", S(r, "digest")))
	}
	state := S(r, "state")
	Check(one(state, "planned running unverified completed failed cancelled"), "Invalid state")
	if prev != nil && prev["state"] != "planned" {
		for _, k := range strings.Fields("variant directory host config") {
			Check(r[k] == prev[k] && state != "planned", "Use a new run for changed conditions")
		}
		if one(S(prev, "state"), "completed failed cancelled") {
			const frozen = "state code command environment datasetVersion log result started ended expected actual missing exitCode metrics score digest"
			Check(reflect.DeepEqual(Pick(prev, frozen), Pick(r, frozen)), "Evidence is frozen. Use a new run.")
		}
	}
	for _, k := range strings.Fields("expected actual missing") {
		Check(!Has(r, k) || count(r[k]), "Invalid output count")
	}
	Check(!Has(r, "exitCode") || IsInt(r["exitCode"]))
	if Has(r, "score") {
		_, ok := r["score"].(float64)
		Check(ok, "Invalid score")
	}
	if Has(r, "metrics") {
		m := Object(r["metrics"])
		Check(len(m) <= 50)
		for k, v := range m {
			_, ok := v.(float64)
			Check(ok && len([]rune(k)) <= 80 && strings.TrimSpace(k) != "", "Invalid metric")
		}
	}
	var start time.Time
	for _, k := range []string{"started", "ended"} {
		if Has(r, k) {
			t, e := time.Parse(time.RFC3339, S(r, k))
			Check(e == nil, "ISO timestamp with timezone required")
			if k == "started" {
				start = t
			} else {
				Check(!t.Before(start), "End before start")
			}
		}
	}
	switch state {
	case "running":
		Check(Has(r, "started") && Has(r, "log"), "Running needs started and log")
	case "completed":
		Check(IsInt(r["exitCode"]) && N(r["exitCode"]) == 0 && N(r["expected"]) > 0 && r["expected"] == r["actual"] && count(r["missing"]) && N(r["missing"]) == 0, "Check process exit, output counts and missing data")
		Check(Has(r, "started") && Has(r, "ended") && Has(r, "log") && Has(r, "result") && Has(r, "code") && Has(r, "score") && strings.TrimSpace(S(r, "summary")) != "", "Missing completion evidence")
	case "failed", "cancelled":
		Check(strings.TrimSpace(S(r, "summary")) != "" && strings.TrimSpace(S(r, "next")) != "", "Explain failure and next step")
	}
}

func (a *app) batch(d db, x M, actor string) M {
	actions := Arr(x["actions"])
	Check(actor != "web" && len(actions) > 0 && len(actions) <= 100)
	for _, v := range actions {
		m := Object(v)
		Check(one(S(m, "action"), "read create record") && len(JSON(Object(m["data"]))) <= 32768)
	}
	failed := map[string]bool{}
	out := A{}
	for _, v := range actions {
		m := Obj(v)
		op := S(m, "action")
		y := Obj(m["data"])
		study := S(y, "study")
		key := study + "/" + S(y, "run")
		func() {
			defer func() {
				if err := recover(); err != nil {
					f, ok := err.(Fault)
					if !ok {
						panic(err)
					}
					if op == "create" {
						failed[study] = true
					} else if op == "record" {
						failed[key] = true
					}
					out = append(out, M{"status": f.Status, "value": M{"error": f.Message}})
				}
			}()
			Check(op != "record" || !failed[study] && !failed[key], "Earlier change failed. Reconcile and retry.")
			out = append(out, M{"status": 200, "value": a.experiment(d, op, y, actor)})
		}()
	}
	return M{"results": out}
}

func (a *app) experiment(d db, op string, x M, actor string) any {
	web := actor == "web"
	remote := !web && actor != "local"
	if op == "sync" {
		return a.batch(d, x, actor)
	}
	if op == "pulse" && remote {
		Check(count(x["pending"]) && count(x["blocked"]))
		a.peers[actor] = M{"pending": x["pending"], "blocked": x["blocked"], "time": wall()}
		return M{"ok": true}
	}
	if op == "studies" {
		scope := "lab"
		if !remote {
			scope = actor
		}
		studies := d.read(func(tx db, cache M) any {
			return cached(cache, "studies-"+scope, func() []M {
				bound := M{}
				for _, p := range tx.rows("SELECT json_extract(data,'$.study') AS id FROM desk_items WHERE kind='proposal'") {
					bound[S(p, "id")] = true
				}
				studies := []M{}
				for _, s := range tx.all("SELECT data FROM studies ORDER BY rowid DESC") {
					if remote && s["lab"] != true {
						continue
					}
					if !web {
						delete(s, "project")
					}
					if Has(bound, S(s, "study")) {
						tx.showGate(s)
					} else if s["exploration"] == true {
						s["gate"] = "proposal"
					}
					studies = append(studies, s)
				}
				return studies
			})
		})
		v := M{"studies": studies}
		if web {
			v["peers"] = Merge(a.peers)
		}
		return v
	}
	id := slug(S(x, "study"))
	s := d.get("SELECT data FROM studies WHERE id=?", id)
	if op == "create" {
		allowed := "study question dataset metric unit"
		if web {
			allowed += " project lab exploration"
		}
		fields(x, allowed)
		data := M{
			"study":    id,
			"question": text(x, "question", 500, true),
			"dataset":  text(x, "dataset", 250, true),
			"metric":   text(x, "metric", 80, true),
			"unit":     text(x, "unit", 30, false),
			"lab":      remote || web && x["lab"] == true,
			"project":  text(x, "project", 24, false),
			"rev":      1,
		}
		if s != nil {
			Check(!web && (!remote || s["lab"] == true), "Study unavailable or already exists")
			for _, k := range strings.Fields("question dataset metric unit") {
				if data[k] != s[k] {
					conflict(N(s["rev"]))
				}
			}
			return M{"study": id, "rev": s["rev"], "existing": true}
		}
		if !web || x["exploration"] == true {
			data["exploration"] = true
		}
		d.exec("INSERT INTO studies VALUES(?,?)", id, JSON(data))
		return M{"study": id, "rev": 1}
	}
	Check(s != nil && (!remote || s["lab"] == true), "Study unavailable")
	if !web {
		delete(s, "project")
	}
	if web && op == "settings" {
		if x["base"] != s["rev"] {
			conflict(N(s["rev"]))
		}
		_, ok := x["lab"].(bool)
		Check(ok)
		s["project"] = text(x, "project", 24, false)
		s["lab"] = x["lab"]
		s["rev"] = N(s["rev"]) + 1
		d.exec("UPDATE studies SET data=? WHERE id=?", JSON(s), id)
		return s
	}
	if op == "render" || web && op == "chart" {
		if op == "render" {
			d.requirePlan(s, true)
		}
		return results(d, s, x, op)
	}
	if op == "runs" || op == "report" || web && op == "eligible" {
		offset := integer(x, "offset", 0)
		limit, key := 100, "runs"
		if op == "report" {
			limit, key = 20, "entries"
		}
		var rows []M
		if op == "eligible" {
			rows = selected(d, id)
		} else {
			rows = d.all("SELECT data FROM latest WHERE study=? ORDER BY rowid DESC LIMIT ? OFFSET ?", id, limit+1, offset)
		}
		items := []M{}
		for _, r := range rows {
			if len(items) == limit && op != "eligible" {
				break
			}
			v := Pick(r, "run rev state variant host score updated actor summary target")
			if op == "report" {
				v = Merge(v, Pick(r, "next config code command environment datasetVersion hardware directory log result artifacts papers expected actual missing exitCode"))
			} else if Has(r, "summary") {
				v["summary"] = short(S(r, "summary"), 200)
			}
			items = append(items, v)
		}
		if op == "eligible" {
			return items
		}
		d.showGate(s)
		s[key] = items
		s["nextOffset"] = nil
		if len(rows) > limit {
			s["nextOffset"] = offset + limit
		}
		return s
	}
	run := slug(S(x, "run"))
	prev := d.get("SELECT data FROM latest WHERE study=? AND run=?", id, run)
	rev := N(prev["rev"])
	if op == "read" {
		Check(prev != nil, "Unknown run")
		want := integer(x, "revision", rev)
		v := prev
		if want != rev {
			v = d.get("SELECT data FROM journal WHERE study=? AND run=? AND rev=?", id, run, want)
		}
		Check(v != nil, "Unknown revision")
		v["latest"] = rev
		if web && Has(v, "papers") {
			refs := A{}
			for _, ref := range Arr(v["papers"]) {
				p := a.lib.get("SELECT data FROM items WHERE id=?", ref)
				refs = append(refs, M{"id": ref, "title": first(S(p, "title"), "文献を利用できません")})
			}
			v["references"] = refs
		}
		return v
	}
	Check(op == "record" && count(x["base"]), "Specify base revision")
	base := N(x["base"])
	patch := Merge(x)
	for _, k := range []string{"study", "run", "base"} {
		delete(patch, k)
	}
	fields(patch, "variant config host directory code command environment datasetVersion reservation hardware started ended state score metrics exitCode expected actual missing log result digest summary next target artifacts papers")
	Check(len(patch) > 0)
	if base != rev {
		prior := d.get("SELECT patch data FROM journal WHERE study=? AND run=? AND rev=?", id, run, base+1)
		if reflect.DeepEqual(prior, patch) {
			return M{"study": id, "run": run, "rev": base + 1, "latest": rev, "replayed": true}
		}
		conflict(rev)
	}
	if Has(patch, "papers") {
		for _, ref := range distinct(patch["papers"], 30) {
			a.lib.paper(ref, true)
		}
	}
	r := Merge(M{"state": "planned"}, prev, patch, M{"study": id, "run": run, "rev": base + 1, "actor": actor, "updated": Now()})
	validateRun(r, prev)
	if prev == nil && r["state"] == "planned" || r["state"] == "running" && prev["state"] != "running" && prev["state"] != "planned" {
		d.requirePlan(s, false)
	}
	raw := JSON(r)
	d.exec("INSERT INTO journal VALUES (?,?,?,?,?)", id, run, rev+1, raw, JSON(patch))
	d.exec("INSERT OR REPLACE INTO latest VALUES (?,?,?)", id, run, raw)
	if prev["state"] != r["state"] && one(S(r, "state"), "completed failed cancelled unverified") {
		enqueue(d, id, run, rev+1, S(r, "state"))
	}
	return Pick(r, "study run rev state")
}
