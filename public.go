package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Things the public website of the gateway uses: the counters shown on the
// home page, the contact form, and the page for an address nobody has taken.

// ---------- counters ----------

type Totals struct {
	mu    sync.Mutex
	path  string
	Views int64             `json:"views"` // pages shown, ever
	Nodes map[string]int64  `json:"nodes"` // every site that connected (0.40.0: and still exists) → first seen
	City  map[string]string `json:"city"`  // computer → city chosen by its owner (for the map)
	// 0.40.0: site → the Moba installation it runs in (sent by Moba 0.40.0+): the
	// sites of one computer count as one computer
	Inst  map[string]string `json:"inst,omitempty"`
	dirty bool
}

func openTotals(dataDir string, st *Stats) *Totals {
	t := &Totals{path: filepath.Join(dataDir, "totals.json"), Nodes: map[string]int64{}}
	if b, err := os.ReadFile(t.path); err == nil {
		json.Unmarshal(b, t)
	} else {
		// first start with counters: begin from what the daily statistics hold
		days, _ := st.Series(90)
		for _, d := range days {
			t.Views += int64(d.N)
		}
		t.dirty = true
	}
	if t.Nodes == nil {
		t.Nodes = map[string]int64{}
	}
	if t.Inst == nil {
		t.Inst = map[string]string{}
	}
	if t.City == nil {
		t.City = map[string]string{}
	}
	go func() {
		for range time.Tick(time.Minute) {
			t.save()
		}
	}()
	return t
}

func (t *Totals) save() {
	t.mu.Lock()
	if !t.dirty {
		t.mu.Unlock()
		return
	}
	b, _ := json.Marshal(t)
	t.dirty = false
	t.mu.Unlock()
	tmp := t.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, t.path)
	}
}

func (t *Totals) View() {
	t.mu.Lock()
	t.Views++
	t.dirty = true
	t.mu.Unlock()
}

func (t *Totals) Seen(site, install string) {
	t.mu.Lock()
	if t.Nodes[site] == 0 {
		t.Nodes[site] = time.Now().Unix()
		t.dirty = true
	}
	if install != "" && t.Inst[site] != install {
		t.Inst[site] = install
		t.dirty = true
	}
	t.mu.Unlock()
}

// Forget (0.40.0): a site deleted from the gateway is no longer counted
func (t *Totals) Forget(site string) {
	t.mu.Lock()
	if _, ok := t.Nodes[site]; ok {
		delete(t.Nodes, site)
		delete(t.Inst, site)
		delete(t.City, site)
		t.dirty = true
	}
	t.mu.Unlock()
}

// Prune (0.40.0): sites that never published (no account) and were first seen
// long ago; one that is still in use is counted again at its next connection
func (t *Totals) Prune(keep func(site string) bool, older time.Duration) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	n, limit := 0, time.Now().Add(-older).Unix()
	for site, first := range t.Nodes {
		if first <= limit && !keep(site) {
			delete(t.Nodes, site)
			delete(t.Inst, site)
			delete(t.City, site)
			n++
		}
	}
	if n > 0 {
		t.dirty = true
	}
	return n
}

// computersLocked: the sites, with the sites of one installation counted once
func (t *Totals) computersLocked() int {
	seen := map[string]bool{}
	for site := range t.Nodes {
		k := "s:" + site
		if in := t.Inst[site]; in != "" {
			k = "i:" + in
		}
		seen[k] = true
	}
	return len(seen)
}

// SetCity records the city a computer's owner chose ("" = do not show).
// CityName: the city a node chose to show on the map ("" if none).
func (t *Totals) CityName(site string) string {
	t.mu.Lock()
	id := t.City[site]
	t.mu.Unlock()
	return cityByID[id].Name
}

func (t *Totals) SetCity(site, city string) {
	if _, ok := cityByID[city]; !ok {
		city = ""
	}
	t.mu.Lock()
	if t.City[site] != city {
		if city == "" {
			delete(t.City, site)
		} else {
			t.City[site] = city
		}
		t.dirty = true
	}
	t.mu.Unlock()
}

func (t *Totals) Cities() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]string, 0, len(t.City))
	for _, c := range t.City {
		out = append(out, c)
	}
	return out
}

// Get: pages shown, the sites there are, and the computers they run on (0.40.0)
func (t *Totals) Get() (views int64, sites, computers int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.Views, len(t.Nodes), t.computersLocked()
}

func (g *Gateway) handlePublic(w http.ResponseWriter) {
	views, _, nodes := g.totals.Get() // nodes: computers (0.40.0)
	sites := 0
	for _, m := range g.store.List() {
		if !g.offline(m.Manifest.Site) && !g.blocked(m.Manifest.Site) {
			sites++
		}
	}
	g.mu.RLock()
	online := g.onlineComputersLocked()
	g.mu.RUnlock()
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, map[string]any{"sites": sites, "nodes": nodes, "online": online, "views": views})
}

// ---------- contact form of the website ----------

type Contact struct {
	ID      string `json:"id"`
	Time    int64  `json:"time"`
	Kind    string `json:"kind"` // access / question
	Name    string `json:"name"`
	Contact string `json:"contact"`
	Message string `json:"message"`
	Lang    string `json:"lang,omitempty"`
	IP      string `json:"ip,omitempty"`
	Read    bool   `json:"read"`
}

type Contacts struct {
	mu   sync.Mutex
	path string
	list []Contact // newest first
}

func openContacts(dataDir string) *Contacts {
	c := &Contacts{path: filepath.Join(dataDir, "contacts.json")}
	if b, err := os.ReadFile(c.path); err == nil {
		json.Unmarshal(b, &c.list)
	}
	return c
}

