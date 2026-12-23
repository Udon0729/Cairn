package server

import (
	. "github.com/Udon0729/Cairn/internal/wire"
	"slices"
	"time"
)

func (d db) link(id string) M {
	if m := d.get("SELECT state data FROM links WHERE id=?", id); m != nil {
		return m
	}
	return M{"id": id, "revision": 0, "base": M{}}
}

func (d db) saveLink(s, job M, old string) {
	d.write(func(tx db) any {
		if old != "" {
			tx.exec("DELETE FROM links WHERE id=?", old)
		}
		if job != nil {
			tx.exec("INSERT OR REPLACE INTO operations VALUES(?,?,?)", job["key"], job["id"], JSON(job))
		}
		var cloud any
		if s["enabled"] == true || s["job"] != nil {
			cloud = s["cloud"]
		}
		return tx.exec("INSERT INTO links VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET cloud=excluded.cloud,state=excluded.state", s["id"], cloud, JSON(s))
	})
}

func (d db) unique(id, cloud string) {
	fresh(d.row("SELECT id FROM links WHERE cloud=? AND id<>?", cloud, id) == nil, "この Overleaf Cloud プロジェクトは別の原稿と連携中です")
}

func (a *app) status(s M) M {
	id := s["id"]
	recent := a.git.all("SELECT json_extract(data,'$.receipt') data FROM operations WHERE (id=? OR json_extract(data,'$.copy')=?) AND json_extract(data,'$.receipt') IS NOT NULL ORDER BY rowid DESC LIMIT 6", id, id)
	v := Merge(Pick(s, "id revision cloud branch last"), M{"enabled": s["enabled"] == true, "count": len(Obj(s["base"])), "recent": recent})
	if j := Obj(s["job"]); j != nil {
		v["operation"] = Pick(j, "key phase copy name started")
	}
	if s["enabled"] == true {
		v["check"] = a.exp.get("SELECT data FROM git_checks WHERE project=? AND baseline=?", id, Obj(s["last"])["key"])
	}
	return v
}

func (a *app) checkGit(s M, t tree) any {
	if s["enabled"] != true || s["job"] != nil {
		return nil
	}
	id, base := S(s, "id"), Obj(s["last"])
	n := 0
	for k, v := range Obj(s["base"]) {
		hash := ""
		if b, ok := t.files[k]; ok {
			hash = Hash(b)
		}
		if hash != S(Obj(v), "hash") {
			n++
		}
	}
	remote, failed := attempt(func() any {
		h := checkCloud(S(s, "cloud"))
		return h["tip"] != base["tip"] || h["branch"] != s["branch"]
	})
	return a.exp.write(func(d db) any {
		old := d.get("SELECT data FROM git_checks WHERE project=? AND baseline=?", id, base["key"])
		if (n != 0 || remote != false) && (old == nil || N(old["local"]) != n || old["remote"] != remote) {
			state := "git"
			if failed {
				state = "gitError"
			}
			enqueue(d, nil, id, nil, state)
		}
		v := M{"local": n, "remote": remote, "checked": wall()}
		d.exec("INSERT OR REPLACE INTO git_checks VALUES(?,?,?)", id, base["key"], JSON(v))
		return v
	})
}

func (a *app) scan(s, p M, open func(string) *repo) M {
	d := a.git
	id, cloud := S(s, "id"), S(p, "cloud")
	Check(cloudOK(cloud) && (s["enabled"] != true || s["cloud"] == cloud), "原稿の詳細でOverleaf Cloud の URL を保存してください")
	d.unique(id, cloud)
	t := a.snapshot(id)
	repo := open(cloud)
	defer repo.close()
	h, other := repo.fetch(d)
	fresh(s["enabled"] != true || s["branch"] == h["branch"])
	local := d.manifest(t.files, nil)
	rows := d.compare(local, other, Obj(s["base"]))
	opts := options(t, false)
	alt := options(makeTree(d.files(other)), false)
	mains := opts["mains"].([]string)
	for _, k := range alt["mains"].([]string) {
		if !slices.Contains(mains, k) {
			mains = append(mains, k)
		}
	}
	opts["mains"] = mains
	opts["main"] = first(S(opts, "main"), S(alt, "main"))
	s["cloud"] = cloud
	s["branch"] = h["branch"]
	delete(s, "plan")
	scan := M{
		"key":      ID(),
		"expires":  time.Now().Add(30 * time.Minute).UnixMilli(),
		"local":    local,
		"remote":   other,
		"tip":      h["tip"],
		"rows":     rows,
		"options":  opts,
		"hash":     t.hash,
		"snapshot": Obj(head(history(a.root(id))))["key"],
	}
	s["scan"] = scan
	d.saveLink(s, nil, "")
	return Merge(a.status(s), Pick(scan, "key tip rows options expires"))
}

func current(m M) bool { return N(m["expires"]) > int(wall()) }

func actions(m M, flag string) int {
	n := 0
	for _, v := range Arr(m["actions"]) {
		if Obj(v)[flag] == true {
			n++
		}
	}
	return n
}

