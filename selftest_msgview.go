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

// replyFromPanel (0.15.0): the owner answers a message from the panel. It goes
// from the owner's mail account to the visitor's address (also one in a field
// like "kontakt"), a reply comes back to the owner, and it is kept with the
// message; without a mail account or an address, it says why.
func (t *selfTest) replyFromPanel() error {
	dir := filepath.Join(t.root, "odgovor")
	n, err := newNode(nodeConfig{dataDir: dir, gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
	if err != nil {
		return err
	}
	type sent struct{ to, subject, body, replyTo string }
	var got []sent
	old := sendBookingMail
	sendBookingMail = func(m MailSettings, subject, body, replyTo string) error {
		got = append(got, sent{m.To, subject, body, replyTo})
		return nil
	}
	defer func() { sendBookingMail = old }()
	n.msgs.Add(Submission{ID: "u1", Form: "upit", Time: 1700000000, Fields: map[string][]string{"ime": {"Pera"}, "kontakt": {"pera@primer.rs"}, "poruka": {"Da li radite nedeljom?"}}})
	n.msgs.Add(Submission{ID: "u2", Form: "upit", Time: 1700000000, Fields: map[string][]string{"ime": {"Mika"}, "kontakt": {"060 123"}}})
	if _, err := n.ReplyMessage("u1", "Radimo."); err == nil || !strings.Contains(err.Error(), "mejl nalog") {
		return fmt.Errorf("bez mejl naloga: %v", err)
	}
	n.mu.Lock()
	n.settings.Mail = MailSettings{Enabled: true, Host: "smtp.primer.rs", Port: 587, User: "vlasnik@primer.rs", To: "vlasnik@primer.rs"}
	n.mu.Unlock()
	if _, err := n.ReplyMessage("u2", "Radimo."); err == nil {
		return errors.New("odgovor bez mejla posetioca je prošao")
	}
	if _, err := n.ReplyMessage("u1", "   "); err == nil {
		return errors.New("prazan odgovor je prošao")
	}
	to, err := n.ReplyMessage("u1", "Radimo, od 8 do 12.")
	if err != nil || to != "pera@primer.rs" || len(got) != 1 {
		return fmt.Errorf("odgovor: %q %v %d", to, err, len(got))
	}
	g := got[0]
	if g.to != "pera@primer.rs" || g.replyTo != "vlasnik@primer.rs" || !strings.HasPrefix(g.body, "Radimo, od 8 do 12.") || !strings.Contains(g.body, "> poruka: Da li radite nedeljom?") {
		return fmt.Errorf("mejl odgovora: %+v", g)
	}
	s, _ := n.msgs.Get("u1")
	if len(s.Replies) != 1 || s.Replies[0].To != "pera@primer.rs" || s.Replies[0].Text != "Radimo, od 8 do 12." || !s.Read {
		return fmt.Errorf("odgovor nije sačuvan uz poruku: %+v", s)
	}
	for _, c := range []string{"action:'reply'", "replyBox(m,body)", "mailto:", "function dueOf(m)", "sortDue(groups[MSGF])", "bkpast", "function closeColl()"} {
		if !strings.Contains(panelHTML, c) {
			return fmt.Errorf("u panelu nema %q", c)
		}
	}
	return nil
}
