package server

import (
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"strings"
	"unicode"
	"unicode/utf16"
)

func inspect(b []byte, anonymous, format bool) M {
	if len(b) == 0 {
		return nil
	}
	v, failed := attempt(func() any {
		return container(b, `cat >check.pdf
 pdfinfo check.pdf; printf "\000"
 if [ "$2" = true ]; then pdfinfo -f 1 -l 3000 check.pdf | grep "^Page " || :; fi; printf "\000"
 if [ "$2" = true ]; then pdffonts check.pdf; fi; printf "\000"
 if [ "$1" = true ]; then pdftotext -enc UTF-8 check.pdf -; fi`, fmt.Sprint(anonymous), fmt.Sprint(format))
	})
	parts := strings.Split(Str(v), "\x00")
	if failed || len(parts) != 4 {
		return nil
	}
	return M{"info": parts[0], "sizes": parts[1], "fonts": parts[2], "text": parts[3]}
}

func group(title, state, summary string, details []string) M {
	lines := []string{}
	for _, s := range details[:min(len(details), 40)] {
		lines = append(lines, short(s, 260))
	}
	return M{"title": title, "state": state, "summary": summary, "details": lines, "hidden": len(details) - len(lines)}
}

func lines(log string) []string {
	return strings.Split(re(`(?im)^((?:LaTeX|Package|Class)[^\n]{69,})\n([a-z ぁ-鿿])`).ReplaceAllString(log, "$1 $2"), "\n")
}

var pageRE = re(`Output written on .*?\((\d+) page`)

func findings(t tree, o output) M {
	chars, todos := 0, 0
	todo := re(`(?i)\b(?:TODO|FIXME)\b`)
	for k, v := range t.text {
		if Match(`(?i)\.tex$`, k) {
			for _, r := range Str(v) {
				if !unicode.IsSpace(r) {
					chars += utf16.RuneLen(r)
				}
			}
			todos += len(todo.FindAllStringIndex(Str(v), -1))
		}
	}
	result := Merge(diagnostics(o.log, len(o.pdf) > 0), M{"chars": chars, "todos": todos, "pages": nil})
	if m := pageRE.FindStringSubmatch(o.log); m != nil {
		result["pages"] = N(m[1])
	}
	return result
}

func diagnostics(log string, ok bool) M {
	groups := map[string][]M{}
	seen := map[string]M{}
	add := func(level, s string) {
		s = short(s, 260)
		if r := seen[s]; r != nil {
			r["count"] = N(r["count"]) + 1
			return
		}
		if len(groups[level]) >= 50 {
			s = "ほかの項目はエディタのログを確認してください"
			if len(groups[level]) > 50 {
				return
			}
		}
		r := M{"message": s, "level": level, "count": 1}
		seen[s] = r
		groups[level] = append(groups[level], r)
	}
	errRE := re(`(?i)^!|^Missing character:|^(?:LaTeX|Package \S+|Class \S+|pdfTeX|LuaTeX).*?Error:|^.+:\d+: .*Error:`)
	review := re(`(?i)undefined|multiply.defined|^(?:LaTeX(?: Font)?|Package \S+|Class \S+) Warning:|No file .*\.bbl|Please \(re\)run Biber|I didn't find a database entry`)
	box := re(`^Overfull \\[hv]box`)
	for _, l := range lines(log) {
		s := strings.TrimSpace(l)
		switch {
		case errRE.MatchString(s):
			add("error", s)
		case strings.HasPrefix(s, "LaTeX Font Info:"):
			if Match(`(?i)undefined|substitut|replac`, s) {
				add("info", s)
			}
		case box.MatchString(s):
			pt := capture(`\((\d+(?:\.\d+)?)pt too (?:wide|high)\)`, s)
			if pt != "" && number(pt) <= 1 {
				add("minor", s)
			} else {
				add("review", s)
			}
		case review.MatchString(s):
			add("review", s)
		}
	}
	if !ok && len(groups["error"]) == 0 {
		add("error", "コンパイルに失敗しました。エディタでログを確認してください。")
	}
	items := []M{}
	warnings := []string{}
	for _, k := range strings.Fields("error review minor info") {
		for _, r := range groups[k] {
			items = append(items, r)
			if k != "info" {
				warnings = append(warnings, S(r, "message"))
			}
		}
	}
	return M{"diagnostics": items, "warnings": warnings}
}

