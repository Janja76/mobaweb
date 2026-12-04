package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestToCyr(t *testing.T) {
	cases := map[string]string{
		"Ljubav i Njegoš":            "Љубав и Његош",
		"LJUBAV, NJIVA, DŽEP":        "ЉУБАВ, ЊИВА, ЏЕП",
		"Šišanje, feniranje i boja":  "Шишање, фенирање и боја",
		"đak ćuti, žaba čeka":        "ђак ћути, жаба чека",
		"injekcija i nadživeti":      "инјекција и надживети",
		"Wi-Fi i balayage":           "Wi-Fi и balayage",
		"info@salon.rs ili www.x.rs": "info@salon.rs или www.x.rs",
		"1.800 din, od 09:00":        "1.800 дин, од 09:00",
		"Већ ћирилица":               "Већ ћирилица",
	}
	for in, want := range cases {
		if got := toCyr(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestParseSchemaHours(t *testing.T) {
	h := parseSchemaHours("Mo-Fr 09:00-20:00, Sa 09:00-15:00")
	want := [7]string{"09:00-20:00", "09:00-20:00", "09:00-20:00", "09:00-20:00", "09:00-20:00", "09:00-15:00", ""}
	if h != want {
		t.Fatalf("%q", h)
	}
	h = parseSchemaHours("Mo,We 08:00-12:00, We 16:00-19:00, Fr-Mo 10:00-14:00, nešto loše, Tu 25:00-26:99")
	if h[0] != "08:00-12:00, 10:00-14:00" || h[2] != "08:00-12:00, 16:00-19:00" || h[4] != "10:00-14:00" || h[6] != "10:00-14:00" || h[1] != "" {
		t.Fatalf("%q", h)
	}
}

func gTestSite() (GSite, gInput) {
	k := gKindByID("radnja")
	s := newGSite("radnja")
	s.Name, s.Phone, s.Viber, s.Address, s.City, s.Lat, s.Lon = `Cveće "Ruža" <script>alert(1)</script>`, "063 123 4567", true, "Glavna 1", "Požega", "43.84", "20.03"
	s.Hours = parseSchemaHours("Mo-Sa 08:00-20:00")
	in := gInput{Records: map[string][]map[string]string{k.Collection: append(append([]map[string]string{}, k.Records...), map[string]string{"naziv": "</script><img src=x onerror=alert(2)>", "cena": "1 din"})},
		Forms: map[string]FormDef{"porudzbina": *k.Form}, HasMap: true, Now: time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)}
	return s, in
}

func TestRenderGSite(t *testing.T) {
	s, in := gTestSite()
	files := renderGSite(s, in)
	for _, f := range []string{"index.html", "cir/index.html", "sajt.css", "sajt.js", "slova/playfair-display-latin-wght-normal.woff2", "slova/manrope-cyrillic-wght-normal.woff2", "slova/OFL.txt"} {
		if len(files[f]) == 0 {
			t.Fatalf("missing %s", f)
		}
	}
	if _, ok := files["slova/lora-latin-wght-normal.woff2"]; ok {
		t.Fatal("a typeface of another style is in the site")
	}
	lat, cyr := string(files["index.html"]), string(files["cir/index.html"])
	// what the owner and visitors typed never becomes markup
	for _, page := range []string{lat, cyr} {
		if strings.Contains(page, "<script>alert(1)") || strings.Contains(page, "<img src=x") || strings.Contains(page, "</script><img") {
			t.Fatal("text was not escaped")
		}
	}
	if !strings.Contains(lat, `<html lang="sr-Latn">`) || !strings.Contains(cyr, `<html lang="sr-Cyrl">`) || !strings.Contains(cyr, "Поручи") || !strings.Contains(cyr, `href="../sajt.css"`) {
		t.Fatal("the Cyrillic page")
	}
	if !strings.Contains(lat, `hreflang="sr-Cyrl" href="cir/"`) || !strings.Contains(cyr, `hreflang="sr-Latn" href="../"`) {
		t.Fatal("hreflang")
	}
	// the form, sealed in the browser, and in Cyrillic with the field names as they are
	if !strings.Contains(lat, `action="_forms/porudzbina"`) || !strings.Contains(lat, `<script src="_forma.js" defer></script>`) {
		t.Fatal("the form on the Latin page")
	}
	if !strings.Contains(cyr, `action="../_forms/porudzbina"`) || !strings.Contains(cyr, `name="telefon"`) || !strings.Contains(cyr, "Име и презиме") || !strings.Contains(cyr, `<script src="../_forma.js" defer></script>`) {
		t.Fatal("the form on the Cyrillic page")
	}
	// the map: Google right away, the picture from this computer underneath while it loads
	if !strings.Contains(lat, `background-image:url(mapa.png)`) || !strings.Contains(lat, `<iframe src="https://www.google.com/maps?q=43.84,20.03&amp;z=16&amp;output=embed"`) || !strings.Contains(lat, "google.com/maps/dir/?api=1&amp;destination=43.84,20.03") || strings.Contains(lat, "data-prikazi-mapu") {
		t.Fatal("the map")
	}
	if !strings.Contains(lat, "viber://chat?number=38163") {
		t.Fatal("Viber")
	}
	// schema.org: valid JSON, the kind, the address, hours and prices
	m := regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`).FindStringSubmatch(lat)
	var ld map[string]any
	if m == nil || json.Unmarshal([]byte(strings.ReplaceAll(m[1], `<\/`, "</")), &ld) != nil {
		t.Fatalf("JSON-LD: %v", m)
	}
	if ld["@type"] != "Store" || ld["telephone"] != "063 123 4567" || ld["openingHoursSpecification"] == nil || ld["hasOfferCatalog"] == nil {
		t.Fatalf("JSON-LD: %v", ld)
	}
	if strings.Contains(m[1], "</") {
		t.Fatal("</ inside the script")
	}
	// the catalogue: one grid with filter buttons
	if strings.Count(lat, `<ul class="cards">`) != 1 || !strings.Contains(lat, `data-kat="Buketi"`) {
		t.Fatal("the catalogue")
	}
	// published: no marks for missing content
	if strings.Contains(lat, "Ovde ide tvoja fotografija") || strings.Contains(lat, `class="g ph"`) {
		t.Fatal("placeholders on the published page")
	}
	in.Preview = true
	if p := string(renderGSite(s, in)["index.html"]); !strings.Contains(p, "Ovde ide tvoja fotografija") || strings.Contains(p, "_forma.js") {
		t.Fatal("the preview")
	}
}

func TestGPriceAndAccent(t *testing.T) {
	for in, want := range map[string]string{"1.800 din": "1800", "od 3.500 din": "", "po dogovoru": "", "350,50 €": "350"} {
		if got := priceNumber(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
	if accentInk("#ffd400") != "#111111" || accentInk("#1f5bd8") != "#ffffff" {
		t.Fatal("text on the accent")
	}
}

func TestCleanGSite(t *testing.T) {
	s := newGSite("frizer")
	if _, err := cleanGSite(s); err != nil {
		t.Fatal(err)
	}
	bad := []func(*GSite){
		func(x *GSite) { x.Kind = "nepostoji" },
		func(x *GSite) { x.Logo = "../moba.key" },
		func(x *GSite) { x.Logo = "https://drugi.sajt/logo.png" },
		func(x *GSite) { x.Sections[0].F["slika"] = "../../tajna.jpg" },
		func(x *GSite) { x.Sections[0].F["slika"] = "slike/x.html" },
		func(x *GSite) { x.Sections = append(x.Sections, GSection{Type: "skripta"}) },
		func(x *GSite) { x.Sections[0].F["tekst"] = strings.Repeat("a", 9000) },
	}
	for i, f := range bad {
		x := newGSite("frizer")
		f(&x)
		if _, err := cleanGSite(x); err == nil {
			t.Errorf("bad site %d accepted", i)
		}
	}
	x := newGSite("frizer")
	x.Style, x.Accent = "nepoznat", "red"
	x.Sections[1].ID = `"><script>`
	c, err := cleanGSite(x)
	if err != nil || c.Style != "klasika" || c.Accent != "" || !gIDRe.MatchString(c.Sections[1].ID) {
		t.Fatalf("%v %+v", err, c)
	}
}

// the map picture from tiles already on this computer (no network)
func TestMapImage(t *testing.T) {
	n := &Node{dataDir: t.TempDir()}
	var buf bytes.Buffer
	png.Encode(&buf, imageTile())
	z := 16
	lat, lon := 43.8456, 20.0367
	cx := int((lon + 180) / 360 * float64(int(1)<<z))
	for x := cx - 3; x <= cx+3; x++ {
		for _, y := range tileRows(lat, z) {
			p := filepath.Join(n.dataDir, "mapa", strconv.Itoa(z), strconv.Itoa(x), strconv.Itoa(y)+".png")
			os.MkdirAll(filepath.Dir(p), 0o700)
			os.WriteFile(p, buf.Bytes(), 0o600)
		}
	}
	b, err := n.mapImage(lat, lon, z, 768, 512)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil || img.Bounds().Dx() != 768 || img.Bounds().Dy() != 512 {
		t.Fatalf("%v %v", err, img.Bounds())
	}
	// the pin's red head is just above the middle
	r, g, bb, _ := img.At(384, 512/2-30+10).RGBA()
	if r>>8 < 0xc0 || g>>8 > 0x60 || bb>>8 > 0x60 {
		t.Fatalf("no pin: %d %d %d", r>>8, g>>8, bb>>8)
	}
}

func imageTile() *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, 256, 256))
	draw.Draw(m, m.Bounds(), &image.Uniform{color.RGBA{0xf2, 0xef, 0xe9, 0xff}}, image.Point{}, draw.Src)
	return m
}

