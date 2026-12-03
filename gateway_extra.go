package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// ======================= blocklist =======================
// <data>/blocklist.txt: one site ID or name per line, "#" for comments.
// Reloaded automatically; no restart needed.

type Blocklist struct {
	path  string
	mu    sync.RWMutex
	set   map[string]bool
	mtime time.Time
}

func newBlocklist(dataDir string) *Blocklist {
	b := &Blocklist{path: filepath.Join(dataDir, "blocklist.txt"), set: map[string]bool{}}
	if _, err := os.Stat(b.path); os.IsNotExist(err) {
		os.WriteFile(b.path, []byte("# Jedan ID sajta ili ime po liniji. Kapija ovo učitava sama, bez restarta.\n"), 0o600)
	}
	b.reload()
	go func() {
		for range time.Tick(15 * time.Second) {
			b.reload()
		}
	}()
	return b
}

func (b *Blocklist) reload() {
	fi, err := os.Stat(b.path)
	if err != nil {
		return
	}
	b.mu.RLock()
	same := fi.ModTime().Equal(b.mtime)
	b.mu.RUnlock()
	if same {
		return
	}
	f, err := os.Open(b.path)
	if err != nil {
		return
	}
	defer f.Close()
	set := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.ToLower(strings.TrimSpace(sc.Text()))
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line != "" {
			set[line] = true
		}
	}
	b.mu.Lock()
	b.set, b.mtime = set, fi.ModTime()
	b.mu.Unlock()
	log.Printf("blocklist: %d stavki", len(set))
}

// List returns the blocked site IDs (names are resolved by the caller).
func (b *Blocklist) List() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := []string{}
	for k := range b.set {
		if siteIDRe.MatchString(k) {
			out = append(out, k)
		}
	}
	return out
}

func (b *Blocklist) Has(key string) bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.set[strings.ToLower(key)]
}

func (g *Gateway) blocked(site string) bool {
	if g.block.Has(site) {
		return true
	}
	if x, ok := g.accounts.Get(site); ok && x.Status == accBlocked {
		return true
	}
	if n := g.names.NameOf(site); n != "" && g.block.Has(n) {
		return true
	}
	return false
}

func writeGone(w http.ResponseWriter) {
	noticePage(w, http.StatusGone, "Sajt je uklonjen", "Ovaj sajt je uklonjen sa ove kapije.",
		"This site has been removed", "This site has been removed from this gateway.")
}

// ======================= client IP + rate limit =======================

func (g *Gateway) clientIP(r *http.Request) string {
	if g.trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			ip := strings.TrimSpace(strings.Split(xff, ",")[0])
			if v := visitorBehindCloudflare(r, ip); v != "" {
				return v
			}
			return ip
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

type rateLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	limit  int
	window time.Duration
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	rl := &rateLimiter{hits: map[string][]time.Time{}, limit: limit, window: window}
	go func() {
		for range time.Tick(time.Minute) {
			rl.mu.Lock()
			now := time.Now()
			for k, v := range rl.hits {
				if len(v) == 0 || now.Sub(v[len(v)-1]) > rl.window {
					delete(rl.hits, k)
				}
			}
			rl.mu.Unlock()
		}
	}()
	return rl
}

func (rl *rateLimiter) Allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	v := rl.hits[key]
	i := 0
	for i < len(v) && now.Sub(v[i]) > rl.window {
		i++
	}
	v = v[i:]
	if len(v) >= rl.limit {
		rl.hits[key] = v
		return false
	}
	rl.hits[key] = append(v, now)
	return true
}

// ======================= forms =======================
// A site's form posts to "_forms/<name>" (relative) or "/_forms/<name>".
// The gateway never forwards the POST to anyone: it seals it for the owner,
// queues it on disk, and pushes it through the tunnel when the owner is online.

var formNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)
var msgIDRe = regexp.MustCompile(`^[0-9]{19}-[0-9a-f]{12}$`)

