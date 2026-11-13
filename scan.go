package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Site scan: Moba reads the site (without changing any file) and finds what it
// really uses:
//   - every <form> and its field names (connected to Moba or not)
//   - JavaScript that reads/writes _data/<name>, and the item fields it uses
// From that the panel proposes collections, so nothing unusable gets created.

type ScanForm struct {
	Key     string   `json:"key"` // "page.html#id" or "page.html#2" (2nd form on the page)
	Page    string   `json:"page"`
	ID      string   `json:"id,omitempty"`
	Index   int      `json:"index"`
	Fields  []string `json:"fields"`
	Action  string   `json:"action"`           // as written in the HTML
	Native  string   `json:"native,omitempty"` // action already points to Moba: "_forms/x" / "_data/x"
	Target  string   `json:"target,omitempty"` // linked in the panel: "_forms/x" / "_data/x"
	Suggest string   `json:"suggest"`          // proposed name
}

type ScanCollection struct {
	Name    string   `json:"name"`
	Mode    string   `json:"mode"` // inferred: public / private / moderated
	Fields  []string `json:"fields"`
	Shown   bool     `json:"shown"`
	Written bool     `json:"written"`
	Pages   []string `json:"pages"`
}

type ScanResult struct {
	Scanned     bool             `json:"scanned"`
	Forms       []ScanForm       `json:"forms"`
	Collections []ScanCollection `json:"collections"`
}

var (
	tagRe      = regexp.MustCompile(`(?s)<(/?)([a-zA-Z][a-zA-Z0-9-]*)((?:[^>"']|"[^"]*"|'[^']*')*)>`)
	attrRe     = regexp.MustCompile(`([a-zA-Z_:@][-a-zA-Z0-9_:.@]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+)))?`)
	dataURLRe  = regexp.MustCompile(`_data/([a-z0-9][a-z0-9_-]{0,39})`)
	formsURLRe = regexp.MustCompile(`_forms/([A-Za-z0-9_-]{1,40})`)
	skipRe     = regexp.MustCompile(`(?is)<!--.*?-->|<script\b[^>]*>.*?</script>|<style\b[^>]*>.*?</style>`)
	scriptRe   = regexp.MustCompile(`(?is)<script\b[^>]*>(.*?)</script>`)
	voidTags   = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true}
	// JS item access: forEach(p => …), map(function (p) …), for (const p of …)
	iterRe     = regexp.MustCompile(`(?:forEach|map|filter|find|some|every|sort)\s*\(\s*(?:\(\s*)?(?:function\s*\(\s*)?([A-Za-z_$][\w$]*)|for\s*\(\s*(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s+of\b`)
	jsonKeysRe = regexp.MustCompile(`JSON\.stringify\s*\(\s*\{([^}]*)\}`)
	objKeyRe   = regexp.MustCompile(`(?:^|,)\s*['"]?([\p{L}_$][\p{L}\w$ -]*?)['"]?\s*(?::|,|$)`)
)

var jsBuiltins = map[string]bool{"length": true, "map": true, "forEach": true, "filter": true, "find": true, "slice": true, "push": true, "join": true, "split": true, "trim": true, "toString": true, "toLowerCase": true, "toUpperCase": true, "replace": true, "includes": true, "indexOf": true, "then": true, "json": true, "ok": true, "sort": true, "reverse": true, "concat": true, "some": true, "every": true, "reduce": true, "keys": true, "values": true, "entries": true, "textContent": true, "innerHTML": true, "appendChild": true, "append": true, "className": true, "classList": true, "style": true, "src": true, "href": true, "value": true, "toFixed": true, "localeCompare": true, "startsWith": true, "endsWith": true, "padStart": true}

func parseAttrs(s string) map[string]string {
	out := map[string]string{}
	for _, m := range attrRe.FindAllStringSubmatch(s, -1) {
		k := strings.ToLower(m[1])
		v := m[2]
		if v == "" {
			v = m[3]
		}
		if v == "" {
			v = m[4]
		}
		if _, ok := out[k]; !ok {
			out[k] = v
		}
	}
	return out
}

// formTag is one <form …> start tag in the original page text.
type formTag struct {
	start, end int // byte offsets of the start tag
	attrs      map[string]string
	raw        string // attribute text
}

// findForms returns the <form> start tags outside comments/scripts/styles,
// in page order. The same function is used to scan and to rewrite, so the
// form numbering always matches.
func findForms(src string) []formTag {
	skip := skipRe.FindAllStringIndex(src, -1)
	inSkip := func(i int) bool {
		for _, r := range skip {
			if i >= r[0] && i < r[1] {
				return true
			}
		}
		return false
	}
	var out []formTag
	for _, m := range tagRe.FindAllStringSubmatchIndex(src, -1) {
		if m[2] != m[3] { // closing tag
			continue
		}
		if !strings.EqualFold(src[m[4]:m[5]], "form") || inSkip(m[0]) {
			continue
		}
		raw := src[m[6]:m[7]]
		out = append(out, formTag{start: m[0], end: m[1], attrs: parseAttrs(raw), raw: raw})
	}
	return out
}

