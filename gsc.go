package main

// Google Search Console (0.27.0): what people searched on Google before they
// came to the site, how often it was shown and clicked, and at which position.
//
//   - Sites on *.<domain> (mobaweb.rs): the operator verifies the whole domain
//     in Search Console once and gives the gateway a service account (its JSON
//     key is entered in the management; gsc-kljuc.json, 0600, never in backups).
//     The gateway sends each site's sitemap and once a day takes the searches,
//     clicks, impressions and average position, per page, and keeps them per
//     site; the owner sees only his own site in Statistics.
//   - Sites on their own domain: the owner connects his own Google account in
//     Moba (Own domain card); the gateway keeps only the refresh token
//     (gsc-vlasnici.json, 0600, never in backups) and reads only the property
//     of that domain. The Google login client of the gateway is used.
//
// Google is 2–3 days late and hides rare searches (they count in the page
// totals, not in the list of searches).

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// the real endpoints (the self-test points them at a fake)
var (
	gscTokenURL  = "https://oauth2.googleapis.com/token"
	gscAPI       = "https://www.googleapis.com/webmasters/v3"
	gscRevokeURL = "https://oauth2.googleapis.com/revoke"
)

const (
	gscScope     = "https://www.googleapis.com/auth/webmasters"
	gscKeepDays  = 40 // days kept (the owner sees 28)
	gscShowDays  = 28
	gscDelay     = 3 // Google's data is final after about 3 days
	gscMaxQ      = 200
	gscMaxPages  = 100
	gscSitemapsN = 50 // sitemaps sent per run
)

