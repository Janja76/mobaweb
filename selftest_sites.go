package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// sitesPerAccount (0.13.33): one account (e-mail) holds at most the number of
// sites in the rules (5 by default); a site already on it can always be linked
// again, and a sign-in through Google or GitHub obeys the same limit.
func (t *selfTest) sitesPerAccount() error {
	g := t.g
	pol := g.accounts.Policy()
	defer g.accounts.SetPolicy(pol)
	if pol.sitesPerUser() != 5 && pol.SitesPerUser == 0 {
		return fmt.Errorf("podrazumevano %d sajtova po nalogu", pol.sitesPerUser())
	}
	p := pol
	p.SitesPerUser = 2
	if err := g.accounts.SetPolicy(p); err != nil {
		return err
	}
	bad := pol
	bad.SitesPerUser = 101
	if g.accounts.SetPolicy(bad) == nil {
		return errors.New("101 sajt po nalogu je prihvaćen")
	}
	const mail, pw = "vise.sajtova@primer.rs", "dobra-lozinka-77"
	s1, s2, s3 := "vs-"+randHex(4), "vs-"+randHex(4), "vs-"+randHex(4)
	defer func() {
		for _, s := range []string{s1, s2, s3} {
			g.users.RemoveSite(s)
		}
	}()
	for _, s := range []string{s1, s2} {
		if _, err := g.users.Link(s, mail, pw); err != nil {
			return fmt.Errorf("sajt %s na nalog: %v", s, err)
		}
	}
	if _, err := g.users.Link(s3, mail, pw); !errors.Is(err, errUserTooMany) {
		return fmt.Errorf("treći sajt preko granice od 2: %v", err)
	}
	if _, err := g.users.LinkVerified(s3, mail, "google", "sub-1"); !errors.Is(err, errUserTooMany) {
		return fmt.Errorf("treći sajt preko Google-a: %v", err)
	}
	if _, err := g.users.Link(s1, mail, pw); err != nil {
		return fmt.Errorf("sajt koji je već na nalogu, ponovo: %v", err)
	}
	if st := g.users.Status(s3); st.Email != "" {
		return fmt.Errorf("odbijeni sajt je ipak na nalogu: %+v", st)
	}
	// a higher limit lets it on
	p.SitesPerUser = 3
	g.accounts.SetPolicy(p)
	if _, err := g.users.Link(s3, mail, pw); err != nil {
		return fmt.Errorf("posle povećanja granice: %v", err)
	}
	return nil
}

