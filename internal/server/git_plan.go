package server

import (
	"bytes"
	"context"
	. "github.com/Udon0729/Cairn/internal/wire"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"
)

func (d db) store(b []byte) string {
	h := Hash(b)
	d.exec("INSERT OR IGNORE INTO objects VALUES(?,?)", h, b)
	return h
}

func (d db) blob(h string) []byte {
	b, ok := d.row("SELECT data FROM objects WHERE hash=?", h)["data"].([]byte)
	Check(ok && Hash(b) == h, "同期データを検証できません")
	return b
}

func (d db) file(v any) []byte { return d.blob(S(Obj(v), "hash")) }

func (d db) files(v M) files {
	f := files{}
	for k, item := range v {
		f[k] = d.file(item)
	}
	return f
}

func (d db) item(b []byte, mode string) M {
	return M{"hash": d.store(b), "size": len(b), "mode": first(mode, "100644")}
}

func (d db) manifest(f files, modes M) M {
	validate(keys(f))
	Check(len(f) <= 3000)
	return d.write(func(tx db) any {
		v := M{}
		size := 0
		for k, b := range f {
			size += len(b)
			Check(size <= 128<<20 && !bytes.HasPrefix(b, []byte("version https://git-lfs.github.com/spec/")))
			v[k] = tx.item(b, S(modes, k))
		}
		return v
	}).(M)
}

func (d db) asText(v any) any {
	if Obj(v) == nil || N(Obj(v)["size"]) > 512<<10 {
		return nil
	}
	b := d.file(v)
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return nil
	}
	return string(b)
}

// Both operations use fixed file names in an empty directory. No project config is loaded.
func gitText(input map[string]string, args ...string) ([]byte, error) {
	dir := Take(os.MkdirTemp("", "papers-text-"))
	defer os.RemoveAll(dir)
	for k, v := range input {
		Must(os.WriteFile(dir+"/"+k, []byte(v), 0600))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, systemBin+"/git", args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"HOME=" + dir,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CEILING_DIRECTORIES=" + os.TempDir(),
	}
	return cmd.Output()
}

func diff(name, a, b string) string {
	if a == b {
		return ""
	}
	data, err := gitText(map[string]string{"before": a, "after": b}, "diff", "--no-index", "--text", "--no-ext-diff", "--no-textconv", "--", "before", "after")
	exit, ok := err.(*exec.ExitError)
	_, patch, found := strings.Cut(string(data), "\n@@ ")
	Check(ok && exit.ExitCode() == 1 && found, "差分を生成できません")
	return "--- " + name + "\n+++ " + name + "\n@@ " + patch
}

func (d db) merge(local, base, remote any) any {
	input := map[string]string{}
	for k, v := range (M{"local": local, "base": base, "remote": remote}) {
		s := d.asText(v)
		if s == nil {
			return nil
		}
		input[k] = Str(s)
	}
	b, err := gitText(input, "merge-file", "-p", "local", "base", "remote")
	if err != nil || len(b) > 1<<20 {
		return nil
	}
	return d.item(b, "")
}

func same(a, b any) bool { return Obj(a)["hash"] == Obj(b)["hash"] }

func (d db) compare(local, remote, base M) A {
	paths := keys(Merge(local, remote, base))
	validate(paths)
	rows := A{}
	budget := 64
	for _, k := range paths {
		l, r, b := local[k], remote[k], base[k]
		selected := Has(base, k)
		kind := "conflict"
		var merged any
		switch {
		case excluded(k):
			kind = "blocked"
		case same(l, r):
			kind = "equal"
		case !selected:
			kind = "new"
		case same(l, b):
			kind = "pull"
		case same(r, b):
			kind = "push"
		case l != nil && r != nil && b != nil && budget > 0:
			budget--
			merged = d.merge(l, b, r)
			if merged != nil {
				kind = "merge"
			}
		}
		rows = append(rows, M{
			"path":     k,
			"kind":     kind,
			"selected": selected,
			"local":    l,
			"remote":   r,
			"base":     b,
			"merge":    merged,
			"script":   Match(`(?i)(^|/)\.?latexmkrc$|(^|/)makefile$|\.lua$`, k),
		})
	}
	return rows
}

func (d db) patch(scan, plan, x M) M {
	row := find(Arr(scan["rows"]), "path", S(x, "path"))
	Check(row != nil && row["kind"] != "blocked")
	parts := Pick(row, "base local remote merge")
	if action := find(Arr(plan["actions"]), "path", row["path"]); action != nil {
		parts = Merge(Pick(row, "local remote"), Pick(action, "target"))
	}
	values := M{}
	for k, item := range parts {
		values[k] = d.asText(item)
	}
	var patch any
	if (row["local"] == nil || values["local"] != nil) && (row["remote"] == nil || values["remote"] != nil) {
		if s := diff("source", Str(values["local"]), Str(values["remote"])); len(s) <= 300000 {
			patch = s
		}
	}
	return M{"text": values, "diff": patch}
}

