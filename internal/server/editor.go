package server

import (
	"bytes"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"sync"
	"time"
)

const target = "http://127.0.0.1:18780"

type editor struct {
	cfg          M
	mu           sync.Mutex
	cookie, csrf string
	until        time.Time
}

func newEditor(cfg M) *editor { return &editor{cfg: cfg} }

func (c *editor) expire() { c.mu.Lock(); defer c.mu.Unlock(); c.until = time.Time{} }

func (c *editor) auth() (string, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().After(c.until) {
		c.cookie = ""
		c.token("/login")
		c.request("/login", Pick(c.cfg, "email password"), true)
		c.token("/project")
		c.until = time.Now().Add(12 * time.Hour)
	}
	return c.cookie, c.csrf
}

func (c *editor) token(path string) {
	m := re(`name="ol-csrfToken" content="([^"]+)"`).FindSubmatch(c.request(path, nil, true))
	if m == nil {
		Fail(502, "Missing CSRF token")
	}
	c.csrf = string(m[1])
}

type upload struct {
	name string
	b    []byte
}

func (c *editor) request(path string, x any, login bool) []byte {
	Check(strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//"))
	var cookie, csrf string
	if login {
		cookie, csrf = c.cookie, c.csrf
	} else {
		cookie, csrf = c.auth()
	}
	var buf bytes.Buffer
	method, mime := "GET", "application/json"
	if x != nil {
		method = "POST"
		if z, ok := x.(upload); ok {
			w := multipart.NewWriter(&buf)
			Must(w.WriteField("name", z.name+".zip"))
			p := Take(w.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="qqfile"; filename="source.zip"`}, "Content-Type": {"application/zip"}}))
			Take(p.Write(z.b))
			Must(w.Close())
			mime = w.FormDataContentType()
		} else {
			buf.WriteString(JSON(x))
		}
	}
	r := Take(http.NewRequest(method, target+path, &buf))
	h := r.Header
	h.Set("Cookie", cookie)
	h.Set("X-Forwarded-Proto", "https")
	h.Set("Origin", S(c.cfg, "origin"))
	h.Set("Referer", S(c.cfg, "origin")+"/")
	if x != nil {
		h.Set("X-CSRF-Token", csrf)
		h.Set("Accept", "application/json")
		h.Set("Content-Type", mime)
	}
	timeout := 150 * time.Second
	if strings.HasPrefix(path, "/socket.io/") {
		timeout = 8 * time.Second
	}
	client := http.Client{CheckRedirect: noRedirect, Timeout: timeout}
	res := Take(client.Do(r))
	defer res.Body.Close()
	for _, v := range res.Cookies() {
		if v.Name != "overleaf.sid" {
			continue
		}
		session := v.Name + "=" + v.Value
		if login {
			c.cookie = session
		} else {
			c.mu.Lock()
			if c.cookie == cookie {
				c.cookie = session
			}
			c.mu.Unlock()
		}
		break
	}
	if res.StatusCode == 429 {
		Fail(429, "Overleaf の回数制限に達しました。1 分ほど待って再度お試しください。")
	}
	if res.StatusCode/100 != 2 {
		if !login && (res.StatusCode == 302 || res.StatusCode == 401 || res.StatusCode == 403) {
			c.expire()
		}
		Fail(502, fmt.Sprintf("Overleaf CE HTTP %d", res.StatusCode))
	}
	limit := int64(192 << 20)
	if strings.Contains(path, ".synctex.gz") {
		limit = 32 << 20
	}
	b := Take(io.ReadAll(io.LimitReader(res.Body, limit+1)))
	Check(int64(len(b)) <= limit)
	return b
}

func (c *editor) call(path string, x any) (data []byte) {
	// Only retry a project listing. A rejected write may already have taken effect.
	if path == "/api/project" {
		defer func() {
			if err := recover(); err != nil {
				if f, ok := err.(Fault); ok && one(strings.TrimPrefix(f.Message, "Overleaf CE HTTP "), "302 401 403") {
					data = c.request(path, x, false)
					return
				}
				panic(err)
			}
		}()
	}
	return c.request(path, x, false)
}

func (c *editor) projects() []M {
	page := M{"size": 100}
	projects := []M{}
	for total := 0; ; {
		r := Object(Decode(c.call("/api/project", M{"page": page, "sort": M{"by": "lastUpdated", "order": "desc"}, "filters": M{"archived": false, "trashed": false}})))
		ps := Arr(r["projects"])
		total += len(ps)
		for _, v := range ps {
			p := Object(v)
			if p["accessLevel"] == "owner" && p["archived"] != true && p["trashed"] != true {
				checkID(S(p, "id"))
				projects = append(projects, Pick(p, "id name lastUpdated"))
			}
		}
		if len(ps) == 0 || total >= N(r["totalSize"]) {
			break
		}
		last := S(Obj(ps[len(ps)-1]), "id")
		if last == "" || page["lastId"] == last {
			break
		}
		page["lastId"] = last
	}
	return projects
}

func route(id string) string { checkID(id); return "/project/" + id + "/" }

func (c *editor) source(id string) []byte { return c.call(route(id)+"download/zip", nil) }

func (c *editor) create(name string, b []byte, compiler string, rename bool) string {
	id := S(Object(Decode(c.call("/project/new/upload", upload{name, b}))), "project_id")
	checkID(id)
	if rename {
		c.call(route(id)+"rename", M{"newProjectName": name})
	}
	if compiler != "" {
		c.call(route(id)+"settings", M{"compiler": engine(compiler)})
	}
	return id
}

func engine(s string) string {
	if s == "platex" {
		return "latex"
	}
	return s
}

func find(a A, key string, v any) M {
	for _, x := range a {
		if Obj(x)[key] == v {
			return Obj(x)
		}
	}
	return nil
}

type output struct {
	status, log    string
	pdf, sourceMap []byte
}

func (c *editor) compile(id string) output {
	r := Object(Decode(c.call(route(id)+"compile", M{"stopOnFirstError": true})))
	file := func(name string) []byte {
		u := S(find(Arr(r["outputFiles"]), "path", name), "url")
		if strings.HasPrefix(u, route(id)) && !strings.Contains(u, "..") {
			return c.call(u, nil)
		}
		return nil
	}
	o := output{status: S(r, "status"), log: string(file("output.log"))}
	if o.status == "success" {
		o.pdf = file("output.pdf")
		func() { defer Guard("SyncTeX"); o.sourceMap = file("output.synctex.gz") }()
	}
	return o
}

func (c *editor) document(id, file string) string {
	q := "?projectId=" + id
	sid, _, _ := strings.Cut(string(c.call("/socket.io/1/"+q, nil)), ":")
	Check(Match(`^[\w-]+$`, sid))
	path := "/socket.io/1/xhr-polling/" + sid + q
	defer func() { defer Guard("disconnect"); c.call(path+"&disconnect=1", nil) }()
	for range 3 {
		for _, packet := range re("�[0-9]+�").Split(string(c.call(path, nil)), -1) {
			if !strings.HasPrefix(packet, "5:::") {
				continue
			}
			event := Parse(packet[4:])
			if event["name"] != "joinProjectResponse" {
				continue
			}
			p := Obj(Obj(Arr(event["args"])[0])["project"])
			Check(p["_id"] == id)
			f := Obj(Arr(p["rootFolder"])[0])
			parts := strings.Split(file, "/")
			for _, part := range parts[:len(parts)-1] {
				f = find(Arr(f["folders"]), "name", part)
			}
			doc := S(find(Arr(f["docs"]), "name", parts[len(parts)-1]), "_id")
			checkID(doc)
			return doc
		}
	}
	Fail(422, "エディタで開けるファイルが見つかりません")
	return ""
}
