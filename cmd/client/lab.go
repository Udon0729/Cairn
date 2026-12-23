package main

import (
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type client struct {
	*transport
	root, host, queue string
}

func newLab(root, host, socket string) *client {
	q := root + "/outbox/" + host
	Must(os.MkdirAll(q, 0700))
	return &client{connect(socket), root, host, q}
}

func exp(action string, data any) M {
	return M{"op": "experiment", "action": action, "json": JSON(data)}
}

func (c *client) list() []string {
	files := []string{}
	for _, f := range Take(os.ReadDir(c.queue)) {
		if f.Type().IsRegular() && Match(`^\d+-[a-f0-9]{64}\.(json|blocked)$`, f.Name()) {
			files = append(files, f.Name())
		}
	}
	return files
}

func (c *client) pending() A {
	out := A{}
	for _, name := range c.list() {
		b, e := os.ReadFile(c.queue + "/" + name)
		if os.IsNotExist(e) {
			continue
		}
		Must(e)
		item := Parse(string(b))
		m := Obj(item["msg"])
		x := Pick(Parse(S(m, "json")), "study run base")
		x["name"] = name
		x["action"] = m["action"]
		if Has(item, "error") {
			x["error"] = item["error"]
		}
		out = append(out, x)
	}
	return out
}

func (c *client) flush() M {
	var files []string
	actions := A{}
	size := 0
	for _, name := range c.list() {
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		path := c.queue + "/" + name
		data := Read(path)
		size += len(data)
		if size > 450*1024 || len(files) >= 40 {
			break
		}
		msg := Object(Parse(string(data))["msg"])
		Check(msg["action"] == "record" || msg["action"] == "create")
		files = append(files, path)
		actions = append(actions, M{"action": msg["action"], "data": Parse(S(msg, "json"))})
	}
	if len(files) > 0 {
		r := c.post(exp("sync", M{"actions": actions}), "", "")
		results := Arr(Obj(r.Value)["results"])
		if r.Status == 200 && len(results) == len(files) {
			for i, item := range results {
				v := Obj(item)
				path := files[i]
				switch N(v["status"]) {
				case 200:
				case 400, 409:
					b := Parse(string(Read(path)))
					b["error"] = Obj(v["value"])["error"]
					Store(strings.TrimSuffix(path, "json")+"blocked", []byte(JSON(b)))
				default:
					continue
				}
				Must(os.Remove(path))
			}
		}
	}
	pending, blocked := 0, 0
	for _, name := range c.list() {
		if strings.HasSuffix(name, ".blocked") {
			blocked++
		} else {
			pending++
		}
	}
	return M{"pending": pending, "blocked": blocked}
}

func (c *client) workspace(action string, x M) (M, M) {
	study, run := S(x, "study"), S(x, "run")
	for _, s := range []string{study, run} {
		Check(Match("^[a-z0-9][a-z0-9_-]{0,63}$", s), "Invalid study or run")
	}
	dir := c.root + "/runs/" + study + "/" + run
	log, result, plan := dir+"/logs/run.log", dir+"/results/metrics.json", dir+"/plan.json"
	if action == "prepare" {
		Check(S(x, "variant") != "" && S(x, "config") != "")
		for _, part := range []string{"logs", "results", "figures", "notes"} {
			Must(os.MkdirAll(dir+"/"+part, 0700))
		}
		info := Pick(x, "study run variant config command environment datasetVersion")
		info["host"] = c.host
		f, e := os.OpenFile(plan, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if os.IsExist(e) {
			Check(reflect.DeepEqual(Parse(string(Read(plan))), info), "Run directory already reserved with different conditions")
		} else {
			Must(e)
			Take(f.WriteString(JSON(info)))
			Must(f.Close())
		}
		return exp("record", Merge(M{"base": 0}, x, M{"state": "planned", "directory": dir, "host": c.host, "log": log})), M{"directory": dir, "log": log, "result": result, "figures": dir + "/figures", "notes": dir + "/notes"}
	}
	p := Parse(string(Read(plan)))
	Check(p["host"] == c.host && p["study"] == study && p["run"] == run, "Wrong host or plan")
	for _, path := range []string{log, result} {
		st := Take(os.Lstat(path))
		Check(st.Mode().IsRegular() && st.Size() > 0 && (path != result || st.Size() <= 32768), "Expected nonempty log and metrics")
	}
	artifacts := A{}
	for _, part := range []string{"figures", "notes"} {
		for _, f := range Take(os.ReadDir(dir + "/" + part)) {
			if f.Type().IsRegular() && !strings.HasPrefix(f.Name(), ".") {
				artifacts = append(artifacts, part+"/"+f.Name())
			}
		}
	}
	b := Read(result)
	metrics := Parse(string(b))
	for _, field := range strings.Fields("score expected actual missing exitCode") {
		_, ok := metrics[field].(float64)
		Check(ok, "Incomplete metrics.json")
	}
	Check(S(metrics, "started") != "" && S(metrics, "ended") != "", "Missing timestamps")
	return exp("record", Merge(Pick(x, "study run base code summary next"), Pick(p, "host variant config"), Pick(metrics, "score metrics expected actual missing exitCode started ended"), M{"directory": dir, "state": "completed", "log": log, "result": result, "digest": Hash(b), "artifacts": artifacts})), nil
}

func (c *client) call(msg M) reply {
	var workspace M
	lab := c.root != ""
	if lab && msg["op"] == "experiment" {
		x := Parse(S(msg, "json"))
		switch S(msg, "action") {
		case "pending":
			return reply{200, c.pending(), ""}
		case "prepare", "collect":
			msg, workspace = c.workspace(S(msg, "action"), x)
		}
	}
	write := lab && msg["op"] == "experiment" && (msg["action"] == "create" || msg["action"] == "record")
	if write {
		Check(len(S(msg, "json")) <= 32768, "Record exceeds 32 KiB")
	}
	r := c.request(msg)
	if write && (r.Status == 0 || r.Status >= 500) {
		b := []byte(JSON(M{"msg": msg}))
		suffix := "-" + Hash(b) + ".json"
		name := strconv.FormatInt(time.Now().UnixMicro(), 10) + suffix
		for _, f := range c.list() {
			if strings.HasSuffix(f, suffix) {
				name = f
				break
			}
		}
		Store(filepath.Join(c.queue, name), b)
		return reply{
			202,
			M{
				"queued":    true,
				"saved":     false,
				"name":      name,
				"workspace": workspace,
				"message":   "Local only. Verify pending after reconnect.",
			},
			"",
		}
	}
	Check(r.Status != 0, "Cairn connection unavailable. Reads require a live connection.")
	if workspace != nil && r.Status == 200 {
		Object(r.Value)["workspace"] = workspace
	}
	return r
}

func (c *client) relay(name string) {
	Check(Match(`^papers-[a-f0-9]{32}\.sock$`, name))
	runtime := Runtime()
	socket := runtime + "/" + name
	endpoint := runtime + "/papers-lab.sock"
	Check(Take(os.Lstat(socket)).Mode()&os.ModeSocket != 0 && Take(os.Stat(runtime)).Mode().Perm()&0077 == 0, "Unsafe socket")
	c.transport = connect(socket)
	Must(os.Symlink(socket, socket+".link"))
	Must(os.Rename(socket+".link", endpoint))
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGHUP, syscall.SIGTERM, os.Interrupt)
	owns := func() bool { s, _ := os.Readlink(endpoint); return s == socket }
	defer func() {
		if owns() {
			os.Remove(endpoint)
		}
		os.Remove(socket)
	}()
	for owns() {
		stats := c.flush()
		r := c.post(exp("pulse", stats), "", "")
		if r.Status != 200 {
			return
		}
		d := 4 * time.Second
		if N(stats["pending"]) > 0 {
			d = 100 * time.Millisecond
		}
		select {
		case <-stop:
			return
		case <-time.After(d):
		}
	}
}

func (c *client) cli(args []string) {
	var arg string
	if len(args) > 1 {
		arg = args[1]
	}
	switch args[0] {
	case "relay":
		c.relay(arg)
	case "show", "discard":
		Check(Match(`^\d+-[a-f0-9]{64}\.blocked$`, arg), "Choose a blocked item")
		path := c.queue + "/" + arg
		if args[0] == "discard" {
			Must(os.Remove(path))
		} else {
			fmt.Println(string(Read(path)))
		}
	default:
		if arg == "" {
			arg = "{}"
		}
		msg := exp(args[0], Parse(arg))
		if args[0] == "explore" {
			msg = M{"op": "explore", "json": arg}
		}
		r := c.call(msg)
		fmt.Println(JSON(r.Value))
		if r.Status == 202 {
			os.Exit(2)
		}
		if r.Status != 200 {
			os.Exit(1)
		}
	}
}
