package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The owner's phone (0.18.0). The page mobaweb.net/telefon is added to the
// phone's home screen (a web app, no app store); in it the owner enters the
// code the panel shows (Ovaj računar → Telefon) and allows notifications. From
// then on the gateway sends every new message, order and booking of the
// owner's sites to the phone at the moment it arrives, also when the computer
// is off: as Web Push (RFC 8030), encrypted for the phone (RFC 8291), so the
// push service (Google, Apple, Mozilla) carries it without being able to read
// it. The gateway reads a message only when it receives it, as before; the
// phone keeps the messages only on the phone, and Moba still gets every
// message as before. The gateway keeps per phone: its push address, its keys,
// the sites, a name and the hash of the phone's own token.

const (
	phonePairTTL   = 10 * time.Minute
	phonesPerSite  = 10
	pushPlainLimit = 3000 // bytes of JSON; Web Push carries at most 4096 with the encryption
	phoneCodeChars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// Phone: one paired phone (one browser on it).
type Phone struct {
	ID        string   `json:"id"`
	TokenHash string   `json:"token"` // sha256 of the phone's token (the phone has the token)
	Name      string   `json:"name"`
	Sites     []string `json:"sites"`
	Endpoint  string   `json:"endpoint"`
	P256dh    string   `json:"p256dh"`
	Auth      string   `json:"auth"`
	Created   int64    `json:"created"`
	Seen      int64    `json:"seen,omitempty"` // last time the phone checked in
	Sent      int      `json:"sent,omitempty"`
	LastErr   string   `json:"err,omitempty"`
	SignPub   string   `json:"sign,omitempty"`   // 0.21.0: the phone's key for its orders (ECDSA P-256)
	BoxPub    string   `json:"box,omitempty"`    // 0.21.0: the phone's key for sealed messages (ECDH P-256)
	Seeded    []string `json:"seeded,omitempty"` // sites whose Moba already sealed its last messages for the phone
}

type phoneOffer struct {
	sites []string
	exp   time.Time
}

type phoneStore struct {
	mu     sync.Mutex
	file   string
	keyF   string
	vapid  *ecdsa.PrivateKey
	phones []*Phone
	offers map[string]phoneOffer
	tries  *rateLimiter
	x      *phoneExtra // 0.21.0, phones2.go
}

var (
	// replaceable in the self-test (a local push service)
	pushClient = &http.Client{Timeout: 15 * time.Second}
	pushHostOK = func(h string) bool {
		h = strings.ToLower(h)
		for _, s := range []string{"fcm.googleapis.com", "android.googleapis.com", "updates.push.services.mozilla.com", "push.services.mozilla.com", "web.push.apple.com"} {
			if h == s {
				return true
			}
		}
		return strings.HasSuffix(h, ".push.apple.com") || strings.HasSuffix(h, ".notify.windows.com")
	}
	pushContact = "mailto:mobaweb.admin@gmail.com"
)

func openPhones(dataDir string) *phoneStore {
	ps := &phoneStore{file: filepath.Join(dataDir, "telefoni.json"), keyF: filepath.Join(dataDir, "telefoni-vapid.pem"), offers: map[string]phoneOffer{}, tries: newRateLimiter(10, 10*time.Minute)}
	loadJSON(ps.file, &ps.phones) // a damaged file is kept and not written over (corrupt.go)
	if b, err := os.ReadFile(ps.keyF); err == nil {
		if blk, _ := pem.Decode(b); blk != nil {
			if k, err := x509.ParsePKCS8PrivateKey(blk.Bytes); err == nil {
				ps.vapid, _ = k.(*ecdsa.PrivateKey)
			}
		}
	}
	if ps.vapid == nil {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err == nil {
			if der, err := x509.MarshalPKCS8PrivateKey(k); err == nil {
				os.WriteFile(ps.keyF, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600)
			}
			ps.vapid = k
		}
	}
	return ps
}

func (ps *phoneStore) saveLocked() error {
	return writeJSONFile(ps.file, ps.phones) // durable; not over a damaged file
}

// vapidPublic: the gateway's public key (uncompressed P-256, base64url) that
// the phone gives its push service, so only this gateway can send to it.
func (ps *phoneStore) vapidPublic() string {
	k, err := ps.vapid.PublicKey.ECDH()
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(k.Bytes())
}

func phoneToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte("moba-telefon\n" + t))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