type gscKey struct {
	Type        string `json:"type"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
	Property    string `json:"moba_property,omitempty"` // "sc-domain:mobaweb.rs" (empty: from the gateway's domain)
}

// gscRow: clicks, impressions and the sum of position × impressions (for the average)
type gscRow struct {
	C int     `json:"c"`
	I int     `json:"i"`
	P float64 `json:"p"`
}

func (a *gscRow) add(b gscRow) { a.C += b.C; a.I += b.I; a.P += b.P }

type gscDay struct {
	Tot gscRow            `json:"t"`
	Q   map[string]gscRow `json:"q,omitempty"`
	Pg  map[string]gscRow `json:"pg,omitempty"`
}

type gscOwner struct {
	Refresh  string   `json:"refresh"`
	Email    string   `json:"email,omitempty"`
	Property string   `json:"property,omitempty"`
	Props    []string `json:"props,omitempty"` // the account's properties (for choosing)
	Linked   int64    `json:"linked"`
	Err      string   `json:"err,omitempty"`
	Sitemap  int64    `json:"sitemap,omitempty"`
}

type gscData struct {
	Sites    map[string]map[string]*gscDay `json:"sites"`    // site → day → data
	Sitemaps map[string]int64              `json:"sitemaps"` // feed → when sent
	Days     map[string]int64              `json:"days"`     // day fetched (service account) → when
	LastRun  int64                         `json:"last_run"`
	LastErr  string                        `json:"last_err,omitempty"`
}

type gscStore struct {
	mu      sync.Mutex
	dir     string
	key     *gscKey
	data    gscData
	owners  map[string]*gscOwner
	tok     string
	tokExp  time.Time
	running bool
	runMu   sync.Mutex // one run at a time; a second waits instead of being skipped
	client  *http.Client
}

func openGSC(dataDir string) *gscStore {
	s := &gscStore{dir: dataDir, owners: map[string]*gscOwner{}, client: &http.Client{Timeout: 60 * time.Second}}
	var k gscKey
	if loadJSON(s.keyPath(), &k) && k.PrivateKey != "" {
		s.key = &k
	}
	loadJSON(filepath.Join(dataDir, "gsc.json"), &s.data)
	if s.data.Sites == nil {
		s.data.Sites = map[string]map[string]*gscDay{}
	}
	if s.data.Sitemaps == nil {
		s.data.Sitemaps = map[string]int64{}
	}
	if s.data.Days == nil {
		s.data.Days = map[string]int64{}
	}
	loadJSON(s.ownersPath(), &s.owners)
	if s.owners == nil {
		s.owners = map[string]*gscOwner{}
	}
	return s
}

func (s *gscStore) keyPath() string    { return filepath.Join(s.dir, "gsc-kljuc.json") }
func (s *gscStore) ownersPath() string { return filepath.Join(s.dir, "gsc-vlasnici.json") }

func (s *gscStore) saveDataLocked() error {
	return writeJSONFile(filepath.Join(s.dir, "gsc.json"), s.data)
}

func (s *gscStore) saveOwnersLocked() error {
	b, _ := json.MarshalIndent(s.owners, "", " ")
	return syncWrite(s.ownersPath(), b)
}

// parseGSCKey: the service account's JSON key as Google gives it.
func parseGSCKey(raw []byte) (*gscKey, *rsa.PrivateKey, error) {
	var k gscKey
	if json.Unmarshal(raw, &k) != nil || k.Type != "service_account" || k.ClientEmail == "" || k.PrivateKey == "" {
		return nil, nil, errors.New("to nije JSON ključ servisnog naloga (Google Cloud → IAM → Service accounts → Keys → Add key → JSON)")
	}
	b, _ := pem.Decode([]byte(k.PrivateKey))
	if b == nil {
		return nil, nil, errors.New("u ključu nema ispravnog privatnog ključa")
	}
	pk, err := x509.ParsePKCS8PrivateKey(b.Bytes)
	if err != nil {
		return nil, nil, errors.New("privatni ključ se ne može pročitati")
	}
	rk, ok := pk.(*rsa.PrivateKey)
	if !ok {
		return nil, nil, errors.New("ključ nije RSA")
	}
	if k.TokenURI == "" {
		k.TokenURI = gscTokenURL
	}
	return &k, rk, nil
}

func (g *Gateway) gscProperty() string {
	g.gsc.mu.Lock()
	k := g.gsc.key
	g.gsc.mu.Unlock()
	if k != nil && k.Property != "" {
		return k.Property
	}
	if g.domain != "" {
		return "sc-domain:" + g.domain
	}
	return ""
}

// serviceToken: an access token for the service account (JWT, RS256), kept until it expires.
func (s *gscStore) serviceToken() (string, error) {
	s.mu.Lock()
	k := s.key
	if s.tok != "" && time.Now().Before(s.tokExp) {
		t := s.tok
		s.mu.Unlock()
		return t, nil
	}
	s.mu.Unlock()
	if k == nil {
		return "", errors.New("ključ servisnog naloga nije upisan")
	}
	raw, _ := json.Marshal(k) // #nosec G117 -- ključ se samo ponovo čita u memoriji, ne izlazi sa servera
	_, rk, err := parseGSCKey(raw)
	if err != nil {
		return "", err
	}
	now := time.Now().Unix()
	enc := func(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
	unsigned := enc(map[string]string{"alg": "RS256", "typ": "JWT"}) + "." + enc(map[string]any{"iss": k.ClientEmail, "scope": gscScope, "aud": k.TokenURI, "iat": now, "exp": now + 3600})
	h := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(nil, rk, crypto.SHA256, h[:])
	if err != nil {
		return "", err
	}
	var t struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := s.postForm(gscTokenURL, url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {unsigned + "." + base64.RawURLEncoding.EncodeToString(sig)}}, &t); err != nil {
		return "", err
	}
	if t.AccessToken == "" {
		return "", errors.New("Google nije dao pristup servisnom nalogu")
	}
	s.mu.Lock()
	s.tok, s.tokExp = t.AccessToken, time.Now().Add(time.Duration(max(t.ExpiresIn, 120)-60)*time.Second)
	s.mu.Unlock()
	return t.AccessToken, nil
}

// ownerToken: an access token from the owner's refresh token.
func (g *Gateway) gscOwnerToken(refresh string) (string, error) {
	id, sec := g.oauth.get().creds("google")
	if id == "" || sec == "" {
		return "", errors.New("prijava preko Google-a nije podešena na kapiji")
	}
	var t struct {
		AccessToken string `json:"access_token"`
	}
	if err := g.gsc.postForm(gscTokenURL, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {id}, "client_secret": {sec}}, &t); err != nil {
		return "", err
	}
	if t.AccessToken == "" {
		return "", errors.New("Google nije dao pristup")
	}
	return t.AccessToken, nil
}

type gscHTTPError struct {
	Status int
	Msg    string
}

func (e gscHTTPError) Error() string { return fmt.Sprintf("Google: %d %s", e.Status, e.Msg) }

func (s *gscStore) do(req *http.Request, v any) error {
	req.Header.Set("User-Agent", "Moba-kapija")
	resp, err := s.client.Do(req) // #nosec G704 -- fiksne Google adrese
	if err != nil {
		return errors.New("Google trenutno nije dostupan")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error any `json:"error"`
			Desc  string
		}
		json.Unmarshal(raw, &e)
		msg := ""
		switch x := e.Error.(type) {
		case string:
			msg = x
		case map[string]any:
			msg, _ = x["message"].(string)
		}
		return gscHTTPError{resp.StatusCode, msg}
	}
	if v == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}

func (s *gscStore) postForm(u string, form url.Values, v any) error {
	req, _ := http.NewRequest(http.MethodPost, u, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return s.do(req, v)
}

func (s *gscStore) api(tok, method, path string, body any, v any) error {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, gscAPI+path, r)
	req.Header.Set("Authorization", "Bearer "+tok)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return s.do(req, v)
}

// query: rows of one day of a property, by the given dimensions (all pages of rows).
func (s *gscStore) query(tok, prop, day string, dims []string) ([][]string, []gscRow, error) {
	var keys [][]string
	var rows []gscRow
	for start := 0; start < 100000; start += 25000 {
		var out struct {
			Rows []struct {
				Keys        []string `json:"keys"`
				Clicks      float64  `json:"clicks"`
				Impressions float64  `json:"impressions"`
				Position    float64  `json:"position"`
			} `json:"rows"`
		}
		body := map[string]any{"startDate": day, "endDate": day, "dimensions": dims, "rowLimit": 25000, "startRow": start, "dataState": "final"}
		if err := s.api(tok, http.MethodPost, "/sites/"+url.PathEscape(prop)+"/searchAnalytics/query", body, &out); err != nil {
			return nil, nil, err
		}
		for _, x := range out.Rows {
			if len(x.Keys) != len(dims) {
				continue
			}
			keys = append(keys, x.Keys)
			rows = append(rows, gscRow{C: int(x.Clicks), I: int(x.Impressions), P: x.Position * x.Impressions})
		}
		if len(out.Rows) < 25000 {
			break
		}
	}
	return keys, rows, nil
}

// siteOfPage: which site of *.<domain> a page address belongs to.
func (g *Gateway) siteOfPage(page string) (string, string) {
	u, err := url.Parse(page)
	if err != nil || g.domain == "" {
		return "", ""
	}
	host := strings.ToLower(u.Hostname())
	label, ok := strings.CutSuffix(host, "."+g.domain)
	if !ok || label == "" || strings.Contains(label, ".") {
		return "", ""
	}
	site := g.resolve(label)
	if _, known := g.accounts.Get(site); !known && g.store.Get(site) == nil {
		return "", ""
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if q, err := url.PathUnescape(p); err == nil {
		p = q
	}
	return site, p
}

// fetchDay: one day of the whole property, split by site.
func (g *Gateway) gscFetchDay(tok, prop, day string, siteOf func(page string) (string, string)) (map[string]*gscDay, error) {
	out := map[string]*gscDay{}
	get := func(site string) *gscDay {
		d := out[site]
		if d == nil {
			d = &gscDay{Q: map[string]gscRow{}, Pg: map[string]gscRow{}}
			out[site] = d
		}
		return d
	}
	keys, rows, err := g.gsc.query(tok, prop, day, []string{"page"})
	if err != nil {
		return nil, err
	}
	for i, k := range keys {
		site, p := siteOf(k[0])
		if site == "" {
			continue
		}
		d := get(site)
		d.Tot.add(rows[i])
		r := d.Pg[p]
		r.add(rows[i])
		d.Pg[p] = r
	}
	keys, rows, err = g.gsc.query(tok, prop, day, []string{"page", "query"})
	if err != nil {
		return nil, err
	}
	for i, k := range keys {
		site, _ := siteOf(k[0])
		if site == "" {
			continue
		}
		d := get(site)
		q := strings.ToLower(strings.TrimSpace(k[1]))
		r := d.Q[q]
		r.add(rows[i])
		d.Q[q] = r
	}
	for _, d := range out {
		d.Q, d.Pg = topRows(d.Q, gscMaxQ), topRows(d.Pg, gscMaxPages)
	}
	return out, nil
}

func topRows(m map[string]gscRow, n int) map[string]gscRow {
	if len(m) <= n {
		return m
	}
	type e struct {
		k string
		r gscRow
	}
	var all []e
	for k, r := range m {
		all = append(all, e{k, r})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].r.C != all[j].r.C {
			return all[i].r.C > all[j].r.C
		}
		return all[i].r.I > all[j].r.I
	})
	out := map[string]gscRow{}
	for _, x := range all[:n] {
		out[x.k] = x.r
	}
	return out
}

func (s *gscStore) putDays(site string, days map[string]*gscDay) {
	m := s.data.Sites[site]
	if m == nil {
		m = map[string]*gscDay{}
		s.data.Sites[site] = m
	}
	for d, v := range days {
		m[d] = v
	}
}

func (s *gscStore) pruneLocked(now time.Time) {
	cut := now.AddDate(0, 0, -gscKeepDays).Format("2006-01-02")
	for site, m := range s.data.Sites {
		for d := range m {
			if d < cut {
				delete(m, d)
			}
		}
		if len(m) == 0 {
			delete(s.data.Sites, site)
		}
	}
	for d := range s.data.Days {
		if d < cut {
			delete(s.data.Days, d)
		}
	}
}

// gscRun: the daily work. Days not fetched yet (at most a week back), the
// sitemaps of sites not sent in 30 days, and the owners' own properties.
// A run asked for while another is going waits for it (before 0.29.1 it
// returned at once, so "fetch now" right after saving the key did nothing).
func (g *Gateway) gscRun(now time.Time) error {
	s := g.gsc
	s.runMu.Lock() // a run already going (the daily one) finishes first; its days are then skipped
	defer s.runMu.Unlock()
	s.mu.Lock()
	s.running = true
	hasKey := s.key != nil
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.running = false; s.mu.Unlock() }()
	var errs []string
	if hasKey {
		if err := g.gscRunService(now); err != nil {
			errs = append(errs, err.Error())
		}
	}
	g.gscRunOwners(now)
	s.mu.Lock()
	s.data.LastRun = now.Unix()
	s.data.LastErr = strings.Join(errs, "; ")
	s.pruneLocked(now)
	err := s.saveDataLocked()
	s.mu.Unlock()
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return err
}

func gscDaysToFetch(now time.Time, have map[string]int64) []string {
	var out []string
	for back := gscDelay + 6; back >= gscDelay; back-- {
		d := now.AddDate(0, 0, -back).Format("2006-01-02")
		if _, ok := have[d]; !ok {
			out = append(out, d)
		}
	}
	return out
}

func (g *Gateway) gscRunService(now time.Time) error {
	s := g.gsc
	tok, err := s.serviceToken()
	if err != nil {
		return err
	}
	prop := g.gscProperty()
	s.mu.Lock()
	days := gscDaysToFetch(now, s.data.Days)
	s.mu.Unlock()
	for _, day := range days {
		got, err := g.gscFetchDay(tok, prop, day, g.siteOfPage)
		if err != nil {
			return fmt.Errorf("pretrage za %s: %w", day, err)
		}
		s.mu.Lock()
		for site, d := range got {
			if _, own := s.owners[site]; own {
				continue // the owner's own property gives this site's data
			}
			s.putDays(site, map[string]*gscDay{day: d})
		}
		s.data.Days[day] = now.Unix()
		s.mu.Unlock()
	}
	// sitemaps of published sites on *.<domain> (not private, no own domain)
	sent := 0
	for _, st := range g.store.List() {
		if sent >= gscSitemapsN {
			break
		}
		site := st.Manifest.Site
		if isPrivate(st.Manifest) || g.blocked(site) || g.offline(site) || g.names.NameOf(site) == "" {
			continue
		}
		if e, ok := g.domains.BySite(site); ok && e.State == "ok" {
			continue
		}
		feed := g.siteURL(site) + "sitemap.xml"
		s.mu.Lock()
		last := s.data.Sitemaps[feed]
		s.mu.Unlock()
		if now.Unix()-last < 30*86400 {
			continue
		}
		if err := s.api(tok, http.MethodPut, "/sites/"+url.PathEscape(prop)+"/sitemaps/"+url.PathEscape(feed), nil, nil); err != nil {
			return fmt.Errorf("sitemap %s: %w", feed, err)
		}
		sent++
		s.mu.Lock()
		s.data.Sitemaps[feed] = now.Unix()
		s.mu.Unlock()
	}
	return nil
}

func (g *Gateway) gscRunOwners(now time.Time) {
	s := g.gsc
	s.mu.Lock()
	type job struct {
		site string
		o    gscOwner
	}
	var jobs []job
	for site, o := range s.owners {
		if o.Property != "" && o.Refresh != "" {
			jobs = append(jobs, job{site, *o})
		}
	}
	s.mu.Unlock()
	for _, j := range jobs {
		err := g.gscRunOwner(now, j.site, j.o)
		s.mu.Lock()
		if o := s.owners[j.site]; o != nil {
			o.Err = ""
			if err != nil {
				o.Err = err.Error()
			}
		}
		s.saveOwnersLocked()
		s.mu.Unlock()
	}
}

func (g *Gateway) gscRunOwner(now time.Time, site string, o gscOwner) error {
	s := g.gsc
	tok, err := g.gscOwnerToken(o.Refresh)
	if err != nil {
		return err
	}
	s.mu.Lock()
	have := map[string]int64{}
	for d := range s.data.Sites[site] {
		have[d] = 1
	}
	s.mu.Unlock()
	for _, day := range gscDaysToFetch(now, have) {
		got, err := g.gscFetchDay(tok, o.Property, day, func(page string) (string, string) {
			u, err := url.Parse(page)
			if err != nil || !gscInProperty(o.Property, u.Hostname()) {
				return "", "" // only pages of the owner's own property
			}
			p := u.Path
			if p == "" {
				p = "/"
			}
			return site, p
		})
		if err != nil {
			return err
		}
		d := got[site]
		if d == nil {
			d = &gscDay{} // a day without searches is still a fetched day
		}
		s.mu.Lock()
		s.putDays(site, map[string]*gscDay{day: d})
		s.mu.Unlock()
	}
	// the sitemap of the own domain, once in 30 days
	if e, ok := g.domains.BySite(site); ok && e.State == "ok" && now.Unix()-o.Sitemap > 30*86400 {
		feed := "https://" + e.Domain + "/sitemap.xml"
		if err := s.api(tok, http.MethodPut, "/sites/"+url.PathEscape(o.Property)+"/sitemaps/"+url.PathEscape(feed), nil, nil); err == nil {
			s.mu.Lock()
			if x := s.owners[site]; x != nil {
				x.Sitemap = now.Unix()
			}
			s.mu.Unlock()
		}
	}
	return nil
}

// ---------------------------------------------------------------- what the owner sees

type gscKV struct {
	K   string  `json:"k"`
	C   int     `json:"c"`
	I   int     `json:"i"`
	Pos float64 `json:"pos"`
}

type GSCReport struct {
	Source   string   `json:"source"` // "kapija" (service account) or "vlasnik" (own Google account)
	Clicks   int      `json:"clicks"`
	Impr     int      `json:"impr"`
	Pos      float64  `json:"pos"`
	Queries  []gscKV  `json:"queries"`
	Pages    []gscKV  `json:"pages"`
	Days     []gscKV  `json:"days"` // k = day
	Until    string   `json:"until"`
	Delay    int      `json:"delay"`
	OwnNeed  bool     `json:"own_need,omitempty"` // the site is on its own domain and the owner has not connected Search Console
	Note     string   `json:"note,omitempty"`
	Props    []string `json:"-"`
	Fetching bool     `json:"fetching,omitempty"` // connected, no data yet
}

func avgPos(r gscRow) float64 {
	if r.I == 0 {
		return 0
	}
	return math.Round(r.P/float64(r.I)*10) / 10
}

// report: the last 28 days of one site, or nil when there is nothing to show.
func (g *Gateway) gscReport(site string, now time.Time) *GSCReport {
	s := g.gsc
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.owners[site]
	e, ownDomain := g.domains.BySite(site)
	ownDomain = ownDomain && e.State == "ok"
	if s.key == nil && o == nil {
		if ownDomain && g.oauth.isEnabled("google") {
			return &GSCReport{OwnNeed: true, Delay: gscDelay}
		}
		return nil
	}
	rep := &GSCReport{Source: "kapija", Delay: gscDelay, Queries: []gscKV{}, Pages: []gscKV{}, Days: []gscKV{}}
	if o != nil {
		rep.Source = "vlasnik"
	} else if ownDomain {
		rep.OwnNeed = true
	}
	from := now.AddDate(0, 0, -(gscShowDays + gscDelay)).Format("2006-01-02")
	var tot gscRow
	qs, pg := map[string]gscRow{}, map[string]gscRow{}
	days := s.data.Sites[site]
	var keys []string
	for d := range days {
		if d >= from {
			keys = append(keys, d)
		}
	}
	sort.Strings(keys)
	for _, d := range keys {
		x := days[d]
		tot.add(x.Tot)
		rep.Days = append(rep.Days, gscKV{K: d, C: x.Tot.C, I: x.Tot.I, Pos: avgPos(x.Tot)})
		for k, r := range x.Q {
			a := qs[k]
			a.add(r)
			qs[k] = a
		}
		for k, r := range x.Pg {
			a := pg[k]
			a.add(r)
			pg[k] = a
		}
		rep.Until = d
	}
	rep.Clicks, rep.Impr, rep.Pos = tot.C, tot.I, avgPos(tot)
	list := func(m map[string]gscRow, n int) []gscKV {
		out := []gscKV{}
		for k, r := range m {
			out = append(out, gscKV{K: k, C: r.C, I: r.I, Pos: avgPos(r)})
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].C != out[j].C {
				return out[i].C > out[j].C
			}
			if out[i].I != out[j].I {
				return out[i].I > out[j].I
			}
			return out[i].K < out[j].K
		})
		if len(out) > n {
			out = out[:n]
		}
		return out
	}
	rep.Queries, rep.Pages = list(qs, 20), list(pg, 10)
	if len(keys) == 0 {
		rep.Fetching = true
	}
	return rep
}

// ---------------------------------------------------------------- the management

// GET/POST /_moba/api/admin/gsc: the state; {key:"<JSON>"} saves the key,
// {property}, {clear:true} removes it, {test:true} asks Google once, {run:true} fetches now.
func (g *Gateway) adminGSC(w http.ResponseWriter, r *http.Request) {
	s := g.gsc
	if r.Method == http.MethodPost {
		var req struct {
			Key      string `json:"key"`
			Property string `json:"property"`
			Clear    bool   `json:"clear"`
			Test     bool   `json:"test"`
			Run      bool   `json:"run"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req) != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		switch {
		case req.Clear:
			s.mu.Lock()
			s.key, s.tok = nil, ""
			err := os.Remove(s.keyPath())
			s.mu.Unlock()
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			g.sec.audit(g.clientIP(r), "Search Console: ključ servisnog naloga obrisan", "")
		case strings.TrimSpace(req.Key) != "":
			k, _, err := parseGSCKey([]byte(req.Key))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			k.Property = strings.TrimSpace(req.Property)
			b, _ := json.MarshalIndent(k, "", " ") // #nosec G117 -- upisuje se samo u gsc-kljuc.json (0600), van rezervnih kopija
			s.mu.Lock()
			err = syncWrite(s.keyPath(), b)
			if err == nil {
				s.key, s.tok = k, ""
			}
			s.mu.Unlock()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			g.sec.audit(g.clientIP(r), "Search Console: ključ servisnog naloga upisan", k.ClientEmail)
		case req.Property != "":
			s.mu.Lock()
			if s.key == nil {
				s.mu.Unlock()
				http.Error(w, "prvo upiši ključ", http.StatusBadRequest)
				return
			}
			k := *s.key
			k.Property = strings.TrimSpace(req.Property)
			b, _ := json.MarshalIndent(k, "", " ") // #nosec G117 -- upisuje se samo u gsc-kljuc.json (0600), van rezervnih kopija
			err := syncWrite(s.keyPath(), b)
			if err == nil {
				s.key = &k
			}
			s.mu.Unlock()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		case req.Test:
			msg, err := g.gscTest()
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			writeJSON(w, map[string]any{"ok": true, "msg": msg})
			return
		case req.Run:
			if err := g.gscRun(time.Now()); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
	}
	s.mu.Lock()
	st := map[string]any{"key": s.key != nil, "property": "", "last_run": s.data.LastRun, "last_err": s.data.LastErr,
		"sites": len(s.data.Sites), "sitemaps": len(s.data.Sitemaps), "owners": len(s.owners), "default_property": "sc-domain:" + g.domain}
	if s.key != nil {
		st["email"] = s.key.ClientEmail
	}
	s.mu.Unlock()
	st["property"] = g.gscProperty()
	writeJSON(w, st)
}

