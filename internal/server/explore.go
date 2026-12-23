package server

import (
	. "github.com/Udon0729/Cairn/internal/wire"
	"slices"
	"strings"
)

// A brief or inspection must have been issued by this server for this role.
var explorationSession = ID()

func (d db) revise(kind string, x, v M, actor string) M {
	out := d.saveEntry(kind, "", x, Merge(v, M{"editor": actor}))
	d.exec("INSERT INTO exploration_history VALUES(?,?,?)", out["id"], out["rev"], JSON(out))
	return out
}

func canonicalText(s string) string { return normalized(strings.Join(strings.Fields(s), " ")) }

// Reject empty explanations and the same answer copied across different decisions.
func reasons(x M, keys string) M {
	out, seen := M{}, M{}
	for _, k := range strings.Fields(keys) {
		s := text(x, k, 2400, true)
		key := canonicalText(s)
		Check(!Has(seen, key), "説明が重複しています: "+k)
		seen[key] = true
		out[k] = s
	}
	return out
}

func concept(x M) M {
	k := S(x, "kind")
	Check(one(k, "question method tool data metric observation"), "種類を指定してください")
	v := M{"kind": k, "title": text(x, "title", 300, true)}
	keys := "origin input capability limits"
	if k == "question" {
		keys = "origin value need"
	}
	v = Merge(v, reasons(x, keys))
	tags, seen := A{}, M{}
	for _, t := range distinct(x["tags"], 20) {
		tag := canonicalText(text(M{"tag": t}, "tag", 60, true))
		Check(!Has(seen, tag), "タグが重複しています")
		seen[tag] = true
		tags = append(tags, tag)
	}
	Check(len(tags) > 0, "機能のタグを1件以上指定してください")
	v["tags"] = tags
	return v
}

// Private catalog links never cross the agent socket, even for shared concepts.
func (a *app) sources() []M {
	out := []M{}
	for _, p := range a.list("choices", false) {
		out = append(out, M{"key": "paper:" + S(p, "id"), "title": p["name"]})
	}
	for _, p := range a.lib.library("choices", nil, nil, "web").([]M) {
		out = append(out, M{"key": "ref:" + S(p, "id"), "title": p["title"]})
	}
	return out
}

func (d db) sourceList(external []M) []M {
	out := external
	for _, r := range d.rows("SELECT kind,id,project,data FROM desk_items WHERE kind IN ('claim','topic') ORDER BY rowid DESC") {
		out = append(out, M{"key": S(r, "kind") + ":" + S(r, "id"), "project": r["project"], "title": Parse(S(r, "data"))["title"]})
	}
	for _, s := range d.all("SELECT data FROM studies ORDER BY rowid DESC") {
		out = append(out, M{"key": "study:" + S(s, "study"), "title": s["question"]})
	}
	return out
}

func (d db) saveConcept(x M, actor string, external []M) M {
	web := actor == "web"
	allowed := "op kind title origin value need input capability limits tags evidence"
	if web {
		allowed += " id rev shared archived sources labStudy"
	} else if labActor(actor) {
		allowed += " study"
	}
	fields(x, allowed)
	old := d.entry("concept", "", S(x, "id"))
	v := concept(x)
	if labActor(actor) {
		id := slug(S(x, "study"))
		Check(d.get("SELECT data FROM studies WHERE id=?", id)["lab"] == true, "Study unavailable")
		v["labStudy"] = id
	} else if web && Has(x, "labStudy") {
		Check(old != nil && S(old, "labStudy") != "" && old["labStudy"] == x["labStudy"])
		v["labStudy"] = x["labStudy"]
	}
	Check(old == nil || old["kind"] == v["kind"] && old["finding"] == nil, "記録の種類・実験由来の観察は変更できません")
	if Has(x, "evidence") {
		pins := A{}
		seen := M{}
		Check(Arr(x["evidence"]) != nil && len(Arr(x["evidence"])) <= 100)
		for _, raw := range Arr(x["evidence"]) {
			r := Object(raw)
			fields(r, "study run rev")
			id, run := slug(S(r, "study")), slug(S(r, "run"))
			Check(!Has(v, "labStudy") || id == v["labStudy"], "Use evidence from this shared study")
			Check(count(r["rev"]) && !Has(seen, id+"/"+run), "実行と版を確認してください")
			row := d.get("SELECT data FROM journal WHERE study=? AND run=? AND rev=?", id, run, r["rev"])
			Check(one(S(row, "state"), "completed failed cancelled"), "完了・失敗・中止した実行の版を選んでください")
			seen[id+"/"+run] = true
			pins = append(pins, Pick(row, "study run rev state"))
		}
		v["evidence"] = pins
	}
	v["author"] = first(S(old, "author"), actor)
	v["shared"] = !web || x["shared"] == true
	v["archived"] = x["archived"] == true
	if web {
		sources := M{}
		for _, s := range d.sourceList(external) {
			sources[S(s, "key")] = true
		}
		for _, key := range distinct(x["sources"], 100) {
			Check(Has(sources, key) || contains(old["sources"], key), "出典が見つかりません")
		}
		v["sources"] = x["sources"]
	}
	return d.revise("concept", Merge(M{"rev": 0}, x), v, actor)
}

