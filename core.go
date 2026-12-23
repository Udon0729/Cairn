package main

import (
	"database/sql"
	"embed"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"log"
	"maps"
	_ "modernc.org/sqlite"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed schema/*.sql
var schemas embed.FS

type query interface {
	Query(string, ...any) (*sql.Rows, error)
	Exec(string, ...any) (sql.Result, error)
}
type db struct {
	query
	cache *readCache
}

type readCache struct {
	writes, version int
	entries         M
}

// The single SQLite connection serializes cache access. total_changes covers local
// writes and data_version covers other connections. Never publish uncommitted data.
func (d db) read(fn func(db, M) any) any {
	if _, tx := d.query.(*sql.Tx); tx {
		return fn(d, M{})
	}
	return d.write(func(tx db) any {
		stamp := tx.row("SELECT total_changes() AS writes,data_version FROM pragma_data_version")
		writes, version := N(stamp["writes"]), N(stamp["data_version"])
		c := d.cache
		if c.entries == nil || c.writes != writes || c.version != version {
			*c = readCache{writes, version, M{}}
		}
		return fn(tx, c.entries)
	})
}

// Use fixed keys only. Values are immutable once returned to a caller.
func cached[T any](m M, key string, build func() T) T {
	if v, ok := m[key].(T); ok {
		return v
	}
	v := build()
	m[key] = v
	return v
}

func openDB(root, name string) db {
	d := Take(sql.Open("sqlite", root+"/"+name+".sqlite?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate"))
	d.SetMaxOpenConns(1)
	b := db{d, &readCache{}}
	b.exec("PRAGMA journal_mode=WAL")
	b.exec("PRAGMA synchronous=FULL")
	b.exec(string(Take(schemas.ReadFile("schema/" + name + ".sql"))))
	return b
}

func (d db) exec(q string, args ...any) int {
	return int(Take(Take(d.Exec(q, args...)).RowsAffected()))
}

func (d db) rows(q string, args ...any) []M {
	r := Take(d.Query(q, args...))
	defer r.Close()
	cols := Take(r.Columns())
	out := []M{}
	for r.Next() {
		v := make([]any, len(cols))
		for i := range v {
			v[i] = new(any)
		}
		Must(r.Scan(v...))
		m := M{}
		for i, k := range cols {
			m[k] = *v[i].(*any)
		}
		out = append(out, m)
	}
	Must(r.Err())
	return out
}

func (d db) row(q string, args ...any) M {
	a := d.rows(q, args...)
	if len(a) == 0 {
		return nil
	}
	return a[0]
}

func (d db) get(q string, args ...any) M {
	if r := d.row(q, args...); r != nil {
		return Parse(S(r, "data"))
	}
	return nil
}

func (d db) all(q string, args ...any) []M {
	a := d.rows(q, args...)
	for i, r := range a {
		a[i] = Parse(S(r, "data"))
	}
	return a
}

func (d db) write(fn func(db) any) any {
	if _, ok := d.query.(*sql.Tx); ok {
		return fn(d)
	}
	tx := Take(d.query.(*sql.DB).Begin())
	defer tx.Rollback()
	v := fn(db{query: tx})
	Must(tx.Commit())
	return v
}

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
