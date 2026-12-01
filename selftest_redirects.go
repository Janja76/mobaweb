package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// redirects (0.25.0): an old address leads to an existing page with 301, also
// when the owner's computer is off (the list is in the signed manifest). Only
// paths inside the site, the target must exist, no chains or loops; a page that
// exists wins; the gateway refuses a manifest that breaks the rules.
func (t *selfTest) redirects() error {
	n := t.owner
	defer func() {
		n.mu.Lock()
		n.settings.Redirects = nil
		n.saveSettings()
		n.mu.Unlock()
	}()
	for _, b := range [][2]string{
		{"/", "/onama.html"},                  // the home page
		{"https://zli.test/x", "/onama.html"}, // not a path
		{"//zli.test/x", "/onama.html"},       // another host
		{"/stara", "https://zli.test/"},       // to another site
		{"/stara", "//zli.test/"},             // to another site
		{"/stara", "/nema-je.html"},           // a page that does not exist
		{"/onama.html", "/"},                  // a page that exists
		{"/stara", "/stara"},                  // to itself
		{"/stara?x=1", "/onama.html"},         // a query is not part of the address
		{"/stara\\x", "/onama.html"},          // a backslash
	} {
		if n.SetRedirect(b[0], b[1]) == nil {
			return fmt.Errorf("prihvaćeno neispravno preusmerenje %q → %q", b[0], b[1])
		}
	}
	if err := n.SetRedirect("/stara-strana.html", "/onama.html"); err != nil {
		return err
	}
	st := t.g.store.Get(t.site())
	if st == nil || st.Manifest.Redirects["/stara-strana.html"] != "/onama.html" {
		return errors.New("preusmerenje nije u potpisanoj verziji na kapiji")
	}
	a, err := t.visit("GET", t.site(), "/stara-strana.html?izvor=letak", nil, nil)
	if err != nil {
		return err
	}
	if a.code != 301 || a.hdr.Get("Location") != "/onama.html?izvor=letak" {
		return fmt.Errorf("stara adresa: %d %q (treba 301 na /onama.html?izvor=letak)", a.code, a.hdr.Get("Location"))
	}
	if a, _ := t.visit("GET", t.site(), "/stara-strana", nil, nil); a.code != 301 {
		return fmt.Errorf("adresa bez .html se ne preusmerava: %d", a.code)
	}
	if a, _ := t.visit("HEAD", t.site(), "/stara-strana.html", nil, nil); a.code != 301 {
		return fmt.Errorf("HEAD se ne preusmerava: %d", a.code)
	}
	if a, _ := t.visit("POST", t.site(), "/stara-strana.html", strings.NewReader("x=1"), nil); a.code == 301 {
		return errors.New("POST je preusmeren")
	}
	if a, _ := t.page(t.site(), "/onama.html"); a.code != 200 {
		return fmt.Errorf("stranica na koju se preusmerava: %d", a.code)
	}
	// with the owner offline the gateway still redirects (the list is in the manifest it holds)
	if to, ok := redirectTarget(st.Manifest, "/stara-strana.html"); !ok || to != "/onama.html" {
		return errors.New("kapija ne zna preusmerenje bez vlasnika")
	}
	// no chains: neither to an address that is redirected, nor to the old address of another one
	if n.SetRedirect("/druga", "/stara-strana.html") == nil {
		return errors.New("prihvaćen lanac preusmerenja")
	}
	list, pages := n.RedirectList()
	if len(list) != 1 || !list[0].Active || len(pages) == 0 || pages[0] != "/" {
		return fmt.Errorf("spisak za panel: %+v %v", list, pages)
	}
	// a page that exists wins; a target that is gone sends nobody anywhere
	m := &Manifest{Files: map[string]FileEntry{"index.html": {}, "onama.html": {}}, Redirects: map[string]string{"/onama.html": "/", "/x": "/nema.html"}}
	if _, ok := redirectTarget(m, "/onama.html"); ok {
		return errors.New("preusmerenje je jače od stranice koja postoji")
	}
	if _, ok := redirectTarget(m, "/x"); ok {
		return errors.New("preusmerenje na stranicu koje nema")
	}
	if r := liveRedirects(m, map[string]string{"/a": "/nema.html", "/b": "/onama.html", "/onama.html": "/"}); len(r) != 1 || r["/b"] != "/onama.html" {
		return fmt.Errorf("u objavu ulaze i preusmerenja koja ne rade: %v", r)
	}
	// the gateway (and every node) refuses a signed manifest that breaks the rules
	for _, bad := range []map[string]string{{"/x": "https://zli.test/"}, {"/a": "/b", "/b": "/onama.html"}, {"/a": "/a"}} {
		raw, _, err := buildBundle(n.id, "", t.siteDir(), 50<<20, nil, nil, nil, func(m *Manifest) { m.Redirects = bad })
		if err != nil {
			return err
		}
		if _, _, err := readBundle(bytes.NewReader(raw), 50<<20); err == nil {
			return fmt.Errorf("prihvaćena verzija sa neispravnim preusmerenjem %v", bad)
		}
	}
	many := map[string]string{}
	for i := 0; i <= maxRedirects; i++ {
		many[fmt.Sprintf("/s%d", i)] = "/onama.html"
	}
	if checkRedirects(many) == nil {
		return errors.New("prihvaćeno više od najvećeg broja preusmerenja")
	}
	// removed: the old address is 404 again
	if err := n.SetRedirect("/stara-strana.html", ""); err != nil {
		return err
	}
	a, err = t.page(t.site(), "/stara-strana.html")
	return expect(a, err, 404, "MOJA-404")
}
