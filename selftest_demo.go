package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// demoPages (0.13.41): the demo on the gateway's site. The bakery's pages and the
// panel of this very version are served with the script that keeps everything
// in the browser loaded first; the panel finds its fonts and icon under the demo;
// the form preview works; and the gateway writes nothing because of the demo.
func (t *selfTest) demoPages() error {
	get := func(p string) (int, string, http.Header) {
		resp, err := http.Get(t.gwURL + p)
		if err != nil {
			return 0, err.Error(), nil
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), resp.Header
	}
	shim := `<script src="/_moba/demo/moba-demo.js"></script>`
	before := countFiles(filepath.Join(t.root, "kapija"))
	for _, p := range []string{"/_moba/demo/", "/_moba/demo/poruci.html", "/_moba/demo/zakazi.html", "/_moba/demo/utisci.html"} {
		code, body, h := get(p)
		if code != 200 || !strings.HasPrefix(strings.ToLower(body), "<!doctype html>\n<html") {
			return fmt.Errorf("%s: %d", p, code)
		}
		if i := strings.Index(body, shim); i < 0 || i > strings.Index(body, "<meta") {
			return fmt.Errorf("%s: skript dema se ne učitava prvi", p)
		}
		if !strings.Contains(h.Get("Content-Security-Policy"), "connect-src 'self'") {
			return fmt.Errorf("%s: bez CSP-a", p)
		}
	}
	if code, _, _ := get("/_moba/demo"); code != 200 {
		return fmt.Errorf("/_moba/demo bez kose crte: %d", code)
	}
	code, body, _ := get("/_moba/demo/moba/")
	if code != 200 || !strings.Contains(body, shim) || strings.Index(body, shim) > strings.Index(body, "<script>const") && strings.Index(body, "<script>const") > 0 {
		return fmt.Errorf("panel dema: %d", code)
	}
	if !strings.Contains(body, `window.MOBA_DEMO_VERSION="`+version+`"`) || !strings.Contains(body, "url(/_moba/demo/fonts/") || strings.Contains(body, "url(/fonts/") || !strings.Contains(body, "<title>Demo ") {
		return fmt.Errorf("panel dema nije prilagođen (verzija, slova, naslov)")
	}
	if !strings.Contains(body, `id="t-msgs"`) {
		return fmt.Errorf("panel dema nije pravi panel")
	}
	for p, want := range map[string]string{"/_moba/demo/moba-demo.js": "function age(S)", "/_moba/demo/_book.js": "data-moba-termini", "/_moba/demo/js/latica.js": "_forms/porudzbina", "/_moba/demo/index.html": `<nav class="quick"`, "/_moba/demo/js/buketi.js": "buket-nedeljni", "/_moba/demo/slova/jost-latin-wght-normal.woff2": "wOF2",
		"/_moba/demo/cities": `"id"`, "/_moba/demo/fonts/inter-latin-wght-normal.woff2": "wOF2"} {
		if code, body, _ := get(p); code != 200 || !strings.Contains(body, want) {
			return fmt.Errorf("%s: %d", p, code)
		}
	}
	// 0.20.3: the short guide on the first visit of the demo site, and from "Kako da probam?"; on a phone no bar at the bottom
	if _, js, _ := get("/_moba/demo/moba-demo.js"); !strings.Contains(js, "if (!inPanel) siteGuide();") || !strings.Contains(js, "querySelectorAll('[data-vodic]')") || !strings.Contains(js, "if (narrow) {") {
		return fmt.Errorf("demo: nema vodiča za sajt ili je donja traka i na telefonu")
	}
	if _, idx, _ := get("/_moba/demo/"); !strings.Contains(idx, "data-vodic") {
		return fmt.Errorf("demo: na sajtu nema veze za vodič")
	}
	for _, p := range []string{"/_moba/demo/../gateway.go", "/_moba/demo/nema.html", "/_moba/demo/moba/api/status", "/_moba/demo/%2e%2e/%2e%2e/etc/passwd"} {
		if code, _, _ := get(p); code != 404 && code != 400 && code != 301 {
			return fmt.Errorf("%s: %d", p, code)
		}
	}
	// the form preview
	resp, err := http.Post(t.gwURL+"/_moba/demo/render", "application/json", strings.NewReader(`{"name":"proba","title":"Proba","fields":[{"label":"Ime","type":"text","required":true}]}`))
	if err != nil {
		return err
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), `_forms/proba`) {
		return fmt.Errorf("pregled forme: %d %s", resp.StatusCode, b)
	}
	if after := countFiles(filepath.Join(t.root, "kapija")); after != before {
		return fmt.Errorf("kapija je upisala fajlove zbog dema (%d → %d)", before, after)
	}
	return nil
}

func countFiles(dir string) int {
	n := 0
	filepath.Walk(dir, func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() && !strings.HasSuffix(p, ".log") {
			n++
		}
		return nil
	})
	return n
}