func tileRows(lat float64, z int) []int {
	s := math.Sin(lat * math.Pi / 180)
	y := int((0.5 - math.Log((1+s)/(1-s))/(4*math.Pi)) * float64(int(1)<<z))
	return []int{y - 2, y - 1, y, y + 1, y + 2}
}

func TestGBuilder032(t *testing.T) {
	s, in := gTestSite()
	s.Accent, s.Accent2 = "#1f5bd8", "#ff8a3d"
	s.Hours = parseSchemaHours("Mo-Su 00:00-24:00")
	for i := range s.Sections {
		if s.Sections[i].Type == "hero" {
			s.Sections[i].F["slika"], s.Sections[i].F["slika_odnos"], s.Sections[i].F["slika_poz"] = "slike/a.jpg", "1/1", "20% 30%"
		}
		if s.Sections[i].Type == "onama" {
			s.Sections[i].F["slika"], s.Sections[i].F["slika_odnos"], s.Sections[i].F["slika_poz"] = "slike/b.jpg", `1/1;background:url(x)`, `0% 0%"><script>`
		}
	}
	f := renderGSite(s, in)
	page, css := string(f["index.html"]), string(f["sajt.css"])
	if !strings.Contains(page, `<figure class="hero-img" style="aspect-ratio:1/1"><img src="slike/a.jpg"`) || !strings.Contains(page, `style="object-position:20% 30%"`) {
		t.Fatal("the hero picture's shape and point")
	}
	if strings.Contains(page, "background:url") || strings.Contains(page, `0% 0%">`) {
		t.Fatal("a bad shape or point reached the page")
	}
	if !strings.Contains(css, "--acc2:#ff8a3d") || !strings.Contains(css, "--acc:#1f5bd8") {
		t.Fatal("the two colours")
	}
	if !strings.Contains(page, ">non-stop<") || !strings.Contains(page, `"closes":"23:59"`) {
		t.Fatal("round the clock")
	}
	x := newGSite("frizer")
	x.Accent2 = "plavo"
	if c, err := cleanGSite(x); err != nil || c.Accent2 != "" {
		t.Fatal("a bad second colour must be dropped")
	}
}

