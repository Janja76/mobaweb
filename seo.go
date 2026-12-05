package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// SEO (0.16.0): Moba reads the site's pages on this computer and says what
// Google needs and does not find (title, description, one H1, image texts,
// language, phone view, …), page by page, with a score and the most important
// things first. In the published copy it adds what it can on its own: Open
// Graph tags for shared links, and the business details for Google
// (schema.org LocalBusiness) on the home page. The files in the folder are
// never changed. Positions in search are not measured here: only Google knows them.

type SEOIssue struct {
	Code  string `json:"code"`            // the panel has the texts: what, why, how
	Level string `json:"level"`           // "vazno", "preporuka", "info"
	N     int    `json:"n,omitempty"`     // how many (images without text, pages, KB…)
	Value string `json:"value,omitempty"` // the title, description… in question
	// 0.17.0: a proposal from the page's own text (a title or a description to copy)
	Suggest string `json:"suggest,omitempty"`
}

type SEOPage struct {
	Path   string     `json:"path"`
	Title  string     `json:"title"`
	Desc   string     `json:"desc"`
	Score  int        `json:"score"`
	KB     int        `json:"kb"`
	Issues []SEOIssue `json:"issues"`
}

type SEOReport struct {
	Score int        `json:"score"`
	Pages []SEOPage  `json:"pages"`
	Top   []SEOIssue `json:"top"`  // across the site, the most important first
	Site  []SEOIssue `json:"site"` // the site as a whole
}

// SEOBiz: the business as Google should know it (filled in Moba).
type SEOBiz struct {
	Name   string `json:"name,omitempty"`
	Type   string `json:"type,omitempty"` // schema.org type, e.g. Bakery, Florist, LocalBusiness
	Street string `json:"street,omitempty"`
	City   string `json:"city,omitempty"`
	Postal string `json:"postal,omitempty"`
	Phone  string `json:"phone,omitempty"`
	Email  string `json:"email,omitempty"`
	Hours  string `json:"hours,omitempty"` // e.g. "Mo-Fr 08:00-16:00, Sa 09:00-13:00"
	// the place on the map chosen by the owner (0.16.1); 0, 0 = not chosen, Google uses the address
	Lat float64 `json:"lat,omitempty"`
	Lng float64 `json:"lng,omitempty"`
}

func (b SEOBiz) empty() bool { return strings.TrimSpace(b.Name) == "" }