// gscTest: the key gives a token and the service account sees the property.
func (g *Gateway) gscTest() (string, error) {
	tok, err := g.gsc.serviceToken()
	if err != nil {
		return "", err
	}
	var out struct {
		SiteEntry []struct {
			SiteURL         string `json:"siteUrl"`
			PermissionLevel string `json:"permissionLevel"`
		} `json:"siteEntry"`
	}
	if err := g.gsc.api(tok, http.MethodGet, "/sites", nil, &out); err != nil {
		return "", err
	}
	prop := g.gscProperty()
	for _, e := range out.SiteEntry {
		if e.SiteURL == prop {
			return "Ključ radi i servisni nalog vidi " + prop + " (" + e.PermissionLevel + ").", nil
		}
	}
	return "", fmt.Errorf("ključ radi, ali servisni nalog ne vidi %s: u Search Console → Podešavanja → Korisnici dodaj %s", prop, g.gsc.serviceEmail())
}

func (s *gscStore) serviceEmail() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.key == nil {
		return ""
	}
	return s.key.ClientEmail
}

// gscDaily: once a day (from runSchedules).
func (g *Gateway) gscDaily() {
	g.gsc.mu.Lock()
	due := (g.gsc.key != nil || len(g.gsc.owners) > 0) && time.Since(time.Unix(g.gsc.data.LastRun, 0)) > 20*time.Hour && !g.gsc.running
	g.gsc.mu.Unlock()
	if due {
		go func() {
			defer guard("Search Console")
			if err := g.gscRun(time.Now()); err != nil {
				log.Printf("Search Console: %v", err)
			}
		}()
	}
}

