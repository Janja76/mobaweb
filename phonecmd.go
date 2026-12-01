package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The phone's orders, the Moba side (0.21.0, phones2.go). Every minute each
// site of the Moba asks the gateway for the orders its owner signed on the
// phone, checks each signature with the phone's key that Moba pinned the
// first time it saw the phone, does what the order says (as from the panel)
// and tells the gateway how it went. For a phone it sees for the first time,
// Moba seals its last messages for the phone (they reach the phone even
// though they came before it was paired).

var (
	phoneSyncMu    sync.Mutex
	phoneKeyWarned sync.Map
) // one run at a time per process (sites share the files only per data dir)

// phoneOwner: one request to the gateway signed by this site only.
func (n *Node) phoneOwner(action, id string, items []BoxItem) (json.RawMessage, error) {
	req := signOwnerReqWhat(n.id, "phone-"+action+":"+id, time.Now().Unix())
	b, _ := json.Marshal(map[string]any{"action": action, "id": id, "reqs": []OwnerReq{req}, "items": items})
	resp, err := n.client.Post(n.gw()+"/_moba/api/owner/phone", "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(strings.TrimSpace(string(body)))
	}
	return body, nil
}

type phonePins struct {
	Keys map[string]string `json:"keys"` // phone id → its signing key, as first seen
	Done map[string]int64  `json:"done"` // orders already done (so a lost answer does not repeat them)
	Sent map[string]bool   `json:"sent"` // 0.23.0: phones that have this site's key for replies
}

// phoneReplyKey (0.23.0, revision 1. 12., 2.3): the site's own key for replies
// from the phone. The phone seals the text of a reply to it, so the gateway
// keeps only a sealed reply until Moba fetches it. The phone gets the public
// half from Moba itself, sealed for the phone, not from the gateway.
func (n *Node) phoneReplyKey() (*ecdh.PrivateKey, error) {
	p := filepath.Join(n.dataDir, "telefon-odgovor.key")
	if b, err := os.ReadFile(p); err == nil { // #nosec G304 -- Moba's own key file
		return ecdh.P256().NewPrivateKey(b)
	}
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := syncWrite(p, k.Bytes()); err != nil {
		return nil, err
	}
	return k, nil
}

func (n *Node) phonePinsFile() string { return filepath.Join(n.dataDir, "telefoni-kljucevi.json") }

func (n *Node) loadPhonePins() phonePins {
	p := phonePins{Keys: map[string]string{}, Done: map[string]int64{}}
	if b, err := os.ReadFile(n.phonePinsFile()); err == nil {
		json.Unmarshal(b, &p)
	}
	if p.Keys == nil {
		p.Keys = map[string]string{}
	}
	if p.Done == nil {
		p.Done = map[string]int64{}
	}
	if p.Sent == nil {
		p.Sent = map[string]bool{}
	}
	for id, t := range p.Done {
		if time.Since(time.Unix(t, 0)) > 8*24*time.Hour {
			delete(p.Done, id)
		}
	}
	return p
}

// phoneSync: the orders from the phone, and the last messages for a new phone.
func (n *Node) phoneSync() {
	phoneSyncMu.Lock()
	defer phoneSyncMu.Unlock()
	n.mu.Lock()
	mail := n.settings.Mail.Enabled && n.settings.Mail.Host != ""
	n.mu.Unlock()
	flag := "mail=0"
	if mail {
		flag = "mail=1"
	}
	raw, err := n.phoneOwner("cmds", flag, nil) // 0.21.1: the phone offers a reply only when Moba can send it
	if err != nil {
		return // an older gateway, no network, a site not on the gateway yet: next minute
	}
	var r struct {
		Cmds []struct {
			ID    string `json:"id"`
			Phone string `json:"phone"`
			Cmd   string `json:"cmd"`
			Sig   string `json:"sig"`
			Got   int64  `json:"got"`
		} `json:"cmds"`
		Phones []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Sign   string `json:"sign"`
			Box    string `json:"box"`
			Seeded bool   `json:"seeded"`
		} `json:"phones"`
	}
	if json.Unmarshal(raw, &r) != nil || (len(r.Cmds) == 0 && len(r.Phones) == 0) {
		return
	}
	pins := n.loadPhonePins()
	changed := false
	names := map[string]string{}
	for _, p := range r.Phones {
		names[p.ID] = p.Name
		if pins.Keys[p.ID] == "" {
			pins.Keys[p.ID] = p.Sign
			changed = true
		}
		if pins.Keys[p.ID] != p.Sign {
			if _, said := phoneKeyWarned.LoadOrStore(p.ID, true); !said {
				n.logf("telefon „%s“: ključ se razlikuje od prvog viđenog; nalozi sa njega se ne izvršavaju (odveži ga i poveži ponovo)", p.Name)
			}
			continue
		}
		seeded := p.Seeded
		if !seeded && p.Box != "" {
			seeded = n.seedPhone(p.ID, p.Box)
		}
		// the key only after the last messages (its own seed would mark the phone as seeded)
		if seeded && !pins.Sent[p.ID] && p.Box != "" && n.sendReplyKey(p.ID, p.Box) {
			pins.Sent[p.ID] = true
			changed = true
		}
	}
	for _, c := range r.Cmds {
		if pins.Done[c.ID] != 0 {
			n.phoneOwner("ack", c.ID+"|ok", nil)
			continue
		}
		res, retry := n.doPhoneOrder(c.Phone, names[c.Phone], pins.Keys[c.Phone], c.Cmd, c.Sig, c.Got)
		if retry {
			continue
		}
		pins.Done[c.ID] = time.Now().Unix()
		changed = true
		n.phoneOwner("ack", c.ID+"|"+res, nil)
	}
	if changed {
		if err := writeJSONFile(n.phonePinsFile(), pins); err != nil {
			n.logf("telefon: stanje naloga nije sačuvano: %v", err)
		}
	}
}