func TestGBuilder033(t *testing.T) {
	s, in := gTestSite()
	s.English = true
	s.HoursNote, s.HoursNoteEn = "Praznicima ne radimo", "Closed on holidays"
	s.Cyr = map[string]string{"Glavna 1": "Главна један"}
	for i := range s.Sections {
		if s.Sections[i].Type == "hero" {
			s.Sections[i].F["naslov_en"] = "Flowers for every day"
		}
	}
	s.Sections = append(s.Sections,
		GSection{ID: "tim", Type: "tim", On: true, F: map[string]string{"kolekcija": "tim"}},
		GSection{ID: "recenzije", Type: "recenzije", On: true, F: map[string]string{"kolekcija": "recenzije"}},
		GSection{ID: "pitanja", Type: "pitanja", On: true, F: map[string]string{"kolekcija": "pitanja"}})
	in.Records["tim"] = []map[string]string{{"ime": "Ana", "uloga": "Cvećarka", "uloga_en": "Florist"}}
	in.Records["recenzije"] = []map[string]string{{"ime": "Marko", "tekst": "Divno <b>cveće</b>", "ocena": "4", "izvor": "Google"}}
	in.Records["pitanja"] = []map[string]string{{"pitanje": "Da li dostavljate?", "odgovor": "Da, u gradu.", "pitanje_en": "Do you deliver?", "odgovor_en": "Yes, in town."}}
	f := renderGSite(s, in)
	en, lat, cyr := string(f["en/index.html"]), string(f["index.html"]), string(f["cir/index.html"])
	if en == "" || !strings.Contains(en, `<html lang="en">`) || !strings.Contains(en, "Flowers for every day") || !strings.Contains(en, ">Call ") || !strings.Contains(en, "Opening hours") {
		t.Fatal("the English page")
	}
	if !strings.Contains(en, "Closed on holidays") || !strings.Contains(en, "Florist") || !strings.Contains(en, "Do you deliver?") || !strings.Contains(en, ">Full name") {
		t.Fatal("English fields, records and form labels")
	}
	if !strings.Contains(lat, `hreflang="en" href="en/"`) || !strings.Contains(en, `href="../cir/"`) || !strings.Contains(cyr, `href="../en/"`) {
		t.Fatal("the language links")
	}
	if !strings.Contains(cyr, "Главна један") {
		t.Fatal("hand-written Cyrillic")
	}
	// the review stays in the person's words, escaped; four stars
	if !strings.Contains(lat, "Divno &lt;b&gt;cveće&lt;/b&gt;") || !strings.Contains(cyr, "Divno &lt;b&gt;cveće") || !strings.Contains(lat, `aria-label="Ocena 4 od 5">★★★★<span>★</span>`) {
		t.Fatal("the review")
	}
	if !strings.Contains(lat, `"@type":"FAQPage"`) || !strings.Contains(lat, "<summary>Da li dostavljate?</summary>") {
		t.Fatal("the questions")
	}
	// without records these parts are not on the published page
	delete(in.Records, "tim")
	if strings.Contains(string(renderGSite(s, in)["index.html"]), `class="sec tim"`) {
		t.Fatal("an empty team on the page")
	}
	// the same Cyrillic as the automatic one is not kept
	x := newGSite("frizer")
	x.Cyr = map[string]string{"Salon": "Салон", "Lana": "Лана*"}
	c, _ := cleanGSite(x)
	if _, ok := c.Cyr["Salon"]; ok || c.Cyr["Lana"] != "Лана*" {
		t.Fatalf("%v", c.Cyr)
	}
}

