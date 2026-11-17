package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	Code     string `json:"code"`            // hash of the visitor's code
	State    string `json:"state,omitempty"` // "" booked, "kupac" / "vlasnik": cancelled by the visitor / the owner
	Received int64  `json:"received"`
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
	req = signBookingReq(n.id, req)
	raw, _ := json.Marshal(req)
	resp, err := n.client.Post(n.gw()+"/_moba/api/booking", "application/json", bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound && req.Cancel == "" {
		return errors.New(tr("ova kapija još ne prima rezervacije (potrebna je novija verzija kapije)", "this gateway does not take bookings yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return errors.New(strings.TrimSpace(string(msg)))
	}
	return nil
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
		}
		if json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req) != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		var err error
		switch {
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
	}
	n.mu.Lock()
	cals := append([]BookingCal{}, n.settings.BookingCals...)
	n.mu.Unlock()
	writeJSON(w, map[string]any{"cals": cals, "bookings": n.bookings.upcoming()})
}