func (d db) evidenceRows(study string) []M {
	rows := []M{}
	for _, r := range d.all("SELECT data FROM latest WHERE study=? AND json_extract(data,'$.state') IN ('completed','failed','cancelled') ORDER BY run", study) {
		rows = append(rows, Pick(r, "run rev state variant summary score next code log result expected actual missing exitCode"))
	}
	return rows
}

func evidencePins(rows []M) M {
	pins := M{}
	for _, r := range rows {
		pins[S(r, "run")] = r["rev"]
	}
	return pins
}

func (d db) studyPlan(study string) M {
	return d.get("SELECT data FROM desk_items WHERE kind='proposal' AND json_extract(data,'$.study')=?", study)
}

func (d db) terminalPins(study string) M {
	pins := M{}
	for _, r := range d.rows("SELECT run,json_extract(data,'$.rev') rev FROM latest WHERE study=? AND json_extract(data,'$.state') IN ('completed','failed','cancelled')", study) {
		pins[S(r, "run")] = r["rev"]
	}
	return pins
}

func (d db) explorationState(study M) string {
	p := d.studyPlan(S(study, "study"))
	if p == nil {
		if study["exploration"] == true {
			return "proposal"
		}
		return ""
	}
	pins := d.terminalPins(S(study, "study"))
	if len(pins) == 0 {
		return "active"
	}
	if JSON(p["interpreted"]) != JSON(pins) {
		return "interpret"
	}
	return "recorded"
}

func (d db) showGate(study M) {
	if state := d.explorationState(study); state != "" {
		study["gate"] = state
	}
}

// Recording observed work stays possible even before interpretation or during offline recovery.
func (d db) requirePlan(study M, publishing bool) {
	state := d.explorationState(study)
	Check(state != "proposal", "検証案を実験に結んでください。Use cairn_explore brief then propose or bind.")
	Check(state != "interpret" && (!publishing || state != "active"), "結果と各要素の転用先を記録してください。Use cairn_explore inspect then interpret.")
}

func (g *explorationIndex) visiblePlan(p M) bool {
	if g.actor == "web" {
		return true
	}
	if g.labStudies != nil && (!labActor(S(p, "author")) || Has(p, "study") && !Has(g.labStudies, S(p, "study"))) {
		return false
	}
	if p["shared"] != true {
		return false
	}
	for id := range Obj(p["pins"]) {
		if g.nodes[id] == nil {
			return false
		}
	}
	return true
}

func stale(p M, nodes map[string]M) bool {
	for id, rev := range Obj(p["pins"]) {
		if nodes[id]["rev"] != rev || nodes[id]["archived"] == true {
			return true
		}
	}
	return false
}

