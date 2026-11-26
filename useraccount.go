package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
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
	// sign-in through a provider (0.13.19): its ID of the user; Hash is "" for
	// an account opened that way until a password is added
	Google string `json:"google,omitempty"`
	GitHub string `json:"github,omitempty"`
	// Last: the last sign-in on the website (0.13.25), for the management
	Last int64 `json:"last,omitempty"`
}

func (a *UserAccount) hasPassword() bool { return a.Hash != "" }

func (a *UserAccount) via() []string {
	var v []string
	if a.Google != "" {
		v = append(v, "google")
	}
	if a.GitHub != "" {
		v = append(v, "github")
	}
	return v
}

func (a *UserAccount) setVia(provider, sub string) {
	switch provider {
	case "google":
		a.Google = sub
	case "github":
		a.GitHub = sub
	}
}

type userSession struct {
	Email string `json:"email"`
	Gen   int    `json:"gen"`
	Exp   int64  `json:"exp"`
}

type Users struct {
	mu       sync.Mutex
	path     string
	maxSites func() int              // sites on one account (the gateway's rule); nil = no limit
	Accounts map[string]*UserAccount `json:"accounts"` // e-mail →
	Sessions map[string]*userSession `json:"sessions"` // hash of the token →
}

var (
	errUserPassword  = errors.New("pogrešan mejl ili lozinka")
	errUserNotYet    = errors.New("mejl još nije potvrđen: otvori link iz mejla koji ti je kapija poslala (ili ga ponovo pošalji iz Mobe)")
	errUserOtherPass = errors.New("za ovaj mejl već postoji nalog sa drugom lozinkom; upiši tu lozinku (zaboravljena lozinka: mobaweb.net/nalog/zaboravljena)")
	errUserToken     = errors.New("link nije ispravan ili je istekao")
	errUserTooMany   = errors.New("na ovom nalogu je već najveći dozvoljeni broj sajtova; za još jedan sajt otvori nalog sa drugim mejlom ili se javi operateru kapije")
	errUserNoAccount = errors.New("ovaj sajt nema nalog na sajtu kapije")
	errUserNoMail    = errors.New("za ovaj mejl još nema naloga")
	errUserNoPass    = errors.New("ovaj mejl ima nalog bez lozinke (prijava preko Google-a ili GitHub-a); poveži sajt istim dugmetom, ili dodaj lozinku linkom mobaweb.net/nalog/zaboravljena")
)

func openUsers(dataDir string) *Users {
	u := &Users{path: filepath.Join(dataDir, "nalozi.json")}
	u.loadLocked()
	return u
}

// loadLocked: the accounts as they are on disk (also the rollback after a failed save).
func (u *Users) loadLocked() {
	u.Accounts, u.Sessions = map[string]*UserAccount{}, map[string]*userSession{}
	if raw, err := os.ReadFile(u.path); err == nil {
		json.Unmarshal(raw, u)
	}
	if u.Accounts == nil {
		u.Accounts = map[string]*UserAccount{}
	}
	if u.Sessions == nil {
		u.Sessions = map[string]*userSession{}
	}
}

// writeUsers: the file write (a variable so the self-test can make it fail).
var writeUsers = writeDurable

// saveLocked writes the accounts. If the write fails, the changes made in
// memory since the last good save are dropped (the accounts are read back from
// disk), so a later successful save cannot store a change the caller was told
// had failed (revision 0.13.21, 3.2).
func (u *Users) saveLocked() error {
	if err := u.writeLocked(); err != nil {
		log.Printf("nalozi: upis nije uspeo (%v); izmena je poništena", err)
		u.loadLocked()
		return errors.New("nalog trenutno ne može da se sačuva na kapiji; pokušaj ponovo kasnije")
	}
	return nil
}

// saveKeepLocked: for changes that only take something away (sign out, a site
// the operator deleted): they stay in effect in memory even if the write fails,
// and the next successful save stores them.
func (u *Users) saveKeepLocked() {
	if err := u.writeLocked(); err != nil {
		log.Printf("nalozi: upis nije uspeo (%v); izmena važi do ponovnog pokretanja", err)
	}
}

