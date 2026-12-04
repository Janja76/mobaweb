package main

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 0.37.0: the blog. Posts are records of a Data collection (naslov, datum, uvod,
// tekst, slika, adresa and the English fields). The home page shows the newest
// ones in the "blog" part; each post gets a page of its own (blog/<adresa>/),
// and blog/ lists them all, in each script and in English.

// gPost: a post ready for the pages
type gPost struct {
	R    map[string]string
	Slug string
	Date time.Time
}

var gDMY = regexp.MustCompile(`^(\d{1,2})\.\s*(\d{1,2})\.\s*(\d{4})\.?$`)

// gDate: 2026-12-04 or 4.12.2026.
func gDate(s string) time.Time {
	s = strings.TrimSpace(s)
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t
	}
	if m := gDMY.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		if mo >= 1 && mo <= 12 && d >= 1 && d <= 31 {
			return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC)
		}
	}
	return time.Time{}
}

var gMonthsSR = []string{"januar", "februar", "mart", "april", "maj", "jun", "jul", "avgust", "septembar", "oktobar", "novembar", "decembar"}

// dateText: "4. decembar 2026." / "4 December 2026"
func (t gText) dateText(d time.Time) string {
	if d.IsZero() {
		return ""
	}
	if t.en {
		return d.Format("2 January 2006")
	}
	return t.s(fmt.Sprintf("%d. %s %d.", d.Day(), gMonthsSR[d.Month()-1], d.Year()))
}

var gSlugMap = strings.NewReplacer("č", "c", "ć", "c", "ž", "z", "š", "s", "đ", "dj", "Č", "c", "Ć", "c", "Ž", "z", "Š", "s", "Đ", "dj")
var gSlugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// gSlug: the address of a post from its title (Latin letters, numbers and dashes)
func gSlug(title string) string {
	s := strings.ToLower(gSlugMap.Replace(title))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 60 {
		out = strings.Trim(out[:60], "-")
	}
	return out
}

// gPosts: the posts, newest first, each with an address of its own
func gPosts(recs []map[string]string) []gPost {
	var out []gPost
	for _, r := range recs {
		if strings.TrimSpace(r["naslov"]) == "" {
			continue
		}
		out = append(out, gPost{R: r, Date: gDate(r["datum"])})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.After(out[j].Date) })
	used := map[string]bool{"": true}
	for i := range out {
		slug := strings.TrimSpace(strings.ToLower(out[i].R["adresa"]))
		if !gSlugRe.MatchString(slug) || len(slug) > 60 {
			slug = gSlug(out[i].R["naslov"])
		}
		if slug == "" {
			slug = "tekst"
		}
		base := slug
		for n := 2; used[slug]; n++ {
			slug = fmt.Sprintf("%s-%d", base, n)
		}
		used[slug] = true
		out[i].Slug = slug
	}
	return out
}

// gArticle: the text of a post: empty lines make paragraphs, "## " a subheading,
// lines that start with "- " a list
func (t gText) article(lat string) string {
	var b strings.Builder
	for _, p := range strings.Split(strings.ReplaceAll(strings.TrimSpace(lat), "\r\n", "\n"), "\n\n") {
		p = strings.TrimSpace(p)
		switch {
		case p == "":
		case strings.HasPrefix(p, "## "):
			b.WriteString("<h2>" + t.e(strings.TrimSpace(strings.TrimPrefix(p, "## "))) + "</h2>\n")
		case strings.HasPrefix(p, "- "):
			b.WriteString("<ul>")
			for _, l := range strings.Split(p, "\n") {
				if l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- ")); l != "" {
					b.WriteString("<li>" + t.e(l) + "</li>")
				}
			}
			b.WriteString("</ul>\n")
		default:
			b.WriteString("<p>" + strings.ReplaceAll(t.e(p), "\n", "<br>") + "</p>\n")
		}
	}
	return b.String()
}

// gBlogSection: the blog part of the site (the first one that is on), or nil
func (s GSite) blogSection() *GSection {
	for _, x := range s.onSections() {
		if x.Type == "blog" {
			return &x
		}
	}
	return nil
}

