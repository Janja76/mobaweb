package main

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Automatic sitemap.xml and robots.txt. When a public site has neither of
// its own, the gateway answers with one made from the signed list of pages,
// with addresses on the host the request came through (the owner's own domain
// once it is connected), so Google finds every page under one address.

func (g *Gateway) autoSEO(w http.ResponseWriter, r *http.Request, site, base, p string) bool {
	if p != "/sitemap.xml" && p != "/robots.txt" {
		return false
	}
	st := g.store.Get(site)
	if st == nil || isPrivate(st.Manifest) || g.blocked(site) || g.offline(site) {
		return false
	}
	if _, own := st.Manifest.Files[strings.TrimPrefix(p, "/")]; own {
		return false // the site has its own: that one is served
	}
	scheme := "https"
	if r.TLS == nil && r.Header.Get("X-Forwarded-Proto") == "" && strings.HasPrefix(g.getBase(), "http://") {
		scheme = "http"
	}
	root := scheme + "://" + r.Host + base
	w.Header().Set("Cache-Control", "public, max-age=300")
	if p == "/robots.txt" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "User-agent: *\nAllow: /\n\nSitemap: %s/sitemap.xml\n", root)
		return true
	}
	type u struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod"`
	}
	var pages []string
	now := time.Now().Unix()
	for f := range st.Manifest.Files {
		low := strings.ToLower(f)
		if !strings.HasSuffix(low, ".html") && !strings.HasSuffix(low, ".htm") {
			continue
		}
		b := low[strings.LastIndex(low, "/")+1:]
		if b == "404.html" || strings.HasPrefix(b, "google") || strings.HasPrefix(low, "_") || strings.Contains(low, "/_") {
			continue
		}
		if at, ok := st.Manifest.Expires[f]; ok && at <= now {
			continue
		}
		pages = append(pages, f)
	}
	sort.Slice(pages, func(i, j int) bool { // the home page first, then by depth and name
		di, dj := strings.Count(pages[i], "/"), strings.Count(pages[j], "/")
		if pages[i] == "index.html" || pages[j] == "index.html" {
			return pages[i] == "index.html"
		}
		if di != dj {
			return di < dj
		}
		return pages[i] < pages[j]
	})
	mod := time.Unix(0, st.Manifest.Version).UTC().Format("2006-01-02")
	var out struct {
		XMLName xml.Name `xml:"urlset"`
		NS      string   `xml:"xmlns,attr"`
		URLs    []u      `xml:"url"`
	}
	out.NS = "http://www.sitemaps.org/schemas/sitemap/0.9"
	for _, f := range pages {
		loc := f
		if loc == "index.html" {
			loc = ""
		} else if strings.HasSuffix(loc, "/index.html") {
			loc = strings.TrimSuffix(loc, "index.html")
		}
		out.URLs = append(out.URLs, u{Loc: root + "/" + pathEscapeKeepSlash(loc), LastMod: mod})
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	enc.Indent("", " ")
	enc.Encode(out)
	return true
}

func pathEscapeKeepSlash(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}