var placeholder = re(`(?i)^(?:anonymous(?: authors?| submission)?|redacted|withheld(?: for review)?|匿名(?:著者)?|著者名非公開|blind review|none|n/a)?$`)
var contact = re(`(?i)[\w.+-]{1,100}@[\w.-]+\.[a-z]{2,}|\b\d{4}-\d{4}-\d{4}-\d{3}[\dX]\b`)

func keywords(s string) []string {
	set := M{}
	for _, k := range re(`[,、\n]`).Split(s, -1) {
		if k = strings.TrimSpace(k); k != "" {
			set[k] = true
		}
	}
	return keys(set)
}

func state(issues, missing bool, otherwise string) string {
	if issues {
		return "warn"
	}
	if missing {
		return "unknown"
	}
	return otherwise
}

func audit(t tree, o output, policy, pdf M) []M {
	ok := len(o.pdf) > 0
	anon := policy["anonymous"] == true
	reliable := ok && strings.TrimSpace(o.log) != ""
	gen := group("PDF 生成", "ok", "生成成功", nil)
	if !ok {
		gen = group("PDF 生成", "error", "生成失敗。エディタでログを確認してください。", re(`(?m)^.*(?:^!|LaTeX Error|Package .+ Error|^.+:\d+: .+).*`).FindAllString(o.log, 40))
	}
	pages := N(capture(`(?m)^Pages:\s+(\d+)`, S(pdf, "info")))
	if pages == 0 {
		pages = N(capture(pageRE.String(), o.log))
	}
	limit := N(policy["pageLimit"])
	page := group("ページ数", "unknown", "生成した PDF のページ数を確認できません", nil)
	if ok && pages > 0 {
		if limit == 0 {
			page = group("ページ数", "skip", fmt.Sprintf("%d ページ · 上限未設定", pages), nil)
		} else {
			msg := fmt.Sprintf("%d / %d ページ", pages, limit)
			level := "ok"
			if pages > limit {
				msg += fmt.Sprintf("（%d ページ超過）", pages-limit)
				level = "error"
			}
			page = group("ページ数", level, msg, nil)
		}
	}
	refs := M{}
	var boxes, todos, ids, missing []string
	refRE := re(`(?i)\b(?:citation|ref(?:erence)?|label|bibliography)\b.*(?:undefined|multiply defined|not found|missing)|(?:undefined|multiply.defined).*(?:references|citations|labels)|Please \(re\)run Biber|Rerun to get cross-references right|I didn't find a database entry|No file .*\.bbl`)
	box := re(`Overfull \\[hv]box`)
	for _, l := range lines(o.log) {
		if refRE.MatchString(l) {
			refs[strings.TrimSpace(l)] = true
		}
		if box.MatchString(l) {
			boxes = append(boxes, strings.TrimSpace(l))
		}
	}
	tex, omitted := t.filter(`(?i)\.tex$`)
	for _, k := range omitted {
		missing = append(missing, k+" は未検査")
	}
	todo := re(`(?i)\b(?:TODO|FIXME)\b|\\(?:todo|fixme|missingfigure)\b`)
	ack := re(`(?i)\\(?:acks?|acknowledg(?:e)?ments?)\b|\\(?:section\*?|begin)\{(?:acknowledg(?:e)?ments?|謝辞|acks)\}`)
	commands := re(`(?i)\\(author|affil(?:iation)?|address|email|institute|institution|thanks|orcid(?:link|ID)?|pdfauthor)\*?\s*(?:\[[^\]]*\])?\s*\{([^{}]*)(\}?)`)
	for _, k := range keys(tex) {
		rows := strings.Split(S(tex, k), "\n")
		for i, line := range rows {
			loc := fmt.Sprintf("%s:%d　", k, i+1)
			if todo.MatchString(line) {
				todos = append(todos, loc+short(strings.TrimSpace(line), 100))
			}
			if anon {
				active, _, _ := strings.Cut(strings.ReplaceAll(line, `\%`, "  "), "%")
				rows[i] = active
				if contact.MatchString(active) {
					ids = append(ids, loc+"メールアドレスまたは ORCID")
				}
				if ack.MatchString(active) {
					ids = append(ids, loc+"謝辞・研究費の記載を確認")
				}
			}
		}
		if anon {
			body := strings.Join(rows, "\n")
			for _, m := range commands.FindAllStringSubmatchIndex(body, -1) {
				if m[7] == m[6] || !placeholder.MatchString(strings.TrimSpace(body[m[4]:m[5]])) {
					ids = append(ids, fmt.Sprintf("%s:%d　\\%s の内容を確認", k, 1+strings.Count(body[:m[0]], "\n"), body[m[2]:m[3]]))
				}
			}
		}
	}
	msg := "未解決の参照・引用の警告なし"
	if len(refs) > 0 {
		msg = fmt.Sprintf("%d 件の警告", len(refs))
	} else if !reliable {
		msg = "ログを確認できません"
	}
	groups := []M{
		gen,
		page,
		group("参照・引用", state(len(refs) > 0, !reliable, "ok"), msg, keys(refs)),
		group("TODO・FIXME", state(len(todos) > 0, len(omitted) > 0, "ok"), fmt.Sprintf("%d 行（コメントを含む）", len(todos)), append(missing, todos...)),
		group("組版", state(len(boxes) > 0, !reliable, "ok"), fmt.Sprintf("はみ出し %d 件", len(boxes)), boxes),
	}
	if !anon {
		return append(groups, group("匿名化", "skip", "匿名投稿のチェックはオフです", nil))
	}
	info, body := S(pdf, "info"), S(pdf, "text")
	if !placeholder.MatchString(strings.TrimSpace(capture(`(?m)^Author:[ \t]*(.*)$`, info))) {
		ids = append(ids, "PDF メタデータの著者欄に記載があります")
	}
	norm := func(s string) string { return strings.Join(strings.Fields(normalized(s)), "") }
	terms := keywords(S(policy, "terms"))
	normalizedTerms := make([]string, len(terms))
	for i, k := range terms {
		normalizedTerms[i] = norm(k)
	}
	for i, s := range append([]string{info}, strings.Split(body, "\f")...) {
		where := "PDF メタデータ"
		if i > 0 {
			where = fmt.Sprintf("PDF %d ページ", i)
			if contact.MatchString(s) {
				ids = append(ids, where+"　メールアドレスまたは ORCID")
			}
		}
		v := norm(s)
		for j, k := range terms {
			if strings.Contains(v, normalizedTerms[j]) {
				ids = append(ids, where+"　「"+k+"」")
			}
		}
	}
	if strings.TrimSpace(body) == "" {
		missing = append(missing, "PDF の文字を抽出できません。本文を目視で確認してください")
	}
	if info == "" {
		missing = append(missing, "PDF メタデータを確認できません")
	}
	return append(groups, group("匿名化", state(len(ids) > 0, len(missing) > 0, "manual"), fmt.Sprintf("%d 件の候補 · 最終確認は目視で行ってください", len(ids)), append(missing, ids...)))
}