var (
	seoReComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
	seoReScriptSt = regexp.MustCompile(`(?is)<(script|style|noscript|template)\b[^>]*>.*?</(script|style|noscript|template)\s*>`)
	seoReTitle    = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title\s*>`)
	seoReMeta     = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	seoReLink     = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	seoReHTMLTag  = regexp.MustCompile(`(?is)<html\b[^>]*>`)
	seoReHead     = regexp.MustCompile(`(?is)<h([1-6])\b`)
	seoReImgTag   = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	seoReATag     = regexp.MustCompile(`(?is)<a\b[^>]*>`)
	seoReAFull    = regexp.MustCompile(`(?is)(<a\b[^>]*>)(.*?)</a\s*>`)
	seoReHeadSec  = regexp.MustCompile(`(?is)<head\b[^>]*>(.*?)</head\s*>`)
	seoReScriptT  = regexp.MustCompile(`(?is)<script\b[^>]*>`)
	seoReH1Text   = regexp.MustCompile(`(?is)<h1\b[^>]*>(.*?)</h1\s*>`)
	seoReParaText = regexp.MustCompile(`(?is)<p\b[^>]*>(.*?)</p\s*>`)
	reSEOAttr     = regexp.MustCompile(`(?is)([a-z_:][-a-z0-9_:.]*)\s*(?:=\s*("([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+)))?`)
	seoReTags     = regexp.MustCompile(`(?s)<[^>]*>`)
	seoReSpaces   = regexp.MustCompile(`\s+`)
)

// attrs: the attributes of one tag (lowercase names).
func attrs(tag string) map[string]string {
	out := map[string]string{}
	inner := strings.TrimSuffix(strings.TrimSuffix(tag, ">"), "/")
	if i := strings.IndexAny(inner, " \t\r\n"); i > 0 {
		inner = inner[i:]
	} else {
		return out
	}
	for _, m := range reSEOAttr.FindAllStringSubmatch(inner, -1) {
		v := m[3] + m[4] + m[5]
		out[strings.ToLower(m[1])] = html.UnescapeString(v)
	}
	return out
}

func cleanText(s string) string {
	return strings.TrimSpace(seoReSpaces.ReplaceAllString(html.UnescapeString(seoReTags.ReplaceAllString(s, " ")), " "))
}

type seoParsed struct {
	title, desc, lang, robots, canonical string
	viewport, ogTitle, ogImage           bool
	h1                                   int
	headSkip                             bool
	imgs                                 []string // src
	noAlt                                int
	// 0.17.0: links and speed
	genericLinks, jsLinks int      // "klikni ovde", "više"…; href="javascript:…"
	blocking              int      // scripts in <head> without async/defer (the page waits for them)
	codeRefs              []string // stylesheets and scripts of the page (src, href)
	fontsExt              bool     // fonts from another site (Google Fonts, Typekit)
	noDims, noLazy        int      // images without width and height; without loading=
	h1Text, firstP        string   // for proposals
	links                 []string // href
	hasLD                 bool
}

func parseSEO(b []byte) seoParsed {
	s := seoReComment.ReplaceAllString(string(b), "")
	full := s
	s = seoReScriptSt.ReplaceAllString(s, "")
	var p seoParsed
	p.hasLD = strings.Contains(strings.ToLower(full), "application/ld+json")
	if m := seoReTitle.FindStringSubmatch(s); m != nil {
		p.title = cleanText(m[1])
	}
	if m := seoReHTMLTag.FindString(s); m != "" {
		p.lang = attrs(m)["lang"]
	}
	for _, t := range seoReMeta.FindAllString(s, -1) {
		a := attrs(t)
		switch strings.ToLower(a["name"] + a["property"]) {
		case "description":
			p.desc = strings.TrimSpace(a["content"])
		case "viewport":
			p.viewport = true
		case "robots":
			p.robots = strings.ToLower(a["content"])
		case "og:title":
			p.ogTitle = true
		case "og:image":
			p.ogImage = true
		}
	}
	for _, t := range seoReLink.FindAllString(s, -1) {
		if a := attrs(t); strings.EqualFold(a["rel"], "canonical") {
			p.canonical = a["href"]
		}
	}
	last := 0
	for _, m := range seoReHead.FindAllStringSubmatch(s, -1) {
		lv := int(m[1][0] - '0')
		if lv == 1 {
			p.h1++
		}
		if last > 0 && lv > last+1 {
			p.headSkip = true
		}
		last = lv
	}
	for _, t := range seoReImgTag.FindAllString(s, -1) {
		a := attrs(t)
		if _, ok := a["alt"]; !ok {
			p.noAlt++
		}
		if a["src"] != "" {
			p.imgs = append(p.imgs, a["src"])
		}
	}
	for _, t := range seoReATag.FindAllString(s, -1) {
		if h := attrs(t)["href"]; h != "" {
			p.links = append(p.links, h)
		}
	}
	for _, m := range seoReAFull.FindAllStringSubmatch(s, -1) {
		a := attrs(m[1])
		h := strings.TrimSpace(strings.ToLower(a["href"]))
		if strings.HasPrefix(h, "javascript:") {
			p.jsLinks++
			continue
		}
		if h == "" || strings.HasPrefix(h, "#") || strings.HasPrefix(h, "tel:") || strings.HasPrefix(h, "mailto:") {
			continue
		}
		if genericLinkText(cleanText(m[2])) && a["aria-label"] == "" && a["title"] == "" {
			p.genericLinks++
		}
	}
	// speed: what the page loads before it shows (with scripts, the original text)
	head := ""
	if m := seoReHeadSec.FindStringSubmatch(seoReComment.ReplaceAllString(full, "")); m != nil {
		head = m[1]
	}
	for _, t := range seoReScriptT.FindAllString(head, -1) {
		a := attrs(t)
		_, async := a["async"]
		_, deferred := a["defer"]
		if a["src"] != "" && !async && !deferred && !strings.EqualFold(a["type"], "module") {
			p.blocking++
		}
	}
	for _, t := range seoReScriptT.FindAllString(seoReComment.ReplaceAllString(full, ""), -1) {
		if src := attrs(t)["src"]; src != "" {
			p.codeRefs = append(p.codeRefs, src)
		}
	}
	for _, t := range seoReLink.FindAllString(s, -1) {
		a := attrs(t)
		rel, href := strings.ToLower(a["rel"]), strings.ToLower(a["href"])
		if strings.Contains(rel, "stylesheet") && href != "" {
			p.codeRefs = append(p.codeRefs, a["href"])
		}
		if strings.Contains(href, "fonts.googleapis.com") || strings.Contains(href, "fonts.gstatic.com") || strings.Contains(href, "use.typekit.net") || strings.Contains(href, "fonts.bunny.net") {
			p.fontsExt = true
		}
	}
	if strings.Contains(strings.ToLower(full), "fonts.googleapis.com/css") {
		p.fontsExt = true // also @import in <style>
	}
	for _, t := range seoReImgTag.FindAllString(s, -1) {
		a := attrs(t)
		if a["width"] == "" || a["height"] == "" {
			p.noDims++
		}
		if a["loading"] == "" {
			p.noLazy++
		}
	}
	if m := seoReH1Text.FindStringSubmatch(s); m != nil {
		p.h1Text = cleanText(m[1])
	}
	for _, m := range seoReParaText.FindAllStringSubmatch(s, -1) {
		if t := cleanText(m[1]); utf8.RuneCountInString(t) >= 60 {
			p.firstP = t
			break
		}
	}
	return p
}

// localRef: a link or image of the page as a file of the site ("" when it is not one).
func localRef(page, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "#") || strings.Contains(ref, "://") || strings.HasPrefix(ref, "//") || strings.Contains(strings.SplitN(ref, "/", 2)[0], ":") {
		return ""
	}
	if i := strings.IndexAny(ref, "?#"); i >= 0 {
		ref = ref[:i]
	}
	var p string
	if strings.HasPrefix(ref, "/") {
		p = path.Clean(ref)
	} else {
		p = path.Clean(path.Join("/", path.Dir("/"+page), ref))
	}
	if strings.HasSuffix(ref, "/") || p == "/" {
		p = strings.TrimSuffix(p, "/") + "/index.html"
	}
	return strings.TrimPrefix(p, "/")
}

func seoAudit(dir string) (*SEOReport, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf(tr("folder ne postoji: %s", "the folder does not exist: %s"), dir)
	}
	sizes := map[string]int64{}
	var pages []string
	filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != abs && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(abs, p)
		rel = filepath.ToSlash(rel)
		if !validPath(rel) || strings.HasPrefix(rel, "_data/") || len(sizes) > maxFilesPerSite {
			return nil
		}
		if info, err := d.Info(); err == nil {
			sizes[rel] = info.Size()
		}
		if isHTMLRel(rel) && path.Base(rel) != "404.html" {
			pages = append(pages, rel)
		}
		return nil
	})
	sort.Strings(pages)
	rep := &SEOReport{Pages: []SEOPage{}, Top: []SEOIssue{}, Site: []SEOIssue{}}
	if len(pages) == 0 {
		rep.Site = append(rep.Site, SEOIssue{Code: "no_pages", Level: "vazno"})
		return rep, nil
	}
	parsed := map[string]seoParsed{}
	linked := map[string]bool{}
	titles, descs := map[string]int{}, map[string]int{}
	for _, pg := range pages {
		b, err := os.ReadFile(filepath.Join(abs, filepath.FromSlash(pg))) // #nosec G304 -- stranica iz foldera sajta koji je vlasnik izabrao
		if err != nil {
			continue
		}
		p := parseSEO(b)
		parsed[pg] = p
		for _, l := range p.links {
			if r := localRef(pg, l); r != "" && r != pg {
				linked[r] = true
			}
		}
		if p.title != "" {
			titles[strings.ToLower(p.title)]++
		}
		if p.desc != "" {
			descs[strings.ToLower(p.desc)]++
		}
	}
	home := "index.html"
	if _, ok := parsed[home]; !ok {
		home = pages[0]
	}
	brand := ""
	if hp, ok := parsed[home]; ok {
		brand = titleBrand(hp.title)
	}
	agg := map[string]*SEOIssue{}
	sum := 0
	for _, pg := range pages {
		p, ok := parsed[pg]
		if !ok {
			continue
		}
		var is []SEOIssue
		score := 100
		add := func(code, level string, n int, value string, minus int) {
			is = append(is, SEOIssue{Code: code, Level: level, N: n, Value: value, Suggest: suggestFor(code, p, brand)})
			score -= minus
			a := agg[code]
			if a == nil {
				a = &SEOIssue{Code: code, Level: level}
				agg[code] = a
			}
			a.N++
		}
		tl, dl := utf8.RuneCountInString(p.title), utf8.RuneCountInString(p.desc)
		switch {
		case p.title == "":
			add("title_missing", "vazno", 0, "", 25)
		case tl < 15:
			add("title_short", "preporuka", tl, p.title, 8)
		case tl > 65:
			add("title_long", "preporuka", tl, p.title, 6)
		}
		if p.title != "" && titles[strings.ToLower(p.title)] > 1 {
			add("title_dup", "preporuka", titles[strings.ToLower(p.title)], p.title, 10)
		}
		switch {
		case p.desc == "":
			add("desc_missing", "vazno", 0, "", 20)
		case dl < 50:
			add("desc_short", "preporuka", dl, p.desc, 6)
		case dl > 165:
			add("desc_long", "preporuka", dl, p.desc, 4)
		}
		if p.desc != "" && descs[strings.ToLower(p.desc)] > 1 {
			add("desc_dup", "preporuka", descs[strings.ToLower(p.desc)], p.desc, 8)
		}
		if p.h1 == 0 {
			add("h1_missing", "vazno", 0, "", 12)
		} else if p.h1 > 1 {
			add("h1_many", "preporuka", p.h1, "", 4)
		}
		if p.headSkip {
			add("head_skip", "info", 0, "", 2)
		}
		if !p.viewport {
			add("viewport_missing", "vazno", 0, "", 15)
		}
		if p.lang == "" {
			add("lang_missing", "preporuka", 0, "", 5)
		}
		if p.noAlt > 0 {
			m := 2 * p.noAlt
			if m > 10 {
				m = 10
			}
			add("img_alt", "preporuka", p.noAlt, "", m)
		}
		if strings.Contains(p.robots, "noindex") {
			add("noindex", "vazno", 0, "", 40)
		}
		if pg != home && !linked[pg] && !thanksPage(pg) {
			add("orphan", "preporuka", 0, "", 5)
		}
		// weight: the page and the images it shows
		var kb int64 = sizes[pg]
		seen := map[string]bool{}
		for _, im := range p.imgs {
			if r := localRef(pg, im); r != "" && !seen[r] {
				seen[r] = true
				kb += sizes[r]
			}
		}
		kb /= 1024
		switch {
		case kb > 3072:
			add("heavy", "vazno", int(kb), "", 10)
		case kb > 1536:
			add("heavy", "preporuka", int(kb), "", 5)
		}
		// links (0.17.0)
		if p.genericLinks > 0 {
			add("link_text", "preporuka", p.genericLinks, "", 2)
		}
		if p.jsLinks > 0 {
			add("bad_link", "preporuka", p.jsLinks, "", 3)
		}
		// speed (0.17.0): what the page waits for, what moves while it loads
		if p.blocking > 0 {
			add("render_block", "preporuka", p.blocking, "", 3)
		}
		var code int64
		seenC := map[string]bool{}
		for _, c := range p.codeRefs {
			if r := localRef(pg, c); r != "" && !seenC[r] {
				seenC[r] = true
				code += sizes[r]
			}
		}
		if code /= 1024; code > 400 {
			add("code_heavy", "preporuka", int(code), "", 4)
		}
		if p.noDims > 0 {
			add("img_dims", "preporuka", p.noDims, "", min(p.noDims, 4))
		}
		if p.fontsExt {
			add("fonts_ext", "info", 0, "", 0)
		}
		if p.noLazy > 2 {
			add("img_lazy", "info", p.noLazy-2, "", 0)
		}
		if !p.ogTitle {
			add("og_auto", "info", 0, "", 0)
		}
		if score < 0 {
			score = 0
		}
		sum += score
		rep.Pages = append(rep.Pages, SEOPage{Path: pg, Title: p.title, Desc: p.desc, Score: score, KB: int(kb), Issues: is})
	}
	if len(rep.Pages) > 0 {
		rep.Score = sum / len(rep.Pages)
	}
	if _, ok := sizes["favicon.ico"]; !ok {
		icon := false
		for rel := range sizes {
			b := strings.ToLower(path.Base(rel))
			if strings.HasPrefix(b, "favicon") || strings.HasPrefix(b, "apple-touch-icon") || strings.HasPrefix(b, "ikonica") || strings.HasPrefix(b, "icon") {
				icon = true
			}
		}
		if !icon {
			rep.Site = append(rep.Site, SEOIssue{Code: "favicon", Level: "info"})
		}
	}
	if p, ok := parsed[home]; ok && p.hasLD {
		rep.Site = append(rep.Site, SEOIssue{Code: "ld_own", Level: "info"})
	}
	order := map[string]int{"vazno": 0, "preporuka": 1, "info": 2}
	for _, a := range agg {
		if a.Level == "info" {
			continue
		}
		rep.Top = append(rep.Top, *a)
	}
	sort.Slice(rep.Top, func(i, j int) bool {
		a, b := rep.Top[i], rep.Top[j]
		if order[a.Level] != order[b.Level] {
			return order[a.Level] < order[b.Level]
		}
		if a.N != b.N {
			return a.N > b.N
		}
		return a.Code < b.Code
	})
	sort.SliceStable(rep.Pages, func(i, j int) bool { return rep.Pages[i].Score < rep.Pages[j].Score })
	seoNoNull(rep)
	return rep, nil
}

