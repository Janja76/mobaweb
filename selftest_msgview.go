package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// messagesApart (0.14.0): bookings have their own tab, so new messages and new
// bookings are counted apart (unwanted messages not at all); one message is
// marked read when opened, and opening Bookings marks the bookings read. The
// panel shows a note with a link instead of the bookings among the messages.
func (t *selfTest) messagesApart() error {
	dir := filepath.Join(t.root, "poruke-odvojeno")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	m := openMessages(dir)
	add := func(s Submission) error { _, err := m.Add(s); return err }
	for i, s := range []Submission{
		{ID: "p1", Form: "kontakt", Time: 1, Fields: map[string][]string{"ime": {"A"}}},
		{ID: "p2", Form: "porudzbina", Time: 2, Fields: map[string][]string{"ime": {"B"}}, Order: &OrderRef{Status: "primljeno"}},
		{ID: "r1", Form: "rezervacija", Time: 3, Booking: &BookingRef{Cal: "termini", Slot: 10}},
		{ID: "r2", Form: "rezervacija", Time: 4, Booking: &BookingRef{Cal: "termini", Slot: 20}},
		{ID: "s1", Form: "kontakt", Time: 5, Spam: true},
	} {
		if err := add(s); err != nil {
			return fmt.Errorf("poruka %d: %v", i, err)
		}
	}
	if u, b := m.Unread(); u != 2 || b != 2 {
		return fmt.Errorf("nepročitano: poruke %d (treba 2), rezervacije %d (treba 2)", u, b)
	}
	if err := m.MarkRead("p1", false); err != nil {
		return err
	}
	if u, b := m.Unread(); u != 1 || b != 2 {
		return fmt.Errorf("posle otvaranja jedne poruke: %d, %d", u, b)
	}
	if m.MarkRead("nema", false) == nil {
		return errors.New("nepostojeća poruka je označena")
	}
	if err := m.MarkRead("", true); err != nil {
		return err
	}
	if u, b := m.Unread(); u != 1 || b != 0 {
		return fmt.Errorf("posle otvaranja Rezervacija: %d, %d", u, b)
	}
	for _, c := range []string{"msgBook", "read_bookings", `id="navBook"`, "action:'read',id:m.id", "mchips", "OPEN_ST=['primljeno','u-pripremi','spremno']", "msgs=all.filter(m=>!m.booking)"} {
		if !strings.Contains(panelHTML, c) {
			return fmt.Errorf("u panelu nema %q", c)
		}
	}
	return nil
}
