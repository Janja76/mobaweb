package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The builder's page (0.31.0): from a GSite, the files of a one-page site.
// index.html is in Latin and cir/index.html in Cyrillic; both use sajt.css,
// sajt.js and the typefaces of the chosen style (only those).

//go:embed graditelj/slova
var gFontFS embed.FS

// gInput: what the page is made from, next to the description itself.
type gInput struct {
	Records map[string][]map[string]string // Data collections by name
	Forms   map[string]FormDef
	Busy    [][2]string // occupied days (from–to, YYYY-MM-DD), for "zauzetost"
	HasMap  bool        // mapa.png is in the site folder
	Preview bool        // in the panel: empty parts show where content goes
	Now     time.Time
}

var hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// gText: the text in the page's script (Cyrillic made from Latin, or written by hand).
type gText struct {
	cyr  bool
	hand map[string]string
}

func (t gText) s(lat string) string {
	if !t.cyr || lat == "" {
		return lat
	}
	if c, ok := t.hand[lat]; ok && c != "" {
		return c
	}
	return toCyr(lat)
}

// e: escaped text in the page's script
func (t gText) e(lat string) string { return html.EscapeString(t.s(lat)) }

// para: text with empty lines as paragraphs and single line breaks kept
func (t gText) para(lat string) string {
	var b strings.Builder
	for _, p := range strings.Split(strings.ReplaceAll(strings.TrimSpace(lat), "\r\n", "\n"), "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			b.WriteString("<p>" + strings.ReplaceAll(t.e(p), "\n", "<br>") + "</p>")
		}
	}
	return b.String()
}

var gMenuLabel = map[string]string{"onama": "O nama", "usluge": "Cene", "galerija": "Galerija", "termini": "Termini", "zauzetost": "Datumi", "upit": "Kontakt", "kontakt": "Kontakt"}

var gDays = []string{"Ponedeljak", "Utorak", "Sreda", "Četvrtak", "Petak", "Subota", "Nedelja"}

// renderGSite: the files of the site.
func renderGSite(s GSite, in gInput) map[string][]byte {
	files := map[string][]byte{}
	st := gStyleByID(s.Style)
	files["index.html"] = []byte(renderGPage(s, st, in, gText{}))
	files["cir/index.html"] = []byte(renderGPage(s, st, in, gText{cyr: true, hand: s.Cyr}))
	files["sajt.css"] = []byte(gCSS(s, st))
	files["sajt.js"] = []byte(gJS)
	for _, fam := range uniq([]string{st.Head, st.Body}) {
		slug := strings.ToLower(strings.ReplaceAll(fam, " ", "-"))
		for _, sub := range []string{"latin", "latin-ext", "cyrillic"} {
			name := slug + "-" + sub + "-wght-normal.woff2"
			if b, err := gFontFS.ReadFile("graditelj/slova/" + name); err == nil {
				files["slova/"+name] = b
			}
		}
	}
	if b, err := gFontFS.ReadFile("graditelj/slova/OFL.txt"); err == nil {
		files["slova/OFL.txt"] = b
	}
	return files
}

