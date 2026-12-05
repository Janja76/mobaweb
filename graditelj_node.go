package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"math"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The builder in Moba (0.31.0): the description is kept in graditelj.json, the
// made site in the folder graditelj-sajt (with the owner's pictures in slike/).
// While that folder is the site folder, every publish (also after a change in
// the Data) first makes the pages again, so prices and the rest are current.

const gBuilderDirName = "graditelj-sajt"

func (n *Node) gFile() string { return filepath.Join(n.dataDir, "graditelj.json") }
func (n *Node) gDir() string  { return filepath.Join(n.dataDir, gBuilderDirName) }

func (n *Node) loadGSite() (GSite, bool) {
	var s GSite
	b, err := os.ReadFile(n.gFile())
	if err != nil || json.Unmarshal(b, &s) != nil || s.Kind == "" {
		return GSite{}, false
	}
	return s, true
}

func (n *Node) saveGSite(s GSite) error {
	b, _ := json.MarshalIndent(s, "", " ")
	return writeDurable(n.gFile(), b)
}

// builderActive: the site folder is the builder's.
func (n *Node) builderActive() bool {
	n.mu.Lock()
	dir := n.settings.SiteDir
	n.mu.Unlock()
	return dir != "" && filepath.Clean(dir) == filepath.Clean(n.gDir())
}

// gInputFor: the Data, forms and busy days the page is made from.
func (n *Node) gInputFor(s GSite, preview bool) gInput {
	in := gInput{Records: map[string][]map[string]string{}, Forms: map[string]FormDef{}, Preview: preview, Now: time.Now()}
	for _, x := range s.Sections {
		if c := x.F["kolekcija"]; c != "" {
			if recs, ok := n.data.Records(c); ok {
				for _, r := range recs {
					if !r.Pending {
						in.Records[c] = append(in.Records[c], r.Data)
					}
				}
			}
		}
	}
	for _, f := range n.savedForms() {
		in.Forms[f.Name] = f
	}
	in.Cals = map[string]bool{}
	n.mu.Lock()
	for _, c := range n.settings.BookingCals {
		in.Cals[c.Name] = true
	}
	n.mu.Unlock()
	if recs, ok := n.data.Records(gBusyCollection); ok {
		for _, r := range recs {
			a, z := strings.TrimSpace(r.Data["od"]), strings.TrimSpace(r.Data["do"])
			if _, e1 := time.Parse("2006-01-02", a); e1 == nil {
				if _, e2 := time.Parse("2006-01-02", z); e2 != nil || z < a {
					z = a
				}
				// "do" is the day of leaving: busy until then, that day itself is free
				if z == a {
					t, _ := time.Parse("2006-01-02", a)
					z = t.AddDate(0, 0, 1).Format("2006-01-02")
				}
				in.Busy = append(in.Busy, [2]string{a, z})
			}
		}
	}
	_, err := os.Stat(filepath.Join(n.gDir(), "mapa.png"))
	in.HasMap = err == nil
	return in
}

// the collection of busy days for "zauzetost" (od, do: YYYY-MM-DD)
const gBusyCollection = "zauzeto"

// withBiz: the contact, the hours and the place come from "Business details for
// Google" (one place for both).
func (n *Node) withBiz(s GSite) GSite {
	n.mu.Lock()
	b := n.settings.SEOBiz
	n.mu.Unlock()
	s.Name = nz(b.Name, "Ime tvoje firme")
	s.Phone, s.Email, s.Address, s.City, s.Postal = b.Phone, b.Email, b.Street, b.City, b.Postal
	s.BizType = b.Type
	if b.Lat != 0 || b.Lng != 0 {
		s.Lat, s.Lon = strconv.FormatFloat(b.Lat, 'f', 6, 64), strconv.FormatFloat(b.Lng, 'f', 6, 64)
	}
	s.Hours = parseSchemaHours(b.Hours)
	return s
}