func newPhoneCode() string {
	b := make([]byte, 8)
	rand.Read(b)
	var s strings.Builder
	for _, x := range b {
		s.WriteByte(phoneCodeChars[int(x)%len(phoneCodeChars)])
	}
	return s.String()
}

// normCode: what the owner typed ("abcd efgh", "ABCD-EFGH") as the code.
func normCode(c string) string {
	var s strings.Builder
	for _, r := range strings.ToUpper(c) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			s.WriteRune(r)
		}
	}
	return s.String()
}

func (ps *phoneStore) offer(sites []string) (string, time.Time) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	now := time.Now()
	for c, o := range ps.offers {
		if now.After(o.exp) {
			delete(ps.offers, c)
		}
	}
	code := newPhoneCode()
	exp := now.Add(phonePairTTL)
	ps.offers[code] = phoneOffer{sites: sites, exp: exp}
	return code, exp
}

func validSub(endpoint, p256dh, auth string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(endpoint) > 1000 || !pushHostOK(u.Hostname()) {
		return errors.New(tr("adresa za obaveštenja nije od poznate usluge", "the notification address is not from a known service"))
	}
	k, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(p256dh, "="))
	if err != nil {
		return errors.New("p256dh")
	}
	if _, err := ecdh.P256().NewPublicKey(k); err != nil {
		return errors.New("p256dh")
	}
	if a, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(auth, "=")); err != nil || len(a) != 16 {
		return errors.New("auth")
	}
	return nil
}

// pair: the phone sends the code and its push subscription; it gets its id and token.
func (ps *phoneStore) pair(code, name, endpoint, p256dh, auth, sign, box string) (*Phone, string, error) {
	if err := validSub(endpoint, p256dh, auth); err != nil {
		return nil, "", err
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	o, ok := ps.offers[normCode(code)]
	if !ok || time.Now().After(o.exp) {
		return nil, "", errors.New(tr("kod nije ispravan ili je istekao; u Mobi napravi novi", "the code is wrong or has expired; make a new one in Moba"))
	}
	for _, s := range o.sites {
		n := 0
		for _, p := range ps.phones {
			if contains(p.Sites, s) {
				n++
			}
		}
		if n >= phonesPerSite {
			return nil, "", fmt.Errorf(tr("sajt već ima %d povezanih telefona; odveži neki u Mobi", "the site already has %d paired phones; unpair one in Moba"), phonesPerSite)
		}
	}
	// the same browser again: the old pairing goes
	var kept []*Phone
	for _, p := range ps.phones {
		if p.Endpoint != endpoint {
			kept = append(kept, p)
		}
	}
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 60 {
		name = string([]rune(name)[:60])
	}
	if name == "" {
		name = tr("Telefon", "Phone")
	}
	tok := phoneToken()
	p := &Phone{ID: newMsgID(), TokenHash: hashToken(tok), Name: name, Sites: append([]string(nil), o.sites...), Endpoint: endpoint, P256dh: p256dh, Auth: auth, SignPub: sign, BoxPub: box, Created: time.Now().Unix(), Seen: time.Now().Unix()}
	// 0.23.0: saved first, and only then the phone is paired and the code used up;
	// a failed save changes nothing (revision 1. 12., 2.4)
	old := ps.phones
	ps.phones = append(kept, p)
	if err := ps.saveLocked(); err != nil {
		ps.phones = old
		return nil, "", errors.New(tr("kapija trenutno ne može da sačuva telefon; pokušaj ponovo za nekoliko minuta", "the gateway cannot save the phone right now; try again in a few minutes"))
	}
	delete(ps.offers, normCode(code))
	return p, tok, nil
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (ps *phoneStore) byToken(tok string) *Phone {
	if tok == "" {
		return nil
	}
	h := hashToken(tok)
	for _, p := range ps.phones {
		if p.TokenHash == h {
			return p
		}
	}
	return nil
}

// forSite: copies of the phones that get the messages of a site.
func (ps *phoneStore) forSite(site string) []Phone {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	var out []Phone
	for _, p := range ps.phones {
		if contains(p.Sites, site) {
			out = append(out, *p)
		}
	}
	return out
}

// remove: unpair a phone. 0.23.0: saved first; when that fails the phone stays
// (and the error says so) rather than coming back after a restart.
func (ps *phoneStore) remove(id string, sites []string) (bool, error) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for i, p := range ps.phones {
		if p.ID == id && (sites == nil || overlaps(p.Sites, sites)) {
			old := ps.phones
			ps.phones = append(append([]*Phone(nil), old[:i]...), old[i+1:]...)
			if err := ps.saveLocked(); err != nil {
				ps.phones = old
				return false, err
			}
			ps.pruneLocked() // its sealed messages and orders go too
			x := ps.extra()
			if err := writeJSONFile(x.boxF, x.box); err != nil {
				log.Printf("telefon %s: sanduče nije očišćeno: %v", id, err)
			}
			if err := writeJSONFile(x.cmdF, x.cmds); err != nil {
				log.Printf("telefon %s: nalozi nisu očišćeni: %v", id, err)
			}
			return true, nil
		}
	}
	return false, nil
}

func overlaps(a, b []string) bool {
	for _, x := range a {
		if contains(b, x) {
			return true
		}
	}
	return false
}

// dropSite: a removed site no longer sends to phones; a phone left without sites goes.
func (ps *phoneStore) dropSite(site string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	kept := ps.phones[:0]
	for _, p := range ps.phones {
		var s []string
		for _, x := range p.Sites {
			if x != site {
				s = append(s, x)
			}
		}
		p.Sites = s
		if len(s) > 0 {
			kept = append(kept, p)
		}
	}
	ps.phones = kept
	ps.saveLocked()
}

func (ps *phoneStore) noted(id string, err error, gone bool) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for i, p := range ps.phones {
		if p.ID != id {
			continue
		}
		if gone {
			ps.phones = append(ps.phones[:i], ps.phones[i+1:]...)
		} else if err != nil {
			p.LastErr = err.Error()
		} else {
			p.Sent++
			p.LastErr = ""
		}
		ps.saveLocked()
		return
	}
}