func (d db) plan(scan, x M) M {
	dir, choices := S(x, "direction"), Arr(x["choices"])
	rows := Arr(scan["rows"])
	Check(one(dir, "push pull both") && len(choices) > 0 && len(choices) <= len(rows))
	local, remote, base := Merge(Obj(scan["local"])), Merge(Obj(scan["remote"])), M{}
	actions, pending, removed := A{}, A{}, A{}
	byPath := map[string]M{}
	for _, v := range rows {
		byPath[S(Obj(v), "path")] = Obj(v)
	}
	for _, v := range choices {
		c := Object(v)
		k, use := S(c, "path"), S(c, "use")
		row := byPath[k]
		delete(byPath, k)
		kind := S(row, "kind")
		Check(row != nil && kind != "blocked")
		var target any
		switch {
		case use == "skip" || one(kind, "pull push") && dir != "both" && dir != kind:
			if row["selected"] == true {
				base[k] = row["base"]
			}
			pending = append(pending, k)
			continue
		case kind == "equal" || kind == "push":
			target = row["local"]
		case kind == "pull":
			target = row["remote"]
		case kind == "merge" && use == "merge":
			target = row["merge"]
		case use == "manual":
			s, ok := c["text"].(string)
			Check(ok && len(s) <= 512<<10 && !strings.ContainsRune(s, 0) && !Match(`(?m)^(?:<<<<<<<|=======|>>>>>>>)(?: |$)`, s))
			target = d.item([]byte(s), "")
		default:
			Check(one(use, "local remote") && (kind != "new" || row[use] != nil), "初回の差分または競合の扱いを指定してください")
			target = row[use]
		}
		pull, push := !same(target, row["local"]), !same(target, row["remote"])
		Check(!(pull && dir == "push" || push && dir == "pull" || one(kind, "conflict merge") && dir != "both"), "この解決には両方向の同期が必要です")
		if pull || push {
			actions = append(actions, M{"path": k, "pull": pull, "push": push, "delete": target == nil, "script": row["script"], "target": target})
			if target == nil {
				delete(local, k)
				delete(remote, k)
			} else {
				if pull {
					local[k] = Merge(Obj(target), M{"mode": "100644"})
				}
				if push {
					remote[k] = Merge(Obj(target), M{"mode": first(S(Obj(row["remote"]), "mode"), "100644")})
				}
			}
		}
		base[k] = target
	}
	Check(len(base) > 0, "同期対象がありません")
	for _, m := range []M{local, remote} {
		size := 0
		for path, v := range m {
			size += N(Obj(v)["size"])
			for i, ch := range path {
				if ch == '/' {
					Check(!Has(m, path[:i]), "ファイルとフォルダが衝突しています")
				}
			}
		}
		Check(len(m) <= 3000 && size <= 128<<20)
	}
	for _, v := range rows {
		r := Obj(v)
		if r["selected"] == true && !Has(base, S(r, "path")) {
			removed = append(removed, r["path"])
		}
	}
	return M{
		"direction": dir,
		"local":     local,
		"remote":    remote,
		"base":      base,
		"actions":   actions,
		"pending":   pending,
		"removed":   removed,
	}
}

func (d db) dependencies(scan M, main string) M {
	Check(contains(Obj(scan["options"])["mains"], main))
	rows := map[string]M{}
	for _, v := range Arr(scan["rows"]) {
		r := Obj(v)
		if r["kind"] != "blocked" {
			rows[S(r, "path")] = r
		}
	}
	paths := []string{main}
	seen, missing := M{main: true}, M{}
	ext := map[string]string{
		"input":             ".tex",
		"include":           ".tex",
		"includegraphics":   ".pdf .png .jpg .jpeg .eps",
		"bibliography":      ".bib",
		"bibliographystyle": ".bst",
		"addbibresource":    ".bib",
		"documentclass":     ".cls",
		"usepackage":        ".sty",
	}
	rx := re(`\\(input|include|includegraphics|bibliography|bibliographystyle|addbibresource|documentclass|usepackage)\s*(?:\[[^\]]*\])?\s*\{([^{}]+)\}`)
	for i := 0; i < len(paths); i++ {
		path := paths[i]
		if !Match(`(?i)\.(tex|sty|cls)$`, path) {
			continue
		}
		for _, side := range []string{"local", "remote"} {
			s := Str(d.asText(rows[path][side]))
			for _, m := range rx.FindAllStringSubmatch(uncomment(s), -1) {
				for _, part := range strings.Split(m[2], ",") {
					k := strings.TrimPrefix(strings.TrimSpace(part), "./")
					found := false
					for _, e := range append([]string{""}, strings.Fields(ext[m[1]])...) {
						f := k + e
						if rows[f] != nil {
							found = true
							if !Has(seen, f) {
								paths = append(paths, f)
								seen[f] = true
							}
							break
						}
					}
					if !found && !one(m[1], "documentclass usepackage bibliographystyle") && len(missing) < 80 {
						missing[short(k, 120)] = true
					}
				}
			}
		}
	}
	return M{"paths": paths, "missing": keys(missing)}
}
