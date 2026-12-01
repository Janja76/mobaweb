package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the owner's time zone works on any server
)

// Bookings without double booking ("Rezervacije termina").
//
// The owner sets the hours in Moba (signed request). The gateway keeps only
// which slots are taken and a hash of each booking's code: never who booked.
// A visitor's name and contact are sealed for the owner's inbox right away,
// exactly like a form message, and wait encrypted until Moba picks them up.
// Because the gateway decides whether a slot is free, two visitors can never
// get the same slot, also while the owner's computer is off.

type BookingCal struct {
	Name      string      `json:"name"`
	Title     string      `json:"title,omitempty"`
	TZ        string      `json:"tz"`               // IANA zone, e.g. Europe/Belgrade
	Hours     [7][][2]int `json:"hours"`            // per weekday (0 = Sunday): [from, to] in minutes after midnight
	SlotMin   int         `json:"slot_min"`         // length of one slot
	Capacity  int         `json:"capacity"`         // bookings per slot
	DaysAhead int         `json:"days_ahead"`       // how far ahead visitors may book
	NoticeMin int         `json:"notice_min"`       // how soon (at least) before the slot
	Closed    []string    `json:"closed,omitempty"` // YYYY-MM-DD days off
	// only in Moba: send the visitor a confirmation email (through the owner's mail account)
	ConfirmMail bool `json:"confirm_mail,omitempty"`
	RemindMail  bool `json:"remind_mail,omitempty"` // and a reminder the day before
}

var bookNameRe = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

func (c *BookingCal) validate() error {
	if !bookNameRe.MatchString(c.Name) {
		return errors.New("ime kalendara: mala slova, cifre i crtica (npr. termini)")
	}
	if _, err := time.LoadLocation(c.TZ); err != nil || c.TZ == "" {
		return errors.New("nepoznata vremenska zona")
	}
	if c.SlotMin < 5 || c.SlotMin > 8*60 {
		return errors.New("trajanje termina mora biti od 5 minuta do 8 sati")
	}
	if c.Capacity < 1 || c.Capacity > 100 {
		return errors.New("broj mesta u terminu mora biti od 1 do 100")
	}
	if c.DaysAhead < 1 || c.DaysAhead > 365 {
		return errors.New("rezervacije unapred: od 1 do 365 dana")
	}
	if c.NoticeMin < 0 || c.NoticeMin > 14*24*60 {
		return errors.New("najkasnije pre termina: do 14 dana")
	}
	if len(c.Closed) > 400 || len(c.Title) > 80 {
		return errors.New("previše podataka")
	}
	for _, d := range c.Closed {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return fmt.Errorf("neispravan neradni dan %q", d)
		}
	}
	any := false
	for _, day := range c.Hours {
		if len(day) > 6 {
			return errors.New("najviše 6 delova radnog vremena u danu")
		}
		for _, h := range day {
			if h[0] < 0 || h[1] > 24*60 || h[0]+c.SlotMin > h[1] {
				return errors.New("radno vreme mora biti duže od jednog termina")
			}
			any = true
		}
	}
	if !any {
		return errors.New("nijedan dan nema radno vreme")
	}
	return nil
}