// 0.33.1: saving must not swap GB.site for the server's copy, or the open part's
// switches and fields keep pointing at the old objects and the next change is lost
func TestGBuilderSaveKeepsObjects(t *testing.T) {
	i := strings.Index(panelHTML, "function gbSave(")
	if i < 0 {
		t.Fatal("gbSave")
	}
	body := panelHTML[i:]
	body = body[:strings.Index(body, "\n")]
	if strings.Contains(body, "GB.site=") || !strings.Contains(body, "post('/api/graditelj',{site:GB.site})") {
		t.Fatal("gbSave replaces GB.site")
	}
}

// 0.34.0: typefaces, the menu only for parts that show, booking only with its
// calendar, the second colour on the bands, "Moba Website", the linked folder list
func TestGBuilder034(t *testing.T) {
	s, in := gTestSite()
	s.Font = "montserrat-lora"
	s.Accent2 = "#2f6b4f"
	s.Sections = append(s.Sections,
		GSection{ID: "galerija", Type: "galerija", On: true, F: map[string]string{}},
		GSection{ID: "termini", Type: "termini", On: true, F: map[string]string{"kalendar": "nema"}})
	in.Cals = map[string]bool{"termini": true}
	f := renderGSite(s, in)
	lat, css := string(f["index.html"]), string(f["sajt.css"])
	for _, want := range []string{"slova/montserrat-latin-wght-normal.woff2", "slova/montserrat-cyrillic-wght-normal.woff2", "slova/lora-latin-ext-wght-normal.woff2"} {
		if len(f[want]) == 0 {
			t.Fatal("font file " + want)
		}
	}
	if !strings.Contains(css, "--fh:'Montserrat',system-ui") || !strings.Contains(css, "--fb:'Lora',Georgia,serif") || !strings.Contains(css, "--hw:700") {
		t.Fatal("fonts in the CSS")
	}
	if !strings.Contains(css, "--soft:color-mix(in srgb,var(--acc2) 9%") || !strings.Contains(css, "--acc2:#2f6b4f") || strings.Contains(css, "color:var(--acc2)") {
		t.Fatal("the second colour")
	}
	if strings.Contains(lat, `href="#galerija"`) || strings.Contains(lat, `id="galerija"`) {
		t.Fatal("gallery without photos in the menu")
	}
	if !strings.Contains(lat, `href="#onama"`) && !strings.Contains(lat, `href="#usluge"`) {
		t.Fatal("the menu lost its links: " + lat[:2000])
	}
	if strings.Contains(lat, `id="termini"`) || strings.Contains(lat, "_book.js") || strings.Contains(lat, `href="#termini"`) {
		t.Fatal("booking without its calendar")
	}
	if !strings.Contains(lat, ">Moba Website</a>") || !strings.Contains(string(f["cir/index.html"]), ">Moba Website</a>") {
		t.Fatal("Moba Website")
	}
	// with photos, the gallery is back in the menu; with the calendar, booking too
	s.Sections[len(s.Sections)-2].F["slike"] = "slike/a.jpg"
	s.Sections[len(s.Sections)-1].F["kalendar"] = "termini"
	lat = string(renderGSite(s, in)["index.html"])
	if !strings.Contains(lat, `href="#galerija"`) || !strings.Contains(lat, `id="termini"`) {
		t.Fatal("gallery / booking back")
	}
	// in the preview, booking without a calendar says what to do
	in.Preview = true
	s.Sections[len(s.Sections)-1].F["kalendar"] = ""
	if !strings.Contains(string(renderGSite(s, in)["index.html"]), "Napravi kalendar u Rezervacijama") {
		t.Fatal("preview of booking")
	}
	// an unknown typeface is dropped
	x := s
	x.Font = "comic-sans"
	if c, err := cleanGSite(x); err != nil || c.Font != "" {
		t.Fatal("unknown font")
	}
	// the list in a linked folder: only names inside it
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, gLinkFile), []byte(`["index.html","cir/index.html","../van.html","/etc/x","./a","slike/b.jpg",".moba-graditelj"]`), 0o600)
	if got := strings.Join(gLinkRead(dir), ","); got != "index.html,cir/index.html,slike/b.jpg" {
		t.Fatal("link list: " + got)
	}
}

