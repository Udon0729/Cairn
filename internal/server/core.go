package server

import (
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"log"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type app struct {
	dir                                              string
	config                                           M
	exp, lib, profiles, git                          db
	ce                                               *editor
	feed                                             feed
	peers                                            M
	labs                                             []string
	pushMu, experimentMu, gitMu, backupMu, previewMu sync.Mutex
	locks                                            sync.Map
	covers                                           coverCache
	cacheMu                                          sync.Mutex
	index                                            []M
	until                                            time.Time
}

func newApp(dir string, cfg M) *app {
	return &app{
		dir:      dir,
		config:   cfg,
		exp:      openDB(dir, "experiments"),
		lib:      openDB(dir, "library"),
		profiles: openDB(dir, "profiles"),
		git:      openDB(dir, "sync"),
		ce:       newEditor(cfg),
		peers:    M{},
		feed:     newFeed(),
	}
}

func (a *app) lock(id string) func() {
	_, busy := a.locks.LoadOrStore(id, true)
	if busy {
		Fail(423, "処理中です。少し待ってから再度お試しください")
	}
	return func() { a.locks.Delete(id) }
}

func exclusive(m *sync.Mutex) func() {
	if !m.TryLock() {
		Fail(423, "処理中です。少し待ってから再度お試しください")
	}
	return m.Unlock
}

func Guard(name string) {
	if r := recover(); r != nil {
		log.Printf("%s failed (%T)", name, r)
	}
}

func attempt(fn func() any) (result any, failed bool) {
	defer func() {
		if recover() != nil {
			failed = true
		}
	}()
	return fn(), false
}

func each(interval, delay time.Duration, name string, fn func()) {
	go func() {
		time.Sleep(delay)
		for {
			func() { defer Guard(name); fn() }()
			time.Sleep(interval)
		}
	}()
}

func wall() int64 { return time.Now().UnixMilli() }

func re(pattern string) *regexp.Regexp { return regexp.MustCompile(pattern) }

func first(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func one(s, possible string) bool { return slices.Contains(strings.Fields(possible), s) }

func keys[V any](m map[string]V) []string {
	if len(m) == 0 {
		return []string{}
	}
	return slices.Sorted(maps.Keys(m))
}

func fields(m M, list string) {
	for k := range m {
		Check(one(k, list), "Unknown field: "+k)
	}
}

func distinct(v any, limit int) []string {
	xs := Arr(v)
	Check(xs != nil && len(xs) <= limit)
	seen := map[string]bool{}
	out := []string{}
	for _, x := range xs {
		s := Str(x)
		Check(s != "" && !seen[s])
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func text(m M, k string, limit int, required bool) string {
	s, ok := m[k].(string)
	Check((ok || !Has(m, k)) && utf8.RuneCountInString(s) <= limit && !strings.ContainsRune(s, 0) && (!required || strings.TrimSpace(s) != ""), "Invalid "+k)
	return strings.TrimSpace(s)
}

func short(s string, n int) string { r := []rune(s); return string(r[:min(len(r), n)]) }

func conflict(rev int) {
	Fail(409, fmt.Sprintf("Revision conflict. Read current v%d and reconcile changes before resubmitting.", rev))
}

func fresh(ok bool, msg ...string) {
	if !ok {
		if len(msg) > 0 {
			Fail(409, msg[0])
		}
		Fail(409, "変更されました。再確認してください")
	}
}

func count(v any) bool { return IsInt(v) && N(v) >= 0 && N(v) < 1<<53 }

func integer(m M, k string, def int) int {
	if !Has(m, k) || m[k] == nil {
		return def
	}
	Check(IsInt(m[k]) || Match(`^\d{1,12}$`, S(m, k)))
	n := N(m[k])
	Check(n >= 0 && n < 1<<53)
	return n
}

func validDate(s string) bool { _, e := time.Parse("2006-01-02", s); return s == "" || e == nil }

func load(file string, def any) any {
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return def
	}
	Must(err)
	return Decode(data)
}

func save(file string, v any) { Store(file, []byte(JSON(v))) }

func checkID(id string) { Check(Match("^[a-f0-9]{24}$", id)) }

func noRedirect(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
