package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"math/big"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// The owner's phone, phase 2 (0.21.0). Three things the phone could not do before:
//
//  1. Answer a visitor and change the status of an order from the phone, also
//     when the computer is off. The phone signs each order ("nalog") with its own
//     key (ECDSA P-256, made on the phone at pairing; the private half never
//     leaves it). The gateway checks the signature and keeps the order until
//     Moba fetches it; a new order status the gateway applies at once, so the
//     customer sees it with the code right away. Moba checks the signature again
//     with the key it pinned the first time it saw the phone, does what the
//     order says (a reply goes from the owner's mail account, as from the
//     panel) and tells the gateway the result, which the phone then shows.
//  2. Messages the phone missed (it was off, the push service gave up): every
//     message for the phone is also kept on the gateway sealed for the phone
//     (ECDH P-256 + HKDF-SHA256 + AES-256-GCM to the phone's second key), for
//     30 days; the gateway cannot open it after sealing, and the phone fetches
//     what it has not seen.
//  3. Messages from before the phone was paired: Moba seals its last 50
//     messages for the new phone the first time it sees it.

const (
	phoneCmdKeep   = 7 * 24 * time.Hour
	phoneCmdSkew   = 10 * time.Minute
	phoneBoxKeep   = 30 * 24 * time.Hour
	phoneBoxMax    = 300
	phoneSeedCount = 50
	phoneBoxInfo   = "moba-telefon-v1"
	phoneNoteMax   = 200
	phoneReplyMax  = 10000
)

// PhoneCmd: one signed order from a phone, kept until Moba has done it (and a
// week after, for the phone to see the result).
type PhoneCmd struct {
	ID      string `json:"id"`
	Phone   string `json:"phone"`
	Site    string `json:"site"`
	Msg     string `json:"msg"`
	Act     string `json:"act"`
	Status  string `json:"status,omitempty"`
	Cmd     string `json:"cmd"` // the signed JSON, as the phone sent it
	Sig     string `json:"sig"`
	Nonce   string `json:"n"`
	Got     int64  `json:"got"`
	Applied bool   `json:"applied,omitempty"` // the gateway already set the order status
	State   string `json:"state"`             // ceka, ok, greska
	Err     string `json:"err,omitempty"`
	Done    int64  `json:"done,omitempty"`
}

// phoneOrder: what a phone signs.
type phoneOrder struct {
	V      int    `json:"v"`
	Phone  string `json:"phone"`
	Site   string `json:"site"`
	Msg    string `json:"msg"`
	Act    string `json:"act"` // status, reply
	Status string `json:"status,omitempty"`
	Note   string `json:"note,omitempty"`
	Text   string `json:"text,omitempty"` // before 0.23.0: a reply in the clear (no longer taken)
	Enc    string `json:"enc,omitempty"`  // 0.23.0: the reply, sealed on the phone for the site's Moba
	Code   string `json:"code,omitempty"` // the order's code, so the gateway finds its status
	T      int64  `json:"t"`
	N      string `json:"n"`
}

// BoxItem: one message sealed for a phone.
type BoxItem struct {
	Seq int64  `json:"seq"`
	ID  string `json:"id"`
	T   int64  `json:"t"`
	Box string `json:"box"`
	// M (0.30.0): for a message sealed in the visitor's browser, what the
	// gateway knows about it (kind, form, time, code); the box has only the fields.
	M *PhoneMsg `json:"m,omitempty"`
}

type phoneExtra struct {
	cmdF, boxF string
	cmds       []*PhoneCmd
	box        map[string][]BoxItem // phone id → sealed messages
	mailF      string
	mail       map[string]bool // 0.21.1: site → its Moba has a mail account (a reply from the phone can go)
	seq        int64
	acts       *rateLimiter
}

