package server

import (
	"bytes"
	"context"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"
)

// Keep Git and prlimit on a trusted system path on NixOS and standard Linux runners.
var systemBin = func() string {
	if Exists("/run/current-system/sw/bin") {
		return "/run/current-system/sw/bin"
	}
	return "/usr/bin"
}()

const cloudPrefix = "https://www.overleaf.com/project/"

func cloudOK(s string) bool {
	return strings.HasPrefix(s, cloudPrefix) && Match("^[a-f0-9]{24}$", strings.TrimPrefix(s, cloudPrefix))
}

func credential(args []string) {
	id := os.Getenv("PAPERS_CLOUD_ID")
	if len(args) != 1 || args[0] != "get" || Take(os.Stdout.Stat()).Mode()&os.ModeNamedPipe == 0 || !cloudOK(cloudPrefix+id) {
		return
	}
	expected := map[string]string{"protocol": "https", "host": "git.overleaf.com", "path": id, "username": "git"}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(Take(io.ReadAll(io.LimitReader(os.Stdin, 65536)))), "\n") {
		k, v, _ := strings.Cut(line, "=")
		if want, ok := expected[k]; ok {
			if v != want || seen[k] {
				return
			}
			seen[k] = true
		}
	}
	if len(seen) != 4 {
		return
	}
	home := os.Getenv("PAPERS_HOME")
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, home+"/.local/share/papers/libsecret/bin/secret-tool", strings.Fields("lookup application papers purpose overleaf-git account personal")...)
	cmd.Env = append(os.Environ(), "HOME="+home)
	b, e := cmd.Output()
	token := strings.TrimRight(string(b), "\r\n")
	if e != nil || len(token) > 4096 || !Match("^[!-~]+$", token) {
		fmt.Print("quit=true\n\n")
		return
	}
	fmt.Print("password=" + token + "\n\n")
}

type repo struct {
	dir, url string
	env      []string
	until    time.Time
}

func remote(cloud string) *repo {
	Check(cloudOK(cloud), "Overleaf Cloud の通常のプロジェクトURLを入力してください")
	id := strings.TrimPrefix(cloud, cloudPrefix)
	dir := Take(os.MkdirTemp("", "papers-git-"))
	return &repo{
		dir,
		"https://git.overleaf.com/" + id,
		[]string{
			"HOME=" + dir,
			"PATH=" + systemBin,
			"LC_ALL=C",
			"XDG_RUNTIME_DIR=" + Runtime(),
			"DBUS_SESSION_BUS_ADDRESS=" + os.Getenv("DBUS_SESSION_BUS_ADDRESS"),
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_TERMINAL_PROMPT=0",
			"GIT_ALLOW_PROTOCOL=https",
			"GIT_CEILING_DIRECTORIES=" + os.TempDir(),
			"PAPERS_HOME=" + Home(),
			"PAPERS_CLOUD_ID=" + id,
			"PAPERS_HELPER=" + Take(os.Executable()),
		},
		time.Now().Add(180 * time.Second),
	}
}

func (r *repo) close() { os.RemoveAll(r.dir) }

