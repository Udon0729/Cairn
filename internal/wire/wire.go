// Package wire contains the small JSON vocabulary shared by both socket peers.
package wire

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type M = map[string]any
type A = []any
type Fault struct {
	Status  int
	Message string
}

func (f Fault) Error() string { return f.Message }

func Fail(code int, msg string) { panic(Fault{code, msg}) }

func Check(b bool, msg ...string) {
	if !b {
		s := "入力を確認してください"
		if len(msg) > 0 {
			s = msg[0]
		}
		Fail(400, s)
	}
}

func Must(err error) {
	if err != nil {
		panic(err)
	}
}

func Take[T any](v T, err error) T { Must(err); return v }

func JSON(v any) string {
	var buf bytes.Buffer
	e := json.NewEncoder(&buf)
	e.SetEscapeHTML(false)
	Must(e.Encode(v))
	return strings.TrimSuffix(buf.String(), "\n")
}

func Decode(b []byte) any { var v any; Check(json.Unmarshal(b, &v) == nil, "Invalid JSON"); return v }

func Obj(v any) M { m, _ := v.(M); return m }

func Object(v any) M { m := Obj(v); Check(m != nil, "Expected JSON object"); return m }

func Parse(s string) M { return Object(Decode([]byte(s))) }

func Arr(v any) A { a, _ := v.(A); return a }

func Str(v any) string { s, _ := v.(string); return s }

func S(v M, k string) string { return Str(v[k]) }

func N(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}

func IsInt(v any) bool {
	switch n := v.(type) {
	case float64:
		return n == float64(int(n))
	case int, int64:
		return true
	}
	return false
}

func Has(m M, k string) bool { _, ok := m[k]; return ok }

func Pick(m M, keys string) M {
	v := M{}
	for _, k := range strings.Fields(keys) {
		if Has(m, k) {
			v[k] = m[k]
		}
	}
	return v
}

func Merge(ms ...M) M {
	v := M{}
	for _, m := range ms {
		for k, x := range m {
			v[k] = x
		}
	}
	return v
}

func Match(pattern, s string) bool { return regexp.MustCompile(pattern).MatchString(s) }

func Hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func ID() string { return uuid.NewString() }

func Now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func Home() string { return Take(os.UserHomeDir()) }

func Runtime() string {
	if s := os.Getenv("XDG_RUNTIME_DIR"); s != "" {
		return s
	}
	return "/run/user/" + strconv.Itoa(os.Getuid())
}

func Read(path string) []byte { return Take(os.ReadFile(path)) }

func Exists(path string) bool { _, e := os.Stat(path); return e == nil }

func Store(path string, b []byte) {
	f := Take(os.CreateTemp(filepath.Dir(path), ".papers-*"))
	defer os.Remove(f.Name())
	defer f.Close()
	Take(f.Write(b))
	Must(f.Sync())
	Must(f.Close())
	Must(os.Rename(f.Name(), path))
}