func (ps *phoneStore) extra() *phoneExtra {
	if ps.x == nil {
		dir := filepath.Dir(ps.file)
		x := &phoneExtra{cmdF: filepath.Join(dir, "telefon-nalozi.json"), boxF: filepath.Join(dir, "telefon-sanduce.json"), mailF: filepath.Join(dir, "telefon-mejl.json"), box: map[string][]BoxItem{}, mail: map[string]bool{}, acts: newRateLimiter(60, time.Hour)}
		if !loadJSON(x.mailF, &x.mail) || x.mail == nil {
			x.mail = map[string]bool{}
		}
		loadJSON(x.cmdF, &x.cmds)
		if !loadJSON(x.boxF, &x.box) || x.box == nil {
			x.box = map[string][]BoxItem{}
		}
		for _, l := range x.box {
			for _, it := range l {
				if it.Seq > x.seq {
					x.seq = it.Seq
				}
			}
		}
		ps.x = x
	}
	return ps.x
}

// pruneLocked: old orders and old sealed messages go; so do those of phones that are gone.
func (ps *phoneStore) pruneLocked() {
	x := ps.extra()
	now := time.Now()
	have := map[string]bool{}
	for _, p := range ps.phones {
		have[p.ID] = true
	}
	kept := x.cmds[:0]
	for _, c := range x.cmds {
		if have[c.Phone] && now.Sub(time.Unix(c.Got, 0)) < phoneCmdKeep {
			kept = append(kept, c)
		}
	}
	x.cmds = kept
	for id, l := range x.box {
		if !have[id] {
			delete(x.box, id)
			continue
		}
		k := l[:0]
		for _, it := range l {
			if now.Sub(time.Unix(it.T, 0)) < phoneBoxKeep {
				k = append(k, it)
			}
		}
		if len(k) > phoneBoxMax {
			k = k[len(k)-phoneBoxMax:]
		}
		x.box[id] = k
	}
}

// ---------------------------------------------------------------- keys and sealing

func decodeP256Pub(s string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return nil, err
	}
	if _, err := ecdh.P256().NewPublicKey(raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func validPhoneKeys(sign, box string) error {
	if _, err := decodeP256Pub(sign); err != nil {
		return errors.New(tr("ključ telefona za potpis nije ispravan", "the phone's signing key is not valid"))
	}
	if _, err := decodeP256Pub(box); err != nil {
		return errors.New(tr("ključ telefona za šifrovanje nije ispravan", "the phone's encryption key is not valid"))
	}
	return nil
}

// verifyPhoneSig: an ECDSA P-256 / SHA-256 signature as WebCrypto makes it (r|s, 64 bytes).
func verifyPhoneSig(pubB64 string, msg []byte, sigB64 string) bool {
	raw, err := decodeP256Pub(pubB64)
	if err != nil {
		return false
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
	if err != nil {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(sigB64, "="))
	if err != nil || len(sig) != 64 {
		return false
	}
	h := sha256.Sum256(msg)
	return ecdsa.Verify(pub, h[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:]))
}

// sealForPhone: the message for the phone's box key: eph(65) | salt(16) | nonce(12) | AES-256-GCM.
func sealForPhone(boxPub string, plain []byte) (string, error) {
	raw, err := decodeP256Pub(boxPub)
	if err != nil {
		return "", err
	}
	peer, _ := ecdh.P256().NewPublicKey(raw)
	eph, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	shared, err := eph.ECDH(peer)
	if err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	nonce := make([]byte, 12)
	rand.Read(salt)
	rand.Read(nonce)
	key, err := hkdf.Key(sha256.New, shared, salt, phoneBoxInfo, 32)
	if err != nil {
		return "", err
	}
	blk, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(blk)
	out := append(append(append(eph.PublicKey().Bytes(), salt...), nonce...), gcm.Seal(nil, nonce, plain, nil)...)
	return base64.RawURLEncoding.EncodeToString(out), nil
}

// openForPhone: what the phone does (here for the self-test).
func openForPhone(k *ecdh.PrivateKey, box string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(box)
	if err != nil || len(b) < 65+16+12+16 {
		return nil, errors.New("kratko")
	}
	eph, err := ecdh.P256().NewPublicKey(b[:65])
	if err != nil {
		return nil, err
	}
	shared, err := k.ECDH(eph)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, shared, b[65:81], phoneBoxInfo, 32)
	if err != nil {
		return nil, err
	}
	blk, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(blk)
	return gcm.Open(nil, b[81:93], b[93:], nil)
}

