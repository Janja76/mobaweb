package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Login for the panel ("Prijava na panel"). Optional: without a password the
// panel opens as before. With one, every page and API call needs a session,
// except the login itself. Everything stays on this computer.
//
//   - password: PBKDF2-SHA256, only the hash is kept (settings.json, 0600)
//   - two-step login (optional): a 6-digit code from an authenticator app (TOTP, RFC 6238)
//   - a recovery code, shown once: it opens the panel and removes the password
//   - lock after N minutes without the owner doing anything (polling does not count)
//   - "remember me" keeps the session 30 days, also over a restart of Moba
//   - after 5 wrong tries the login waits, longer each time
//
// Local programs that read the data folder (the "moba" command, a newer Moba
// closing the old one) use panelCLIToken from panel.json / panel.token instead.

type PanelAuth struct {
	Salt     string `json:"salt"`
	Hash     string `json:"hash"`
	Iter     int    `json:"iter"`
	TOTP     string `json:"totp,omitempty"`     // base32 secret, once confirmed
	Recovery string `json:"recovery,omitempty"` // hash of the recovery code
	LockMin  int    `json:"lock_min,omitempty"` // 0 = never lock
	Set      int64  `json:"set"`
}

const authIter = 300000

func hashPassword(pw string, salt []byte, iter int) string {
	k, _ := pbkdf2.Key(sha256.New, pw, salt, iter, 32)
	return hex.EncodeToString(k)
}

func (a *PanelAuth) check(pw string) bool {
	salt, err := hex.DecodeString(a.Salt)
	if err != nil || a.Iter < 1 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(hashPassword(pw, salt, a.Iter)), []byte(a.Hash)) == 1
}

// panelCLIToken: for local programs only (never given to a browser page).
var panelCLIToken = func() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}()

// ---------- TOTP ----------

// totpOK accepts the code of this 30 seconds and of the one before and after (clock drift).
func totpOK(secretB32, code string, now time.Time) bool {
	secret, err := b32.DecodeString(strings.ToUpper(secretB32))
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if err != nil || len(code) != 6 {
		return false
	}
	for _, d := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, now.Add(d).Unix()/30)), []byte(code)) == 1 {
			return true
		}
	}
	return false
}

// ---------- sessions ----------

type authSession struct {
	Expires  int64 `json:"expires"`
	Last     int64 `json:"last"` // the owner's last activity
	Remember bool  `json:"remember"`
}

type authState struct {
	mu        sync.Mutex
	path      string
	sessions  map[string]*authSession // sha256(token) → session
	fails     int
	waitUntil time.Time
	pending   string // TOTP secret waiting for its first code
}

func openAuthState(dataDir string) *authState {
	a := &authState{path: filepath.Join(dataDir, "panel-sessions.json"), sessions: map[string]*authSession{}}
	if raw, err := os.ReadFile(a.path); err == nil {
		json.Unmarshal(raw, &a.sessions)
	}
	return a
}

func (a *authState) saveLocked() {
	keep := map[string]*authSession{}
	for k, s := range a.sessions {
		if s.Remember {
			keep[k] = s
		}
	}
	raw, _ := json.Marshal(keep)
	os.WriteFile(a.path, raw, 0o600)
}

func tokenKey(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

const sessionCookie = "moba_panel"

func (a *authState) newSession(w http.ResponseWriter, remember bool) {
	b := make([]byte, 32)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	now := time.Now()
	exp := now.Add(12 * time.Hour)
	if remember {
		exp = now.Add(30 * 24 * time.Hour)
	}
	a.mu.Lock()
	a.sessions[tokenKey(tok)] = &authSession{Expires: exp.Unix(), Last: now.Unix(), Remember: remember}
	a.saveLocked()
	a.mu.Unlock()
	c := &http.Cookie{Name: sessionCookie, Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode} // #nosec G124 -- Secure je uključen kad kapija radi preko https; HttpOnly i SameSite su postavljeni
	if remember {
		c.MaxAge = 30 * 24 * 3600
	}
	http.SetCookie(w, c)
}

// valid: the request's session, also counting the owner's activity. The panel
// page sends X-Moba-Idle (seconds since the owner last touched the page), so
// its regular refreshing does not keep the session from locking.
func (a *authState) valid(r *http.Request, lockMin int) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return false
	}
	k := tokenKey(c.Value)
	now := time.Now().Unix()
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.sessions[k]
	if s == nil {
		return false
	}
	if now > s.Expires || (lockMin > 0 && now-s.Last > int64(lockMin)*60) {
		delete(a.sessions, k)
		a.saveLocked()
		return false
	}
	act := now
	if v := r.Header.Get("X-Moba-Idle"); v != "" {
		if idle, err := strconv.ParseInt(v, 10, 64); err == nil && idle >= 0 {
			act = now - idle
		}
	}
	if act > s.Last {
		s.Last = act
	}
	return true
}

