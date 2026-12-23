package server

import (
	"encoding/json"
	push "github.com/SherClockHolmes/webpush-go"
	. "github.com/Udon0729/Cairn/internal/wire"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func enqueue(d db, study, run, rev any, state string) {
	id, now := ID(), wall()
	d.exec("INSERT INTO research_events(id,study,run,rev,state,created) VALUES(?,?,?,?,?,?)", id, study, run, rev, state, now)
	d.exec("INSERT INTO push_queue(event,endpoint,due) SELECT ?,endpoint,? FROM push_devices", id, now)
}

type dashboardEntry struct {
	row    M
	search string
	flags  []string
}

func (d db) dashboardIndex() []dashboardEntry {
	studies := map[string]M{}
	for _, s := range d.all("SELECT data FROM studies") {
		studies[S(s, "study")] = s
	}
	rows := []dashboardEntry{}
	for _, row := range d.rows("SELECT l.data,v.version,v.analyzed,v.included FROM latest l LEFT JOIN research_review v USING(study,run) ORDER BY l.rowid DESC") {
		r := Parse(S(row, "data"))
		s := studies[S(r, "study")]
		vs := []string{}
		for _, k := range strings.Fields("study question dataset metric run host variant target summary next") {
			vs = append(vs, first(S(r, k), S(s, k)))
		}
		analyzed, included := N(row["analyzed"]) != 0, S(s, "project") != "" && s["project"] == row["included"]
		flags := "all " + S(r, "state")
		if r["state"] == "completed" {
			if !analyzed {
				flags += " analysis"
			}
			if !included {
				flags += " manuscript"
			}
		}
		rows = append(rows, dashboardEntry{Merge(Pick(r, "study run variant rev state score updated target next host"), Pick(s, "metric unit question project"), M{"analyzed": analyzed, "included": included, "version": N(row["version"])}), strings.ToLower(strings.Join(vs, " ")), strings.Fields(flags)})
	}
	return rows
}

func (a *app) dashboard(x M) M {
	return a.exp.read(func(tx db, cache M) any {
		index := cached(cache, "dashboard", tx.dashboardIndex)
		return a.dashboardPage(tx, x, index)
	}).(M)
}

func (a *app) dashboardPage(d db, x M, index []dashboardEntry) M {
	start, eventStart := integer(x, "start", 0), integer(x, "eventStart", 0)
	project, host, q, view := text(x, "project", 500, false), text(x, "host", 500, false), strings.ToLower(text(x, "q", 500, false)), first(text(x, "view", 500, false), "all")
	counts := map[string]int{}
	for _, k := range strings.Fields("all running failed unverified analysis manuscript completed planned cancelled") {
		counts[k] = 0
	}
	_, ok := counts[view]
	Check(ok)
	hosts := M{}
	rows := []M{}
	for _, entry := range index {
		r := entry.row
		hosts[S(r, "host")] = true
		if project != "" && first(S(r, "project"), "-") != project || host != "" && r["host"] != host || !strings.Contains(entry.search, q) {
			continue
		}
		match := false
		for _, f := range entry.flags {
			counts[f]++
			match = match || f == view
		}
		if match && counts[view] > start && len(rows) < 30 {
			rows = append(rows, Merge(r))
		}
	}
	// Only visible, completed runs can have a review badge.
	projects := map[string]runIndex{}
	visible := map[string]M{}
	for _, row := range rows {
		project := S(row, "project")
		if row["state"] != "completed" || project == "" {
			continue
		}
		if projects[project] == nil {
			projects[project] = runIndex{}
		}
		row["affected"] = 0
		visible[projects[project].add(row)] = row
	}
	if len(projects) > 0 {
		for _, item := range d.rows(`SELECT project,data FROM desk_items WHERE kind='claim'
		    AND project IN (SELECT value FROM json_each(?)) AND json_extract(data,'$.archived') IS NOT 1`, JSON(keys(projects))) {
			idx := projects[S(item, "project")]
			for _, key := range idx.unseen(Parse(S(item, "data"))) {
				r := visible[key]
				r["affected"] = N(r["affected"]) + 1
			}
		}
	}
	inbox := d.row("SELECT count(*) AS total,count(*) FILTER (WHERE seen=0) AS unread,coalesce(max(seq),0) AS through FROM research_events")
	inbox["notifications"] = d.rows("SELECT * FROM research_events ORDER BY seq DESC LIMIT 10 OFFSET ?", eventStart)
	inbox["eventStart"] = eventStart
	inbox["eventSize"] = 10
	return M{
		"inbox":    inbox,
		"counts":   counts,
		"rows":     rows,
		"hosts":    keys(hosts),
		"peers":    Merge(a.peers),
		"start":    start,
		"pageSize": 30,
	}
}

func (a *app) research(x M) any {
	op := S(x, "op")
	if !one(op, "dashboard review seen open") {
		return a.device(x)
	}
	a.experimentMu.Lock()
	defer a.experimentMu.Unlock()
	if op == "dashboard" {
		return a.dashboard(x)
	}
	v := a.exp.write(func(d db) any {
		if op == "open" {
			r := d.row("UPDATE research_events SET seen=1 WHERE id=? RETURNING study,run,rev", S(x, "id"))
			Check(r != nil, "この通知は見つかりません")
			return r
		}
		if op == "seen" {
			Check(count(x["through"]))
			d.exec("UPDATE research_events SET seen=1 WHERE seq<=?", x["through"])
			return M{"ok": true}
		}
		study, run := S(x, "study"), S(x, "run")
		s := d.get("SELECT data FROM studies WHERE id=?", study)
		r := d.get("SELECT data FROM latest WHERE study=? AND run=?", study, run)
		version := N(d.row("SELECT version FROM research_review WHERE study=? AND run=?", study, run)["version"])
		_, aa := x["analyzed"].(bool)
		_, ii := x["included"].(bool)
		Check(aa && ii && s != nil && r["state"] == "completed")
		Check(s["project"] == x["project"] && r["rev"] == x["rev"] && count(x["version"]) && version == N(x["version"]), "記録が更新されました。再読み込みしてください")
		inc := ""
		if x["included"] == true {
			inc = S(s, "project")
			Check(inc != "")
		}
		d.exec("INSERT OR REPLACE INTO research_review VALUES(?,?,?,?,?)", study, run, version+1, x["analyzed"], inc)
		return M{"version": version + 1}
	})
	a.feed.invalidate(false)
	return v
}

func (d db) vapid() M {
	if m := d.get("SELECT data FROM push_config WHERE id=1"); m != nil {
		return m
	}
	priv, pub, e := push.GenerateVAPIDKeys()
	Must(e)
	d.exec("INSERT OR IGNORE INTO push_config VALUES(1,?)", JSON(M{"publicKey": pub, "privateKey": priv}))
	return d.get("SELECT data FROM push_config WHERE id=1")
}

func endpoint(s string) string {
	u, e := url.Parse(s)
	Check(len(s) <= 4096 && e == nil && u.Scheme == "https" && u.Port() == "" && u.User == nil && u.Fragment == "" && Match(`^(?:fcm\.googleapis\.com|updates\.push\.services\.mozilla\.com|(?:[a-z0-9-]+\.)*push\.apple\.com|(?:[a-z0-9-]+\.)+notify\.windows\.com)$`, u.Host), "このブラウザの通知先には対応していません")
	return u.String()
}

func (a *app) device(x M) M {
	d := a.exp
	url := S(x, "endpoint")
	if url != "" {
		endpoint(url)
	}
	sub := d.get("SELECT data FROM push_devices WHERE endpoint=?", url)
	if x["op"] == "device" {
		return M{"publicKey": d.vapid()["publicKey"], "subscribed": sub != nil}
	}
	Check(url != "")
	switch x["op"] {
	case "subscribe":
		k := Obj(x["keys"])
		Check(Match("^[a-zA-Z0-9_-]{87}$", S(k, "p256dh")) && Match("^[a-zA-Z0-9_-]{22}$", S(k, "auth")))
		d.write(func(tx db) any {
			Check(sub != nil || N(tx.row("SELECT count(*) n FROM push_devices")["n"]) < 20)
			return tx.exec("INSERT INTO push_devices VALUES(?,?) ON CONFLICT(endpoint) DO UPDATE SET data=excluded.data", url, JSON(M{"endpoint": url, "keys": Pick(k, "p256dh auth")}))
		})
	case "unsubscribe":
		d.exec("DELETE FROM push_devices WHERE endpoint=?", url)
	case "test":
		Check(sub != nil && a.deliver(JSON(sub), M{"state": "test"})/100 == 2, "テスト通知を送信できませんでした")
	default:
		Fail(400, "Invalid action")
	}
	return M{"ok": true}
}

func (a *app) deliver(raw string, msg M) int {
	var sub push.Subscription
	Must(json.Unmarshal([]byte(raw), &sub))
	endpoint(sub.Endpoint)
	k := a.exp.vapid()
	resp, e := push.SendNotification([]byte(JSON(msg)), &sub, &push.Options{
		HTTPClient:      &http.Client{Timeout: 10 * time.Second, CheckRedirect: noRedirect},
		TTL:             3600,
		Subscriber:      S(a.config, "origin") + "/papers/",
		VAPIDPublicKey:  S(k, "publicKey"),
		VAPIDPrivateKey: S(k, "privateKey"),
	})
	if e != nil {
		return 0
	}
	resp.Body.Close()
	if resp.StatusCode == 404 || resp.StatusCode == 410 {
		a.exp.exec("DELETE FROM push_devices WHERE endpoint=? AND data=?", sub.Endpoint, raw)
	}
	return resp.StatusCode
}

func (a *app) flush() {
	defer Guard("push")
	if !a.pushMu.TryLock() {
		return
	}
	defer a.pushMu.Unlock()
	d := a.exp
	for _, r := range d.rows("SELECT q.*,d.data,e.state,e.created FROM push_queue q JOIN push_devices d USING(endpoint) JOIN research_events e ON e.id=q.event WHERE q.due<=? ORDER BY q.due LIMIT 16", wall()) {
		ev, url, n := r["event"], r["endpoint"], N(r["attempts"])
		if int(wall())-N(r["created"]) < 3600000 && d.row("SELECT 1 FROM push_queue WHERE event=? AND endpoint=?", ev, url) != nil {
			status := a.deliver(S(r, "data"), Pick(r, "event state"))
			if n < 5 && (status == 0 || status == 429 || status >= 500) {
				d.exec("UPDATE push_queue SET attempts=attempts+1,due=? WHERE event=? AND endpoint=?", wall()+(15000<<n), ev, url)
				continue
			}
		}
		d.exec("DELETE FROM push_queue WHERE event=? AND endpoint=?", ev, url)
	}
}