// ---------------------------------------------------------------- the owner's own Google account

// handleOwnerGSC: POST /_moba/api/owner/gsc {action, req}: link (a one-time
// address for connecting the Google account), status, refresh (the account's
// properties again), property (choose one), unlink.
func (g *Gateway) handleOwnerGSC(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action   string   `json:"action"`
		Property string   `json:"property,omitempty"`
		Req      OwnerReq `json:"req"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	site, err := verifyOwnerReq(req.Req, "gsc-"+req.Action+":"+req.Property)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if g.blocked(site) {
		http.Error(w, "zabranjeno", http.StatusForbidden)
		return
	}
	s := g.gsc
	switch req.Action {
	case "link":
		if !g.oauth.isEnabled("google") {
			http.Error(w, tr("prijava preko Google-a nije uključena na kapiji; javi operateru", "Google sign-in is not turned on at the gateway; tell the operator"), http.StatusConflict)
			return
		}
		tok := g.oauth.newLink("google", site, "gsc")
		writeJSON(w, map[string]any{"url": g.getBase() + "/nalog/oauth/start?t=" + tok})
		return
	case "refresh":
		if err := g.gscOwnerProps(site); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
	case "property":
		s.mu.Lock()
		o := s.owners[site]
		ok := o != nil && contains(o.Props, req.Property)
		if ok {
			o.Property = req.Property
			s.saveOwnersLocked()
		}
		s.mu.Unlock()
		if !ok {
			http.Error(w, tr("tog svojstva nema na povezanom Google nalogu", "the connected Google account has no such property"), http.StatusBadRequest)
			return
		}
	case "unlink":
		s.mu.Lock()
		o := s.owners[site]
		delete(s.owners, site)
		delete(s.data.Sites, site)
		s.saveOwnersLocked()
		s.saveDataLocked()
		s.mu.Unlock()
		if o != nil && o.Refresh != "" {
			go s.postForm(gscRevokeURL, url.Values{"token": {o.Refresh}}, nil) // Google forgets the access too
		}
	case "status":
	default:
		http.Error(w, "nepoznata radnja", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	out := map[string]any{"connected": false, "google": g.oauth.isEnabled("google")}
	if o := s.owners[site]; o != nil {
		out = map[string]any{"connected": true, "email": o.Email, "property": o.Property, "props": o.Props, "err": o.Err, "linked": o.Linked, "google": true}
	}
	s.mu.Unlock()
	if e, ok := g.domains.BySite(site); ok {
		out["domain"] = e.Domain
	}
	writeJSON(w, out)
}

// gscInProperty: the host belongs to the property ("sc-domain:x.rs" or "https://www.x.rs/").
func gscInProperty(prop, host string) bool {
	host = strings.ToLower(host)
	if d, ok := strings.CutPrefix(prop, "sc-domain:"); ok {
		return host == d || strings.HasSuffix(host, "."+d)
	}
	u, err := url.Parse(prop)
	return err == nil && strings.EqualFold(u.Hostname(), host)
}

// gscMatch: the property of the account that covers the site's own domain.
func gscMatch(props []string, domain string) string {
	domain = strings.ToLower(domain)
	best := ""
	for _, p := range props {
		if d, ok := strings.CutPrefix(p, "sc-domain:"); ok && (domain == d || strings.HasSuffix(domain, "."+d)) {
			return p // a domain property covers every variant
		}
		if u, err := url.Parse(p); err == nil && strings.EqualFold(u.Hostname(), domain) && best == "" {
			best = p
		}
	}
	return best
}

// gscOwnerProps: the properties of the owner's Google account, and the one for the site's domain.
func (g *Gateway) gscOwnerProps(site string) error {
	s := g.gsc
	s.mu.Lock()
	o := s.owners[site]
	var refresh string
	if o != nil {
		refresh = o.Refresh
	}
	s.mu.Unlock()
	if refresh == "" {
		return errors.New(tr("Google nalog nije povezan", "no Google account is connected"))
	}
	tok, err := g.gscOwnerToken(refresh)
	if err != nil {
		return err
	}
	var out struct {
		SiteEntry []struct {
			SiteURL         string `json:"siteUrl"`
			PermissionLevel string `json:"permissionLevel"`
		} `json:"siteEntry"`
	}
	if err := s.api(tok, http.MethodGet, "/sites", nil, &out); err != nil {
		return err
	}
	var props []string
	for _, e := range out.SiteEntry {
		if e.PermissionLevel != "siteUnverifiedUser" {
			props = append(props, e.SiteURL)
		}
	}
	sort.Strings(props)
	dom := ""
	if e, ok := g.domains.BySite(site); ok {
		dom = e.Domain
	}
	s.mu.Lock()
	if o := s.owners[site]; o != nil {
		o.Props = props
		if o.Property == "" || !contains(props, o.Property) {
			o.Property = gscMatch(props, dom)
		}
		o.Err = ""
		s.saveOwnersLocked()
	}
	s.mu.Unlock()
	return nil
}

// gscOwnerCallback: Google came back with the owner's consent.
func (g *Gateway) gscOwnerCallback(w http.ResponseWriter, r *http.Request, f oauthFlow, code string) {
	id, sec := g.oauth.get().creds("google")
	form := url.Values{"code": {code}, "client_id": {id}, "client_secret": {sec}, "redirect_uri": {g.oauthRedirect("google")}, "grant_type": {"authorization_code"}, "code_verifier": {f.Verifier}}
	req, _ := http.NewRequest(http.MethodPost, oauthProviders["google"].TokenURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Scope        string `json:"scope"`
	}
	if err := g.oauthJSON(req, &tok); err != nil || tok.RefreshToken == "" {
		msg := tr("Google nije dao trajan pristup. Pokušaj ponovo iz Mobe.", "Google did not give lasting access. Try again from Moba.")
		if err != nil {
			msg = err.Error()
		}
		g.oauthPage(w, http.StatusBadGateway, "Search Console", msg, "err")
		return
	}
	if !strings.Contains(tok.Scope, "webmasters") {
		g.oauthPage(w, http.StatusBadRequest, "Search Console", tr("Nisi dozvolio pristup Search Console-u. Pokušaj ponovo i štikliraj tu dozvolu.", "You did not allow access to Search Console. Try again and tick that permission."), "err")
		return
	}
	email := ""
	gr, _ := http.NewRequest(http.MethodGet, oauthProviders["google"].UserURL, nil)
	gr.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	var u struct {
		Email string `json:"email"`
	}
	if g.oauthJSON(gr, &u) == nil {
		email = u.Email
	}
	s := g.gsc
	s.mu.Lock()
	s.owners[f.Site] = &gscOwner{Refresh: tok.RefreshToken, Email: email, Linked: time.Now().Unix()}
	err := s.saveOwnersLocked()
	s.mu.Unlock()
	if err != nil {
		g.oauthPage(w, http.StatusInternalServerError, "Search Console", err.Error(), "err")
		return
	}
	log.Printf("Search Console: vlasnik je povezao svoj Google nalog")
	perr := g.gscOwnerProps(f.Site)
	s.mu.Lock()
	o := *s.owners[f.Site]
	s.mu.Unlock()
	dom := ""
	if e, ok := g.domains.BySite(f.Site); ok {
		dom = e.Domain
	}
	var msg string
	switch {
	case perr != nil:
		msg = tr("Google nalog je povezan, ali spisak svojstava trenutno nije dostupan (", "The Google account is connected, but its properties are not available now (") + perr.Error() + tr("). U Mobi klikni „Proveri ponovo“.", "). In Moba click “Check again”.")
	case o.Property != "":
		msg = tr("Povezano: Search Console za ", "Connected: Search Console for ") + o.Property + tr(". Podaci se pojavljuju u Statistici za 2–3 dana. Možeš da zatvoriš ovu stranicu.", ". The data appears in Statistics in 2–3 days. You can close this page.")
	default:
		msg = tr("Google nalog je povezan, ali u njegovom Search Console-u nema domena ", "The Google account is connected, but its Search Console has no domain ") + dom + tr(". Dodaj ga u Search Console (svojstvo „Domen“, potvrda TXT zapisom kod tvog DNS-a), pa u Mobi klikni „Proveri ponovo“.", ". Add it in Search Console (a “Domain” property, verified with a TXT record at your DNS), then in Moba click “Check again”.")
	}
	g.userPage(w, http.StatusOK, "Search Console", "", `<div class="box narrow"><h2>Search Console</h2><p>`+esc(msg)+`</p></div>`)
}

// ---------------------------------------------------------------- Moba (panel → gateway)

// OwnerGSC: the owner's Search Console connection on the gateway (signed with the site key).
func (n *Node) OwnerGSC(action, property string) (map[string]any, error) {
	b, _ := json.Marshal(map[string]any{"action": action, "property": property, "req": signOwnerReq(n.id, "gsc-"+action+":"+property)})
	resp, err := n.client.Post(n.gw()+"/_moba/api/owner/gsc", "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil, errors.New(tr("kapija još nema Search Console (potrebna je novija verzija kapije)", "the gateway has no Search Console yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(strings.TrimSpace(string(body)))
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GET/POST /api/gsc: {action: status|link|refresh|property|unlink, property}.
func (n *Node) apiGSC(w http.ResponseWriter, r *http.Request) {
	req := struct {
		Action   string `json:"action"`
		Property string `json:"property"`
	}{Action: "status"}
	if r.Method == http.MethodPost {
		if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
	}
	switch req.Action {
	case "status", "link", "refresh", "property", "unlink":
	default:
		http.Error(w, "nepoznata radnja", http.StatusBadRequest)
		return
	}
	out, err := n.OwnerGSC(req.Action, req.Property)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, out)
}