// ---------------------------------------------------------------- Web Push

// encryptPush: RFC 8291 (aes128gcm, RFC 8188) for one phone: salt | record
// size | the gateway's one-time public key | the encrypted message.
func encryptPush(plain []byte, p256dh, auth string) ([]byte, error) {
	uaRaw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(p256dh, "="))
	if err != nil {
		return nil, err
	}
	authSecret, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(auth, "="))
	if err != nil {
		return nil, err
	}
	ua, err := ecdh.P256().NewPublicKey(uaRaw)
	if err != nil {
		return nil, err
	}
	as, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := as.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPub := as.PublicKey().Bytes()
	salt := make([]byte, 16)
	rand.Read(salt)
	cek, nonce, err := pushKeys(shared, authSecret, salt, uaRaw, asPub)
	if err != nil {
		return nil, err
	}
	blk, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	rec := append(append([]byte(nil), plain...), 2) // the last (only) record
	ct := gcm.Seal(nil, nonce, rec, nil)
	var out bytes.Buffer
	out.Write(salt)
	binary.Write(&out, binary.BigEndian, uint32(4096))
	if len(asPub) != 65 {
		return nil, errors.New("ključ")
	}
	out.WriteByte(65) // the length of the uncompressed P-256 key
	out.Write(asPub)
	out.Write(ct)
	return out.Bytes(), nil
}

// pushKeys: the content key and nonce of RFC 8291 section 3.4.
func pushKeys(shared, authSecret, salt, uaPub, asPub []byte) (cek, nonce []byte, err error) {
	prkKey, err := hkdf.Extract(sha256.New, shared, authSecret)
	if err != nil {
		return nil, nil, err
	}
	info := "WebPush: info\x00" + string(uaPub) + string(asPub)
	ikm, err := hkdf.Expand(sha256.New, prkKey, info, 32)
	if err != nil {
		return nil, nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, nil, err
	}
	if cek, err = hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16); err != nil {
		return nil, nil, err
	}
	nonce, err = hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	return cek, nonce, err
}

