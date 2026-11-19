package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Business Studio, the gateway side: order tracking with a code and a daily
// limit of messages from one address. The owner sets both in Moba (signed).
//
// For a tracked form the gateway gives the visitor a code (like a booking
// code) and keeps only its hash with the order's status: never the order
// itself, which is sealed for the owner like every form message.

type orderStatus struct {
	Form    string `json:"form"`
	Status  string `json:"status"`
	Note    string `json:"note,omitempty"`
	Created int64  `json:"created"`
	Updated int64  `json:"updated"`
}

// OrderRef travels inside a sealed Submission to the owner.
type OrderRef struct {
	Code    string `json:"code"`             // hash of the visitor's code
	Key     string `json:"key,omitempty"`    // the code itself: only inside the sealed message, for the email
	Status  string `json:"status,omitempty"` // kept by Moba: the last status the owner set
	Note    string `json:"note,omitempty"`
	Updated int64  `json:"updated,omitempty"`
}

// orderStates: the statuses an order can have, in order.
var orderStates = []struct{ Key, SR, EN string }{
	{"primljeno", "Primljeno", "Received"},
	{"u-pripremi", "U pripremi", "Being prepared"},
	{"spremno", "Spremno za preuzimanje", "Ready for pickup"},
	{"poslato", "Poslato", "Sent"},
	{"isporuceno", "Isporučeno", "Delivered"},
	{"otkazano", "Otkazano", "Cancelled"},
}

func orderStateLabel(key string, en bool) string {
	for _, s := range orderStates {
		if s.Key == key {
			if en {
				return s.EN
			}
			return s.SR
		}
	}
	return key
}

func validOrderState(key string) bool {
	for _, s := range orderStates {
		if s.Key == key {
			return true
		}
	}
	return false
}

// BizRules: what the gateway needs to know (the rest stays in Moba).
type BizRules struct {
	Track  []string `json:"track,omitempty"`   // forms whose messages get a code and a status
	PerDay int      `json:"per_day,omitempty"` // at most this many messages a day from one address (0 = no daily limit)
}

func (b *BizRules) validate() error {
	if len(b.Track) > 20 {
		return errors.New("najviše 20 formi sa praćenjem")
	}
	for _, f := range b.Track {
		if !formNameRe.MatchString(f) {
			return fmt.Errorf("ime forme %q: samo slova, cifre, - i _", f)
		}
	}
	if b.PerDay < 0 || b.PerDay > 1000 {
		return errors.New("dnevno ograničenje: od 0 do 1000 poruka")
	}
	return nil
}

type BizReq struct {
	OwnerReq
	Rules  *BizRules `json:"rules,omitempty"`
	Order  string    `json:"order,omitempty"` // code hash
	Status string    `json:"status,omitempty"`
	Note   string    `json:"note,omitempty"`
}

func bizWhat(r *BizReq) string {
	switch {
	case r.Order != "":
		sum := sha256.Sum256([]byte(r.Note))
		return "biz-order|" + r.Order + "|" + r.Status + "|" + hex.EncodeToString(sum[:])
	case r.Rules != nil:
		raw, _ := json.Marshal(r.Rules)
		sum := sha256.Sum256(raw)
		return "biz-rules|" + hex.EncodeToString(sum[:])
	}
	return "biz-status"
}

func signBizReq(id *Identity, r BizReq) BizReq {
	r.OwnerReq = signOwnerReqWhat(id, bizWhat(&r), time.Now().Unix())
	return r
}