// renderBuilder: the pages into the builder's folder (the pictures stay).
func (n *Node) renderBuilder() error {
	s, ok := n.loadGSite()
	if !ok {
		return errors.New(tr("sajt iz graditelja još nije napravljen", "the builder's site is not made yet"))
	}
	s = n.withBiz(s)
	dir := n.gDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	n.ensureMapImage(s)
	files := renderGSite(s, n.gInputFor(s, false))
	// what an older version made and this one does not (another style's typefaces) goes
	os.RemoveAll(filepath.Join(dir, "slova"))
	for rel, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o600); err != nil { // #nosec G703 -- rel je ime koje pravi Moba (index.html, cir/, slova/)
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- hours

var schemaDays = []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"}

// parseSchemaHours: "Mo-Fr 08:00-16:00, Sa 09:00-13:00" → one entry per day
// (Monday first), "" for a closed day.
func parseSchemaHours(h string) [7]string {
	var out [7]string
	idx := func(d string) int {
		for i, x := range schemaDays {
			if strings.EqualFold(x, d) {
				return i
			}
		}
		return -1
	}
	days := func(spec string) []int {
		var l []int
		for _, dr := range strings.Split(spec, ",") {
			d1, d2, isRange := strings.Cut(dr, "-")
			i, j := idx(d1), idx(d1)
			if isRange {
				j = idx(d2)
			}
			if i < 0 || j < 0 {
				continue
			}
			for k := i; ; k = (k + 1) % 7 {
				l = append(l, k)
				if k == j {
					break
				}
			}
		}
		return l
	}
	// "Mo,We 08:00-12:00" comes split at the comma ("Mo" waits for the time),
	// and "Mo 09:00-13:00, 16:00-20:00" too (the second time goes to the same days)
	var pending, last []int
	for _, part := range strings.Split(h, ",") {
		f := strings.Fields(strings.TrimSpace(part))
		var ds []int
		tm := ""
		switch {
		case len(f) == 1 && strings.Contains(f[0], ":"):
			ds, tm = last, f[0]
		case len(f) == 1:
			pending = append(pending, days(f[0])...)
			continue
		case len(f) == 2:
			ds, tm = append(pending, days(f[0])...), f[1]
		default:
			pending = nil
			continue
		}
		pending = nil
		a, z, ok := strings.Cut(tm, "-")
		if !ok || !hhmm(a) || !hhmm(z) {
			continue
		}
		for _, k := range ds {
			if out[k] != "" {
				out[k] += ", "
			}
			out[k] += a + "-" + z
		}
		last = ds
	}
	return out
}

// ---------------------------------------------------------------- the map picture

// ensureMapImage: mapa.png (OpenStreetMap, made from tiles on this computer)
// for the place from the business details; made again when the place changes.
func (n *Node) ensureMapImage(s GSite) {
	file, stamp := filepath.Join(n.gDir(), "mapa.png"), filepath.Join(n.dataDir, "graditelj-mapa.txt")
	if s.Lat == "" || s.Lon == "" {
		os.Remove(file)
		return
	}
	key := s.Lat + "," + s.Lon
	if old, err := os.ReadFile(stamp); err == nil && string(old) == key {
		if _, err := os.Stat(file); err == nil {
			return
		}
	}
	la, e1 := strconv.ParseFloat(s.Lat, 64)
	lo, e2 := strconv.ParseFloat(s.Lon, 64)
	if e1 != nil || e2 != nil {
		return
	}
	b, err := n.mapImage(la, lo, 16, 768, 512)
	if err != nil {
		n.logf("graditelj: slika mape nije napravljena (%v); na sajtu ostaje link na mapu", err)
		return
	}
	if os.WriteFile(file, b, 0o600) == nil {
		os.WriteFile(stamp, []byte(key), 0o600)
	}
}

// mapImage: a w×h picture of the map around a place, with a marker in the middle.
func (n *Node) mapImage(lat, lon float64, z, w, h int) ([]byte, error) {
	scale := float64(int(1) << z)
	px := (lon + 180) / 360 * scale * 256
	sinLat := math.Sin(lat * math.Pi / 180)
	py := (0.5 - math.Log((1+sinLat)/(1-sinLat))/(4*math.Pi)) * scale * 256
	x0, y0 := int(px)-w/2, int(py)-h/2
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{0xe9, 0xee, 0xf3, 0xff}}, image.Point{}, draw.Src)
	got := 0
	for tx := x0 / 256; tx <= (x0+w)/256; tx++ {
		for ty := y0 / 256; ty <= (y0+h)/256; ty++ {
			if tx < 0 || ty < 0 || tx >= 1<<z || ty >= 1<<z {
				continue
			}
			b, err := n.osmTile(z, tx, ty)
			if err != nil {
				continue
			}
			t, err := png.Decode(bytes.NewReader(b))
			if err != nil {
				continue
			}
			got++
			r := image.Rect(tx*256-x0, ty*256-y0, tx*256-x0+256, ty*256-y0+256)
			draw.Draw(img, r, t, t.Bounds().Min, draw.Src)
		}
	}
	if got == 0 {
		return nil, errors.New(tr("pločice mape nisu dostupne", "map tiles are not available"))
	}
	drawPin(img, w/2, h/2)
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// drawPin: a red pin whose tip is at (cx, cy)
func drawPin(img *image.RGBA, cx, cy int) {
	red, white, shade := color.RGBA{0xd9, 0x30, 0x25, 0xff}, color.RGBA{0xff, 0xff, 0xff, 0xff}, color.RGBA{0, 0, 0, 0x40}
	hy := cy - 30 // the head's centre
	for y := cy - 46; y <= cy+3; y++ {
		for x := cx - 18; x <= cx+18; x++ {
			dx, dy := float64(x-cx), float64(y-hy)
			d := math.Hypot(dx, dy)
			in := d <= 15
			// the tail: a triangle from the head down to the tip
			if !in && y > hy && y <= cy {
				half := 15 * float64(cy-y) / float64(cy-hy) * 0.8
				in = math.Abs(dx) <= half
			}
			if !in {
				if math.Hypot(dx-2, dy-2) <= 16 && y < cy {
					img.SetRGBA(x, y, pinShade(img.RGBAAt(x, y), shade))
				}
				continue
			}
			c := red
			if d <= 6 {
				c = white
			}
			img.SetRGBA(x, y, c)
		}
	}
}

