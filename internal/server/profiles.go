package server

import (
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"math"
	"net/url"
	"strconv"
	"strings"
)

func scope(x M) string {
	a := []string{}
	for _, k := range strings.Fields("venue year track stage") {
		a = append(a, strings.Join(strings.Fields(normalized(fmt.Sprint(x[k]))), " "))
	}
	return JSON(a)
}

func number(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }

func draft(x M) M {
	v := M{
		"venue": text(x, "venue", 120, true),
		"track": text(x, "track", 120, true),
		"year":  x["year"],
		"stage": x["stage"],
	}
	Check(IsInt(x["year"]) && N(x["year"]) >= 1900 && N(x["year"]) <= 9999 && one(S(x, "stage"), "initial revision final rebuttal"))
	rules := Arr(x["rules"])
	Check(len(rules) > 0 && len(rules) <= 30)
	choices := map[string]string{
		"anonymous":       "required identified",
		"paper":           "a4 letter",
		"embedded":        "all",
		"acknowledgments": "forbidden allowed required",
		"appendix":        "forbidden allowed separate",
		"columns":         "one two",
	}
	seen := map[string]bool{}
	out := A{}
	for _, item := range rules {
		r := Object(item)
		k, s := S(r, "kind"), text(r, "value", 500, true)
		key := k
		switch k {
		case "pages", "body", "abstract":
			Check(Match(`^[1-9]\d{0,5}$`, s))
		case "sizeMB", "sizeMiB", "font":
			Check(Match(`^\d{1,6}(?:\.\d{1,4})?$`, s) && number(s) > 0)
			if k == "sizeMiB" {
				key = "sizeMB"
			}
		case "custom":
		default:
			Check(one(s, choices[k]))
		}
		Check(!seen[key] || k == "custom", "同じ条件を複数指定できません")
		seen[key] = true
		link := text(r, "url", 2000, false)
		if link != "" {
			u, e := url.Parse(link)
			Check(e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil, "根拠には公式の HTTPS URL を指定してください")
		}
		out = append(out, M{
			"kind":    k,
			"value":   s,
			"url":     link,
			"section": text(r, "section", 300, false),
			"quote":   text(r, "quote", 1200, false),
			"note":    text(r, "note", 500, false),
		})
	}
	v["rules"] = out
	return v
}

func verified(r M) bool { return S(r, "confirmedAt") != "" && S(r, "confirmedBy") != "" && evidence(r) }

func evidence(r M) bool { return S(r, "url") != "" && S(r, "section") != "" && S(r, "quote") != "" }

func (d db) current(ref M, archived bool) M {
	p := d.get("SELECT data FROM revisions WHERE id=? ORDER BY rev DESC LIMIT 1", S(ref, "id"))
	Check(p != nil && IsInt(ref["rev"]) && N(p["rev"]) == N(ref["rev"]) && (archived || p["archived"] != true), "投稿規定が更新または保管されました。再読み込みして版を選び直してください")
	return p
}

func (d db) profile(x M, user string) any {
	op, ref := S(x, "op"), Obj(x["ref"])
	id := S(ref, "id")
	var p M
	switch op {
	case "list":
		return d.all("SELECT data FROM revisions WHERE (id,rev) IN (SELECT id,max(rev) FROM revisions GROUP BY id) ORDER BY rowid DESC")
	case "suggest":
		v := draft(Parse(S(x, "json")))
		id = ID()
		d.exec("INSERT INTO suggestions VALUES (?,?)", id, JSON(Merge(v, M{"id": id, "date": Now()})))
		return M{"id": id, "pending": true}
	case "inbox":
		return d.all("SELECT data FROM suggestions ORDER BY rowid DESC")
	case "history":
		return d.all("SELECT data FROM revisions WHERE id=? ORDER BY rev DESC", id)
	case "dismiss":
		d.exec("DELETE FROM suggestions WHERE id=?", id)
		return M{}
	case "draft":
		raw := Object(x["data"])
		p = draft(raw)
		if sid := S(raw, "suggestion"); sid != "" {
			proposal := d.get("SELECT data FROM suggestions WHERE id=?", sid)
			Check(proposal != nil && scope(proposal) == scope(p))
			p["fromAgent"] = sid
		}
		if ref != nil {
			old := d.current(ref, false)
			Check(scope(old) == scope(p), "投稿先・年度・投稿区分・段階の変更は別のプロファイルとして作成してください")
			p["rev"] = old["rev"]
		} else {
			Check(d.row("SELECT 1 FROM revisions WHERE scope=?", scope(p)) == nil, "同じ条件のプロファイルが既にあります")
			id = ID()
		}
	case "archive", "restore":
		p = d.current(ref, true)
		Check((p["archived"] == true) == (op == "restore"))
		p["archived"] = op == "archive"
		p["rules"] = draft(p)["rules"]
	case "confirm":
		p = d.current(ref, false)
		indices := Arr(x["indices"])
		rules := Arr(p["rules"])
		Check(len(indices) > 0)
		date := Now()
		for _, i := range indices {
			Check(count(i) && N(i) < len(rules))
			r := Object(rules[N(i)])
			Check(!Has(r, "confirmedAt") && evidence(r), "公式 URL・該当箇所・原文が揃った未確認の条件のみ承認できます")
			r["confirmedAt"] = date
			r["confirmedBy"] = user
		}
	default:
		Fail(400, "Invalid action")
	}
	p = Merge(p, M{"id": id, "rev": N(p["rev"]) + 1, "date": Now(), "user": user, "op": op})
	d.exec("INSERT INTO revisions VALUES(?,?,?,?)", id, p["rev"], scope(p), JSON(p))
	if sid := S(p, "fromAgent"); sid != "" {
		d.exec("DELETE FROM suggestions WHERE id=?", sid)
	}
	return p
}

