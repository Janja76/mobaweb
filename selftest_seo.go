package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// seoCheck (0.16.0): the SEO card finds what Google needs and does not get
// (title, description, H1, phone view, language, image descriptions, hidden,
// unreachable and heavy pages, the same title twice), scores each page and
// lists the most important for the whole site; the published copy gets Open
// Graph tags and the business for Google, once and only where missing.
func (t *selfTest) seoCheck() error {
	dir := filepath.Join(t.root, "seo-sajt")
	os.MkdirAll(filepath.Join(dir, "slike"), 0o700)
	good := `<!doctype html><html lang="sr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Pekara Mrvica · Domaći hleb u Požegi</title><meta name="description" content="Hleb sa kvascem, kifle i torte po porudžbini, svakog jutra od šest. Poručite online i preuzmite u pekari.">
</head><body><h1>Domaći hleb</h1><h2>Ponuda</h2><img src="slike/hleb.jpg" alt="Hleb" width="400" height="300"><a href="o-nama.html">O nama</a> <a href="/kontakt.html">Kontakt</a> <a href="tesko.html">Galerija</a> <a href="skriveno.html">x</a></body></html>`
	page := func(title, desc string) string {
		return strings.Replace(strings.Replace(good, "Pekara Mrvica · Domaći hleb u Požegi", title, 1), "svakog jutra od šest", desc, 1)
	}
	files := map[string]string{
		"index.html": good,
		// the same title as the home page, short description, no h1, no viewport, no lang, two images without alt
		"o-nama.html": `<html><head><title>Pekara Mrvica · Domaći hleb u Požegi</title><meta name="description" content="Kratko o nama."></head><body><h2>O nama</h2><h4>Skok</h4><img src="slike/a.jpg"><img src="slike/b.jpg"></body></html>`,
		// no title, no description, two h1
		"kontakt.html": `<html lang="sr"><head><meta name="viewport" content="width=device-width"></head><body><h1>Kontakt</h1><h1>Adresa</h1><!-- <title>u komentaru</title> --></body></html>`,
		// hidden from Google
		"skriveno.html": strings.Replace(page("Skrivena stranica sa dovoljno dugim naslovom", "skriveno"), "</title>", `</title><meta name="robots" content="noindex, nofollow">`, 1),
		// nobody links here
		"zaboravljena.html": page("Stranica bez ijednog linka ka njoj", "zaboravljeno"),
		// after a form: no link needed
		"hvala.html": page("Hvala, porudžbina je primljena", "hvala"),
		// heavy: a big image
		"tesko.html": strings.Replace(page("Galerija naših hlebova i peciva", "galerija"), "slike/hleb.jpg", "slike/velika.jpg", 1),
		"404.html":   "<html><body>nema</body></html>",
	}
	for k, v := range files {
		if err := os.WriteFile(filepath.Join(dir, k), []byte(v), 0o600); err != nil {
			return err
		}
	}
	os.WriteFile(filepath.Join(dir, "slike", "hleb.jpg"), bytes.Repeat([]byte{1}, 20<<10), 0o600)
	os.WriteFile(filepath.Join(dir, "slike", "velika.jpg"), bytes.Repeat([]byte{1}, 3500<<10), 0o600)
	rep, err := seoAudit(dir)
	if err != nil {
		return err
	}
	pages := map[string]SEOPage{}
	for _, p := range rep.Pages {
		pages[p.Path] = p
	}
	has := func(pg, code string) *SEOIssue {
		for _, is := range pages[pg].Issues {
			if is.Code == code {
				return &is
			}
		}
		return nil
	}
	if _, ok := pages["404.html"]; ok || len(rep.Pages) != 7 {
		return fmt.Errorf("stranice: %d, 404 se ne ocenjuje", len(rep.Pages))
	}
	if p := pages["hvala.html"]; p.Score != 100 || len(p.Issues) != 1 || has("hvala.html", "og_auto") == nil {
		return fmt.Errorf("dobra stranica: %d %+v", p.Score, p.Issues)
	}
	if p := pages["index.html"]; p.Score != 90 || len(p.Issues) != 2 {
		return fmt.Errorf("početna sa istim naslovom: %d %+v", p.Score, p.Issues)
	}
	want := map[string][]string{
		"o-nama.html":       {"title_dup", "desc_short", "h1_missing", "viewport_missing", "lang_missing", "img_alt", "head_skip"},
		"kontakt.html":      {"title_missing", "desc_missing", "h1_many"},
		"skriveno.html":     {"noindex"},
		"zaboravljena.html": {"orphan"},
		"tesko.html":        {"heavy"},
	}
	for pg, codes := range want {
		for _, c := range codes {
			if has(pg, c) == nil {
				return fmt.Errorf("%s: nema nalaza %s (%+v)", pg, c, pages[pg].Issues)
			}
		}
	}
	if has("index.html", "title_dup") == nil || has("hvala.html", "orphan") != nil || has("kontakt.html", "orphan") != nil {
		return errors.New("isti naslov na početnoj, ili stranica posle forme / link sa / se broji kao bez linka")
	}
	if is := has("o-nama.html", "img_alt"); is.N != 2 || is.Level != "preporuka" {
		return fmt.Errorf("slike bez opisa: %+v", is)
	}
	if is := has("tesko.html", "heavy"); is.Level != "vazno" || is.N < 3000 {
		return fmt.Errorf("teška stranica: %+v", is)
	}
	if is := has("o-nama.html", "desc_short"); is.N != len([]rune("Kratko o nama.")) || is.Value != "Kratko o nama." {
		return fmt.Errorf("kratak opis: %+v", is)
	}
	if p := pages["kontakt.html"]; p.Title != "" {
		return fmt.Errorf("naslov iz komentara: %q", p.Title)
	}
	// scores: what is missing costs, the worst first
	if p := pages["kontakt.html"]; p.Score != 100-25-20-4 {
		return fmt.Errorf("ocena kontakt: %d", p.Score)
	}
	if pages["skriveno.html"].Score != 60 || pages["o-nama.html"].Score >= pages["zaboravljena.html"].Score {
		return fmt.Errorf("ocene: skriveno %d, o-nama %d", pages["skriveno.html"].Score, pages["o-nama.html"].Score)
	}
	for i := 1; i < len(rep.Pages); i++ {
		if rep.Pages[i-1].Score > rep.Pages[i].Score {
			return errors.New("stranice nisu od najgore")
		}
	}
	sum := 0
	for _, p := range rep.Pages {
		sum += p.Score
	}
	if rep.Score != sum/len(rep.Pages) {
		return fmt.Errorf("ukupna ocena %d", rep.Score)
	}
	// the most important for the whole site: no info, important first, then by how many pages
	if len(rep.Top) == 0 || rep.Top[0].Level != "vazno" {
		return fmt.Errorf("najvažnije: %+v", rep.Top)
	}
	seen := map[string]int{}
	for i, is := range rep.Top {
		if is.Level == "info" {
			return errors.New("info među najvažnijim")
		}
		if i > 0 && rep.Top[i-1].Level == "preporuka" && is.Level == "vazno" {
			return errors.New("važno posle preporuke")
		}
		seen[is.Code] = is.N
	}
	if seen["title_dup"] != 2 || seen["noindex"] != 1 {
		return fmt.Errorf("broj stranica po nalazu: %v", seen)
	}
	if len(rep.Site) == 0 || rep.Site[0].Code != "favicon" {
		return fmt.Errorf("ikonica sajta: %+v", rep.Site)
	}
	os.WriteFile(filepath.Join(dir, "favicon.ico"), []byte{0}, 0o600)
	if r2, _ := seoAudit(dir); len(r2.Site) != 0 {
		return fmt.Errorf("sa ikonicom: %+v", r2.Site)
	}

	// lengths: short and long title and description, image descriptions at most 10 points
	dir2 := filepath.Join(t.root, "seo-duzine")
	os.MkdirAll(dir2, 0o700)
	long := strings.Repeat("Hleb ", 14)
	os.WriteFile(filepath.Join(dir2, "index.html"), []byte(strings.Replace(strings.Replace(good, "Pekara Mrvica · Domaći hleb u Požegi", "Mrvica", 1), "svakog jutra od šest", long+long, 1)), 0o600)
	os.WriteFile(filepath.Join(dir2, "o-nama.html"), []byte(strings.Replace(strings.Replace(good, "Pekara Mrvica · Domaći hleb u Požegi", long, 1), `alt="Hleb" width="400" height="300">`, `>`+strings.Repeat(`<img src="x.png">`, 7), 1)), 0o600)
	r3, _ := seoAudit(dir2)
	codes := map[string]int{}
	for _, p := range r3.Pages {
		for _, is := range p.Issues {
			codes[p.Path+" "+is.Code] = is.N
		}
		if p.Path == "o-nama.html" && p.Score != 100-6-10-4 { // long title, 8 images without alt (at most 10), 7 without size (at most 4)
			return fmt.Errorf("ocena o-nama (dužine): %d %+v", p.Score, p.Issues)
		}
	}
	if codes["index.html title_short"] != 6 || codes["index.html desc_long"] == 0 || codes["o-nama.html title_long"] != 69 || codes["o-nama.html img_alt"] != 8 {
		return fmt.Errorf("dužine: %v", codes)
	}

	// ---- the published copy
	biz := SEOBiz{Name: "Pekara </script> Mrvica", Type: "Bakery", Street: "Svetog Save 12", City: "Požega", Postal: "31210", Phone: "+381 31 555", Hours: "Mo-Fr 06:00-20:00, Sa 07:00-14:00"}
	base := "https://mrvica.mobaweb.rs"
	out := string(seoInject("index.html", []byte(good), biz, base))
	for _, w := range []string{`og:title" content="Pekara Mrvica · Domaći hleb u Požegi"`, `og:url" content="https://mrvica.mobaweb.rs/"`, `og:image" content="https://mrvica.mobaweb.rs/slike/hleb.jpg"`, `og:description`, `"@type":"Bakery"`, `"openingHours":["Mo-Fr 06:00-20:00","Sa 07:00-14:00"]`, `"addressCountry":"RS"`} {
		if !strings.Contains(out, w) {
			return fmt.Errorf("objavljena početna nema %s", w)
		}
	}
	if strings.Count(out, "</script>") != 1 || strings.Index(out, "application/ld+json") > strings.Index(out, "</head>") {
		return errors.New("podaci o firmi: </ nije zaštićen ili nisu u <head>")
	}
	if again := string(seoInject("index.html", []byte(out), biz, base)); again != out {
		return errors.New("druga objava dodaje ponovo")
	}
	if o := string(seoInject("o-nama.html", []byte(files["o-nama.html"]), biz, base)); strings.Contains(o, "ld+json") || !strings.Contains(o, `og:url" content="https://mrvica.mobaweb.rs/o-nama.html"`) {
		return errors.New("podaci o firmi van početne ili adresa stranice")
	}
	if o := string(seoInject("index.html", []byte(good), SEOBiz{}, base)); strings.Contains(o, "ld+json") {
		return errors.New("podaci o firmi bez naziva")
	}
	own := strings.Replace(good, "</head>", `<meta property="og:title" content="Svoj"><script type="application/ld+json">{}</script></head>`, 1)
	if o := string(seoInject("index.html", []byte(own), biz, base)); o != own {
		return errors.New("sajt sa svojim Open Graph i JSON-LD je promenjen")
	}
	if o := seoInject("stil.css", []byte("a{}</head>"), biz, base); string(o) != "a{}</head>" {
		return errors.New("menja i ne-HTML fajl")
	}
	if o := string(seoInject("kontakt.html", []byte(files["kontakt.html"]), biz, base)); strings.Contains(o, "og:title") {
		return errors.New("Open Graph bez naslova stranice")
	}
	if o := string(seoInject("blog/index.html", []byte(good), biz, base)); !strings.Contains(o, `og:url" content="https://mrvica.mobaweb.rs/blog/"`) {
		return errors.New("adresa foldera")
	}

	// ---- panel: report, business details and their checks
	n, err := newNode(nodeConfig{dataDir: filepath.Join(t.root, "seo-cvor"), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
	if err != nil {
		return err
	}
	call := func(method, body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		n.apiSEO(w, httptest.NewRequest(method, "/api/seo", strings.NewReader(body)))
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		return w.Code, m
	}
	if c, m := call(http.MethodGet, ""); c != 200 || m["report"] != nil {
		return fmt.Errorf("bez foldera: %d %v", c, m)
	}
	n.mu.Lock()
	n.settings.SiteDir = dir
	n.mu.Unlock()
	if c, m := call(http.MethodGet, ""); c != 200 || m["report"] == nil {
		return fmt.Errorf("sa folderom: %d", c)
	}
	for _, bad := range []string{`{}`, `{"biz":{"name":"X","type":"Bakery<script>"}}`, `{"biz":{"street":"Ulica 1"}}`, `{"biz":{"hours":"Mo-Fr"}}`, `{"biz":{"name":"` + strings.Repeat("a", 201) + `"}}`} {
		if c, _ := call(http.MethodPost, bad); c != 400 {
			return fmt.Errorf("prošlo: %s (%d)", bad, c)
		}
	}
	if c, _ := call(http.MethodPost, `{"biz":{"name":" Pekara Mrvica ","type":"Bakery","city":"Požega"}}`); c != 200 {
		return fmt.Errorf("čuvanje: %d", c)
	}
	n.mu.Lock()
	got := n.settings.SEOBiz
	n.mu.Unlock()
	if got.Name != "Pekara Mrvica" || got.City != "Požega" {
		return fmt.Errorf("sačuvano: %+v", got)
	}
	if s, err := os.ReadFile(filepath.Join(t.root, "seo-cvor", "settings.json")); err != nil || !strings.Contains(string(s), `"seo_biz"`) {
		return errors.New("podaci o firmi nisu u podešavanjima")
	}
	// publishing: the published copy gets them, the folder does not
	if o := string(n.publishTransform().each("index.html", []byte(good))); !strings.Contains(o, `"name":"Pekara Mrvica"`) || !strings.Contains(o, "og:title") {
		return errors.New("objava bez podataka za Google")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "index.html")); strings.Contains(string(b), "og:title") {
		return errors.New("promenjen fajl u folderu")
	}
	if c, _ := call(http.MethodPut, ""); c != http.StatusMethodNotAllowed {
		return errors.New("PUT")
	}
	return nil
}

// statsHonest (0.16.0): the owner's statistics count "/" and "/index.html" as
// one page, do not show the owner's own computer or home network as a place
// visitors come from (also in days counted before), and show direct visits.
func (t *selfTest) statsHonest() error {
	for in, want := range map[string]string{"/index.html": "/", "/blog/index.html": "/blog/", "/": "/", "/kontakt.html": "/kontakt.html", "/xindex.html": "/xindex.html"} {
		if g := pageKey(in); g != want {
			return fmt.Errorf("pageKey(%s) = %s", in, g)
		}
	}
	for h, want := range map[string]bool{"localhost": true, "127.0.0.1": true, "[::1]": true, "192.168.1.20": true, "10.0.0.5": true, "172.16.3.1": true, "169.254.1.1": true, "pekara.local": true, "moba.localhost": true, "0.0.0.0": true, "google.com": false, "8.8.8.8": false, "172.32.0.1": false, "localhost.rs": false} {
		if localHost(h) != want {
			return fmt.Errorf("localHost(%s) != %v", h, want)
		}
	}
	for ref, want := range map[string]string{"http://127.0.0.1:7777/": "", "http://192.168.0.10:8080/x": "", "https://www.google.com/search?q=x": "google.com", "https://mrvica.mobaweb.rs/a": "", "": ""} {
		if g := refHost(ref, "mrvica.mobaweb.rs"); g != want {
			return fmt.Errorf("refHost(%s) = %q", ref, g)
		}
	}
	dir := filepath.Join(t.root, "statistika-posete")
	os.MkdirAll(dir, 0o700)
	s := openOwnerStats(dir)
	s.Record("sajt", "/", 200, 100, true, false, "")
	s.Record("sajt", "/index.html", 200, 100, true, false, "google.com")
	s.Record("sajt", "/index.html", 200, 100, true, false, "")
	s.Record("sajt", "/kontakt.html", 200, 100, true, false, "instagram.com")
	s.Record("sajt", "/kontakt.html", 200, 100, true, true, "") // a bot
	// counted by an older version: the owner's own computer and the long name
	day := time.Now().Format("2006-01-02")
	s.mu.Lock()
	d := s.data["sajt"][day]
	if d.Pages["/"] != 3 || d.Pages["/index.html"] != 0 {
		s.mu.Unlock()
		return fmt.Errorf("upisano: %v", d.Pages)
	}
	d.Refs = bump(d.Refs, "127.0.0.1")
	d.Views++
	d.Pages = bump(d.Pages, "/index.html")
	s.mu.Unlock()
	r := s.reportAt("sajt", 30, time.Now())
	if len(r.Pages) != 2 || r.Pages[0].K != "/" || r.Pages[0].N != 4 {
		return fmt.Errorf("stranice: %+v", r.Pages)
	}
	for _, x := range r.Refs {
		if localHost(x.K) {
			return fmt.Errorf("lokalni izvor: %+v", r.Refs)
		}
	}
	if len(r.Refs) != 2 || r.Direct != 5-2 {
		return fmt.Errorf("izvori %+v, direktno %d", r.Refs, r.Direct)
	}
	return nil
}
