package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"golang.org/x/text/unicode/norm"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

type files = map[string][]byte
type tree struct {
	files files
	text  M
	hash  string
}

func source(b []byte) tree {
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	Check(e == nil && len(z.File) <= 3000, "Invalid ZIP")
	f := files{}
	left := uint64(128 << 20)
	for _, entry := range z.File {
		name := entry.Name
		Check(utf8.ValidString(name) && !strings.HasPrefix(name, "/") && !strings.ContainsAny(name, "\\\x00") && entry.UncompressedSize64 <= left && f[name] == nil)
		for _, part := range strings.Split(name, "/") {
			Check(!one(part, ".. . __proto__ prototype constructor"))
		}
		if strings.HasSuffix(name, "/") {
			continue
		}
		Check(entry.Mode().IsRegular())
		left -= entry.UncompressedSize64
		func() {
			r := Take(entry.Open())
			defer r.Close()
			b, e := io.ReadAll(io.LimitReader(r, int64(entry.UncompressedSize64)+1))
			Check(e == nil && uint64(len(b)) == entry.UncompressedSize64)
			f[name] = b
		}()
	}
	return makeTree(f)
}

func makeTree(f files) tree {
	h := sha256.New()
	txt := M{}
	names := keys(f)
	slices.SortFunc(names, func(a, b string) int { return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b))) })
	for _, k := range names {
		b := f[k]
		h.Write([]byte(JSON(A{k, len(b)})))
		h.Write(b)
		if Match(`(?i)\.(tex|bib|sty|cls|md|txt)$`, k) && len(b) < 1<<20 {
			txt[k] = strings.ToValidUTF8(string(b), "�")
		}
	}
	return tree{f, txt, fmt.Sprintf("%x", h.Sum(nil))}
}

func pack(f files) []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, k := range keys(f) {
		Take(Take(w.Create(k)).Write(f[k]))
	}
	Must(w.Close())
	return b.Bytes()
}

func template(ja bool) []byte {
	class, title, sec := "article", "Untitled", "Introduction"
	if ja {
		class, title, sec = "ltjsarticle", "論文タイトル", "はじめに"
	}
	return pack(files{"main.tex": []byte(fmt.Sprintf(`\documentclass[a4paper]{%s}
\usepackage{amsmath,graphicx}
\title{%s}
\author{}
\date{\today}
\begin{document}
\maketitle
\section{%s}

\end{document}
`, class, title, sec))})
}

func normalized(s string) string { return strings.ToLower(norm.NFKC.String(s)) }

func validate(names []string) {
	Check(len(names) <= 9000)
	seen := map[string]string{}
	for _, path := range names {
		Check(len([]rune(path)) <= 1024 && !Match(`[\x00-\x1f\x7f\\:\x{202a}-\x{202e}\x{2066}-\x{2069}]`, path), "同期できないパスがあります")
		prefix := ""
		for _, p := range strings.Split(path, "/") {
			n := normalized(p)
			Check(p != "" && strings.TrimSpace(p) == p && !strings.ContainsAny(n, "\\/") && !one(n, ". .. __proto__ constructor prototype tostring valueof tolocalestring hasownproperty propertyisenumerable isprototypeof __definegetter__ __definesetter__ __lookupgetter__ __lookupsetter__") && !strings.HasSuffix(p, "."), "曖昧なファイル名があります")
			prefix += "/" + p
			k := normalized(prefix)
			Check(seen[k] == "" || seen[k] == prefix, "ファイル名が衝突しています")
			seen[k] = prefix
		}
	}
}

func excluded(name string) bool { return blocked.MatchString(normalized(name)) }

func (t tree) filter(pattern string) (M, []string) {
	m := M{}
	omitted := []string{}
	rx := re(pattern)
	for _, k := range keys(t.files) {
		if rx.MatchString(k) {
			if v, ok := t.text[k]; ok {
				m[k] = v
			} else {
				omitted = append(omitted, k)
			}
		}
	}
	return m, omitted
}

func capture(rx, s string) string {
	m := re(rx).FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}

func options(t tree, submission bool) M {
	mains, allowed, omit := []string{}, []string{}, []string{}
	names := keys(t.files)
	if submission {
		validate(names)
	}
	for _, name := range names {
		if submission && (excluded(name) || Match(`(?i)(^|/)\.|^papers-preview\.pdf$`, name) || !Match(`(?i)\.(tex|bib|bbl|cls|sty|bst|clo|cfg|def|bbx|cbx|lbx|pdf|eps|png|jpe?g|tikz|pgf|csv|dat|otf|ttf)$`, name)) {
			omit = append(omit, name)
			continue
		}
		allowed = append(allowed, name)
		if Match(`(?i)^[\pL\pN_./ -]+\.tex$`, name) && Match(`\\documentclass\b`, uncomment(S(t.text, name))) {
			mains = append(mains, name)
		}
	}
	main := ""
	if len(mains) > 0 {
		main = mains[0]
	}
	if slices.Contains(mains, "main.tex") {
		main = "main.tex"
	}
	tex := S(t.text, main)
	compiler := strings.ToLower(capture(`(?im)^[ \t]*%\s*!TeX\s+program\s*=\s*(xelatex|lualatex|pdflatex|platex)\b`, tex))
	if Match(`\bplatex\b`, string(t.files["latexmkrc"])) {
		compiler = "platex"
	} else if compiler == "" {
		compiler = "pdflatex"
		if Match(`\\(?:documentclass[^\n]*\{ltj|usepackage[^\n]*\{luatexja)`, tex) {
			compiler = "lualatex"
		}
	}
	v := M{"mains": mains, "main": main, "compiler": compiler}
	if submission {
		v["files"] = allowed
		v["excluded"] = omit
		v["hash"] = t.hash
	}
	return v
}

