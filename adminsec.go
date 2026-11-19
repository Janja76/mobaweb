package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- TOTP (RFC 6238) koristi HMAC-SHA1; tako rade aplikacije za kodove
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Security of the operator's page:
//   - every sign-in gets its own random token, known to the server, with an
//     expiry; signing out (or "sign out everywhere") makes it useless;
//   - an optional second step: a code from an authenticator app (TOTP), with
//     one-time backup codes;
//   - a lock after repeated wrong attempts;
//   - a log of what the operator did.

const (
	sessionMax  = 12 * time.Hour // a sign-in never lasts longer than this
	sessionIdle = time.Hour      // …and ends after this long without a request
	lockAfter   = 8              // wrong sign-ins…
	lockWindow  = 15 * time.Minute
)

type adminSession struct {
	Created, Last time.Time
	IP, Agent     string
}

type AdminSec struct {
	mu       sync.Mutex
	dir      string
	sessions map[string]*adminSession // sha256(token) → session; memory only
	fails    []time.Time
	tf       twoFactor
}

type twoFactor struct {
	Secret   string   `json:"secret"`              // base32
	Enabled  bool     `json:"enabled"`             // false while it is being set up
	Backup   []string `json:"backup,omitempty"`    // sha256 of unused backup codes
	LastStep int64    `json:"last_step,omitempty"` // a code is accepted once
}

func openAdminSec(dataDir string) *AdminSec {
	a := &AdminSec{dir: dataDir, sessions: map[string]*adminSession{}}
	if b, err := os.ReadFile(a.tfPath()); err == nil {
		json.Unmarshal(b, &a.tf)
	}
	return a
}

func (a *AdminSec) tfPath() string  { return filepath.Join(a.dir, "admin-2fa.json") }
func (a *AdminSec) logPath() string { return filepath.Join(a.dir, "admin-log.jsonl") }
func (a *AdminSec) saveTF() error   { return writeJSONFile(a.tfPath(), a.tf) }

func tokenHash(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// ---------- sessions ----------

func (a *AdminSec) newSession(ip, agent string) string {
	b := make([]byte, 32)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	now := time.Now()
	a.mu.Lock()
	a.sessions[tokenHash(tok)] = &adminSession{Created: now, Last: now, IP: ip, Agent: clip(agent, 120)}
	a.mu.Unlock()
	return tok
}

func (a *AdminSec) valid(tok string) bool {
	if tok == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	k := tokenHash(tok)
	s := a.sessions[k]
	if s == nil {
		return false
	}
	now := time.Now()
	if now.Sub(s.Created) > sessionMax || now.Sub(s.Last) > sessionIdle {
		delete(a.sessions, k)
		return false
	}
	s.Last = now
	return true
}

func (a *AdminSec) end(tok string) {
	a.mu.Lock()
	delete(a.sessions, tokenHash(tok))
	a.mu.Unlock()
}

func (a *AdminSec) endAll() {
	a.mu.Lock()
	a.sessions = map[string]*adminSession{}
	a.mu.Unlock()
}

type sessionView struct {
	Created int64  `json:"created"`
	Last    int64  `json:"last"`
	IP      string `json:"ip"`
	Agent   string `json:"agent"`
	Current bool   `json:"current"`
}

func (a *AdminSec) list(current string) []sessionView {
	a.mu.Lock()
	defer a.mu.Unlock()
	cur := tokenHash(current)
	out := []sessionView{}
	now := time.Now()
	for k, s := range a.sessions {
		if now.Sub(s.Created) > sessionMax || now.Sub(s.Last) > sessionIdle {
			delete(a.sessions, k)
			continue
		}
		out = append(out, sessionView{s.Created.Unix(), s.Last.Unix(), s.IP, s.Agent, k == cur})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out
}

// ---------- lock after wrong attempts ----------

func (a *AdminSec) locked() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	cut := time.Now().Add(-lockWindow)
	keep := a.fails[:0]
	for _, t := range a.fails {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	a.fails = keep
	return len(a.fails) >= lockAfter
}

func (a *AdminSec) failed() {
	a.mu.Lock()
	a.fails = append(a.fails, time.Now())
	a.mu.Unlock()
}

// ---------- second step: code from an authenticator app ----------

func totpCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step)) // #nosec G115 -- TOTP korak je pozitivan (vreme od 1970)
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	h := m.Sum(nil)
	o := h[len(h)-1] & 0x0f
	v := (uint32(h[o])&0x7f)<<24 | uint32(h[o+1])<<16 | uint32(h[o+2])<<8 | uint32(h[o+3])
	return fmt.Sprintf("%06d", v%1000000)
}

var tfB32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func (a *AdminSec) twoFactorOn() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tf.Enabled
}