func submission(t tree, x M) []byte {
	opts := options(t, true)
	kind, main := S(x, "kind"), S(x, "main")
	Check(x["hash"] == t.hash && one(kind, "source blind final") && x["confirm"] == true && contains(opts["mains"], main))
	f := files{}
	for _, k := range distinct(x["files"], 3000) {
		Check(contains(opts["files"], k))
		f[k] = t.files[k]
	}
	Check(f[main] != nil)
	if kind == "source" {
		return pack(f)
	}
	blind := kind == "blind"
	policy, _ := db{}.policy(Merge(Pick(x, "terms"), M{"anonymous": blind}))
	Check(!blind || len(keywords(S(policy, "terms"))) > 0, "氏名・所属などの検索語を指定してください")
	for k := range f {
		if !Match(`(?i)\.tex$`, k) {
			continue
		}
		s := S(t.text, k)
		Check(Has(t.text, k) && !strings.Contains(s, "�"))
		prefix := `\def\PapersCameraReady{1}`
		if blind {
			prefix = `\def\PapersAnonymous{1}`
			s = re(`\\author\*?\s*(?:\[[^\]]*\]\s*)?\{(?:[^{}\\]|\\.|\\\n|\{(?:[^{}\\]|\\.)*\})*\}`).ReplaceAllString(s, `\author{Anonymous}`)
		}
		if k == main {
			s = prefix + "\n" + s
		}
		f[k] = []byte(s)
	}
	b := render(f, x)
	if blind {
		g := audit(makeTree(f), output{pdf: b}, policy, inspect(b, true, false))
		last := g[len(g)-1]
		Check(last["state"] == "manual", "匿名性を確認できません。"+short(strings.Join(last["details"].([]string), " / "), 400))
		return pack(files{"anonymous.pdf": b})
	}
	out := files{"camera-ready.pdf": b}
	for k, v := range f {
		out["source/"+k] = v
	}
	return pack(out)
}
