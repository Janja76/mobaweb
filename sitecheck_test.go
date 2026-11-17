package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSite(t *testing.T, files map[string]string) string {
	dir := t.TempDir()
	for p, c := range files {
		fp := filepath.Join(dir, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(fp), 0o755)
		if err := os.WriteFile(fp, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCheckSite(t *testing.T) {
	setUILang("sr")
	dir := writeSite(t, map[string]string{
		"index.html": `<html><head><title>Cvećara</title><meta name="description" content="Cveće"><link rel="stylesheet" href="css/stil.css">
<script src="http://cdn.example.com/x.js"></script></head><body>
<a href="onama">O nama</a> <a href="kontakt.html">Kontakt</a> <a href="https://google.com">G</a> <a href="#gore">gore</a>
<img src="img/Ruza.JPG"> <img src="img/nema.png"> <img srcset="img/ruza.jpg 1x, img/ruza2.jpg 2x">
<form action="_forms/kontakt"></form> <script src="_book.js" defer></script> <script src="/s/abc/_book.js"></script> <a href="_status">status</a> <a href="C:\Users\mj\sajt\a.html">x</a> <a href="mailto:a@b.rs">m</a>
<!-- <img src="komentar.png"> -->
<script>var u = "nepostoji.html"; fetch('_data/proizvodi')</script>
<div style="background:url('img/pozadina.jpg')"></div></body></html>`,
		"onama.html":           `<html><head><title>O nama</title></head><body><a href="index.html">nazad</a> <a href="/">pocetna</a> <a href="podfolder/">pf</a></body></html>`,
		"podfolder/index.html": `<title>x</title><meta name="description" content="y"><a href="../index.html">n</a> <a href="../../van.html">van</a>`,
		"css/stil.css":         `body{background:url(../img/pozadina.jpg)} .x{background:url("../img/fali.png")} @import "font.css";`,
		"img/ruza.jpg":         "x",
		"img/pozadina.jpg":     "x",
		"js/config.js":         `const supabaseKey = "eyJhbGciOiJIUzI1NiJ9.eyJyb2xlIjoic2VydmljZV9yb2xlIiwiaXNzIjoic3VwYWJhc2UifQ.abcdefghijklmnop";`,
		"baza.sql":             "drop table x;",
		"akcija.html":          `<title>A</title><meta name="description" content="a"><meta name="moba-expires" content="sutra uveče">`,
		"stara.html":           `<title>S</title><meta name="description" content="s"><meta name="moba-expires" content="2020-01-01 10:00">`,
		"nova.html":            `<title>N</title><meta name="description" content="n"><meta name="moba-expires" content="31.12.2099. 18:00">`,
	})
	r, err := checkSite(dir)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, i := range r.Issues {
		all = append(all, i.Level+" | "+i.File+" | "+i.Msg)
	}
	txt := strings.Join(all, "\n")
	want := []string{
		"error | index.html | „kontakt.html“: link vodi na stranicu koja ne postoji",
		"error | index.html | „img/Ruza.JPG“: fajl se zove „img/ruza.jpg“",
		"error | index.html | „img/nema.png“: fajl ne postoji",
		"error | index.html | „img/ruza2.jpg“: fajl ne postoji",
		"warn | index.html | „http://cdn.example.com/x.js“ se učitava preko http://",
		"error | index.html | „C:\\Users\\mj\\sajt\\a.html“ je putanja sa tvog računara",
		"error | css/stil.css | „../img/fali.png“: fajl ne postoji",
		"error | css/stil.css | „font.css“: fajl ne postoji",
		"error | podfolder/index.html | „../../van.html“ vodi van foldera sajta",
		"warn | js/config.js | Supabase „service_role“",
		"warn | baza.sql | ovaj fajl će biti javno dostupan",
		"tip | onama.html | stranica nema opis",
		"warn | akcija.html | „sutra uveče“ u <meta name=\"moba-expires\"> nije vreme koje Moba razume",
		"warn | stara.html | stranica je istekla 01.01.2020. 10:00",
	}
	for _, w := range want {
		if !strings.Contains(txt, w) {
			t.Errorf("missing: %s\n--- got:\n%s", w, txt)
		}
	}
	for _, bad := range []string{"komentar.png", "nepostoji.html", "onama“", "google", "mailto", "_forms", "_book.js", "_status", "„/“", "podfolder/“", "pozadina.jpg“", "#gore", "nova.html"} {
		if strings.Contains(txt, bad) {
			t.Errorf("false alarm %q:\n%s", bad, txt)
		}
	}
	if r.Pages != 6 {
		t.Errorf("pages = %d", r.Pages)
	}
	// a clean site
	clean := writeSite(t, map[string]string{"index.html": `<title>A</title><meta name="description" content="b"><a href="b.html">b</a>`, "b.html": `<title>B</title><meta name="description" content="c">`})
	r, _ = checkSite(clean)
	if r.Errors+r.Warns+r.Tips != 0 {
		t.Errorf("clean site has issues: %+v", r.Issues)
	}
}

func TestHistory(t *testing.T) {
	data := t.TempDir()
	h := openHistory(data)
	site := writeSite(t, map[string]string{"index.html": "v1", "a.css": "a", "img/x.png": "big"})
	if err := h.Record(site, 1, 0); err != nil {
		t.Fatal(err)
	}
	h.Record(site, 2, 0) // same files (only data changed): not recorded
	if n := len(h.List()); n != 1 {
		t.Fatalf("versions = %d", n)
	}
	os.WriteFile(filepath.Join(site, "index.html"), []byte("v2"), 0o644)
	os.Remove(filepath.Join(site, "a.css"))
	os.WriteFile(filepath.Join(site, "b.html"), []byte("b"), 0o644)
	h.Record(site, 3, 0)
	l := h.List()
	if len(l) != 2 || l[0].Version != 3 {
		t.Fatalf("list %+v", l)
	}
	c := l[0].Change
	if strings.Join(c.Added, ",") != "b.html" || strings.Join(c.Changed, ",") != "index.html" || strings.Join(c.Removed, ",") != "a.css" {
		t.Errorf("change %+v", c)
	}
	// stored once by content: x.png kept a single blob
	blobs, _ := os.ReadDir(filepath.Join(data, "history", "blobs"))
	if len(blobs) != 5 { // v1, a, big, v2, b
		t.Errorf("blobs = %d", len(blobs))
	}
	out := t.TempDir()
	if err := h.Extract(1, out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "index.html")); string(b) != "v1" {
		t.Errorf("extract got %q", b)
	}
	if b, ok := h.File(3, "b.html"); !ok || string(b) != "b" {
		t.Errorf("file %q %v", b, ok)
	}
	// reopen from disk and prune beyond the limit
	h = openHistory(data)
	for i := 0; i < historyKeep+3; i++ {
		os.WriteFile(filepath.Join(site, "index.html"), []byte{byte('A' + i)}, 0o644)
		h.Record(site, int64(10+i), 0)
	}
	if n := len(h.List()); n != historyKeep {
		t.Errorf("kept %d", n)
	}
	if h.Has(1) || h.Extract(1, t.TempDir()) == nil {
		t.Error("old version still there")
	}
	blobs, _ = os.ReadDir(filepath.Join(data, "history", "blobs"))
	if len(blobs) > historyKeep+3 {
		t.Errorf("blobs not pruned: %d", len(blobs))
	}
}
