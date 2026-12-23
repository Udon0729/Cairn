package mcp

import (
	. "github.com/Udon0729/Cairn/internal/wire"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientRoles(t *testing.T) {
	for _, lab := range []bool{true, false} {
		c := &client{}
		want := "cairn-local"
		if lab {
			c.root = t.TempDir()
			want = "cairn-lab"
		}
		info := c.handle(M{"method": "initialize"})
		if Obj(info["serverInfo"])["name"] != want || strings.Contains(JSON(info), "papers_") {
			t.Fatal(info)
		}
		names := M{}
		for _, v := range c.schemas() {
			name := S(Obj(v), "name")
			if !strings.HasPrefix(name, "cairn_") || strings.Contains(JSON(v), "papers_") {
				t.Fatal(v)
			}
			names[name] = true
		}
		if !Has(names, "cairn_explore") || Has(names, "cairn_read") == lab || Has(names, "cairn_experiment_prepare") != lab || !Has(names, "cairn_experiment_sync") {
			t.Fatal(names)
		}
		r := c.handle(M{"method": "tools/call", "params": M{"name": "cairn_migration_guide"}})
		if !strings.Contains(JSON(r), "ops/verify-migration.py") {
			t.Fatal("missing guide")
		}
		if lab {
			for _, name := range []string{"cairn_experiment_pending", "papers_experiment_pending"} {
				c.queue = c.root
				res := c.handle(M{"method": "tools/call", "params": M{"name": name}})
				if res["isError"] != false || Obj(Arr(res["content"])[0])["text"] != "[]" {
					t.Fatal(res)
				}
			}
		}
	}
	hits := alpha("[ID=2301.12345] **Test\n  Example** https://www.alphaxiv.org/abs/2301.12345 https://alphaxiv.org/overview/2401.00001v2")
	if len(hits) != 2 || Obj(hits[0])["title"] != "Test Example" {
		t.Fatal(hits)
	}
}

func TestOutbox(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/lab.sock"
	c := newLab(dir, "lab-a", path)
	msg := exp("create", M{"study": "s"})
	for range 2 {
		if c.call(msg).Status != 202 {
			t.Fatal("no queue")
		}
	}
	if len(c.pending()) != 1 {
		t.Fatal("duplicate item")
	}
	v := M{"study": "s", "run": "r", "variant": "a", "config": "seed=1"}
	w := Obj(Obj(c.call(exp("prepare", v)).Value)["workspace"])
	if w == nil {
		t.Fatal("no workspace")
	}
	Store(S(w, "log"), []byte("done"))
	Store(S(w, "result"), []byte(`{"score":2,"exitCode":0,"expected":2,"actual":2,"missing":0,"started":"2026-01-01T10:00:00Z","ended":"2026-01-01T11:00:00Z"}`))
	if c.call(exp("collect", M{"study": "s", "run": "r", "base": 1, "code": "HEAD", "summary": "ok"})).Status != 202 {
		t.Fatal("missing collection")
	}
	ln := Take(net.Listen("unix", path))
	defer ln.Close()
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[{"status":200},{"status":200},{"status":409,"value":{"error":"conflict"}}]}`))
	}))
	if c.flush()["blocked"] != 1 || len(c.list()) != 1 || !strings.HasSuffix(c.list()[0], ".blocked") {
		t.Fatal("wrong queue state")
	}
	st := Take(os.Stat(c.queue + "/" + c.list()[0]))
	if st.Mode().Perm() != 0600 {
		t.Fatal("unsafe permissions")
	}
}

func TestLeaseCache(t *testing.T) {
	path := t.TempDir() + "/agent.sock"
	c := connect(path)
	ln := Take(net.Listen("unix", path))
	defer ln.Close()
	var reads atomic.Int32
	feed := make(chan string, 1)
	defer close(feed)
	ack := make(chan struct{}, 1)
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			w.Write([]byte("{\"id\":\"r\"}\n"))
			w.(http.Flusher).Flush()
			for msg := range feed {
				w.Write([]byte(msg))
				w.(http.Flusher).Flush()
			}
			return
		}
		if r.Header.Get("X-Experiment-Reader") == "" && reads.Load() > 1 {
			ack <- struct{}{}
		} else {
			reads.Add(1)
		}
		w.Header().Set("X-Experiment-Lease", "0:1500")
		w.Write([]byte("{}"))
	}))
	read := func() {
		if c.request(exp("studies", M{})).Status != 200 {
			t.Fatal("request failed")
		}
	}
	read()
	for i := 0; i < 100; i++ {
		c.mu.Lock()
		ready := c.reader != ""
		c.mu.Unlock()
		if ready {
			break
		}
		time.Sleep(time.Millisecond)
	}
	read()
	read()
	if reads.Load() != 2 {
		t.Fatal(reads.Load())
	}
	feed <- "{\"epoch\":1,\"ticket\":\"t\"}\n"
	select {
	case <-ack:
	case <-time.After(time.Second):
		t.Fatal("no invalidation")
	}
	read()
	if reads.Load() != 3 {
		t.Fatal("stale response")
	}
}
