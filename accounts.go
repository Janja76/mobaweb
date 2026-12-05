package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Accounts: who may publish through this gateway, until when and how much.
//
//   trial    — a new identity: Policy.TrialDays days, up to Policy.TrialMB
//   active   — approved by the operator (Until = 0 means no time limit)
//   pending  — waiting for approval (when trials are switched off)
//   blocked  — removed by the operator
//
// When the period ends the site keeps working for Policy.GraceDays more days
// ("grace"), then it is switched off ("suspended") until the operator extends it.

const (
	accTrial   = "trial"
	accActive  = "active"
	accPending = "pending"
	accBlocked = "blocked"

	// effective states
	stOK        = "ok"
	stGrace     = "grace"
	stSuspended = "suspended"
	stPending   = "pending"
	stBlocked   = "blocked"
)

type Account struct {
	Site    string `json:"site"`
	Status  string `json:"status"`
	Until   int64  `json:"until"`  // unix; 0 = bez roka
	MaxMB   int64  `json:"max_mb"` // 0 = ograničenje kapije
	Created int64  `json:"created"`
	IP      string `json:"ip,omitempty"` // adresa sa koje je nalog otvoren
	Note    string `json:"note,omitempty"`
}

type Policy struct {
	Trial       bool   `json:"trial"`         // novi korisnici dobijaju probni period
	TrialDays   int    `json:"trial_days"`    // trajanje probnog perioda
	TrialMB     int64  `json:"trial_mb"`      // najveći sajt u probnom periodu
	GraceDays   int    `json:"grace_days"`    // poček posle isteka
	TrialsPerIP int    `json:"trials_per_ip"` // novih probnih naloga sa jedne adrese za 30 dana
	Contact     string `json:"contact"`       // kako korisnik stiže do operatera (prikazuje se u panelu)
	// IPLimits: izuzeci za pojedine adrese (npr. škola u kojoj svi dele jednu adresu)
	IPLimits map[string]int `json:"ip_limits,omitempty"`
	// RequireUser (0.13.15): objava i izbor imena tek kad je sajt vezan za nalog na
	// sajtu kapije sa potvrđenim mejlom. Sajtovi otvoreni pre RequireUserSince mogu
	// bez naloga još userGraceDays dana.
	RequireUser      bool  `json:"require_user"`
	RequireUserSince int64 `json:"require_user_since,omitempty"`
	// SitesPerUser (0.13.33): najviše sajtova na jednom nalogu (mejlu); svaki se
	// i dalje posebno odobrava. 0 = podrazumevano (defaultSitesPerUser).
	SitesPerUser int `json:"sites_per_user,omitempty"`
	// TrialUntil (0.13.34): probni period traje do ovog trenutka (unix), umesto
	// TrialDays dana, dok je u budućnosti. Čuvanje pravila produžava i postojeće
	// probne naloge do tog dana. 0 = ne važi.
	TrialUntil int64 `json:"trial_until,omitempty"`
	// TrialsPerUser (0.13.34): koliko sajtova jednog naloga (mejla) dobija probni
	// period bez odobrenja; sledeći čekaju operatera. 0 = 1 (ranije ponašanje).
	TrialsPerUser int `json:"trials_per_user,omitempty"`
}

// trialsPerUser: the limit in force.
func (p Policy) trialsPerUser() int {
	if p.TrialsPerUser > 0 {
		return p.TrialsPerUser
	}
	return 1
}

// trialEnd: when a trial opened now ends.
func (p Policy) trialEnd(now int64) int64 {
	if p.TrialUntil > now {
		return p.TrialUntil
	}
	return now + int64(p.TrialDays)*86400
}

const defaultSitesPerUser = 5

// sitesPerUser: the limit in force.
func (p Policy) sitesPerUser() int {
	if p.SitesPerUser > 0 {
		return p.SitesPerUser
	}
	return defaultSitesPerUser
}

// userGraceDays: how long sites that existed before "Nalog obavezan" was switched
// on may still publish without an account.
const userGraceDays = 30

const otherTrialNote = "na istom nalogu već postoji probni sajt; drugi čeka odobrenje"