func (d db) concepts(web bool, labStudies M) ([]M, map[string]M) {
	list, index := []M{}, map[string]M{}
	for _, v := range d.desk("concept", "") {
		if !web {
			// Sharing with the local MCP alone never publishes a record to lab hosts.
			if v["shared"] != true || labStudies != nil && !Has(labStudies, S(v, "labStudy")) {
				continue
			}
			delete(v, "sources")
			delete(v, "finding")
		}
		list = append(list, v)
		index[S(v, "id")] = v
	}
	return list, index
}

func (d db) explorationBoard(g *explorationIndex) M {
	web := g.actor == "web"
	items, nodes := g.items, g.nodes
	plans, findings := []M{}, []M{}
	shown := M{}
	for _, p := range d.desk("proposal", "") {
		if !g.visiblePlan(p) {
			continue
		}
		if !web {
			delete(p, "finding")
			delete(p, "reason")
		}
		p["changed"] = stale(p, nodes)
		if p["study"] != nil {
			pins := d.terminalPins(S(p, "study"))
			p["unread"] = len(pins) > 0 && JSON(p["interpreted"]) != JSON(pins)
		}
		shown[S(p, "id")] = true
		plans = append(plans, p)
	}
	for _, f := range d.desk("finding", "") {
		if !web && (!Has(shown, S(f, "plan")) || !labActor(S(f, "author")) && (g.labStudies != nil || f["author"] != "local")) {
			continue
		}
		if !web {
			delete(f, "reason")
			if nodes[S(f, "concept")] == nil {
				delete(f, "concept")
			}
		}
		findings = append(findings, f)
	}
	// Surface terminal results that have not contributed to a visible item yet.
	covered := M{}
	for _, v := range items {
		if v["archived"] == true {
			continue
		}
		for _, r := range Arr(v["evidence"]) {
			covered[S(Obj(r), "study")+"/"+S(Obj(r), "run")+"@"+JSON(Obj(r)["rev"])] = true
		}
	}
	for _, p := range plans {
		for run, rev := range Obj(p["interpreted"]) {
			covered[S(p, "study")+"/"+run+"@"+JSON(rev)] = true
		}
	}
	inbox := []M{}
	for _, r := range d.all(`SELECT data FROM latest
        WHERE (? OR study IN (SELECT id FROM studies WHERE json_extract(data,'$.lab')=1))
        AND json_extract(data,'$.state') IN ('completed','failed','cancelled') AND
        study||'/'||run||'@'||json_extract(data,'$.rev') NOT IN (SELECT value FROM json_each(?))
        ORDER BY rowid DESC LIMIT 100`, g.labStudies == nil, JSON(keys(covered))) {
		inbox = append(inbox, Pick(r, "study run rev state variant summary"))
	}
	out := M{"items": items, "plans": plans, "findings": findings, "inbox": inbox}
	if web {
		out["sources"] = d.sourceList(nil)
		out["providers"] = g.providers
		out["revision"] = g.revision
	}
	return out
}

type explorationIndex struct {
	actor      string
	labStudies M
	items      []M
	nodes      map[string]M
	providers  map[string]A
	revision   string
}

func (d db) explorationIndex(actor string) *explorationIndex {
	var labStudies M
	if labActor(actor) {
		labStudies = M{}
		for _, s := range d.rows("SELECT id FROM studies WHERE json_extract(data,'$.lab')=1") {
			labStudies[S(s, "id")] = true
		}
	}
	items, nodes := d.concepts(actor == "web", labStudies)
	versions := M{}
	for id, v := range nodes {
		versions[id] = v["rev"]
	}
	providers := map[string]A{}
	for _, v := range items {
		if v["archived"] == true || v["kind"] == "question" {
			continue
		}
		for _, tag := range Arr(v["tags"]) {
			if len(providers[Str(tag)]) < 5 {
				providers[Str(tag)] = append(providers[Str(tag)], v["id"])
			}
		}
	}
	return &explorationIndex{actor, labStudies, items, nodes, providers, digest(versions)}
}