func (r *repo) run(input []byte, args ...string) []byte {
	timeout := min(90*time.Second, time.Until(r.until))
	if args[0] == "ls-remote" {
		timeout = min(timeout, 25*time.Second)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	space(r.dir, 0)
	prefix := []string{"--fsize=536870912", "--", systemBin + "/git"}
	for _, cfg := range []string{
		"credential.helper=",
		`credential.helper=!"$PAPERS_HELPER" credential`,
		"credential.username=git",
		"credential.useHttpPath=true",
		"http.followRedirects=false",
		"http.sslVerify=true",
		"core.hooksPath=" + r.dir + "/guard",
		"gc.auto=0",
		"fetch.unpackLimit=1",
		"maintenance.auto=false",
		"user.name=Cairn",
		"user.email=cairn@localhost",
	} {
		prefix = append(prefix, "-c", cfg)
	}
	cmd := exec.CommandContext(ctx, systemBin+"/prlimit", append(prefix, args...)...)
	cmd.Dir = r.dir
	cmd.Env = r.env
	cmd.Stdin = bytes.NewReader(input)
	limit := int64(4 << 20)
	if args[0] == "cat-file" {
		limit = 129 << 20
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	pipe := Take(cmd.StdoutPipe())
	Must(cmd.Start())
	b, e := io.ReadAll(io.LimitReader(pipe, limit+1))
	pipe.Close()
	err := cmd.Wait()
	if e != nil || err != nil || int64(len(b)) > limit {
		s := stderr.String()
		if Match("(?i)told us to quit|could not read Password", s) {
			Fail(423, "個人用キーリングのロックを確認してください")
		}
		if Match("(?i)authentication failed|403|401|not found|denied", s) {
			Fail(409, "Overleaf Cloud のアクセス権と個人用トークンを確認してください")
		}
		if args[0] == "push" {
			Fail(409, "送信結果を確認できません。再送せずに Overleaf Cloud を照合してください")
		}
		Fail(409, "Git の取得または検証に失敗しました。再比較してください")
	}
	return b
}

func (r *repo) head() M {
	b := r.run(nil, "ls-remote", "--refs", r.url, "refs/heads/main", "refs/heads/master")
	m := re(`^([a-f0-9]{40})\trefs/heads/(main|master)\n?$`).FindSubmatch(b)
	Check(m != nil, "Overleaf Cloud の main / master を一つに特定できません")
	return M{"tip": string(m[1]), "branch": string(m[2])}
}

func checkCloud(cloud string) M { r := remote(cloud); defer r.close(); return r.head() }

func oid(s string) string { Check(Match("^[a-f0-9]{40}$", s)); return s }

func (r *repo) hash(b []byte, args ...string) string {
	return oid(strings.TrimSpace(string(r.run(b, args...))))
}

func (r *repo) fetch(d db) (M, M) {
	r.run(nil, "init", "--bare", "-q")
	h := r.head()
	r.run(nil, "fetch", "--no-tags", "--no-recurse-submodules", "--quiet", r.url, "refs/heads/"+S(h, "branch"))
	fresh(r.hash(nil, "rev-parse", "FETCH_HEAD") == h["tip"])
	return h, r.tree(d, S(h, "tip"))
}

func (r *repo) tree(d db, tip string) M {
	b := r.run(nil, "ls-tree", "-rlz", oid(tip))
	Check(utf8.Valid(b))
	rx := re(`^(100644|100755) blob ([a-f0-9]{40}) +(\d+)\t([^\x00-\x1f]+)$`)
	entries := [][]string{}
	var batch strings.Builder
	total := 0
	for _, line := range strings.Split(string(b), "\x00") {
		if line == "" {
			continue
		}
		m := rx.FindStringSubmatch(line)
		Check(m != nil, "リンク・サブモジュール・不正なパスは同期できません")
		total += N(m[3])
		Check(total <= 128<<20 && len(entries) < 3000)
		batch.WriteString(m[2] + "\n")
		entries = append(entries, m)
	}
	raw := r.run([]byte(batch.String()), "cat-file", "--batch")
	f := files{}
	modes := M{}
	for _, m := range entries {
		n := N(m[3])
		k := m[4]
		header := m[2] + " blob " + m[3] + "\n"
		Check(bytes.HasPrefix(raw, []byte(header)) && len(raw) > len(header)+n && f[k] == nil)
		raw = raw[len(header):]
		f[k] = raw[:n]
		modes[k] = m[1]
		raw = raw[n+1:]
	}
	Check(len(raw) == 0)
	return d.manifest(f, modes)
}

func (r *repo) commit(d db, tip string, target M) string {
	r.run(nil, "read-tree", oid(tip))
	var index strings.Builder
	for _, a := range Arr(target["actions"]) {
		action := Obj(a)
		if action["push"] != true {
			continue
		}
		path := S(action, "path")
		validate([]string{path})
		v := Obj(Obj(target["remote"])[path])
		entry := "0 " + strings.Repeat("0", 40)
		if v != nil {
			mode := S(v, "mode")
			Check(one(mode, "100644 100755"))
			entry = mode + " " + r.hash(d.blob(S(v, "hash")), "hash-object", "--no-filters", "-w", "--stdin")
		}
		index.WriteString(entry + "\t" + path + "\x00")
	}
	r.run([]byte(index.String()), "update-index", "-z", "--index-info")
	root := r.hash(nil, "write-tree")
	candidate := r.hash(nil, "commit-tree", root, "-p", tip, "-m", "Sync reviewed manuscript files")
	fresh(digest(r.tree(d, candidate)) == digest(target["remote"]))
	return candidate
}

func (r *repo) push(branch, tip, candidate string) {
	Check(one(branch, "main master"))
	ref := "refs/heads/" + branch
	// Reject a rewind or deletion advertised on the push connection itself.
	guard := fmt.Sprintf(`#!/bin/sh
read -r src local dst remote || exit 1
[ "$local" = "%s" ] && [ "$dst" = "%s" ] && [ "$remote" = "%s" ] || exit 1
if read -r extra; then exit 1; fi
`, oid(candidate), ref, oid(tip))
	Must(os.Mkdir(r.dir+"/guard", 0700))
	Must(os.WriteFile(r.dir+"/guard/pre-push", []byte(guard), 0700))
	r.run(nil, "push", "--porcelain", "--no-follow-tags", "--recurse-submodules=no", r.url, candidate+":"+ref)
}
