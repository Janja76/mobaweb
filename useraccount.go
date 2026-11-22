package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/mail"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// User accounts on the gateway's site (0.12.0): mobaweb.net/nalog/.
//
// The account is only for looking: the state of the account and the sites,
// statistics, the gateway's notices. Every real setting stays in the Moba app,
// signed with the site key on the owner's computer; a stolen password can
// change nothing on a site.
//
// The account is opened from Moba (e-mail + password, the request signed with
// the site key, so nobody can open an account for somebody else's site) and
// becomes usable once the e-mail is confirmed. One e-mail can hold several
// sites. The gateway keeps the e-mail and a PBKDF2 hash of the password only.

const (
	userPwMin      = 10
	userConfirmTTL = 48 * time.Hour
	userResetTTL   = time.Hour
	userSessionTTL = 30 * 24 * time.Hour
)

type UserAccount struct {
	Email      string   `json:"email"`
	Salt       string   `json:"salt"`
	Hash       string   `json:"hash"`
	Iter       int      `json:"iter"`
	Sites      []string `json:"sites"`
	Confirmed  bool     `json:"confirmed"`
	Created    int64    `json:"created"`
	Gen        int      `json:"gen"` // raising it ends every session
	Confirm    string   `json:"confirm,omitempty"`
	ConfirmExp int64    `json:"confirm_exp,omitempty"`
	Reset      string   `json:"reset,omitempty"`
	ResetExp   int64    `json:"reset_exp,omitempty"`
}

type userSession struct {
	Email string `json:"email"`
	Gen   int    `json:"gen"`
	Exp   int64  `json:"exp"`
}

type Users struct {
	mu       sync.Mutex
	path     string
	Accounts map[string]*UserAccount `json:"accounts"` // e-mail →
	Sessions map[string]*userSession `json:"sessions"` // hash of the token →
}

var (
	errUserPassword  = errors.New("pogrešan mejl ili lozinka")
	errUserNotYet    = errors.New("mejl još nije potvrđen: otvori link iz mejla koji ti je kapija poslala (ili ga ponovo pošalji iz Mobe)")
	errUserOtherPass = errors.New("za ovaj mejl već postoji nalog sa drugom lozinkom; upiši tu lozinku (zaboravljena lozinka: mobaweb.net/nalog/zaboravljena)")
	errUserToken     = errors.New("link nije ispravan ili je istekao")
	errUserNoAccount = errors.New("ovaj sajt nema nalog na sajtu kapije")
)

func openUsers(dataDir string) *Users {
	u := &Users{path: filepath.Join(dataDir, "nalozi.json"), Accounts: map[string]*UserAccount{}, Sessions: map[string]*userSession{}}
	if raw, err := os.ReadFile(u.path); err == nil {
		json.Unmarshal(raw, u)
	}
	if u.Accounts == nil {
		u.Accounts = map[string]*UserAccount{}
	}
	if u.Sessions == nil {
		u.Sessions = map[string]*userSession{}
	}
	return u
}

func (u *Users) saveLocked() error {
	now := time.Now().Unix()
	for h, s := range u.Sessions {
		a := u.Accounts[s.Email]
		if s.Exp < now || a == nil || a.Gen != s.Gen {
			delete(u.Sessions, h)
		}
	}
	raw, _ := json.Marshal(u)
	return writeDurable(u.path, raw)
}

func normEmail(e string) (string, error) {
	e = strings.ToLower(strings.TrimSpace(e))
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || len(e) > 254 || !strings.Contains(e[strings.LastIndexByte(e, '@')+1:], ".") {
		return "", errors.New("mejl adresa nije ispravna")
	}
	return e, nil
}

func checkUserPassword(pw string) error {
	if len([]rune(pw)) < userPwMin {
		return errors.New("lozinka mora imati najmanje 10 znakova")
	}
	if len(pw) > 200 {
		return errors.New("lozinka je predugačka")
	}
	return nil
}

func newToken() (token, hash string) {
	b := make([]byte, 32)
	rand.Read(b)
	token = hex.EncodeToString(b)
	return token, userTokenHash(token)
}

