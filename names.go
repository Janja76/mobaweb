package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Names: readable names (latica, pera-blog …) that map to a site ID.
// First come, first served; a name is bound to the owner's key, and each
// identity holds one name (claiming a new one releases the old one).

var nameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{1,30}[a-z0-9])$`)

// reservedNames: names nobody can claim — the service itself and its operator,
// technical names that look official, and names often used to deceive visitors.
// The operator can add more in <data>/reserved.txt (one name per line).
var reservedNames = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range []string{
		"about", "abuse", "access", "account", "admin", "administrator", "alpha", "amazon", "analytics",
		"anonymous", "api", "app", "apple", "assets", "auth", "autoconfig", "autodiscover", "bank", "banka", "beta",
		"billing", "blog", "cdn", "cenovnik", "cert", "cloud", "console", "contact", "cpanel", "css", "cvor",
		"dashboard", "data", "default", "domeni", "domains", "demo", "dev", "dns", "docs", "download", "email", "euprava", "example",
		"facebook", "fajlovi", "faq", "files", "fonts", "forum", "ftp", "gateway", "gmail", "google", "guest",
		"guide", "hearth", "help", "home", "host", "hosting", "hostmaster", "images", "imap", "img", "index",
		"info", "instagram", "internal", "intranet", "janja", "kapija", "komsija", "komsije", "kontakt", "korisnik",
		"legal", "localhost", "login", "logout", "mail", "manage", "media", "microsoft", "moba", "moba-web",
		"mobaweb", "moderator", "monitor", "mup", "nalog", "netflix", "news", "node", "none", "ns1", "ns2", "null",
		"oauth", "official", "ognjiste", "onama", "operator", "owner", "panel", "pay", "payment", "paypal",
		"placanje", "plesk", "pocetna", "podaci", "podrska", "pomoc", "pop", "pop3", "poreska", "posta",
		"postmaster", "preuzmi", "pricing", "prijava", "primer", "pristup", "privacy", "privatnost", "proba",
		"probni", "prodavnica", "proxy", "racun", "register", "registracija", "root", "sajt", "secure", "security",
		"server", "sftp", "shop", "signin", "signup", "sistem", "site", "smtp", "ssh", "ssl", "sso", "staging",
		"static", "statistika", "stats", "status", "store", "support", "sysadmin", "system", "terms", "test", "tls",
		"tunel", "tunnel", "undefined", "upload", "upravljanje", "uputstvo", "user", "uslovi", "verified", "vesti",
		"vlasnik", "vpn", "web", "webmail", "webmaster", "website", "whm", "wiki", "www", "zvanicno",
	} {
		m[n] = true
	}
	return m
}()

// extraReserved: names the operator reserved in reserved.txt.
var extraReserved struct {
	sync.RWMutex
	path string
	m    map[string]bool
	mod  time.Time
}

func isReserved(name string) bool {
	if reservedNames[name] {
		return true
	}
	e := &extraReserved
	e.Lock()
	defer e.Unlock()
	if e.path == "" {
		return false
	}
	if st, err := os.Stat(e.path); err == nil && !st.ModTime().Equal(e.mod) {
		e.mod, e.m = st.ModTime(), map[string]bool{}
		if b, err := os.ReadFile(e.path); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if l = strings.ToLower(strings.TrimSpace(l)); l != "" && !strings.HasPrefix(l, "#") {
					e.m[l] = true
				}
			}
		}
	}
	return e.m[name]
}

func checkName(name string) error {
	if !nameRe.MatchString(name) || strings.Contains(name, "--") {
		return errors.New("ime: 3–32 znaka, samo mala slova a–z, cifre i crtica (ne na početku i kraju)")
	}
	if isReserved(name) || strings.HasPrefix(name, previewPrefix) {
		return errors.New("to ime je rezervisano")
	}
	if siteIDRe.MatchString(name) {
		return errors.New("ime ne sme da liči na ID sajta")
	}
	return nil
}

var siteIDRe = regexp.MustCompile(`^h[a-z2-7]{16}$`)

type NameClaim struct {
	Name   string `json:"name"`
	PubKey string `json:"pubkey"`
	Time   int64  `json:"time"`
	Sig    string `json:"sig"`
}

func nameSigningBytes(name string, t int64) []byte {
	return []byte(fmt.Sprintf("moba-name-v1\n%s\n%d", name, t))
}

func signNameClaim(id *Identity, name string) NameClaim {
	t := time.Now().Unix()
	return NameClaim{Name: name, PubKey: id.PubB64(), Time: t,
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(id.Priv, nameSigningBytes(name, t)))}
}

// NameRecord keeps the owner's signed claim, so any other gateway can verify
// who owns a name on its own (needed when several gateways share names).
type NameRecord struct {
	Site    string     `json:"site"`
	Claimed int64      `json:"claimed"`
	Claim   *NameClaim `json:"claim,omitempty"`
}

type NameRegistry struct {
	path   string
	mu     sync.RWMutex
	byName map[string]NameRecord
	bySite map[string]string
}

func openNames(dir string) (*NameRegistry, error) {
	r := &NameRegistry{path: filepath.Join(dir, "names.json"), byName: map[string]NameRecord{}, bySite: map[string]string{}}
	if b, err := os.ReadFile(r.path); err == nil {
		if err := json.Unmarshal(b, &r.byName); err != nil {
			return nil, fmt.Errorf("names.json: %w", err)
		}
		for n, rec := range r.byName {
			r.bySite[rec.Site] = n
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return r, nil
}

func (r *NameRegistry) saveLocked() error {
	b, _ := json.MarshalIndent(r.byName, "", "  ")
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

// Claim verifies the signed claim and binds the name to the claimant's site.
// verifyNameClaim: the site a claim is signed by (fresh and correctly signed), without claiming.
func verifyNameClaim(c NameClaim) (string, error) {
	pub, err := decodePub(c.PubKey)
	if err != nil {
		return "", err
	}
	if d := time.Since(time.Unix(c.Time, 0)); d > 10*time.Minute || d < -10*time.Minute {
		return "", errors.New("zahtev je istekao, proveri sat na računaru")
	}
	sig, _ := base64.StdEncoding.DecodeString(c.Sig)
	if !ed25519.Verify(pub, nameSigningBytes(strings.ToLower(strings.TrimSpace(c.Name)), c.Time), sig) {
		return "", errors.New("potpis nije ispravan")
	}
	return siteIDFromPub(pub), nil
}

func (r *NameRegistry) Claim(c NameClaim) (string, error) {
	name := strings.ToLower(strings.TrimSpace(c.Name))
	pub, err := decodePub(c.PubKey)
	if err != nil {
		return "", err
	}
	if d := time.Since(time.Unix(c.Time, 0)); d > 10*time.Minute || d < -10*time.Minute {
		return "", errors.New("zahtev je istekao, proveri sat na računaru")
	}
	sig, _ := base64.StdEncoding.DecodeString(c.Sig)
	if !ed25519.Verify(pub, nameSigningBytes(name, c.Time), sig) {
		return "", errors.New("potpis nije ispravan")
	}
	site := siteIDFromPub(pub)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := checkName(name); err != nil {
		// a name that became reserved later stays with the site that already has it
		if rec, ok := r.byName[name]; !ok || rec.Site != site {
			return "", err
		}
	}
	if rec, ok := r.byName[name]; ok {
		if rec.Site == site {
			if rec.Claim == nil { // record from before 0.7: add the signature now
				c.Name = name
				rec.Claim = &c
				r.byName[name] = rec
				return name, r.saveLocked()
			}
			return name, nil
		}
		return "", errors.New("ime je već zauzeto")
	}
	if old, ok := r.bySite[site]; ok {
		delete(r.byName, old)
	}
	c.Name = name
	r.byName[name] = NameRecord{Site: site, Claimed: time.Now().Unix(), Claim: &c}
	r.bySite[site] = name
	return name, r.saveLocked()
}

func (r *NameRegistry) Lookup(name string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.byName[strings.ToLower(name)]
	return rec.Site, ok
}

// Release frees the name held by a site (when the operator deletes the account).
func (r *NameRegistry) Release(site string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n, ok := r.bySite[site]; ok {
		delete(r.byName, n)
		delete(r.bySite, site)
		r.saveLocked()
	}
}

// Export lists every name with its signed claim (for syncing gateways later).
func (r *NameRegistry) Export() []map[string]any {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []map[string]any{}
	names := make([]string, 0, len(r.byName))
	for n := range r.byName {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		rec := r.byName[n]
		out = append(out, map[string]any{"name": n, "site": rec.Site, "claimed": rec.Claimed, "claim": rec.Claim})
	}
	return out
}

// VerifyClaim checks a stored claim on its own (no clock check: it is history).
func VerifyClaim(c *NameClaim) (site string, ok bool) {
	if c == nil {
		return "", false
	}
	pub, err := decodePub(c.PubKey)
	if err != nil {
		return "", false
	}
	sig, _ := base64.StdEncoding.DecodeString(c.Sig)
	if !ed25519.Verify(pub, nameSigningBytes(c.Name, c.Time), sig) {
		return "", false
	}
	return siteIDFromPub(pub), true
}

func (r *NameRegistry) NameOf(site string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.bySite[site]
}

func setReservedFile(dataDir string) {
	extraReserved.Lock()
	extraReserved.path = filepath.Join(dataDir, "reserved.txt")
	extraReserved.Unlock()
}

// checkNameFormat: only the form of a name (the operator may give out reserved names).
func checkNameFormat(name string) error {
	if !nameRe.MatchString(name) || strings.Contains(name, "--") {
		return errors.New("ime: 3–32 znaka, samo mala slova a–z, cifre i crtica (ne na početku i kraju)")
	}
	if strings.HasPrefix(name, previewPrefix) {
		return errors.New("imena koja počinju sa „pregled-“ služe za linkove za pregled")
	}
	if siteIDRe.MatchString(name) {
		return errors.New("ime ne sme da liči na ID sajta")
	}
	return nil
}

// Assign: the operator gives a site a name (reserved names included). The
// site's previous name is freed. An empty name only frees the current one.
func (r *NameRegistry) Assign(site, name string) error {
	name = strings.ToLower(strings.TrimSpace(name))
	r.mu.Lock()
	defer r.mu.Unlock()
	if name != "" {
		if err := checkNameFormat(name); err != nil {
			return err
		}
		if rec, ok := r.byName[name]; ok {
			if rec.Site == site {
				return nil
			}
			return errors.New("ime već koristi drugi sajt")
		}
	}
	if old, ok := r.bySite[site]; ok {
		delete(r.byName, old)
		delete(r.bySite, site)
	}
	if name != "" {
		r.byName[name] = NameRecord{Site: site, Claimed: time.Now().Unix()}
		r.bySite[site] = name
	}
	return r.saveLocked()
}
