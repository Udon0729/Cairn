package server

import (
	"encoding/json"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"math"
	"strconv"
	"strings"
)

func selected(d db, id string) []M {
	return d.all("SELECT data FROM latest WHERE study=? AND json_extract(data,'$.state')='completed' ORDER BY run", id)
}

func conditions(s string) (any, string) {
	var cfg M
	var seed any
	if json.Unmarshal([]byte(s), &cfg) == nil && cfg != nil {
		seed = cfg["seed"]
		delete(cfg, "seed")
		s = JSON(cfg)
	} else {
		m := re(`(?i)\bseed\s*[:=]\s*(-?\d+)\b`).FindAllStringSubmatchIndex(s, 2)
		if len(m) == 1 {
			i, j := m[0][0], m[0][1]
			if (i == 0 || strings.ContainsAny(s[i-1:i], " \n\t,;")) && (j == len(s) || strings.ContainsAny(s[j:j+1], " \n\t,;")) {
				seed = number(s[m[0][2]:m[0][3]])
				s = s[:i] + "seed" + s[j:]
			}
		}
	}
	if !IsInt(seed) || math.Abs(float64(N(seed))) >= 1<<53 {
		seed = nil
	}
	return seed, s
}

func digest(v any) string { return Hash([]byte(JSON(v))) }

func population(rows []M) string {
	ids := []string{}
	for _, r := range rows {
		ids = append(ids, S(r, "run"))
	}
	return digest(ids)[:32]
}

