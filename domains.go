package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Custom domains: www.mojafirma.rs instead of name.mobaweb.rs.
//
// The owner asks for it in Moba (a request signed with the site key, which
// covers the domain too). The gateway connects the domain only when both are
// true: the domain's DNS carries the TXT record _moba.<domain> = moba=<site>
// (so whoever controls the domain agrees), and the domain really reaches this
// gateway (it answers a random code over http). Caddy then gets a certificate
// on demand, asking the gateway first whether the domain is allowed. The
// other variant (mojafirma.rs ↔ www.mojafirma.rs) redirects to the chosen one
// when it also points here, and the name.mobaweb.rs address may redirect to
// the domain. The TXT record is checked again every day; when it disappears
// the domain stops working (the domain may have changed hands).

const domainsTarget = "domeni" // CNAME target: domeni.<gateway domain>, DNS only (grey cloud)

type DomainEntry struct {
	Site         string `json:"site"`
	Domain       string `json:"domain"`
	Alt          string `json:"alt,omitempty"`     // the other variant, when it also points here
	Redirect     bool   `json:"redirect"`          // name.mobaweb.rs → the domain
	State        string `json:"state"`             // pending / ok
	Err          string `json:"error,omitempty"`   // why it is not connected yet
	Since        int64  `json:"since,omitempty"`   // connected since
	Checked      int64  `json:"checked"`           // last check
	Asked        int64  `json:"asked"`             // when the owner asked for it
	Missing      int64  `json:"missing,omitempty"` // first time the TXT record was not found (ok domains)
	ErrEN        string `json:"error_en,omitempty"`
	Proxied      bool   `json:"proxied,omitempty"`      // goes through the Cloudflare proxy
	Unregistered bool   `json:"unregistered,omitempty"` // nobody has bought the name yet
	// health of a connected domain
	CertUntil    int64         `json:"cert_until,omitempty"`
	CertIssuer   string        `json:"cert_issuer,omitempty"`
	CertErr      string        `json:"cert_error,omitempty"`
	CertChecked  int64         `json:"cert_checked,omitempty"`
	Problem      string        `json:"problem,omitempty"`
	ProblemEN    string        `json:"problem_en,omitempty"`
	ProblemSince int64         `json:"problem_since,omitempty"`
	Extra        []ExtraDomain `json:"extra,omitempty"` // more domains that redirect to this one
}

type Domains struct {
	mu     sync.Mutex
	path   string
	bySite map[string]*DomainEntry
}

func openDomains(dataDir string) *Domains {
	d := &Domains{path: filepath.Join(dataDir, "domains.json"), bySite: map[string]*DomainEntry{}}
	if b, err := os.ReadFile(d.path); err == nil {
		json.Unmarshal(b, &d.bySite)
	}
	return d
}

func (d *Domains) saveLocked() {
	b, _ := json.MarshalIndent(d.bySite, "", " ")
	if os.WriteFile(d.path+".tmp", b, 0o600) == nil {
		os.Rename(d.path+".tmp", d.path)
	}
}

// ByHost: the entry whose domain or other variant is host.
func (d *Domains) ByHost(host string) (*DomainEntry, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, e := range d.bySite {
		if e.Domain == host || e.Alt == host || e.extraFor(host) != nil {
			c := *e
			c.Extra = append([]ExtraDomain(nil), e.Extra...)
			return &c, true
		}
	}
	return nil, false
}

func (d *Domains) BySite(site string) (*DomainEntry, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	e, ok := d.bySite[site]
	if !ok {
		return nil, false
	}
	c := *e
	c.Extra = append([]ExtraDomain(nil), e.Extra...)
	return &c, true
}

func (d *Domains) put(e *DomainEntry) {
	d.mu.Lock()
	c := *e
	c.Extra = append([]ExtraDomain(nil), e.Extra...)
	d.bySite[e.Site] = &c
	d.saveLocked()
	d.mu.Unlock()
}

func (d *Domains) Remove(site string) {
	d.mu.Lock()
	delete(d.bySite, site)
	d.saveLocked()
	d.mu.Unlock()
}