const reopenNote = "nalog je ranije obrisan, ponovna objava čeka odobrenje"

type Accounts struct {
	dir string
	mu  sync.RWMutex
	acc map[string]*Account
	pol Policy
	// used: every key that ever had an account here. It outlives "Obriši", so a
	// deleted site that is published again waits for approval instead of
	// starting a fresh trial.
	used map[string]int64
}

func openAccounts(dataDir string, existing []string) (*Accounts, error) {
	a := &Accounts{dir: dataDir, acc: map[string]*Account{}, used: map[string]int64{},
		pol: Policy{Trial: true, TrialDays: 30, TrialMB: 10, GraceDays: 5, TrialsPerIP: 3, RequireUser: true}}
	if b, err := os.ReadFile(filepath.Join(dataDir, "policy.json")); err == nil {
		if err := json.Unmarshal(b, &a.pol); err != nil {
			return nil, fmt.Errorf("policy.json: %w", err)
		}
	}
	if a.pol.RequireUser && a.pol.RequireUserSince == 0 {
		// first start with "Nalog obavezan" (a new gateway, or an older policy.json
		// without the field): sites already here get userGraceDays to open one
		a.pol.RequireUserSince = time.Now().Unix()
		if err := writeJSONFile(filepath.Join(dataDir, "policy.json"), a.pol); err != nil {
			return nil, err
		}
	}
	b, err := os.ReadFile(filepath.Join(dataDir, "accounts.json"))
	switch {
	case err == nil:
		var list []*Account
		if err := json.Unmarshal(b, &list); err != nil {
			return nil, fmt.Errorf("accounts.json: %w", err)
		}
		for _, x := range list {
			a.acc[x.Site] = x
		}
	case os.IsNotExist(err):
		// first start with accounts: sites that are already here stay, without a time limit
		now := time.Now().Unix()
		for _, s := range existing {
			a.acc[s] = &Account{Site: s, Status: accActive, Created: now, Note: "objavljen pre uvođenja naloga"}
		}
		if err := a.saveLocked(); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	loadJSON(a.usedPath(), &a.used) // a damaged file is kept and not written over (corrupt.go)
	if a.used == nil {
		a.used = map[string]int64{}
	}
	grew := false
	for site, x := range a.acc { // accounts opened before this list existed
		if a.used[site] == 0 {
			a.used[site], grew = x.Created, true
		}
	}
	if grew {
		a.saveUsedLocked()
	}
	return a, nil
}

func (a *Accounts) usedPath() string { return filepath.Join(a.dir, "known-keys.json") }

func (a *Accounts) saveUsedLocked() error { return writeJSONFile(a.usedPath(), a.used) }

func (a *Accounts) saveLocked() error {
	list := make([]*Account, 0, len(a.acc))
	for _, x := range a.acc {
		list = append(list, x)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Created < list[j].Created })
	return writeJSONFile(filepath.Join(a.dir, "accounts.json"), list)
}

func (a *Accounts) Policy() Policy {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.pol
}