func (c *Contacts) Add(x Contact) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.list = append([]Contact{x}, c.list...)
	if len(c.list) > 1000 {
		c.list = c.list[:1000]
	}
	return writeJSONFile(c.path, c.list)
}

func (c *Contacts) List() []Contact {
	c.mu.Lock()
	defer c.mu.Unlock()
	// messages from the website are kept for at most 12 months
	if n := len(c.list); n > 0 && c.list[n-1].Time < time.Now().AddDate(-1, 0, 0).Unix() {
		cut := time.Now().AddDate(-1, 0, 0).Unix()
		keep := c.list[:0]
		for _, x := range c.list {
			if x.Time >= cut {
				keep = append(keep, x)
			}
		}
		c.list = keep
		writeJSONFile(c.path, c.list)
	}
	return append([]Contact{}, c.list...)
}

func (c *Contacts) Update(id, action string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.list {
		if c.list[i].ID != id {
			continue
		}
		switch action {
		case "read":
			c.list[i].Read = true
		case "unread":
			c.list[i].Read = false
		case "delete":
			c.list = append(c.list[:i], c.list[i+1:]...)
		default:
			return fmt.Errorf("nepoznata radnja")
		}
		return writeJSONFile(c.path, c.list)
	}
	return fmt.Errorf("poruka nije nađena")
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func (g *Gateway) handleContact(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind, Name, Contact, Message, Lang string
		Gotcha                             string `json:"_gotcha"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if req.Gotcha != "" { // a robot filled the hidden field: pretend it worked
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	x := Contact{Time: time.Now().Unix(), Kind: "question", Name: clip(req.Name, 100), Contact: clip(req.Contact, 200),
		Message: clip(req.Message, 3000), IP: g.clientIP(r)}
	if req.Kind == "access" || req.Kind == "abuse" {
		x.Kind = req.Kind
	}
	if req.Lang == "en" {
		x.Lang = "en"
	}
	if x.Contact == "" || (x.Message == "" && x.Kind != "access") {
		http.Error(w, "nedostaje kontakt ili poruka", http.StatusBadRequest)
		return
	}
	if !g.contactLimit.Allow(x.IP) {
		http.Error(w, "previše poruka sa ove adrese, pokušaj kasnije", http.StatusTooManyRequests)
		return
	}
	b := make([]byte, 8)
	rand.Read(b)
	x.ID = hex.EncodeToString(b)
	if err := g.contacts.Add(x); err != nil {
		http.Error(w, "poruka nije sačuvana", http.StatusInternalServerError)
		return
	}
	g.contactMail(x)
	writeJSON(w, map[string]any{"ok": true})
}

func (g *Gateway) adminContact(w http.ResponseWriter, r *http.Request) {
	var req struct{ ID, Action string }
	if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if err := g.contacts.Update(req.ID, req.Action); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Action == "delete" {
		g.sec.audit(g.clientIP(r), "poruka sa sajta obrisana", "")
	}
	writeJSON(w, map[string]any{"ok": true})
}

// ---------- an address nobody has taken ----------

func (g *Gateway) writeNoSuchSite(w http.ResponseWriter, label string) {
	home := g.getBase()
	addr := label
	if g.domain != "" {
		addr = label + "." + g.domain
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.WriteHeader(http.StatusNotFound)
	fmt.Fprintf(w, `<!doctype html><html lang="sr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Ova adresa je slobodna</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f4f5fb;color:#17162e;font:17px/1.55 system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:560px;margin:24px;padding:38px 34px;background:#fff;border:1px solid #e4e6f1;border-radius:20px;text-align:center}
.a{display:inline-block;font:600 15px ui-monospace,Consolas,monospace;background:#e8f0fd;color:#1f6fe5;border-radius:99px;padding:5px 14px;margin-bottom:18px;overflow-wrap:anywhere}
h1{font-size:28px;line-height:1.2;margin:0 0 10px}p{color:#4b4a66;margin:0 0 24px}
.b{display:inline-block;background:#1f6fe5;color:#fff;text-decoration:none;font-weight:650;padding:13px 22px;border-radius:12px}
small{display:block;margin-top:22px;color:#7b7a94}small a{color:inherit}</style></head><body><main>
<div class="a">%s</div>
<h1>Na ovoj adresi još nema sajta</h1>
<p>Stranica koju tražiš ne postoji. Adresa je slobodna i može da bude tvoja.</p>
<a class="b" href="%s/pristup.html">Postavi svoj veb-sajt na ovu adresu već danas!</a>
<small>This page does not exist. <a href="%s/en/access.html">Put your own website at this address today.</a></small>
</main></body></html>`, html.EscapeString(addr), home, home)
}

// noticePage: a short page for visitors, in Serbian and English.
func noticePage(w http.ResponseWriter, status int, titleSR, textSR, titleEN, textEN string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!doctype html><html lang="sr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f4f7fc;color:#141d38;font:17px/1.55 system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:560px;margin:24px;padding:36px 32px;background:#fff;border:1px solid #dfe5f1;border-radius:20px}h1{font-size:26px;line-height:1.2;margin:0 0 10px}p{color:#46526f;margin:0}
.en{margin-top:22px;padding-top:18px;border-top:1px solid #dfe5f1}.en h2{font-size:17px;margin:0 0 4px}.en p{font-size:15px}</style></head><body><main>
<h1>%s</h1><p>%s</p><div class="en" lang="en"><h2>%s</h2><p>%s</p></div></main></body></html>`,
		html.EscapeString(titleSR), html.EscapeString(titleSR), html.EscapeString(textSR), html.EscapeString(titleEN), html.EscapeString(textEN))
}
