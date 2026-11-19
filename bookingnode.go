package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Moba side of bookings: the owner's calendars (kept in the settings and sent
// to the gateway signed) and the received bookings, decrypted, on this computer.

type BookingEntry struct {
	ID       string `json:"id"`
	Cal      string `json:"cal"`
	Slot     int64  `json:"slot"`
	Label    string `json:"label"`
	Name     string `json:"name"`
	Phone    string `json:"phone,omitempty"`
	Email    string `json:"email,omitempty"`
	Note     string `json:"note,omitempty"`
	ByOwner  bool   `json:"by_owner,omitempty"` // the owner took the slot (by phone)
	Code     string `json:"code"`               // hash of the visitor's code
	State    string `json:"state,omitempty"`    // "" booked, "kupac" / "vlasnik": cancelled by the visitor / the owner
	Received int64  `json:"received"`
	Reminded bool   `json:"reminded,omitempty"` // the reminder email went out
}

type BookingStore struct {
	mu   sync.Mutex
	path string
	list []BookingEntry
}

func openBookingStore(dataDir string) *BookingStore {
	b := &BookingStore{path: filepath.Join(dataDir, "bookings.json")}
	if raw, err := os.ReadFile(b.path); err == nil {
		json.Unmarshal(raw, &b.list)
	}
	return b
}

func (b *BookingStore) saveLocked() {
	// keep a year of history
	cut := time.Now().AddDate(-1, 0, 0).Unix()
	out := b.list[:0]
	for _, e := range b.list {
		if e.Slot >= cut {
			out = append(out, e)
		}
	}
	b.list = out
	raw, _ := json.MarshalIndent(b.list, "", " ")
	if os.WriteFile(b.path+".tmp", raw, 0o600) == nil {
		os.Rename(b.path+".tmp", b.path)
	}
}