// 0.35.0: twenty styles: each its own, readable (ink and muted on the page), with its typefaces
func TestGStyles035(t *testing.T) {
	lum := func(h string) float64 {
		v, _ := strconv.ParseUint(h[1:], 16, 32)
		c := func(x uint64) float64 {
			f := float64(x) / 255
			if f <= 0.03928 {
				return f / 12.92
			}
			return math.Pow((f+0.055)/1.055, 2.4)
		}
		return 0.2126*c(v>>16&255) + 0.7152*c(v>>8&255) + 0.0722*c(v&255)
	}
	ratio := func(a, b string) float64 {
		x, y := lum(a), lum(b)
		if x < y {
			x, y = y, x
		}
		return (x + 0.05) / (y + 0.05)
	}
	if len(gStyles) < 20 {
		t.Fatal("styles:", len(gStyles))
	}
	seen := map[string]bool{}
	for i, st := range gStyles {
		if seen[st.ID] || gStyleByID(st.ID).ID != st.ID {
			t.Fatal("id " + st.ID)
		}
		seen[st.ID] = true
		if ratio(st.Ink, st.Paper) < 7 || ratio(st.Muted, st.Paper) < 4.5 {
			t.Fatalf("%s: contrast %.1f / %.1f", st.ID, ratio(st.Ink, st.Paper), ratio(st.Muted, st.Paper))
		}
		if i >= 4 && gStyleCSS[st.ID] == "" {
			t.Fatal("no rules of its own: " + st.ID)
		}
		s, in := gTestSite()
		s.Style = st.ID
		f := renderGSite(s, in)
		css := string(f["sajt.css"])
		if !strings.Contains(string(f["index.html"]), `class="st-`+st.ID+` `) || (i >= 4 && !strings.Contains(css, gStyleCSS[st.ID])) {
			t.Fatal("render " + st.ID)
		}
		if st.Dark != strings.Contains(css, "color-scheme:dark") {
			t.Fatal("dark " + st.ID)
		}
		for _, fam := range []string{st.Head, st.Body} {
			if len(f["slova/"+strings.ToLower(strings.ReplaceAll(fam, " ", "-"))+"-cyrillic-wght-normal.woff2"]) == 0 {
				t.Fatal("typeface " + fam + " for " + st.ID)
			}
		}
		for id, rules := range gStyleCSS { // another style's rules are not in this sajt.css
			if id != st.ID && strings.Contains(css, rules) {
				t.Fatal(st.ID + " has the rules of " + id)
			}
		}
	}
}