func pinShade(a, b color.RGBA) color.RGBA {
	f := float64(b.A) / 255
	mix := func(x, y uint8) uint8 { return uint8(float64(x)*(1-f) + float64(y)*f) }
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 0xff}
}

// ---------------------------------------------------------------- panel API

// /api/graditelj: GET the description (or none), the kinds, the styles, the
// collections, forms and calendars to choose from; POST {site} saves it;
// POST {start: kind} begins a new site of that kind.
func (n *Node) apiGBuilder(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s, ok := n.loadGSite()
		type kindOut struct {
			ID, Name, Style string
		}
		var kinds []kindOut
		for _, k := range gKinds {
			kinds = append(kinds, kindOut{k.ID, k.Name, k.Style})
		}
		var styles []map[string]string
		for _, st := range gStyles {
			styles = append(styles, map[string]string{"id": st.ID, "name": st.Name, "accent": st.Accent, "head": st.Head, "body": st.Body, "ink": st.Ink, "paper": st.Paper, "line": st.Line})
		}
		var forms []string
		for _, f := range n.savedForms() {
			forms = append(forms, f.Name)
		}
		n.mu.Lock()
		var cals []string
		for _, c := range n.settings.BookingCals {
			cals = append(cals, c.Name)
		}
		dir := n.settings.SiteDir
		n.mu.Unlock()
		var colls []string
		for _, c := range n.data.Collections() {
			colls = append(colls, c.Name)
		}
		var fonts []map[string]string
		for _, f := range gFonts {
			fonts = append(fonts, map[string]string{"id": f.ID, "name": f.Name})
		}
		pst, pdir := n.gPubState()
		out := map[string]any{"pub": map[string]string{"state": pst, "dir": pdir}, "kinds": kinds, "styles": styles, "fonts": fonts, "forms": forms, "calendars": cals, "collections": colls, "types": gSectionTypes,
			"active": n.builderActive(), "other_dir": dir != "" && !n.builderActive(), "dir": n.gDir()}
		if ok {
			out["site"] = s
			if k := gKindByID(s.Kind); k != nil {
				out["accent"] = n.withBiz(s).accent(gStyleByID(s.Style))
			}
		}
		writeJSON(w, out)
	case http.MethodPost:
		var req struct {
			Start string   `json:"start"`
			Site  *GSite   `json:"site"`
			Add   string   `json:"add"` // 0.33.0: a part with its own collection (tim, recenzije, pitanja)
			Cyr   []string `json:"cyr"` // 0.33.0: these texts in Cyrillic, as the site would make them
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		if req.Cyr != nil {
			if len(req.Cyr) > 200 {
				http.Error(w, "previše", http.StatusBadRequest)
				return
			}
			out := make([]string, len(req.Cyr))
			for i, x := range req.Cyr {
				out[i] = toCyr(x)
			}
			writeJSON(w, map[string]any{"cyr": out})
			return
		}
		if req.Add != "" {
			cur, _ := n.loadGSite()
			name, err := n.ensureGPart(req.Add, &cur)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if cur.Kind != "" {
				n.saveGSite(cur)
			}
			writeJSON(w, map[string]any{"ok": true, "kolekcija": name})
			return
		}
		if req.Start != "" {
			if st, dir := n.gPubState(); st != "" { // 0.39.0: a published site keeps its template
				http.Error(w, gPubRefusal(st, dir), http.StatusConflict)
				return
			}
			s, err := n.startGSite(req.Start)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, map[string]any{"ok": true, "site": s})
			return
		}
		if req.Site == nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		s, err := cleanGSite(*req.Site)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.Folder, s.Made, s.Tracked = "", nil, false
		if cur, ok := n.loadGSite(); ok {
			s.Folder, s.Made, s.Tracked = cur.Folder, cur.Made, cur.Tracked // set by the server only
		}
		if err := n.saveGSite(s); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if s.English { // the price lists get their English fields
			for _, x := range s.Sections {
				if x.Type == "usluge" && x.F["kolekcija"] != "" {
					n.ensureFields(x.F["kolekcija"], []string{"naziv_en", "opis_en", "kategorija_en"})
				}
			}
		}
		writeJSON(w, map[string]any{"ok": true, "site": s})
	default:
		http.Error(w, "GET ili POST", http.StatusMethodNotAllowed)
	}
}