func (a *app) prepare(s, x M) M {
	d := a.git
	scan := Obj(s["scan"])
	main := S(x, "main")
	Check(contains(Obj(scan["options"])["mains"], main) && one(S(x, "compiler"), engines))
	plan := d.plan(scan, x)
	pdfs, cache := M{}, M{}
	for side, flag := range map[string]string{"local": "pull", "remote": "push"} {
		if actions(plan, flag) == 0 {
			continue
		}
		for kind, m := range map[string]M{"before": scan, "after": plan} {
			tree := Obj(m[side])
			hash := digest(tree)
			Check(tree[main] != nil, "メインファイルがありません")
			if !Has(cache, hash) {
				f := d.files(tree)
				if side == "local" && kind == "after" {
					Check(len(pack(f)) <= 32<<20)
				}
				cache[hash] = d.store(render(f, x))
			}
			pdfs[side+"-"+kind] = cache[hash]
		}
	}
	fresh(current(scan))
	plan = Merge(plan, Pick(s, "cloud branch revision"), Pick(x, "main compiler"), Pick(scan, "tip expires"), M{"pdfs": pdfs, "nonce": ID(), "scan": scan["key"]})
	plan["key"] = digest(plan)
	s["plan"] = plan
	d.saveLink(s, nil, "")
	names := keys(Obj(plan["base"]))
	return Merge(Pick(plan, "key expires actions pending removed main compiler direction tip branch cloud"), M{"selected": names, "count": len(names), "pdfs": keys(pdfs)})
}

func (a *app) gitAction(id string, x M, open func(string) *repo) any {
	d := a.git
	op, key := S(x, "op"), S(x, "key")
	if op == "status" {
		return a.status(d.link(id))
	}
	defer exclusive(&a.gitMu)()
	if op == "approve" {
		if old := d.get("SELECT data FROM operations WHERE key=? AND id=?", key, id); old != nil {
			if old["receipt"] != nil {
				return old["receipt"]
			}
			return Pick(old, "key phase copy")
		}
	}
	s := d.link(id)
	job, scan, plan := Obj(s["job"]), Obj(s["scan"]), Obj(s["plan"])
	switch op {
	case "abandon":
		fresh(job != nil && job["key"] == key)
		job["receipt"] = Merge(Pick(job, "key copy id"), M{"phase": "abandoned", "date": Now()})
		clearPlan(s)
		d.saveLink(s, job, "")
		return a.status(s)
	case "disconnect", "cancel":
		fresh(job == nil && count(x["revision"]) && N(x["revision"]) == N(s["revision"]))
		if op == "disconnect" {
			Check(s["cloud"] == x["cloud"])
			d.exec("DELETE FROM links WHERE id=?", id)
			return a.status(d.link(id))
		}
		clearPlan(s)
		d.saveLink(s, nil, "")
		return a.status(s)
	case "switch", "recover":
		fresh(job != nil && job["key"] == key)
	case "compare", "check":
		fresh(job == nil)
	default:
		fresh(job == nil && current(scan), "比較の有効期限が切れました。再比較してください")
		if op == "approve" {
			fresh(plan != nil && plan["key"] == key && current(plan))
			Check(x["cloud"] == s["cloud"] && x["confirm"] == true)
			deletes := distinct(x["deletes"], 3000)
			slices.Sort(deletes)
			want := []string{}
			for _, v := range Arr(plan["actions"]) {
				if Obj(v)["delete"] == true {
					want = append(want, S(Obj(v), "path"))
				}
			}
			slices.Sort(want)
			Check(slices.Equal(want, deletes), "削除を個別に承認してください")
			Check(actions(plan, "script") == 0 || x["scripts"] == true, "ビルド設定の内容を確認してください")
		} else {
			fresh(key == scan["key"])
			switch op {
			case "dependencies":
				return d.dependencies(scan, S(x, "main"))
			case "diff":
				return d.patch(scan, plan, x)
			case "plan":
				return a.prepare(s, x)
			default:
				Fail(400, "Unknown Git operation")
			}
		}
	}
	defer a.lock(id)()
	p := Merge(a.project(id, true), a.settings(id))
	Check(proposal(a.root(id)) == nil, "承認待ちの修正案を先に確認してください")
	if op == "compare" {
		return a.scan(s, p, open)
	}
	if op == "check" {
		result := a.checkGit(s, a.snapshot(id))
		Check(result != nil)
		return result
	}
	repo := open(S(s, "cloud"))
	defer repo.close()
	if op == "approve" {
		return a.applyPlan(s, p, repo)
	}
	if S(job, "copy") == "" && S(job, "name") != "" {
		for _, v := range a.projects(true) {
			if v["name"] == job["name"] {
				Check(job["copy"] == nil, "同名の取り込み先が複数あります")
				job["copy"] = v["id"]
			}
		}
		if job["copy"] != nil {
			d.saveLink(s, job, "")
		}
	}
	return a.verify(s, p, repo, op == "switch")
}

func clearPlan(s M) { delete(s, "job"); delete(s, "scan"); delete(s, "plan") }