// seoNoNull (0.39.1): a page without findings has an empty list, not null (the
// panel and the PDF report went through it and stopped)
func seoNoNull(rep *SEOReport) {
	for i := range rep.Pages {
		if rep.Pages[i].Issues == nil {
			rep.Pages[i].Issues = []SEOIssue{}
		}
	}
}

// genericLinkText: a link whose text says nothing about where it leads.
func genericLinkText(t string) bool {
	t = strings.Trim(strings.ToLower(strings.TrimSpace(t)), ".!:»›→> ")
	switch t {
	case "klikni ovde", "kliknite ovde", "klik", "ovde", "tu", "ovo", "više", "vise", "saznaj više", "saznajte više", "saznaj vise", "pročitaj više", "pročitajte više", "procitaj vise", "opširnije", "opsirnije", "detaljnije", "link", "ovaj link", "pogledaj", "pogledajte",
		"click here", "here", "more", "read more", "learn more", "this", "link here":
		return true
	}
	return false
}

// titleBrand: the business name at the end of the home page title
// ("Domaći hleb | Pekara Mrvica" → "Pekara Mrvica").
func titleBrand(t string) string {
	for _, sep := range []string{" | ", " · ", " – ", " — ", " - "} {
		if i := strings.LastIndex(t, sep); i > 0 {
			return strings.TrimSpace(t[i+len(sep):])
		}
	}
	return ""
}