func (a *authState) drop(r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		a.mu.Lock()
		delete(a.sessions, tokenKey(c.Value))
		a.saveLocked()
		a.mu.Unlock()
	}
}

func (a *authState) dropAll() {
	a.mu.Lock()
	a.sessions = map[string]*authSession{}
	a.saveLocked()
	a.mu.Unlock()
}

func (a *authState) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.sessions)
}

// wait: whether wrong tries make the login wait now (and how long).
func (a *authState) wait() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Until(a.waitUntil)
}

func (a *authState) failed() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fails++
	if a.fails >= 5 {
		d := 30 * time.Second << min(a.fails-5, 5) // 30 s, 1 min, 2 min … up to 16 min
		a.waitUntil = time.Now().Add(d)
	}
}

func (a *authState) succeeded() {
	a.mu.Lock()
	a.fails, a.waitUntil = 0, time.Time{}
	a.mu.Unlock()
}

// ---------- the node ----------

func (n *Node) panelAuth() *PanelAuth {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.settings.Auth == nil {
		return nil
	}
	c := *n.settings.Auth
	return &c
}

// authorized: whether a panel request may go on (no password, a session, or a local program).
func (n *Node) authorized(r *http.Request) bool {
	if n.primary != nil { // another site of this Moba: the computer's panel login decides
		return n.primary.authorized(r)
	}
	a := n.panelAuth()
	if a == nil {
		return true
	}
	if t := r.Header.Get("X-Moba-Panel"); t != "" && subtle.ConstantTimeCompare([]byte(t), []byte(panelCLIToken)) == 1 {
		return true
	}
	return n.auth.valid(r, a.LockMin)
}

// openWithoutLogin: what the login page itself needs.
func openWithoutLogin(p string) bool {
	return p == "/" || p == "/api/login" || p == "/favicon.ico" || strings.HasPrefix(p, "/fonts/")
}

func newRecoveryCode() string {
	return newBookingCode() + "-" + newBookingCode()
}

