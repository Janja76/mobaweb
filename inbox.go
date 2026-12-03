package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Form submissions are encrypted by the gateway to the site owner's inbox key
// (X25519, published in the signed manifest). The gateway queues the sealed
// message and delivers it when the owner is online. Only the owner can read it.

const inboxInfo = "moba-inbox-v1"

func loadOrCreateInboxKey(dataDir string) (*ecdh.PrivateKey, error) {
	path := filepath.Join(dataDir, "inbox.key")
	if b, err := os.ReadFile(path); err == nil {
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
		if err != nil {
			return nil, errors.New("inbox.key je oštećen")
		}
		return ecdh.X25519().NewPrivateKey(raw)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(k.Bytes())+"\n"), 0o600); err != nil {
		return nil, err
	}
	return k, nil
}

func inboxAEAD(shared, ephPub, recipPub []byte) (cipher.AEAD, error) {
	salt := append(append([]byte{}, ephPub...), recipPub...)
	key, err := hkdf.Key(sha256.New, shared, salt, inboxInfo, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// sealForInbox: ephemeralPub(32) | nonce(12) | AES-256-GCM ciphertext.
func sealForInbox(recipB64 string, plain []byte) ([]byte, error) {
	rb, err := base64.StdEncoding.DecodeString(recipB64)
	if err != nil {
		return nil, err
	}
	recip, err := ecdh.X25519().NewPublicKey(rb)
	if err != nil {
		return nil, err
	}
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := eph.ECDH(recip)
	if err != nil {
		return nil, err
	}
	aead, err := inboxAEAD(shared, eph.PublicKey().Bytes(), rb)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	rand.Read(nonce)
	out := append(eph.PublicKey().Bytes(), nonce...)
	return aead.Seal(out, nonce, plain, nil), nil
}

func openFromInbox(priv *ecdh.PrivateKey, blob []byte) ([]byte, error) {
	if len(blob) < 32+12+16 {
		return nil, errors.New("poruka je prekratka")
	}
	ephPub, err := ecdh.X25519().NewPublicKey(blob[:32])
	if err != nil {
		return nil, err
	}
	shared, err := priv.ECDH(ephPub)
	if err != nil {
		return nil, err
	}
	aead, err := inboxAEAD(shared, blob[:32], priv.PublicKey().Bytes())
	if err != nil {
		return nil, err
	}
	n := aead.NonceSize()
	return aead.Open(nil, blob[32:32+n], blob[32+n:], nil)
}

// Submission is what the owner sees in the panel.
type Submission struct {
	ID     string              `json:"id"`
	Site   string              `json:"site"`
	Form   string              `json:"form"`
	Page   string              `json:"page,omitempty"`
	Time   int64               `json:"time"`
	Fields map[string][]string `json:"fields"`
	// Collection is set when the visitor wrote to a data collection (POST /_data/<name>).
	Collection string `json:"collection,omitempty"`
	// Booking is set for a booking (or its cancellation) from a booking calendar.
	Booking *BookingRef `json:"booking,omitempty"`
	// Order is set for a message from a form with order tracking (a code and a status).
	Order *OrderRef `json:"order,omitempty"`
	// Spam: the owner's rules moved it to "Neželjeno" (in Moba only).
	Spam bool `json:"spam,omitempty"`
	Read bool `json:"read"`
	// Replies (0.15.0): answers the owner sent from the panel, by e-mail.
	Replies []MsgReply `json:"replies,omitempty"`
	// Sealed (0.30.0): the fields, sealed in the visitor's browser (on the way
	// only; Moba opens it into Fields and sets E2E).
	Sealed []byte `json:"sealed,omitempty"`
	E2E    bool   `json:"e2e,omitempty"`
}

type MsgReply struct {
	Time int64  `json:"time"`
	To   string `json:"to"`
	Text string `json:"text"`
	Via  string `json:"via,omitempty"` // 0.21.0: sent from the owner's phone (its name)
}

// InboxFrame is what the gateway sends over the tunnel (fInbox).
type InboxFrame struct {
	ID   string `json:"id"`
	Blob []byte `json:"blob"`
}

// MessageStore keeps received submissions on the owner's computer.
type MessageStore struct {
	path string
	mu   sync.Mutex
	msgs []Submission
}

const maxMessages = 5000

func openMessages(dataDir string) *MessageStore {
	m := &MessageStore{path: filepath.Join(dataDir, "messages.json")}
	loadJSON(m.path, &m.msgs) // a damaged file is kept and not written over (corrupt.go)
	return m
}

// commitLocked (0.23.0): the new list is written durably first, and only then
// becomes the one in memory; a failed write changes nothing.
func (m *MessageStore) commitLocked(next []Submission) error {
	if err := writeJSONFile(m.path, next); err != nil {
		return err
	}
	m.msgs = next
	return nil
}

// cloneLocked: a copy that can be changed without touching the stored list.
func (m *MessageStore) cloneLocked() []Submission {
	out := make([]Submission, len(m.msgs))
	copy(out, m.msgs)
	return out
}

// Add stores a message; returns false if it was already stored (re-delivery).
func (m *MessageStore) Add(s Submission) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.msgs {
		if x.ID == s.ID {
			return false, nil
		}
	}
	next := append(m.cloneLocked(), s)
	sort.Slice(next, func(i, j int) bool { return next[i].Time < next[j].Time })
	if len(next) > maxMessages {
		next = next[len(next)-maxMessages:]
	}
	if err := m.commitLocked(next); err != nil {
		return false, err // not stored: the gateway delivers it again
	}
	return true, nil
}

func (m *MessageStore) List() (out []Submission, unread int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.msgs) - 1; i >= 0; i-- {
		out = append(out, m.msgs[i])
		if !m.msgs[i].Read {
			unread++
		}
	}
	return out, unread
}