func (a *Accounts) SetPolicy(p Policy) error {
	if p.TrialDays < 1 || p.TrialDays > 3650 || p.TrialMB < 1 || p.TrialMB > 10000 || p.GraceDays < 0 || p.GraceDays > 365 || p.TrialsPerIP < 1 || p.TrialsPerIP > 1000 {
		return errors.New("vrednosti su van dozvoljenog opsega")
	}
	if len(p.Contact) > 200 {
		return errors.New("kontakt je predugačak")
	}
	if p.SitesPerUser < 0 || p.SitesPerUser > 100 {
		return errors.New("broj sajtova po nalogu mora biti od 1 do 100")
	}
	if p.TrialsPerUser < 0 || p.TrialsPerUser > 100 {
		return errors.New("broj probnih sajtova po nalogu mora biti od 1 do 100")
	}
	if p.TrialUntil < 0 || p.TrialUntil > time.Now().Unix()+10*366*86400 {
		return errors.New("kraj probnog perioda nije ispravan")
	}
	if len(p.IPLimits) > 500 {
		return errors.New("previše izuzetaka")
	}
	for ip, n := range p.IPLimits {
		if net.ParseIP(ip) == nil || n < 1 || n > 10000 {
			return fmt.Errorf("izuzetak nije ispravan: %s = %d", ip, n)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case !p.RequireUser:
		p.RequireUserSince = 0
	case a.pol.RequireUser && a.pol.RequireUserSince != 0:
		p.RequireUserSince = a.pol.RequireUserSince // the deadline does not move on every save
	default:
		p.RequireUserSince = time.Now().Unix()
	}
	old := a.pol
	a.pol = p
	if err := writeJSONFile(filepath.Join(a.dir, "policy.json"), p); err != nil {
		return err
	}
	// a free period until a date, or a bigger trial size, also reaches the trials
	// already running (an operator's own limit on one account stays)
	now, changed := time.Now().Unix(), false
	for _, x := range a.acc {
		if x.Status != accTrial {
			continue
		}
		if p.TrialUntil > now && x.Until != 0 && x.Until < p.TrialUntil {
			x.Until, changed = p.TrialUntil, true
		}
		if x.MaxMB == old.TrialMB && p.TrialMB > x.MaxMB {
			x.MaxMB, changed = p.TrialMB, true
		}
	}
	if changed {
		return a.saveLocked()
	}
	return nil
}

func (a *Accounts) Get(site string) (Account, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	x, ok := a.acc[site]
	if !ok {
		return Account{}, false
	}
	return *x, true
}

// stateOf: effective state of an account right now.
func stateOf(x Account, graceDays int, now int64) string {
	switch x.Status {
	case accBlocked:
		return stBlocked
	case accPending:
		return stPending
	}
	if x.Until == 0 || now <= x.Until {
		return stOK
	}
	if now <= x.Until+int64(graceDays)*86400 {
		return stGrace
	}
	return stSuspended
}

// State of a site; a site without an account is "ok" (it has nothing published).
func (a *Accounts) State(site string) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	x, ok := a.acc[site]
	if !ok {
		return stOK
	}
	return stateOf(*x, a.pol.GraceDays, time.Now().Unix())
}

// Open creates the account at first publish. Returns the account, or an error
// the user can read. mailKey (from the site's confirmed account on the gateway
// site, "" without one) and others (the other sites on that account) give one
// trial per e-mail: a second site waits for the operator.
func (a *Accounts) Open(site, ip, mailKey string, others []string) (Account, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if x, ok := a.acc[site]; ok {
		return *x, false, nil
	}
	now := time.Now().Unix()
	x := &Account{Site: site, Created: now, IP: ip}
	// sites of the same account that already had an account (a trial or not);
	// a used e-mail with none of them left still counts as one
	had := 0
	for _, o := range others {
		if o != site && a.used[o] != 0 {
			had++
		}
	}
	if had == 0 && mailKey != "" && a.used[mailKey] != 0 {
		had = 1
	}
	otherTrial := had >= a.pol.trialsPerUser()
	if a.used[site] != 0 {
		// this key already had an account that was deleted: no second trial
		x.Status = accPending
		x.Note = reopenNote
	} else if a.pol.Trial && otherTrial {
		x.Status = accPending
		x.Note = otherTrialNote
	} else if a.pol.Trial {
		n := 0
		for _, o := range a.acc {
			if o.IP == ip && ip != "" && now-o.Created < 30*86400 {
				n++
			}
		}
		limit := a.pol.TrialsPerIP
		if v, ok := a.pol.IPLimits[ip]; ok {
			limit = v
		}
		if n >= limit {
			return Account{}, false, &ipLimitError{ip: ip, n: n}
		}
		x.Status, x.Until, x.MaxMB = accTrial, a.pol.trialEnd(now), a.pol.TrialMB
	} else {
		x.Status = accPending
	}
	a.acc[site] = x
	if a.used[site] == 0 || (mailKey != "" && a.used[mailKey] == 0) {
		if a.used[site] == 0 {
			a.used[site] = now
		}
		if mailKey != "" && a.used[mailKey] == 0 {
			a.used[mailKey] = now
		}
		a.saveUsedLocked()
	}
	return *x, true, a.saveLocked()
}