// 0.36.0: the portfolio (0.36.1: "Atelje"): works with photos, categories to filter by, safe links, three scripts
func TestGBuilder036(t *testing.T) {
	k := gKindByID("portfolio")
	if k == nil || k.Form == nil || gSchemaType("portfolio") == "" {
		t.Fatal("the portfolio kind")
	}
	has := false
	for _, x := range k.Sections {
		has = has || (x.Type == "radovi" && x.F["kolekcija"] == "radovi")
	}
	if !has || len(gPartCollections["radovi"]) == 0 {
		t.Fatal("the works part")
	}
	s, in := gTestSite()
	s.English = true
	s.Sections = append(s.Sections, GSection{ID: "radovi", Type: "radovi", On: true, F: map[string]string{"kolekcija": "radovi", "naslov": "Radovi"}})
	in.Records["radovi"] = []map[string]string{
		{"naslov": "Venčanje", "kategorija": "Venčanja", "godina": "2026", "slika": "slike/v.jpg", "link": "https://example.com/v", "naslov_en": "A wedding", "kategorija_en": "Weddings"},
		{"naslov": "Kafeterija", "kategorija": "Za firme", "slika": "https://drugi.sajt/x.jpg", "link": "javascript:alert(1)"},
		{"naslov": "Porodica", "kategorija": "Venčanja"},
	}
	f := renderGSite(s, in)
	lat, cyr, en := string(f["index.html"]), string(f["cir/index.html"]), string(f["en/index.html"])
	for _, want := range []string{`href="#radovi"`, `<ul class="works">`, `data-kat="Venčanja"`, `<button type="button" data-kat="Za firme">`, `src="slike/v.jpg" alt="Venčanje"`, `href="https://example.com/v"`, "Venčanja · 2026"} {
		if !strings.Contains(lat, want) {
			t.Fatal("works: " + want)
		}
	}
	if strings.Contains(lat, "javascript:") || strings.Contains(lat, "drugi.sajt") {
		t.Fatal("a link or a picture that must not be there")
	}
	if !strings.Contains(cyr, "Венчање") || !strings.Contains(en, "A wedding") || !strings.Contains(en, `data-kat="Weddings"`) || !strings.Contains(en, ">Work</a>") {
		t.Fatal("works in Cyrillic and English")
	}
	// one category: no filter
	in.Records["radovi"] = in.Records["radovi"][:1]
	if strings.Contains(string(renderGSite(s, in)["index.html"]), `aria-label="Kategorije"`) {
		t.Fatal("a filter for one category")
	}
	// none: not on the site, a note in the preview
	delete(in.Records, "radovi")
	if strings.Contains(string(renderGSite(s, in)["index.html"]), `id="radovi"`) {
		t.Fatal("works without works")
	}
	in.Preview = true
	if !strings.Contains(string(renderGSite(s, in)["index.html"]), "Radove upisuješ u Podacima") {
		t.Fatal("preview note")
	}
}