// startGSite: a new site of a kind: the description with example text, the
// collection with example prices (only if there is none of that name yet), the
// form, and the business type for Google when it is not chosen yet.
func (n *Node) startGSite(kind string) (GSite, error) {
	k := gKindByID(kind)
	if k == nil {
		return GSite{}, errors.New(tr("nepoznata delatnost", "unknown kind of business"))
	}
	s := newGSite(k.ID)
	s.Tracked = true
	// 0.39.0: the builder never takes over a collection or a form of the same name
	// that is not its own (the site published from a folder may use it): it makes
	// its own (usluge-2, upit-2) and remembers it
	rename := map[string]string{}
	if k.Collection != "" {
		name := n.gFreeName("kolekcija", k.Collection, s.Made)
		if err := n.data.EnsureCollection(name, modePublic, []string{"naziv", "opis", "cena", "kategorija", "slika"}); err != nil {
			return s, err
		}
		for _, r := range k.Records {
			if _, err := n.data.Upsert(name, "", r); err != nil {
				return s, err
			}
		}
		s.Made = append(s.Made, "kolekcija:"+name)
		rename["kolekcija:"+k.Collection] = name
	}
	if k.ID == "smestaj" { // the busy days have a fixed name (the page reads them by it)
		if _, ok := n.data.Records(gBusyCollection); !ok {
			n.data.EnsureCollection(gBusyCollection, modePrivate, []string{"od", "do", "napomena"})
			s.Made = append(s.Made, "kolekcija:"+gBusyCollection)
		}
	}
	for i, x := range s.Sections { // 0.36.0: the parts with a list of their own (the portfolio's works)
		if _, ok := gPartCollections[x.Type]; ok && x.F["kolekcija"] == x.Type {
			name, err := n.ensureGPart(x.Type, &s)
			if err != nil {
				return s, err
			}
			s.Sections[i].F["kolekcija"] = name
		}
	}
	if k.Form != nil {
		f := *k.Form
		f.Name = n.gFreeName("forma", k.Form.Name, s.Made)
		if _, err := n.SaveForm(f); err != nil {
			return s, err
		}
		s.Made = append(s.Made, "forma:"+f.Name)
		rename["forma:"+k.Form.Name] = f.Name
	}
	for i := range s.Sections {
		for _, key := range []string{"kolekcija", "forma"} {
			if v, ok := rename[key+":"+s.Sections[i].F[key]]; ok {
				s.Sections[i].F[key] = v
			}
		}
	}
	// a calendar for "termini": the one there is, if there is one
	n.mu.Lock()
	cals := append([]BookingCal(nil), n.settings.BookingCals...)
	if n.settings.SEOBiz.Type == "" {
		n.settings.SEOBiz.Type = gSchemaType(k.ID)
		n.saveSettings()
	}
	n.mu.Unlock()
	for i := range s.Sections {
		if s.Sections[i].Type == "termini" {
			s.Sections[i].F["kalendar"] = ""
			if len(cals) > 0 {
				s.Sections[i].F["kalendar"] = cals[0].Name
			}
		}
	}
	return s, n.saveGSite(s)
}