func aggregate(rows []M, digits int, chart bool) []M {
	groups := map[string][]M{}
	order := []string{}
	for _, r := range rows {
		k := S(r, "variant")
		if chart {
			seed, rest := conditions(S(r, "config"))
			var id any
			if seed == nil || strings.HasSuffix(S(r, "code"), " (dirty)") {
				id = r["run"]
			}
			k = JSON(A{k, r["code"], S(r, "datasetVersion"), S(r, "environment"), rest, id})
		}
		if groups[k] == nil {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	out := []M{}
	for _, k := range order {
		rs := groups[k]
		base := rs[0]
		_, config := conditions(S(base, "config"))
		seen := M{}
		refs := A{}
		mean, ss := 0., 0.
		dup := false
		for i, r := range rs {
			seed, c := conditions(S(r, "config"))
			if len(rs) > 1 {
				Check(seed != nil && config == c && base["code"] == r["code"] && S(r, "datasetVersion") == S(base, "datasetVersion") && S(r, "environment") == S(base, "environment") && !strings.HasSuffix(S(r, "code"), " (dirty)"), "seed・コード版・データ版・依存環境・設定を確認してください")
				if Has(seen, JSON(seed)) {
					dup = true
					Check(chart, "seed が重複しています")
				}
				seen[JSON(seed)] = true
			}
			refs = append(refs, Merge(Pick(r, "run rev score"), M{"seed": seed}))
			value := r["score"].(float64)
			delta := value - mean
			mean += delta / float64(i+1)
			ss += delta * (value - mean)
		}
		if dup {
			for _, r := range rs {
				v := aggregate([]M{r}, digits, true)[0]
				v["duplicate"] = true
				out = append(out, v)
			}
			continue
		}
		Check(math.Abs(mean) < 1e18 && !math.IsInf(ss, 0))
		v := M{
			"variant": base["variant"],
			"refs":    refs,
			"n":       len(rs),
			"mean":    mean,
			"display": fmt.Sprintf("%.*f", digits, mean),
			"best":    false,
			"sd":      nil,
		}
		if len(rs) > 1 {
			v["sd"] = fmt.Sprintf("%.*f", digits, math.Sqrt(max(0, ss)/float64(len(rs)-1)))
		}
		if chart {
			v["code"] = base["code"]
			v["datasetVersion"] = base["datasetVersion"]
			v["environment"] = base["environment"]
			v["config"] = config
			v["duplicate"] = false
		}
		out = append(out, v)
	}
	return out
}

func results(d db, s, x M, op string) any {
	all := selected(d, S(s, "study"))
	if op == "chart" {
		return aggregate(all, 4, true)
	}
	digits := integer(x, "digits", 2)
	dir := first(S(x, "direction"), "none")
	Check(digits <= 6 && one(dir, "min max none"))
	chosen := all
	if x["runs"] != nil {
		chosen = []M{}
		byID := map[string]M{}
		for _, r := range all {
			byID[S(r, "run")] = r
		}
		for _, id := range distinct(x["runs"], 500) {
			Check(byID[id] != nil)
			chosen = append(chosen, byID[id])
		}
	}
	Check(len(chosen) > 0 && len(chosen) <= 500, "完了した実行を1〜500件選んでください")
	rows := aggregate(chosen, digits, false)
	best := rows[0]["mean"].(float64)
	for _, r := range rows {
		v := r["mean"].(float64)
		if dir == "min" && v < best || dir == "max" && v > best {
			best = v
		}
	}
	for _, r := range rows {
		r["best"] = dir != "none" && r["mean"] == best
	}
	v := Merge(Pick(s, "study dataset metric unit"), M{"format": 1, "direction": dir, "digits": digits, "rows": rows, "population": population(all), "total": len(all)})
	v["id"] = digest(v)[:32]
	latexResults(v, rows)
	d.exec("INSERT OR IGNORE INTO outputs VALUES (?,?)", v["id"], JSON(v))
	return v
}

func escape(s string) string {
	Check(!Match(`[\x00-\x1f\x7f]`, s))
	return re(`[\\%$#&{}_~^]`).ReplaceAllStringFunc(s, func(c string) string {
		return first(map[string]string{`\`: `\textbackslash{}`, "^": `\textasciicircum{}`, "~": `\textasciitilde{}`}[c], `\`+c)
	})
}

func latexResults(v M, rows []M) {
	tag := "% papers:" + S(v, "id") + ":"
	unit := escape(S(v, "unit"))
	header := escape(S(v, "metric"))
	if unit != "" {
		header += " (" + unit + ")"
	}
	table := []string{tag + "table", `\begin{table}[htbp]
\centering\small
\begin{tabular}{@{}lrr@{}}
\hline
Method & $n$ & ` + header + ` \\
\hline`}
	figure := []string{tag + "figure", `\begin{figure}[htbp]
\centering\small
\begin{tabular}{@{}l@{\quad}lr@{}}`}
	low, high := 0., 0.
	for _, r := range rows {
		n := r["mean"].(float64)
		low = min(low, n)
		high = max(high, n)
	}
	width := func(n float64) string {
		span := high - low
		if span == 0 {
			span = 1
		}
		return fmt.Sprintf(`%.6f\linewidth`, .38*(math.Abs(n)/span))
	}
	inline := []string{}
	for i, r := range rows {
		name, val := escape(S(r, "variant")), S(r, "display")
		score := val
		if r["best"] == true {
			score = `\textbf{` + val + "}"
		}
		if r["sd"] != nil {
			score += ` $\pm$ ` + S(r, "sd")
		}
		table = append(table, fmt.Sprintf(`%s & %d & %s \\`, name, r["n"], score))
		n := r["mean"].(float64)
		left, right := "", `\rule{`+width(n)+"}{1ex}"
		if n < 0 {
			left, right = right, ""
		}
		figure = append(figure, fmt.Sprintf(`%s & \makebox[%s][r]{%s}\rule{0.4pt}{1.3ex}\makebox[%s][l]{%s} & %s \\`, name, width(low), left, width(high), right, val))
		inline = append(inline, `\mbox{`+val+unit+"} "+tag+"value:"+strconv.Itoa(i))
	}
	v["table"] = strings.Join(append(table, `\hline
\end{tabular}
\caption{`+header+` by method. Values are means with sample SD for multiple seeds.}
\end{table}`, tag+"end"), "\n")
	v["figure"] = strings.Join(append(figure, `\end{tabular}
\caption{Mean `+header+` by method.}
\end{figure}`, tag+"end"), "\n")
	v["inline"] = inline
}

func (d db) insertResult(project string, x M, s string) M {
	id, kind := S(x, "output"), S(x, "kind")
	r := d.get("SELECT data FROM outputs WHERE id=?", id)
	Check(r != nil && one(kind, "table figure both"))
	study := S(r, "study")
	st := d.get("SELECT data FROM studies WHERE id=?", study)
	Check(st["project"] == project)
	d.requirePlan(st, true)
	Check(population(selected(d, study)) == r["population"], "完了した実行が増えました。図表を再生成してください")
	if kind == "both" {
		kind = "table figure"
	}
	var blocks []string
	for _, k := range strings.Fields(kind) {
		Check(!strings.Contains(s, "% papers:"+id+":"+k))
		blocks = append(blocks, S(r, k))
	}
	mark := re(`(?m)^[ \t]*%[ \t]*papers:insert[ \t\r]*$`).FindAllStringIndex(s, -1)
	if len(mark) == 0 {
		mark = re(`(?m)^[ \t]*\\end[ \t]*\{document\}[ \t\r]*(?:%.*)?$`).FindAllStringIndex(s, -1)
		blocks = append(blocks, "")
	}
	Check(len(mark) == 1, "挿入する行に % papers:insert を1か所だけ記入してください")
	i, j := mark[0][0], mark[0][1]
	if blocks[len(blocks)-1] == "" {
		j = i
	}
	return M{"text": s[:i] + strings.Join(blocks, "\n\n") + s[j:], "summary": "実験結果の挿入 · " + study + " · " + S(r, "metric") + " · " + strings.ReplaceAll(kind, " ", " + ")}
}

func (d db) auditResults(t tree) M {
	group, _ := d.scanResults(t, nil)
	return group
}

// Audits report missing evidence. A frozen copy must contain every verified revision.
func (d db) verifyRun(study string, ref M, frozen map[string]M) bool {
	key := fmt.Sprintf("%s/%s@%v", study, ref["run"], ref["rev"])
	run := frozen[key]
	if run == nil {
		run = d.get("SELECT data FROM journal WHERE study=? AND run=? AND rev=?", study, ref["run"], ref["rev"])
	}
	ok := run["state"] == "completed" && run["score"] == ref["score"]
	if frozen != nil {
		Check(ok, "実験の根拠を確認できません")
		frozen[key] = run
	}
	return ok
}

func (d db) scanResults(t tree, frozen map[string]M) (M, map[string]M) {
	seen := map[string]M{}
	tex, omitted := t.filter(`(?i)\.tex$`)
	issues, details := []string{}, []string{}
	links := []M{}
	changed := map[string]bool{}
	total := 0
	rx := re(`% papers:([a-f0-9]{32}):(table|figure|value:(\d+))\s*$`)
	for _, file := range keys(tex) {
		lines := strings.Split(strings.ReplaceAll(S(tex, file), "\r\n", "\n"), "\n")
		for i := 0; i < len(lines); i++ {
			l := lines[i]
			if !strings.Contains(l, "% papers:") || strings.TrimSpace(l) == "% papers:insert" {
				continue
			}
			loc := fmt.Sprintf("%s:%d　", file, i+1)
			m := rx.FindStringSubmatch(l)
			if m == nil {
				issues = append(issues, loc+"図表の識別子・終端を確認してください")
				continue
			}
			id, kind := m[1], m[2]
			r := seen[id]
			if r == nil {
				r = d.get("SELECT data FROM outputs WHERE id=?", id)
				if r == nil {
					issues = append(issues, loc+"対応する実験記録がありません")
					continue
				}
				seen[id] = r
				if population(selected(d, S(r, "study"))) != r["population"] {
					changed[id] = true
				}
				for _, row := range Arr(r["rows"]) {
					for _, item := range Arr(Obj(row)["refs"]) {
						ref := Obj(item)
						if !d.verifyRun(S(r, "study"), ref, frozen) {
							issues = append(issues, loc+"根拠を確認できません · "+S(ref, "run"))
						} else if len(links) < 80 {
							links = append(links, Merge(Pick(r, "study metric"), Pick(ref, "run score"), M{"revision": ref["rev"]}))
						}
					}
				}
			}
			total++
			label := loc + S(r, "study") + " · " + S(r, "metric") + " · " + kind
			if changed[id] {
				issues = append(issues, label+" 完了済み実行が変わりました")
			}
			if m[3] != "" {
				j := N(m[3])
				inline := Arr(r["inline"])
				if j < 0 || j >= len(inline) || !strings.HasSuffix(strings.TrimSpace(l), Str(inline[j])) || Match(`(^|[^\\])%`, strings.TrimSuffix(l, m[0])) {
					issues = append(issues, label+" 本文の値が不一致")
				} else {
					details = append(details, label+" "+S(Obj(Arr(r["rows"])[j]), "display")+S(r, "unit"))
				}
				continue
			}
			block := strings.Split(S(r, kind), "\n")
			for j, want := range block {
				got := ""
				if i+j < len(lines) {
					got = strings.TrimRight(lines[i+j], " \t")
				}
				if got != want {
					pos := 0
					for pos < len(got) && pos < len(want) && got[pos] == want[pos] {
						pos++
					}
					p := max(0, pos-40)
					issues = append(issues, fmt.Sprintf("%s:%d　期待 %s / 原稿 %s", file, i+j+1, short(want[p:], 95), short(got[p:], 95)))
					break
				}
				if j == len(block)-1 {
					details = append(details, label)
				}
			}
			if end := i + len(block) - 1; end < len(lines) && strings.TrimSpace(lines[end]) == "% papers:"+id+":end" {
				i = end
			}
		}
	}
	status := "ok"
	if total == 0 {
		status = "skip"
	}
	summary := fmt.Sprintf("%d 件を照合 · %d 件要確認（識別子のない数値は対象外）", total, len(issues))
	status = state(len(issues) > 0, len(omitted) > 0, status)
	for _, k := range omitted {
		issues = append(issues, k+" は未検査")
	}
	g := group("実験結果の数値", status, summary, append(issues, details...))
	g["links"] = links
	return g, seen
}