const (
	maxQueuedPerSite = 1000
	maxFormBytes     = 64 << 10
	maxFormFields    = 50
)

// siteFromReferer finds the site for a root-level "/_forms/x" in path mode.
func (g *Gateway) siteFromReferer(r *http.Request) string {
	ref, err := url.Parse(r.Referer())
	if err != nil {
		return ""
	}
	if rest, ok := strings.CutPrefix(ref.Path, "/s/"); ok {
		label, _, _ := strings.Cut(rest, "/")
		return g.resolve(label)
	}
	return ""
}

func formPage(w http.ResponseWriter, code int, title, msg, back string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	link := ""
	if back != "" {
		link = `<p><a href="` + html.EscapeString(back) + `" style="color:#d9582b">← Nazad na sajt</a></p>`
	}
	fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title><body style="font-family:system-ui;max-width:560px;margin:80px auto;padding:0 16px;color:#333"><h1>%s</h1><p>%s</p>%s`,
		html.EscapeString(title), html.EscapeString(title), html.EscapeString(msg), link)
}

func (g *Gateway) handleForm(w http.ResponseWriter, r *http.Request, site, form string) {
	g.handleSubmit(w, r, site, form, false)
}

// handleData: GET is a normal file from the signed bundle (_data/<name>.json);
// POST adds a visitor record to a collection that allows it.
func (g *Gateway) handleData(w http.ResponseWriter, r *http.Request, site, name string) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		g.serveSite(w, r, site, "/_data/"+name)
		return
	}
	g.handleSubmit(w, r, site, strings.TrimSuffix(name, ".json"), true)
}

func wantsJSON(r *http.Request) bool {
	ct := r.Header.Get("Content-Type")
	return strings.HasPrefix(ct, "application/json") || strings.Contains(r.Header.Get("Accept"), "application/json")
}

func (g *Gateway) handleSubmit(w http.ResponseWriter, r *http.Request, site, form string, collection bool) {
	base := strings.TrimSuffix(g.siteURL(site), "/")
	asJSON := wantsJSON(r)
	fail := func(code int, title, msg, back string) {
		if asJSON {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": msg})
			return
		}
		formPage(w, code, title, msg, back)
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		fail(http.StatusMethodNotAllowed, "Samo slanje forme", "Ova adresa prima samo poslate forme.", base+"/")
		return
	}
	if g.blocked(site) {
		writeGone(w)
		return
	}
	if g.offline(site) {
		writeSuspended(w)
		return
	}
	if !formNameRe.MatchString(form) {
		fail(http.StatusBadRequest, "Neispravna forma", "Ime forme sme da sadrži samo slova, cifre, - i _.", base+"/")
		return
	}
	st := g.store.Get(site)
	if st == nil || st.Manifest.Inbox == "" {
		fail(http.StatusServiceUnavailable, "Forma trenutno ne radi", "Vlasnik sajta treba ponovo da objavi sajt da bi forme radile.", base+"/")
		return
	}
	if collection && st.Manifest.Submit[form] == "" {
		fail(http.StatusNotFound, "Ne postoji", "U ovu kolekciju posetioci ne mogu da upisuju.", base+"/")
		return
	}
	if !g.formLimit.Allow(g.clientIP(r) + "|" + site) {
		w.Header().Set("Retry-After", "600")
		fail(http.StatusTooManyRequests, "Previše slanja", "Poslao si previše poruka u kratkom roku. Pokušaj ponovo za nekoliko minuta.", base+"/")
		return
	}
	if !g.bookings.allowDaily(site, g.clientIP(r)) {
		w.Header().Set("Retry-After", "3600")
		fail(http.StatusTooManyRequests, "Previše slanja", "Danas je sa ove adrese poslato previše poruka ovom sajtu. Pokušaj ponovo sutra.", base+"/")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	values := url.Values{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var obj map[string]any
		if err := json.NewDecoder(r.Body).Decode(&obj); err != nil {
			fail(http.StatusBadRequest, "Neispravno", "Telo zahteva mora biti JSON objekat.", base+"/")
			return
		}
		for k, v := range obj {
			switch x := v.(type) {
			case string:
				values.Set(k, x)
			case float64, bool:
				values.Set(k, fmt.Sprint(x))
			}
		}
	} else {
		if err := r.ParseMultipartForm(maxFormBytes); err != nil && err != http.ErrNotMultipart {
			fail(http.StatusBadRequest, "Forma nije poslata", "Poruka je prevelika ili neispravna.", base+"/")
			return
		}
		values = r.PostForm
	}
	next := values.Get("_next")
	back := base + "/"
	if ref, err := url.Parse(r.Referer()); err == nil && strings.HasPrefix(r.Referer(), base+"/") && ref.Host != "" {
		back = r.Referer()
	}
	done := func() {
		if asJSON {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": "primljeno"})
			return
		}
		g.formDone(w, r, base, next, back)
	}
	// Honeypot: real people never fill a hidden "_gotcha" field.
	if values.Get("_gotcha") != "" {
		done()
		return
	}
	fields := map[string][]string{}
	for k, v := range values {
		if strings.HasPrefix(k, "_") || len(fields) >= maxFormFields {
			continue
		}
		fields[k] = v
	}
	// 0.30.0: sealed in the visitor's browser (_forma.js); the gateway does not see the fields
	var sealed []byte
	var phoneBoxes map[string]string
	if sv := values.Get("_moba_sealed"); sv != "" && !collection {
		var ok bool
		if sealed, phoneBoxes, ok = sealedFrom(sv, values.Get("_moba_phones")); !ok || len(fields) > 0 {
			fail(http.StatusBadRequest, "Neispravna poruka", "Šifrovana poruka nije ispravna. Osveži stranicu i pošalji ponovo.", back)
			return
		}
	} else if len(fields) == 0 {
		fail(http.StatusBadRequest, "Prazna forma", "Forma nema nijedno popunjeno polje.", back)
		return
	}
	page := ""
	if ref, err := url.Parse(r.Referer()); err == nil {
		page = ref.Path
	}
	id := newMsgID()
	sub := Submission{ID: id, Site: site, Form: form, Page: page, Time: time.Now().Unix(), Fields: fields, Sealed: sealed}
	if collection {
		sub.Collection = form
	}
	code := ""
	if !collection && g.bookings.tracked(site, form) {
		var h string
		var err error
		if code, h, err = g.bookings.newOrder(site, form); err != nil {
			fail(http.StatusServiceUnavailable, "Porudžbina nije sačuvana", "Kapija trenutno ne može da sačuva porudžbinu. Ništa nije poslato; pokušaj ponovo za nekoliko minuta.", back)
			return
		}
		sub.Order = &OrderRef{Code: h, Key: code}
	}
	plain, _ := json.Marshal(sub)
	blob, err := sealForInbox(st.Manifest.Inbox, plain)
	if err != nil {
		fail(http.StatusInternalServerError, "Greška", "Poruka nije mogla da se sačuva.", back)
		return
	}
	if err := g.enqueue(site, id, blob); err != nil {
		if sub.Order != nil {
			g.bookings.dropOrder(site, sub.Order.Code)
		}
		fail(http.StatusServiceUnavailable, "Sanduče je puno", "Vlasnik sajta trenutno ne prima nove poruke. Pokušaj kasnije.", back)
		return
	}
	go g.deliver(site)
	if sealed != nil {
		go g.notifyPhonesSealed(sub, phoneBoxes)
	} else {
		go g.notifyPhones(sub)
	}
	if code != "" {
		if asJSON {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": "primljeno", "code": code, "check": base + "/_status?k=" + url.QueryEscape(code)})
			return
		}
		g.orderDone(w, r, base, next, back, code)
		return
	}
	done()
}

func (g *Gateway) formDone(w http.ResponseWriter, r *http.Request, base, next, back string) {
	// _next must be a path inside the site, e.g. "/hvala.html".
	if localPath(next) {
		http.Redirect(w, r, base+next, http.StatusSeeOther) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
		return
	}
	formPage(w, http.StatusOK, "Hvala!", "Poruka je poslata.", back)
}

func newMsgID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return fmt.Sprintf("%019d-%s", time.Now().UnixNano(), hex.EncodeToString(b))
}

func (g *Gateway) inboxDir(site string) string { return filepath.Join(g.dataDir, "inbox", site) }

func (g *Gateway) enqueue(site, id string, blob []byte) error {
	dir := g.inboxDir(site)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if es, _ := os.ReadDir(dir); len(es) >= maxQueuedPerSite {
		return fmt.Errorf("red je pun")
	}
	// durable and whole: a message the visitor was told is sent survives a crash,
	// and a crash half-way never leaves a broken .msg (only a .msg.tmp, removed at start)
	return writeDurable(filepath.Join(dir, id+".msg"), blob)
}

// cleanInterruptedWrites removes what writes cut off by a crash left behind
// (.tmp files next to messages and bookings); the old complete files stay.
func cleanInterruptedWrites(dataDir string) int {
	n := 0
	for _, pat := range []string{filepath.Join(dataDir, "inbox", "*", "*.tmp"), filepath.Join(dataDir, "bookings", "*.tmp")} {
		ms, _ := filepath.Glob(pat)
		for _, m := range ms {
			if os.Remove(m) == nil {
				n++
			}
		}
	}
	return n
}

// deliver pushes every queued message to the owner, if connected. Messages stay
// on disk until the owner acknowledges them, so nothing is lost on disconnect.
func (g *Gateway) deliver(site string) { g.deliverOlder(site, 0) }

// deliverOlder sends the queued messages that have waited at least minAge.
// Redelivery (0.23.0) passes a minute, so a message that is still on its way
// to Moba (sent, not yet confirmed) is not sent a second time.
func (g *Gateway) deliverOlder(site string, minAge time.Duration) {
	defer guard("isporuka poruka")
	g.mu.RLock()
	s := g.owners[site]
	g.mu.RUnlock()
	if s == nil {
		return
	}
	es, _ := os.ReadDir(g.inboxDir(site))
	names := make([]string, 0, len(es))
	for _, e := range es {
		if !strings.HasSuffix(e.Name(), ".msg") {
			continue
		}
		if minAge > 0 {
			if fi, err := e.Info(); err != nil || time.Since(fi.ModTime()) < minAge {
				continue
			}
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, n := range names {
		blob, err := os.ReadFile(filepath.Join(g.inboxDir(site), n))
		if err != nil {
			continue
		}
		b, _ := json.Marshal(InboxFrame{ID: strings.TrimSuffix(n, ".msg"), Blob: blob})
		if s.fc.write(fInbox, 0, b) != nil {
			return
		}
	}
}

func (g *Gateway) ack(s *session, id string) {
	id = strings.TrimSpace(id)
	if !msgIDRe.MatchString(id) {
		return
	}
	os.Remove(filepath.Join(g.inboxDir(s.site), id+".msg"))
}

func (g *Gateway) queuedCount(site string) int {
	es, _ := os.ReadDir(g.inboxDir(site))
	return len(es)
}

// localPath: a path inside the same site ("/hvala.html"), safe as a redirect
// target. Not: another site ("//x", "/\\x", "https://x"), and no control
// characters: browsers drop tabs and line breaks from an address, so
// "/<tab>/x" would become "//x".
func localPath(p string) bool {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.Contains(p, "\\") {
		return false
	}
	for _, c := range p {
		if c < 0x20 || c == 0x7f {
			return false
		}
	}
	u, err := url.Parse(p)
	return err == nil && u.Scheme == "" && u.Host == "" && !strings.HasPrefix(u.Path, "//")
}
