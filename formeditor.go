package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The visual form editor ("Uređivač formi"): the owner puts a form together
// from fields in the panel, sees it, and gets the HTML (or a ready page).
// The form posts to _forms/<name> like any hand-written form, so messages,
// order codes and the rules work the same.

type FormField struct {
	Label       string   `json:"label"`
	Name        string   `json:"name,omitempty"` // made from the label
	Type        string   `json:"type"`
	Required    bool     `json:"required,omitempty"`
	Options     []string `json:"options,omitempty"` // for "select" and "radio"
	Placeholder string   `json:"placeholder,omitempty"`
}

type FormDef struct {
	Name   string      `json:"name"` // _forms/<name>
	Title  string      `json:"title,omitempty"`
	Intro  string      `json:"intro,omitempty"`
	Button string      `json:"button,omitempty"`
	Next   string      `json:"next,omitempty"` // a page of the site shown after sending, e.g. /hvala.html
	Track  bool        `json:"track,omitempty"`
	Fields []FormField `json:"fields"`
}

var fieldTypes = map[string]bool{"text": true, "email": true, "tel": true, "number": true, "date": true, "time": true, "textarea": true, "select": true, "radio": true, "checkbox": true}

var fieldSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

// fieldSlug: a field name from its label ("Šta želite?" → "sta_zelite").
func fieldSlug(label string) string {
	r := strings.NewReplacer("š", "s", "đ", "dj", "č", "c", "ć", "c", "ž", "z", "Š", "s", "Đ", "dj", "Č", "c", "Ć", "c", "Ž", "z")
	s := fieldSlugRe.ReplaceAllString(strings.ToLower(r.Replace(label)), "_")
	s = strings.Trim(s, "_")
	if len(s) > 40 {
		s = strings.Trim(s[:40], "_")
	}
	if s == "" {
		s = "polje"
	}
	return s
}

// normalize checks the form and fills in what is missing (names, button text).
func (f *FormDef) normalize() error {
	f.Name = strings.ToLower(strings.TrimSpace(f.Name))
	if !formNameRe.MatchString(f.Name) || len(f.Name) > 40 {
		return errors.New(tr("ime forme: mala slova, cifre, - i _ (npr. kontakt)", "form name: lowercase letters, digits, - and _ (e.g. contact)"))
	}
	f.Title, f.Intro, f.Button = strings.TrimSpace(f.Title), strings.TrimSpace(f.Intro), strings.TrimSpace(f.Button)
	if len([]rune(f.Title)) > 100 || len([]rune(f.Intro)) > 600 || len([]rune(f.Button)) > 40 {
		return errors.New(tr("naslov, uvod ili tekst dugmeta je predugačak", "the title, intro or button text is too long"))
	}
	if f.Button == "" {
		f.Button = "Pošalji"
	}
	f.Next = strings.TrimSpace(f.Next)
	if f.Next != "" && !strings.HasPrefix(f.Next, "/") {
		f.Next = "/" + f.Next
	}
	if f.Next != "" && (strings.HasPrefix(f.Next, "//") || strings.ContainsAny(f.Next, "\\\"'<> ")) {
		return errors.New(tr("stranica posle slanja: putanja na sajtu, npr. /hvala.html", "page after sending: a path on the site, e.g. /thanks.html"))
	}
	if len(f.Fields) == 0 {
		return errors.New(tr("forma nema nijedno polje", "the form has no fields"))
	}
	if len(f.Fields) > 30 {
		return errors.New(tr("najviše 30 polja", "at most 30 fields"))
	}
	used := map[string]bool{}
	for i := range f.Fields {
		x := &f.Fields[i]
		x.Label, x.Placeholder = strings.TrimSpace(x.Label), strings.TrimSpace(x.Placeholder)
		if x.Label == "" {
			return fmt.Errorf(tr("polje %d nema naziv", "field %d has no label"), i+1)
		}
		if len([]rune(x.Label)) > 120 || len([]rune(x.Placeholder)) > 80 {
			return fmt.Errorf(tr("polje „%s“: naziv je predugačak", "field “%s”: the label is too long"), x.Label)
		}
		if !fieldTypes[x.Type] {
			return fmt.Errorf(tr("polje „%s“: nepoznata vrsta", "field “%s”: unknown type"), x.Label)
		}
		opts := []string{}
		for _, o := range x.Options {
			if o = strings.TrimSpace(o); o != "" && len(opts) < 30 {
				if len([]rune(o)) > 80 {
					return fmt.Errorf(tr("polje „%s“: izbor je predugačak", "field “%s”: a choice is too long"), x.Label)
				}
				opts = append(opts, o)
			}
		}
		x.Options = opts
		if (x.Type == "select" || x.Type == "radio") && len(opts) == 0 {
			return fmt.Errorf(tr("polje „%s“: upiši izbore, odvojene zarezom", "field “%s”: enter the choices, separated by commas"), x.Label)
		}
		if x.Type != "select" && x.Type != "radio" {
			x.Options = nil
		}
		base := fieldSlug(x.Label)
		if strings.HasPrefix(base, "_") || base == "" {
			base = "polje"
		}
		name := base
		for n := 2; used[name]; n++ {
			name = fmt.Sprintf("%s_%d", base, n)
		}
		used[name] = true
		x.Name = name
	}
	return nil
}

