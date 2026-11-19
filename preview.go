package main

import (
	"bytes"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Local preview: the site folder (or an older version from the history) opened
// in the browser before it is published. It runs on its own port, so the
// site's scripts never share an origin with the panel (they could otherwise
// read the panel's token). Only this computer can open it.

type previewServer struct {
	mu   sync.Mutex
	base string // http://127.0.0.1:port
	dir  string // folder shown ("" = the site folder from the settings)
}

func (n *Node) previewBase() (string, error) {
	n.mu.Lock()
	if n.preview == nil {
		n.preview = &previewServer{}
	}
	p := n.preview
	n.mu.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.base != "" {
		return p.base, nil
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	p.base = "http://" + l.Addr().String()
	srv := &http.Server{Handler: http.HandlerFunc(n.servePreview), ReadHeaderTimeout: 20 * time.Second, IdleTimeout: 2 * time.Minute}
	go srv.Serve(l)
	return p.base, nil
}

const previewFormPage = `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Pregled</title>
<body style="font:16px system-ui,sans-serif;max-width:560px;margin:60px auto;padding:0 20px;line-height:1.5">
<h1 style="font-size:22px">Ovo je pregled</h1><p>U pregledu se forme ne šalju i ništa se ne upisuje. Posle objave forma radi normalno.</p>
<p style="color:#667">This is a preview: forms are not sent here. After publishing the form works normally.</p>
<p><a href="javascript:history.back()">← Nazad / Back</a></p></body>`

func (n *Node) servePreview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	host, _, _ := net.SplitHostPort(r.Host)
	if host != "127.0.0.1" && host != "localhost" {
		http.Error(w, "zabranjeno", http.StatusForbidden) // DNS rebinding
		return
	}
	p := r.URL.Path
	if r.Method == http.MethodPost || strings.Contains(p, "/_forms/") || strings.HasPrefix(p, "/_forms/") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(previewFormPage))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "GET", http.StatusMethodNotAllowed)
		return
	}
	// /_v/<version>/... : an older version from the history
	var read func(rel string) ([]byte, bool)
	prefix := ""
	if strings.HasPrefix(p, "/_v/") {
		rest := strings.TrimPrefix(p, "/_v/")
		i := strings.IndexByte(rest, '/')
		if i < 0 {
			http.Redirect(w, r, p+"/", http.StatusFound) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
			return
		}
		ver, err := strconv.ParseInt(rest[:i], 10, 64)
		if err != nil || !n.hist.Has(ver) {
			http.Error(w, "ta verzija više nije sačuvana", http.StatusNotFound)
			return
		}
		prefix = "/_v/" + rest[:i]
		p = rest[i:]
		read = func(rel string) ([]byte, bool) { return n.hist.File(ver, rel) }
	} else {
		n.preview.mu.Lock()
		dir := n.preview.dir
		n.preview.mu.Unlock()
		if dir == "" {
			dir, _ = n.sourceDir()
		}
		if dir == "" {
			http.Error(w, "nije izabran folder sa sajtom", http.StatusNotFound)
			return
		}
		read = func(rel string) ([]byte, bool) {
			if strings.HasPrefix(rel, "_data/") {
				return nil, false
			}
			b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))) // #nosec G703 -- putanju pravi Moba iz proverenog imena (validPath, heš ili ID sajta), ne iz zahteva
			return b, err == nil
		}
	}
	rel := strings.TrimPrefix(path.Clean("/"+p), "/")
	// public data collections, as on the gateway
	if strings.HasPrefix(rel, "_data/") {
		pub := n.data.PublicFiles()
		name := strings.TrimSuffix(rel, ".json") + ".json"
		if b, ok := pub[name]; ok {
			w.Header().Set("Content-Type", "application/json")
			w.Write(b)
			return
		}
	}
	cands := []string{rel}
	if rel == "" {
		cands = []string{"index.html"}
	} else {
		cands = append(cands, rel+"/index.html", rel+".html")
	}
	for _, c := range cands {
		if !validPath(c) {
			continue
		}
		if strings.HasPrefix(path.Base(c), ".") || strings.Contains(c, "/.") {
			continue
		}
		b, ok := read(c)
		if !ok {
			continue
		}
		if c != rel && strings.HasSuffix(c, "/index.html") && !strings.HasSuffix(p, "/") {
			http.Redirect(w, r, prefix+"/"+rel+"/", http.StatusFound) // #nosec G710 -- putanja u lokalnom pregledu (relativni linkovi u folderu)
			return
		}
		ct := mime.TypeByExtension(path.Ext(c))
		if ct == "" {
			ct = http.DetectContentType(b)
		}
		w.Header().Set("Content-Type", ct)
		http.ServeContent(w, r, c, previewModTime, bytes.NewReader(b))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	if b, ok := read("404.html"); ok {
		w.Write(b)
		return
	}
	fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><body style="font:16px system-ui,sans-serif;max-width:560px;margin:60px auto;padding:0 20px"><h1 style="font-size:22px">Nema fajla</h1><p>U folderu sajta nema <code>%s</code>. Na internetu bi posetilac ovde video grešku 404.</p><p><a href="%s/">Početna</a></p>`, htmlEscape(rel), prefix) // #nosec G705 -- izlaz je čist tekst ili su podaci posetioca escape-ovani (esc/htmlEscape)
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// File returns one file of a kept version.
func (h *History) File(version int64, rel string) ([]byte, bool) {
	h.mu.Lock()
	var hs string
	for _, v := range h.list {
		if v.Version == version {
			hs = v.Files[rel]
		}
	}
	h.mu.Unlock()
	if hs == "" {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join(h.dir, "blobs", hs)) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
	return b, err == nil
}

var previewModTime time.Time // zero: no Last-Modified, the browser always asks again

var errNoDir = errors.New("upiši putanju do foldera sa sajtom")