// POST /_moba/api/business
func (g *Gateway) handleBizAdmin(w http.ResponseWriter, r *http.Request) {
	var req BizReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	site, err := verifyOwnerReq(req.OwnerReq, bizWhat(&req))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	b := g.bookings
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.siteLocked(site)
	switch {
	case req.Order != "":
		o := s.Orders[req.Order]
		if o == nil {
			http.Error(w, "porudžbina sa tim kodom ne postoji na kapiji", http.StatusNotFound)
			return
		}
		if !validOrderState(req.Status) {
			http.Error(w, "nepoznat status", http.StatusBadRequest)
			return
		}
		if len([]rune(req.Note)) > 200 {
			http.Error(w, "napomena je predugačka (najviše 200 znakova)", http.StatusBadRequest)
			return
		}
		prev := *o
		o.Status, o.Note, o.Updated = req.Status, strings.TrimSpace(req.Note), time.Now().Unix()
		if err := b.saveLocked(site); err != nil {
			*o = prev
			http.Error(w, diskFailSR, http.StatusServiceUnavailable)
			return
		}
	case req.Rules != nil:
		if err := req.Rules.validate(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		pt, pd := s.Track, s.PerDay
		s.Track, s.PerDay = req.Rules.Track, req.Rules.PerDay
		if err := b.saveLocked(site); err != nil {
			s.Track, s.PerDay = pt, pd
			http.Error(w, diskFailSR, http.StatusServiceUnavailable)
			return
		}
		log.Printf("sajt %s: pravila za poruke su podešena (praćenje: %v, dnevno: %d)", site, s.Track, s.PerDay)
	}
	writeJSON(w, map[string]any{"ok": true, "track": s.Track, "per_day": s.PerDay})
}

// tracked: whether the form's messages get an order code.
func (b *Bookings) tracked(site, form string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, f := range b.siteLocked(site).Track {
		if f == form {
			return true
		}
	}
	return false
}

// newOrder: a code for the visitor; only its hash is kept. An error means the
// order could not be saved (the visitor must not get a code that will vanish).
func (b *Bookings) newOrder(site, form string) (code, hash string, err error) {
	code = newBookingCode()
	hash = codeHash(code)
	now := time.Now().Unix()
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.siteLocked(site)
	s.Orders[hash] = &orderStatus{Form: form, Status: "primljeno", Created: now, Updated: now}
	if err := b.saveLocked(site); err != nil {
		delete(s.Orders, hash)
		return "", "", err
	}
	return code, hash, nil
}

func (b *Bookings) dropOrder(site, hash string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.siteLocked(site).Orders, hash)
	b.saveLocked(site) // best effort: the error is logged
}

// allowDaily: the owner's daily limit of messages from one address.
func (b *Bookings) allowDaily(site, ip string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	limit := b.siteLocked(site).PerDay
	if limit <= 0 {
		return true
	}
	day := time.Now().Format("2006-01-02")
	if b.daily == nil || b.dailyDay != day {
		b.daily, b.dailyDay = map[string]int{}, day
	}
	k := site + "|" + ip
	if b.daily[k] >= limit {
		return false
	}
	b.daily[k]++
	return true
}