// formFields lists input/select/textarea names between a form start tag and </form>.
func formFields(src string, from int) []string {
	end := len(src)
	if i := strings.Index(strings.ToLower(src[from:]), "</form"); i >= 0 {
		end = from + i
	}
	body := skipRe.ReplaceAllString(src[from:end], "")
	var fields []string
	seen := map[string]bool{}
	for _, m := range tagRe.FindAllStringSubmatch(body, -1) {
		if m[1] == "/" {
			continue
		}
		tag := strings.ToLower(m[2])
		if tag != "input" && tag != "select" && tag != "textarea" {
			continue
		}
		a := parseAttrs(m[3])
		t := strings.ToLower(a["type"])
		if t == "submit" || t == "button" || t == "reset" || t == "image" || t == "file" {
			continue
		}
		name := strings.TrimSuffix(strings.TrimSpace(a["name"]), "[]")
		if name == "" || strings.HasPrefix(name, "_") || seen[name] || !fieldNameRe.MatchString(name) {
			continue
		}
		seen[name] = true
		fields = append(fields, name)
	}
	return fields
}

var headingRe = regexp.MustCompile(`(?is)<h[1-4]\b[^>]*>(.*?)</h[1-4]>`)
var stripTagsRe = regexp.MustCompile(`(?s)<[^>]*>`)

// headingBefore returns the text of the last h1–h4 within ~1500 bytes before pos.
func headingBefore(src string, pos int) string {
	from := pos - 1500
	if from < 0 {
		from = 0
	}
	hs := headingRe.FindAllStringSubmatch(src[from:pos], -1)
	if len(hs) == 0 {
		return ""
	}
	t := strings.TrimSpace(stripTagsRe.ReplaceAllString(hs[len(hs)-1][1], ""))
	if f := strings.Fields(t); len(f) > 0 && len(f) <= 3 {
		return t
	}
	return ""
}

func formKey(page, id string, index int) string {
	if id != "" {
		return page + "#" + id
	}
	return page + "#" + strconv.Itoa(index)
}

var slugRe = regexp.MustCompile(`[^a-z0-9_-]+`)

func slugName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	r := strings.NewReplacer("č", "c", "ć", "c", "š", "s", "ž", "z", "đ", "dj", " ", "-")
	s = slugRe.ReplaceAllString(r.Replace(s), "")
	s = strings.Trim(s, "-_")
	if len(s) > 40 {
		s = s[:40]
	}
	if s == "" || !collNameRe.MatchString(s) {
		return ""
	}
	return s
}

type scanAcc struct {
	colls map[string]*ScanCollection
	order []string
	forms []ScanForm
}

func (a *scanAcc) coll(name, page string) *ScanCollection {
	c, ok := a.colls[name]
	if !ok {
		c = &ScanCollection{Name: name, Fields: []string{}}
		a.colls[name] = c
		a.order = append(a.order, name)
	}
	for _, p := range c.Pages {
		if p == page {
			return c
		}
	}
	if len(c.Pages) < 10 {
		c.Pages = append(c.Pages, page)
	}
	return c
}

func addField(c *ScanCollection, f string) {
	f = strings.TrimSpace(f)
	if f == "" || strings.HasPrefix(f, "_") || f == "id" || f == "created" || !fieldNameRe.MatchString(f) {
		return
	}
	for _, x := range c.Fields {
		if x == f {
			return
		}
	}
	c.Fields = append(c.Fields, f)
}

func (a *scanAcc) scanHTML(page, src string, links map[string]string) {
	for _, m := range scriptRe.FindAllStringSubmatch(src, -1) {
		a.scanJS(page, m[1])
	}
	base := strings.TrimSuffix(filepath.Base(page), filepath.Ext(page))
	for i, f := range findForms(src) {
		sf := ScanForm{Page: page, ID: f.attrs["id"], Index: i + 1, Action: f.attrs["action"]}
		sf.Key = formKey(page, sf.ID, sf.Index)
		sf.Fields = formFields(src, f.end)
		if sf.Fields == nil {
			sf.Fields = []string{}
		}
		if m := dataURLRe.FindStringSubmatch(sf.Action); m != nil {
			sf.Native = "_data/" + strings.TrimSuffix(m[1], ".json")
		} else if m := formsURLRe.FindStringSubmatch(sf.Action); m != nil {
			sf.Native = "_forms/" + m[1]
		}
		sf.Target = links[sf.Key]
		// suggested name: form id/name, the heading just above the form, else the page name
		for _, c := range []string{f.attrs["id"], f.attrs["name"], headingBefore(src, f.start), base} {
			if s := slugName(c); s != "" && s != "index" && s != "form" {
				sf.Suggest = s
				break
			}
		}
		if sf.Suggest == "" {
			sf.Suggest = "poruke"
		}
		t := sf.Native
		if t == "" {
			t = sf.Target
		}
		if name, ok := strings.CutPrefix(t, "_data/"); ok {
			c := a.coll(name, page)
			c.Written = true
			for _, fl := range sf.Fields {
				addField(c, fl)
			}
		}
		a.forms = append(a.forms, sf)
	}
}