type ipLimitError struct {
	ip string
	n  int
}

func (e *ipLimitError) Error() string {
	return fmt.Sprintf("sa ove adrese (%s) je već otvoreno %d probnih naloga u poslednjih 30 dana. Javi se operateru kapije.", e.ip, e.n)
}

// Update changes an account from the admin page.
func (a *Accounts) Update(site string, fn func(*Account)) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	x, ok := a.acc[site]
	if !ok {
		return errors.New("nalog ne postoji")
	}
	fn(x)
	return a.saveLocked()
}

func (a *Accounts) Delete(site string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.acc, site)
	return a.saveLocked()
}

func (a *Accounts) List() []Account {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]Account, 0, len(a.acc))
	for _, x := range a.acc {
		out = append(out, *x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out
}

// ---------- what the gateway asks ----------

// offline: the site must not be served or replicated (blocked, suspended, pending).
func (g *Gateway) offline(site string) bool {
	if g.blocked(site) {
		return true
	}
	s := g.accounts.State(site)
	return s == stSuspended || s == stPending
}

func writeSuspended(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "86400")
	noticePage(w, http.StatusServiceUnavailable, "Sajt je trenutno ugašen", "Vlasnik sajta treba da produži korišćenje.",
		"This site is switched off", "The owner of the site needs to renew it.")
}

// AccountInfo is public (by site ID): the owner's panel shows it.
type AccountInfo struct {
	Exists    bool   `json:"exists"`
	Status    string `json:"status"`     // trial / active / pending / blocked
	State     string `json:"state"`      // ok / grace / suspended / pending / blocked
	Until     int64  `json:"until"`      // 0 = bez roka
	OffAt     int64  `json:"off_at"`     // kada se gasi (until + poček), 0 = nikad
	MaxMB     int64  `json:"max_mb"`     // 0 = ograničenje kapije
	TrialDays int    `json:"trial_days"` // šta dobija novi korisnik
	TrialMB   int64  `json:"trial_mb"`
	// TrialUntil: probni period traje do ovog dana (0 = TrialDays dana)
	TrialUntil int64  `json:"trial_until,omitempty"`
	Trial      bool   `json:"trial"`
	Contact    string `json:"contact"`
	// NeedUser: objava čeka nalog na sajtu kapije sa potvrđenim mejlom;
	// UserBy: do kada stari sajt može da objavljuje bez naloga (0 = ne može / ne treba)
	NeedUser bool  `json:"need_user,omitempty"`
	UserBy   int64 `json:"user_by,omitempty"`
	// the gateway is under maintenance (0.13.27): sites show a maintenance page
	Maint      bool   `json:"maint,omitempty"`
	MaintUntil int64  `json:"maint_until,omitempty"`
	MaintNote  string `json:"maint_note,omitempty"`
}

func (g *Gateway) accountInfo(site string) AccountInfo {
	p := g.accounts.Policy()
	info := AccountInfo{TrialDays: p.TrialDays, TrialMB: p.TrialMB, Trial: p.Trial, Contact: p.Contact}
	if p.TrialUntil > time.Now().Unix() {
		info.TrialUntil = p.TrialUntil
	}
	if m := g.maint.get(); m.On {
		info.Maint, info.MaintUntil, info.MaintNote = true, m.Until, m.Note
	}
	info.NeedUser, info.UserBy = g.userGate(site)
	x, ok := g.accounts.Get(site)
	if !ok {
		info.State = stOK
		return info
	}
	info.Exists, info.Status, info.Until, info.MaxMB = true, x.Status, x.Until, x.MaxMB
	info.State = stateOf(x, p.GraceDays, time.Now().Unix())
	if g.blocked(site) {
		info.State = stBlocked
	}
	if x.Until != 0 {
		info.OffAt = x.Until + int64(p.GraceDays)*86400
	}
	return info
}