// Unread (0.14.0): new messages and new bookings apart. Bookings have their own
// tab; unwanted messages are not counted.
func (m *MessageStore) Unread() (msgs, book int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.msgs {
		switch {
		case s.Read || s.Spam:
		case s.Booking != nil:
			book++
		default:
			msgs++
		}
	}
	return msgs, book
}

// MarkRead marks one message, or (id "") every booking, as read.
func (m *MessageStore) MarkRead(id string, bookings bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	next := m.cloneLocked()
	for i := range next {
		if (bookings && next[i].Booking != nil) || (!bookings && next[i].ID == id) {
			next[i].Read, found = true, true
		}
	}
	if !found && !bookings {
		return errors.New("nema te poruke")
	}
	return m.commitLocked(next)
}

func (m *MessageStore) MarkAllRead() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.cloneLocked()
	for i := range next {
		next[i].Read = true
	}
	return m.commitLocked(next)
}

func (m *MessageStore) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, x := range m.msgs {
		if x.ID == id {
			next := append(append([]Submission{}, m.msgs[:i]...), m.msgs[i+1:]...)
			return m.commitLocked(next)
		}
	}
	return nil
}

// Get returns a stored message.
func (m *MessageStore) Get(id string) (Submission, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.msgs {
		if x.ID == id {
			if x.Order != nil {
				o := *x.Order
				x.Order = &o
			}
			return x, true
		}
	}
	return Submission{}, false
}

// Update changes a stored message.
func (m *MessageStore) Update(id string, fn func(*Submission)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.msgs {
		if m.msgs[i].ID == id {
			next := m.cloneLocked()
			x := &next[i] // its own copies of what fn may change in place
			if x.Order != nil {
				o := *x.Order
				x.Order = &o
			}
			if x.Booking != nil {
				b := *x.Booking
				x.Booking = &b
			}
			x.Replies = append([]MsgReply(nil), x.Replies...)
			fn(x)
			return m.commitLocked(next)
		}
	}
	return errors.New(tr("poruka ne postoji", "the message does not exist"))
}

// Has: whether a message with this id is stored.
func (m *MessageStore) Has(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.msgs {
		if x.ID == id {
			return true
		}
	}
	return false
}