func (g *explorationIndex) matches(seed M) []M {
	candidates := make([]M, 0, len(g.items))
	for _, v := range g.items {
		if v["archived"] == true || (seed["kind"] == "question") == (v["kind"] == "question") {
			continue
		}
		q, part := seed, v
		if q["kind"] != "question" {
			q, part = part, q
		}
		common, missing := A{}, A{}
		for _, tag := range Arr(q["tags"]) {
			if contains(part["tags"], Str(tag)) {
				common = append(common, tag)
			} else {
				missing = append(missing, tag)
			}
		}
		complements := M{}
		for _, t := range missing {
			if ids := g.providers[Str(t)]; len(ids) > 0 {
				complements[Str(t)] = ids
			}
		}
		candidates = append(candidates, M{"item": v, "common": common, "missing": missing, "complements": complements})
	}
	slices.SortStableFunc(candidates, func(a, b M) int { return len(Arr(b["common"])) - len(Arr(a["common"])) })
	return candidates
}

func (g *explorationIndex) token(seed string) string {
	v := g.nodes[seed]
	Check(v != nil && v["archived"] != true, "探索の起点を選んでください")
	return digest(A{explorationSession, g.actor, seed, g.revision})
}

func eligibleStudy(s M, actor string) bool {
	return s != nil && (actor == "web" || s["exploration"] == true && (!labActor(actor) || s["lab"] == true))
}

func (d db) availableStudies(actor string) []M {
	studies := []M{}
	for _, s := range d.all("SELECT data FROM studies WHERE id NOT IN (SELECT json_extract(data,'$.study') FROM desk_items WHERE kind='proposal' AND json_extract(data,'$.study') IS NOT NULL) ORDER BY rowid DESC") {
		if eligibleStudy(s, actor) {
			studies = append(studies, Pick(s, "study rev question metric dataset unit"))
		}
	}
	return studies
}

func (a *app) readExploration(actor, op, seed, revision string) any {
	web := actor == "web"
	return a.exp.read(func(d db, cache M) any {
		g := cached(cache, "graph-"+actor, func() *explorationIndex { return d.explorationIndex(actor) })
		if op == "board" {
			return cached(cache, "board-"+actor, func() M { return d.explorationBoard(g) })
		}
		token := g.token(seed)
		studies := cached(cache, "available-"+actor, func() []M { return d.availableStudies(actor) })
		if web && revision != "" {
			Check(revision == g.revision, "探索の記録が変わりました。更新してから再度お試しください")
			return M{"studies": studies, "token": token}
		}
		return M{"seed": g.nodes[seed], "matches": g.matches(g.nodes[seed]), "studies": studies, "token": token}
	})
}

const comparison = "prior advantage baseline tradeoff hypothesis prediction rival counter test negative"

func (d db) propose(x M, actor string, g *explorationIndex) M {
	nodes := g.nodes
	fields(x, "op seed token question parts study studyRev "+comparison)
	seed, q := S(x, "seed"), S(x, "question")
	fresh(x["token"] == g.token(seed), "候補が変わりました。brief を取得し直してください")
	p := reasons(x, comparison)
	pins := M{}
	shared := actor != "web"
	pin := func(id string, question bool) M {
		v := nodes[id]
		Check(v != nil && v["archived"] != true && (v["kind"] == "question") == question, "目的と要素を確認してください")
		pins[id] = v["rev"]
		shared = shared && v["shared"] == true
		return v
	}
	main := pin(q, true)
	parts := Arr(x["parts"])
	Check(len(parts) > 0 && len(parts) <= 12, "要素を1〜12件選んでください")
	selected := A{}
	transfers := M{}
	for _, raw := range parts {
		part := Object(raw)
		fields(part, "id role other transfer obstacle")
		id, other := S(part, "id"), S(part, "other")
		Check(!Has(pins, id), "要素が重複しています")
		pin(id, false)
		alt := pin(other, true)
		Check(canonicalText(S(alt, "title")) != canonicalText(S(main, "title")), "転用先には「検証の目的」と異なる項目を選択してください")
		transfer := canonicalText(S(part, "transfer"))
		Check(!Has(transfers, transfer), "要素ごとに異なる転用方法を記録してください")
		transfers[transfer] = true
		selected = append(selected, Merge(Pick(part, "id other"), reasons(part, "role transfer obstacle")))
	}
	Check(seed == q || Has(pins, seed) && nodes[seed]["kind"] != "question", "起点を含めてください")
	for _, other := range d.desk("proposal", "") {
		if other["state"] == "pending" && other["author"] == actor && other["question"] == q && JSON(other["pins"]) == JSON(pins) && JSON(other["parts"]) == JSON(selected) && JSON(Pick(other, comparison)) == JSON(p) {
			Fail(409, "同じ検証案があります。bind で実験に結んでください")
		}
	}
	p = Merge(p, M{"question": q, "seed": seed, "pins": pins, "parts": selected, "state": "pending", "shared": shared, "author": actor})
	if Has(x, "study") || Has(x, "studyRev") {
		d.attachStudy(p, x, actor)
	}
	return d.revise("proposal", M{"rev": 0}, p, actor)
}