func uncomment(s string) string { return re(`%.*`).ReplaceAllString(s, "") }

func contains(a any, v string) bool {
	if xs, ok := a.([]string); ok {
		return slices.Contains(xs, v)
	}
	return slices.Contains(Arr(a), any(v))
}

const engines = "platex pdflatex xelatex lualatex"

func render(f files, x M) []byte {
	main, compiler := S(x, "main"), S(x, "compiler")
	Check(one(compiler, engines) && Match(`(?i)^[\pL\pN_./ -]+\.tex$`, main) && f[main] != nil)
	ctx, cancel := context.WithTimeout(context.Background(), 115*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "ops/preview", compiler, main)
	cmd.Stdin = bytes.NewReader(pack(f))
	b, e := cmd.Output()
	if e != nil || !validPDF(b) || len(b) > 64<<20 {
		msg := "メインファイルとコンパイラをご確認ください。"
		if ex, ok := e.(*exec.ExitError); ok {
			lines := re(`(?m)^.*(?:^!|^\./|Error:|not found|^l\.\d+).*`).FindAllString(string(ex.Stderr), 3)
			if len(lines) > 0 {
				msg = short(strings.Join(lines, " "), 300)
			}
		}
		Fail(422, "プレビュー生成に失敗しました。"+msg)
	}
	return b
}

func validPDF(b []byte) bool { return bytes.HasPrefix(b, []byte("%PDF-")) }

func container(stdin []byte, script string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	opts := strings.Fields("run --rm --log-driver=none --pull=never -i --network=none --read-only --user=65534:65534 --cap-drop=all --security-opt=no-new-privileges --memory=512m --pids-limit=32 --timeout=30 -v papers-tex:/usr/local/texlive:ro --entrypoint /bin/sh docker.io/sharelatex/sharelatex:6.3.4 -ec")
	cmd := exec.CommandContext(ctx, ".local/podman/bin/podman", append(append(opts, "cd /tmp\n"+script, "papers"), args...)...)
	cmd.Stdin = bytes.NewReader(stdin)
	r := Take(cmd.StdoutPipe())
	Must(cmd.Start())
	b, e := io.ReadAll(io.LimitReader(r, 24<<20))
	r.Close()
	err := cmd.Wait()
	if err != nil || e != nil || len(b) >= 24<<20 {
		Fail(422, "PDF の処理に失敗しました")
	}
	return string(b)
}

func validLine(m M, f string, n any) bool {
	return Has(m, f) && IsInt(n) && N(n) > 0 && N(n) <= strings.Count(S(m, f), "\n")+1
}

func locate(data []byte, files, x M) M {
	var q string
	if Has(x, "file") {
		f := S(x, "file")
		Check(!strings.ContainsAny(f, "\n\r\x00") && validLine(files, f, x["line"]))
		q = fmt.Sprintf("view\n%d:0:%s\n", N(x["line"]), f)
	} else {
		p := N(x["page"])
		u, ok := x["x"].(float64)
		v, ok2 := x["y"].(float64)
		Check(IsInt(x["page"]) && p > 0 && p < 100000 && ok && ok2 && u >= 0 && v >= 0 && u < 100000 && v < 100000)
		q = fmt.Sprintf("edit\n%d:%.3f:%.3f:output.pdf\n", p, u, v)
	}
	out := container(append([]byte(q), data...), `IFS= read -r mode
 IFS= read -r input
 cat >output.synctex.gz
 touch output.pdf
 if [ "$mode" = view ]; then synctex view -i "$input" -o output.pdf
 else synctex edit -o "$input"; fi`)
	get := func(k string) string { return capture("(?m)^"+k+":(.*)$", out) }
	const miss = "対応する位置が見つかりません。近くの本文を選択してください。"
	if path := get("Input"); path != "" {
		f := re(`(^|/)\./`).ReplaceAllString(re(`^/var/lib/overleaf/data/compiles/[^/]+/`).ReplaceAllString(path, ""), "$1")
		n := N(get("Line"))
		Check(validLine(files, f, n), miss)
		return M{"file": f, "line": n}
	}
	num := func(k string) float64 {
		v, e := strconv.ParseFloat(get(k), 64)
		Check(e == nil && v > -1e9 && v < 1e9, miss)
		return v
	}
	p := N(get("Page"))
	Check(p > 0, miss)
	return M{"page": p, "x": num("h"), "y": num("v") - num("H"), "width": num("W"), "height": num("H")}
}

var blocked = re(`(?:^|/)(?:\.git[^/]*|\.svn|\.hg|\.env[^/]*|\.ssh|\.aws|\.netrc|\.npmrc|\.config|\.vscode|\.idea|\.claude|\.codex|\.agents|node_modules|secrets?|credentials?|private|raw|data|results?|runs?|experiments?|build|dist|out|cache|__pycache__)(?:/|$)|(?:^|/)(?:id_(rsa|ed25519)|(?:.*[-_.])?(?:gittoken\w*|token|password|credentials?|secret|api[-_]?key)(?:[._-].*)?|agents\.md|claude\.md|output\.pdf)$|\.(?:key|pem|p12|pfx|sqlite3?|db|aux|fls|out|log|blg|synctex(?:\.gz)?|fdb_latexmk|toc|dvi|xdv|zip|tar|gz|bak|swp|exe|sh|js|py|pl)$`)