// keep: a message sealed for the phone (one already there is not added again).
// 0.23.0: the error comes back; a failed save leaves the box as it was.
func (ps *phoneStore) keep(p Phone, id string, t int64, plain []byte) error {
	if p.BoxPub == "" {
		return nil
	}
	box, err := sealForPhone(p.BoxPub, plain)
	if err != nil {
		return err
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	x := ps.extra()
	for _, it := range x.box[p.ID] {
		if it.ID == id {
			return nil
		}
	}
	old := x.box[p.ID]
	x.seq++
	x.box[p.ID] = append(append([]BoxItem(nil), old...), BoxItem{Seq: x.seq, ID: id, T: t, Box: box})
	ps.pruneLocked()
	if err := writeJSONFile(x.boxF, x.box); err != nil {
		x.box[p.ID] = old
		return err
	}
	return nil
}

// keepSealed (0.30.0): a box the visitor's browser sealed for the phone, with
// what the gateway knows about the message next to it.
func (ps *phoneStore) keepSealed(p Phone, id string, t int64, box string, meta PhoneMsg) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	x := ps.extra()
	for _, it := range x.box[p.ID] {
		if it.ID == id {
			return nil
		}
	}
	old := x.box[p.ID]
	x.seq++
	m := meta
	x.box[p.ID] = append(append([]BoxItem(nil), old...), BoxItem{Seq: x.seq, ID: id, T: t, Box: box, M: &m})
	ps.pruneLocked()
	if err := writeJSONFile(x.boxF, x.box); err != nil {
		x.box[p.ID] = old
		return err
	}
	return nil
}

// mailReady: whether the site's Moba said it has a mail account (unknown: no).
func (ps *phoneStore) mailReady(site string) bool {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return ps.extra().mail[site]
}

// ---------------------------------------------------------------- the phone's orders