func userTokenHash(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (a *UserAccount) setPassword(pw string) {
	salt := make([]byte, 16)
	rand.Read(salt)
	a.Salt, a.Iter = hex.EncodeToString(salt), authIter
	a.Hash = hashPassword(pw, salt, a.Iter)
}

func (a *UserAccount) checkPassword(pw string) bool {
	salt, err := hex.DecodeString(a.Salt)
	if err != nil || a.Iter < 1 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(hashPassword(pw, salt, a.Iter)), []byte(a.Hash)) == 1
}

// ownerLocked: the account that holds the site.
func (u *Users) ownerLocked(site string) *UserAccount {
	for _, a := range u.Accounts {
		for _, s := range a.Sites {
			if s == site {
				return a
			}
		}
	}
	return nil
}

func (u *Users) dropSiteLocked(site string, keep *UserAccount) {
	for e, a := range u.Accounts {
		if a == keep {
			continue
		}
		out := a.Sites[:0]
		for _, s := range a.Sites {
			if s != site {
				out = append(out, s)
			}
		}
		a.Sites = out
		if len(a.Sites) == 0 {
			delete(u.Accounts, e)
		}
	}
}

// Link: from Moba (the site key proved the owner). A new e-mail gets an account
// waiting for confirmation; an existing one needs its password. The site leaves
// any other account. confirm != "": send this token by mail.
func (u *Users) Link(site, email, pw string) (confirm string, err error) {
	if email, err = normEmail(email); err != nil {
		return "", err
	}
	if err = checkUserPassword(pw); err != nil {
		return "", err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.Accounts[email]
	if a != nil && !a.checkPassword(pw) {
		return "", errUserOtherPass
	}
	u.dropSiteLocked(site, a)
	if a == nil {
		a = &UserAccount{Email: email, Created: time.Now().Unix()}
		a.setPassword(pw)
		u.Accounts[email] = a
	}
	has := false
	for _, x := range a.Sites {
		has = has || x == site
	}
	if !has {
		a.Sites = append(a.Sites, site)
		sort.Strings(a.Sites)
	}
	if !a.Confirmed {
		var h string
		confirm, h = newToken()
		a.Confirm, a.ConfirmExp = h, time.Now().Add(userConfirmTTL).Unix()
	}
	return confirm, u.saveLocked()
}

// Resend: a new confirmation link for the site's account (from Moba).
func (u *Users) Resend(site string) (email, confirm string, err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.ownerLocked(site)
	if a == nil {
		return "", "", errUserNoAccount
	}
	if a.Confirmed {
		return a.Email, "", nil
	}
	var h string
	confirm, h = newToken()
	a.Confirm, a.ConfirmExp = h, time.Now().Add(userConfirmTTL).Unix()
	return a.Email, confirm, u.saveLocked()
}

// SetPassword: from Moba; every session of the account ends.
func (u *Users) SetPassword(site, pw string) error {
	if err := checkUserPassword(pw); err != nil {
		return err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.ownerLocked(site)
	if a == nil {
		return errUserNoAccount
	}
	a.setPassword(pw)
	a.Gen++
	return u.saveLocked()
}

// Unlink: the site leaves its account (an account with no site is deleted).
func (u *Users) Unlink(site string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.ownerLocked(site) == nil {
		return errUserNoAccount
	}
	u.dropSiteLocked(site, nil)
	return u.saveLocked()
}

// DeleteAccount: the owner deletes the account of this site, with its password.
// Returns the e-mail and every site that was on it (the caller removes them).
func (u *Users) DeleteAccount(site, pw string) (string, []string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.ownerLocked(site)
	if a == nil {
		return "", nil, errUserNoAccount
	}
	if !a.checkPassword(pw) {
		return "", nil, errors.New("lozinka naloga nije tačna")
	}
	sites := append([]string(nil), a.Sites...)
	for e, x := range u.Accounts {
		if x == a {
			delete(u.Accounts, e)
		}
	}
	// saveLocked also drops the account's sessions (a new account on the same
	// e-mail starts again at Gen 0, so an old session must not survive)
	return a.Email, sites, u.saveLocked()
}

// RemoveSite: the operator deleted the site.
func (u *Users) RemoveSite(site string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.ownerLocked(site) != nil {
		u.dropSiteLocked(site, nil)
		u.saveLocked()
	}
}

type UserStatus struct {
	Email     string `json:"email,omitempty"`
	Confirmed bool   `json:"confirmed"`
	Sites     int    `json:"sites"`
}

func (u *Users) Status(site string) UserStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	if a := u.ownerLocked(site); a != nil {
		return UserStatus{Email: a.Email, Confirmed: a.Confirmed, Sites: len(a.Sites)}
	}
	return UserStatus{}
}

// Owner: the confirmed account of a site (e-mail and every site on it); "" if
// the site has no account or the e-mail is not confirmed yet.
func (u *Users) Owner(site string) (string, []string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if a := u.ownerLocked(site); a != nil && a.Confirmed {
		return a.Email, append([]string(nil), a.Sites...)
	}
	return "", nil
}

func (u *Users) ConfirmEmail(token string) (string, error) {
	h := userTokenHash(token)
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, a := range u.Accounts {
		if a.Confirm != "" && subtle.ConstantTimeCompare([]byte(a.Confirm), []byte(h)) == 1 {
			if time.Now().Unix() > a.ConfirmExp {
				return "", errUserToken
			}
			a.Confirmed, a.Confirm, a.ConfirmExp = true, "", 0
			return a.Email, u.saveLocked()
		}
	}
	return "", errUserToken
}

// Login: a session token for the browser.
func (u *Users) Login(email, pw string) (string, error) {
	email, err := normEmail(email)
	if err != nil {
		return "", errUserPassword
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.Accounts[email]
	if a == nil {
		// the same work as a real check, so the answer time does not tell whether the e-mail exists
		dummy := UserAccount{Salt: "00", Iter: authIter}
		dummy.checkPassword(pw)
		return "", errUserPassword
	}
	if !a.checkPassword(pw) {
		return "", errUserPassword
	}
	if !a.Confirmed {
		return "", errUserNotYet
	}
	tok, h := newToken()
	u.Sessions[h] = &userSession{Email: a.Email, Gen: a.Gen, Exp: time.Now().Add(userSessionTTL).Unix()}
	return tok, u.saveLocked()
}

// Session: the account of a browser session (a copy), or nil.
func (u *Users) Session(token string) *UserAccount {
	if token == "" {
		return nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	s := u.Sessions[userTokenHash(token)]
	if s == nil || s.Exp < time.Now().Unix() {
		return nil
	}
	a := u.Accounts[s.Email]
	if a == nil || a.Gen != s.Gen || !a.Confirmed {
		return nil
	}
	c := *a
	c.Sites = append([]string(nil), a.Sites...)
	return &c
}

func (u *Users) Logout(token string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.Sessions, userTokenHash(token))
	u.saveLocked()
}

func (u *Users) LogoutAll(email string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if a := u.Accounts[email]; a != nil {
		a.Gen++
		u.saveLocked()
	}
}

// StartReset: a link for a new password, only for a confirmed account ("" otherwise).
func (u *Users) StartReset(email string) (string, string) {
	email, err := normEmail(email)
	if err != nil {
		return "", ""
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.Accounts[email]
	if a == nil || !a.Confirmed {
		return "", ""
	}
	tok, h := newToken()
	a.Reset, a.ResetExp = h, time.Now().Add(userResetTTL).Unix()
	u.saveLocked()
	return email, tok
}

func (u *Users) resetLocked(token string) *UserAccount {
	h := userTokenHash(token)
	for _, a := range u.Accounts {
		if a.Reset != "" && subtle.ConstantTimeCompare([]byte(a.Reset), []byte(h)) == 1 && time.Now().Unix() <= a.ResetExp {
			return a
		}
	}
	return nil
}

func (u *Users) ResetValid(token string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.resetLocked(token) != nil
}

// FinishReset: the new password; the link works once, and every session ends.
func (u *Users) FinishReset(token, pw string) error {
	if err := checkUserPassword(pw); err != nil {
		return err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.resetLocked(token)
	if a == nil {
		return errUserToken
	}
	a.setPassword(pw)
	a.Reset, a.ResetExp = "", 0
	a.Gen++
	return u.saveLocked()
}

func (u *Users) Count() (accounts, confirmed int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, a := range u.Accounts {
		accounts++
		if a.Confirmed {
			confirmed++
		}
	}
	return
}