// moreSitesInOneMoba (0.13.33): up to 5 sites in one Moba, each with its own
// key and folder; the panel shows the chosen one (a cookie), the panel login
// stays the computer's, the other sites never take space for neighbours, and
// the sites come back from their folders at the next start.
func (t *selfTest) moreSitesInOneMoba() error {
	root := filepath.Join(t.root, "vise-sajtova")
	mkFirst := func() (*Node, error) {
		return newNode(nodeConfig{dataDir: filepath.Join(root, "node"), gateway: t.gwURL, gatewayExplicit: true, replicate: true, maxSiteMB: 50})
	}
	first, err := mkFirst()
	if err != nil {
		return err
	}
	mk := func(dir string, p *Node) (*Node, error) {
		return newNode(nodeConfig{dataDir: dir, gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50, primary: p})
	}
	sites, err := openSites(first, filepath.Join(root, "sajtovi"), mk)
	if err != nil {
		return err
	}
	if len(sites.others()) != 0 {
		return errors.New("prazna Moba ima druge sajtove")
	}
	srv := httptest.NewServer(first.panelHandler())
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	call := func(method, p, body string, tok bool) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+p, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if tok {
			req.Header.Set("X-Moba-Panel", panelToken)
		}
		r, err := c.Do(req)
		if err != nil {
			return -1, err.Error()
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	statusSite := func() (string, bool) {
		_, b := call("GET", "/api/status", "", false)
		var s struct {
			Site  string `json:"site"`
			First bool   `json:"first"`
		}
		json.Unmarshal([]byte(b), &s)
		return s.Site, s.First
	}
	if id, f := statusSite(); id != first.id.SiteID() || !f {
		return fmt.Errorf("panel bez izbora: %s %v", id, f)
	}
	if code, _ := call("POST", "/api/sajtovi/novi", "{}", false); code != http.StatusForbidden {
		return fmt.Errorf("nov sajt bez ključa stranice: %d", code)
	}
	code, b := call("POST", "/api/sajtovi/novi", "{}", true)
	if code != 200 {
		return fmt.Errorf("nov sajt: %d %s", code, b)
	}
	x := sites.others()[0]
	if x.id.SiteID() == first.id.SiteID() || filepath.Base(x.dataDir) != "2" {
		return fmt.Errorf("nov sajt nema svoj ključ ili folder: %s %s", x.id.SiteID(), x.dataDir)
	}
	if id, f := statusSite(); id != x.id.SiteID() || f {
		return fmt.Errorf("posle dodavanja panel pokazuje %s (prvi %v)", id, f)
	}
	if x.settings.Replicate {
		return errors.New("drugi sajt nudi prostor komšijama")
	}
	// 0.40.0: both sites send the same mark of the installation; the gateway counts one computer
	if a, b := first.installID(), x.installID(); a == "" || a != b {
		return fmt.Errorf("oznaka instalacije: %q %q", a, b)
	}
	go first.tunnelLoop()
	go x.tunnelLoop()
	if err := until(20*time.Second, "oba sajta na kapiji kao jedan računar", func() bool {
		t.g.mu.RLock()
		defer t.g.mu.RUnlock()
		n := 0
		for s := range t.g.sessions {
			if s.install == first.installID() {
				n++
			}
		}
		return n == 2
	}); err != nil {
		return err
	}
	t.g.mu.RLock()
	nsess, comps := len(t.g.sessions), t.g.onlineComputersLocked()
	t.g.mu.RUnlock()
	if comps != nsess-1 {
		return fmt.Errorf("računari na kapiji: %d za %d sajtova", comps, nsess)
	}
	// the language is the computer's: set on another site, it lands on the first
	defer setUILang("sr")
	if code, _ := call("POST", "/api/settings", `{"lang":"en","replicate":true}`, true); code != 200 {
		return fmt.Errorf("podešavanja drugog sajta: %d", code)
	}
	first.mu.Lock()
	lang := first.settings.Lang
	first.mu.Unlock()
	if lang != "en" || x.settings.Replicate {
		return fmt.Errorf("jezik na prvom sajtu %q, drugi sajt nudi prostor %v", lang, x.settings.Replicate)
	}
	call("POST", "/api/settings", `{"lang":"sr"}`, true)
	// choosing
	if code, _ := call("POST", "/api/sajtovi/izaberi", `{"site":"nepostojeci"}`, true); code != http.StatusNotFound {
		return fmt.Errorf("izbor nepostojećeg sajta: %d", code)
	}
	if code, _ := call("POST", "/api/sajtovi/izaberi", `{"site":"`+first.id.SiteID()+`"}`, true); code != 200 {
		return fmt.Errorf("izbor prvog sajta: %d", code)
	}
	if id, _ := statusSite(); id != first.id.SiteID() {
		return fmt.Errorf("posle izbora prvog panel pokazuje %s", id)
	}
	_, lb := call("GET", "/api/sajtovi", "", false)
	var list struct {
		Sites []siteInfo `json:"sites"`
		Max   int        `json:"max"`
	}
	json.Unmarshal([]byte(lb), &list)
	if len(list.Sites) != 2 || list.Max != 5 || !list.Sites[0].Current || !list.Sites[0].First || list.Sites[1].Current {
		return fmt.Errorf("spisak sajtova: %s", lb)
	}
	// up to five
	for i := 0; i < 3; i++ {
		if code, b := call("POST", "/api/sajtovi/novi", "{}", true); code != 200 {
			return fmt.Errorf("sajt %d: %d %s", i+3, code, b)
		}
	}
	if code, b := call("POST", "/api/sajtovi/novi", "{}", true); code != http.StatusBadRequest || !strings.Contains(b, "najviše 5") {
		return fmt.Errorf("šesti sajt: %d %s", code, b)
	}
	// the panel login of the computer covers every site
	if _, err := first.SetPanelPassword("", "lozinka-racunara-1"); err != nil {
		return err
	}
	if id, _ := statusSite(); id != "" {
		return errors.New("bez prijave se vidi drugi sajt")
	}
	if _, page := call("GET", "/", "", false); !strings.Contains(page, "<title>Moba: prijava</title>") {
		return errors.New("stranica drugog sajta bez prijave na panel")
	}
	// logging in while another site is chosen: the computer's login, and that site shows
	if code, b := call("POST", "/api/login", `{"password":"lozinka-racunara-1"}`, true); code != 200 {
		return fmt.Errorf("prijava dok je izabran drugi sajt: %d %s", code, b)
	}
	if id, f := statusSite(); id == "" || id == first.id.SiteID() || f {
		return fmt.Errorf("posle prijave panel pokazuje %q (prvi %v)", id, f)
	}
	first.removePanelAuth("selftest")
	// the next start finds them in their folders, in order
	os.WriteFile(filepath.Join(sites.others()[1].dataDir, "settings.json"), []byte(`{"replicate":true}`), 0o600)
	first2, err := mkFirst()
	if err != nil {
		return err
	}
	again, err := openSites(first2, filepath.Join(root, "sajtovi"), mk)
	if err != nil {
		return err
	}
	o := again.others()
	if len(o) != 4 || filepath.Base(o[0].dataDir) != "2" || filepath.Base(o[3].dataDir) != "5" || o[0].id.SiteID() != x.id.SiteID() {
		return fmt.Errorf("posle ponovnog pokretanja: %d sajtova", len(o))
	}
	if o[1].settings.Replicate {
		return errors.New("posle ponovnog pokretanja drugi sajt nudi prostor komšijama")
	}
	return nil
}