// purgeSite removes a site from the gateway and the network for good: its copy,
// name, account, statistics, recovery copy, queued messages and bookings. Only
// the trial markers stay (no second trial for the same key or e-mail).
func (g *Gateway) purgeSite(site string) error {
	g.takeDown(site)
	g.stats.Forget(site)
	g.ownerStats.Forget(site)
	g.recovery.Remove(site)
	g.bookings.Forget(site)
	g.phones.dropSite(site)
	g.names.Release(site)
	g.totals.Forget(site) // 0.40.0
	err := g.accounts.Delete(site)
	g.mu.RLock()
	if s := g.owners[site]; s != nil {
		s.fc.Close()
	}
	g.mu.RUnlock()
	g.notifyHolders(site)
	return err
}

// MarkTrialUsed: a trial marker (site or e-mail) that must stay after deletion.
func (a *Accounts) MarkTrialUsed(key string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if key != "" && a.used[key] == 0 {
		a.used[key] = time.Now().Unix()
		a.saveUsedLocked()
	}
}

// userGate: with "Nalog obavezan", must this site still open (or confirm) its
// account before publishing? by != 0: an older site that may publish without one
// until then.
func (g *Gateway) userGate(site string) (need bool, by int64) {
	p := g.accounts.Policy()
	if !p.RequireUser || g.users == nil || g.users.Status(site).Confirmed {
		return false, 0
	}
	if x, ok := g.accounts.Get(site); ok && x.Created < p.RequireUserSince {
		if end := p.RequireUserSince + userGraceDays*86400; time.Now().Unix() <= end {
			return false, end
		}
	}
	return true, 0
}

// errNeedUser: the text the owner sees in Moba when the account is missing.
func (g *Gateway) errNeedUser(site string) error {
	if st := g.users.Status(site); st.Email != "" {
		return fmt.Errorf("nalog za %s još nije potvrđen: otvori link iz mejla koji ti je kapija poslala (proveri i neželjenu poštu), pa objavi ponovo", st.Email)
	}
	return errors.New("pre objave i izbora imena otvori nalog: u Mobi upiši mejl i lozinku (nalog na sajtu kapije), pa potvrdi mejl. Probni period počinje prvom objavom posle potvrde")
}

// mailKey: the trial marker of the site's confirmed account ("" without one).
func (g *Gateway) mailKey(site string) (string, []string) {
	if g.users == nil {
		return "", nil
	}
	email, sites := g.users.Owner(site)
	if email == "" {
		return "", nil
	}
	return mailMarker(email), sites
}

// mailMarker: the one-way trial marker of an e-mail (the address cannot be read from it).
// Gmail addresses count in their basic form (no dots, nothing after "+"), so
// ime.prezime+1@gmail.com is not a new e-mail for the trial.
func mailMarker(email string) string {
	h := sha256.Sum256([]byte("moba-nalog:" + trialEmail(email)))
	return "mail:" + hex.EncodeToString(h[:12])
}

func trialEmail(email string) string {
	e := strings.ToLower(strings.TrimSpace(email))
	at := strings.LastIndexByte(e, '@')
	if at < 0 {
		return e
	}
	local, dom := e[:at], e[at+1:]
	if dom == "googlemail.com" {
		dom = "gmail.com"
	}
	if dom == "gmail.com" {
		if i := strings.IndexByte(local, '+'); i >= 0 {
			local = local[:i]
		}
		local = strings.ReplaceAll(local, ".", "")
	}
	return local + "@" + dom
}