// ensureFields: a collection gets the fields it lacks (the ones it has stay as they are)
func (n *Node) ensureFields(coll string, fields []string) {
	have := map[string]bool{}
	for _, c := range n.data.Collections() {
		if c.Name == coll {
			for _, f := range c.Fields {
				have[f] = true
			}
		}
	}
	var add []string
	for _, f := range fields {
		if !have[f] {
			add = append(add, f)
		}
	}
	if len(add) > 0 {
		n.data.EnsureCollection(coll, modePublic, add)
	}
}

// gFAQExamples: two questions to start from (the owner changes them)
var gFAQExamples = []map[string]string{
	{"pitanje": "Kako mogu da platim?", "odgovor": "Gotovinom ili karticom na licu mesta."},
	{"pitanje": "Da li je potrebno zakazati unapred?", "odgovor": "Preporučujemo, ali primamo i bez zakazivanja kad ima mesta."},
}

// gBlogExamples: 0.37.0: two posts to replace; the second shows how the text is written
var gBlogExamples = []map[string]string{
	{"naslov": "Primer: prvi tekst na blogu", "datum": "2026-12-01", "uvod": "Zameni ovaj tekst svojim; tekstovi su u Podacima, u kolekciji „blog“.",
		"tekst": "Svaki tekst ima naslov, datum, kratak uvod, fotografiju i sam tekst.\n\nPrazan red između rečenica pravi novi pasus."},
	{"naslov": "Primer: kako se piše tekst", "datum": "2026-12-04", "uvod": "Podnaslovi, spiskovi i pasusi, bez ikakvog koda.",
		"tekst": "Prazan red pravi novi pasus.\n\n## Podnaslov\n\nRed koji počinje sa „## “ postaje podnaslov.\n\n- red koji počinje crticom\n- postaje stavka spiska\n\nAdresa teksta nastaje od naslova; polje „adresa“ je menja (samo mala slova, brojevi i crtice)."},
}

// gWorkExamples: 0.36.0: three works to replace (with photos added in the Data)
var gWorkExamples = []map[string]string{
	{"naslov": "Primer: pejzaž sa Ovčara", "opis": "Zameni ovaj rad svojim: naslov, opis, fotografija i kategorija su u Podacima.", "kategorija": "Slike", "godina": "2026"},
	{"naslov": "Primer: portret po narudžbini", "opis": "Ulje na platnu, 40 × 50 cm.", "kategorija": "Portreti", "godina": "2026"},
	{"naslov": "Primer: venčanje u vinogradu", "opis": "Fotografije celog dana.", "kategorija": "Fotografija", "godina": "2025"},
}

