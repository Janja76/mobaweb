package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// testPhone: what the phone's page does with WebCrypto, in Go.
type testPhone struct {
	sign  *ecdsa.PrivateKey
	box   *ecdh.PrivateKey
	id    string
	token string
}

func newTestPhone() *testPhone {
	s, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	b, _ := ecdh.P256().GenerateKey(rand.Reader)
	return &testPhone{sign: s, box: b}
}

func (p *testPhone) signPub() string {
	k, _ := p.sign.PublicKey.ECDH()
	return base64.RawURLEncoding.EncodeToString(k.Bytes())
}
func (p *testPhone) boxPub() string {
	return base64.RawURLEncoding.EncodeToString(p.box.PublicKey().Bytes())
}

// order: signed as WebCrypto signs (r|s, 32 bytes each).
func (p *testPhone) order(o phoneOrder) (string, string) {
	o.V, o.Phone = 1, p.id
	if o.T == 0 {
		o.T = time.Now().Unix()
	}
	if o.N == "" {
		b := make([]byte, 12)
		rand.Read(b)
		o.N = base64.RawURLEncoding.EncodeToString(b)
	}
	raw, _ := json.Marshal(o)
	h := sha256.Sum256(raw)
	r, s, _ := ecdsa.Sign(rand.Reader, p.sign, h[:])
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return string(raw), base64.RawURLEncoding.EncodeToString(sig)
}