// blogCards: the posts as cards; href is the way from the page to blog/
func blogCards(w func(string, ...any), posts []gPost, t gText, root, href string) {
	w("<ul class=\"posts\">")
	for _, p := range posts {
		title := t.r(p.R, "naslov")
		w("<li class=\"card\"><a href=\"%s%s/\">", href, p.Slug)
		if img := p.R["slika"]; img != "" && gLocalPicture(img) {
			w("<img src=\"%s%s\" alt=\"\" loading=\"lazy\">", root, html.EscapeString(img))
		}
		w("<div class=\"pb\">")
		if d := t.dateText(p.Date); d != "" {
			w("<time datetime=\"%s\">%s</time>", p.Date.Format("2006-01-02"), html.EscapeString(d))
		}
		w("<h3>%s</h3>", t.e(title))
		if v := t.r(p.R, "uvod"); v != "" {
			w("<p>%s</p>", t.e(v))
		}
		w("<span class=\"more\">%s</span></div></a></li>", t.e("Pročitaj"))
	}
	w("</ul>")
}

// renderGBlog: blog/ and blog/<adresa>/ for one script or language (prefix "", "cir/", "en/")
func renderGBlog(files map[string][]byte, s GSite, st gStyle, in gInput, t gText, prefix string) {
	x := s.blogSection()
	if x == nil {
		return
	}
	posts := gPosts(in.Records[x.F["kolekcija"]])
	if len(posts) == 0 {
		return
	}
	lang := "sr-Latn"
	if t.cyr {
		lang = "sr-Cyrl"
	} else if t.en {
		lang = "en"
	}
	blogTitle := t.s(nz(t.f(x.F, "naslov"), "Blog"))
	// the page around: depth is how far the page is from its script's home
	page := func(rel, title, desc, img, ld string, depth int, body func(w func(string, ...any), root string)) {
		root := strings.Repeat("../", depth+strings.Count(prefix, "/"))
		home := strings.Repeat("../", depth)
		var b strings.Builder
		w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
		w("<!doctype html>\n<html lang=\"%s\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n", lang)
		w("<title>%s</title>\n<meta name=\"description\" content=\"%s\">\n", html.EscapeString(title+" · "+t.s(s.Name)), html.EscapeString(cut(desc, 160)))
		w("<link rel=\"alternate\" hreflang=\"sr-Latn\" href=\"%s%s\">\n<link rel=\"alternate\" hreflang=\"sr-Cyrl\" href=\"%scir/%s\">\n", root, rel, root, rel)
		if s.English {
			w("<link rel=\"alternate\" hreflang=\"en\" href=\"%sen/%s\">\n", root, rel)
		}
		w("<meta property=\"og:title\" content=\"%s\">\n<meta property=\"og:description\" content=\"%s\">\n<meta property=\"og:type\" content=\"article\">\n", html.EscapeString(title), html.EscapeString(cut(desc, 200)))
		if img != "" {
			w("<meta property=\"og:image\" content=\"%s%s\">\n", root, html.EscapeString(img))
		}
		w("<meta name=\"theme-color\" content=\"%s\">\n", s.accent(st))
		w("<link rel=\"stylesheet\" href=\"%ssajt.css\">\n", root)
		if ld != "" {
			w("<script type=\"application/ld+json\">%s</script>\n", ld)
		}
		w("</head>\n<body class=\"st-%s k-%s blogp\">\n<a class=\"skip\" href=\"#glavno\">%s</a>\n", st.ID, html.EscapeString(s.Kind), t.e("Preskoči na sadržaj"))
		w("<header class=\"top\"><div class=\"wrap\">\n<a class=\"brand\" href=\"%s\">", home)
		if s.Logo != "" {
			w("<img src=\"%s%s\" alt=\"\" width=\"40\" height=\"40\">", root, html.EscapeString(s.Logo))
		}
		w("<span>%s</span></a>\n<div class=\"top-r\">", t.e(s.Name))
		for _, o := range [][3]string{{"", "LAT", "sr-Latn"}, {"cir/", "ЋИР", "sr-Cyrl"}, {"en/", "EN", "en"}} {
			if o[0] == prefix || (o[2] == "en" && !s.English) {
				continue
			}
			w("<a class=\"script\" href=\"%s%s%s\" hreflang=\"%s\" lang=\"%s\">%s</a>", root, o[0], rel, o[2], o[2], o[1])
		}
		w("<a class=\"btn sm ghost\" href=\"%s\">%s</a></div>\n</div></header>\n<main id=\"glavno\">\n", home, t.e("Početna"))
		body(w, root)
		w("</main>\n<footer class=\"foot\"><div class=\"wrap\"><div><b>%s</b></div><div class=\"foot-r\">© <span data-god>%d</span> %s<br><a class=\"made\" href=\"https://mobaweb.net\" lang=\"en\">Moba Website</a></div></div></footer>\n", t.e(s.Name), in.Now.Year(), t.e(s.Name))
		w("<script src=\"%ssajt.js\" defer></script>\n</body>\n</html>\n", root)
		files[prefix+rel+"index.html"] = []byte(b.String())
	}
	// all the posts
	page("blog/", blogTitle, t.f(x.F, "tekst"), "", "", 1, func(w func(string, ...any), root string) {
		w("<section class=\"sec blog\"><div class=\"wrap\">\n<div class=\"head\"><h1>%s</h1>%s</div>", html.EscapeString(blogTitle), t.para(t.f(x.F, "tekst")))
		blogCards(w, posts, t, root, "")
		w("\n</div></section>\n")
	})
	// each post
	for i, p := range posts {
		title := t.r(p.R, "naslov")
		desc := nz(t.r(p.R, "uvod"), t.r(p.R, "tekst"))
		img := ""
		if v := p.R["slika"]; v != "" && gLocalPicture(v) {
			img = v
		}
		ld := map[string]any{"@context": "https://schema.org", "@type": "BlogPosting", "headline": t.s(title), "inLanguage": lang,
			"author": map[string]string{"@type": "Organization", "name": t.s(s.Name)}, "publisher": map[string]string{"@type": "Organization", "name": t.s(s.Name)}}
		if !p.Date.IsZero() {
			ld["datePublished"] = p.Date.Format("2006-01-02")
		}
		if img != "" {
			ld["image"] = img
		}
		ldb, _ := json.Marshal(ld)
		ldS := strings.ReplaceAll(string(ldb), "</", "<\\/")
		page("blog/"+p.Slug+"/", t.s(title), t.s(desc), img, ldS, 2, func(w func(string, ...any), root string) {
			w("<article class=\"sec post\"><div class=\"wrap narrow\">\n<p class=\"back\"><a href=\"../\">← %s</a></p>", html.EscapeString(blogTitle))
			if d := t.dateText(p.Date); d != "" {
				w("<time datetime=\"%s\">%s</time>", p.Date.Format("2006-01-02"), html.EscapeString(d))
			}
			w("<h1>%s</h1>", t.e(title))
			if v := t.r(p.R, "uvod"); v != "" {
				w("<p class=\"lead\">%s</p>", t.e(v))
			}
			if img != "" {
				w("<img class=\"post-img\" src=\"%s%s\" alt=\"\">", root, html.EscapeString(img))
			}
			w("<div class=\"post-body\">%s</div>", t.article(t.r(p.R, "tekst")))
			// the post before and after
			w("<nav class=\"post-nav\" aria-label=\"%s\">", t.e("Drugi tekstovi"))
			if i+1 < len(posts) {
				w("<a href=\"../%s/\">← %s</a>", posts[i+1].Slug, t.e(t.r(posts[i+1].R, "naslov")))
			}
			if i > 0 {
				w("<a class=\"nx\" href=\"../%s/\">%s →</a>", posts[i-1].Slug, t.e(t.r(posts[i-1].R, "naslov")))
			}
			w("</nav>\n</div></article>\n")
		})
	}
}