// checkPublish decides whether this bundle may be published.
func (g *Gateway) checkPublish(m *Manifest, ip string) (int, error) {
	if g.blocked(m.Site) {
		return http.StatusForbidden, errors.New("ovaj sajt je uklonjen sa kapije")
	}
	if need, _ := g.userGate(m.Site); need {
		return http.StatusForbidden, g.errNeedUser(m.Site) // 403: older Mobas show this text to the owner too
	}
	mk, others := g.mailKey(m.Site)
	x, created, err := g.accounts.Open(m.Site, ip, mk, others)
	if err != nil {
		var le *ipLimitError
		if errors.As(err, &le) {
			g.limitRefused(le)
		}
		return http.StatusForbidden, err
	}
	if created {
		g.newAccount(x)
	}
	p := g.accounts.Policy()
	contact := ""
	if p.Contact != "" {
		contact = " Kontakt: " + p.Contact
	}
	switch stateOf(x, p.GraceDays, time.Now().Unix()) {
	case stBlocked:
		return http.StatusForbidden, errors.New("ovaj sajt je uklonjen sa kapije")
	case stPending:
		if x.Note == otherTrialNote {
			return http.StatusForbidden, fmt.Errorf("na tvom nalogu već postoji probni sajt (bez odobrenja ih može biti %d), pa ovaj čeka odobrenje operatera kapije.%s", p.trialsPerUser(), contact)
		}
		return http.StatusForbidden, errors.New("nalog čeka odobrenje operatera kapije." + contact)
	case stSuspended:
		return http.StatusPaymentRequired, errors.New("period korišćenja je istekao i sajt je ugašen. Javi se operateru da ga produži." + contact)
	}
	if x.MaxMB > 0 && m.TotalSize() > x.MaxMB<<20 {
		return http.StatusRequestEntityTooLarge, fmt.Errorf("sajt ima %.1f MB, a tvoj nalog dozvoljava do %d MB.%s", float64(m.TotalSize())/(1<<20), x.MaxMB, contact)
	}
	return 0, nil
}

// ---------- admin ----------

// The admin key is a random string in <data>/admin.key (readable only by the
// gateway's user). Whoever knows it can sign in at /_moba/admin.
func loadAdminKey(dataDir string) (string, error) {
	p := filepath.Join(dataDir, "admin.key")
	if b, err := os.ReadFile(p); err == nil {
		if k := strings.TrimSpace(string(b)); len(k) >= 20 {
			return k, nil
		}
	}
	buf := make([]byte, 18)
	rand.Read(buf)
	k := b32.EncodeToString(buf)
	if err := os.WriteFile(p, []byte(k+"\n"), 0o600); err != nil {
		return "", err
	}
	log.Printf("napravljen ključ za upravljanje: %s", p)
	return k, nil
}

func (g *Gateway) isAdmin(r *http.Request) bool {
	return g.sec.valid(g.adminToken(r))
}

