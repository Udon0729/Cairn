package server

import (
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"net/http"
	"sync"
	"time"
)

type reader struct {
	actor string
	ch    chan string
	until time.Time
	epoch int
}
type feed struct {
	sync.Mutex
	clients map[string]*reader
	pending map[string]chan struct{}
}

func newFeed() feed { return feed{clients: map[string]*reader{}, pending: map[string]chan struct{}{}} }

const lease = 1500 * time.Millisecond

func (f *feed) watch(w http.ResponseWriter, r *http.Request, actor string) {
	id := ID()
	c := &reader{actor: actor, ch: make(chan string, 8)}
	web := actor == "web"
	if web {
		w.Header().Set("Content-Type", "text/event-stream")
		c.ch <- "data: ready\n\n"
	} else {
		w.Header().Set("Content-Type", "application/x-ndjson")
		c.ch <- JSON(M{"id": id}) + "\n"
	}
	f.Lock()
	f.clients[id] = c
	f.Unlock()
	defer func() { time.AfterFunc(lease, func() { f.Lock(); delete(f.clients, id); f.Unlock() }) }()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	end := time.NewTimer(time.Minute)
	defer end.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-end.C:
			if !web {
				return
			}
			continue
		case <-tick.C:
			if !web {
				continue
			}
			fmt.Fprint(w, ": ping\n\n")
		case s := <-c.ch:
			fmt.Fprint(w, s)
		}
		w.(http.Flusher).Flush()
	}
}

func (f *feed) ack(actor, id, ticket string) {
	f.Lock()
	defer f.Unlock()
	if c := f.clients[id]; c != nil && c.actor == actor {
		c.until = time.Time{}
	}
	if done := f.pending[ticket]; done != nil {
		delete(f.pending, ticket)
		close(done)
	}
}

func (f *feed) grant(w http.ResponseWriter, r *http.Request, actor string) {
	f.Lock()
	defer f.Unlock()
	c := f.clients[r.Header.Get("X-Experiment-Reader")]
	if c == nil || c.actor != actor {
		return
	}
	c.until = time.Now().Add(lease)
	w.Header().Set("X-Experiment-Lease", fmt.Sprintf("%d:%d", c.epoch, lease.Milliseconds()))
}

// An acknowledged write must invalidate every outstanding read, even after a silent disconnect.
func (f *feed) invalidate(all bool) func() {
	f.Lock()
	defer f.Unlock()
	for _, c := range f.clients {
		msg := "data: update\n\n"
		if c.actor != "web" {
			left := time.Until(c.until)
			if !all || left <= 0 {
				continue
			}
			c.until = time.Time{}
			c.epoch++
			ticket := ID()
			f.pending[ticket] = make(chan struct{})
			time.AfterFunc(left, func() { f.ack("", "", ticket) })
			msg = JSON(M{"ticket": ticket, "epoch": c.epoch}) + "\n"
		}
		select {
		case c.ch <- msg:
		default:
		}
	}
	waiting := []chan struct{}{}
	for _, ch := range f.pending {
		waiting = append(waiting, ch)
	}
	return func() {
		for _, ch := range waiting {
			<-ch
		}
	}
}

func (a *app) experimentRequest(w http.ResponseWriter, r *http.Request, op string, x M, actor string) any {
	var wait func()
	defer func() {
		if wait != nil {
			wait()
		}
	}()
	a.experimentMu.Lock()
	defer a.experimentMu.Unlock()
	if actor == "web" && one(op, "create settings") && S(x, "project") != "" {
		a.project(S(x, "project"), false)
	}
	write := one(op, "record create settings sync render")
	apply := func(d db) any { return a.experiment(d, op, x, actor) }
	var result any
	if write {
		result = a.exp.write(apply)
	} else {
		result = apply(a.exp)
	}
	if write && op != "render" {
		a.feed.ack(actor, r.Header.Get("X-Experiment-Drop"), "")
		wait = a.feed.invalidate(true)
		go a.flush()
	} else if actor != "web" && one(op, "studies runs report read") {
		a.feed.grant(w, r, actor)
	}
	return result
}