// slots: the starts of all slots on the date (in the calendar's zone).
func (c *BookingCal) slots(date time.Time) []time.Time {
	loc, _ := time.LoadLocation(c.TZ)
	d := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, loc)
	ds := d.Format("2006-01-02")
	for _, x := range c.Closed {
		if x == ds {
			return nil
		}
	}
	var out []time.Time
	seen := map[int]bool{}
	for _, h := range c.Hours[d.Weekday()] {
		for m := h[0]; m+c.SlotMin <= h[1]; m += c.SlotMin {
			if !seen[m] {
				seen[m] = true
				out = append(out, time.Date(d.Year(), d.Month(), d.Day(), m/60, m%60, 0, 0, loc))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// bookable: t is the start of a slot in the window visitors may book.
func (c *BookingCal) bookable(t time.Time, now time.Time) bool {
	if t.Before(now.Add(time.Duration(c.NoticeMin)*time.Minute)) || t.After(now.AddDate(0, 0, c.DaysAhead+1)) {
		return false
	}
	loc, _ := time.LoadLocation(c.TZ)
	for _, s := range c.slots(t.In(loc)) {
		if s.Equal(t) {
			return true
		}
	}
	return false
}

type bookingCode struct {
	Cal  string `json:"cal"`
	Slot int64  `json:"slot"`
}

type siteBookings struct {
	Cals  map[string]*BookingCal        `json:"cals"`
	Taken map[string]map[int64][]string `json:"taken"` // cal → slot → code hashes
	Codes map[string]bookingCode        `json:"codes"` // code hash → where
	// Business Studio (business.go)
	Track  []string                `json:"track,omitempty"`
	PerDay int                     `json:"per_day,omitempty"`
	Orders map[string]*orderStatus `json:"orders,omitempty"` // code hash → status
}

type Bookings struct {
	mu     sync.Mutex
	dir    string
	sites  map[string]*siteBookings
	pruned time.Time
	// messages from one address today, for the owner's daily limit
	daily    map[string]int
	dailyDay string
}

func openBookings(dataDir string) *Bookings {
	b := &Bookings{dir: filepath.Join(dataDir, "bookings"), sites: map[string]*siteBookings{}}
	os.MkdirAll(b.dir, 0o700) // #nosec G703 -- putanju pravi Moba iz proverenog imena (validPath, heš ili ID sajta), ne iz zahteva
	return b
}

// Forget: everything about a site's bookings and orders (the site was deleted).
func (b *Bookings) Forget(site string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.sites, site)
	os.Remove(filepath.Join(b.dir, site+".json")) // #nosec G703 -- putanju pravi Moba iz ID-ja sajta, ne iz zahteva
}

func (b *Bookings) siteLocked(site string) *siteBookings {
	if s, ok := b.sites[site]; ok {
		return s
	}
	s := &siteBookings{}
	loadJSON(filepath.Join(b.dir, site+".json"), s) // a damaged file is kept and not written over (corrupt.go)
	if s.Cals == nil {
		s.Cals = map[string]*BookingCal{}
	}
	if s.Taken == nil {
		s.Taken = map[string]map[int64][]string{}
	}
	if s.Codes == nil {
		s.Codes = map[string]bookingCode{}
	}
	if s.Orders == nil {
		s.Orders = map[string]*orderStatus{}
	}
	b.sites[site] = s
	return s
}

func (b *Bookings) saveLocked(site string) error {
	s := b.sites[site]
	// forget slots that ended more than a day ago
	old := time.Now().Add(-24 * time.Hour).Unix()
	for cal, m := range s.Taken {
		for t, codes := range m {
			if t < old {
				for _, h := range codes {
					delete(s.Codes, h)
				}
				delete(m, t)
			}
		}
		if len(m) == 0 {
			delete(s.Taken, cal)
		}
	}
	// forget orders not changed for half a year
	stale := time.Now().AddDate(0, -6, 0).Unix()
	for h, o := range s.Orders {
		if o.Updated < stale {
			delete(s.Orders, h)
		}
	}
	raw, _ := json.Marshal(s)
	if err := writeDurable(filepath.Join(b.dir, site+".json"), raw); err != nil {
		log.Printf("sajt %s: rezervacije NISU sačuvane na disk: %v", site, err)
		return err
	}
	return nil
}

// bookingDiskFail lets the selftest simulate a full or broken disk.
var bookingDiskFail func() error

// durableCrash lets the selftest stop a write half-way, as a crash would
// (stages: "upisano" = written but not synced, "pre-zamene" = synced, not yet renamed).
var durableCrash func(stage string)

// writeDurable writes the file so that it survives a crash or power loss:
// a temporary file, synced to the disk, renamed over the old one, and the
// folder synced too. Any failure is reported (the old file stays).
func writeDurable(p string, raw []byte) error {
	if bookingDiskFail != nil {
		if err := bookingDiskFail(); err != nil {
			return err
		}
	}
	return syncWrite(p, raw)
}

// syncWrite: the durable write itself, for every state file (0.23.0): not over
// a file found damaged (corrupt.go), and with a hook for the self-test.
func syncWrite(p string, raw []byte) error {
	if err := corruptGuard(p); err != nil {
		return err
	}
	if diskFail != nil {
		if err := diskFail(p); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(p+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) // #nosec G703 -- putanju pravi Moba iz proverenog imena (validPath, heš ili ID sajta), ne iz zahteva
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		f.Close()
		os.Remove(p + ".tmp") // #nosec G703 -- putanju pravi Moba iz proverenog imena (validPath, heš ili ID sajta), ne iz zahteva
		return err
	}
	if durableCrash != nil {
		durableCrash("upisano")
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(p + ".tmp") // #nosec G703 -- putanju pravi Moba iz proverenog imena (validPath, heš ili ID sajta), ne iz zahteva
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(p + ".tmp") // #nosec G703 -- p je putanja koju pravi sama Moba u svom folderu, ne korisnik
		return err
	}
	if durableCrash != nil {
		durableCrash("pre-zamene")
	}
	if err := os.Rename(p+".tmp", p); err != nil { // #nosec G703 -- p je putanja koju pravi sama Moba u svom folderu, ne korisnik
		os.Remove(p + ".tmp") // #nosec G703 -- p je putanja koju pravi sama Moba u svom folderu, ne korisnik
		return err
	}
	if d, err := os.Open(filepath.Dir(p)); err == nil { // #nosec G703 -- putanju pravi Moba iz proverenog imena (validPath, heš ili ID sajta), ne iz zahteva
		d.Sync()
		d.Close()
	}
	return nil
}

// takeLocked puts a booking back (undo of freeLocked when saving failed).
func (b *Bookings) takeLocked(s *siteBookings, hash string, bc bookingCode) {
	if s.Taken[bc.Cal] == nil {
		s.Taken[bc.Cal] = map[int64][]string{}
	}
	s.Taken[bc.Cal][bc.Slot] = append(s.Taken[bc.Cal][bc.Slot], hash)
	s.Codes[hash] = bc
}

const diskFailSR = "kapija trenutno ne može da sačuva izmenu; ništa nije promenjeno, pokušaj ponovo za nekoliko minuta"

func codeHash(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))))
	return hex.EncodeToString(sum[:])
}