// cutWords: at most n characters, ending at a whole word (and a sentence, when
// one ends late enough).
func cutWords(t string, n int) string {
	r := []rune(strings.TrimSpace(t))
	if len(r) <= n {
		return string(r)
	}
	r = r[:n]
	s := string(r)
	if i := strings.LastIndexAny(s, ".!?"); i >= n*2/3 {
		return s[:i+1]
	}
	if i := strings.LastIndex(s, " "); i > 0 {
		s = s[:i]
	}
	return strings.TrimRight(s, ",;:–- ")
}

// suggestFor (0.17.0): a title or a description proposed from the page's own
// text (the main heading, the first real paragraph); "" when there is nothing
// better to propose.
func suggestFor(code string, p seoParsed, brand string) string {
	switch code {
	case "title_missing", "title_short", "title_dup":
		base := p.h1Text
		if base == "" || strings.EqualFold(base, brand) {
			return ""
		}
		t := base
		if brand != "" && !strings.Contains(strings.ToLower(base), strings.ToLower(brand)) {
			t = cutWords(base, 60-3-utf8.RuneCountInString(brand)) + " | " + brand
		}
		t = cutWords(t, 60)
		if strings.EqualFold(t, p.title) || utf8.RuneCountInString(t) < 15 {
			return ""
		}
		return t
	case "title_long":
		return cutWords(p.title, 60)
	case "desc_missing", "desc_short", "desc_dup":
		if p.firstP == "" {
			return ""
		}
		if d := cutWords(p.firstP, 155); !strings.EqualFold(d, p.desc) {
			return d
		}
	case "desc_long":
		return cutWords(p.desc, 155)
	}
	return ""
}