// FormHTML: the form for the owner's own page.
func (f *FormDef) FormHTML() string {
	e := html.EscapeString
	var b strings.Builder
	fmt.Fprintf(&b, "<!-- Forma „%s“, napravljena u Mobi (Poruke i mejl → Uređivač formi) -->\n<form class=\"moba-forma\" action=\"_forms/%s\" method=\"post\">\n", e(f.Name), f.Name)
	for _, x := range f.Fields {
		id := "mf-" + f.Name + "-" + x.Name
		star, req := "", ""
		if x.Required {
			star, req = " *", " required"
		}
		ph := ""
		if x.Placeholder != "" {
			ph = ` placeholder="` + e(x.Placeholder) + `"`
		}
		switch x.Type {
		case "checkbox":
			fmt.Fprintf(&b, "  <p><label><input type=\"checkbox\" name=\"%s\" value=\"da\"%s> %s%s</label></p>\n", x.Name, req, e(x.Label), star)
		case "radio":
			fmt.Fprintf(&b, "  <fieldset>\n    <legend>%s%s</legend>\n", e(x.Label), star)
			for i, o := range x.Options {
				r := ""
				if i == 0 {
					r = req
				}
				fmt.Fprintf(&b, "    <label><input type=\"radio\" name=\"%s\" value=\"%s\"%s> %s</label><br>\n", x.Name, e(o), r, e(o))
			}
			b.WriteString("  </fieldset>\n")
		case "select":
			fmt.Fprintf(&b, "  <p><label for=\"%s\">%s%s</label><br>\n  <select id=\"%s\" name=\"%s\"%s>\n    <option value=\"\">— izaberi —</option>\n", id, e(x.Label), star, id, x.Name, req)
			for _, o := range x.Options {
				fmt.Fprintf(&b, "    <option>%s</option>\n", e(o))
			}
			b.WriteString("  </select></p>\n")
		case "textarea":
			fmt.Fprintf(&b, "  <p><label for=\"%s\">%s%s</label><br>\n  <textarea id=\"%s\" name=\"%s\" rows=\"4\"%s%s></textarea></p>\n", id, e(x.Label), star, id, x.Name, ph, req)
		default:
			auto := map[string]string{"email": ` autocomplete="email"`, "tel": ` autocomplete="tel"`}[x.Type]
			fmt.Fprintf(&b, "  <p><label for=\"%s\">%s%s</label><br>\n  <input id=\"%s\" name=\"%s\" type=\"%s\"%s%s%s></p>\n", id, e(x.Label), star, id, x.Name, x.Type, auto, ph, req)
		}
	}
	b.WriteString("  <input name=\"_gotcha\" style=\"display:none\" tabindex=\"-1\" autocomplete=\"off\">\n")
	if f.Next != "" {
		fmt.Fprintf(&b, "  <input type=\"hidden\" name=\"_next\" value=\"%s\">\n", e(f.Next))
	}
	fmt.Fprintf(&b, "  <button type=\"submit\">%s</button>\n</form>\n", e(f.Button))
	// 0.30.0: sealed in the visitor's browser; without the script the form works the same
	b.WriteString("<script src=\"_forma.js\" defer></script>\n")
	if f.Track {
		b.WriteString("<p><a href=\"_status\">Proveri status porudžbine</a></p>\n")
	}
	return b.String()
}

const formPageCSS = `body{font-family:system-ui,sans-serif;max-width:640px;margin:0 auto;padding:24px;line-height:1.5;color:#222}
.moba-forma p{margin:0 0 14px}.moba-forma label{font-weight:500}
.moba-forma input:not([type=checkbox]):not([type=radio]),.moba-forma select,.moba-forma textarea{box-sizing:border-box;width:100%;font:inherit;padding:9px 11px;border:1px solid #bbb;border-radius:8px;margin-top:4px}
.moba-forma fieldset{border:0;padding:0;margin:0 0 14px}.moba-forma legend{font-weight:500;padding:0;margin-bottom:4px}
.moba-forma button{font:inherit;padding:10px 20px;border:0;border-radius:8px;background:#1f6feb;color:#fff;cursor:pointer}`

