package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Business Studio, the Moba side: rules against unwanted messages (they go to
// "Neželjeno", nothing is deleted), order status with a code, and a reminder
// email the day before a booked slot.

type BizSettings struct {
	Track     []string `json:"track,omitempty"`      // forms with order tracking (sent to the gateway)
	PerDay    int      `json:"per_day,omitempty"`    // daily limit per address (sent to the gateway)
	Words     []string `json:"words,omitempty"`      // a message with one of these goes to "Neželjeno"
	MaxLinks  int      `json:"max_links,omitempty"`  // more links than this → "Neželjeno"; 0 = no rule
	OrderMail bool     `json:"order_mail,omitempty"` // email the customer the code and every status change
}

func (b *BizSettings) normalize() error {
	clean := func(list []string, max int, lower bool) []string {
		seen, out := map[string]bool{}, []string{}
		for _, x := range list {
			x = strings.TrimSpace(x)
			if lower {
				x = strings.ToLower(x)
			}
			if x == "" || seen[x] {
				continue
			}
			seen[x] = true
			out = append(out, x)
		}
		if len(out) > max {
			out = out[:max]
		}
		return out
	}
	b.Track = clean(b.Track, 20, true)
	b.Words = clean(b.Words, 200, true)
	for _, w := range b.Words {
		if len([]rune(w)) > 60 {
			return errors.New(tr("reč ili izraz je predugačak (najviše 60 znakova)", "a word or phrase is too long (at most 60 characters)"))
		}
	}
	if b.MaxLinks < 0 || b.MaxLinks > 50 {
		return errors.New(tr("broj linkova: od 0 do 50", "number of links: 0 to 50"))
	}
	r := BizRules{Track: b.Track, PerDay: b.PerDay}
	return r.validate()
}

func (n *Node) bizSettings() BizSettings {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.settings.Biz == nil {
		return BizSettings{}
	}
	return *n.settings.Biz
}

func (n *Node) bizCall(req BizReq) error {
	req = signBizReq(n.id, req)
	raw, _ := json.Marshal(req)
	resp, err := n.client.Post(n.gw()+"/_moba/api/business", "application/json", bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNotFound && req.Order == "" {
		return errors.New(tr("ova kapija još ne zna za praćenje porudžbina (potrebna je novija verzija kapije)", "this gateway does not know order tracking yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		return errors.New(strings.TrimSpace(string(body)))
	}
	return nil
}

// SetBiz saves the rules; the gateway gets the part it applies.
func (n *Node) SetBiz(b BizSettings) error {
	if err := b.normalize(); err != nil {
		return err
	}
	if err := n.bizCall(BizReq{Rules: &BizRules{Track: b.Track, PerDay: b.PerDay}}); err != nil {
		return err
	}
	n.mu.Lock()
	n.settings.Biz = &b
	n.saveSettings()
	n.mu.Unlock()
	n.logf("pravila za poruke i porudžbine su sačuvana")
	return nil
}

var linkRe = regexp.MustCompile(`(?i)(https?://|www\.)`)

// spamReason: why the owner's rules put a message in "Neželjeno" ("" = they do not).
func spamReason(b BizSettings, s Submission) string {
	var all []string
	for _, v := range s.Fields {
		all = append(all, v...)
	}
	text := strings.ToLower(strings.Join(all, "\n"))
	for _, w := range b.Words {
		if strings.Contains(text, w) {
			return fmt.Sprintf(tr("sadrži „%s“", "contains “%s”"), w)
		}
	}
	if b.MaxLinks > 0 {
		if c := len(linkRe.FindAllString(text, -1)); c > b.MaxLinks {
			return fmt.Sprintf(tr("ima %d linkova", "has %d links"), c)
		}
	}
	return ""
}

// visitorEmail: the address from the first field whose name has "mail" in it.
func visitorEmail(s Submission) string {
	keys := make([]string, 0, len(s.Fields))
	for k := range s.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !strings.Contains(strings.ToLower(k), "mail") || len(s.Fields[k]) == 0 {
			continue
		}
		if a, err := mail.ParseAddress(strings.TrimSpace(s.Fields[k][0])); err == nil {
			return a.Address
		}
	}
	// 0.15.0: a field like "kontakt" ("mejl ili telefon") that holds an address
	for _, k := range keys {
		if len(s.Fields[k]) == 0 || !strings.Contains(s.Fields[k][0], "@") {
			continue
		}
		if a, err := mail.ParseAddress(strings.TrimSpace(s.Fields[k][0])); err == nil {
			return a.Address
		}
	}
	return ""
}

// siteBase: the address visitors use (own domain when it works).
func (n *Node) siteBase() (base, siteName string) {
	n.mu.Lock()
	base, siteName = n.publicURL, n.settings.Name
	if d := n.settings.Domain; d != nil && d.State == "ok" && d.URL != "" {
		base = d.URL
	}
	n.mu.Unlock()
	base = strings.TrimSuffix(base, "/")
	if siteName == "" {
		siteName = strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
	}
	return
}

// mailOrder emails the customer about the order: the code (first mail) or a new status.
func (n *Node) mailOrder(s Submission, status, note string) {
	defer guard("mejl o porudžbini")
	b := n.bizSettings()
	to := visitorEmail(s)
	n.mu.Lock()
	m := n.settings.Mail
	n.mu.Unlock()
	if !b.OrderMail || to == "" || !m.Enabled || m.Host == "" || s.Order == nil {
		return
	}
	base, siteName := n.siteBase()
	owner := m.To
	m.To = to
	var subject, body string
	if s.Order.Key != "" {
		subject = "Porudžbina je primljena (kod " + s.Order.Key + ")"
		body = "Porudžbina je primljena.\n\nKod porudžbine: " + s.Order.Key + "\nStatus proveravaš ovde: " + base + "/_status?k=" + url.QueryEscape(s.Order.Key) + "\n\nSačuvaj ovaj mejl: kod ti treba za proveru statusa."
	} else {
		subject = "Porudžbina: " + orderStateLabel(status, false)
		body = "Novi status porudžbine: " + orderStateLabel(status, false) + "\n"
		if note != "" {
			body += "\n" + note + "\n"
		}
		body += "\nStatus proveravaš kodom iz prvog mejla, ovde: " + base + "/_status"
	}
	body += "\n\n-- \n" + siteName + "\n(automatska poruka; na nju možeš da odgovoriš)"
	if err := sendBookingMail(m, subject, body, owner); err != nil {
		n.logf("mejl o porudžbini nije poslat na %s: %v", to, err)
		return
	}
	n.logf("mejl o porudžbini (%s) je poslat na %s", orderStateLabel(status, false), to)
}

// SetOrderStatus: the owner changes an order's status; the customer sees it with the code.
func (n *Node) SetOrderStatus(msgID, status, note string) error {
	s, ok := n.msgs.Get(msgID)
	if !ok || s.Order == nil {
		return errors.New(tr("ova poruka nije porudžbina sa kodom", "this message is not an order with a code"))
	}
	note = strings.TrimSpace(note)
	if !validOrderState(status) {
		return errors.New(tr("nepoznat status", "unknown status"))
	}
	if err := n.bizCall(BizReq{Order: s.Order.Code, Status: status, Note: note}); err != nil {
		return err
	}
	now := time.Now().Unix()
	n.msgs.Update(msgID, func(x *Submission) {
		x.Order.Status, x.Order.Note, x.Order.Updated = status, note, now
	})
	n.logf("porudžbina sa forme „%s“: %s", s.Form, orderStateLabel(status, false))
	if status != s.Order.Status || note != s.Order.Note {
		go n.mailOrder(s, status, note)
	}
	return nil
}

// remindBookings emails visitors the day before their slot (calendars with the reminder on).
func (n *Node) remindBookings(now time.Time) {
	defer guard("podsetnik za termin")
	n.mu.Lock()
	m := n.settings.Mail
	want := map[string]bool{}
	for _, c := range n.settings.BookingCals {
		want[c.Name] = c.RemindMail
	}
	n.mu.Unlock()
	if !m.Enabled || m.Host == "" {
		return
	}
	_, siteName := n.siteBase()
	for _, e := range n.bookings.upcoming() {
		left := e.Slot - now.Unix()
		// only slots booked well before (a booking made today already got its confirmation)
		if !want[e.Cal] || e.State != "" || e.Reminded || e.Email == "" || left > 24*3600 || left < 3600 || e.Received > e.Slot-24*3600 {
			continue
		}
		if _, err := mail.ParseAddress(e.Email); err != nil {
			continue
		}
		if !n.bookings.claimReminder(e.ID) {
			continue // another run is sending it
		}
		mm := m
		owner := mm.To
		mm.To = e.Email
		body := "Podsetnik: imaš zakazan termin " + e.Label + ".\n\nAko ne možeš da dođeš, otkaži termin preko linka iz potvrde (ili odgovori na ovaj mejl), da bi ga neko drugi mogao da zakaže.\n\n-- \n" + siteName + "\n(automatska poruka; na nju možeš da odgovoriš)"
		if err := sendBookingMail(mm, "Podsetnik: termin "+e.Label, body, owner); err != nil {
			n.logf("podsetnik za termin nije poslat na %s: %v", e.Email, err)
			n.bookings.setReminded(e.ID, false) // try again next minute
			continue
		}
		n.logf("podsetnik za termin %s je poslat na %s", e.Label, e.Email)
	}
}

// claimReminder marks the reminder as sent, unless it already is (only one run sends it).
func (b *BookingStore) claimReminder(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.list {
		if b.list[i].ID == id {
			if b.list[i].Reminded {
				return false
			}
			b.list[i].Reminded = true
			b.saveLocked()
			return true
		}
	}
	return false
}

func (b *BookingStore) setReminded(id string, v bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.list {
		if b.list[i].ID == id {
			b.list[i].Reminded = v
		}
	}
	b.saveLocked()
}

// /api/biz: GET the rules and the statuses; POST saves the rules.
func (n *Node) apiBiz(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var b BizSettings
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&b); err != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		if err := n.SetBiz(b); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
	}
	states := []map[string]string{}
	for _, s := range orderStates {
		states = append(states, map[string]string{"key": s.Key, "sr": s.SR, "en": s.EN})
	}
	base, _ := n.siteBase()
	writeJSON(w, map[string]any{"biz": n.bizSettings(), "states": states, "status_url": base + "/_status"})
}

// ReplyMessage (0.15.0): the owner answers a message from the panel. It goes
// from the owner's mail account (the one set in Ovaj računar) to the address in
// the message; a reply to it comes back to the owner. It is kept with the message.
func (n *Node) ReplyMessage(id, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New(tr("upiši odgovor", "write the reply"))
	}
	if len(text) > 10000 {
		return "", errors.New(tr("odgovor je predugačak (najviše 10.000 znakova)", "the reply is too long (at most 10,000 characters)"))
	}
	s, ok := n.msgs.Get(id)
	if !ok {
		return "", errors.New(tr("nema te poruke", "no such message"))
	}
	to := visitorEmail(s)
	if to == "" {
		return "", errors.New(tr("u poruci nema mejla na koji bi otišao odgovor", "the message has no e-mail address to reply to"))
	}
	n.mu.Lock()
	m := n.settings.Mail
	n.mu.Unlock()
	if !m.Enabled || m.Host == "" {
		return "", errors.New(tr("mejl nalog nije podešen (Ovaj računar → Mejl nalog i obaveštenja)", "the mail account is not set up (This computer → Mail account and notifications)"))
	}
	_, siteName := n.siteBase()
	owner := m.To
	m.To = to
	var quote strings.Builder
	keys := make([]string, 0, len(s.Fields))
	for k := range s.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v := strings.TrimSpace(strings.Join(s.Fields[k], ", ")); v != "" {
			quote.WriteString("> " + k + ": " + strings.ReplaceAll(v, "\n", "\n> ") + "\n")
		}
	}
	when := time.Unix(s.Time, 0).Format("02.01.2006. 15:04")
	body := text + "\n\n-- \n" + siteName + "\n\n" + tr("Tvoja poruka od ", "Your message of ") + when + ":\n" + quote.String()
	if err := sendBookingMail(m, tr("Odgovor: ", "Reply: ")+siteName, body, owner); err != nil {
		return "", fmt.Errorf(tr("odgovor nije poslat: %v", "the reply was not sent: %v"), err)
	}
	n.msgs.Update(id, func(x *Submission) {
		x.Read = true
		x.Replies = append(x.Replies, MsgReply{Time: time.Now().Unix(), To: to, Text: text})
	})
	n.logf("odgovor na poruku je poslat na %s", to)
	return to, nil
}
