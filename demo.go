package main

import (
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// The Moba demo (0.13.41): on the gateway's own site, /_moba/demo/ is the example
// flower shop "Latica" (since 0.20.1; before it the bakery "Pekara Mrvica") and
// /_moba/demo/moba/ is the real panel of Moba with
// sample data. demo/moba-demo.js stands in for the gateway and for Moba in the
// visitor's browser, so nothing a visitor sends or changes leaves the browser,
// and the gateway keeps nothing. The panel is the one built into this program,
// so the demo always shows the current version.

//go:embed demo/sajt demo/moba-demo.js
var demoFS embed.FS

const demoBase = "/_moba/demo/"

// demoShim: the script tag that every demo page loads first.
const demoShim = `<script src="` + demoBase + `moba-demo.js"></script>`

func demoHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
}

// demoPanel: the panel page of this version, made to run inside the demo.
func demoPanel(lang string) string {
	page := strings.Replace(panelHTML, "<script>", "<script>"+strings.Replace(panelI18N, "__LANG__", lang, 1)+"</script><script>", 1)
	page = strings.Replace(page, "<head>", "<head><script>window.MOBA_DEMO_VERSION="+jsString(version)+"</script>"+demoShim, 1)
	page = strings.ReplaceAll(page, "url(/fonts/", "url("+demoBase+"fonts/")
	page = strings.ReplaceAll(page, `href="/favicon.ico"`, `href="`+demoBase+`favicon.ico"`)
	return strings.Replace(page, "<title>", "<title>Demo ", 1)
}

func jsString(s string) string { b, _ := json.Marshal(s); return string(b) }

func (g *Gateway) handleDemo(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, strings.TrimSuffix(demoBase, "/"))
	demoHeaders(w)
	switch {
	case rest == "":
		http.Redirect(w, r, demoBase, http.StatusMovedPermanently)
		return
	case rest == "/moba":
		http.Redirect(w, r, demoBase+"moba/", http.StatusMovedPermanently)
		return
	case rest == "/moba/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		lang := "sr"
		if brand.Lang == "en" {
			lang = "en"
		}
		io.WriteString(w, demoPanel(lang))
		return
	case rest == "/moba-demo.js":
		b, _ := demoFS.ReadFile("demo/moba-demo.js")
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(b)
		return
	case rest == "/_book.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, bookWidgetJS)
		return
	case strings.HasPrefix(rest, "/fonts/"):
		http.StripPrefix(strings.TrimSuffix(demoBase, "/"), http.FileServer(http.FS(fontFS))).ServeHTTP(w, r)
		return
	case rest == "/favicon.ico":
		serveFavicon(w, r)
		return
	case rest == "/cities":
		writeJSON(w, cities)
		return
	case rest == "/render":
		// the form editor's preview: a pure function of the form, nothing is kept
		if r.Method != http.MethodPost {
			http.Error(w, "POST", http.StatusMethodNotAllowed)
			return
		}
		var f FormDef
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&f); err != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		if err := f.normalize(); err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"form": f, "html": f.FormHTML(), "page": f.PageHTML()})
		return
	}
	// the flower shop's files
	name := path.Clean("/" + rest)
	if strings.HasSuffix(rest, "/") {
		name = path.Join(name, "index.html")
	}
	b, err := fs.ReadFile(demoFS, "demo/sajt"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := mime.TypeByExtension(path.Ext(name))
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=300")
	if strings.HasSuffix(name, ".html") {
		b = []byte(strings.Replace(string(b), "<head>", "<head>"+demoShim, 1))
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Write(b) // #nosec G705 -- ugrađen fajl dema (embed), ne sadržaj iz zahteva; ime je samo izbor fajla
}