// takeOrder: a signed order from a phone; the gateway applies a new order
// status at once (the customer sees it), the rest waits for Moba.
func (g *Gateway) takeOrder(p *Phone, cmdRaw, sig string) (*PhoneCmd, error) {
	ps := g.phones
	if p.SignPub == "" {
		return nil, errors.New(tr("telefon još nema ključ za potpis; otvori Mobu na telefonu ponovo", "the phone has no signing key yet; open Moba on the phone again"))
	}
	if len(cmdRaw) > 80<<10 || !verifyPhoneSig(p.SignPub, []byte(cmdRaw), sig) {
		return nil, errors.New(tr("potpis telefona nije ispravan", "the phone's signature is not valid"))
	}
	var o phoneOrder
	if err := json.Unmarshal([]byte(cmdRaw), &o); err != nil || o.V != 1 {
		return nil, errors.New(tr("nalog nije ispravan", "the order is not valid"))
	}
	if o.Phone != p.ID || !contains(p.Sites, o.Site) || o.Msg == "" || len(o.Msg) > 80 || o.N == "" || len(o.N) > 40 {
		return nil, errors.New(tr("nalog nije za ovaj telefon ili sajt", "the order is not for this phone or site"))
	}
	if d := time.Since(time.Unix(o.T, 0)); d > phoneCmdSkew || d < -phoneCmdSkew {
		return nil, errors.New(tr("sat na telefonu nije tačan (razlika veća od 10 minuta)", "the phone's clock is wrong (more than 10 minutes off)"))
	}
	switch o.Act {
	case "status":
		if !validOrderState(o.Status) || utf8.RuneCountInString(o.Note) > phoneNoteMax {
			return nil, errors.New(tr("nepoznat status ili predugačka napomena", "unknown status or too long a note"))
		}
	case "reply":
		// 0.23.0: only sealed for Moba; the gateway never has the text (revision 1. 12., 2.3)
		if o.Text != "" || o.Enc == "" {
			return nil, errors.New(tr("ova verzija aplikacije na telefonu je stara; zatvori je i otvori ponovo", "this version of the phone app is old; close it and open it again"))
		}
		if len(o.Enc) > 64<<10 {
			return nil, errors.New(tr("odgovor je predugačak", "the reply is too long"))
		}
		if !ps.mailReady(o.Site) {
			return nil, errors.New(tr("u Mobi na računaru nije podešen mejl nalog (Ovaj računar → Mejl nalog i obaveštenja), pa odgovor ne može da ode", "no mail account is set up in Moba on the computer (This computer → Mail account and notifications), so the reply cannot go"))
		}
	default:
		return nil, errors.New(tr("nepoznata radnja", "unknown action"))
	}
	if !ps.extra().acts.Allow(p.ID) {
		return nil, errors.New(tr("previše naloga sa telefona; probaj kasnije", "too many orders from the phone; try later"))
	}
	c := &PhoneCmd{ID: newMsgID(), Phone: p.ID, Site: o.Site, Msg: o.Msg, Act: o.Act, Status: o.Status, Cmd: cmdRaw, Sig: sig, Nonce: o.N, Got: time.Now().Unix(), State: "ceka"}
	if o.Act == "status" && o.Code != "" {
		b := g.bookings
		b.mu.Lock()
		s := b.siteLocked(o.Site)
		if st := s.Orders[codeHash(o.Code)]; st != nil {
			prev := *st
			st.Status, st.Note, st.Updated = o.Status, strings.TrimSpace(o.Note), time.Now().Unix()
			if b.saveLocked(o.Site) == nil {
				c.Applied = true
			} else {
				*st = prev
			}
		}
		b.mu.Unlock()
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	x := ps.extra()
	for _, old := range x.cmds {
		if old.Phone == p.ID && old.Nonce == o.N {
			return nil, errors.New(tr("ovaj nalog je već primljen", "this order was already received"))
		}
	}
	x.cmds = append(x.cmds, c)
	ps.pruneLocked()
	if err := writeJSONFile(x.cmdF, x.cmds); err != nil {
		x.cmds = x.cmds[:len(x.cmds)-1]
		return nil, errors.New(tr(diskFailSR, "the gateway cannot save it right now; try again in a few minutes"))
	}
	log.Printf("telefon %s: nalog „%s“ za sajt %s", p.ID, o.Act, o.Site)
	return c, nil
}

// ---------------------------------------------------------------- HTTP: the phone

type phoneAppReq struct {
	Code     string `json:"code"`
	Token    string `json:"token"`
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
	Sign     string `json:"sign"`
	Box      string `json:"box"`
	Cmd      string `json:"cmd"`
	Sig      string `json:"sig"`
	After    int64  `json:"after"`
}

// phoneApp2: /_moba/telefon/radnja, /nalozi, /sinhro (the phone, with its token).
func (g *Gateway) phoneApp2(w http.ResponseWriter, what string, req phoneAppReq) {
	ps := g.phones
	ps.mu.Lock()
	p := ps.byToken(req.Token)
	var cp Phone
	if p != nil {
		cp = *p
		p.Seen = time.Now().Unix()
	}
	ps.mu.Unlock()
	if p == nil {
		http.Error(w, tr("ovaj telefon više nije povezan; poveži ga ponovo", "this phone is no longer paired; pair it again"), http.StatusUnauthorized)
		return
	}
	switch what {
	case "radnja":
		c, err := g.takeOrder(&cp, req.Cmd, req.Sig)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "id": c.ID, "applied": c.Applied, "state": c.State})
	case "nalozi":
		ps.mu.Lock()
		var out []map[string]any
		for _, c := range ps.extra().cmds {
			if c.Phone == cp.ID {
				out = append(out, map[string]any{"id": c.ID, "msg": c.Msg, "act": c.Act, "status": c.Status, "state": c.State, "err": c.Err, "got": c.Got, "done": c.Done, "applied": c.Applied})
			}
		}
		ps.mu.Unlock()
		writeJSON(w, map[string]any{"cmds": out})
	case "sinhro":
		ps.mu.Lock()
		var out []BoxItem
		var last int64
		for _, it := range ps.extra().box[cp.ID] {
			if it.Seq > req.After && len(out) < 100 {
				out = append(out, it)
			}
			if it.Seq > last {
				last = it.Seq
			}
		}
		ps.mu.Unlock()
		more := len(out) == 100
		if len(out) > 0 {
			last = out[len(out)-1].Seq
		}
		writeJSON(w, map[string]any{"items": out, "last": last, "more": more})
	}
}

// ---------------------------------------------------------------- HTTP: Moba

