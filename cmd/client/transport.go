package main

import (
	"bufio"
	"context"
	"encoding/json"
	. "github.com/Udon0729/Cairn/internal/wire"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type reply struct {
	Status int
	Value  any
	Lease  string
}
type cached struct {
	reply
	until time.Time
}
type transport struct {
	client        http.Client
	mu            sync.Mutex
	active        bool
	reader, epoch string
	entries       map[string]cached
}

func connect(path string) *transport {
	t := &transport{entries: map[string]cached{}}
	t.client.Transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", path)
	}}
	return t
}

func (t *transport) post(msg M, reader, drop string) reply {
	timeout := 180 * time.Second
	switch msg["op"] {
	case "experiment":
		timeout = 7 * time.Second
	case "experiment-ack":
		timeout = 2 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req := Take(http.NewRequestWithContext(ctx, "POST", "http://localhost/", strings.NewReader(JSON(msg))))
	if reader != "" {
		req.Header.Set("X-Experiment-Reader", reader)
	} else if drop != "" {
		req.Header.Set("X-Experiment-Drop", drop)
	}
	res, err := t.client.Do(req)
	if err != nil {
		return reply{}
	}
	defer res.Body.Close()
	var v any
	if json.NewDecoder(io.LimitReader(res.Body, 192<<20)).Decode(&v) != nil {
		return reply{}
	}
	return reply{res.StatusCode, v, res.Header.Get("X-Experiment-Lease")}
}

func (t *transport) watch() {
	defer func() { t.mu.Lock(); defer t.mu.Unlock(); t.active = false; t.reader = ""; clear(t.entries) }()
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()
	req := Take(http.NewRequestWithContext(ctx, "GET", "http://localhost/experiment-feed", nil))
	r, e := t.client.Do(req)
	if e != nil {
		return
	}
	defer r.Body.Close()
	scanner := bufio.NewScanner(r.Body)
	for scanner.Scan() {
		var item M
		if json.Unmarshal(scanner.Bytes(), &item) != nil {
			return
		}
		t.mu.Lock()
		clear(t.entries)
		if id := S(item, "id"); id != "" {
			t.reader = id
			t.epoch = "0"
		} else {
			t.epoch = JSON(item["epoch"])
		}
		t.mu.Unlock()
		if Has(item, "ticket") {
			t.post(M{"op": "experiment-ack", "ticket": item["ticket"]}, "", "")
		}
	}
}

func (t *transport) request(m M) reply {
	if m["op"] != "experiment" {
		return t.post(m, "", "")
	}
	t.mu.Lock()
	if !Match("^(read|report|studies|runs)$", S(m, "action")) {
		clear(t.entries)
		id := t.reader
		t.mu.Unlock()
		return t.post(m, "", id)
	}
	if !t.active {
		t.active = true
		go t.watch()
	}
	key := S(m, "action") + "\n" + S(m, "json")
	start := time.Now()
	if c, ok := t.entries[key]; ok && start.Before(c.until) && start.UnixMilli() < c.until.UnixMilli() {
		t.mu.Unlock()
		return c.reply
	}
	id := t.reader
	t.mu.Unlock()
	r := t.post(m, id, "")
	t.mu.Lock()
	defer t.mu.Unlock()
	epoch, ms, _ := strings.Cut(r.Lease, ":")
	if id != "" && id == t.reader && r.Status == 200 && epoch == t.epoch && N(ms) > 0 && N(ms) <= 1500 {
		if len(t.entries) >= 32 {
			clear(t.entries)
		}
		t.entries[key] = cached{r, start.Add(time.Duration(N(ms)) * 900 * time.Microsecond)}
	}
	return r
}

func (t *transport) close() {
	t.mu.Lock()
	id := t.reader
	clear(t.entries)
	t.mu.Unlock()
	if id != "" {
		t.post(M{"op": "experiment-ack", "retire": id}, "", "")
	}
	t.client.CloseIdleConnections()
}