// newBookingCode: 8 characters without ones that are easy to confuse.
func newBookingCode() string {
	const abc = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = abc[int(b[i])%len(abc)]
	}
	return string(b[:4]) + "-" + string(b[4:])
}

var srDays = []string{"ned", "pon", "uto", "sre", "čet", "pet", "sub"}

func bookingLabel(t time.Time) string {
	return fmt.Sprintf("%s %s u %s", srDays[t.Weekday()], t.Format("02.01.2006."), t.Format("15:04"))
}

// ---------- the owner sets the calendar ----------

type BookingReq struct {
	OwnerReq
	Cal    *BookingCal `json:"cal,omitempty"`
	Remove string      `json:"remove,omitempty"` // calendar name
	Cancel string      `json:"cancel,omitempty"` // code hash of a booking the owner cancels
	Name   string      `json:"name,omitempty"`   // calendar of Cancel / Add
	Add    int64       `json:"add,omitempty"`    // the owner takes this slot (a booking by phone); nothing about the person is sent
}

func bookingWhat(r *BookingReq) string {
	switch {
	case r.Add != 0:
		return fmt.Sprintf("booking-add|%s|%d", r.Name, r.Add)
	case r.Cancel != "":
		return "booking-cancel|" + r.Name + "|" + r.Cancel
	case r.Remove != "":
		return "booking-remove|" + r.Remove
	case r.Cal != nil:
		raw, _ := json.Marshal(r.Cal)
		sum := sha256.Sum256(raw)
		return "booking|" + hex.EncodeToString(sum[:])
	}
	return "booking-status"
}