func (d db) policy(x M) (M, M) {
	anon, ok := x["anonymous"].(bool)
	Check(ok || !Has(x, "anonymous"))
	limit := x["pageLimit"]
	Check(limit == nil || count(limit) && N(limit) > 0 && N(limit) < 10000)
	var p M
	if Has(x, "profile") {
		fields(x, "profile terms")
		p = d.current(Object(x["profile"]), false)
		for _, item := range Arr(p["rules"]) {
			r := Obj(item)
			if verified(r) && r["kind"] == "anonymous" && r["value"] == "required" {
				anon = true
			}
		}
	} else {
		fields(x, "terms pageLimit anonymous")
	}
	terms := text(x, "terms", 500, false)
	if !anon {
		terms = ""
	}
	return M{"terms": terms, "anonymous": anon, "pageLimit": limit}, p
}

func (d db) record(id string, r M) {
	r["key"] = ID()
	d.exec("INSERT INTO reports VALUES(?,?,?)", id, r["key"], JSON(r))
}

func verdict(state, msg string) M { return M{"state": state, "summary": msg} }

func decide(ok bool, s string) M {
	if ok {
		return verdict("ok", s)
	}
	return verdict("error", s)
}

func assess(r, pdf M, size int, anon M) M {
	unknown := verdict("unknown", "検査に必要な PDF 情報がありません")
	if !verified(r) {
		return verdict("unknown", "根拠が未確認のため判定に使用していません")
	}
	if size == 0 {
		return unknown
	}
	pages := N(capture(`(?m)^Pages:\s+(\d+)\s*$`, S(pdf, "info")))
	s := S(r, "value")
	n := number(s)
	switch r["kind"] {
	case "pages":
		if pages == 0 {
			return unknown
		}
		return decide(float64(pages) <= n, fmt.Sprintf("全 %d ページ（参考文献・付録を含む）", pages))
	case "body":
		return verdict("manual", "規定の除外範囲に沿って本文を数えてください")
	case "sizeMB", "sizeMiB":
		unit := 1000000
		if r["kind"] == "sizeMiB" {
			unit = 1 << 20
		}
		return decide(size*10000 <= int(math.Round(n*10000))*unit, fmt.Sprintf("%d bytes", size))
	case "paper":
		sizes := re(`(?m)^Page\s+(\d+) size:\s+([\d.]+) x ([\d.]+) pts`).FindAllStringSubmatch(S(pdf, "sizes"), -1)
		if pages == 0 || len(sizes) != pages {
			return unknown
		}
		w, h := 612., 792.
		if s == "a4" {
			w, h = 595.276, 841.89
		}
		bad := []string{}
		for i, m := range sizes {
			if N(m[1]) != i+1 {
				return unknown
			}
			a, b := number(m[2]), number(m[3])
			if math.Abs(min(a, b)-w) > 1 || math.Abs(max(a, b)-h) > 1 {
				bad = append(bad, m[1])
			}
		}
		if len(bad) > 0 {
			return decide(false, "用紙サイズが異なるページ　"+strings.Join(bad[:min(15, len(bad))], ", "))
		}
		return decide(true, fmt.Sprintf("全 %d ページの寸法が一致（許容差 1 pt）", pages))
	case "embedded":
		lines := strings.Split(strings.TrimSpace(S(pdf, "fonts")), "\n")
		if len(lines) < 3 || !Match(`^name\s+type\s+encoding\s+emb\s+sub\s+uni`, lines[0]) || !strings.HasPrefix(lines[1], "---") {
			return unknown
		}
		missing := 0
		for _, l := range lines[2:] {
			switch capture(`\s(yes|no)\s+(?:yes|no)\s+(?:yes|no)\s+\d+\s+\d+\s*$`, l) {
			case "no":
				missing++
			case "":
				return unknown
			}
		}
		return decide(missing == 0, fmt.Sprintf("%d 件中 %d 件が未埋め込み", len(lines)-2, missing))
	case "anonymous":
		if s != "required" {
			return verdict("manual", "著者と所属の表示を確認してください")
		}
		if one(S(anon, "state"), "manual warn") {
			return Pick(anon, "state summary")
		}
		return unknown
	}
	return verdict("manual", "規定の原文と照らし合わせてください")
}