func (d *Domains) all() []*DomainEntry {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]*DomainEntry, 0, len(d.bySite))
	for _, e := range d.bySite {
		c := *e
		c.Extra = append([]ExtraDomain(nil), e.Extra...)
		out = append(out, &c)
	}
	return out
}

// normalizeDomain: "https://WWW.Firma.rs/" → "www.firma.rs", or an error.
func normalizeDomain(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSuffix(s, ".")
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	if len(s) < 4 || len(s) > 253 || net.ParseIP(s) != nil || !strings.Contains(s, ".") {
		return "", errors.New("upiši domen, npr. www.mojafirma.rs")
	}
	for _, l := range strings.Split(s, ".") {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return "", errors.New("domen nije ispravan")
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", errors.New("domen nije ispravan (za domene sa č, ć, š… upiši oblik xn--…)")
			}
		}
	}
	tld := s[strings.LastIndexByte(s, '.')+1:]
	if len(tld) < 2 || tld[0] >= '0' && tld[0] <= '9' {
		return "", errors.New("domen nije ispravan")
	}
	return s, nil
}

func otherVariant(d string) string {
	if rest, ok := strings.CutPrefix(d, "www."); ok {
		return rest
	}
	if strings.Count(d, ".") == 1 { // mojafirma.rs → www.mojafirma.rs
		return "www." + d
	}
	return ""
}

func domainTXTValue(site string) string { return "moba=" + site }

// ---------- checks (replaceable in the self-test) ----------

func defaultLookupTXT(name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return net.DefaultResolver.LookupTXT(ctx, name)
}

// defaultHTTPCheck asks the domain for the code. Caddy answers plain http with
// a redirect to https (and gets the certificate on the first visit, which may
// take some seconds), so a redirect to the same host is followed.
func defaultHTTPCheck(host, path string) (string, error) {
	c := &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 || !strings.EqualFold(req.URL.Hostname(), host) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	resp, err := c.Get("http://" + host + path)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	return strings.TrimSpace(string(b)), nil
}

// codes handed out for the reachability check (any host answers them)
var domainCodes sync.Map // code → expiry

func newDomainCode() string {
	b := make([]byte, 16)
	rand.Read(b)
	c := hex.EncodeToString(b)
	domainCodes.Store(c, time.Now().Add(2*time.Minute))
	return c
}

func (g *Gateway) handleDomainCode(w http.ResponseWriter, code string) {
	v, ok := domainCodes.Load(code)
	if !ok || time.Now().After(v.(time.Time)) {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, code) // #nosec G705 -- izlaz je čist tekst ili su podaci posetioca escape-ovani (esc/htmlEscape)
}

func (g *Gateway) reaches(host string) bool {
	code := newDomainCode()
	got, err := g.httpCheck(host, "/_moba/domain-check/"+code)
	domainCodes.Delete(code)
	return err == nil && got == code
}

func (g *Gateway) hasTXT(domain, site string) bool {
	txt, err := g.lookupTXT("_moba." + domain)
	if err != nil {
		return false
	}
	for _, t := range txt {
		if strings.TrimSpace(t) == domainTXTValue(site) {
			return true
		}
	}
	return false
}

// verify checks the domain now and stores the result.
func (g *Gateway) verifyDomain(e *DomainEntry) {
	e.Checked = time.Now().Unix()
	e.Proxied, e.Unregistered = false, false
	switch {
	case !g.hasTXT(e.Domain, e.Site) && g.unregistered(e.Domain):
		reg := registrable(e.Domain)
		e.State, e.Unregistered = "pending", true
		e.Err = "domen " + reg + " još nije registrovan (niko ga nije kupio). Prvo ga kupi kod registra domena, pa dodaj zapise iz tabele"
		e.ErrEN = "the domain " + reg + " is not registered yet (nobody has bought it). Buy it from a domain registrar first, then add the records from the table"
	case !g.hasTXT(e.Domain, e.Site):
		zone, _ := g.dnsZone(e.Domain)
		e.State = "pending"
		e.Err, e.ErrEN = g.diagnoseTXT(e.Domain, e.Site, zone)
	case !g.reaches(e.Domain):
		zone, _ := g.dnsZone(e.Domain)
		e.State = "pending"
		e.Err, e.ErrEN, e.Proxied = g.diagnoseReach(e.Domain, zone)
	default:
		if e.State != "ok" {
			e.Since = time.Now().Unix()
			log.Printf("domen %s povezan sa sajtom %s", e.Domain, e.Site)
		}
		e.State, e.Err, e.ErrEN, e.Missing = "ok", "", "", 0
		e.Alt = ""
		if o := otherVariant(e.Domain); o != "" && g.reaches(o) {
			e.Alt = o
		}
		g.checkHealth(e)
	}
	g.domains.put(e)
}