// PageHTML: a whole page with the form (for "Napravi stranicu" and the preview).
func (f *FormDef) PageHTML() string {
	e := html.EscapeString
	title := f.Title
	if title == "" {
		title = "Forma"
	}
	intro := ""
	if f.Intro != "" {
		for _, p := range strings.Split(f.Intro, "\n") {
			if p = strings.TrimSpace(p); p != "" {
				intro += "<p>" + e(p) + "</p>\n"
			}
		}
	}
	return "<!doctype html>\n<html lang=\"sr\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>" + e(title) + "</title>\n<meta name=\"description\" content=\"" + e(title) + "\">\n<style>\n" + formPageCSS + "\n</style>\n</head>\n<body>\n<p><a href=\"./\">← Početna</a></p>\n<h1>" + e(title) + "</h1>\n" + intro + f.FormHTML() + "</body>\n</html>\n"
}

func (n *Node) savedForms() []FormDef {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]FormDef{}, n.settings.Forms...)
}

// SaveForm keeps the form in Moba; "order with a code" also changes the rules for the gateway.
func (n *Node) SaveForm(f FormDef) (FormDef, error) {
	if err := f.normalize(); err != nil {
		return f, err
	}
	b := n.bizSettings()
	has := false
	track := []string{}
	for _, t := range b.Track {
		if t == f.Name {
			has = true
			if !f.Track {
				continue
			}
		}
		track = append(track, t)
	}
	if f.Track && !has {
		track = append(track, f.Name)
	}
	if has != f.Track {
		b.Track = track
		if err := n.SetBiz(b); err != nil {
			return f, err
		}
	}
	n.mu.Lock()
	found := false
	for i := range n.settings.Forms {
		if n.settings.Forms[i].Name == f.Name {
			n.settings.Forms[i], found = f, true
		}
	}
	if !found {
		if len(n.settings.Forms) >= 20 {
			n.mu.Unlock()
			return f, errors.New(tr("najviše 20 formi", "at most 20 forms"))
		}
		n.settings.Forms = append(n.settings.Forms, f)
	}
	n.saveSettings()
	n.mu.Unlock()
	n.logf("forma „%s“ je sačuvana", f.Name)
	return f, nil
}

func (n *Node) DeleteForm(name string) {
	n.mu.Lock()
	out := n.settings.Forms[:0]
	for _, f := range n.settings.Forms {
		if f.Name != name {
			out = append(out, f)
		}
	}
	n.settings.Forms = out
	n.saveSettings()
	n.mu.Unlock()
}

var pageFileRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,40}$`)

// MakeFormPage writes <file>.html with the form into the site folder (never over an existing file).
func (n *Node) MakeFormPage(f FormDef, file string) (string, error) {
	if err := f.normalize(); err != nil {
		return "", err
	}
	file = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(file)), ".html")
	if file == "" {
		file = f.Name
	}
	if !pageFileRe.MatchString(file) {
		return "", errors.New(tr("ime stranice: mala slova, cifre, - i _", "page name: lowercase letters, digits, - and _"))
	}
	n.mu.Lock()
	dir := n.settings.SiteDir
	n.mu.Unlock()
	if dir == "" {
		return "", errors.New(tr("prvo izaberi folder sajta (kartica Sajt)", "choose the site folder first (Site tab)"))
	}
	p := filepath.Join(dir, file+".html")
	if _, err := os.Stat(p); err == nil {
		return "", fmt.Errorf(tr("u folderu sajta već postoji %s.html; izaberi drugo ime ili kopiraj HTML u nju", "the site folder already has %s.html; choose another name or copy the HTML into it"), file)
	}
	if err := os.WriteFile(p, []byte(f.PageHTML()), 0o644); err != nil { // #nosec G306 -- stranica sa formom ide u folder sajta vlasnika; ostali programi (editor) treba da je čitaju
		return "", err
	}
	n.logf("napravljena je stranica %s.html sa formom „%s“", file, f.Name)
	return p, nil
}

// /api/forms: GET the saved forms; POST {render}, {save}, {delete}, {page,file}.
func (n *Node) apiForms(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, map[string]any{"forms": n.savedForms()})
		return
	}
	var req struct {
		Render *FormDef `json:"render"`
		Save   *FormDef `json:"save"`
		Delete string   `json:"delete"`
		Page   *FormDef `json:"page"`
		File   string   `json:"file"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	switch {
	case req.Render != nil:
		f := *req.Render
		if err := f.normalize(); err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"form": f, "html": f.FormHTML(), "page": f.PageHTML()})
	case req.Save != nil:
		f, err := n.SaveForm(*req.Save)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"form": f, "forms": n.savedForms()})
	case req.Delete != "":
		n.DeleteForm(req.Delete)
		writeJSON(w, map[string]any{"forms": n.savedForms()})
	case req.Page != nil:
		p, err := n.MakeFormPage(*req.Page, req.File)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"page": p})
	default:
		http.Error(w, "nepoznat zahtev", http.StatusBadRequest)
	}
}
