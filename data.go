package main

import (
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Data collections ("baza"): the owner's computer is the only writer.
// Public data is published inside the signed site bundle as _data/<name>.json,
// so neighbours and the gateway can serve it while the owner is offline.
// Visitors never run queries: they can only add records to collections that
// allow it, through the same encrypted queue as forms.

const (
	modePublic    = "public"    // owner edits, everyone reads
	modePrivate   = "private"   // visitors add, only the owner reads (orders)
	modeModerated = "moderated" // visitors add, public after the owner approves (reviews)

	maxCollections   = 50
	maxRecords       = 10000
	maxFieldsPerItem = 50
	maxValueLen      = 10000
)

var collNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
var fieldNameRe = regexp.MustCompile(`^[\p{L}0-9][\p{L}0-9 _-]{0,39}$`)

type Collection struct {
	Name   string   `json:"name"`
	Mode   string   `json:"mode"`
	Fields []string `json:"fields"`
}

type Record struct {
	ID      string            `json:"id"`
	Created int64             `json:"created"`
	Updated int64             `json:"updated"`
	Data    map[string]string `json:"data"`
	Pending bool              `json:"pending,omitempty"` // moderated: waiting for approval
	New     bool              `json:"new,omitempty"`     // added by a visitor, not seen yet
}

type DataStore struct {
	dir   string
	mu    sync.Mutex
	colls []Collection
	recs  map[string][]Record
}

func openData(dataDir string) *DataStore {
	d := &DataStore{dir: filepath.Join(dataDir, "data"), recs: map[string][]Record{}}
	os.MkdirAll(d.dir, 0o700)
	loadJSON(filepath.Join(d.dir, "collections.json"), &d.colls) // a damaged file is kept and not written over (corrupt.go)
	for _, c := range d.colls {
		var rs []Record
		loadJSON(filepath.Join(d.dir, c.Name+".json"), &rs)
		d.recs[c.Name] = rs
	}
	return d
}

// writeJSONFile: a state file, written durably (synced to the disk before it
// replaces the old one; 0.23.0, revision 1. 12., 2.1).
func writeJSONFile(p string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	return syncWrite(p, b)
}

// errDataSave: the data could not be written (disk, permissions, a damaged
// file); nothing changed, and an item from a visitor is not confirmed to the
// gateway, which delivers it again (0.23.0, revision 1. 12., 2.1).
var errDataSave = errors.New(tr("podaci nisu sačuvani na disk", "the data was not saved to the disk"))

func saveErr(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %v", errDataSave, err)
}

// commitRecsLocked: the new list is written durably first and only then
// replaces the one in memory.
func (d *DataStore) commitRecsLocked(name string, next []Record) error {
	if err := writeJSONFile(filepath.Join(d.dir, name+".json"), next); err != nil {
		return saveErr(err)
	}
	d.recs[name] = next
	return nil
}

func (d *DataStore) commitCollsLocked(next []Collection) error {
	if err := writeJSONFile(filepath.Join(d.dir, "collections.json"), next); err != nil {
		return saveErr(err)
	}
	d.colls = next
	return nil
}

func cloneRecs(rs []Record) []Record { return append([]Record(nil), rs...) }

func (d *DataStore) findLocked(name string) int {
	for i, c := range d.colls {
		if c.Name == name {
			return i
		}
	}
	return -1
}

func cleanFields(in []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, f := range in {
		f = strings.TrimSpace(f)
		if f == "" || seen[strings.ToLower(f)] {
			continue
		}
		if !fieldNameRe.MatchString(f) {
			return nil, fmt.Errorf("polje „%s“: koristi slova, cifre, razmak, - i _ (do 40 znakova)", f)
		}
		seen[strings.ToLower(f)] = true
		out = append(out, f)
	}
	if len(out) > maxFieldsPerItem {
		return nil, errors.New("previše polja")
	}
	return out, nil
}

// SaveCollection creates a collection or changes its mode/fields.
func (d *DataStore) SaveCollection(c Collection) error {
	c.Name = strings.ToLower(strings.TrimSpace(c.Name))
	if !collNameRe.MatchString(c.Name) {
		return errors.New("ime kolekcije: mala slova, cifre, - i _ (npr. proizvodi)")
	}
	if c.Mode != modePublic && c.Mode != modePrivate && c.Mode != modeModerated {
		return errors.New("nepoznata vrsta kolekcije")
	}
	f, err := cleanFields(c.Fields)
	if err != nil {
		return err
	}
	c.Fields = f
	d.mu.Lock()
	defer d.mu.Unlock()
	next := append([]Collection(nil), d.colls...)
	if i := d.findLocked(c.Name); i >= 0 {
		next[i] = c
		return d.commitCollsLocked(next)
	}
	if len(d.colls) >= maxCollections {
		return errors.New("previše kolekcija")
	}
	// a new one: its (empty) records first, then the list of collections
	if err := d.commitRecsLocked(c.Name, nil); err != nil {
		return err
	}
	if err := d.commitCollsLocked(append(next, c)); err != nil {
		delete(d.recs, c.Name)
		os.Remove(filepath.Join(d.dir, c.Name+".json")) // #nosec G703 -- ime kolekcije je provereno sa collNameRe
		return err
	}
	return nil
}

func (d *DataStore) DeleteCollection(name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	i := d.findLocked(name)
	if i < 0 {
		return errors.New("nema te kolekcije")
	}
	next := append(append([]Collection(nil), d.colls[:i]...), d.colls[i+1:]...)
	if err := d.commitCollsLocked(next); err != nil {
		return err
	}
	delete(d.recs, name)
	os.Remove(filepath.Join(d.dir, name+".json")) // #nosec G703 -- ime kolekcije je provereno sa collNameRe
	return nil
}

func newRecordID() string {
	b := make([]byte, 5)
	rand.Read(b)
	return fmt.Sprintf("%x%s", time.Now().Unix(), hex.EncodeToString(b))
}

func cleanData(in map[string]string) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range in {
		k = strings.TrimSpace(k)
		if k == "" || strings.HasPrefix(k, "_") {
			continue
		}
		if !fieldNameRe.MatchString(k) {
			return nil, fmt.Errorf("neispravno ime polja „%s“", k)
		}
		if len(v) > maxValueLen {
			return nil, fmt.Errorf("polje „%s“ je predugačko", k)
		}
		out[k] = v
		if len(out) > maxFieldsPerItem {
			return nil, errors.New("previše polja")
		}
	}
	if len(out) == 0 {
		return nil, errors.New("stavka nema nijedno popunjeno polje")
	}
	return out, nil
}