// Bind to the chosen study revision, never infer a target from title similarity.
func (d db) attachStudy(p, x M, actor string) {
	id := slug(S(x, "study"))
	study := d.get("SELECT data FROM studies WHERE id=?", id)
	Check(eligibleStudy(study, actor), "探索対象の実験を選んでください")
	fresh(count(x["studyRev"]) && N(x["studyRev"]) == N(study["rev"]) && d.studyPlan(id) == nil, "実験の設定か割り当てが変わりました。brief を取得し直してください")
	p["study"], p["studyRev"], p["state"] = id, study["rev"], "active"
}

func (d db) bind(x M, actor string, g *explorationIndex) M {
	nodes := g.nodes
	fields(x, "op id rev study studyRev token")
	p := d.entry("proposal", "", S(x, "id"))
	Check(p["state"] == "pending" && g.visiblePlan(p) && (actor == "web" || p["author"] == actor || labActor(actor) && labActor(S(p, "author"))), "利用できる未割当の検証案を選んでください")
	fresh(!stale(p, nodes) && x["token"] == g.token(S(p, "seed")), "起点か候補が変わりました。brief から再検討してください")
	d.attachStudy(p, x, actor)
	return d.revise("proposal", x, p, actor)
}

func (d db) originals(p M) []M {
	originals := []M{}
	for _, id := range keys(Obj(p["pins"])) {
		v := d.get("SELECT data FROM exploration_history WHERE id=? AND rev=?", id, Obj(p["pins"])[id])
		Check(v != nil, "起点の版がありません")
		delete(v, "sources")
		delete(v, "finding")
		originals = append(originals, v)
	}
	return originals
}

func (d db) inspect(p M, actor string) M {
	Check(one(S(p, "state"), "active approved") && S(p, "study") != "", "実験に結んだ検証案を選んでください")
	rows := d.evidenceRows(S(p, "study"))
	pins := evidencePins(rows)
	study := d.get("SELECT data FROM studies WHERE id=?", p["study"])
	return M{"study": Pick(study, "study question dataset metric unit"), "rows": rows, "originals": d.originals(p), "token": digest(A{explorationSession, actor, p["id"], p["rev"], pins}), "unread": len(rows) > 0 && JSON(p["interpreted"]) != JSON(pins)}
}