// handleOrderStatus: /_status on the site's address. The visitor checks an
// order with the code; with ?format=json (or Accept: application/json) as JSON.
func (g *Gateway) handleOrderStatus(w http.ResponseWriter, r *http.Request, site, base string) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	en := strings.HasPrefix(q.Get("lang"), "en")
	asJSON := q.Get("format") == "json" || strings.Contains(r.Header.Get("Accept"), "application/json")
	k := strings.TrimSpace(q.Get("k"))
	var found *orderStatus
	status := http.StatusOK
	errMsg := ""
	if k != "" {
		if !g.statusLimit.Allow(g.clientIP(r) + "|" + site) {
			status, errMsg = http.StatusTooManyRequests, pick(en, "Previše pokušaja. Probaj ponovo za nekoliko minuta.", "Too many tries. Try again in a few minutes.")
		} else {
			b := g.bookings
			b.mu.Lock()
			if o := b.siteLocked(site).Orders[codeHash(k)]; o != nil {
				c := *o
				found = &c
			}
			b.mu.Unlock()
			if found == nil {
				status, errMsg = http.StatusNotFound, pick(en, "Porudžbina sa tim kodom ne postoji. Proveri kod.", "There is no order with that code. Check the code.")
			}
		}
	}
	if asJSON {
		w.Header().Set("Content-Type", "application/json")
		if found == nil {
			if errMsg == "" {
				status, errMsg = http.StatusBadRequest, pick(en, "Upiši kod porudžbine.", "Enter the order code.")
			}
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": errMsg})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "status": found.Status, "label": orderStateLabel(found.Status, en),
			"note": found.Note, "updated": found.Updated, "created": found.Created})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	title := pick(en, "Status porudžbine", "Order status")
	var res strings.Builder
	if found != nil {
		loc, _ := time.LoadLocation("Europe/Belgrade")
		steps := []string{}
		cur := 0
		for i, s := range orderStates {
			if s.Key == found.Status {
				cur = i
			}
		}
		for i, s := range orderStates[:5] {
			cls := ""
			if found.Status != "otkazano" && i <= cur {
				cls = ` class="on"`
			}
			steps = append(steps, `<li`+cls+`>`+html.EscapeString(orderStateLabel(s.Key, en))+`</li>`)
		}
		fmt.Fprintf(&res, `<div class="res"><div class="st">%s</div>`, html.EscapeString(orderStateLabel(found.Status, en)))
		if found.Note != "" {
			fmt.Fprintf(&res, `<p class="note">%s</p>`, html.EscapeString(found.Note))
		}
		fmt.Fprintf(&res, `<p class="muted">%s %s</p>`, pick(en, "Poslednja promena:", "Last change:"), time.Unix(found.Updated, 0).In(loc).Format("02.01.2006. 15:04"))
		if found.Status != "otkazano" {
			res.WriteString(`<ol class="steps">` + strings.Join(steps, "") + `</ol>`)
		}
		res.WriteString(`</div>`)
	} else if errMsg != "" {
		fmt.Fprintf(&res, `<p class="err">%s</p>`, html.EscapeString(errMsg))
	}
	lang := ""
	if en {
		lang = `<input type="hidden" name="lang" value="en">`
	}
	fmt.Fprintf(w, `<!doctype html><html lang="%s"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex"><title>%s</title>
<style>body{font-family:system-ui,sans-serif;max-width:520px;margin:60px auto;padding:0 16px;color:#222;line-height:1.5}form{display:flex;gap:8px}input{flex:1;font:inherit;padding:10px 12px;border:1px solid #bbb;border-radius:8px;text-transform:uppercase;letter-spacing:.06em}button{font:inherit;padding:10px 16px;border:0;border-radius:8px;background:#1f6feb;color:#fff;cursor:pointer}.res{margin-top:24px;padding:18px;border:1px solid #ddd;border-radius:10px}.st{font-size:24px;font-weight:600}.note{background:#f5f5f2;padding:8px 10px;border-radius:6px}.muted{color:#666;font-size:14px}.err{color:#b3261e;margin-top:16px}.steps{display:flex;gap:6px;list-style:none;padding:0;margin:14px 0 0;flex-wrap:wrap;font-size:13px}.steps li{padding:4px 8px;border-radius:99px;background:#eee;color:#666}.steps li.on{background:#dcfce7;color:#14532d}a{color:#1f6feb}</style>
<h1>%s</h1><form method="get"><input name="k" value="%s" placeholder="%s" autocomplete="off" required aria-label="%s">%s<button>%s</button></form>%s<p style="margin-top:28px"><a href="%s/">%s</a></p>`,
		pick(en, "sr", "en"), title, title, html.EscapeString(k), pick(en, "Kod, npr. ABCD-1234", "Code, e.g. ABCD-1234"), pick(en, "Kod porudžbine", "Order code"), lang,
		pick(en, "Proveri", "Check"), res.String(), html.EscapeString(base), pick(en, "← Nazad na sajt", "← Back to the site"))
}

func pick(en bool, sr, eng string) string {
	if en {
		return eng
	}
	return sr
}

// orderDone: what the visitor sees after sending a tracked form.
func (g *Gateway) orderDone(w http.ResponseWriter, r *http.Request, base, next, back, code string) {
	if localPath(next) {
		sep := "?"
		if strings.Contains(next, "?") {
			sep = "&"
		}
		http.Redirect(w, r, base+next+sep+"moba-kod="+url.QueryEscape(code), http.StatusSeeOther) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	link := base + "/_status?k=" + url.QueryEscape(code)
	fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Hvala!</title><body style="font-family:system-ui;max-width:560px;margin:80px auto;padding:0 16px;color:#333;line-height:1.5"><h1>Hvala!</h1><p>Porudžbina je poslata.</p><p>Kod porudžbine: <b style="font-size:22px;letter-spacing:.06em">%s</b><br>Sačuvaj ga: njime proveravaš status porudžbine.</p><p><a href="%s" style="color:#1f6feb">Proveri status</a></p><p><a href="%s" style="color:#d9582b">← Nazad na sajt</a></p>`,
		html.EscapeString(code), html.EscapeString(link), html.EscapeString(back))
}