// Upsert adds (id == "") or changes a record, as the owner.
func (d *DataStore) Upsert(name, id string, data map[string]string) (Record, error) {
	data, err := cleanData(data)
	if err != nil {
		return Record{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.findLocked(name) < 0 {
		return Record{}, errors.New("nema te kolekcije")
	}
	now := time.Now().Unix()
	rs := cloneRecs(d.recs[name])
	if id != "" {
		for i := range rs {
			if rs[i].ID == id {
				rs[i].Data, rs[i].Updated = data, now
				return rs[i], d.commitRecsLocked(name, rs)
			}
		}
		return Record{}, errors.New("stavka ne postoji")
	}
	if len(rs) >= maxRecords {
		return Record{}, errors.New("kolekcija je puna")
	}
	r := Record{ID: newRecordID(), Created: now, Updated: now, Data: data}
	return r, d.commitRecsLocked(name, append(rs, r))
}

// AddFromVisitor stores a record that arrived through the gateway queue.
// The record ID is the queue message ID, so a re-delivery is not stored twice.
func (d *DataStore) AddFromVisitor(name, msgID string, created int64, data map[string]string) (added bool, mode string, err error) {
	data, err = cleanData(data)
	if err != nil {
		return false, "", err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	i := d.findLocked(name)
	if i < 0 {
		return false, "", errors.New("nema te kolekcije")
	}
	mode = d.colls[i].Mode
	if mode == modePublic {
		return false, mode, errors.New("posetioci ne mogu da pišu u ovu kolekciju")
	}
	for _, r := range d.recs[name] {
		if r.ID == msgID {
			return false, mode, nil
		}
	}
	if len(d.recs[name]) >= maxRecords {
		return false, mode, errors.New("kolekcija je puna")
	}
	r := Record{ID: msgID, Created: created, Updated: created, Data: data, New: true, Pending: mode == modeModerated}
	if err := d.commitRecsLocked(name, append(cloneRecs(d.recs[name]), r)); err != nil {
		return false, mode, err // errDataSave: not confirmed, the gateway delivers it again
	}
	return true, mode, nil
}

// Act: delete / approve / seen_all.
func (d *DataStore) Act(name, action, id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.findLocked(name) < 0 {
		return errors.New("nema te kolekcije")
	}
	rs := cloneRecs(d.recs[name])
	switch action {
	case "seen_all":
		for i := range rs {
			rs[i].New = false
		}
	case "delete", "approve":
		found := false
		for i := range rs {
			if rs[i].ID != id {
				continue
			}
			found = true
			if action == "delete" {
				rs = append(rs[:i], rs[i+1:]...)
			} else {
				rs[i].Pending, rs[i].New = false, false
			}
			break
		}
		if !found {
			return errors.New("stavka ne postoji")
		}
	default:
		return errors.New("nepoznata akcija")
	}
	return d.commitRecsLocked(name, rs)
}

type CollectionInfo struct {
	Collection
	Count   int `json:"count"`
	Pending int `json:"pending"`
	New     int `json:"new"`
}

func (d *DataStore) Collections() []CollectionInfo {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []CollectionInfo{}
	for _, c := range d.colls {
		ci := CollectionInfo{Collection: c, Count: len(d.recs[c.Name])}
		for _, r := range d.recs[c.Name] {
			if r.Pending {
				ci.Pending++
			}
			if r.New {
				ci.New++
			}
		}
		out = append(out, ci)
	}
	return out
}

func (d *DataStore) Records(name string) ([]Record, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.findLocked(name) < 0 {
		return nil, false
	}
	rs := append([]Record{}, d.recs[name]...)
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].Created > rs[j].Created })
	return rs, true
}