func signBookingReq(id *Identity, r BookingReq) BookingReq {
	r.OwnerReq = signOwnerReqWhat(id, bookingWhat(&r), time.Now().Unix())
	return r
}

// POST /_moba/api/booking
func (g *Gateway) handleBookingAdmin(w http.ResponseWriter, r *http.Request) {
	var req BookingReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	site, err := verifyOwnerReq(req.OwnerReq, bookingWhat(&req))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	b := g.bookings
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.siteLocked(site)
	switch {
	case req.Add != 0:
		c := s.Cals[req.Name]
		if c == nil {
			http.Error(w, "kalendar ne postoji", http.StatusNotFound)
			return
		}
		loc, _ := time.LoadLocation(c.TZ)
		t := time.Unix(req.Add, 0).In(loc)
		valid := t.After(time.Now())
		if valid {
			valid = false
			for _, x := range c.slots(t) {
				valid = valid || x.Equal(t)
			}
		}
		if !valid {
			http.Error(w, "to nije početak termina u radnom vremenu (ili je prošao)", http.StatusBadRequest)
			return
		}
		if s.Taken[c.Name] == nil {
			s.Taken[c.Name] = map[int64][]string{}
		}
		if len(s.Taken[c.Name][req.Add]) >= c.Capacity {
			http.Error(w, "taj termin je već pun", http.StatusConflict)
			return
		}
		code := newBookingCode()
		h := codeHash(code)
		s.Taken[c.Name][req.Add] = append(s.Taken[c.Name][req.Add], h)
		s.Codes[h] = bookingCode{Cal: c.Name, Slot: req.Add}
		if err := b.saveLocked(site); err != nil {
			b.freeLocked(s, h)
			http.Error(w, diskFailSR, http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, map[string]any{"code": code, "hash": h, "label": bookingLabel(t)})
		return
	case req.Cancel != "":
		bc, ok := s.Codes[req.Cancel]
		if !ok || bc.Cal != req.Name {
			http.Error(w, "rezervacija ne postoji ili je već otkazana", http.StatusNotFound)
			return
		}
		b.freeLocked(s, req.Cancel)
		if err := b.saveLocked(site); err != nil {
			b.takeLocked(s, req.Cancel, bc)
			http.Error(w, diskFailSR, http.StatusServiceUnavailable)
			return
		}
	case req.Remove != "":
		prev, had := s.Cals[req.Remove]
		delete(s.Cals, req.Remove)
		if err := b.saveLocked(site); err != nil {
			if had {
				s.Cals[req.Remove] = prev
			}
			http.Error(w, diskFailSR, http.StatusServiceUnavailable)
			return
		}
	case req.Cal != nil:
		if err := req.Cal.validate(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if _, ok := s.Cals[req.Cal.Name]; !ok && len(s.Cals) >= 5 {
			http.Error(w, "najviše 5 kalendara po sajtu", http.StatusBadRequest)
			return
		}
		sort.Strings(req.Cal.Closed)
		prev, had := s.Cals[req.Cal.Name]
		s.Cals[req.Cal.Name] = req.Cal
		if err := b.saveLocked(site); err != nil {
			if had {
				s.Cals[req.Cal.Name] = prev
			} else {
				delete(s.Cals, req.Cal.Name)
			}
			http.Error(w, diskFailSR, http.StatusServiceUnavailable)
			return
		}
		log.Printf("sajt %s: kalendar za rezervacije „%s“ je podešen", site, req.Cal.Name)
	}
	names := []string{}
	for n := range s.Cals {
		names = append(names, n)
	}
	sort.Strings(names)
	writeJSON(w, map[string]any{"cals": names})
}

func (b *Bookings) freeLocked(s *siteBookings, hash string) {
	bc, ok := s.Codes[hash]
	if !ok {
		return
	}
	delete(s.Codes, hash)
	m := s.Taken[bc.Cal]
	codes := m[bc.Slot][:0]
	for _, h := range m[bc.Slot] {
		if h != hash {
			codes = append(codes, h)
		}
	}
	if len(codes) == 0 {
		delete(m, bc.Slot)
	} else {
		m[bc.Slot] = codes
	}
}

// ---------- visitors ----------

// handleBook: /_book/<cal>[/kod|/otkazi] on the site's own address.
func (g *Gateway) handleBook(w http.ResponseWriter, r *http.Request, site, rest string) {
	w.Header().Set("Cache-Control", "no-store")
	fail := func(code int, msg, en string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": msg, "error_en": en})
	}
	if g.blocked(site) || g.offline(site) || g.removedNow(site) || g.store.Get(site) == nil {
		fail(http.StatusGone, "rezervacije ovog sajta trenutno ne rade", "bookings on this site do not work right now")
		return
	}
	cal, action, _ := strings.Cut(rest, "/")
	b := g.bookings
	b.mu.Lock()
	s := b.siteLocked(site)
	c := s.Cals[cal]
	b.mu.Unlock()
	if c == nil {
		fail(http.StatusNotFound, "ovaj kalendar za rezervacije ne postoji", "this booking calendar does not exist")
		return
	}
	loc, _ := time.LoadLocation(c.TZ)
	now := time.Now()
	switch {
	case action == "" && r.Method == http.MethodGet:
		from := now.In(loc)
		if f, err := time.ParseInLocation("2006-01-02", r.URL.Query().Get("od"), loc); err == nil && f.After(from) {
			from = f
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("dana"))
		if n < 1 || n > 31 {
			n = 14
		}
		type slot struct {
			T    int64  `json:"t"`
			Time string `json:"time"`
			Free int    `json:"free"`
		}
		type day struct {
			Date  string `json:"date"`
			Slots []slot `json:"slots"`
		}
		days := []day{}
		b.mu.Lock()
		taken := s.Taken[cal]
		for i := 0; i < n; i++ {
			d := from.AddDate(0, 0, i)
			ds := []slot{}
			for _, t := range c.slots(d) {
				if !c.bookable(t, now) {
					continue
				}
				free := c.Capacity - len(taken[t.Unix()])
				if free > 0 {
					ds = append(ds, slot{t.Unix(), t.Format("15:04"), free})
				}
			}
			days = append(days, day{d.Format("2006-01-02"), ds})
		}
		b.mu.Unlock()
		writeJSON(w, map[string]any{"ok": true, "title": c.Title, "tz": c.TZ, "slot_min": c.SlotMin, "days_ahead": c.DaysAhead, "days": days})
	case action == "" && r.Method == http.MethodPost:
		g.book(w, r, site, c, fail)
	case action == "kod" && r.Method == http.MethodGet:
		h := codeHash(r.URL.Query().Get("k"))
		b.mu.Lock()
		bc, ok := s.Codes[h]
		b.mu.Unlock()
		if !ok || bc.Cal != cal {
			fail(http.StatusNotFound, "rezervacija sa tim kodom ne postoji (ili je otkazana)", "there is no booking with that code (or it was cancelled)")
			return
		}
		t := time.Unix(bc.Slot, 0).In(loc)
		writeJSON(w, map[string]any{"ok": true, "t": bc.Slot, "label": bookingLabel(t), "past": t.Before(now)})
	case action == "otkazi" && r.Method == http.MethodPost:
		if !g.formLimit.Allow(g.clientIP(r) + "|" + site) {
			fail(http.StatusTooManyRequests, "previše pokušaja; probaj ponovo za nekoliko minuta", "too many tries; try again in a few minutes")
			return
		}
		var req struct {
			K string `json:"k"`
		}
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
		h := codeHash(req.K)
		b.mu.Lock()
		bc, ok := s.Codes[h]
		if ok && bc.Cal == cal && time.Unix(bc.Slot, 0).After(now) {
			b.freeLocked(s, h)
			if err := b.saveLocked(site); err != nil {
				b.takeLocked(s, h, bc)
				b.mu.Unlock()
				fail(http.StatusServiceUnavailable, "otkazivanje nije sačuvano; pokušaj ponovo za nekoliko minuta", "the cancellation was not saved; try again in a few minutes")
				return
			}
		}
		b.mu.Unlock()
		if !ok || bc.Cal != cal {
			fail(http.StatusNotFound, "rezervacija sa tim kodom ne postoji (ili je već otkazana)", "there is no booking with that code (or it was already cancelled)")
			return
		}
		if !time.Unix(bc.Slot, 0).After(now) {
			fail(http.StatusBadRequest, "termin je već prošao", "the slot has already passed")
			return
		}
		label := bookingLabel(time.Unix(bc.Slot, 0).In(loc))
		g.queueBooking(site, Submission{Form: "rezervacija", Fields: map[string][]string{"otkazano": {label}},
			Booking: &BookingRef{Cal: cal, Slot: bc.Slot, Label: label, Code: h, Cancelled: "kupac"}})
		writeJSON(w, map[string]any{"ok": true, "label": label})
	default:
		fail(http.StatusMethodNotAllowed, "nepoznat zahtev", "unknown request")
	}
}

// BookingRef travels inside a sealed Submission to the owner.
type BookingRef struct {
	Cal       string `json:"cal"`
	Slot      int64  `json:"slot"`
	Label     string `json:"label"`
	Code      string `json:"code"`                // hash of the visitor's code (what the owner uses to cancel)
	Key       string `json:"key,omitempty"`       // the visitor's code itself: only inside the sealed message, for the confirmation email
	Cancelled string `json:"cancelled,omitempty"` // "kupac": the visitor cancelled
}

func (g *Gateway) queueBooking(site string, sub Submission) error {
	st := g.store.Get(site)
	if st == nil || st.Manifest.Inbox == "" {
		return errors.New("nema sanduče")
	}
	sub.ID, sub.Site, sub.Time = newMsgID(), site, time.Now().Unix()
	plain, _ := json.Marshal(sub)
	blob, err := sealForInbox(st.Manifest.Inbox, plain)
	if err != nil {
		return err
	}
	if err := g.enqueue(site, sub.ID, blob); err != nil {
		return err
	}
	go g.deliver(site)
	go g.notifyPhones(sub)
	return nil
}

func (g *Gateway) book(w http.ResponseWriter, r *http.Request, site string, c *BookingCal, fail func(int, string, string)) {
	if !g.formLimit.Allow(g.clientIP(r) + "|" + site) {
		w.Header().Set("Retry-After", "600")
		fail(http.StatusTooManyRequests, "previše rezervacija sa ove adrese; probaj ponovo za nekoliko minuta", "too many bookings from this address; try again in a few minutes")
		return
	}
	var req struct {
		T        int64  `json:"t"`
		Ime      string `json:"ime"`
		Telefon  string `json:"telefon"`
		Email    string `json:"email"`
		Napomena string `json:"napomena"`
		Gotcha   string `json:"_gotcha"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil {
		fail(http.StatusBadRequest, "neispravan zahtev", "invalid request")
		return
	}
	trim := func(s string, n int) string {
		s = strings.TrimSpace(s)
		if len(s) > n {
			s = s[:n]
		}
		return s
	}
	req.Ime, req.Telefon, req.Email, req.Napomena = trim(req.Ime, 100), trim(req.Telefon, 40), trim(req.Email, 120), trim(req.Napomena, 1000)
	if req.Gotcha != "" { // a robot: looks accepted, books nothing
		writeJSON(w, map[string]any{"ok": true, "code": newBookingCode(), "label": ""})
		return
	}
	if req.Ime == "" || (req.Telefon == "" && req.Email == "") {
		fail(http.StatusBadRequest, "upiši ime i telefon ili mejl", "enter your name and a phone number or email")
		return
	}
	loc, _ := time.LoadLocation(c.TZ)
	t := time.Unix(req.T, 0).In(loc)
	if !c.bookable(t, time.Now()) {
		fail(http.StatusBadRequest, "taj termin ne može da se rezerviše", "that slot cannot be booked")
		return
	}
	st := g.store.Get(site)
	if st == nil || st.Manifest.Inbox == "" {
		fail(http.StatusServiceUnavailable, "rezervacije trenutno ne rade (vlasnik treba ponovo da objavi sajt)", "bookings do not work right now (the owner needs to publish the site again)")
		return
	}
	code := newBookingCode()
	h := codeHash(code)
	b := g.bookings
	if bookBeforeLock != nil {
		bookBeforeLock()
	}
	b.mu.Lock()
	s := b.siteLocked(site)
	// the rules as they are now: the owner may have changed the calendar since
	// the request began (hours, capacity), so the slot is checked again here,
	// under the same lock as the booking itself (revision 0.13.21, 3.3)
	cur := s.Cals[c.Name]
	if cur == nil {
		b.mu.Unlock()
		fail(http.StatusNotFound, "ovaj kalendar za rezervacije ne postoji", "this booking calendar does not exist")
		return
	}
	if cur != c {
		loc, _ = time.LoadLocation(cur.TZ)
		t = time.Unix(req.T, 0).In(loc)
		if !cur.bookable(t, time.Now()) {
			b.mu.Unlock()
			fail(http.StatusConflict, "vlasnik je upravo promenio raspored i taj termin više ne može da se rezerviše; izaberi drugi", "the owner has just changed the schedule and that slot can no longer be booked; choose another one")
			return
		}
		c = cur
	}
	if s.Taken[c.Name] == nil {
		s.Taken[c.Name] = map[int64][]string{}
	}
	if len(s.Taken[c.Name][req.T]) >= c.Capacity {
		b.mu.Unlock()
		fail(http.StatusConflict, "taj termin je upravo zauzet; izaberi drugi", "that slot has just been taken; choose another one")
		return
	}
	s.Taken[c.Name][req.T] = append(s.Taken[c.Name][req.T], h)
	s.Codes[h] = bookingCode{Cal: c.Name, Slot: req.T}
	if err := b.saveLocked(site); err != nil {
		// no confirmation for a booking that would be lost on a restart
		b.freeLocked(s, h)
		b.mu.Unlock()
		fail(http.StatusServiceUnavailable, "rezervacija nije sačuvana; pokušaj ponovo za nekoliko minuta", "the booking was not saved; try again in a few minutes")
		return
	}
	b.mu.Unlock()
	label := bookingLabel(t)
	fields := map[string][]string{"termin": {label}, "ime": {req.Ime}}
	if req.Telefon != "" {
		fields["telefon"] = []string{req.Telefon}
	}
	if req.Email != "" {
		fields["email"] = []string{req.Email}
	}
	if req.Napomena != "" {
		fields["napomena"] = []string{req.Napomena}
	}
	page := ""
	if ref := r.Referer(); ref != "" {
		if i := strings.Index(ref, "://"); i > 0 {
			if j := strings.IndexByte(ref[i+3:], '/'); j >= 0 {
				page = ref[i+3+j:]
			}
		}
	}
	if err := g.queueBooking(site, Submission{Form: "rezervacija", Page: page, Fields: fields,
		Booking: &BookingRef{Cal: c.Name, Slot: req.T, Label: label, Code: h, Key: code}}); err != nil {
		b.mu.Lock()
		b.freeLocked(b.siteLocked(site), h)
		b.saveLocked(site) // best effort: the error is logged
		b.mu.Unlock()
		fail(http.StatusServiceUnavailable, "rezervacija nije sačuvana; pokušaj kasnije", "the booking was not saved; try later")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "code": code, "label": label, "t": req.T})
}

// bookBeforeLock: for the self-test (a calendar change in the middle of a booking).
var bookBeforeLock func()

// prune forgets past slots of every site, at most once an hour.
func (b *Bookings) prune() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if time.Since(b.pruned) < time.Hour {
		return
	}
	b.pruned = time.Now()
	es, _ := os.ReadDir(b.dir)
	for _, e := range es {
		if site, ok := strings.CutSuffix(e.Name(), ".json"); ok && siteIDRe.MatchString(site) {
			b.siteLocked(site)
			b.saveLocked(site)
		}
	}
}
