package bridge

import (
	"bytes"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/zenmark-org/zenmd/engine/session"
	zenruntime "github.com/zenmark-org/zenmd/runtime"
)

const (
	textPlain = "text/plain; charset=utf-8"
	textHTML  = "text/html; charset=utf-8"
)

func notFound() (int, string, []byte) { return 404, textPlain, []byte("not found") }

// cleanPath reports whether p is a plain path below a root: no empty, "." or ".." part, backslash or NUL.
func cleanPath(p string) bool {
	if strings.ContainsAny(p, "\\\x00") {
		return false
	}
	return !slices.ContainsFunc(strings.Split(p, "/"), func(s string) bool { return s == "" || s == "." || s == ".." })
}

// Serve answers a URL path of the web view of a session, percent-encoded as in the URL and with or without a query.
// A session that is closed or unknown has nothing: 404 for every path.
func (b *Bridge) Serve(id int64, raw string) (status int, mime string, body []byte) {
	return guardServe(func() (int, string, []byte) {
		status, mime, body := notFound()
		b.use(id, func(s *session.Session) { status, mime, body = serve(s, raw) })
		return status, mime, body
	})
}

func serve(s *session.Session, raw string) (int, string, []byte) {
	raw, _, _ = strings.Cut(raw, "?")
	p, err := url.PathUnescape(raw)
	if err != nil || !strings.HasPrefix(p, "/") || !cleanPath(p[1:]) {
		return notFound()
	}
	switch p {
	case "/_zen/zen.js":
		return runtimeFile("zen.js", "text/javascript; charset=utf-8")
	case "/_zen/zen.css":
		return runtimeFile("zen.css", "text/css; charset=utf-8")
	}
	if rel, ok := strings.CutPrefix(p, "/page/"); ok {
		return document(s, rel)
	}
	// static.ts asks for the scripts and other files of plugins and layouts as <root>_zen/plugins/<id>/<file>,
	// where a built site has them.
	for _, kind := range []string{"plugins/", "layouts/"} {
		if rest, ok := strings.CutPrefix(p, "/_zen/"+kind); ok {
			p = "/_" + kind + rest
		}
	}
	for _, prefix := range []string{"/_ws/", "/_plugins/", "/_layouts/"} {
		if strings.HasPrefix(p, prefix) {
			w := &response{header: http.Header{}}
			s.Handler().ServeHTTP(w, &http.Request{Method: http.MethodGet, URL: &url.URL{Path: p}, Header: http.Header{}})
			if w.status == 0 {
				w.status = http.StatusOK
			}
			return w.status, w.header.Get("Content-Type"), w.body.Bytes()
		}
	}
	return notFound()
}

func runtimeFile(name, mime string) (int, string, []byte) {
	f, err := zenruntime.FS().Open(name)
	if err != nil {
		return notFound()
	}
	defer f.Close()
	var b bytes.Buffer
	if _, err := b.ReadFrom(f); err != nil {
		return 500, textPlain, []byte("internal error")
	}
	return 200, mime, b.Bytes()
}

// response is an http.ResponseWriter that keeps the answer in memory.
type response struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *response) Header() http.Header { return r.header }

func (r *response) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

func (r *response) Write(p []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	return r.body.Write(p)
}

// csp is the policy of a hosted site (engine/site, shell.go: keep the two alike), and no form may post anywhere:
// only the app's own files and https images; 'wasm-unsafe-eval' is for the Lini compiler.
const csp = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'"

var (
	layoutIDRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	langRE     = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
)

var documentTmpl = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta http-equiv="Content-Security-Policy" content="{{.CSP}}">
<title>{{.Title}}</title>
<link rel="stylesheet" href="/_zen/zen.css">
{{range .CSS}}<link rel="stylesheet" href="{{.}}">
{{end}}</head>
<body class="zen-site">
<div class="zen-site-frame"><div class="zen-site-body">
<main id="main">
<article class="{{.ArticleClass}}"{{if .Layout}} data-layout="{{.Layout}}"{{end}}>{{.Body}}</article>
</main>
</div></div>
{{.Data}}
<script src="/_zen/zen.js" defer></script>
</body>
</html>
`))

// pageData is the zen-page element static.ts reads (engine/site writes the same).
type pageData struct {
	Path     string             `json:"path"`
	SiteID   string             `json:"siteId"`
	Root     string             `json:"root"`
	Assets   session.PageAssets `json:"assets"`
	Portable bool               `json:"portable"`
}

// document is the whole HTML document of the page at rel.
func document(s *session.Session, rel string) (int, string, []byte) {
	pg, err := s.Page(rel)
	if err != nil {
		return 404, textPlain, []byte(err.Error())
	}
	ws := s.Workspace()
	if ws == nil {
		return notFound()
	}
	// encoding/json escapes <, > and &, so nothing in it can close the element.
	data, err := json.Marshal(pageData{Path: pg.Path, SiteID: filepath.Base(ws.Root), Root: "/", Assets: pg.Assets})
	if err != nil {
		return 500, textPlain, []byte("internal error")
	}
	d := struct {
		Lang, Title, CSP     string
		CSS                  []string
		ArticleClass, Layout string
		Body, Data           template.HTML
	}{
		Lang: "en", Title: pg.Title, CSP: csp, CSS: pg.Assets.CSS, ArticleClass: "zen-page",
		Body: template.HTML(linkPages(pg.HTML)), // the engine sanitised it
		Data: template.HTML(`<script type="application/json" id="zen-page">` + string(data) + `</script>`),
	}
	if lang, _ := pg.Frontmatter["lang"].(string); langRE.MatchString(lang) {
		d.Lang = lang
	}
	if l := pg.Layout.Name; l != "article" && layoutIDRE.MatchString(l) {
		d.ArticleClass += " zen-layout-" + l
		d.Layout = l
	}
	if strings.TrimSpace(d.Title) == "" {
		d.Title = pg.Path
	}
	var out bytes.Buffer
	if err := documentTmpl.Execute(&out, d); err != nil {
		return 500, textPlain, []byte("internal error")
	}
	return 200, textHTML, out.Bytes()
}

// linkPages gives the links to other pages a real address. The engine writes <a href="#" data-zen-link="internal"
// data-path="…" data-anchor="…">; the href becomes /page/<path>#<anchor>, so that the web view sees where a tap
// goes. Every other byte stays.
func linkPages(in string) string {
	z := html.NewTokenizer(strings.NewReader(in))
	var out strings.Builder
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return out.String()
		}
		raw := string(z.Raw()) // before Token, which may change the buffer
		if tt != html.StartTagToken {
			out.WriteString(raw)
			continue
		}
		tok := z.Token()
		attrs := map[string]string{}
		for _, a := range tok.Attr {
			attrs[a.Key] = a.Val
		}
		if tok.Data != "a" || attrs["data-zen-link"] != "internal" || attrs["data-path"] == "" {
			out.WriteString(raw)
			continue
		}
		u := url.URL{Path: "/page/" + attrs["data-path"], Fragment: attrs["data-anchor"]}
		for i := range tok.Attr {
			if tok.Attr[i].Key == "href" {
				tok.Attr[i].Val = u.String()
			}
		}
		out.WriteString(tok.String())
	}
}