// domainLoop: every day the TXT record of connected domains is checked again;
// pending ones (asked in the last 3 days) every 10 minutes.
func (g *Gateway) domainLoop() {
	for {
		time.Sleep(10 * time.Minute)
		g.domainTick()
	}
}

func (g *Gateway) domainTick() {
	{
		now := time.Now().Unix()
		for _, e := range g.domains.all() {
			switch {
			case e.State == "ok" && now-e.Checked > 86400:
				e.Checked = now
				g.checkHealth(e)
				if g.hasTXT(e.Domain, e.Site) {
					e.Missing = 0
				} else if e.Missing == 0 {
					e.Missing = now
				} else if now-e.Missing > 3*86400 {
					e.State, e.Err = "pending", "TXT zapis _moba."+e.Domain+" je uklonjen iz DNS-a; domen je isključen"
					e.ErrEN = "the TXT record _moba." + e.Domain + " was removed from the DNS; the domain is disconnected"
					log.Printf("domen %s isključen: nema TXT zapisa", e.Domain)
				}
				g.domains.put(e)
			case e.State == "pending" && now-e.Asked < 3*86400:
				g.verifyDomain(e)
			}
			if e.State == "ok" {
				if cur, ok := g.domains.BySite(e.Site); ok && cur.Domain == e.Domain {
					if g.tickExtras(cur, now) {
						g.domains.put(cur)
					}
				}
			}
		}
	}
}

// ---------- owner requests ----------

type DomainReq struct {
	OwnerReq
	Domain   string `json:"domain"`
	Redirect bool   `json:"redirect"`
	Remove   bool   `json:"remove"`
	// one more domain that redirects to the main one
	Extra       string `json:"extra,omitempty"`
	ExtraRemove bool   `json:"extra_remove,omitempty"`
}

func domainWhat(r *DomainReq) string {
	if r.Extra != "" {
		return fmt.Sprintf("domain-extra|%s|%t", r.Extra, r.ExtraRemove)
	}
	if r.Remove {
		return "domain-remove"
	}
	if r.Domain == "" {
		return "domain-status"
	}
	return fmt.Sprintf("domain|%s|%t", r.Domain, r.Redirect)
}

func signDomainReq(id *Identity, domain string, redirect, remove bool) DomainReq {
	r := DomainReq{Domain: domain, Redirect: redirect, Remove: remove}
	t := time.Now().Unix()
	r.PubKey, r.Time = id.PubB64(), t
	r.Sig = base64.StdEncoding.EncodeToString(ed25519.Sign(id.Priv, ownerSigningBytes(domainWhat(&r), id.SiteID(), t)))
	return r
}

func signDomainExtra(id *Identity, extra string, remove bool) DomainReq {
	r := DomainReq{Extra: extra, ExtraRemove: remove}
	t := time.Now().Unix()
	r.PubKey, r.Time = id.PubB64(), t
	r.Sig = base64.StdEncoding.EncodeToString(ed25519.Sign(id.Priv, ownerSigningBytes(domainWhat(&r), id.SiteID(), t)))
	return r
}