// vapidJWT: RFC 8292, signed by the gateway, for the push service of the endpoint.
func vapidJWT(k *ecdsa.PrivateKey, endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	head := enc.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, _ := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": pushContact})
	signing := head + "." + enc.EncodeToString(claims)
	h := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, k, h[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signing + "." + enc.EncodeToString(sig), nil
}

// verifyVapid: for the self-test (and for reading the code): the token's
// signature with the public key, and its audience.
func verifyVapid(tok, pubB64, aud string) error {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return errors.New("jwt")
	}
	raw, err := base64.RawURLEncoding.DecodeString(pubB64)
	if err != nil || len(raw) != 65 {
		return errors.New("ključ")
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
	if err != nil {
		return err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return errors.New("potpis")
	}
	h := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(pub, h[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return errors.New("potpis nije ispravan")
	}
	cb, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
	}
	json.Unmarshal(cb, &c)
	if c.Aud != aud || c.Exp < time.Now().Unix() {
		return fmt.Errorf("aud %q", c.Aud)
	}
	return nil
}

// sendPush: one message to one phone. gone = the push service says the phone
// is no longer there (404, 410): the pairing goes.
func (ps *phoneStore) sendPush(p Phone, plain []byte, urgent bool) (gone bool, err error) {
	if u, e := url.Parse(p.Endpoint); e != nil || !pushHostOK(u.Hostname()) || u.Scheme != "https" {
		return false, errors.New("adresa")
	}
	body, err := encryptPush(plain, p.P256dh, p.Auth)
	if err != nil {
		return false, err
	}
	jwt, err := vapidJWT(ps.vapid, p.Endpoint, time.Now())
	if err != nil {
		return false, err
	}
	req, err := http.NewRequest(http.MethodPost, p.Endpoint, bytes.NewReader(body)) // #nosec G704 -- adresa usluge za obaveštenja sa spiska poznatih (pushHostOK)
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Authorization", "vapid t="+jwt+", k="+ps.vapidPublic())
	if urgent {
		req.Header.Set("Urgency", "high")
	}
	resp, err := pushClient.Do(req) // #nosec G704 -- adresa usluge za obaveštenja sa spiska poznatih (pushHostOK)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return true, fmt.Errorf("usluga: %d", resp.StatusCode)
	case resp.StatusCode >= 300:
		return false, fmt.Errorf("usluga za obaveštenja: %d", resp.StatusCode)
	}
	return false, nil
}

// PhoneMsg: what the phone gets about one message (short names: the size counts).
type PhoneMsg struct {
	T      string              `json:"t"` // "msg", "test"
	Site   string              `json:"site"`
	Host   string              `json:"host,omitempty"`
	ID     string              `json:"id,omitempty"`
	Time   int64               `json:"time"`
	Kind   string              `json:"kind,omitempty"` // poruka, porudzbina, rezervacija, otkazano, podaci
	Form   string              `json:"form,omitempty"`
	Page   string              `json:"page,omitempty"`
	Fields map[string][]string `json:"f,omitempty"`
	Slot   string              `json:"slot,omitempty"` // a booking's time, as the visitor saw it
	Code   string              `json:"code,omitempty"`
	Cut    bool                `json:"cut,omitempty"`    // shortened: the whole message is in Moba
	St     string              `json:"st,omitempty"`     // 0.21.0: the order's status
	Old    bool                `json:"old,omitempty"`    // 0.21.0: from before the phone was paired (sealed by Moba)
	Sealed bool                `json:"sealed,omitempty"` // 0.30.0: sealed in the visitor's browser; the fields come in the phone's box
}