func (d db) interpret(p, x M, actor string) M {
	fields(x, "op plan token title input capability limits tags outcome assessment uncertainty reuse")
	ctx := d.inspect(p, actor)
	fresh(x["token"] == ctx["token"] && ctx["unread"] == true, "inspect で最新の未解釈の結果を読み直してください")
	outcome := S(x, "outcome")
	Check(one(outcome, "hypothesis rival neither unclear"))
	rows := ctx["rows"].([]M)
	if outcome != "unclear" {
		Check(slices.ContainsFunc(rows, func(r M) bool { return r["state"] == "completed" }), "完了した実行がないため判定は保留してください")
	}
	pins := evidencePins(rows)
	reuse := Object(x["reuse"])
	Check(len(reuse) == len(Arr(p["parts"])), "各要素を個別に検討してください")
	used := M{}
	for _, raw := range Arr(p["parts"]) {
		part := Obj(raw)
		id := S(part, "id")
		result := Object(reuse[id])
		fields(result, "learned next")
		reuse[id] = reasons(result, "learned next")
		next := canonicalText(S(Obj(reuse[id]), "next"))
		Check(!Has(used, next) && next != canonicalText(S(part, "transfer")) && next != canonicalText(S(p, "test")), "転用先での検証方法を要素ごとに記録してください")
		used[next] = true
	}
	v := concept(Merge(x, M{"kind": "observation", "origin": "実験 " + S(p, "study")}))
	f := Merge(reasons(x, "assessment uncertainty"), M{"outcome": outcome, "plan": p["id"], "runs": pins, "reuse": reuse, "observation": v, "author": actor, "state": "pending"})
	// Write the finding, its reusable observation and the exact coverage atomically.
	f = d.revise("finding", M{"rev": 0}, f, actor)
	p["interpreted"], p["finding"] = pins, f["id"]
	d.revise("proposal", p, p, actor)
	obs := Merge(v, M{"sources": A{"study:" + S(p, "study")}, "finding": f["id"], "author": actor, "shared": actor != "web"})
	if labActor(actor) {
		obs["labStudy"] = p["study"]
	}
	f["concept"] = d.revise("concept", M{"rev": 0}, obs, actor)["id"]
	f["state"] = "recorded"
	return d.revise("finding", f, f, actor)
}

func (a *app) explore(x M, actor string) any {
	web, op := actor == "web", S(x, "op")
	Check(web || actor == "local" || slices.Contains(a.labs, actor), "Lab access denied")
	if op == "board" || op == "brief" {
		return a.readExploration(actor, op, S(x, "seed"), S(x, "revision"))
	}
	var external []M
	if web && (op == "sources" || op == "save" && slices.ContainsFunc(Arr(x["sources"]), func(k any) bool { return strings.HasPrefix(Str(k), "paper:") || strings.HasPrefix(Str(k), "ref:") })) {
		external = a.sources()
	}
	changesGate := one(op, "bind interpret") || op == "propose" && Has(x, "study")
	var wait func()
	if changesGate {
		defer func() {
			if wait != nil {
				wait()
			}
		}()
		a.experimentMu.Lock()
		defer a.experimentMu.Unlock()
	}
	result := a.exp.write(func(d db) any {
		if web {
			switch op {
			case "share-plan":
				fields(x, "op id rev shared")
				p := d.entry("proposal", "", S(x, "id"))
				Check(p != nil)
				if x["shared"] == true {
					for _, v := range d.originals(p) {
						Check(v["shared"] == true && d.entry("concept", "", S(v, "id"))["shared"] == true, "起点または候補が非公開の版です")
					}
				}
				p["shared"] = x["shared"] == true
				return d.revise("proposal", x, p, "web")
			case "access":
				fields(x, "op id rev shared archived")
				v := d.entry("concept", "", S(x, "id"))
				Check(v != nil)
				v["shared"] = x["shared"] == true
				v["archived"] = x["archived"] == true
				return d.revise("concept", x, v, "web")
			case "sources":
				return d.sourceList(external)
			case "originals":
				return d.originals(d.entry("proposal", "", S(x, "id")))
			case "history":
				return d.all("SELECT data FROM exploration_history WHERE id=? ORDER BY rev DESC", S(x, "id"))
			}
		}
		switch op {
		case "save":
			return d.saveConcept(x, actor, external)
		case "propose":
			return d.propose(x, actor, d.explorationIndex(actor))
		case "bind":
			return d.bind(x, actor, d.explorationIndex(actor))
		case "inspect", "interpret":
			p := d.entry("proposal", "", S(x, "plan"))
			if !web {
				Check(d.explorationIndex(actor).visiblePlan(p))
			}
			if op == "inspect" {
				return d.inspect(p, actor)
			}
			return d.interpret(p, x, actor)
		}
		Fail(400, "Unknown exploration action")
		return nil
	})
	if changesGate {
		wait = a.feed.invalidate(true)
	}
	return result
}