func (a *scanAcc) scanJS(page, src string) {
	locs := dataURLRe.FindAllStringSubmatchIndex(src, -1)
	for k, m := range locs {
		name := strings.TrimSuffix(src[m[2]:m[3]], ".json")
		c := a.coll(name, page)
		// the code after this URL, up to the next _data/ URL (max ~3000 chars)
		end := len(src)
		if k+1 < len(locs) {
			end = locs[k+1][0]
		}
		if end-m[1] > 3000 {
			end = m[1] + 3000
		}
		region := src[m[1]:end]
		head := region
		if len(head) > 200 {
			head = head[:200]
		}
		if regexp.MustCompile(`(?i)method\s*:\s*['"]post['"]`).MatchString(head) {
			c.Written = true
			if jm := jsonKeysRe.FindStringSubmatch(region); jm != nil {
				for _, km := range objKeyRe.FindAllStringSubmatch(jm[1], -1) {
					addField(c, strings.TrimSpace(km[1]))
				}
			}
			continue
		}
		c.Shown = true
		// fields: properties read from the item variable
		vars := map[string]bool{}
		for _, im := range iterRe.FindAllStringSubmatch(region, -1) {
			v := im[1]
			if v == "" {
				v = im[2]
			}
			if v != "" && v != "r" && v != "res" && v != "response" {
				vars[v] = true
			}
		}
		for v := range vars {
			re := regexp.MustCompile(`\b` + regexp.QuoteMeta(v) + `(?:\.([\p{L}_$][\p{L}\w$]*)|\[\s*['"]([^'"]{1,40})['"]\s*\])`)
			for _, pm := range re.FindAllStringSubmatch(region, -1) {
				f := pm[1]
				if f == "" {
					f = pm[2]
				}
				if !jsBuiltins[f] {
					addField(c, f)
				}
			}
		}
	}
}

// ScanSite reads every .html/.htm/.js file of the site folder (read-only).
func ScanSite(dir string, links map[string]string) ScanResult {
	res := ScanResult{Scanned: dir != "", Forms: []ScanForm{}, Collections: []ScanCollection{}}
	if dir == "" {
		return res
	}
	a := &scanAcc{colls: map[string]*ScanCollection{}}
	n := 0
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if p != dir && (strings.HasPrefix(name, ".") || name == "_data" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".html" && ext != ".htm" && ext != ".js" {
			return nil
		}
		if n++; n > 2000 {
			return filepath.SkipAll
		}
		if info, err := d.Info(); err != nil || info.Size() > 2<<20 {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if ext == ".js" {
			a.scanJS(rel, string(b))
		} else {
			a.scanHTML(rel, string(b), links)
		}
		return nil
	})
	for _, name := range a.order {
		c := a.colls[name]
		switch {
		case c.Shown && c.Written:
			c.Mode = modeModerated
		case c.Written:
			c.Mode = modePrivate
		default:
			c.Mode = modePublic
		}
		res.Collections = append(res.Collections, *c)
	}
	sort.SliceStable(a.forms, func(i, j int) bool { return a.forms[i].Page < a.forms[j].Page })
	res.Forms = append(res.Forms, a.forms...)
	return res
}

// ---------- publishing: connect forms without touching the original files ----------

// rewriteForms points linked forms at Moba in the copy that gets published.
func rewriteForms(rel string, src []byte, links map[string]string) []byte {
	if len(links) == 0 {
		return src
	}
	s := string(src)
	forms := findForms(s)
	if len(forms) == 0 {
		return src
	}
	prefix := strings.Repeat("../", strings.Count(rel, "/")) // relative path back to the site root
	var b strings.Builder
	last := 0
	for i, f := range forms {
		target := links[formKey(rel, f.attrs["id"], i+1)]
		if target == "" {
			continue
		}
		raw := regexp.MustCompile(`(?i)\s(action|method)\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`).ReplaceAllString(f.raw, "")
		raw = strings.TrimRight(raw, " /")
		b.WriteString(s[last:f.start])
		b.WriteString(`<form` + raw + ` action="` + prefix + target + `" method="post">`)
		last = f.end
	}
	if last == 0 {
		return src
	}
	b.WriteString(s[last:])
	return []byte(b.String())
}