// checkCode accepts the current code (or the one just before/after, for clocks
// that are a little off), each only once; or an unused backup code.
func (a *AdminSec) checkCode(code string) bool {
	code = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(code), " ", ""), "-", ""))
	a.mu.Lock()
	defer a.mu.Unlock()
	secret, err := tfB32.DecodeString(a.tf.Secret)
	if err != nil || len(secret) == 0 || code == "" {
		return false
	}
	if len(code) == 6 {
		now := time.Now().Unix() / 30
		for _, st := range []int64{now, now - 1, now + 1} {
			if st > a.tf.LastStep && subtle.ConstantTimeCompare([]byte(totpCode(secret, st)), []byte(code)) == 1 {
				a.tf.LastStep = st
				a.saveTF()
				return true
			}
		}
		return false
	}
	h := tokenHash("moba-backup-code\n" + code)
	for i, b := range a.tf.Backup {
		if subtle.ConstantTimeCompare([]byte(b), []byte(h)) == 1 {
			a.tf.Backup = append(a.tf.Backup[:i], a.tf.Backup[i+1:]...)
			a.saveTF()
			return true
		}
	}
	return false
}

// setup starts (or restarts) the set-up: a new secret that is not in force yet.
func (a *AdminSec) setup(host string) (secret, uri string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tf.Enabled {
		return "", "", fmt.Errorf("drugi korak je već uključen")
	}
	b := make([]byte, 20)
	rand.Read(b)
	a.tf = twoFactor{Secret: tfB32.EncodeToString(b)}
	if err := a.saveTF(); err != nil {
		return "", "", err
	}
	label := "Moba:" + host
	if len(label) > 40 {
		label = "Moba"
	}
	uri = "otpauth://totp/" + url.PathEscape(label) + "?secret=" + a.tf.Secret + "&issuer=Moba"
	return a.tf.Secret, uri, nil
}

// enable puts the second step in force once the operator proves the app works,
// and returns ten one-time backup codes (shown once).
func (a *AdminSec) enable(code string) ([]string, error) {
	if a.twoFactorOn() {
		return nil, fmt.Errorf("drugi korak je već uključen")
	}
	if !a.checkCode(code) {
		return nil, fmt.Errorf("kod nije ispravan")
	}
	codes := make([]string, 10)
	hashes := make([]string, 10)
	for i := range codes {
		b := make([]byte, 5)
		rand.Read(b)
		c := strings.ToLower(tfB32.EncodeToString(b)) // 8 characters
		codes[i] = c[:4] + "-" + c[4:]
		hashes[i] = tokenHash("moba-backup-code\n" + c)
	}
	a.mu.Lock()
	a.tf.Enabled, a.tf.Backup = true, hashes
	err := a.saveTF()
	a.mu.Unlock()
	return codes, err
}

func (a *AdminSec) disable() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tf = twoFactor{}
	return os.Remove(a.tfPath())
}

func (a *AdminSec) backupLeft() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.tf.Backup)
}

// ---------- log of the operator's actions ----------

type auditEntry struct {
	Time   int64  `json:"time"`
	IP     string `json:"ip"`
	Action string `json:"action"`
	Detail string `json:"detail,omitempty"`
}

func (a *AdminSec) audit(ip, action, detail string) {
	b, _ := json.Marshal(auditEntry{time.Now().Unix(), ip, action, clip(detail, 300)})
	a.mu.Lock()
	defer a.mu.Unlock()
	f, err := os.OpenFile(a.logPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	f.Write(append(b, '\n'))
	f.Close()
}

// lastAudit returns the newest n entries, newest first.
func (a *AdminSec) lastAudit(n int) []auditEntry {
	a.mu.Lock()
	b, _ := os.ReadFile(a.logPath())
	a.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	out := []auditEntry{}
	for i := len(lines) - 1; i >= 0 && len(out) < n; i-- {
		var e auditEntry
		if json.Unmarshal([]byte(lines[i]), &e) == nil && e.Time != 0 {
			out = append(out, e)
		}
	}
	return out
}

// ---------- requests must come from the admin page itself ----------

// sameOrigin: a browser says where a request comes from. A request made by
// another site — a user's site on a subdomain included — is refused even though
// the browser would attach the cookie.
func (g *Gateway) sameOrigin(r *http.Request) bool {
	if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
		return false
	}
	o := r.Header.Get("Origin")
	if o == "" {
		return true // not a browser, or an old one: the cookie and the header still apply
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

// cookie name: with HTTPS the "__Host-" prefix makes the browser refuse any
// cookie of that name set by a subdomain (a user's site) or for a wider domain.
func (g *Gateway) adminCookieName() string {
	if strings.HasPrefix(g.getBase(), "https://") {
		return "__Host-moba_admin"
	}
	return "moba_admin"
}

func (g *Gateway) adminToken(r *http.Request) string {
	c, err := r.Cookie(g.adminCookieName())
	if err != nil {
		return ""
	}
	return c.Value
}

func (g *Gateway) setAdminCookie(w http.ResponseWriter, value string, maxAge int) {
	secure := strings.HasPrefix(g.getBase(), "https://")
	http.SetCookie(w, &http.Cookie{Name: g.adminCookieName(), Value: value, Path: "/", HttpOnly: true, // #nosec G124 -- Secure je uključen kad kapija radi preko https; HttpOnly i SameSite su postavljeni
		Secure: secure, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