func phoneMsgOf(sub Submission, host string) PhoneMsg {
	m := PhoneMsg{T: "msg", Site: sub.Site, Host: host, ID: sub.ID, Time: sub.Time, Form: sub.Form, Page: sub.Page, Kind: "poruka", Fields: map[string][]string{}}
	switch {
	case sub.Booking != nil && sub.Booking.Cancelled != "":
		m.Kind, m.Slot = "otkazano", sub.Booking.Label
	case sub.Booking != nil:
		m.Kind, m.Slot = "rezervacija", sub.Booking.Label
	case sub.Order != nil:
		m.Kind = "porudzbina"
		m.Code = sub.Order.Key
		m.St = sub.Order.Status
		if m.St == "" {
			m.St = "primljeno"
		}
	case sub.Collection != "":
		m.Kind = "podaci"
	}
	keys := make([]string, 0, len(sub.Fields))
	for k := range sub.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		m.Fields[k] = sub.Fields[k]
	}
	// to fit: long values are shortened, then fields from the end go
	fit := func() bool { b, _ := json.Marshal(m); return len(b) <= pushPlainLimit }
	for limit := 600; !fit() && limit >= 60; limit /= 2 {
		for k, vs := range m.Fields {
			for i, v := range vs {
				if utf8.RuneCountInString(v) > limit {
					vs[i] = string([]rune(v)[:limit]) + "…"
					m.Cut = true
				}
			}
			m.Fields[k] = vs
		}
	}
	for i := len(keys) - 1; i >= 0 && !fit(); i-- {
		delete(m.Fields, keys[i])
		m.Cut = true
	}
	return m
}

// notifyPhones: a new message of a site goes to the owner's phones (in the background).
func (g *Gateway) notifyPhones(sub Submission) {
	if g.phones == nil || sub.Spam {
		return
	}
	ph := g.phones.forSite(sub.Site)
	if len(ph) == 0 {
		return
	}
	plain, _ := json.Marshal(phoneMsgOf(sub, hostOf(g.siteURL(sub.Site))))
	for _, p := range ph {
		// 0.23.0: first kept sealed (for a phone that misses the notification),
		// then sent: a notification never goes out for a message the phone
		// could not fetch later (revision 1. 12., 2.4)
		if err := g.phones.keep(p, sub.ID, sub.Time, plain); err != nil {
			log.Printf("telefon %s (%s): poruka nije sačuvana za kasnije preuzimanje: %v", p.ID, sub.Site, err)
		}
		gone, err := g.phones.sendPush(p, plain, true)
		g.phones.noted(p.ID, err, gone)
		if err != nil {
			log.Printf("telefon %s (%s): %v", p.ID, sub.Site, err)
		}
	}
}

func hostOf(u string) string {
	if x, err := url.Parse(u); err == nil && x.Host != "" {
		return x.Host + strings.TrimSuffix(x.Path, "/")
	}
	return u
}

// ---------------------------------------------------------------- HTTP