// ensureGPart (0.33.0): the collection a part with its own list uses (made once;
// questions get two examples, people and reviews none: only real ones)
func (n *Node) ensureGPart(typ string, s *GSite) (string, error) {
	fields, ok := gPartCollections[typ]
	if !ok {
		return "", errors.New(tr("ovaj deo nema svoju kolekciju", "this part has no collection of its own"))
	}
	name := typ
	if s.Tracked { // 0.39.0: its own, or a new one beside one that is not
		name = n.gFreeName("kolekcija", typ, s.Made)
	}
	_, existed := n.data.Records(name)
	if !existed {
		if err := n.data.EnsureCollection(name, modePublic, fields); err != nil {
			return "", err
		}
		s.Made = append(s.Made, "kolekcija:"+name)
		if typ == "pitanja" {
			for _, r := range gFAQExamples {
				n.data.Upsert(name, "", r)
			}
		}
		if typ == "blog" {
			for _, r := range gBlogExamples {
				n.data.Upsert(name, "", r)
			}
		}
		if typ == "radovi" {
			for _, r := range gWorkExamples {
				n.data.Upsert(name, "", r)
			}
		}
	} else {
		n.ensureFields(name, fields)
	}
	return name, nil
}

// apiGBuilderExport (0.33.0): POST {dir}: the site as plain files in a folder of
// the owner's choice (empty or new), for hosting it elsewhere. Like publishing,
// it needs the account.
func (n *Node) apiGBuilderExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Dir string `json:"dir"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil || strings.TrimSpace(req.Dir) == "" {
		http.Error(w, tr("izaberi folder", "choose a folder"), http.StatusBadRequest)
		return
	}
	n.mu.Lock()
	need := n.account != nil && n.account.NeedUser
	n.mu.Unlock()
	if need {
		w.Header().Set("X-Moba-Nalog", "1")
		http.Error(w, tr("Za izvoz prvo otvori nalog i potvrdi mejl (Objava → Prvi korak: nalog).", "To export, first open an account and confirm the e-mail (Publish → First step: account)."), http.StatusForbidden)
		return
	}
	n2, err := n.exportGSite(req.Dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "files": n2, "dir": filepath.Clean(req.Dir)})
}

func (n *Node) exportGSite(dir string) (int, error) {
	s, ok := n.loadGSite()
	if !ok {
		return 0, errors.New(tr("prvo izaberi delatnost", "choose the kind of business first"))
	}
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) {
		return 0, errors.New(tr("upiši celu putanju foldera", "enter the whole path of the folder"))
	}
	if rel, err := filepath.Rel(n.dataDir, dir); err == nil && !strings.HasPrefix(rel, "..") {
		return 0, errors.New(tr("izaberi folder van foldera Mobe", "choose a folder outside Moba's folder"))
	}
	again := n.gLinked(dir) // 0.34.0: the folder it was exported to before: made again
	if ents, err := os.ReadDir(dir); err == nil && len(ents) > 0 && !again {
		return 0, errors.New(tr("folder nije prazan; izaberi prazan ili nov folder", "the folder is not empty; choose an empty or new one"))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- folder koji je vlasnik izabrao za svoj sajt
		return 0, err
	}
	s = n.withBiz(s)
	n.ensureMapImage(s)
	files := renderGSite(s, n.gInputFor(s, false))
	// the owner's pictures and the map
	// read inside the builder's folder only (a link out of it is not followed)
	if root, err := os.OpenRoot(n.gDir()); err == nil {
		rfs := root.FS()
		fs.WalkDir(rfs, ".", func(rel string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			if (strings.HasPrefix(rel, "slike/") || rel == "mapa.png") && photoExt[strings.ToLower(path.Ext(rel))] {
				if b, err := fs.ReadFile(rfs, rel); err == nil {
					files[rel] = b
				}
			}
			return nil
		})
		root.Close()
	}
	files["PROCITAJ.txt"] = []byte(tr("Sajt napravljen u graditelju Mobe.\n\nOvo su obični fajlovi: možeš ih staviti na bilo koji hosting. Forme, zakazivanje termina i šifrovanje poruka rade samo dok sajt radi preko Mobe (one koriste kapiju mobaweb.net); na drugom hostingu forme treba povezati drugačije.\n\nDok je ovaj folder povezan sa graditeljem (skriveni fajl .moba-graditelj), Moba pri svakoj objavi ponovo napravi stranice iz graditelja: cene iz Podataka i radno vreme su uvek tačni, ali izmene koje napraviš rukom u stranicama se gube. Za ručne izmene obriši fajl .moba-graditelj.\n\nSlova su pod licencom SIL Open Font License (slova/OFL.txt).\n",
		"A site made in Moba's builder.\n\nThese are plain files: you can put them on any hosting. Forms, booking and message encryption work only while the site runs through Moba (they use the mobaweb.net gateway); on other hosting the forms must be connected another way.\n\nWhile this folder is linked to the builder (the hidden file .moba-graditelj), Moba makes the pages from the builder again at every publish: the prices from the Data and the opening hours are always right, but changes you make by hand in the pages are lost. For changes by hand, delete the file .moba-graditelj.\n\nThe typefaces are under the SIL Open Font License (slova/OFL.txt).\n"))
	for rel, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil { // #nosec G301 -- folder koji je vlasnik izabrao
			return 0, err
		}
		if err := os.WriteFile(p, b, 0o644); err != nil { // #nosec G306 -- obični fajlovi sajta za hosting
			return 0, err
		}
	}
	// what the builder wrote last time and not now (the English page turned off, a picture taken out) goes
	for _, old := range gLinkRead(dir) {
		if _, ok := files[old]; !ok {
			os.Remove(filepath.Join(dir, filepath.FromSlash(old)))
		}
	}
	var list []string
	for rel := range files {
		list = append(list, rel)
	}
	sort.Strings(list)
	mark, _ := json.Marshal(list)
	if err := os.WriteFile(filepath.Join(dir, gLinkFile), mark, 0o644); err != nil { // #nosec G306 -- spisak fajlova graditelja, bez tajni
		return 0, err
	}
	if cur, ok := n.loadGSite(); ok && cur.Folder != dir {
		cur.Folder = dir
		if err := n.saveGSite(cur); err != nil {
			return 0, err
		}
	}
	return len(files), nil
}

func gSchemaType(kind string) string {
	return map[string]string{"frizer": "HairSalon", "restoran": "Restaurant", "radnja": "Store", "majstor": "HomeAndConstructionBusiness", "skola": "EducationalOrganization", "smestaj": "LodgingBusiness", "proslave": "EventVenue", "portfolio": "ProfessionalService", "blog": "ProfessionalService"}[kind]
}

// cleanGSite: what the panel sent, checked (known parts and styles, short fields).
func cleanGSite(s GSite) (GSite, error) {
	if gKindByID(s.Kind) == nil {
		return s, errors.New(tr("nepoznata delatnost", "unknown kind of business"))
	}
	s.Style = gStyleByID(s.Style).ID
	if gFontByID(s.Font) == nil {
		s.Font = ""
	}
	if s.Accent != "" && !hexColorRe.MatchString(s.Accent) {
		s.Accent = ""
	}
	if s.Accent2 != "" && !hexColorRe.MatchString(s.Accent2) {
		s.Accent2 = ""
	}
	if s.Logo != "" && !gLocalPicture(s.Logo) {
		return s, errors.New(tr("logo mora biti slika iz foldera sajta", "the logo must be a picture in the site folder"))
	}
	if len(s.Sections) > 30 {
		return s, errors.New(tr("previše delova", "too many parts"))
	}
	ids := map[string]bool{}
	for i := range s.Sections {
		x := &s.Sections[i]
		if !contains(gSectionTypes, x.Type) {
			return s, errors.New(tr("nepoznat deo stranice", "unknown part of the page"))
		}
		if x.ID == "" || ids[x.ID] || !gIDRe.MatchString(x.ID) {
			x.ID = fmt.Sprintf("%s-%d", x.Type, i+1)
		}
		ids[x.ID] = true
		if x.F == nil {
			x.F = map[string]string{}
		}
		for k, v := range x.F {
			if len(k) > 30 || len(v) > 8000 {
				return s, errors.New(tr("predugačko polje", "a field is too long"))
			}
			if (k == "slika") && v != "" && !gLocalPicture(v) {
				return s, errors.New(tr("fotografija mora biti iz foldera sajta", "the photo must be in the site folder"))
			}
			if k == "slike" {
				for _, l := range lines(v) {
					if !gLocalPicture(l) {
						return s, errors.New(tr("fotografija mora biti iz foldera sajta", "the photo must be in the site folder"))
					}
				}
			}
		}
	}
	for _, p := range []*string{&s.Instagram, &s.Facebook, &s.HoursNote} {
		if len(*p) > 300 {
			return s, errors.New(tr("predugačko polje", "a field is too long"))
		}
	}
	if len(s.Cyr) > 500 {
		return s, errors.New(tr("previše ručne ćirilice", "too much hand-written Cyrillic"))
	}
	for k, v := range s.Cyr {
		if len(k) > 8000 || len(v) > 8000 {
			return s, errors.New(tr("predugačko polje", "a field is too long"))
		}
		if strings.TrimSpace(v) == "" || v == toCyr(k) {
			delete(s.Cyr, k) // the same as the automatic one: not kept
		}
	}
	if len(s.HoursNoteEn) > 300 {
		return s, errors.New(tr("predugačko polje", "a field is too long"))
	}
	return s, nil
}

// gLocalPicture: a picture inside the site folder (slike/…), not an address elsewhere
func gLocalPicture(p string) bool {
	c := path.Clean(p)
	return c == p && validPath(c) && !strings.HasPrefix(c, "../") && photoExt[strings.ToLower(path.Ext(c))]
}

// apiGBuilderPreview: /graditelj/pregled/… the pages as they would be, from
// the saved description (with marks where content is missing); the owner's
// pictures from the builder's folder.
func (n *Node) apiGBuilderPreview(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/graditelj/pregled/")
	if rel == "" || strings.HasSuffix(rel, "/") {
		rel += "index.html"
	}
	// 0.35.0: the typefaces also for the panel (the list of styles shows them)
	if name, ok := strings.CutPrefix(rel, "slova/"); ok && !strings.Contains(name, "/") && strings.HasSuffix(name, ".woff2") {
		if b, err := gFontFS.ReadFile("graditelj/slova/" + name); err == nil {
			w.Header().Set("Content-Type", "font/woff2")
			w.Header().Set("Cache-Control", "max-age=86400")
			w.Write(b) // #nosec G705 -- slovo ugrađeno u Mobu (font/woff2), ne tekst od posetioca
			return
		}
		http.NotFound(w, r)
		return
	}
	s, ok := n.loadGSite()
	if !ok {
		http.NotFound(w, r)
		return
	}
	s = n.withBiz(s)
	if path.Ext(rel) == ".html" { // 0.32.0: the map picture already in the preview, once the place is chosen
		os.MkdirAll(n.gDir(), 0o700)
		n.ensureMapImage(s)
	}
	in := n.gInputFor(s, r.URL.Query().Get("kao") != "objava") // ?kao=objava: as visitors see it (no marks)
	files := renderGSite(s, in)
	w.Header().Set("Cache-Control", "no-store")
	if b, ok := files[rel]; ok {
		w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(rel)))
		if path.Ext(rel) == ".html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		w.Write(b) // #nosec G705 -- stranica koju je napravila Moba, sa tekstom koji je escape-ovan
		return
	}
	// a picture or the map from the builder's folder
	c := path.Clean(rel)
	if !validPath(c) || !(photoExt[strings.ToLower(path.Ext(c))]) {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(n.gDir(), filepath.FromSlash(c))) // #nosec G304 -- proverena putanja slike u folderu graditelja
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(c)))
	io.Copy(w, io.LimitReader(f, photoMax))
}
