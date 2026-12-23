package server

import (
	"encoding/xml"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const maxPDF = 32 << 20

func identify(value string) M {
	value = strings.TrimSpace(value)
	Check(len([]rune(value)) <= 500)
	if Match("(?i)^https?:", value) {
		u, e := url.Parse(value)
		Check(e == nil)
		value = strings.TrimPrefix(u.Path, "/")
		switch strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
		case "arxiv.org", "export.arxiv.org", "alphaxiv.org":
			value = re(`(?i)\.pdf$`).ReplaceAllString(capture(`^(?:abs|pdf|overview|html|paper)/(.+?)/?$`, value), "")
		case "doi.org", "dx.doi.org":
		default:
			Fail(400, "arXiv・alphaXiv・doi.org の URL に対応しています")
		}
	}
	value = re(`(?i)^(?:doi:|arxiv:)\s*`).ReplaceAllString(value, "")
	value = re(`(?i)^10\.48550/arxiv\.`).ReplaceAllString(value, "")
	if m := re(`(?i)^(\d{4}\.\d{4,5}|[a-z-]+(?:\.[a-z-]+)?/\d{7})(v[1-9]\d*)?$`).FindStringSubmatch(value); m != nil {
		return M{"arxiv": m[1], "version": m[2]}
	}
	Check(Match(`^10\.\d{4,9}/[^\s<>"{}\\?#]+$`, value), "DOI または arXiv ID を確認してください")
	for _, part := range strings.Split(value, "/") {
		Check(part != "" && part != "." && part != "..")
	}
	return M{"doi": strings.ToLower(value)}
}

func clean(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(re(`<[^>]*>`).ReplaceAllString(s, " "))), " ")
}

func atom(b []byte) []M {
	var feed struct {
		XMLName xml.Name `xml:"feed"`
		Entries []struct {
			ID       string   `xml:"id"`
			Title    string   `xml:"title"`
			Authors  []string `xml:"author>name"`
			Date     string   `xml:"published"`
			DOI      string   `xml:"doi"`
			Abstract string   `xml:"summary"`
		} `xml:"entry"`
	}
	Check(xml.Unmarshal(b, &feed) == nil, "arXiv の応答を読み取れませんでした")
	out := []M{}
	for _, p := range feed.Entries {
		v := identify(p.ID)
		Check(S(v, "arxiv") != "")
		if !Match(`^10\.\d+/\S+$`, p.DOI) {
			p.DOI = ""
		}
		out = append(out, Merge(v, M{
			"title":     clean(p.Title),
			"authors":   clean(strings.Join(p.Authors, " and ")),
			"year":      short(p.Date, 4),
			"abstract":  clean(p.Abstract),
			"doi":       strings.ToLower(p.DOI),
			"venue":     "arXiv",
			"published": p.Date,
		}))
	}
	return out
}

const arxivURL = "https://export.arxiv.org/api/query?"

var arxivMu sync.Mutex
var nextRequest time.Time

func fetch(path string, limit int) []byte {
	if !strings.HasPrefix(path, "https://api.crossref.org/") {
		arxivMu.Lock()
		defer arxivMu.Unlock()
		time.Sleep(time.Until(nextRequest))
		nextRequest = time.Now().Add(3100 * time.Millisecond)
	}
	c := http.Client{Timeout: 35 * time.Second, CheckRedirect: noRedirect}
	r := Take(http.NewRequest("GET", path, nil))
	r.Header.Set("User-Agent", "Cairn/1.0 (personal reference manager)")
	res, e := c.Do(r)
	Check(e == nil, "取得先と通信できませんでした")
	defer res.Body.Close()
	Check(res.StatusCode/100 == 2, fmt.Sprintf("取得できませんでした（HTTP %d）", res.StatusCode))
	b := Take(io.ReadAll(io.LimitReader(res.Body, int64(limit)+1)))
	Check(len(b) <= limit)
	return b
}

func head(v any) any {
	if a := Arr(v); len(a) > 0 {
		return a[0]
	}
	return nil
}

func lookup(s string) M {
	v := identify(s)
	ax, ver, doi := S(v, "arxiv"), S(v, "version"), S(v, "doi")
	if ax != "" {
		for _, p := range atom(fetch(arxivURL+"id_list="+ax+ver, 3<<20)) {
			if strings.EqualFold(S(p, "arxiv"), ax) && (ver == "" || ver == S(p, "version")) {
				return p
			}
		}
		Fail(400, "arXiv に論文が見つかりませんでした")
	}
	path := url.URL{Scheme: "https", Host: "api.crossref.org", Path: "/works/" + doi}
	p := Obj(Object(Decode(fetch(path.String(), 3<<20)))["message"])
	title := clean(Str(head(p["title"])))
	Check(title != "" && strings.EqualFold(S(p, "DOI"), doi), "Crossref に書誌情報がありません")
	var authors []string
	for _, au := range Arr(p["author"]) {
		m := Obj(au)
		authors = append(authors, first(S(m, "name"), strings.Trim(S(m, "family")+", "+S(m, "given"), ", ")))
	}
	year := ""
	if y := head(head(Obj(p["issued"])["date-parts"])); y != nil {
		year = fmt.Sprint(y)
	}
	kind := first(map[string]string{"book": "book", "proceedings-article": "inproceedings"}[S(p, "type")], "article")
	return M{
		"doi":      doi,
		"title":    title,
		"authors":  strings.Join(authors, " and "),
		"year":     year,
		"abstract": clean(S(p, "abstract")),
		"type":     kind,
		"venue":    clean(Str(head(p["container-title"]))),
		"volume":   S(p, "volume"),
		"pages":    S(p, "page"),
	}
}

func bib(p M) string {
	esc := func(k string) string { return escape(strings.Join(strings.Fields(S(p, k)), " ")) }
	venue := first(map[string]string{"book": "publisher", "inproceedings": "booktitle"}[S(p, "type")], "journal")
	fields := []string{}
	pairs := [][2]string{
		{"title", "{" + esc("title") + "}"},
		{"author", esc("authors")},
		{"year", S(p, "year")},
		{venue, esc("venue")},
		{"volume", esc("volume")},
		{"pages", esc("pages")},
		{"doi", esc("doi")},
		{"eprint", S(p, "arxiv")},
	}
	if S(p, "arxiv") != "" {
		pairs = append(pairs, [2]string{"archivePrefix", "arXiv"})
	}
	for _, pair := range pairs {
		if pair[1] != "" {
			fields = append(fields, "  "+pair[0]+" = {"+pair[1]+"}")
		}
	}
	return "@" + S(p, "type") + "{" + S(p, "key") + ",\n" + strings.Join(fields, ",\n") + "\n}"
}