// thanksPage: a page shown after a form ("hvala.html"), reached without a link.
func thanksPage(rel string) bool {
	b := strings.ToLower(strings.TrimSuffix(path.Base(rel), path.Ext(rel)))
	for _, x := range []string{"hvala", "thanks", "thank-you", "thankyou", "potvrda", "uspesno", "success"} {
		if b == x || strings.HasPrefix(b, x+"-") || strings.HasSuffix(b, "-"+x) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- the published copy

var (
	seoReHeadClose = regexp.MustCompile(`(?i)</head\s*>`)
	seoReType      = regexp.MustCompile(`^[A-Za-z]{3,40}$`) // a schema.org type
)

func jsonLDBusiness(b SEOBiz, url string) string {
	t := strings.TrimSpace(b.Type)
	if t == "" || !seoReType.MatchString(t) {
		t = "LocalBusiness"
	}
	ld := map[string]any{"@context": "https://schema.org", "@type": t, "name": strings.TrimSpace(b.Name)}
	if url != "" {
		ld["url"] = url
	}
	if b.Phone != "" {
		ld["telephone"] = strings.TrimSpace(b.Phone)
	}
	if b.Email != "" {
		ld["email"] = strings.TrimSpace(b.Email)
	}
	if b.Street != "" || b.City != "" {
		ld["address"] = map[string]any{"@type": "PostalAddress", "streetAddress": strings.TrimSpace(b.Street), "addressLocality": strings.TrimSpace(b.City), "postalCode": strings.TrimSpace(b.Postal), "addressCountry": "RS"}
	}
	if b.Lat != 0 || b.Lng != 0 {
		ld["geo"] = map[string]any{"@type": "GeoCoordinates", "latitude": math.Round(b.Lat*1e6) / 1e6, "longitude": math.Round(b.Lng*1e6) / 1e6}
	}
	if h := strings.TrimSpace(b.Hours); h != "" {
		var hs []string
		for _, x := range strings.Split(h, ",") {
			if x = strings.TrimSpace(x); x != "" {
				hs = append(hs, x)
			}
		}
		ld["openingHours"] = hs
	}
	j, _ := json.Marshal(ld)
	// no "</" inside the script
	return `<script type="application/ld+json">` + strings.ReplaceAll(string(j), "</", `<\/`) + `</script>`
}

// seoInject: the published copy of one page gets Open Graph tags (when it has
// none) and, on the home page, the business for Google (when it has no own).
func seoInject(rel string, b []byte, biz SEOBiz, base string) []byte {
	if !isHTMLRel(rel) {
		return b
	}
	b = lazyImages(b)
	loc := seoReHeadClose.FindIndex(b)
	if loc == nil {
		return b
	}
	p := parseSEO(b)
	var add strings.Builder
	pageURL := ""
	if base != "" {
		pageURL = strings.TrimSuffix(base, "/") + "/" + strings.TrimSuffix(strings.TrimSuffix(rel, "index.html"), "/")
		if strings.HasSuffix(rel, "index.html") && rel != "index.html" {
			pageURL += "/"
		}
	}
	if !p.ogTitle && p.title != "" {
		add.WriteString("\n" + `<meta property="og:type" content="website">`)
		add.WriteString("\n" + `<meta property="og:title" content="` + html.EscapeString(p.title) + `">`)
		if p.desc != "" {
			add.WriteString("\n" + `<meta property="og:description" content="` + html.EscapeString(p.desc) + `">`)
		}
		if pageURL != "" {
			add.WriteString("\n" + `<meta property="og:url" content="` + html.EscapeString(pageURL) + `">`)
		}
		if !p.ogImage && base != "" {
			for _, im := range p.imgs {
				if r := localRef(rel, im); r != "" && !strings.HasSuffix(strings.ToLower(r), ".svg") {
					add.WriteString("\n" + `<meta property="og:image" content="` + html.EscapeString(strings.TrimSuffix(base, "/")+"/"+r) + `">`)
					break
				}
			}
		}
	}
	if rel == "index.html" && !biz.empty() && !p.hasLD {
		root := ""
		if base != "" {
			root = strings.TrimSuffix(base, "/") + "/"
		}
		add.WriteString("\n" + jsonLDBusiness(biz, root))
	}
	if add.Len() == 0 {
		return b
	}
	out := make([]byte, 0, len(b)+add.Len()+1)
	out = append(out, b[:loc[0]]...)
	out = append(out, add.String()+"\n"...)
	return append(out, b[loc[0]:]...)
}

var seoReBodyOpen = regexp.MustCompile(`(?is)<body\b[^>]*>`)

// lazyImages (0.17.0): in the published copy, images after the first two of
// the page get loading="lazy": the browser loads them when they come near the
// screen, so the page shows sooner. Images in scripts, templates and comments,
// and images that say how to load, stay as they are.
func lazyImages(b []byte) []byte {
	s := string(b)
	start := 0
	if m := seoReBodyOpen.FindStringIndex(s); m != nil {
		start = m[1]
	}
	var skip [][]int
	skip = append(skip, seoReComment.FindAllStringIndex(s, -1)...)
	skip = append(skip, seoReScriptSt.FindAllStringIndex(s, -1)...)
	inside := func(i int) bool {
		for _, r := range skip {
			if i >= r[0] && i < r[1] {
				return true
			}
		}
		return false
	}
	var out strings.Builder
	last, seen, changed := 0, 0, false
	for _, m := range seoReImgTag.FindAllStringIndex(s, -1) {
		if m[0] < start || inside(m[0]) {
			continue
		}
		seen++
		if seen <= 2 {
			continue
		}
		if _, ok := attrs(s[m[0]:m[1]])["loading"]; ok {
			continue
		}
		out.WriteString(s[last : m[0]+4])
		out.WriteString(` loading="lazy"`)
		last, changed = m[0]+4, true
	}
	if !changed {
		return b
	}
	out.WriteString(s[last:])
	return []byte(out.String())
}

// ---------------------------------------------------------------- panel

func (n *Node) apiSEO(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		n.mu.Lock()
		dir, biz := n.settings.SiteDir, n.settings.SEOBiz
		n.mu.Unlock()
		if dir == "" {
			writeJSON(w, map[string]any{"report": nil, "biz": biz, "base": n.seoBase()})
			return
		}
		rep, err := seoAudit(dir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"report": rep, "biz": biz, "base": n.seoBase()})
	case http.MethodPost:
		var req struct {
			Biz *SEOBiz `json:"biz"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil || req.Biz == nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		b := *req.Biz
		for _, s := range []*string{&b.Name, &b.Type, &b.Street, &b.City, &b.Postal, &b.Phone, &b.Email, &b.Hours} {
			*s = strings.TrimSpace(*s)
			if utf8.RuneCountInString(*s) > 200 {
				http.Error(w, tr("predugačko polje (najviše 200 znakova)", "a field is too long (at most 200 characters)"), http.StatusBadRequest)
				return
			}
		}
		if b.Type != "" && !seoReType.MatchString(b.Type) {
			http.Error(w, tr("vrsta delatnosti nije ispravna", "the kind of business is not valid"), http.StatusBadRequest)
			return
		}
		if b.Name == "" && (b.Street != "" || b.Phone != "" || b.City != "" || b.Postal != "" || b.Email != "" || b.Hours != "") {
			http.Error(w, tr("upiši i naziv firme", "enter the business name too"), http.StatusBadRequest)
			return
		}
		if (b.Lat == 0) != (b.Lng == 0) || b.Lat < -90 || b.Lat > 90 || b.Lng < -180 || b.Lng > 180 || math.IsNaN(b.Lat) || math.IsNaN(b.Lng) {
			http.Error(w, tr("tačka na mapi nije ispravna", "the point on the map is not valid"), http.StatusBadRequest)
			return
		}
		n.mu.Lock()
		n.settings.SEOBiz = b
		n.saveSettings()
		n.mu.Unlock()
		writeJSON(w, map[string]any{"ok": true, "biz": b})
	default:
		http.Error(w, "GET ili POST", http.StatusMethodNotAllowed)
	}
}

// seoBase: the site's public address (the own domain when connected), for Open Graph.
func (n *Node) seoBase() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if d := n.settings.Domain; d != nil && d.Domain != "" && d.State == "ok" {
		return "https://" + d.Domain
	}
	return strings.TrimSuffix(n.publicURL, "/")
}