// PublicFiles is the snapshot that goes into the signed bundle:
// _data/<name>.json = [ {"id":…, "created":…, <fields>…}, … ] (oldest first).
func (d *DataStore) PublicFiles() map[string][]byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := map[string][]byte{}
	for _, c := range d.colls {
		if c.Mode == modePrivate {
			continue
		}
		items := []map[string]any{}
		rs := append([]Record{}, d.recs[c.Name]...)
		sort.SliceStable(rs, func(i, j int) bool { return rs[i].Created < rs[j].Created })
		for _, r := range rs {
			if r.Pending {
				continue
			}
			it := map[string]any{"id": r.ID, "created": r.Created}
			for k, v := range r.Data {
				if k != "id" && k != "created" {
					it[k] = v
				}
			}
			items = append(items, it)
		}
		b, _ := json.Marshal(items)
		out["_data/"+c.Name+".json"] = b
	}
	return out
}

// SubmitModes tells the gateway (via the signed manifest) where visitors may write.
func (d *DataStore) SubmitModes() map[string]string {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := map[string]string{}
	for _, c := range d.colls {
		if c.Mode != modePublic {
			out[c.Name] = c.Mode
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ---------- republish after data changes (debounced) ----------

func (n *Node) dataChanged() {
	n.mu.Lock()
	if n.republishTimer != nil {
		n.republishTimer.Stop()
	}
	n.republishTimer = time.AfterFunc(1500*time.Millisecond, func() {
		defer guard("objava podataka")
		n.mu.Lock()
		off := n.settings.Unpublished
		n.mu.Unlock()
		if off {
			n.logf("podaci su sačuvani; sajt je uklonjen sa mreže, pa će se videti kad ga ponovo objaviš")
			return
		}
		dir, isFolder := n.sourceDir()
		if dir == "" {
			n.logf("podaci su sačuvani, ali sajt još nije objavljen: objavi sajt da bi se videli")
			return
		}
		if _, err := n.publish(dir, isFolder); err != nil {
			n.logf("podaci nisu objavljeni: %v", err)
		}
	})
	n.mu.Unlock()
}

// ---------- panel API ----------

func (n *Node) apiData(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/data")
	rest = strings.TrimPrefix(rest, "/")
	if rest == "" {
		n.apiCollections(w, r)
		return
	}
	if name, ok := strings.CutSuffix(rest, ".csv"); ok && r.Method == http.MethodGet {
		n.apiDataCSV(w, r, name)
		return
	}
	name := rest
	switch r.Method {
	case http.MethodGet:
		rs, ok := n.data.Records(name)
		if !ok {
			http.Error(w, "nema te kolekcije", http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]any{"records": rs})
	case http.MethodPost:
		var req struct {
			Action string            `json:"action"`
			ID     string            `json:"id"`
			Data   map[string]string `json:"data"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		var err error
		republish := true
		switch req.Action {
		case "save":
			_, err = n.data.Upsert(name, req.ID, req.Data)
		case "seen_all":
			err = n.data.Act(name, req.Action, "")
			republish = false
		default:
			err = n.data.Act(name, req.Action, req.ID)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if republish {
			n.dataChanged()
		}
		writeJSON(w, map[string]any{"ok": true})
	default:
		http.Error(w, "GET ili POST", http.StatusMethodNotAllowed)
	}
}

func (n *Node) apiCollections(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, map[string]any{"collections": n.data.Collections()})
	case http.MethodPost:
		var req struct {
			Action string `json:"action"`
			Collection
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		var err error
		if req.Action == "delete" {
			err = n.data.DeleteCollection(req.Name)
		} else {
			err = n.data.SaveCollection(req.Collection)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		n.dataChanged()
		writeJSON(w, map[string]any{"ok": true})
	default:
		http.Error(w, "GET ili POST", http.StatusMethodNotAllowed)
	}
}

func (n *Node) apiDataCSV(w http.ResponseWriter, r *http.Request, name string) {
	rs, ok := n.data.Records(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	keySet := map[string]bool{}
	var keys []string
	for _, c := range n.data.Collections() {
		if c.Name == name {
			for _, f := range c.Fields {
				keySet[f] = true
				keys = append(keys, f)
			}
		}
	}
	var extra []string
	for _, rec := range rs {
		for k := range rec.Data {
			if !keySet[k] {
				keySet[k] = true
				extra = append(extra, k)
			}
		}
	}
	sort.Strings(extra)
	keys = append(keys, extra...)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="moba-%s-%s.csv"`, name, time.Now().Format("2006-01-02")))
	w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	cw.Write(append([]string{"Dodato", "Status"}, keys...))
	for _, rec := range rs {
		st := ""
		if rec.Pending {
			st = "čeka odobrenje"
		}
		row := []string{time.Unix(rec.Created, 0).Format("02.01.2006 15:04"), st}
		for _, k := range keys {
			row = append(row, csvSafe(rec.Data[k]))
		}
		cw.Write(row)
	}
	cw.Flush()
}

// ---------- site scan + form links ----------

func (n *Node) formLinks() map[string]string {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := map[string]string{}
	for k, v := range n.settings.FormLinks {
		out[k] = v
	}
	return out
}

func (n *Node) formTransform() func(string, []byte) []byte {
	links := n.formLinks()
	if len(links) == 0 {
		return nil
	}
	return func(rel string, b []byte) []byte {
		if ext := strings.ToLower(path.Ext(rel)); ext != ".html" && ext != ".htm" {
			return b
		}
		return rewriteForms(rel, b, links)
	}
}

var targetRe = regexp.MustCompile(`^_(forms|data)/([a-z0-9][a-z0-9_-]{0,39})$`)

func (n *Node) apiScan(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	dir := n.settings.SiteDir
	n.mu.Unlock()
	writeJSON(w, ScanSite(dir, n.formLinks()))
}

// apiFormLink connects an existing form to Moba (or disconnects it).
// For "_data/x" the collection is created (private) or gets the missing fields.
func (n *Node) apiFormLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Key    string   `json:"key"`
		Target string   `json:"target"`
		Fields []string `json:"fields"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if req.Key == "" || len(req.Key) > 300 {
		http.Error(w, "nepoznata forma", http.StatusBadRequest)
		return
	}
	if req.Target != "" {
		m := targetRe.FindStringSubmatch(req.Target)
		if m == nil {
			http.Error(w, "ime: mala slova, cifre, - i _ (npr. kontakt)", http.StatusBadRequest)
			return
		}
		if m[1] == "data" {
			if err := n.data.EnsureCollection(m[2], modePrivate, req.Fields); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
	}
	n.mu.Lock()
	if n.settings.FormLinks == nil {
		n.settings.FormLinks = map[string]string{}
	}
	if req.Target == "" {
		delete(n.settings.FormLinks, req.Key)
	} else {
		n.settings.FormLinks[req.Key] = req.Target
	}
	n.saveSettings()
	n.mu.Unlock()
	n.dataChanged()
	writeJSON(w, map[string]any{"ok": true})
}

// EnsureCollection creates a collection, or adds missing fields to an existing one
// (keeping its mode).
func (d *DataStore) EnsureCollection(name, mode string, fields []string) error {
	d.mu.Lock()
	i := d.findLocked(name)
	if i < 0 {
		d.mu.Unlock()
		return d.SaveCollection(Collection{Name: name, Mode: mode, Fields: fields})
	}
	c := d.colls[i]
	d.mu.Unlock()
	c.Fields = append(append([]string{}, c.Fields...), fields...)
	return d.SaveCollection(c)
}