// apply a received booking or cancellation.
func (b *BookingStore) apply(s Submission) {
	r := s.Booking
	first := func(k string) string {
		if v := s.Fields[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.Cancelled != "" {
		for i := range b.list {
			if b.list[i].Code == r.Code {
				b.list[i].State = r.Cancelled
			}
		}
		b.saveLocked()
		return
	}
	for _, e := range b.list {
		if e.ID == s.ID {
			return
		}
	}
	b.list = append(b.list, BookingEntry{ID: s.ID, Cal: r.Cal, Slot: r.Slot, Label: r.Label, Name: first("ime"),
		Phone: first("telefon"), Email: first("email"), Note: first("napomena"), Code: r.Code, Received: s.Time})
	sort.Slice(b.list, func(i, j int) bool { return b.list[i].Slot < b.list[j].Slot })
	b.saveLocked()
}

func (b *BookingStore) get(id string) (BookingEntry, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, e := range b.list {
		if e.ID == id {
			return e, true
		}
	}
	return BookingEntry{}, false
}

func (b *BookingStore) setState(id, state string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.list {
		if b.list[i].ID == id {
			b.list[i].State = state
		}
	}
	b.saveLocked()
}

// upcoming: from yesterday on, in time order.
func (b *BookingStore) upcoming() []BookingEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	cut := time.Now().Add(-24 * time.Hour).Unix()
	out := []BookingEntry{}
	for _, e := range b.list {
		if e.Slot >= cut {
			out = append(out, e)
		}
	}
	return out
}

func (n *Node) bookingCall(req BookingReq) error {
	_, err := n.bookingCallResp(req)
	return err
}

func (n *Node) bookingCallResp(req BookingReq) (map[string]any, error) {
	req = signBookingReq(n.id, req)
	raw, _ := json.Marshal(req)
	resp, err := n.client.Post(n.gw()+"/_moba/api/booking", "application/json", bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNotFound && req.Cancel == "" && req.Add == 0 {
		return nil, errors.New(tr("ova kapija još ne prima rezervacije (potrebna je novija verzija kapije)", "this gateway does not take bookings yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(strings.TrimSpace(string(body)))
	}
	out := map[string]any{}
	json.Unmarshal(body, &out)
	return out, nil
}

// AddBooking: the owner books a slot for someone (e.g. by phone). Only the
// slot goes to the gateway; the person's details stay on this computer.
func (n *Node) AddBooking(cal string, slot int64, name, phone, email, note string) (BookingEntry, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return BookingEntry{}, errors.New(tr("upiši ime", "enter a name"))
	}
	res, err := n.bookingCallResp(BookingReq{Name: cal, Add: slot})
	if err != nil {
		return BookingEntry{}, err
	}
	h, _ := res["hash"].(string)
	label, _ := res["label"].(string)
	e := BookingEntry{ID: "vlasnik-" + newMsgID(), Cal: cal, Slot: slot, Label: label, Name: name, Phone: strings.TrimSpace(phone),
		Email: strings.TrimSpace(email), Note: strings.TrimSpace(note), Code: h, Received: time.Now().Unix(), ByOwner: true}
	n.bookings.add(e)
	n.logf("termin %s je zauzet za %s (upisao vlasnik)", label, name)
	return e, nil
}

func (b *BookingStore) add(e BookingEntry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.list = append(b.list, e)
	sort.Slice(b.list, func(i, j int) bool { return b.list[i].Slot < b.list[j].Slot })
	b.saveLocked()
}

// sendBookingMail is replaceable in the self-test.
var sendBookingMail = func(m MailSettings, subject, body, replyTo string) error { return sendMail(m, subject, body, replyTo) }

// confirmBooking emails the visitor (when the calendar asks for it and the
// owner's mail account is set up): the slot, the code and the link to check or cancel.
func (n *Node) confirmBooking(s Submission) {
	defer guard("potvrda termina")
	r := s.Booking
	email := ""
	if v := s.Fields["email"]; len(v) > 0 {
		email = strings.TrimSpace(v[0])
	}
	if r == nil || r.Cancelled != "" || r.Key == "" || email == "" {
		return
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return
	}
	n.mu.Lock()
	m, siteName, base := n.settings.Mail, n.settings.Name, n.publicURL
	want := false
	for _, c := range n.settings.BookingCals {
		if c.Name == r.Cal {
			want = c.ConfirmMail
		}
	}
	if d := n.settings.Domain; d != nil && d.State == "ok" && d.URL != "" {
		base = d.URL
	}
	n.mu.Unlock()
	if !want || !m.Enabled || m.Host == "" {
		return
	}
	link := ""
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		p := s.Page
		if p == "" {
			p = "/"
		}
		link = u.Scheme + "://" + u.Host + p + "?moba-kod=" + url.QueryEscape(r.Key)
	}
	if siteName == "" {
		siteName = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://"), "/")
	}
	owner := m.To
	m.To = email
	body := "Termin je rezervisan: " + r.Label + "\n\nKod rezervacije: " + r.Key + "\n"
	if link != "" {
		body += "Provera i otkazivanje: " + link + "\n"
	}
	body += "\nAko ne možeš da dođeš, otkaži termin preko linka, da bi ga neko drugi mogao da zakaže.\n\n-- \n" + siteName + "\n(automatska poruka; na nju možeš da odgovoriš)"
	if err := sendBookingMail(m, "Potvrda termina: "+r.Label, body, owner); err != nil {
		n.logf("potvrda termina nije poslata na %s: %v", email, err)
		return
	}
	n.logf("potvrda termina %s je poslata na %s", r.Label, email)
}

// MakeBookingPage writes zakazi.html into the site folder (only if it is not there yet).
func (n *Node) MakeBookingPage(cal string) (string, error) {
	n.mu.Lock()
	dir, title := n.settings.SiteDir, ""
	for _, c := range n.settings.BookingCals {
		if c.Name == cal {
			title = c.Title
		}
	}
	n.mu.Unlock()
	if dir == "" {
		return "", errors.New(tr("prvo izaberi folder sajta (kartica Sajt)", "choose the site folder first (Site tab)"))
	}
	p := filepath.Join(dir, "zakazi.html")
	if _, err := os.Stat(p); err == nil {
		return "", errors.New(tr("u folderu sajta već postoji zakazi.html; kod ubaci u nju ručno", "the site folder already has zakazi.html; paste the code into it by hand"))
	}
	if title == "" {
		title = "Zakaži termin"
	}
	page := "<!doctype html>\n<html lang=\"sr\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>" + html.EscapeString(title) + "</title>\n<meta name=\"description\" content=\"" + html.EscapeString(title) + ": izaberi slobodan termin.\">\n<style>body{font-family:system-ui,sans-serif;max-width:720px;margin:0 auto;padding:24px;line-height:1.5}</style>\n</head>\n<body>\n<p><a href=\"./\">← Početna</a></p>\n<h1>" + html.EscapeString(title) + "</h1>\n<div data-moba-termini=\"" + cal + "\"></div>\n<script src=\"_book.js\" defer></script>\n</body>\n</html>\n"
	if err := os.WriteFile(p, []byte(page), 0o644); err != nil { // #nosec G306 -- stranica za rezervacije ide u folder sajta vlasnika; ostali programi (editor) treba da je čitaju
		return "", err
	}
	n.logf("napravljena je stranica zakazi.html u folderu sajta")
	return p, nil
}

// SetBookingCal sends the calendar to the gateway and keeps it here.
func (n *Node) SetBookingCal(c BookingCal) error {
	if err := c.validate(); err != nil {
		return err
	}
	if err := n.bookingCall(BookingReq{Cal: &c}); err != nil {
		return err
	}
	n.mu.Lock()
	found := false
	for i := range n.settings.BookingCals {
		if n.settings.BookingCals[i].Name == c.Name {
			n.settings.BookingCals[i], found = c, true
		}
	}
	if !found {
		n.settings.BookingCals = append(n.settings.BookingCals, c)
	}
	n.saveSettings()
	n.mu.Unlock()
	n.logf("kalendar za rezervacije „%s“ je sačuvan", c.Name)
	return nil
}

// CancelBooking: the owner cancels; the slot is free again on the gateway.
func (n *Node) CancelBooking(id string) error {
	e, ok := n.bookings.get(id)
	if !ok {
		return errors.New(tr("rezervacija ne postoji", "the booking does not exist"))
	}
	if e.State != "" {
		return errors.New(tr("rezervacija je već otkazana", "the booking is already cancelled"))
	}
	if err := n.bookingCall(BookingReq{Cancel: e.Code, Name: e.Cal}); err != nil {
		return err
	}
	n.bookings.setState(id, "vlasnik")
	n.logf("rezervacija za %s (%s) je otkazana", e.Label, e.Name)
	return nil
}

// /api/bookings: GET the calendars and bookings; POST {cal} saves a calendar,
// {cancel: id} cancels a booking.
func (n *Node) apiBookings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			Cal    *BookingCal `json:"cal"`
			Cancel string      `json:"cancel"`
			Add    *struct {
				Cal   string `json:"cal"`
				T     int64  `json:"t"`
				Name  string `json:"name"`
				Phone string `json:"phone"`
				Email string `json:"email"`
				Note  string `json:"note"`
			} `json:"add"`
			MakePage string `json:"make_page"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req) != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		var err error
		page := ""
		switch {
		case req.MakePage != "":
			page, err = n.MakeBookingPage(req.MakePage)
		case req.Add != nil:
			_, err = n.AddBooking(req.Add.Cal, req.Add.T, req.Add.Name, req.Add.Phone, req.Add.Email, req.Add.Note)
		case req.Cancel != "":
			err = n.CancelBooking(req.Cancel)
		case req.Cal != nil:
			err = n.SetBookingCal(*req.Cal)
		default:
			err = errors.New("loš zahtev")
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if page != "" {
			writeJSON(w, map[string]any{"page": page})
			return
		}
	}
	n.mu.Lock()
	cals := append([]BookingCal{}, n.settings.BookingCals...)
	n.mu.Unlock()
	writeJSON(w, map[string]any{"cals": cals, "bookings": n.bookings.upcoming()})
}