// doPhoneOrder: "ok" or "greska:…"; retry when the message is not here yet.
func (n *Node) doPhoneOrder(phone, name, pin, cmd, sig string, got int64) (res string, retry bool) {
	fail := func(err error) (string, bool) {
		s := err.Error()
		if utf8.RuneCountInString(s) > 200 {
			s = string([]rune(s)[:200])
		}
		return "greska:" + s, false
	}
	if pin == "" || !verifyPhoneSig(pin, []byte(cmd), sig) {
		return fail(errors.New(tr("potpis telefona nije ispravan", "the phone's signature is not valid")))
	}
	var o phoneOrder
	if err := json.Unmarshal([]byte(cmd), &o); err != nil || o.V != 1 || o.Phone != phone || o.Site != n.id.SiteID() {
		return fail(errors.New(tr("nalog nije za ovaj sajt", "the order is not for this site")))
	}
	if _, ok := n.msgs.Get(o.Msg); !ok {
		if time.Since(time.Unix(got, 0)) < 24*time.Hour {
			return "", true // the message itself may still be on its way
		}
		return fail(errors.New(tr("poruke više nema u Mobi", "the message is no longer in Moba")))
	}
	if name == "" {
		name = tr("telefon", "phone")
	}
	switch o.Act {
	case "status":
		if err := n.SetOrderStatus(o.Msg, o.Status, o.Note); err != nil {
			return fail(err)
		}
		n.logf("sa telefona „%s“: porudžbina je sada „%s“", name, orderStateLabel(o.Status, false))
	case "reply":
		k, err := n.phoneReplyKey()
		if err != nil {
			return fail(err)
		}
		pt, err := openForPhone(k, o.Enc) // sealed on the phone for this Moba
		if err != nil || !utf8.Valid(pt) || strings.TrimSpace(string(pt)) == "" || utf8.RuneCount(pt) > phoneReplyMax {
			return fail(errors.New(tr("odgovor sa telefona ne može da se otvori", "the reply from the phone cannot be opened")))
		}
		to, err := n.ReplyMessage(o.Msg, string(pt))
		if err != nil {
			return fail(err)
		}
		n.msgs.Update(o.Msg, func(x *Submission) {
			if len(x.Replies) > 0 {
				x.Replies[len(x.Replies)-1].Via = name
			}
		})
		n.logf("sa telefona „%s“: odgovor je poslat na %s", name, to)
	default:
		return fail(errors.New(tr("nepoznata radnja", "unknown action")))
	}
	return "ok", false
}

// sendReplyKey: the public half of the reply key, sealed for the phone.
func (n *Node) sendReplyKey(phone, box string) bool {
	k, err := n.phoneReplyKey()
	if err != nil {
		return false
	}
	plain, _ := json.Marshal(map[string]any{"t": "key", "site": n.id.SiteID(), "pub": base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes())})
	sealed, err := sealForPhone(box, plain)
	if err != nil {
		return false
	}
	items := []BoxItem{{ID: "kljuc-" + n.id.SiteID(), T: time.Now().Unix(), Box: sealed}}
	raw, _ := json.Marshal(items)
	sum := sha256.Sum256(raw)
	_, err = n.phoneOwner("seed", phone+"|"+hex.EncodeToString(sum[:]), items)
	return err == nil
}

// seedPhone: the site's last messages, sealed for a phone that just paired.
func (n *Node) seedPhone(phone, box string) bool {
	list, _ := n.msgs.List() // newest first
	base, _ := n.siteBase()
	var items []BoxItem
	for _, s := range list {
		if len(items) >= phoneSeedCount {
			break
		}
		if s.Spam {
			continue
		}
		m := phoneMsgOf(s, hostOf(base))
		m.Old = true
		plain, _ := json.Marshal(m)
		sealed, err := sealForPhone(box, plain)
		if err != nil {
			return false
		}
		items = append(items, BoxItem{ID: s.ID, T: s.Time, Box: sealed})
	}
	// oldest first: the phone numbers them in the order they come
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	raw, _ := json.Marshal(items)
	sum := sha256.Sum256(raw)
	if _, err := n.phoneOwner("seed", phone+"|"+hex.EncodeToString(sum[:]), items); err != nil {
		n.logf("telefon: poslednje poruke nisu poslate na telefon: %v", err)
		return false
	}
	if len(items) > 0 {
		n.logf("telefon: %s", fmt.Sprintf(tr("poslednjih %d poruka je poslato na nov telefon (šifrovano za njega)", "the last %d messages went to the new phone (encrypted for it)"), len(items)))
	}
	return true
}