// POST /_moba/api/owner/phone: the owner's Moba (signed for each of its sites):
// pair (a code for the phone), list, remove, test.
func (g *Gateway) handleOwnerPhone(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string     `json:"action"`
		ID     string     `json:"id,omitempty"`
		Reqs   []OwnerReq `json:"reqs"`
		Items  []BoxItem  `json:"items,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil || len(req.Reqs) == 0 || len(req.Reqs) > maxSitesPerMoba {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	var sites []string
	for _, o := range req.Reqs {
		site, err := verifyOwnerReq(o, "phone-"+req.Action+":"+req.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		if g.store.Get(site) == nil { // 0.38.0: a site of the same Moba not published yet does not stop the others
			continue
		}
		sites = append(sites, site)
	}
	if len(sites) == 0 {
		http.Error(w, tr("sajt još nije objavljen na kapiji", "the site is not published on the gateway yet"), http.StatusConflict)
		return
	}
	switch req.Action {
	case "cmds", "ack", "seed":
		g.ownerPhone2(w, req.Action, req.ID, sites, req.Items)
	case "pair":
		code, exp := g.phones.offer(sites)
		writeJSON(w, map[string]any{"code": code, "exp": exp.Unix(), "url": g.getBase() + "/telefon/?kod=" + code})
	case "list":
		g.phones.mu.Lock()
		var out []map[string]any
		for _, p := range g.phones.phones {
			if overlaps(p.Sites, sites) {
				out = append(out, map[string]any{"id": p.ID, "name": p.Name, "sites": p.Sites, "created": p.Created, "seen": p.Seen, "sent": p.Sent, "err": p.LastErr})
			}
		}
		g.phones.mu.Unlock()
		writeJSON(w, map[string]any{"phones": out})
	case "remove":
		ok, err := g.phones.remove(req.ID, sites)
		if err != nil {
			http.Error(w, tr("kapija trenutno ne može da sačuva izmenu; pokušaj ponovo", "the gateway cannot save the change right now; try again"), http.StatusServiceUnavailable)
			return
		}
		if !ok {
			http.Error(w, tr("nema takvog telefona", "no such phone"), http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	case "test":
		sent := 0
		seen := map[string]bool{}
		for _, s := range sites {
			for _, p := range g.phones.forSite(s) {
				if seen[p.ID] {
					continue
				}
				seen[p.ID] = true
				plain, _ := json.Marshal(PhoneMsg{T: "test", Site: s, Host: hostOf(g.siteURL(s)), Time: time.Now().Unix()})
				gone, err := g.phones.sendPush(p, plain, true)
				g.phones.noted(p.ID, err, gone)
				if err == nil {
					sent++
				}
			}
		}
		writeJSON(w, map[string]any{"sent": sent, "phones": len(seen)})
	default:
		http.Error(w, "nepoznata radnja", http.StatusBadRequest)
	}
}

// /_moba/telefon/…: the app on the phone.
func (g *Gateway) handlePhoneApp(w http.ResponseWriter, r *http.Request, what string) {
	w.Header().Set("Cache-Control", "no-store")
	if what == "kljuc" {
		writeJSON(w, map[string]any{"key": g.phones.vapidPublic()})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req phoneAppReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 128<<10)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	sitesOut := func(p *Phone) []map[string]any {
		var out []map[string]any
		for _, s := range p.Sites {
			// 0.21.1: "mail": the site's Moba has a mail account, so a reply from the phone can go
			// 0.24.0: "account": the e-mail of the Moba account the site belongs to (shown in the app's header)
			acc, _ := g.users.Owner(s)
			out = append(out, map[string]any{"site": s, "host": hostOf(g.siteURL(s)), "mail": g.phones.mailReady(s), "account": acc})
		}
		return out
	}
	switch what {
	case "upari":
		if !g.phones.tries.Allow(g.clientIP(r)) {
			w.Header().Set("Retry-After", "600")
			http.Error(w, tr("previše pokušaja; probaj za 10 minuta", "too many tries; try again in 10 minutes"), http.StatusTooManyRequests)
			return
		}
		if req.Sign != "" || req.Box != "" {
			if err := validPhoneKeys(req.Sign, req.Box); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		p, tok, err := g.phones.pair(req.Code, req.Name, req.Endpoint, req.P256dh, req.Auth, req.Sign, req.Box)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		log.Printf("telefon povezan: %s (%s)", p.Name, strings.Join(p.Sites, ", "))
		writeJSON(w, map[string]any{"id": p.ID, "token": tok, "sites": sitesOut(p)})
	case "osvezi", "odjavi":
		g.phones.mu.Lock()
		p := g.phones.byToken(req.Token)
		if p == nil {
			g.phones.mu.Unlock()
			http.Error(w, tr("ovaj telefon više nije povezan; poveži ga ponovo", "this phone is no longer paired; pair it again"), http.StatusUnauthorized)
			return
		}
		if what == "odjavi" {
			id := p.ID
			g.phones.mu.Unlock()
			if _, err := g.phones.remove(id, nil); err != nil {
				http.Error(w, tr("kapija trenutno ne može da sačuva izmenu; pokušaj ponovo", "the gateway cannot save the change right now; try again"), http.StatusServiceUnavailable)
				return
			}
			writeJSON(w, map[string]any{"ok": true})
			return
		}
		if req.Endpoint != "" {
			if err := validSub(req.Endpoint, req.P256dh, req.Auth); err != nil {
				g.phones.mu.Unlock()
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			p.Endpoint, p.P256dh, p.Auth = req.Endpoint, req.P256dh, req.Auth
		}
		// 0.21.0: a phone paired before it had keys gives them once; they never change
		if p.SignPub == "" && req.Sign != "" {
			if err := validPhoneKeys(req.Sign, req.Box); err != nil {
				g.phones.mu.Unlock()
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			p.SignPub, p.BoxPub = req.Sign, req.Box
		}
		p.Seen = time.Now().Unix()
		g.phones.saveLocked()
		cp := *p
		g.phones.mu.Unlock()
		writeJSON(w, map[string]any{"id": cp.ID, "sites": sitesOut(&cp), "keys": cp.SignPub != ""})
	case "radnja", "nalozi", "sinhro":
		g.phoneApp2(w, what, req)
	default:
		http.NotFound(w, r)
	}
}