type DomainInfo struct {
	Domain   string `json:"domain,omitempty"`
	Alt      string `json:"alt,omitempty"`
	Redirect bool   `json:"redirect,omitempty"`
	State    string `json:"state,omitempty"`
	Err      string `json:"error,omitempty"`
	URL      string `json:"url,omitempty"`
	// what the owner adds to the domain's DNS
	Target   string `json:"target"`   // CNAME for www.… (and other subdomains)
	IPs      string `json:"ips"`      // A records for a domain without www
	TXTName  string `json:"txt_name"` // _moba.<domain>
	TXTValue string `json:"txt_value"`
	// help with the DNS: the names as typed into the provider's panel
	Zone         string      `json:"zone,omitempty"`
	Host         string      `json:"host,omitempty"`     // "www", or "@" for the domain itself
	TXTHost      string      `json:"txt_host,omitempty"` // "_moba.www"
	Provider     string      `json:"provider,omitempty"`
	ProviderHow  string      `json:"provider_how,omitempty"`
	ProviderEN   string      `json:"provider_how_en,omitempty"`
	NS           string      `json:"ns,omitempty"`
	ErrEN        string      `json:"error_en,omitempty"`
	Proxied      bool        `json:"proxied,omitempty"`
	Extra        []ExtraInfo `json:"extra,omitempty"`
	ApexRecord   string      `json:"apex_record,omitempty"` // "CNAME"/"ALIAS": the domain without www can point by name
	Unregistered bool        `json:"unregistered,omitempty"`
	Registrable  string      `json:"registrable,omitempty"`
	MX           string      `json:"mx,omitempty"` // the domain has email here: its records must stay
	// health of a connected domain
	CertUntil    int64  `json:"cert_until,omitempty"`
	CertIssuer   string `json:"cert_issuer,omitempty"`
	CertErr      string `json:"cert_error,omitempty"`
	Problem      string `json:"problem,omitempty"`
	ProblemEN    string `json:"problem_en,omitempty"`
	ProblemSince int64  `json:"problem_since,omitempty"`
	TXTMissing   int64  `json:"txt_missing,omitempty"` // the TXT record is gone since; off 3 days later
}

func (g *Gateway) domainInfo(site string, e *DomainEntry) DomainInfo {
	target := domainsTarget + "." + g.domain
	di := DomainInfo{Target: target, TXTValue: domainTXTValue(site)}
	if ips, err := net.LookupIP(target); err == nil {
		var v4 []string
		for _, ip := range ips {
			if ip.To4() != nil {
				v4 = append(v4, ip.String())
			}
		}
		di.IPs = strings.Join(v4, ", ")
	}
	if e != nil {
		di.Domain, di.Alt, di.Redirect, di.State, di.Err = e.Domain, e.Alt, e.Redirect, e.State, e.Err
		di.TXTName = "_moba." + e.Domain
		if e.State == "ok" {
			di.URL = "https://" + e.Domain + "/"
		}
		di.ErrEN, di.Proxied, di.Unregistered = e.ErrEN, e.Proxied, e.Unregistered
		di.Registrable = registrable(e.Domain)
		di.Extra = g.extraInfos(e)
		if e.State != "ok" && !e.Unregistered {
			if mx, err := g.lookupMX(di.Registrable); err == nil && len(mx) > 0 {
				di.MX = strings.Join(mx, ", ")
			}
		}
		di.CertUntil, di.CertIssuer, di.CertErr = e.CertUntil, e.CertIssuer, e.CertErr
		di.Problem, di.ProblemEN, di.ProblemSince, di.TXTMissing = e.Problem, e.ProblemEN, e.ProblemSince, e.Missing
		zone, ns := g.dnsZone(e.Domain)
		di.Zone, di.Host, di.TXTHost = zone, relHost(e.Domain, zone), relHost(di.TXTName, zone)
		di.NS = strings.Join(ns, ", ")
		if p := providerFor(ns); p != nil {
			di.Provider, di.ProviderHow, di.ProviderEN = p.name, p.how, p.en
			di.ApexRecord = p.apex
		}
	}
	return di
}