// 0.37.0: the blog: addresses, dates, the text, a page for each post in three versions
func TestGBuilder037(t *testing.T) {
	if gSlug("Šta je ŽELJA đaka? 100% (ili ne)") != "sta-je-zelja-djaka-100-ili-ne" || gSlug("!!!") != "" {
		t.Fatal("slug: " + gSlug("Šta je ŽELJA đaka? 100% (ili ne)"))
	}
	if gDate("2026-12-04").Day() != 4 || gDate("4.12.2026.").Month() != 12 || !gDate("sutra").IsZero() || !gDate("40.13.2026").IsZero() {
		t.Fatal("dates")
	}
	posts := gPosts([]map[string]string{
		{"naslov": "Stari", "datum": "2025-01-01"},
		{"naslov": "Novi tekst", "datum": "4.12.2026"},
		{"naslov": "Novi tekst", "datum": "2026-06-01"},
		{"naslov": "Svoja adresa", "datum": "2026-01-01", "adresa": "moja-adresa"},
		{"naslov": "Loša adresa", "adresa": "../van"},
		{"naslov": ""},
	})
	var got []string
	for _, p := range posts {
		got = append(got, p.Slug)
	}
	if strings.Join(got, ",") != "novi-tekst,novi-tekst-2,moja-adresa,stari,losa-adresa" {
		t.Fatal("posts: " + strings.Join(got, ","))
	}
	art := gText{}.article("Prvi <b>pasus</b>\nnovi red\n\n## Podnaslov\n\n- jedan\n- dva")
	if art != "<p>Prvi &lt;b&gt;pasus&lt;/b&gt;<br>novi red</p>\n<h2>Podnaslov</h2>\n<ul><li>jedan</li><li>dva</li></ul>\n" {
		t.Fatal("article: " + art)
	}
	s, in := gTestSite()
	s.English = true
	s.Sections = append(s.Sections, GSection{ID: "blog", Type: "blog", On: true, F: map[string]string{"kolekcija": "blog", "naslov": "Novosti", "broj": "2"}})
	in.Records["blog"] = []map[string]string{
		{"naslov": "Cveće za zimu", "datum": "2026-12-01", "uvod": "Šta cveta zimi", "tekst": "Prvi pasus.\n\n## Lale", "slika": "slike/z.jpg", "naslov_en": "Winter flowers"},
		{"naslov": "Druga priča", "datum": "2026-11-01"},
		{"naslov": "Treća priča", "datum": "2026-10-01"},
	}
	f := renderGSite(s, in)
	home := string(f["index.html"])
	for _, want := range []string{`href="#blog"`, `<a href="blog/cvece-za-zimu/">`, `<a href="blog/druga-prica/">`, `href="blog/">Svi tekstovi`, "1. decembar 2026."} {
		if !strings.Contains(home, want) {
			t.Fatal("home: " + want)
		}
	}
	if strings.Contains(home, "treca-prica") {
		t.Fatal("more posts than asked for on the home page")
	}
	post := string(f["blog/cvece-za-zimu/index.html"])
	for _, want := range []string{`href="../../sajt.css"`, `src="../../slike/z.jpg"`, `"@type":"BlogPosting"`, `"datePublished":"2026-12-01"`, "<h2>Lale</h2>", `href="../druga-prica/"`, `href="../../cir/blog/cvece-za-zimu/"`, `href="../../"`} {
		if !strings.Contains(post, want) {
			t.Fatal("post: " + want)
		}
	}
	cyr := string(f["cir/blog/cvece-za-zimu/index.html"])
	if !strings.Contains(cyr, `href="../../../sajt.css"`) || !strings.Contains(cyr, "Цвеће за зиму") || !strings.Contains(cyr, "1. децембар 2026.") || !strings.Contains(cyr, `href="../../../blog/cvece-za-zimu/"`) {
		t.Fatal("Cyrillic post")
	}
	en := string(f["en/blog/cvece-za-zimu/index.html"])
	if !strings.Contains(en, "Winter flowers") || !strings.Contains(en, "1 December 2026") || !strings.Contains(string(f["en/index.html"]), "Read more") {
		t.Fatal("English post")
	}
	if !strings.Contains(string(f["blog/index.html"]), "treca-prica/") || !strings.Contains(string(f["cir/blog/index.html"]), "Новости") {
		t.Fatal("the list of all posts")
	}
	// no posts: no pages, no link
	delete(in.Records, "blog")
	f = renderGSite(s, in)
	if len(f["blog/index.html"]) > 0 || strings.Contains(string(f["index.html"]), `href="#blog"`) {
		t.Fatal("blog without posts")
	}
	if gKindByID("blog") == nil || gKindByID("blog").Form == nil {
		t.Fatal("the blog kind")
	}
}
