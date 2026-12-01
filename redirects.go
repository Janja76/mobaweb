package main

// Redirects (0.25.0): an old address of the site leads to an existing page
// with "moved permanently" (301), so visitors and Google coming to a renamed
// or deleted page reach the right one, without a copy of the page and without
// losing the position in search.
//
// The list is part of the signed manifest, so the gateway applies it also when
// the owner's computer is off, and nobody can add or change one. Rules: only
// paths inside the site (never another address), the target is a page that
// exists, no chains and no loops, at most maxRedirects; a page that exists
// always wins over a redirect from the same address.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
)

const maxRedirects = 200

// cleanRedirectPath: "/stara-strana" as the visitor's address bar shows it
// (decoded), cleaned; false for anything that is not a path inside the site.
func cleanRedirectPath(p string) (string, bool) {
	p = strings.TrimSpace(p)
	if p == "" || len(p) > 512 || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.ContainsAny(p, "?#\\\x00\t\r\n") {
		return "", false
	}
	c := path.Clean(p)
	if c != "/" && !validPath(strings.TrimPrefix(c, "/")) {
		return "", false
	}
	return c, true
}

// checkRedirects: the rules every manifest must meet (the gateway refuses a
// version that breaks them).
func checkRedirects(r map[string]string) error {
	if len(r) > maxRedirects {
		return fmt.Errorf(tr("najviše %d preusmerenja", "at most %d redirects"), maxRedirects)
	}
	for from, to := range r {
		f, ok1 := cleanRedirectPath(from)
		t, ok2 := cleanRedirectPath(to)
		if !ok1 || !ok2 || f != from || t != to || f == "/" {
			return fmt.Errorf(tr("neispravno preusmerenje %q → %q", "invalid redirect %q → %q"), from, to)
		}
		if f == t {
			return fmt.Errorf(tr("preusmerenje %q vodi samo na sebe", "redirect %q leads to itself"), from)
		}
		if _, chain := r[t]; chain {
			return fmt.Errorf(tr("preusmerenje %q vodi na adresu koja se i sama preusmerava", "redirect %q leads to an address that is redirected too"), from)
		}
	}
	return nil
}

// redirectKeys: the forms of one address that mean the same page.
func redirectKeys(urlPath string) []string {
	c := path.Clean("/" + urlPath)
	keys := []string{c}
	if strings.HasSuffix(c, "/index.html") {
		keys = append(keys, strings.TrimSuffix(c, "/index.html"))
	}
	if strings.HasSuffix(c, ".html") {
		keys = append(keys, strings.TrimSuffix(c, ".html"))
	} else {
		keys = append(keys, c+".html")
	}
	return keys
}

// redirectTarget: where a request for urlPath goes, if anywhere. A page that
// exists wins; a target that no longer exists sends nobody anywhere.
func redirectTarget(m *Manifest, urlPath string) (string, bool) {
	if m == nil || len(m.Redirects) == 0 {
		return "", false
	}
	if _, ok := resolvePath(m, urlPath); ok {
		return "", false
	}
	for _, k := range redirectKeys(urlPath) {
		if to, ok := m.Redirects[k]; ok {
			if _, ok := resolvePath(m, to); ok {
				return to, true
			}
			return "", false
		}
	}
	return "", false
}

// liveRedirects: the redirects that work with these files (buildBundle keeps
// only these in the manifest).
func liveRedirects(m *Manifest, all map[string]string) map[string]string {
	// no chains here by construction: an old address is never a page, and a
	// target always is
	out := map[string]string{}
	for from, to := range all {
		if _, page := resolvePath(m, from); page {
			continue // a page exists at the old address: it is shown, the redirect is not needed
		}
		if _, ok := resolvePath(m, to); !ok {
			continue
		}
		out[from] = to
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// sitePages: the pages of a version, as addresses ("/", "/onama.html", "/blog").
func sitePages(m *Manifest) []string {
	var out []string
	for rel := range m.Files {
		if !strings.HasSuffix(rel, ".html") || rel == "404.html" {
			continue
		}
		p := "/" + rel
		if rel == "index.html" {
			p = "/"
		} else if strings.HasSuffix(rel, "/index.html") {
			p = "/" + strings.TrimSuffix(rel, "/index.html")
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i] == "/") != (out[j] == "/") {
			return out[i] == "/"
		}
		return out[i] < out[j]
	})
	return out
}

// ---------------------------------------------------------------- the gateway

// serveRedirect: 301 to the target, with the visitor's query kept.
func (g *Gateway) serveRedirect(w http.ResponseWriter, r *http.Request, site, urlPath string) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	st := g.store.Get(site)
	if st == nil {
		return false
	}
	to, ok := redirectTarget(st.Manifest, urlPath)
	if !ok {
		return false
	}
	// the prefix in front of the site's own path (/s/<name> on the gateway's main address)
	prefix := ""
	if strings.HasSuffix(r.URL.Path, urlPath) {
		prefix = strings.TrimSuffix(r.URL.Path, urlPath)
	}
	loc := (&url.URL{Path: prefix + to}).EscapedPath()
	if r.URL.RawQuery != "" {
		loc += "?" + r.URL.RawQuery
	}
	w.Header().Set("Location", loc)
	w.Header().Set("Cache-Control", "public, max-age=3600") // not forever: the owner can remove it
	w.WriteHeader(http.StatusMovedPermanently)
	return true
}

// ---------------------------------------------------------------- Moba

type redirectView struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Active bool   `json:"active"`
	Why    string `json:"why,omitempty"`
}