// ownerPhone2: the owner's Moba fetches the orders of its site, says how each
// went, and seals its last messages for a new phone.
func (g *Gateway) ownerPhone2(w http.ResponseWriter, action, id string, sites []string, items []BoxItem) {
	ps := g.phones
	ps.mu.Lock()
	defer ps.mu.Unlock()
	x := ps.extra()
	switch action {
	case "cmds":
		// 0.21.1: Moba says with each fetch whether it can send mail ("mail=1")
		if v, ok := strings.CutPrefix(id, "mail="); ok {
			for _, s := range sites {
				if x.mail[s] != (v == "1") {
					x.mail[s] = v == "1"
					writeJSONFile(x.mailF, x.mail)
				}
			}
		}
		var cmds []map[string]any
		for _, c := range x.cmds {
			if c.State == "ceka" && contains(sites, c.Site) {
				cmds = append(cmds, map[string]any{"id": c.ID, "phone": c.Phone, "cmd": c.Cmd, "sig": c.Sig, "got": c.Got})
			}
		}
		var phones []map[string]any
		for _, p := range ps.phones {
			for _, s := range sites {
				if contains(p.Sites, s) && p.SignPub != "" {
					phones = append(phones, map[string]any{"id": p.ID, "name": p.Name, "site": s, "sign": p.SignPub, "box": p.BoxPub, "seeded": contains(p.Seeded, s)})
				}
			}
		}
		writeJSON(w, map[string]any{"cmds": cmds, "phones": phones})
	case "ack":
		cid, res, _ := strings.Cut(id, "|")
		for _, c := range x.cmds {
			if c.ID == cid && contains(sites, c.Site) {
				prev := *c
				c.Done = time.Now().Unix()
				if res == "ok" {
					c.State, c.Err = "ok", ""
				} else {
					c.State, c.Err = "greska", strings.TrimPrefix(res, "greska:")
				}
				if err := writeJSONFile(x.cmdF, x.cmds); err != nil {
					*c = prev // Moba says it again at its next fetch
					http.Error(w, tr(diskFailSR, "the gateway cannot save it right now; try again in a few minutes"), http.StatusServiceUnavailable)
					return
				}
				writeJSON(w, map[string]any{"ok": true})
				return
			}
		}
		http.Error(w, tr("nema tog naloga", "no such order"), http.StatusNotFound)
	case "seed":
		pid, sum, _ := strings.Cut(id, "|")
		raw, _ := json.Marshal(items)
		h := sha256.Sum256(raw)
		if hex.EncodeToString(h[:]) != sum || len(items) > phoneSeedCount {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		var p *Phone
		for _, q := range ps.phones {
			if q.ID == pid && overlaps(q.Sites, sites) {
				p = q
			}
		}
		if p == nil {
			http.Error(w, tr("nema takvog telefona", "no such phone"), http.StatusNotFound)
			return
		}
		have := map[string]bool{}
		for _, it := range x.box[p.ID] {
			have[it.ID] = true
		}
		oldBox, oldSeq, oldSeeded := append([]BoxItem(nil), x.box[p.ID]...), x.seq, append([]string(nil), p.Seeded...)
		for _, it := range items {
			if have[it.ID] || it.ID == "" || len(it.Box) > 8<<10 {
				continue
			}
			x.seq++
			x.box[p.ID] = append(x.box[p.ID], BoxItem{Seq: x.seq, ID: it.ID, T: it.T, Box: it.Box})
		}
		// oldest first, so the phone sees them in order
		for _, s := range sites {
			if contains(p.Sites, s) && !contains(p.Seeded, s) {
				p.Seeded = append(p.Seeded, s)
			}
		}
		ps.pruneLocked()
		if err := writeJSONFile(x.boxF, x.box); err != nil {
			x.box[p.ID], x.seq, p.Seeded = oldBox, oldSeq, oldSeeded // Moba tries again at its next fetch
			http.Error(w, tr(diskFailSR, "the gateway cannot save it right now; try again in a few minutes"), http.StatusServiceUnavailable)
			return
		}
		if err := ps.saveLocked(); err != nil {
			p.Seeded = oldSeeded // the messages are in the box once; a second seed adds nothing twice
		}
		writeJSON(w, map[string]any{"ok": true})
	}
}
