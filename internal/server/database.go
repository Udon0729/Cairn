package server

import (
	"database/sql"
	"embed"
	. "github.com/Udon0729/Cairn/internal/wire"
	_ "modernc.org/sqlite"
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
