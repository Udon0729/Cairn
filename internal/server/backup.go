package server

import (
	"context"
	"database/sql"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func archive(input string, args ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, "python3", append([]string{"-I", "ops/archive.py"}, args...)...)
	c.Stdin = strings.NewReader(input)
	Must(c.Run())
}

func (a *app) backupAll(strict bool) []M {
	saved := []M{}
	for _, p := range a.projects(true) {
		id := S(p, "id")
		func() {
			if !strict {
				defer Guard("snapshot")
			}
			var t tree
			func() {
				defer a.lock(id)()
				t = a.snapshot(id)
				saved = append(saved, Merge(Pick(p, "id name"), M{"hash": t.hash}))
			}()
			if !strict && a.gitMu.TryLock() {
				defer a.gitMu.Unlock()
				a.checkGit(a.git.link(id), t)
			}
		}()
	}
	return saved
}

func (a *app) backupStatus() M {
	busy := !a.backupMu.TryLock()
	if !busy {
		a.backupMu.Unlock()
	}
	return Merge(Obj(load(a.dir+"/backup-status.json", nil)), M{"configured": Exists(a.dir + "/backup.json"), "busy": busy})
}

func (a *app) backup(w http.ResponseWriter, r *http.Request, external bool) any {
	defer exclusive(&a.backupMu)()
	dest := os.TempDir()
	state := a.dir + "/backup-status.json"
	mount := ""
	if external {
		defer func() {
			if err := recover(); err != nil {
				save(state, Merge(Obj(load(state, nil)), M{"failed": Now()}))
				panic(err)
			}
		}()
		mount = S(Obj(load(a.dir+"/backup.json", nil)), "mount")
		Check(mount != "")
		archive("", "mount", mount)
		dest = mount + "/Papers"
		Must(os.MkdirAll(dest, 0700))
		info := Take(os.Lstat(dest))
		Check(info.IsDir() && info.Sys().(*syscall.Stat_t).Uid == uint32(os.Getuid()) && info.Mode().Perm()&0077 == 0)
	}
	stage := Take(os.MkdirTemp(dest, ".papers-"))
	defer os.RemoveAll(stage)
	file := stage + "/archive.zip"
	projects := a.backupAll(true)
	archive(JSON(projects), "create", a.dir, file)
	date := Now()
	name := "papers-" + strings.ReplaceAll(date, ":", "-") + ".zip"
	if !external {
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		http.ServeFile(w, r, file)
		return nil
	}
	archive("", "mount", mount)
	Must(os.Rename(file, dest+"/"+name))
	data := M{"last": date, "count": len(projects), "bytes": Take(os.Stat(dest + "/" + name)).Size()}
	save(state, data)
	return data
}

func (a *app) daily() {
	s := a.backupStatus()
	last, _ := time.Parse(time.RFC3339, S(s, "last"))
	if s["configured"] == true && s["busy"] != true && time.Since(last) >= 24*time.Hour {
		a.backup(nil, nil, true)
	}
}

func restore(root, file string, ce *editor) {
	for _, entry := range Take(os.ReadDir(root)) {
		Check(!Match(`^[a-f0-9]{24}$|\.sqlite|\.sock$|^restore-`, entry.Name()), "Restore requires a fresh, stopped workspace")
	}
	Check(len(ce.projects()) == 0, "Use a new CE account")
	work := Take(os.MkdirTemp(root, "restore-"))
	folder := work + "/data"
	archive("", "unpack", file, folder)
	projects := Arr(Object(load(folder+"/manifest.json", nil))["projects"])
	mapping := map[string]string{}
	log := Take(os.Create(work + "/mapping.jsonl"))
	defer log.Close()
	for _, item := range projects {
		p := Object(item)
		old := S(p, "id")
		checkID(old)
		path := folder + "/" + old
		b := Read(path + "/" + S(p, "source"))
		Check(source(b).hash == p["hash"], "Source hash mismatch")
		id := ce.create(S(p, "name"), b, "", true)
		Check(source(ce.source(id)).hash == p["hash"], "Imported source mismatch")
		mapping[old] = id
		Take(fmt.Fprintln(log, JSON(M{"old": old, "id": id})))
		Must(log.Sync())
		if Exists(path + "/meta.json") {
			save(path+"/meta.json", Merge(meta(path), M{"agent": false, "cloud": ""}))
		}
	}
	remap(folder, mapping)
	for old, id := range mapping {
		Must(os.Rename(folder+"/"+old, root+"/"+id))
	}
	for _, name := range strings.Fields("experiments.sqlite profiles.sqlite library.sqlite") {
		Must(os.Rename(folder+"/"+name, root+"/"+name))
	}
	fmt.Println("Restored. Verify compiler settings and permissions. Recovery files", work)
}

func remap(folder string, mapping map[string]string) {
	change := func(x any) string { return first(mapping[Str(x)], Str(x)) }
	d := openDB(folder, "experiments")
	defer d.query.(*sql.DB).Close()
	profiles := openDB(folder, "profiles")
	defer profiles.query.(*sql.DB).Close()
	d.write(func(tx db) any {
		for _, s := range tx.all("SELECT data FROM studies") {
			s["project"] = change(s["project"])
			s["lab"] = false
			tx.exec("UPDATE studies SET data=? WHERE id=?", JSON(s), s["study"])
		}
		for _, r := range tx.rows("SELECT * FROM desk_items") {
			v := Parse(S(r, "data"))
			if one(S(r, "kind"), "concept proposal") {
				v["shared"] = false
				remapSources(v, change)
			}
			if r["kind"] == "topic" {
				for i, id := range Arr(v["papers"]) {
					Arr(v["papers"])[i] = change(id)
				}
			}
			tx.exec("UPDATE desk_items SET project=?, data=? WHERE id=?", change(r["project"]), JSON(v), r["id"])
		}
		for _, h := range tx.rows("SELECT * FROM exploration_history") {
			v := Parse(S(h, "data"))
			remapSources(v, change)
			tx.exec("UPDATE exploration_history SET data=? WHERE id=? AND rev=?", JSON(v), h["id"], h["rev"])
		}
		for old, id := range mapping {
			tx.exec("UPDATE research_review SET included=? WHERE included=?", id, old)
			tx.exec("UPDATE research_events SET run=? WHERE study IS NULL AND run=?", id, old)
			profiles.exec("UPDATE reports SET project=? WHERE project=?", id, old)
		}
		return nil
	})
}

func remapSources(v M, change func(any) string) {
	for i, key := range Arr(v["sources"]) {
		if id, ok := strings.CutPrefix(Str(key), "paper:"); ok {
			Arr(v["sources"])[i] = "paper:" + change(id)
		}
	}
}