func (g *Gateway) handleAdmin(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/_moba/admin")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	switch {
	case p == "" || p == "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'")
		w.Write([]byte(adminHTML))
	case p == "/login" && r.Method == http.MethodPost:
		ip := g.clientIP(r)
		if !g.sameOrigin(r) {
			http.Error(w, "zabranjeno", http.StatusForbidden)
			return
		}
		if !g.loginLimit.Allow(ip) || g.sec.locked() {
			http.Error(w, "previše pokušaja, prijava je zaključana na 15 minuta", http.StatusTooManyRequests)
			return
		}
		var req struct {
			Key  string `json:"key"`
			Code string `json:"code"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req)
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.Key)), []byte(g.adminKey)) != 1 {
			// wrong keys are slowed down per address only: a global lock here would
			// let anyone keep the operator out; the lock is for wrong codes (key known)
			g.sec.audit(ip, "prijava odbijena", "pogrešan ključ")
			log.Printf("upravljanje: pogrešan ključ sa %s", ip)
			http.Error(w, "pogrešan ključ", http.StatusForbidden)
			return
		}
		if g.sec.twoFactorOn() {
			if strings.TrimSpace(req.Code) == "" {
				w.Header().Set("X-Moba-Need", "code")
				http.Error(w, "upiši kod iz aplikacije", http.StatusUnauthorized)
				return
			}
			if !g.sec.checkCode(req.Code) {
				g.sec.failed()
				g.sec.audit(ip, "prijava odbijena", "pogrešan kod")
				w.Header().Set("X-Moba-Need", "code")
				http.Error(w, "kod nije ispravan", http.StatusForbidden)
				return
			}
		}
		g.setAdminCookie(w, g.sec.newSession(ip, r.UserAgent()), int(sessionMax/time.Second))
		g.sec.audit(ip, "prijava", "")
		writeJSON(w, map[string]any{"ok": true})
	case p == "/logout" && r.Method == http.MethodPost:
		g.sec.end(g.adminToken(r))
		g.setAdminCookie(w, "", -1)
		writeJSON(w, map[string]any{"ok": true})
	default:
		if !g.isAdmin(r) {
			http.Error(w, "prijavi se", http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodPost && (r.Header.Get("X-Moba-Admin") != "1" || !g.sameOrigin(r)) {
			http.Error(w, "zabranjeno", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodPost && r.Header.Get("Sec-Fetch-Site") != "" && !g.sameOrigin(r) {
			http.Error(w, "zabranjeno", http.StatusForbidden) // another site asking for our data
			return
		}
		switch p {
		case "/state":
			g.adminState(w)
		case "/account":
			g.adminAccount(w, r)
		case "/policy":
			g.adminPolicy(w, r)
		case "/contact":
			g.adminContact(w, r)
		case "/notify":
			g.adminNotify(w, r, false)
		case "/notify/test":
			g.adminNotify(w, r, true)
		case "/oauth":
			g.adminOAuth(w, r)
		case "/gsc": // 0.27.0
			g.adminGSC(w, r)
		case "/nalozi":
			g.adminUsers(w, r)
		case "/odrzavanje":
			g.adminMaint(w, r)
		case "/backup":
			g.adminBackup(w, r)
		case "/zdravlje":
			g.adminHealth(w, r)
		case "/security":
			g.adminSecurity(w, r)
		case "/logout-all":
			if r.Method != http.MethodPost { // changes state: POST only (with the origin check above)
				http.Error(w, "POST", http.StatusMethodNotAllowed)
				return
			}
			g.sec.endAll()
			g.setAdminCookie(w, "", -1)
			g.sec.audit(g.clientIP(r), "odjava svih sesija", "")
			writeJSON(w, map[string]any{"ok": true})
		case "/2fa/setup", "/2fa/enable", "/2fa/disable":
			g.adminTwoFactor(w, r, strings.TrimPrefix(p, "/2fa/"))
		default:
			http.NotFound(w, r)
		}
	}
}

// adminConn: the owner's computer as the gateway sees it now (kept in memory only, while connected).
type adminConn struct {
	IP      string `json:"ip"`
	Version string `json:"version,omitempty"`
	Since   int64  `json:"since"`
	City    string `json:"city,omitempty"`
}

func (g *Gateway) adminState(w http.ResponseWriter) {
	pol := g.accounts.Policy()
	now := time.Now().Unix()
	type row struct {
		Account
		Name   string     `json:"name"`
		URL    string     `json:"url"`
		State  string     `json:"state"`
		OffAt  int64      `json:"off_at"`
		KB     int64      `json:"kb"`
		Online bool       `json:"online"`
		Queued int        `json:"queued"`
		Views7 int        `json:"views7"`
		Domain string     `json:"domain,omitempty"` // own domain ("…, čeka" while not connected)
		Conn   *adminConn `json:"conn,omitempty"`   // 0.21.2: the owner's computer, while it is connected
	}
	views, week := g.stats.Series(30)
	rows := []row{}
	g.mu.RLock()
	for _, x := range g.accounts.List() {
		r := row{Account: x, Name: g.names.NameOf(x.Site), URL: g.siteURL(x.Site), State: stateOf(x, pol.GraceDays, now), Queued: g.queuedCount(x.Site)}
		if g.blocked(x.Site) {
			r.State = stBlocked
		}
		if x.Until != 0 {
			r.OffAt = x.Until + int64(pol.GraceDays)*86400
		}
		if st := g.store.Get(x.Site); st != nil {
			r.KB = (st.Manifest.TotalSize() + 1023) / 1024
		}
		if s := g.owners[x.Site]; s != nil {
			r.Online = true
			r.Conn = &adminConn{IP: s.remote, Version: s.version, Since: s.since.Unix(), City: s.city}
		}
		r.Views7 = week[x.Site]
		if e, ok := g.domains.BySite(x.Site); ok {
			r.Domain = e.Domain
			if e.State != "ok" {
				r.Domain += " (čeka)"
			}
		}
		rows = append(rows, r)
	}
	nodes, comps := len(g.sessions), g.onlineComputersLocked()
	g.mu.RUnlock()
	tv, tn, tc := g.totals.Get()
	writeJSON(w, map[string]any{"contacts": g.contacts.List(), "total_views": tv, "total_nodes": tn, "computers": comps, "total_computers": tc, "views": views, "accounts": rows, "policy": pol, "nodes": nodes, "now": now, "version": version, "base": g.getBase(), "broken": brokenView(g.dataDir)}) // broken: 0.23.0, damaged files
}

func (g *Gateway) adminAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Site   string  `json:"site"`
		Action string  `json:"action"` // approve / block / unblock / delete / edit
		Months int     `json:"months"` // approve: 0 = bez roka
		Until  *int64  `json:"until"`  // edit: tačan datum (unix), 0 = bez roka
		MaxMB  *int64  `json:"max_mb"`
		Note   *string `json:"note"`
		Name   *string `json:"name"` // name: dodeli ime (i rezervisano), "" = oslobodi
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if !siteIDRe.MatchString(req.Site) {
		http.Error(w, "nepoznat sajt", http.StatusBadRequest)
		return
	}
	var err error
	now := time.Now()
	switch req.Action {
	case "approve":
		if req.Months < 0 || req.Months > 120 {
			http.Error(w, "broj meseci nije ispravan", http.StatusBadRequest)
			return
		}
		err = g.accounts.Update(req.Site, func(x *Account) {
			x.Status = accActive
			if x.Note == reopenNote {
				x.Note = "ranije obrisan, ponovo odobren"
			}
			if req.Months == 0 {
				x.Until = 0
			} else {
				from := now
				if x.Until > now.Unix() { // produženje se nadovezuje na preostalo vreme
					from = time.Unix(x.Until, 0)
				}
				x.Until = from.AddDate(0, req.Months, 0).Unix()
			}
			if req.MaxMB != nil && *req.MaxMB >= 0 {
				x.MaxMB = *req.MaxMB
			}
		})
	case "block":
		err = g.accounts.Update(req.Site, func(x *Account) { x.Status = accBlocked })
	case "unblock":
		err = g.accounts.Update(req.Site, func(x *Account) { x.Status = accActive })
	case "edit":
		err = g.accounts.Update(req.Site, func(x *Account) {
			if req.Until != nil && *req.Until >= 0 {
				x.Until = *req.Until
			}
			if req.MaxMB != nil && *req.MaxMB >= 0 && *req.MaxMB <= 100000 {
				x.MaxMB = *req.MaxMB
			}
			if req.Note != nil && len(*req.Note) <= 500 {
				x.Note = *req.Note
			}
		})
	case "name":
		if req.Name == nil {
			http.Error(w, "nedostaje ime", http.StatusBadRequest)
			return
		}
		if err := g.names.Assign(req.Site, *req.Name); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		g.tellOwner(req.Site)
	case "delete":
		email := g.users.Status(req.Site).Email
		g.users.RemoveSite(req.Site)
		err = g.purgeSite(req.Site)
		g.ledger.add("sajt", req.Site)
		if email != "" && !g.users.hasAccount(email) { // the account had no other site
			g.ledger.add("nalog", mailMarker(email))
		}
	default:
		http.Error(w, "nepoznata akcija", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	log.Printf("upravljanje: %s %s", req.Action, req.Site)
	detail := req.Site
	if req.Action == "name" && req.Name != nil {
		detail += " → " + *req.Name
	}
	g.sec.audit(g.clientIP(r), req.Action, detail)
	g.notifyHolders(req.Site) // neighbours drop or re-fetch their copies right away
	writeJSON(w, map[string]any{"ok": true})
}

func (g *Gateway) adminPolicy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var p Policy
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&p); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	p.Contact = strings.TrimSpace(p.Contact)
	old := g.accounts.Policy()
	if p.IPLimits == nil && r.URL.Query().Get("keep_ip") == "1" {
		p.IPLimits = old.IPLimits
	}
	if err := g.accounts.SetPolicy(p); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	g.sec.audit(g.clientIP(r), "pravila izmenjena", "")
	writeJSON(w, map[string]any{"ok": true})
}