// POST /_moba/api/domain  body: DomainReq (connect, status or remove)
func (g *Gateway) handleDomain(w http.ResponseWriter, r *http.Request) {
	if g.domain == "" {
		http.Error(w, "ova kapija ne radi sa poddomenima, pa ni sa sopstvenim domenima", http.StatusBadRequest)
		return
	}
	var req DomainReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	site, err := verifyOwnerReq(req.OwnerReq, domainWhat(&req))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if req.Extra != "" {
		g.handleExtra(w, site, req)
		return
	}
	if req.Remove {
		if e, ok := g.domains.BySite(site); ok {
			log.Printf("domen %s odvezan od sajta %s", e.Domain, site)
		}
		g.domains.Remove(site)
		writeJSON(w, g.domainInfo(site, nil))
		return
	}
	if req.Domain == "" { // status, and a new check when it is still waiting
		e, ok := g.domains.BySite(site)
		if ok && e.State == "pending" && time.Now().Unix()-e.Checked > 20 {
			g.verifyDomain(e)
			e, _ = g.domains.BySite(site)
		} else if ok && e.State == "ok" && (time.Now().Unix()-e.CertChecked > 6*3600 || e.CertErr != "" && time.Now().Unix()-e.CertChecked > 120) {
			g.checkHealth(e)
			g.domains.put(e)
		}
		if ok && e.State == "ok" {
			changed := false
			for i := range e.Extra {
				if x := &e.Extra[i]; x.State == "pending" && time.Now().Unix()-x.Checked > 20 {
					g.verifyExtra(site, x)
					changed = true
				}
			}
			if changed {
				g.domains.put(e)
			}
		}
		if !ok {
			e = nil
		}
		writeJSON(w, g.domainInfo(site, e))
		return
	}
	d, err := normalizeDomain(req.Domain)
	if err == nil && g.ownHost(d) {
		err = errors.New("to je adresa same kapije; upiši svoj domen")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if g.store.Get(site) == nil {
		http.Error(w, "prvo objavi sajt", http.StatusBadRequest)
		return
	}
	if g.offline(site) || g.blocked(site) {
		http.Error(w, "nalog ovog sajta trenutno nije aktivan", http.StatusForbidden)
		return
	}
	for _, h := range []string{d, otherVariant(d)} {
		if other, ok := g.domains.ByHost(h); ok && h != "" && other.Site != site {
			http.Error(w, "domen "+h+" je već povezan sa drugim sajtom", http.StatusConflict)
			return
		}
	}
	e, ok := g.domains.BySite(site)
	if ok && e.extraFor(d) != nil {
		http.Error(w, "domen "+d+" je već dodatni domen ovog sajta; prvo ga ukloni sa spiska dodatnih", http.StatusBadRequest)
		return
	}
	if !ok || e.Domain != d {
		e = &DomainEntry{Site: site, Domain: d, State: "pending"}
	}
	e.Redirect, e.Asked = req.Redirect, time.Now().Unix()
	g.verifyDomain(e)
	e, _ = g.domains.BySite(site)
	writeJSON(w, g.domainInfo(site, e))
}

// verifyOwnerReq: like verifyOwner, for requests that carry more fields.
func verifyOwnerReq(req OwnerReq, what string) (string, error) {
	pub, err := decodePub(req.PubKey)
	if err != nil {
		return "", errors.New("loš ključ")
	}
	site := siteIDFromPub(pub)
	sig, err := base64.StdEncoding.DecodeString(req.Sig)
	if err != nil || !ed25519.Verify(pub, ownerSigningBytes(what, site, req.Time), sig) {
		return "", errors.New("potpis nije ispravan")
	}
	if d := time.Now().Unix() - req.Time; d > 600 || d < -600 {
		return "", errors.New("zahtev je zastareo (proveri sat na računaru)")
	}
	return site, nil
}

// GET /_moba/api/domain-ok?domain=…  — Caddy asks before getting a certificate
func (g *Gateway) handleDomainOK(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(r.URL.Query().Get("domain"))
	if e, ok := g.domains.ByHost(host); ok {
		if x := e.extraFor(host); x != nil {
			if e.State == "ok" && (x.State == "ok" || time.Now().Unix()-x.Asked < 3600) {
				w.WriteHeader(http.StatusOK)
				return
			}
		} else if e.State == "ok" || time.Now().Unix()-e.Asked < 3600 {
			w.WriteHeader(http.StatusOK)
			return
		}
	}
	http.NotFound(w, r)
}

// isCustomHost: a request for a domain other than the gateway's own.
func (g *Gateway) isCustomHost(host string) bool {
	if g.domain == "" || host == "" || host == "localhost" || net.ParseIP(host) != nil {
		return false
	}
	return !g.ownHost(host)
}

func (g *Gateway) serveCustomHost(w http.ResponseWriter, r *http.Request, host string) {
	e, ok := g.domains.ByHost(host)
	if ok && e.State == "ok" {
		if x := e.extraFor(host); x != nil {
			if x.State != "ok" {
				ok = false
			} else {
				http.Redirect(w, r, "https://"+e.Domain+r.URL.RequestURI(), http.StatusMovedPermanently) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
				return
			}
		}
	}
	if !ok || e.State != "ok" {
		noticePage(w, http.StatusNotFound, "Domen nije povezan", "Ovaj domen nije povezan ni sa jednim sajtom na ovoj kapiji.",
			"Domain not connected", "This domain is not connected to any site on this gateway.")
		return
	}
	if host == e.Alt || (g.trustProxy && r.Header.Get("X-Forwarded-Proto") == "http") {
		http.Redirect(w, r, "https://"+e.Domain+r.URL.RequestURI(), http.StatusMovedPermanently) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
		return
	}
	g.serveSiteHost(w, r, e.Site, "", r.URL.Path)
}

// canonicalRedirect: name.mobaweb.rs → the custom domain, when the owner wants that.
func (g *Gateway) canonicalRedirect(w http.ResponseWriter, r *http.Request, site string) bool {
	e, ok := g.domains.BySite(site)
	if !ok || e.State != "ok" || !e.Redirect || strings.HasPrefix(r.URL.Path, "/_moba/") {
		return false
	}
	http.Redirect(w, r, "https://"+e.Domain+r.URL.RequestURI(), http.StatusMovedPermanently) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
	return true
}

// ---------- Moba side ----------

func (n *Node) domainCall(req DomainReq) (*DomainInfo, error) {
	b, _ := json.Marshal(req)
	resp, err := n.client.Post(n.gw()+"/_moba/api/domain", "application/json", strings.NewReader(string(b)))
	if err != nil {
		return nil, fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil, errors.New(tr("ova kapija još ne povezuje sopstvene domene (potrebna je novija verzija kapije)", "this gateway does not connect custom domains yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(strings.TrimSpace(string(body)))
	}
	var di DomainInfo
	if err := json.Unmarshal(body, &di); err != nil {
		return nil, err
	}
	n.mu.Lock()
	old := n.settings.Domain
	if di.Domain == "" {
		n.settings.Domain = nil
	} else {
		n.settings.Domain = &di
	}
	n.saveSettings()
	n.mu.Unlock()
	if di.State == "ok" && (old == nil || old.State != "ok" || old.Domain != di.Domain) {
		n.logf("sopstveni domen je povezan: %s", di.URL)
	}
	n.alertDomain(old, &di)
	return &di, nil
}

func (n *Node) apiDomain(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain      string `json:"domain"`
		Redirect    bool   `json:"redirect"`
		Remove      bool   `json:"remove"`
		Extra       string `json:"extra"`
		ExtraRemove bool   `json:"extra_remove"`
	}
	if r.Method == http.MethodPost {
		if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
	}
	d := strings.TrimSpace(req.Domain)
	if d != "" {
		var err error
		if d, err = normalizeDomain(d); err != nil {
			http.Error(w, tr(err.Error(), "enter a valid domain, e.g. www.mycompany.com"), http.StatusBadRequest)
			return
		}
	}
	if x := strings.TrimSpace(req.Extra); x != "" {
		x, err := normalizeDomain(x)
		if err != nil {
			http.Error(w, tr(err.Error(), "enter a valid domain, e.g. mycompany.com"), http.StatusBadRequest)
			return
		}
		di, err := n.domainCall(signDomainExtra(n.id, x, req.ExtraRemove))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if req.ExtraRemove {
			n.logf("domen %s više ne vodi na sajt", x)
		} else {
			n.logf("dodat je domen %s koji vodi na sajt", x)
		}
		writeJSON(w, di)
		return
	}
	di, err := n.domainCall(signDomainReq(n.id, d, req.Redirect, req.Remove))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if req.Remove {
		n.logf("sopstveni domen je odvezan")
	}
	writeJSON(w, di)
}
