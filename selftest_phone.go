package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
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

// decryptPush: what the phone's browser does with a Web Push message (RFC 8291).
func decryptPush(body []byte, ua *ecdh.PrivateKey, authSecret []byte) ([]byte, error) {
	if len(body) < 21 {
		return nil, errors.New("kratko")
	}
	salt, rs, idlen := body[:16], binary.BigEndian.Uint32(body[16:20]), int(body[20])
	if rs != 4096 || len(body) < 21+idlen {
		return nil, errors.New("zaglavlje")
	}
	asPub := body[21 : 21+idlen]
	ap, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		return nil, err
	}
	shared, err := ua.ECDH(ap)
	if err != nil {
		return nil, err
	}
	cek, nonce, err := pushKeys(shared, authSecret, salt, ua.PublicKey().Bytes(), asPub)
	if err != nil {
		return nil, err
	}
	blk, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(blk)
	pt, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil {
		return nil, err
	}
	pt = bytes.TrimRight(pt, "\x00")
	if len(pt) == 0 || pt[len(pt)-1] != 2 {
		return nil, errors.New("granica zapisa")
	}
	return pt[:len(pt)-1], nil
}

// phoneFlow (0.18.0): the owner's phone. The panel makes a code (signed for
// every site of the Moba); the phone pairs with it once; every new message of
// the site reaches the phone encrypted for it, with the gateway's VAPID
// signature; the push service cannot read it. Unpairing, a phone that is gone
// (410), the test notification, the phone's check-in and a long message.
func (t *selfTest) phoneFlow() error {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	authSecret := make([]byte, 16)
	rand.Read(authSecret)
	var mu sync.Mutex
	var got []PhoneMsg
	var bad []string
	push := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/nestao" {
			w.WriteHeader(http.StatusGone)
			return
		}
		auth := r.Header.Get("Authorization")
		tk, k := "", ""
		for _, part := range strings.Split(strings.TrimPrefix(auth, "vapid "), ",") {
			part = strings.TrimSpace(part)
			if v, ok := strings.CutPrefix(part, "t="); ok {
				tk = v
			}
			if v, ok := strings.CutPrefix(part, "k="); ok {
				k = v
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if err := verifyVapid(tk, k, "https://"+r.Host); err != nil || k != t.g.phones.vapidPublic() {
			bad = append(bad, fmt.Sprintf("vapid: %v", err))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Content-Encoding") != "aes128gcm" || r.Header.Get("TTL") == "" || len(b) > 4096 {
			bad = append(bad, "zaglavlja ili veličina: "+r.Header.Get("Content-Encoding"))
		}
		if bytes.Contains(b, []byte("TELEFON-PORUKA")) {
			bad = append(bad, "usluga vidi sadržaj")
		}
		pt, err := decryptPush(b, ua, authSecret)
		if err != nil {
			bad = append(bad, "dešifrovanje: "+err.Error())
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var m PhoneMsg
		json.Unmarshal(pt, &m)
		got = append(got, m)
		w.WriteHeader(http.StatusCreated)
	}))
	defer push.Close()
	oldC, oldOK := pushClient, pushHostOK
	pushClient = push.Client()
	pushHostOK = func(h string) bool { return h == "127.0.0.1" }
	defer func() { pushClient, pushHostOK = oldC, oldOK }()
	snapshot := func() ([]PhoneMsg, []string) {
		mu.Lock()
		defer mu.Unlock()
		return append([]PhoneMsg(nil), got...), append([]string(nil), bad...)
	}

	panel := func(method, body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		t.owner.apiPhone(w, httptest.NewRequest(method, "/api/telefon", strings.NewReader(body)))
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		if w.Code != 200 && m == nil {
			m = map[string]any{"err": strings.TrimSpace(w.Body.String())}
		}
		return w.Code, m
	}
	phone := func(what string, v map[string]string) (int, map[string]any) {
		b, _ := json.Marshal(v)
		resp, err := stClient.Post(t.gwURL+"/_moba/telefon/"+what, "application/json", bytes.NewReader(b))
		if err != nil {
			return 0, nil
		}
		defer resp.Body.Close()
		var m map[string]any
		json.NewDecoder(resp.Body).Decode(&m)
		return resp.StatusCode, m
	}
	pub := base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes())
	sec := base64.RawURLEncoding.EncodeToString(authSecret)

	// the panel: a code, an address with it, and its QR code
	code, m := panel(http.MethodPost, `{"action":"pair"}`)
	kod, _ := m["code"].(string)
	if code != 200 || len(kod) != 8 || !strings.Contains(fmt.Sprint(m["url"]), "/telefon/?kod="+kod) || !strings.HasPrefix(fmt.Sprint(m["qr"]), "<svg") {
		return fmt.Errorf("kod za telefon: %d %v", code, m)
	}
	// a key the phone gives its push service
	if resp, err := stClient.Get(t.gwURL + "/_moba/telefon/kljuc"); err != nil {
		return err
	} else {
		var kk map[string]string
		json.NewDecoder(resp.Body).Decode(&kk)
		resp.Body.Close()
		if raw, _ := base64.RawURLEncoding.DecodeString(kk["key"]); len(raw) != 65 {
			return fmt.Errorf("javni ključ: %q", kk["key"])
		}
	}
	sub := func(path, code string) map[string]string {
		return map[string]string{"code": code, "name": "Telefon za probu", "endpoint": push.URL + path, "p256dh": pub, "auth": sec}
	}
	if c, _ := phone("upari", sub("/a", "ABCD2345")); c != http.StatusForbidden {
		return fmt.Errorf("pogrešan kod: %d", c)
	}
	bogus := sub("/a", kod)
	bogus["endpoint"] = "https://zli.primer/push"
	if c, _ := phone("upari", bogus); c != http.StatusForbidden {
		return fmt.Errorf("nepoznata usluga za obaveštenja: %d", c)
	}
	c2, pm := phone("upari", sub("/a", strings.ToLower(kod[:4])+"-"+strings.ToLower(kod[4:])))
	tok, _ := pm["token"].(string)
	if c2 != 200 || tok == "" || !strings.Contains(fmt.Sprint(pm["sites"]), t.site()) {
		return fmt.Errorf("uparivanje: %d %v", c2, pm)
	}
	if c, _ := phone("upari", sub("/b", kod)); c != http.StatusForbidden {
		return errors.New("isti kod je upotrebljen dvaput")
	}
	if b, _ := os.ReadFile(filepath.Join(t.g.dataDir, "telefoni.json")); bytes.Contains(b, []byte(tok)) {
		return errors.New("token telefona je sačuvan na kapiji")
	}

	// a message of the site reaches the phone, encrypted for it
	before := len(got)
	a, err := t.visit("POST", t.site(), "/_forms/kontakt", formBody(url.Values{"ime": {"Mila"}, "telefon": {"064 123 4567"}, "poruka": {"TELEFON-PORUKA"}}), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil || a.code >= 400 {
		return fmt.Errorf("forma: %v %d", err, a.code)
	}
	if err := until(10*time.Second, "poruka na telefonu", func() bool { g, _ := snapshot(); return len(g) > before }); err != nil {
		_, b := snapshot()
		return fmt.Errorf("%v %v", err, b)
	}
	g, b := snapshot()
	if len(b) > 0 {
		return fmt.Errorf("usluga za obaveštenja: %v", b)
	}
	last := g[len(g)-1]
	if last.T != "msg" || last.Site != t.site() || last.Kind != "poruka" || last.Form != "kontakt" || last.ID == "" || fmt.Sprint(last.Fields["poruka"]) != "[TELEFON-PORUKA]" || last.Host == "" {
		return fmt.Errorf("poruka na telefonu: %+v", last)
	}
	// the panel lists it; the test notification
	if c, m := panel(http.MethodGet, ""); c != 200 || !strings.Contains(fmt.Sprint(m["phones"]), "Telefon za probu") || !strings.Contains(fmt.Sprint(m["phones"]), "sent:1") {
		return fmt.Errorf("spisak telefona: %d %v", c, m)
	}
	if c, m := panel(http.MethodPost, `{"action":"test"}`); c != 200 || m["sent"] != float64(1) {
		return fmt.Errorf("probno obaveštenje: %d %v", c, m)
	}
	if err := until(5*time.Second, "probno obaveštenje", func() bool { g, _ := snapshot(); return g[len(g)-1].T == "test" }); err != nil {
		return err
	}
	// the phone checks in; a wrong token does not
	if c, m := phone("osvezi", map[string]string{"token": tok}); c != 200 || !strings.Contains(fmt.Sprint(m["sites"]), t.site()) {
		return fmt.Errorf("javljanje telefona: %d %v", c, m)
	}
	if c, _ := phone("osvezi", map[string]string{"token": "pogresan"}); c != http.StatusUnauthorized {
		return fmt.Errorf("pogrešan token: %d", c)
	}
	// unpairing in the panel: nothing more reaches the phone
	var id string
	t.g.phones.mu.Lock()
	for _, p := range t.g.phones.phones {
		id = p.ID
	}
	t.g.phones.mu.Unlock()
	if c, _ := panel(http.MethodPost, `{"action":"remove","id":"`+id+`"}`); c != 200 {
		return fmt.Errorf("odvezivanje: %d", c)
	}
	if c, _ := phone("osvezi", map[string]string{"token": tok}); c != http.StatusUnauthorized {
		return errors.New("odvezan telefon se i dalje javlja")
	}
	n0 := len(got)
	t.visit("POST", t.site(), "/_forms/kontakt", formBody(url.Values{"ime": {"Posle"}}), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	time.Sleep(700 * time.Millisecond)
	if g, _ := snapshot(); len(g) != n0 {
		return errors.New("odvezan telefon i dalje dobija poruke")
	}
	// a phone the push service no longer knows (410) is removed
	_, m = panel(http.MethodPost, `{"action":"pair"}`)
	if c, _ := phone("upari", sub("/nestao", fmt.Sprint(m["code"]))); c != 200 {
		return errors.New("drugi telefon")
	}
	t.visit("POST", t.site(), "/_forms/kontakt", formBody(url.Values{"ime": {"Nestao"}}), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err := until(5*time.Second, "nestali telefon uklonjen", func() bool { return len(t.g.phones.forSite(t.site())) == 0 }); err != nil {
		return err
	}
	// a phone that unpairs itself
	_, m = panel(http.MethodPost, `{"action":"pair"}`)
	_, pm = phone("upari", sub("/c", fmt.Sprint(m["code"])))
	if c, _ := phone("odjavi", map[string]string{"token": fmt.Sprint(pm["token"])}); c != 200 || len(t.g.phones.forSite(t.site())) != 0 {
		return errors.New("odjava sa telefona")
	}
	return nil
}

// phoneParts (0.18.0): the encryption both ways, a long message shortened to
// fit, a removed site, the check of push addresses.
func (t *selfTest) phoneParts() error {
	// 0.38.0: a site of the same Moba not published yet does not stop the phone for the others
	fresh, err := loadOrCreateIdentity(filepath.Join(t.root, "neobjavljen"))
	if err != nil {
		return err
	}
	ask := func(ids ...*Identity) int {
		var reqs []OwnerReq
		for _, id := range ids {
			reqs = append(reqs, signOwnerReqWhat(id, "phone-list:", time.Now().Unix()))
		}
		b, _ := json.Marshal(map[string]any{"action": "list", "reqs": reqs})
		resp, err := stClient.Post(t.gwURL+"/_moba/api/owner/phone", "application/json", bytes.NewReader(b))
		if err != nil {
			return 0
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := ask(t.owner.id, fresh); c != 200 {
		return fmt.Errorf("telefon sa jednim neobjavljenim sajtom: %d", c)
	}
	if c := ask(fresh); c != http.StatusConflict {
		return fmt.Errorf("telefon samo za neobjavljen sajt: %d", c)
	}
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	sec := make([]byte, 16)
	rand.Read(sec)
	plain := []byte(`{"t":"msg","f":{"ime":["Đorđe Šćepanović"]}}`)
	ct, err := encryptPush(plain, base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(sec))
	if err != nil {
		return err
	}
	if back, err := decryptPush(ct, ua, sec); err != nil || !bytes.Equal(back, plain) {
		return fmt.Errorf("šifrovanje: %v %q", err, back)
	}
	ct[len(ct)-1] ^= 1
	if _, err := decryptPush(ct, ua, sec); err == nil {
		return errors.New("izmenjena poruka je prošla")
	}
	// a long message: shortened, never over the limit, the order of fields kept
	long := Submission{ID: "x", Site: "s", Form: "porudzbina", Time: 1, Order: &OrderRef{Key: "K1"}, Fields: map[string][]string{"ime": {"Ana"}, "napomena": {strings.Repeat("š", 5000)}, "z": {strings.Repeat("a", 2000)}}}
	pm := phoneMsgOf(long, "s.mobaweb.rs")
	b, _ := json.Marshal(pm)
	if len(b) > pushPlainLimit || !pm.Cut || pm.Kind != "porudzbina" || pm.Code != "K1" || fmt.Sprint(pm.Fields["ime"]) != "[Ana]" {
		return fmt.Errorf("duga poruka: %d bajtova, %+v", len(b), pm.Cut)
	}
	many := Submission{Fields: map[string][]string{}}
	for i := 0; i < 200; i++ {
		many.Fields[fmt.Sprintf("polje%03d", i)] = []string{strings.Repeat("x", 100)}
	}
	if pm := phoneMsgOf(many, ""); !pm.Cut || len(pm.Fields) == 0 || len(pm.Fields) == 200 || pm.Fields["polje000"] == nil {
		return fmt.Errorf("mnogo polja: %d", len(pm.Fields))
	} else if b, _ := json.Marshal(pm); len(b) > pushPlainLimit {
		return fmt.Errorf("mnogo polja: %d bajtova", len(b))
	}
	if pm := phoneMsgOf(Submission{Booking: &BookingRef{Label: "pet 10:00", Cancelled: "kupac"}}, ""); pm.Kind != "otkazano" || pm.Slot != "pet 10:00" {
		return fmt.Errorf("otkazana rezervacija: %+v", pm)
	}
	if pm := phoneMsgOf(Submission{Fields: map[string][]string{"a": {"b"}}}, ""); pm.Cut || pm.Kind != "poruka" {
		return errors.New("kratka poruka je skraćena")
	}
	// push addresses: only known services, https
	for ep, ok := range map[string]bool{"https://fcm.googleapis.com/fcm/send/x": true, "https://web.push.apple.com/abc": true, "https://updates.push.services.mozilla.com/wpush/v2/x": true, "https://wns2-am3p.notify.windows.com/w/?token=x": true, "http://fcm.googleapis.com/x": false, "https://fcm.googleapis.com.zli.rs/x": false, "https://127.0.0.1/x": false, "https://zli.rs/?h=fcm.googleapis.com": false} {
		key := base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes())
		if (validSub(ep, key, base64.RawURLEncoding.EncodeToString(sec)) == nil) != ok {
			return fmt.Errorf("adresa za obaveštenja %s: %v", ep, !ok)
		}
	}
	if validSub("https://fcm.googleapis.com/x", "AAAA", base64.RawURLEncoding.EncodeToString(sec)) == nil || validSub("https://fcm.googleapis.com/x", base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()), "AAAA") == nil {
		return errors.New("loši ključevi telefona")
	}
	if normCode(" abcd-efgh ") != "ABCDEFGH" {
		return errors.New("normCode")
	}
	// a removed site: the phone keeps its other sites, a phone without sites goes
	dir := filepath.Join(t.root, "telefoni")
	os.MkdirAll(dir, 0o700)
	ps := openPhones(dir)
	ps.phones = []*Phone{{ID: "1", Sites: []string{"a", "b"}}, {ID: "2", Sites: []string{"a"}}}
	if ok, _ := ps.remove("2", []string{"b"}); ok {
		return errors.New("vlasnik sajta b je odvezao telefon sajta a")
	}
	ps.dropSite("a")
	if len(ps.phones) != 1 || fmt.Sprint(ps.phones[0].Sites) != "[b]" {
		return fmt.Errorf("uklonjen sajt: %+v", ps.phones)
	}
	// the gateway's key stays the same after a restart
	k1 := ps.vapidPublic()
	if k2 := openPhones(dir).vapidPublic(); k1 == "" || k1 != k2 {
		return errors.New("ključ kapije se promenio posle ponovnog pokretanja")
	}
	if st, err := os.Stat(filepath.Join(dir, "telefoni-vapid.pem")); err != nil || st.Mode().Perm() != 0o600 {
		return errors.New("ključ kapije nije zaštićen")
	}
	// too many tries with a wrong code
	ps2 := openPhones(dir)
	for i := 0; i < 10; i++ {
		ps2.tries.Allow("1.2.3.4")
	}
	if ps2.tries.Allow("1.2.3.4") {
		return errors.New("neograničeni pokušaji koda")
	}
	return nil
}