// SetPanelPassword sets (or changes) the password; returns a new recovery code.
func (n *Node) SetPanelPassword(current, pw string) (string, error) {
	old := n.panelAuth()
	if old != nil && !old.check(current) {
		return "", errors.New(tr("trenutna lozinka nije tačna", "the current password is wrong"))
	}
	if len([]rune(pw)) < 8 {
		return "", errors.New(tr("lozinka mora imati bar 8 znakova", "the password needs at least 8 characters"))
	}
	if len(pw) > 200 {
		return "", errors.New(tr("lozinka je predugačka", "the password is too long"))
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	rec := newRecoveryCode()
	a := &PanelAuth{Salt: hex.EncodeToString(salt), Hash: hashPassword(pw, salt, authIter), Iter: authIter,
		Recovery: codeHash(rec), LockMin: 30, Set: time.Now().Unix()}
	if old != nil {
		a.TOTP, a.LockMin = old.TOTP, old.LockMin
	}
	n.mu.Lock()
	n.settings.Auth = a
	n.saveSettings()
	n.mu.Unlock()
	n.auth.dropAll() // every other browser has to log in again
	if old == nil {
		n.logf("panel je zaštićen lozinkom")
	} else {
		n.logf("lozinka panela je promenjena")
	}
	return rec, nil
}

func (n *Node) removePanelAuth(why string) {
	n.mu.Lock()
	n.settings.Auth = nil
	n.saveSettings()
	n.mu.Unlock()
	n.auth.dropAll()
	n.logf("%s", why)
}

func (n *Node) updateAuth(fn func(a *PanelAuth)) {
	n.mu.Lock()
	if n.settings.Auth != nil {
		fn(n.settings.Auth)
		n.saveSettings()
	}
	n.mu.Unlock()
}

// /api/login {password, code, recovery, remember}
func (n *Node) apiLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
		Recovery string `json:"recovery"`
		Remember bool   `json:"remember"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	a := n.panelAuth()
	if a == nil {
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	if d := n.auth.wait(); d > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(d.Seconds())+1))
		http.Error(w, fmt.Sprintf(tr("previše pogrešnih pokušaja; sačekaj %d s", "too many wrong tries; wait %d s"), int(d.Seconds())+1), http.StatusTooManyRequests)
		return
	}
	if req.Recovery != "" {
		if a.Recovery == "" || subtle.ConstantTimeCompare([]byte(codeHash(req.Recovery)), []byte(a.Recovery)) != 1 {
			n.auth.failed()
			http.Error(w, tr("kod za oporavak nije tačan", "the recovery code is wrong"), http.StatusUnauthorized)
			return
		}
		n.auth.succeeded()
		n.removePanelAuth("lozinka panela je uklonjena kodom za oporavak")
		writeJSON(w, map[string]any{"ok": true, "recovered": true})
		return
	}
	if !a.check(req.Password) {
		n.auth.failed()
		n.logf("pogrešna lozinka pri prijavi na panel")
		http.Error(w, tr("lozinka nije tačna", "the password is wrong"), http.StatusUnauthorized)
		return
	}
	if a.TOTP != "" {
		if req.Code == "" {
			writeJSON(w, map[string]any{"ok": false, "need_code": true})
			return
		}
		if !totpOK(a.TOTP, req.Code, time.Now()) {
			n.auth.failed()
			http.Error(w, tr("kod iz aplikacije nije tačan", "the code from the app is wrong"), http.StatusUnauthorized)
			return
		}
	}
	n.auth.succeeded()
	n.auth.newSession(w, req.Remember)
	writeJSON(w, map[string]any{"ok": true})
}

// /api/auth: GET the state; POST {action, …} changes it.
func (n *Node) apiAuth(w http.ResponseWriter, r *http.Request) {
	state := func() map[string]any {
		a := n.panelAuth()
		if a == nil {
			return map[string]any{"enabled": false}
		}
		return map[string]any{"enabled": true, "totp": a.TOTP != "", "lock_min": a.LockMin, "set": a.Set, "sessions": n.auth.count()}
	}
	if r.Method != http.MethodPost {
		writeJSON(w, state())
		return
	}
	var req struct {
		Action   string `json:"action"`
		Current  string `json:"current"`
		Password string `json:"password"`
		Code     string `json:"code"`
		Minutes  int    `json:"minutes"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	a := n.panelAuth()
	fail := func(code int, sr, en string) { http.Error(w, tr(sr, en), code) }
	needPw := func() bool {
		if a == nil {
			fail(http.StatusBadRequest, "panel nema lozinku", "the panel has no password")
			return false
		}
		if !a.check(req.Current) {
			n.auth.failed()
			fail(http.StatusUnauthorized, "trenutna lozinka nije tačna", "the current password is wrong")
			return false
		}
		return true
	}
	out := map[string]any{}
	switch req.Action {
	case "set":
		rec, err := n.SetPanelPassword(req.Current, req.Password)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		n.auth.newSession(w, false) // this browser stays logged in
		out["recovery"] = rec
	case "remove":
		if !needPw() {
			return
		}
		n.removePanelAuth("lozinka panela je uklonjena")
	case "totp_begin":
		if a == nil {
			fail(http.StatusBadRequest, "prvo postavi lozinku", "set a password first")
			return
		}
		sec := make([]byte, 20)
		rand.Read(sec)
		s := b32.EncodeToString(sec)
		n.auth.mu.Lock()
		n.auth.pending = s
		n.auth.mu.Unlock()
		label := "Moba"
		if nm := n.settingsName(); nm != "" {
			label = "Moba:" + nm
		}
		uri := "otpauth://totp/" + url.PathEscape(label) + "?secret=" + s + "&issuer=Moba&digits=6&period=30"
		svg, _ := qrSVG(uri)
		out["secret"], out["uri"], out["qr"] = s, uri, svg
	case "totp_confirm":
		n.auth.mu.Lock()
		s := n.auth.pending
		n.auth.mu.Unlock()
		if s == "" || !totpOK(s, req.Code, time.Now()) {
			fail(http.StatusBadRequest, "kod nije tačan; proveri vreme na telefonu i upiši novi kod", "the code is wrong; check the time on the phone and enter a new code")
			return
		}
		n.updateAuth(func(x *PanelAuth) { x.TOTP = s })
		n.auth.mu.Lock()
		n.auth.pending = ""
		n.auth.mu.Unlock()
		n.logf("prijava u dva koraka je uključena")
	case "totp_off":
		if !needPw() {
			return
		}
		n.updateAuth(func(x *PanelAuth) { x.TOTP = "" })
		n.logf("prijava u dva koraka je isključena")
	case "lock":
		if req.Minutes < 0 || req.Minutes > 24*60 {
			fail(http.StatusBadRequest, "zaključavanje: od 0 do 1440 minuta", "lock: 0 to 1440 minutes")
			return
		}
		n.updateAuth(func(x *PanelAuth) { x.LockMin = req.Minutes })
	case "logout":
		n.auth.drop(r)
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode}) // #nosec G124 -- brisanje kolačića panela na 127.0.0.1 (http), HttpOnly i SameSite su postavljeni
	case "logout_all":
		n.auth.dropAll()
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode}) // #nosec G124 -- brisanje kolačića panela na 127.0.0.1 (http), HttpOnly i SameSite su postavljeni
	case "ping": // the owner is active on the page
	default:
		fail(http.StatusBadRequest, "nepoznata radnja", "unknown action")
		return
	}
	for k, v := range state() {
		out[k] = v
	}
	writeJSON(w, out)
}

func (n *Node) settingsName() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.settings.Name
}