func (u *Users) writeLocked() error {
	now := time.Now().Unix()
	for h, s := range u.Sessions {
		a := u.Accounts[s.Email]
		if s.Exp < now || a == nil || a.Gen != s.Gen {
			delete(u.Sessions, h)
		}
	}
	raw, _ := json.Marshal(u)
	return writeUsers(u.path, raw)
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
	if a != nil && !a.hasPassword() {
		return "", errUserNoPass
	}
	if a != nil && !a.checkPassword(pw) {
		return "", errUserOtherPass
	}
	if u.fullLocked(a, site) {
		return "", errUserTooMany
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

// LinkSibling (0.13.38): the site joins the account of another site of the
// same Moba (that site's key signed it). That account must be confirmed; the
// account's limit of sites holds as with Link.
func (u *Users) LinkSibling(site, first string) error {
	if site == first {
		return errors.New("sajt ne može sam sebi da bude prvi sajt")
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	var a *UserAccount
	for _, x := range u.Accounts {
		for _, s := range x.Sites {
			if s == first {
				a = x
			}
		}
	}
	if a == nil {
		return errors.New("prvi sajt u ovoj Mobi još nije povezan sa nalogom")
	}
	if !a.Confirmed {
		return errors.New("nalog prvog sajta još nije potvrđen; potvrdi mejl, pa pokušaj ponovo")
	}
	if u.fullLocked(a, site) {
		return errUserTooMany
	}
	u.dropSiteLocked(site, a)
	has := false
	for _, x := range a.Sites {
		has = has || x == site
	}
	if !has {
		a.Sites = append(a.Sites, site)
		sort.Strings(a.Sites)
	}
	return u.saveLocked()
}

// fullLocked: the account already holds as many sites as the rule allows, and
// this site is not one of them.
func (u *Users) fullLocked(a *UserAccount, site string) bool {
	if a == nil || u.maxSites == nil {
		return false
	}
	for _, x := range a.Sites {
		if x == site {
			return false
		}
	}
	return len(a.Sites) >= u.maxSites()
}

// LinkVerified: the owner came back from Google or GitHub with a verified
// e-mail (the one-time link came from Moba, signed with the site key). The
// account is confirmed at once; an existing account on that e-mail gets the
// site, as with its password. Returns a session token for the browser.
func (u *Users) LinkVerified(site, email, provider, sub string) (string, error) {
	email, err := normEmail(email)
	if err != nil {
		return "", err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.Accounts[email]
	if u.fullLocked(a, site) {
		return "", errUserTooMany
	}
	u.dropSiteLocked(site, a)
	if a == nil {
		a = &UserAccount{Email: email, Created: time.Now().Unix()}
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
	a.Confirmed, a.Confirm, a.ConfirmExp = true, "", 0
	a.setVia(provider, sub)
	tok, h := newToken()
	u.Sessions[h] = &userSession{Email: a.Email, Gen: a.Gen, Exp: time.Now().Add(userSessionTTL).Unix()}
	a.Last = time.Now().Unix()
	return tok, u.saveLocked()
}

// LoginVerified: sign-in on the website through Google or GitHub; the account
// must exist (it is opened from Moba). The provider verified the e-mail, so an
// account still waiting for confirmation is confirmed.
func (u *Users) LoginVerified(email, provider, sub string) (string, error) {
	email, err := normEmail(email)
	if err != nil {
		return "", err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.Accounts[email]
	if a == nil {
		return "", errUserNoMail
	}
	a.Confirmed, a.Confirm, a.ConfirmExp = true, "", 0
	a.setVia(provider, sub)
	tok, h := newToken()
	u.Sessions[h] = &userSession{Email: a.Email, Gen: a.Gen, Exp: time.Now().Add(userSessionTTL).Unix()}
	a.Last = time.Now().Unix()
	return tok, u.saveLocked()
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
// reauth: an account without a password confirmed the deletion through its provider.
func (u *Users) DeleteAccount(site, pw string, reauth bool) (string, []string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.ownerLocked(site)
	if a == nil {
		return "", nil, errUserNoAccount
	}
	if !reauth && !a.checkPassword(pw) {
		if !a.hasPassword() {
			return "", nil, errors.New("nalog nema lozinku: potvrdi brisanje prijavom preko Google-a ili GitHub-a")
		}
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
		u.saveKeepLocked()
	}
}

type UserStatus struct {
	Email     string   `json:"email,omitempty"`
	Confirmed bool     `json:"confirmed"`
	Sites     int      `json:"sites"`
	Password  bool     `json:"password"`            // 0.13.19: false = sign-in only through Via
	Via       []string `json:"via,omitempty"`       // google / github
	Providers []string `json:"providers,omitempty"` // what the gateway offers
	Reauth    bool     `json:"reauth,omitempty"`    // the deletion was confirmed through a provider
	Link      string   `json:"link,omitempty"`      // the one-time link to open in the browser
}

func (u *Users) Status(site string) UserStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	if a := u.ownerLocked(site); a != nil {
		return UserStatus{Email: a.Email, Confirmed: a.Confirmed, Sites: len(a.Sites), Password: a.hasPassword(), Via: a.via()}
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
	a.Last = time.Now().Unix()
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
	u.saveKeepLocked()
}

func (u *Users) LogoutAll(email string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if a := u.Accounts[email]; a != nil {
		a.Gen++
		u.saveKeepLocked()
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
	if u.saveLocked() != nil {
		return "", "" // no mail with a link that would not work
	}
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

// AdminUser: one account as the management sees it.
type AdminUser struct {
	Email     string   `json:"email"`
	Created   int64    `json:"created"`
	Confirmed bool     `json:"confirmed"`
	Password  bool     `json:"password"`
	Via       []string `json:"via,omitempty"`
	Last      int64    `json:"last,omitempty"`
	Sessions  int      `json:"sessions"`
	Sites     []string `json:"sites"`
}

// AdminList: every account, also those whose sites are not published yet,
// newest first (0.13.25).
func (u *Users) AdminList() []AdminUser {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now().Unix()
	ses := map[string]int{}
	for _, s := range u.Sessions {
		if a := u.Accounts[s.Email]; s.Exp >= now && a != nil && a.Gen == s.Gen {
			ses[s.Email]++
		}
	}
	out := []AdminUser{}
	for e, a := range u.Accounts {
		if e != a.Email {
			continue
		}
		out = append(out, AdminUser{Email: a.Email, Created: a.Created, Confirmed: a.Confirmed, Password: a.hasPassword(), Via: a.via(), Last: a.Last, Sessions: ses[a.Email], Sites: append([]string{}, a.Sites...)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Created != out[j].Created {
			return out[i].Created > out[j].Created
		}
		return out[i].Email < out[j].Email
	})
	return out
}

// deleteByMarker deletes the accounts whose e-mail has this one-way marker and
// that were opened by time t (the list of deletions, obrisano.go).
func (u *Users) deleteByMarker(marker string, t int64) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	gone := map[*UserAccount]bool{}
	for e, a := range u.Accounts {
		if e == a.Email && a.Created <= t && mailMarker(a.Email) == marker {
			gone[a] = true
		}
	}
	for e, a := range u.Accounts {
		if gone[a] {
			delete(u.Accounts, e)
		}
	}
	n := len(gone)
	if n > 0 {
		u.saveKeepLocked()
	}
	return n
}

// siteCreatedBefore: the site is on an account opened by time t.
func (u *Users) siteCreatedBefore(site string, t int64) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	a := u.ownerLocked(site)
	return a != nil && a.Created <= t
}

func (u *Users) hasAccount(email string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.Accounts[email] != nil
}