func (a *app) applyPlan(s, p M, r *repo) M {
	d := a.git
	id := S(s, "id")
	d.unique(id, S(s, "cloud"))
	scan, plan := Obj(s["scan"]), Obj(s["plan"])
	key := S(plan, "key")
	content := Merge(plan)
	delete(content, "key")
	fresh(digest(content) == key && s["revision"] == plan["revision"] && s["cloud"] == p["cloud"] && plan["scan"] == scan["key"])
	h, remote := r.fetch(d)
	fresh(h["branch"] == s["branch"] && h["tip"] == scan["tip"] && digest(remote) == digest(scan["remote"]))
	fresh(a.snapshot(id).hash == scan["hash"])
	incoming := actions(plan, "pull") > 0
	candidate := ""
	if actions(plan, "push") > 0 {
		candidate = r.commit(d, S(scan, "tip"), plan)
	}
	fresh(current(plan))
	job := M{
		"id":        id,
		"key":       key,
		"phase":     "starting",
		"started":   Now(),
		"author":    a.config["user"],
		"candidate": candidate,
		"scan":      scan,
		"target":    plan,
	}
	if incoming {
		job["name"] = short(S(p, "name"), 65) + " (Git " + short(key, 16) + ")"
	}
	s["job"] = job
	d.saveLink(s, job, "")
	if incoming {
		z := pack(d.files(Obj(plan["local"])))
		Check(len(z) <= 32<<20)
		job["copy"] = a.add(S(job, "name"), "zip", z, "", false)["id"]
		job["phase"] = "created"
		d.saveLink(s, job, "")
		a.checkCopy(job, true)
		job["compiled"] = true
		d.saveLink(s, job, "")
	}
	if candidate != "" {
		head := r.head()
		fresh(head["tip"] == scan["tip"] && head["branch"] == s["branch"])
		if incoming {
			a.checkCopy(job, false)
		}
		fresh(a.snapshot(id).hash == scan["hash"] && current(plan))
		job["phase"] = "publishing"
		d.saveLink(s, job, "")
		r.push(S(s, "branch"), S(scan, "tip"), candidate)
	}
	job["phase"] = "verifying"
	d.saveLink(s, job, "")
	return a.verify(s, p, r, false)
}

func (a *app) checkCopy(job M, compile bool) {
	id := S(job, "copy")
	fresh(id != "")
	defer a.lock(id)()
	a.project(id, true)
	v := a.settings(id)
	fresh(v["agent"] != true && S(v, "cloud") == "" && proposal(a.root(id)) == nil, "取り込み先の設定が変わりました")
	t := a.snapshot(id)
	plan := Obj(job["target"])
	fresh(digest(a.git.manifest(t.files, nil)) == digest(plan["local"]), "取り込み先が予定した内容と異なります")
	if compile {
		a.ce.call(route(id)+"settings", M{"rootDocId": a.ce.document(id, S(plan, "main")), "compiler": engine(S(plan, "compiler"))})
		o := a.ce.compile(id)
		if len(o.pdf) == 0 {
			Fail(422, "取り込み先のコンパイルに失敗しました")
		}
		a.checkSource(id, t)
		saveBuild(a.root(id), t, o)
	}
}

func (a *app) verify(s, p M, r *repo, adopt bool) M {
	d := a.git
	job := Obj(s["job"])
	plan, scan := Obj(job["target"]), Obj(job["scan"])
	fresh(p["cloud"] == s["cloud"])
	head, remote := r.fetch(d)
	fresh(head["branch"] == s["branch"] && digest(remote) == digest(plan["remote"]) && (S(job, "candidate") != "" || head["tip"] == scan["tip"]), "Overleaf Cloud の内容が変更されています。再送せずに保留を解除して再比較してください")
	if S(job, "name") != "" {
		a.checkCopy(job, job["compiled"] != true)
		job["compiled"] = true
	}
	id, copy := S(s, "id"), S(job, "copy")
	fresh(a.snapshot(id).hash == scan["hash"])
	if copy != "" && !adopt {
		job["phase"] = "switch"
		job["observed"] = head["tip"]
		d.saveLink(s, job, "")
		return Pick(job, "key phase copy")
	}
	old := ""
	if adopt {
		fresh(copy != "" && job["phase"] == "switch" && job["observed"] == head["tip"])
		a.checkCopy(job, false)
		s["id"] = copy
		old = id
	}
	s["enabled"] = true
	s["base"] = plan["base"]
	s["revision"] = N(s["revision"]) + 1
	receipt := Merge(Pick(job, "key id copy"), M{
		"date":    Now(),
		"phase":   "verified",
		"tip":     head["tip"],
		"pull":    actions(plan, "pull"),
		"push":    actions(plan, "push"),
		"pending": len(Arr(plan["pending"])),
		"count":   len(Obj(s["base"])),
		"source":  digest(plan["local"]),
	})
	s["last"] = receipt
	job["receipt"] = receipt
	clearPlan(s)
	d.saveLink(s, job, old)
	return receipt
}
