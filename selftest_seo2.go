package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// seoSpeedCheck (0.17.0): links that say nothing or go nowhere, what holds up
// the page (scripts in <head>, a lot of CSS and JS, fonts from another site),
// images without size; a title and a description proposed from the page's own
// text; images after the first two load lazily in the published copy.
func (t *selfTest) seoSpeedCheck() error {
	dir := filepath.Join(t.root, "seo-brzina")
	os.MkdirAll(dir, 0o700)
	para := "Pečemo hleb sa kvascem svakog jutra od šest sati, bez aditiva i poboljšivača. Kifle, pogače i torte po porudžbini za vaše proslave u Požegi i okolini."
	index := `<!doctype html><html lang="sr"><head><meta name="viewport" content="width=device-width"><title>Domaći hleb u Požegi | Pekara Mrvica</title>
<meta name="description" content="Hleb sa kvascem, kifle i torte po porudžbini, svakog jutra od šest. Poručite online i preuzmite u pekari.">
<script src="velika.js"></script><script src="b.js" defer></script><script src="c.js" async></script><script type="module" src="d.js"></script>
<link rel="stylesheet" href="stil.css"><link href="https://fonts.googleapis.com/css2?family=Inter" rel="stylesheet"></head>
<body><h1>Domaći hleb</h1><p>Kratko.</p><p>` + para + `</p>
<a href="ponuda.html">klikni ovde</a> <a href="ponuda.html">Više »</a> <a href="ponuda.html" aria-label="Cela ponuda">više</a> <a href="tel:0601">ovde</a> <a href="javascript:void(0)">Meni</a> <a href="ponuda.html">Cenovnik torti</a>
<img src="a.jpg" alt="a" width="10" height="10"><img src="b.jpg" alt="b"><img src="c.jpg" alt="c" width="5"><img src="d.jpg" alt="d" loading="eager" width="1" height="1"><img src="e.jpg" alt="e" width="1" height="1"><img src="f.jpg" alt="f" width="1" height="1">
<script src="kraj.js"></script></body></html>`
	ponuda := `<html lang="sr"><head><meta name="viewport" content="width=device-width"><title>Pon</title><meta name="description" content="Kratak opis ponude."></head><body><h1>Ponuda hleba, peciva i torti</h1><p>` + para + `</p><a href="index.html">Početna</a></body></html>`
	os.WriteFile(filepath.Join(dir, "index.html"), []byte(index), 0o600)
	os.WriteFile(filepath.Join(dir, "ponuda.html"), []byte(ponuda), 0o600)
	os.WriteFile(filepath.Join(dir, "velika.js"), bytes.Repeat([]byte("x"), 300<<10), 0o600)
	os.WriteFile(filepath.Join(dir, "stil.css"), bytes.Repeat([]byte("x"), 150<<10), 0o600)
	rep, err := seoAudit(dir)
	if err != nil {
		return err
	}
	got := map[string]SEOIssue{}
	for _, p := range rep.Pages {
		for _, is := range p.Issues {
			got[p.Path+" "+is.Code] = is
		}
	}
	want := map[string]int{"index.html link_text": 2, "index.html bad_link": 1, "index.html render_block": 1, "index.html img_dims": 2, "index.html img_lazy": 3, "index.html code_heavy": 450}
	for k, n := range want {
		if got[k].N != n {
			return fmt.Errorf("%s: %+v (treba %d)", k, got[k], n)
		}
	}
	if got["index.html fonts_ext"].Level != "info" || got["index.html img_lazy"].Level != "info" {
		return errors.New("spoljni fontovi / odloženo učitavanje")
	}
	for _, p := range rep.Pages {
		if p.Path == "index.html" && p.Score != 100-2-3-3-4-2 {
			return fmt.Errorf("ocena sa brzinom: %d %+v", p.Score, p.Issues)
		}
	}
	for _, c := range []string{"link_text", "render_block", "code_heavy", "img_dims", "fonts_ext", "img_lazy", "bad_link"} {
		if _, ok := got["ponuda.html "+c]; ok {
			return fmt.Errorf("ponuda: %s bez razloga", c)
		}
	}
	// proposals from the page's own text
	if s := got["ponuda.html title_short"].Suggest; s != "Ponuda hleba, peciva i torti | Pekara Mrvica" {
		return fmt.Errorf("predlog naslova: %q", s)
	}
	d := got["ponuda.html desc_short"].Suggest
	if !strings.HasPrefix(d, "Pečemo hleb sa kvascem") || utf8.RuneCountInString(d) > 155 || !strings.HasSuffix(d, ".") {
		return fmt.Errorf("predlog opisa: %q", d)
	}
	if s := suggestFor("title_long", seoParsed{title: strings.Repeat("Hleb i kifle ", 8)}, ""); utf8.RuneCountInString(s) > 60 || strings.HasSuffix(s, " ") {
		return fmt.Errorf("skraćen naslov: %q", s)
	}
	if s := suggestFor("desc_missing", seoParsed{}, "X"); s != "" {
		return errors.New("predlog bez teksta")
	}
	if c := cutWords("Prva rečenica je dovoljno duga ovde. Druga rečenica ide dalje", 45); c != "Prva rečenica je dovoljno duga ovde." {
		return fmt.Errorf("cutWords do kraja rečenice: %q", c)
	}
	if cutWords("Jedna dve tri četiri", 12) != "Jedna dve" {
		return fmt.Errorf("cutWords: %q", cutWords("Jedna dve tri četiri", 12))
	}

	// lazy images in the published copy
	page := `<html><head><script>var t='<img src="x.png">'</script></head><body><img src="1.jpg"><img src="2.jpg"><!-- <img src="k.jpg"> --><img src="3.jpg"><img src="4.jpg" loading="eager"><IMG SRC="5.jpg"></body></html>`
	out := string(lazyImages([]byte(page)))
	if strings.Count(out, `loading="lazy"`) != 2 || !strings.Contains(out, `<img loading="lazy" src="3.jpg">`) || !strings.Contains(out, `<IMG loading="lazy" SRC="5.jpg">`) || strings.Contains(out, `<img loading="lazy" src="2.jpg">`) || strings.Contains(out, `<img loading="lazy" src="x.png">`) || strings.Contains(out, `<img loading="lazy" src="k.jpg">`) {
		return fmt.Errorf("odloženo učitavanje: %s", out)
	}
	if string(lazyImages([]byte(out))) != out {
		return errors.New("druga objava dodaje ponovo")
	}
	if pub := string(seoInject("index.html", []byte(index), SEOBiz{}, "")); strings.Count(pub, `loading="lazy"`) != 3 {
		return fmt.Errorf("objava bez odloženog učitavanja: %d", strings.Count(pub, `loading="lazy"`))
	}
	return nil
}