// phoneOrders (0.21.0): the owner's phone, phase 2. The phone pairs with its own
// keys; Moba seals its last messages for it; a message the phone missed waits
// sealed on the gateway; a signed new order status reaches the customer at once
// and Moba afterwards; a reply goes from the owner's mail account; a forged,
// repeated, late or foreign order is refused, and Moba refuses an order whose
// key is not the one it pinned.
func (t *selfTest) phoneOrders() error {
	push := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer push.Close()
	oldC, oldOK := pushClient, pushHostOK
	pushClient = push.Client()
	pushHostOK = func(h string) bool { return h == "127.0.0.1" }
	var mu sync.Mutex
	var mails []string
	origMail := sendBookingMail
	sendBookingMail = func(m MailSettings, subject, body, replyTo string) error {
		mu.Lock()
		mails = append(mails, m.To+"|"+body)
		mu.Unlock()
		return nil
	}
	t.owner.mu.Lock()
	origSet := t.owner.settings.Mail
	t.owner.settings.Mail = MailSettings{Enabled: true, Host: "smtp.test", Port: 587, To: "vlasnik@mojafirma.test"}
	t.owner.mu.Unlock()
	origBiz := t.owner.bizSettings()
	defer func() {
		pushClient, pushHostOK = oldC, oldOK
		sendBookingMail = origMail
		t.owner.mu.Lock()
		t.owner.settings.Mail = origSet
		t.owner.mu.Unlock()
		t.owner.SetBiz(origBiz)
	}()
	if err := t.owner.SetBiz(BizSettings{Track: []string{"porudzbina"}}); err != nil {
		return err
	}
	call := func(what string, v any) (int, map[string]any, string) {
		b, _ := json.Marshal(v)
		resp, err := stClient.Post(t.gwURL+"/_moba/telefon/"+what, "application/json", bytes.NewReader(b))
		if err != nil {
			return 0, nil, err.Error()
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var m map[string]any
		json.Unmarshal(raw, &m)
		return resp.StatusCode, m, string(raw)
	}
	// a message from before the phone exists
	t.visit("POST", t.site(), "/_forms/kontakt", formBody(url.Values{"ime": {"Pre telefona"}, "poruka": {"STARA-PORUKA"}}), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err := until(10*time.Second, "stara poruka u Mobi", func() bool {
		l, _ := t.owner.msgs.List()
		for _, m := range l {
			if fmt.Sprint(m.Fields["poruka"]) == "[STARA-PORUKA]" {
				return true
			}
		}
		return false
	}); err != nil {
		return err
	}

	// pairing with the phone's keys
	ph := newTestPhone()
	w := httptest.NewRecorder()
	t.owner.apiPhone(w, httptest.NewRequest(http.MethodPost, "/api/telefon", strings.NewReader(`{"action":"pair"}`)))
	var pr struct{ Code string }
	json.Unmarshal(w.Body.Bytes(), &pr)
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	sec := make([]byte, 16)
	rand.Read(sec)
	sub := map[string]string{"code": pr.Code, "name": "Telefon 2", "endpoint": push.URL + "/p2", "p256dh": base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()), "auth": base64.RawURLEncoding.EncodeToString(sec), "sign": "AAAA", "box": ph.boxPub()}
	if c, _, _ := call("upari", sub); c != http.StatusBadRequest {
		return fmt.Errorf("loš ključ telefona je prihvaćen: %d", c)
	}
	sub["sign"] = ph.signPub()
	c, m, body := call("upari", sub)
	if c != 200 {
		return fmt.Errorf("uparivanje sa ključevima: %d %s", c, body)
	}
	ph.id, ph.token = fmt.Sprint(m["id"]), fmt.Sprint(m["token"])
	defer t.g.phones.remove(ph.id, nil)

	// Moba sees the new phone, pins its key and seals its last messages for it
	t.owner.phoneSync()
	mkey := "" // 0.23.0: the key of the site's Moba for replies, from Moba sealed for the phone
	pull := func(after float64) ([]PhoneMsg, float64, error) {
		c, m, body := call("sinhro", map[string]any{"token": ph.token, "after": after})
		if c != 200 {
			return nil, 0, fmt.Errorf("sinhro: %d %s", c, body)
		}
		var out []PhoneMsg
		items, _ := m["items"].([]any)
		for _, x := range items {
			it, _ := x.(map[string]any)
			pt, err := openForPhone(ph.box, fmt.Sprint(it["box"]))
			if err != nil {
				return nil, 0, fmt.Errorf("telefon ne može da otvori poruku: %v", err)
			}
			var pm PhoneMsg
			json.Unmarshal(pt, &pm)
			var k struct{ T, Site, Pub string }
			if json.Unmarshal(pt, &k) == nil && k.T == "key" && k.Site == t.site() {
				mkey = k.Pub
				continue
			}
			out = append(out, pm)
		}
		last, _ := m["last"].(float64)
		return out, last, nil
	}
	got, last, err := pull(0)
	if err != nil {
		return err
	}
	old := false
	for _, x := range got {
		if fmt.Sprint(x.Fields["poruka"]) == "[STARA-PORUKA]" && x.Old {
			old = true
		}
	}
	if !old {
		return fmt.Errorf("poruke od pre uparivanja nisu stigle na telefon (%d)", len(got))
	}
	if b, _ := os.ReadFile(filepath.Join(t.g.dataDir, "telefon-sanduce.json")); bytes.Contains(b, []byte("STARA-PORUKA")) || len(b) == 0 {
		return errors.New("sanduče telefona na kapiji nije šifrovano")
	}

	// a new order: pushed, and also kept sealed for the phone
	a, err := t.visit("POST", t.site(), "/_forms/porudzbina", formBody(url.Values{"ime": {"Kupac Sa Telefona"}, "email": {"kupac2@proba.test"}, "porudzbina": {"buket"}}), map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Accept": "application/json"})
	if err != nil || a.code != 202 {
		return fmt.Errorf("porudžbina: %v %d", err, a.code)
	}
	var ord PhoneMsg
	if err := until(10*time.Second, "porudžbina u sanduču telefona", func() bool {
		got, _, _ := pull(last)
		for _, x := range got {
			if x.Kind == "porudzbina" && x.Code != "" {
				ord = x
				return true
			}
		}
		return false
	}); err != nil {
		return err
	}
	if ord.St != "primljeno" || ord.Old {
		return fmt.Errorf("porudžbina na telefonu: %+v", ord)
	}
	if err := until(10*time.Second, "porudžbina u Mobi", func() bool { _, ok := t.owner.msgs.Get(ord.ID); return ok }); err != nil {
		return err
	}
	act := func(cmd, sig string) (int, map[string]any, string) {
		return call("radnja", map[string]string{"token": ph.token, "cmd": cmd, "sig": sig})
	}
	status := func() (string, string) {
		a, _ := t.visit("GET", t.site(), "/_status?format=json&k="+url.QueryEscape(ord.Code), nil, nil)
		var s struct{ Status, Note string }
		json.Unmarshal([]byte(a.body), &s)
		return s.Status, s.Note
	}

	// refused: a forged order, someone else's site, an old one, a wrong token
	cmd, sig := ph.order(phoneOrder{Site: t.site(), Msg: ord.ID, Act: "status", Status: "spremno", Note: "posle 15 h", Code: ord.Code})
	if c, _, _ := act(strings.Replace(cmd, "spremno", "otkazano", 1), sig); c != http.StatusBadRequest {
		return fmt.Errorf("izmenjen nalog je prihvaćen: %d", c)
	}
	if c, _, _ := act(ph.order(phoneOrder{Site: "tudjsajt", Msg: ord.ID, Act: "status", Status: "otkazano"})); c != http.StatusBadRequest {
		return fmt.Errorf("nalog za tuđ sajt: %d", c)
	}
	if c, _, _ := act(ph.order(phoneOrder{Site: t.site(), Msg: ord.ID, Act: "status", Status: "otkazano", T: time.Now().Add(-time.Hour).Unix()})); c != http.StatusBadRequest {
		return fmt.Errorf("star nalog: %d", c)
	}
	if c, _, _ := call("radnja", map[string]string{"token": "pogresan", "cmd": cmd, "sig": sig}); c != http.StatusUnauthorized {
		return fmt.Errorf("pogrešan token: %d", c)
	}
	if st, _ := status(); st != "primljeno" {
		return fmt.Errorf("odbijen nalog je promenio stanje: %s", st)
	}
	// the right one: the customer sees it at once; the same order twice is refused
	if c, m, body := act(cmd, sig); c != 200 || m["applied"] != true {
		return fmt.Errorf("nalog za stanje: %d %s", c, body)
	}
	if st, note := status(); st != "spremno" || note != "posle 15 h" {
		return fmt.Errorf("kupac ne vidi novo stanje odmah: %q %q", st, note)
	}
	if c, _, _ := act(cmd, sig); c != http.StatusBadRequest {
		return errors.New("isti nalog je primljen dvaput")
	}
	// Moba does it: the order's status, and a mail to the customer
	t.owner.phoneSync()
	if s, _ := t.owner.msgs.Get(ord.ID); s.Order == nil || s.Order.Status != "spremno" || s.Order.Note != "posle 15 h" {
		return fmt.Errorf("Moba nije upisala stanje sa telefona: %+v", s.Order)
	}
	// 0.21.1: without a mail account in Moba the phone does not offer a reply, and the gateway refuses one
	mailOf := func() any {
		_, m, _ := call("osvezi", map[string]string{"token": ph.token})
		for _, x := range m["sites"].([]any) {
			if x.(map[string]any)["site"] == t.site() {
				return x.(map[string]any)["mail"]
			}
		}
		return nil
	}
	// 0.24.0: the phone shows the e-mail of the Moba account
	if had, _ := t.g.users.Owner(t.site()); had == "" {
		if _, err := t.g.users.LinkVerified(t.site(), "telefon.nalog@primer.rs", "google", "telefon"); err != nil {
			return err
		}
		defer t.g.users.Unlink(t.site())
	}
	if em, _ := t.g.users.Owner(t.site()); em == "" {
		return errors.New("probni sajt nema nalog sa potvrđenim mejlom")
	} else {
		_, m, _ := call("osvezi", map[string]string{"token": ph.token})
		got := ""
		for _, x := range m["sites"].([]any) {
			if x.(map[string]any)["site"] == t.site() {
				got, _ = x.(map[string]any)["account"].(string)
			}
		}
		if got != em {
			return fmt.Errorf("telefon ne dobija mejl naloga: %q (treba %q)", got, em)
		}
	}
	if v := mailOf(); v != true {
		return fmt.Errorf("telefon ne zna da Moba ima mejl nalog: %v", v)
	}
	t.owner.mu.Lock()
	t.owner.settings.Mail.Enabled = false
	t.owner.mu.Unlock()
	t.owner.phoneSync()
	if v := mailOf(); v != false {
		return fmt.Errorf("telefon misli da Moba može da pošalje odgovor bez mejl naloga: %v", v)
	}
	if mkey == "" {
		return errors.New("telefon nije dobio ključ Mobe za odgovore")
	}
	seal := func(text string) string {
		b, _ := sealForPhone(mkey, []byte(text))
		return b
	}
	if c, _, _ := act(ph.order(phoneOrder{Site: t.site(), Msg: ord.ID, Act: "reply", Enc: seal("bez mejla")})); c != http.StatusBadRequest {
		return fmt.Errorf("odgovor bez mejl naloga je primljen: %d", c)
	}
	t.owner.mu.Lock()
	t.owner.settings.Mail.Enabled = true
	t.owner.mu.Unlock()
	t.owner.phoneSync()
	// a reply from the phone goes from the owner's mail account
	// 0.23.0: a reply in the clear is not taken; a sealed one is, and the gateway never has its text
	if mkey == "" {
		return errors.New("telefon nije dobio ključ Mobe za odgovore")
	}
	if c, _, _ := act(ph.order(phoneOrder{Site: t.site(), Msg: ord.ID, Act: "reply", Text: "ODGOVOR-U-CITLJIVOM"})); c != http.StatusBadRequest {
		return fmt.Errorf("odgovor u čitljivom obliku je primljen: %d", c)
	}
	if c, _, body := act(ph.order(phoneOrder{Site: t.site(), Msg: ord.ID, Act: "reply", Enc: seal("ODGOVOR-SA-TELEFONA")})); c != 200 {
		return fmt.Errorf("nalog za odgovor: %d %s", c, body)
	}
	if b, _ := os.ReadFile(filepath.Join(t.g.dataDir, "telefon-nalozi.json")); bytes.Contains(b, []byte("ODGOVOR-SA-TELEFONA")) {
		return errors.New("kapija čuva odgovor sa telefona čitljiv")
	}
	t.owner.phoneSync()
	mu.Lock()
	sent := strings.Join(mails, "\n")
	mu.Unlock()
	if !strings.Contains(sent, "kupac2@proba.test|ODGOVOR-SA-TELEFONA") {
		return errors.New("odgovor sa telefona nije poslat kupcu")
	}
	if s, _ := t.owner.msgs.Get(ord.ID); len(s.Replies) == 0 || s.Replies[len(s.Replies)-1].Via != "Telefon 2" {
		return errors.New("odgovor sa telefona nije zapisan uz poruku")
	}
	// the phone sees how its orders went
	c, m, _ = call("nalozi", map[string]string{"token": ph.token})
	ok := 0
	for _, x := range m["cmds"].([]any) {
		if x.(map[string]any)["state"] == "ok" {
			ok++
		}
	}
	if c != 200 || ok != 2 {
		return fmt.Errorf("stanje naloga na telefonu: %d %v", c, m)
	}
	// someone puts another key for the phone on the gateway: Moba pinned the first one
	evil := newTestPhone()
	evil.id, evil.token = ph.id, ph.token
	t.g.phones.mu.Lock()
	for _, p := range t.g.phones.phones {
		if p.ID == ph.id {
			p.SignPub = evil.signPub()
		}
	}
	t.g.phones.mu.Unlock()
	if c, _, body := act(evil.order(phoneOrder{Site: t.site(), Msg: ord.ID, Act: "status", Status: "otkazano"})); c != 200 {
		return fmt.Errorf("nalog drugim ključem: %d %s", c, body)
	}
	t.owner.phoneSync()
	if s, _ := t.owner.msgs.Get(ord.ID); s.Order.Status == "otkazano" {
		return errors.New("Moba je izvršila nalog potpisan drugim ključem")
	}
	// unpairing takes the phone's sealed messages with it
	t.g.phones.remove(ph.id, nil)
	if b, _ := os.ReadFile(filepath.Join(t.g.dataDir, "telefon-sanduce.json")); bytes.Contains(b, []byte(ph.id)) {
		return errors.New("sanduče odvezanog telefona je ostalo na kapiji")
	}
	return nil
}