// RedirectList: the owner's list, each with whether it works in the published version.
func (n *Node) RedirectList() ([]redirectView, []string) {
	n.mu.Lock()
	all := map[string]string{}
	for k, v := range n.settings.Redirects {
		all[k] = v
	}
	n.mu.Unlock()
	var m *Manifest
	if st := n.store.Get(n.id.SiteID()); st != nil {
		m = st.Manifest
	}
	var pages []string
	if m != nil {
		pages = sitePages(m)
	}
	out := []redirectView{}
	for from, to := range all {
		v := redirectView{From: from, To: to, Active: true}
		switch {
		case m == nil:
			v.Active, v.Why = false, tr("sajt još nije objavljen", "the site is not published yet")
		case m.Redirects[from] != to:
			v.Active, v.Why = false, tr("važi posle sledeće objave", "works after the next publish")
		}
		if m != nil {
			if _, page := resolvePath(m, from); page {
				v.Active, v.Why = false, tr("stranica sa ovom adresom postoji, pa se ona prikazuje", "a page with this address exists, so it is shown")
			} else if _, ok := resolvePath(m, to); !ok {
				v.Active, v.Why = false, tr("stranica na koju vodi više ne postoji", "the page it leads to no longer exists")
			}
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].From < out[j].From })
	return out, pages
}

// SetRedirect adds (to != "") or removes (to == "") one redirect and publishes again.
func (n *Node) SetRedirect(from, to string) error {
	f, ok := cleanRedirectPath(from)
	if !ok || f == "/" {
		return errors.New(tr("stara adresa mora biti putanja na ovom sajtu, npr. /stara-strana.html", "the old address must be a path on this site, e.g. /old-page.html"))
	}
	n.mu.Lock()
	next := map[string]string{}
	for k, v := range n.settings.Redirects {
		next[k] = v
	}
	n.mu.Unlock()
	if to == "" {
		if _, had := next[f]; !had {
			return errors.New(tr("tog preusmerenja nema", "there is no such redirect"))
		}
		delete(next, f)
	} else {
		t, ok := cleanRedirectPath(to)
		if !ok {
			return errors.New(tr("preusmerava se samo na stranicu ovog sajta", "a redirect can only lead to a page of this site"))
		}
		st := n.store.Get(n.id.SiteID())
		if st == nil {
			return errors.New(tr("prvo objavi sajt", "publish the site first"))
		}
		if _, page := resolvePath(st.Manifest, f); page {
			return errors.New(tr("stranica sa tom adresom postoji; preusmerava se samo adresa koje nema", "a page with that address exists; only an address that does not exist can be redirected"))
		}
		if _, ok := resolvePath(st.Manifest, t); !ok {
			return errors.New(tr("stranica na koju preusmeravaš ne postoji u objavljenom sajtu", "the page you redirect to does not exist in the published site"))
		}
		if _, chain := next[t]; chain {
			return errors.New(tr("ta stranica se i sama preusmerava; izaberi stranicu na koju ona vodi", "that page is redirected itself; choose the page it leads to"))
		}
		for k, v := range next {
			if v == f && k != f {
				return fmt.Errorf(tr("na adresu %s već vodi preusmerenje sa %s; preusmeri ga direktno", "a redirect from %[2]s already leads to %[1]s; redirect it directly"), f, k)
			}
		}
		if f == t {
			return errors.New(tr("adresa ne može da vodi sama na sebe", "an address cannot lead to itself"))
		}
		if _, had := next[f]; !had && len(next) >= maxRedirects {
			return fmt.Errorf(tr("najviše %d preusmerenja", "at most %d redirects"), maxRedirects)
		}
		next[f] = t
	}
	if err := checkRedirects(next); err != nil {
		return err
	}
	n.mu.Lock()
	old := n.settings.Redirects
	n.settings.Redirects = next
	if err := n.saveSettingsErr(); err != nil {
		n.settings.Redirects = old
		n.mu.Unlock()
		return err
	}
	published := n.settings.LastPublished != 0 && !n.settings.Unpublished
	n.mu.Unlock()
	if !published {
		return nil
	}
	dir, isFolder := n.sourceDir()
	if dir == "" {
		return errors.New(tr("sačuvano; važi posle sledeće objave (upiši folder sa sajtom)", "saved; it works after the next publish (enter the site folder)"))
	}
	if _, err := n.publish(dir, isFolder); err != nil {
		return err
	}
	n.mu.Lock()
	warn := n.publishWarn
	n.mu.Unlock()
	if warn != "" {
		return errors.New(warn)
	}
	return nil
}

func (n *Node) redirectOpt() func(*Manifest) {
	n.mu.Lock()
	r := map[string]string{}
	for k, v := range n.settings.Redirects {
		r[k] = v
	}
	n.mu.Unlock()
	return func(m *Manifest) { m.wantRedirects = r }
}

// GET/POST /api/preusmerenja: the list and the site's pages; {from,to} adds, {from,delete} removes.
func (n *Node) apiRedirects(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			From   string `json:"from"`
			To     string `json:"to"`
			Delete bool   `json:"delete"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req) != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		to := req.To
		if req.Delete {
			to = ""
		} else if strings.TrimSpace(to) == "" {
			http.Error(w, tr("izaberi stranicu", "choose a page"), http.StatusBadRequest)
			return
		}
		if err := n.SetRedirect(req.From, to); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	} else if r.Method != http.MethodGet {
		http.Error(w, "GET/POST", http.StatusMethodNotAllowed)
		return
	}
	list, pages := n.RedirectList()
	writeJSON(w, map[string]any{"list": list, "pages": pages, "max": maxRedirects})
}