// searchStats (0.17.0): the gateway counts which pages visitors reached from a
// search engine and which addresses from a search do not exist.
func (t *selfTest) searchStats() error {
	for h, w := range map[string]bool{"google.com": true, "google.rs": true, "bing.com": true, "duckduckgo.com": true, "yandex.ru": true, "search.yahoo.com": true, "facebook.com": false, "instagram.com": false, "": false, "mygoogle.com": false, "googlesyndication.com": false} {
		if searchEngine(h) != w {
			return fmt.Errorf("searchEngine(%s) != %v", h, w)
		}
	}
	if refHost("android-app://com.google.android.googlequicksearchbox/", "x.rs") != "google.com" {
		return errors.New("Google aplikacija na Androidu")
	}
	dir := filepath.Join(t.root, "statistika-pretraga")
	os.MkdirAll(dir, 0o700)
	s := openOwnerStats(dir)
	s.Record("sajt", "/", 200, 1, true, false, "google.rs")
	s.Record("sajt", "/index.html", 200, 1, true, false, "bing.com")
	s.Record("sajt", "/poruci.html", 200, 1, true, false, "google.com")
	s.Record("sajt", "/poruci.html", 200, 1, true, false, "facebook.com")
	s.Record("sajt", "/stari-cenovnik.html", 404, 1, true, false, "google.com")
	s.Record("sajt", "/nema.html", 404, 1, true, false, "")
	s.Record("sajt", "/sa-fejsbuka.html", 404, 1, true, false, "facebook.com")
	s.Record("sajt", "/poruci.html", 200, 1, true, true, "google.com") // a bot
	r := s.reportAt("sajt", 30, time.Now())
	if r.SearchTotal != 3 || len(r.Search) != 2 || r.Search[0].K != "/" || r.Search[0].N != 2 {
		return fmt.Errorf("iz pretrage: %d %+v", r.SearchTotal, r.Search)
	}
	if len(r.SearchMiss) != 1 || r.SearchMiss[0].K != "/stari-cenovnik.html" {
		return fmt.Errorf("nepostojeće iz pretrage: %+v", r.SearchMiss)
	}
	s.dirty = true
	s.save()
	if r2 := openOwnerStats(dir).reportAt("sajt", 30, time.Now()); r2.SearchTotal != 3 || len(r2.SearchMiss) != 1 {
		return errors.New("posle ponovnog pokretanja")
	}
	return nil
}