func uniq(l []string) []string {
	var out []string
	for _, x := range l {
		if !contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func (s GSite) onSections() []GSection {
	var out []GSection
	for _, x := range s.Sections {
		if x.On {
			out = append(out, x)
		}
	}
	return out
}

// ctaTarget: where the main button leads (the first part that takes a request)
func (s GSite) cta() (label, target string) {
	k := gKindByID(s.Kind)
	if k != nil {
		label = k.CTA
	}
	for _, x := range s.onSections() {
		if x.Type == "hero" && x.F["dugme"] != "" {
			label = x.F["dugme"]
			if x.F["cilj"] != "" && s.has(x.F["cilj"]) {
				return label, x.F["cilj"]
			}
		}
	}
	for _, t := range []string{"termini", "upit", "zauzetost", "kontakt"} {
		if s.has(t) {
			return label, t
		}
	}
	return label, ""
}

func (s GSite) has(t string) bool {
	for _, x := range s.onSections() {
		if x.Type == t || x.ID == t {
			return true
		}
	}
	return false
}

func digits(p string) string {
	var b strings.Builder
	for i, r := range p {
		if (r >= '0' && r <= '9') || (r == '+' && i == 0) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// viberNum: a Serbian number for Viber (+381…)
func viberNum(p string) string {
	d := digits(p)
	if strings.HasPrefix(d, "0") {
		d = "+381" + d[1:]
	}
	return d
}

func renderGPage(s GSite, st gStyle, in gInput, t gText) string {
	root, other, otherLabel, lang := "", "cir/", "ЋИР", "sr-Latn"
	if t.cyr {
		root, other, otherLabel, lang = "../", "../", "LAT", "sr-Cyrl"
	}
	secs := s.onSections()
	heroText := ""
	for _, x := range secs {
		if x.Type == "hero" {
			heroText = x.F["tekst"]
		}
	}
	ctaLabel, ctaTarget := s.cta()
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	title := t.s(s.Name)
	if heroText != "" {
		for _, x := range secs {
			if x.Type == "hero" && x.F["naslov"] != "" {
				title += " · " + t.s(x.F["naslov"])
			}
		}
	}
	w("<!doctype html>\n<html lang=\"%s\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n", lang)
	w("<title>%s</title>\n<meta name=\"description\" content=\"%s\">\n", html.EscapeString(title), t.e(cut(heroText, 160)))
	w("<link rel=\"alternate\" hreflang=\"sr-Latn\" href=\"%s\">\n<link rel=\"alternate\" hreflang=\"sr-Cyrl\" href=\"%scir/\">\n", map[bool]string{false: "./", true: "../"}[t.cyr], root)
	w("<meta property=\"og:title\" content=\"%s\">\n<meta property=\"og:description\" content=\"%s\">\n<meta property=\"og:type\" content=\"website\">\n", t.e(s.Name), t.e(cut(heroText, 200)))
	if img := s.firstImage(); img != "" {
		w("<meta property=\"og:image\" content=\"%s%s\">\n", root, html.EscapeString(img))
	}
	w("<meta name=\"theme-color\" content=\"%s\">\n", s.accent(st))
	w("<link rel=\"preload\" href=\"%sslova/%s-latin-wght-normal.woff2\" as=\"font\" type=\"font/woff2\" crossorigin>\n", root, strings.ToLower(strings.ReplaceAll(st.Head, " ", "-")))
	w("<link rel=\"stylesheet\" href=\"%ssajt.css\">\n", root)
	w("<script type=\"application/ld+json\">%s</script>\n", s.jsonLD(t, in))
	w("</head>\n<body class=\"st-%s k-%s\">\n<a class=\"skip\" href=\"#glavno\">%s</a>\n", st.ID, html.EscapeString(s.Kind), t.e("Preskoči na sadržaj"))
	// header
	w("<header class=\"top\" id=\"vrh\"><div class=\"wrap\">\n<a class=\"brand\" href=\"#vrh\">")
	if s.Logo != "" {
		w("<img src=\"%s%s\" alt=\"\" width=\"40\" height=\"40\">", root, html.EscapeString(s.Logo))
	}
	w("<span>%s</span></a>\n<nav class=\"menu\" id=\"meni\" aria-label=\"%s\">", t.e(s.Name), t.e("Meni"))
	seenLabel := map[string]bool{}
	for _, x := range secs {
		lab := x.F["meni"]
		if lab == "" {
			lab = gMenuLabel[x.Type]
			if x.Type == "usluge" && x.F["naslov"] != "" && len([]rune(x.F["naslov"])) <= 16 {
				lab = x.F["naslov"]
			}
			if x.Type == "upit" && x.F["naslov"] != "" && len([]rune(x.F["naslov"])) <= 18 {
				lab = x.F["naslov"]
			}
		}
		if lab == "" || seenLabel[lab] {
			continue
		}
		seenLabel[lab] = true
		w("<a href=\"#%s\">%s</a>", x.ID, t.e(lab))
	}
	w("</nav>\n<div class=\"top-r\"><a class=\"script\" href=\"%s\" hreflang=\"%s\" lang=\"%s\">%s</a>", other, map[bool]string{false: "sr-Cyrl", true: "sr-Latn"}[t.cyr], map[bool]string{false: "sr-Cyrl", true: "sr-Latn"}[t.cyr], otherLabel)
	if ctaTarget != "" {
		w("<a class=\"btn sm\" href=\"#%s\">%s</a>", ctaTarget, t.e(ctaLabel))
	}
	w("<button class=\"burger\" type=\"button\" aria-expanded=\"false\" aria-controls=\"meni\" aria-label=\"%s\"><span></span><span></span><span></span></button></div>\n</div></header>\n<main id=\"glavno\">\n", t.e("Meni"))
	hoursJSON, _ := json.Marshal(s.Hours)
	for _, x := range secs {
		f := x.F
		switch x.Type {
		case "hero":
			img := f["slika"]
			cls := "hero"
			if img == "" && !in.Preview {
				cls += " hero-type"
			}
			w("<section class=\"%s\" id=\"%s\"><div class=\"wrap\">\n<div class=\"hero-txt\">", cls, x.ID)
			w("<p class=\"now\" data-sati='%s' data-napomena=\"%s\" hidden></p>", html.EscapeString(string(hoursJSON)), t.e(s.HoursNote))
			w("<h1>%s</h1>", t.e(nz(f["naslov"], s.Name)))
			if f["naslov"] != "" && f["naslov"] != s.Name {
				w("<p class=\"firm\">%s</p>", t.e(s.Name))
			}
			if f["tekst"] != "" {
				w("<div class=\"lead\">%s</div>", t.para(f["tekst"]))
			}
			w("<div class=\"acts\">")
			if ctaTarget != "" {
				w("<a class=\"btn\" href=\"#%s\">%s</a>", ctaTarget, t.e(ctaLabel))
			}
			if s.Phone != "" {
				w("<a class=\"btn ghost\" href=\"tel:%s\">%s %s</a>", digits(s.Phone), t.e("Pozovi"), html.EscapeString(s.Phone))
			}
			w("</div>")
			if s.Address != "" {
				w("<p class=\"facts\">%s</p>", t.e(strings.TrimSuffix(s.Address+", "+s.City, ", ")))
			}
			w("</div>")
			if img != "" {
				w("<figure class=\"hero-img\"%s><img src=\"%s%s\" alt=\"%s\" fetchpriority=\"high\"%s></figure>", gRatio(f), root, html.EscapeString(img), t.e(nz(f["opis_slike"], s.Name)), gPos(f))
			} else if in.Preview {
				w("<figure class=\"hero-img ph\"><span>%s</span></figure>", t.e("Ovde ide tvoja fotografija"))
			}
			w("\n</div></section>\n")
		case "onama":
			w("<section class=\"sec onama\" id=\"%s\"><div class=\"wrap split\">\n<div>", x.ID)
			w("<h2>%s</h2>%s", t.e(nz(f["naslov"], "O nama")), t.para(f["tekst"]))
			if f["oprema"] != "" {
				w("<ul class=\"chips\">")
				for _, l := range lines(f["oprema"]) {
					w("<li>%s</li>", t.e(l))
				}
				w("</ul>")
			}
			w("</div>")
			if f["slika"] != "" {
				w("<figure class=\"pic\"%s><img src=\"%s%s\" alt=\"%s\" loading=\"lazy\"%s></figure>", gRatio(f), root, html.EscapeString(f["slika"]), t.e(nz(f["opis_slike"], f["naslov"])), gPos(f))
			} else if in.Preview {
				w("<figure class=\"pic ph\"><span>%s</span></figure>", t.e("Fotografija (nije obavezna)"))
			}
			w("\n</div></section>\n")
		case "usluge":
			recs := in.Records[f["kolekcija"]]
			if len(recs) == 0 && !in.Preview {
				continue
			}
			kat := x.Variant == "katalog"
			w("<section class=\"sec usluge %s\" id=\"%s\"><div class=\"wrap\">\n<div class=\"head\"><h2>%s</h2>%s</div>\n", map[bool]string{true: "katalog", false: "cenovnik"}[kat], x.ID, t.e(nz(f["naslov"], "Usluge i cene")), t.para(f["tekst"]))
			if len(recs) == 0 {
				w("<p class=\"ph-note\">%s</p>", t.e("Stavke se upisuju u Podacima, u kolekciji „"+f["kolekcija"]+"“."))
			}
			groups := groupBy(recs, "kategorija")
			if kat {
				// one grid for the whole catalogue; with more categories, buttons to show one
				if len(groups) > 1 {
					w("<div class=\"filt\" role=\"group\"><button type=\"button\" class=\"on\" data-kat=\"\">%s</button>", t.e("Sve"))
					for _, g := range groups {
						if g.name != "" {
							w("<button type=\"button\" data-kat=\"%s\">%s</button>", t.e(g.name), t.e(g.name))
						}
					}
					w("</div>")
				}
				groups = []gGroup{{items: recs}}
			}
			for _, g := range groups {
				if g.name != "" {
					w("<h3 class=\"cat\">%s</h3>", t.e(g.name))
				}
				if kat {
					w("<ul class=\"cards\">")
					for _, r := range g.items {
						w("<li class=\"card\" data-kat=\"%s\">", t.e(strings.TrimSpace(r["kategorija"])))
						if r["slika"] != "" {
							w("<img src=\"%s%s\" alt=\"\" loading=\"lazy\">", root, html.EscapeString(r["slika"]))
						} else {
							w("<div class=\"card-ph\" aria-hidden=\"true\">%s</div>", html.EscapeString(initial(t.s(r["naziv"]))))
						}
						w("<div class=\"card-b\">")
						if k := strings.TrimSpace(r["kategorija"]); k != "" {
							w("<span class=\"tag\">%s</span>", t.e(k))
						}
						w("<h4>%s</h4>", t.e(r["naziv"]))
						if r["opis"] != "" {
							w("<p>%s</p>", t.e(r["opis"]))
						}
						w("<div class=\"card-f\"><b>%s</b>", t.e(r["cena"]))
						if s.has("upit") {
							w("<button type=\"button\" class=\"add\" data-dodaj=\"%s\">%s</button>", t.e(r["naziv"]), t.e("Dodaj u upit"))
						}
						w("</div></div></li>")
					}
					w("</ul>")
				} else {
					w("<ul class=\"prices\">")
					for _, r := range g.items {
						w("<li><span class=\"n\">%s</span><span class=\"d\" aria-hidden=\"true\"></span><span class=\"p\">%s</span>", t.e(r["naziv"]), t.e(r["cena"]))
						if r["opis"] != "" {
							w("<small>%s</small>", t.e(r["opis"]))
						}
						w("</li>")
					}
					w("</ul>")
				}
			}
			w("\n</div></section>\n")
		case "galerija":
			imgs := lines(f["slike"])
			if len(imgs) == 0 && !in.Preview {
				continue
			}
			w("<section class=\"sec galerija\" id=\"%s\"><div class=\"wrap\">\n<h2>%s</h2><div class=\"grid\">", x.ID, t.e(nz(f["naslov"], "Galerija")))
			for _, im := range imgs {
				w("<a href=\"%s%s\" class=\"g\"><img src=\"%s%s\" alt=\"\" loading=\"lazy\"></a>", root, html.EscapeString(im), root, html.EscapeString(im))
			}
			if len(imgs) == 0 {
				for i := 0; i < 6; i++ {
					w("<div class=\"g ph\"><span>%s</span></div>", t.e("Fotografija"))
				}
			}
			w("</div>\n</div></section>\n")
		case "termini":
			w("<section class=\"sec termini\" id=\"%s\"><div class=\"wrap narrow\">\n<h2>%s</h2>%s", x.ID, t.e(nz(f["naslov"], "Zakaži termin")), t.para(f["tekst"]))
			if in.Preview {
				w("<div class=\"ph-box\">%s</div>", t.e("Ovde posetioci biraju slobodan termin (kalendar „"+f["kalendar"]+"“ iz Rezervacija)."))
			} else {
				w("<div data-moba-termini=\"%s\"></div>", html.EscapeString(f["kalendar"]))
			}
			w("\n</div></section>\n")
		case "zauzetost":
			bj, _ := json.Marshal(in.Busy)
			w("<section class=\"sec zauzetost\" id=\"%s\"><div class=\"wrap narrow\">\n<h2>%s</h2>%s", x.ID, t.e(nz(f["naslov"], "Slobodni datumi")), t.para(f["tekst"]))
			w("<div class=\"cal\" data-zauzeto='%s' data-cir=\"%v\"></div>", html.EscapeString(string(bj)), t.cyr)
			w("<p class=\"legend\"><span class=\"free\"></span>%s <span class=\"busy\"></span>%s</p>", t.e("slobodno"), t.e("zauzeto"))
			w("\n</div></section>\n")
		case "upit":
			fd, ok := in.Forms[f["forma"]]
			w("<section class=\"sec upit\" id=\"%s\"><div class=\"wrap narrow\">\n<h2>%s</h2>%s", x.ID, t.e(nz(f["naslov"], "Pošalji upit")), t.para(f["tekst"]))
			if ok {
				h := fd.FormHTML()
				if in.Preview { // the gateway gives _forma.js; the preview on this computer has none
					h = strings.Replace(h, "<script src=\"_forma.js\" defer></script>", "", 1)
				}
				h = strings.Replace(h, "<script src=\"_forma.js\" defer></script>", "<script src=\""+root+"_forma.js\" defer></script>", 1)
				h = strings.Replace(h, "action=\"_forms/", "action=\""+root+"_forms/", 1)
				if t.cyr {
					h = cyrForm(h)
				}
				w("%s", h)
			} else if in.Preview {
				w("<div class=\"ph-box\">%s</div>", t.e("Izaberi formu za ovaj deo (Poruke i mejl → Uređivač formi)."))
			}
			w("\n</div></section>\n")
		case "kontakt":
			w("<section class=\"sec kontakt\" id=\"%s\"><div class=\"wrap split\">\n<div>", x.ID)
			w("<h2>%s</h2><dl class=\"info\">", t.e(nz(f["naslov"], "Kontakt")))
			if s.Address != "" {
				w("<dt>%s</dt><dd>%s</dd>", t.e("Adresa"), t.e(strings.TrimSuffix(s.Address+", "+s.City, ", ")))
			}
			if s.Phone != "" {
				w("<dt>%s</dt><dd><a href=\"tel:%s\">%s</a>", t.e("Telefon"), digits(s.Phone), html.EscapeString(s.Phone))
				if s.Viber {
					w(" · <a href=\"viber://chat?number=%s\">Viber</a>", html.EscapeString(strings.TrimPrefix(viberNum(s.Phone), "+")))
				}
				w("</dd>")
			}
			if s.Email != "" {
				w("<dt>%s</dt><dd><a href=\"mailto:%s\">%s</a></dd>", t.e("Mejl"), html.EscapeString(s.Email), html.EscapeString(s.Email))
			}
			if s.Instagram != "" || s.Facebook != "" {
				w("<dt>%s</dt><dd>", t.e("Mreže"))
				if s.Instagram != "" {
					w("<a href=\"https://www.instagram.com/%s/\" rel=\"noopener\">Instagram</a> ", html.EscapeString(strings.TrimPrefix(s.Instagram, "@")))
				}
				if s.Facebook != "" {
					w("<a href=\"%s\" rel=\"noopener\">Facebook</a>", html.EscapeString(fbURL(s.Facebook)))
				}
				w("</dd>")
			}
			w("</dl>")
			if s.hasHours() {
				w("<h3>%s</h3><table class=\"hours\" data-danas>", t.e("Radno vreme"))
				for i, d := range gDays {
					v := strings.ReplaceAll(s.Hours[i], "-", "–")
					if v == "" {
						v = "zatvoreno"
					} else if is24(s.Hours[i]) {
						v = "non-stop"
					}
					w("<tr data-d=\"%d\"><th>%s</th><td>%s</td></tr>", i, t.e(d), t.e(v))
				}
				w("</table>")
				if s.HoursNote != "" {
					w("<p class=\"note\">%s</p>", t.e(s.HoursNote))
				}
			}
			w("</div>")
			if s.Lat != "" && s.Lon != "" {
				// the picture from this computer; Google only when the visitor asks for it
				ll := s.Lat + "," + s.Lon
				gm := "https://www.google.com/maps/search/?api=1&query=" + ll
				w("<figure class=\"map\"><div class=\"map-box\" data-ugradi=\"%s\"><a href=\"%s\" rel=\"noopener\" target=\"_blank\">", html.EscapeString("https://www.google.com/maps?q="+ll+"&z=16&output=embed"), html.EscapeString(gm))
				if in.HasMap {
					w("<img src=\"%smapa.png\" alt=\"%s\" loading=\"lazy\" width=\"768\" height=\"512\">", root, t.e("Mapa: "+s.Address))
				} else {
					w("<span class=\"map-ph\">%s</span>", t.e("Otvori u Google mapama"))
				}
				w("</a></div><div class=\"map-acts\"><a class=\"btn sm\" href=\"%s\" rel=\"noopener\" target=\"_blank\">%s</a><a class=\"btn sm ghost\" href=\"%s\" rel=\"noopener\" target=\"_blank\">%s</a><button class=\"btn sm ghost\" type=\"button\" data-prikazi-mapu>%s</button></div>",
					html.EscapeString("https://www.google.com/maps/dir/?api=1&destination="+ll), t.e("Uputstva do nas"), html.EscapeString(gm), t.e("Otvori u Google mapama"), t.e("Prikaži Google mapu"))
				if in.HasMap {
					w("<figcaption>%s</figcaption>", t.e("Slika mape © OpenStreetMap. Google mapa se učitava tek na tvoj klik."))
				}
				w("</figure>")
			} else if in.Preview {
				w("<figure class=\"map ph\"><span>%s</span></figure>", t.e("Mapa se pojavi kad upišeš adresu i potvrdiš mesto"))
			}
			w("\n</div></section>\n")
		}
	}
	w("</main>\n<footer class=\"foot\"><div class=\"wrap\">\n<div><b>%s</b>", t.e(s.Name))
	if s.Address != "" {
		w("<br>%s", t.e(strings.TrimSuffix(s.Address+", "+s.City, ", ")))
	}
	if s.Phone != "" {
		w("<br><a href=\"tel:%s\">%s</a>", digits(s.Phone), html.EscapeString(s.Phone))
	}
	w("</div>\n<div class=\"foot-r\"><a href=\"%s\" lang=\"%s\">%s</a> · © <span data-god>%d</span> %s<br><a class=\"made\" href=\"https://mobaweb.net\">%s</a></div>\n</div></footer>\n",
		other, map[bool]string{false: "sr-Cyrl", true: "sr-Latn"}[t.cyr], map[bool]string{false: "Ћирилица", true: "Latinica"}[t.cyr], in.Now.Year(), t.e(s.Name), t.e("Sajt radi iz Mobe"))
	// the bar on phones
	w("<nav class=\"dock\" aria-label=\"%s\">", t.e("Brze veze"))
	if s.Phone != "" {
		w("<a href=\"tel:%s\">%s</a>", digits(s.Phone), t.e("Pozovi"))
		if s.Viber {
			w("<a href=\"viber://chat?number=%s\">Viber</a>", html.EscapeString(strings.TrimPrefix(viberNum(s.Phone), "+")))
		}
	}
	if s.Lat != "" && s.Lon != "" {
		w("<a href=\"%s\" rel=\"noopener\">%s</a>", html.EscapeString("https://www.google.com/maps/dir/?api=1&destination="+s.Lat+","+s.Lon), t.e("Mapa"))
	}
	if ctaTarget != "" {
		w("<a class=\"main\" href=\"#%s\">%s</a>", ctaTarget, t.e(ctaLabel))
	}
	w("</nav>\n")
	w("<script src=\"%ssajt.js\" defer></script>\n", root)
	if s.has("termini") && !in.Preview {
		w("<script src=\"%s_book.js\" defer></script>\n", root)
	}
	w("</body>\n</html>\n")
	return b.String()
}

func nz(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func cut(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func initial(s string) string {
	for _, r := range s {
		return strings.ToUpper(string(r))
	}
	return ""
}

func fbURL(s string) string {
	if strings.HasPrefix(s, "http") {
		return s
	}
	return "https://www.facebook.com/" + strings.TrimPrefix(s, "@")
}

type gGroup struct {
	name  string
	items []map[string]string
}

// groupBy: records by a field, groups in the order they first appear
func groupBy(recs []map[string]string, key string) []gGroup {
	var out []gGroup
	idx := map[string]int{}
	for _, r := range recs {
		k := strings.TrimSpace(r[key])
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, gGroup{name: k})
		}
		out[i].items = append(out[i].items, r)
	}
	return out
}

func (s GSite) hasHours() bool {
	for _, h := range s.Hours {
		if h != "" {
			return true
		}
	}
	return false
}

// 0.32.0: the picture's shape and which part of it stays in view
var gRatioRe = regexp.MustCompile(`^(1/1|4/3|3/2|16/9|4/5|3/4|auto)$`)
var gPosRe = regexp.MustCompile(`^\d{1,3}% \d{1,3}%$`)

func gRatio(f map[string]string) string {
	if r := f["slika_odnos"]; gRatioRe.MatchString(r) {
		return ` style="aspect-ratio:` + r + `"`
	}
	return ""
}

func gPos(f map[string]string) string {
	if p := f["slika_poz"]; gPosRe.MatchString(p) {
		return ` style="object-position:` + p + `"`
	}
	return ""
}

// is24: open round the clock that day
func is24(h string) bool { return strings.TrimSpace(h) == "00:00-24:00" }

// accent2: the second colour, or the first
func (s GSite) accent2(st gStyle) string {
	if hexColorRe.MatchString(s.Accent2) {
		return strings.ToLower(s.Accent2)
	}
	return s.accent(st)
}

func (s GSite) accent(st gStyle) string {
	if hexColorRe.MatchString(s.Accent) {
		return strings.ToLower(s.Accent)
	}
	if k := gKindByID(s.Kind); k != nil && k.Style == st.ID {
		return k.Accent
	}
	return st.Accent
}

func (s GSite) firstImage() string {
	for _, x := range s.onSections() {
		if x.F["slika"] != "" {
			return x.F["slika"]
		}
		if l := lines(x.F["slike"]); len(l) > 0 {
			return l[0]
		}
	}
	return ""
}

// cyrForm: the labels and buttons of a form in Cyrillic (the field names stay)
var formTextRe = regexp.MustCompile(`>([^<>]+)<`)
var formAttrRe = regexp.MustCompile(`(placeholder|value)="([^"]*)"`)

func cyrForm(h string) string {
	h = formTextRe.ReplaceAllStringFunc(h, func(m string) string {
		inner := m[1 : len(m)-1]
		if strings.TrimSpace(inner) == "" || strings.HasPrefix(strings.TrimSpace(inner), "<!--") {
			return m
		}
		return ">" + html.EscapeString(toCyr(html.UnescapeString(inner))) + "<"
	})
	return formAttrRe.ReplaceAllStringFunc(h, func(m string) string {
		p := formAttrRe.FindStringSubmatch(m)
		if p[1] == "value" && (strings.HasPrefix(p[2], "/") || p[2] == "da") {
			return m // _next and checkbox values go to the owner as they are
		}
		return p[1] + "=\"" + html.EscapeString(toCyr(html.UnescapeString(p[2]))) + "\""
	})
}

// jsonLD: what Google reads about the business (schema.org)
func (s GSite) jsonLD(t gText, in gInput) string {
	typ := s.BizType
	if typ == "" || !seoReType.MatchString(typ) {
		typ = gSchemaType(s.Kind)
	}
	if typ == "" {
		typ = "LocalBusiness"
	}
	m := map[string]any{"@context": "https://schema.org", "@type": typ, "name": t.s(s.Name)}
	for _, x := range s.onSections() {
		if x.Type == "hero" && x.F["tekst"] != "" {
			m["description"] = t.s(cut(x.F["tekst"], 300))
		}
	}
	if s.Phone != "" {
		m["telephone"] = s.Phone
	}
	if s.Email != "" {
		m["email"] = s.Email
	}
	if s.Address != "" {
		m["address"] = map[string]any{"@type": "PostalAddress", "streetAddress": t.s(s.Address), "addressLocality": t.s(s.City), "postalCode": s.Postal, "addressCountry": "RS"}
	}
	if la, e1 := strconv.ParseFloat(s.Lat, 64); e1 == nil {
		if lo, e2 := strconv.ParseFloat(s.Lon, 64); e2 == nil {
			m["geo"] = map[string]any{"@type": "GeoCoordinates", "latitude": la, "longitude": lo}
		}
	}
	if img := s.firstImage(); img != "" {
		m["image"] = img
	}
	var same []string
	if s.Instagram != "" {
		same = append(same, "https://www.instagram.com/"+strings.TrimPrefix(s.Instagram, "@")+"/")
	}
	if s.Facebook != "" {
		same = append(same, fbURL(s.Facebook))
	}
	if len(same) > 0 {
		m["sameAs"] = same
	}
	dayNames := []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
	var spec []map[string]any
	for i, h := range s.Hours {
		for _, rng := range strings.Split(h, ",") {
			a, z, ok := strings.Cut(strings.TrimSpace(rng), "-")
			if ok && hhmm(a) && hhmm(z) {
				if a == "00:00" && z == "24:00" {
					z = "23:59" // Google's way of saying round the clock
				}
				spec = append(spec, map[string]any{"@type": "OpeningHoursSpecification", "dayOfWeek": dayNames[i], "opens": a, "closes": z})
			}
		}
	}
	if len(spec) > 0 {
		m["openingHoursSpecification"] = spec
	}
	// the price list as an offer catalogue
	for _, x := range s.onSections() {
		if x.Type != "usluge" {
			continue
		}
		var items []map[string]any
		for _, r := range in.Records[x.F["kolekcija"]] {
			it := map[string]any{"@type": "Offer", "itemOffered": map[string]any{"@type": "Service", "name": t.s(r["naziv"])}}
			if p := priceNumber(r["cena"]); p != "" {
				it["price"], it["priceCurrency"] = p, "RSD"
			}
			items = append(items, it)
		}
		if len(items) > 0 {
			m["hasOfferCatalog"] = map[string]any{"@type": "OfferCatalog", "name": t.s(nz(x.F["naslov"], "Cene")), "itemListElement": items}
		}
	}
	b, _ := json.Marshal(m)
	// safe inside <script>: no "</" and no HTML comment start
	return strings.NewReplacer("</", `<\/`, "<!--", `<\!--`).Replace(string(b))
}

func hhmm(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	h, e1 := strconv.Atoi(s[:2])
	m, e2 := strconv.Atoi(s[3:])
	return e1 == nil && e2 == nil && h >= 0 && h <= 24 && m >= 0 && m < 60
}

// priceNumber: "1.800 din" → "1800"; "od 3.500 din" and "po dogovoru" → "" (not one price)
func priceNumber(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(s, "od ") || strings.HasPrefix(s, "do ") {
		return ""
	}
	var d strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			d.WriteRune(r)
		} else if r == ',' {
			break
		}
	}
	return d.String()
}
