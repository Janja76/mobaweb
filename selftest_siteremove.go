package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
)

// siteRemove (0.13.40): another site leaves its Moba for good. The gateway
// forgets it (name free for anyone, off the user account, no account, copy and
// recovery copy gone); its data is marked and moved aside at the next start,
// so the list no longer has it and a new site starts fresh in its place. The
// first site cannot be removed this way, and a stranger's key cannot remove it.
func (t *selfTest) siteRemove() error {
	g := t.g
	root := filepath.Join(t.root, "uklanjanje")
	mk := func(d string, p *Node) (*Node, error) {
		return newNode(nodeConfig{dataDir: d, gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50, primary: p})
	}
	first, err := newNode(nodeConfig{dataDir: filepath.Join(root, "node"), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
	if err != nil {
		return err
	}
	set, err := openSites(first, filepath.Join(root, "sajtovi"), mk)
	if err != nil {
		return err
	}
	two, err := set.add()
	if err != nil {
		return err
	}
	site := two.id.SiteID()
	// the second site has a name, an account, a place on the user account, a recovery copy
	if _, _, err := g.accounts.Open(site, "10.8.0.2", "", nil); err != nil {
		return err
	}
	name := "uklanjam-" + site[:6]
	if err := g.names.Assign(site, name); err != nil {
		return err
	}
	mail := "uklanjanje@primer.rs"
	if _, err := g.users.Link(first.id.SiteID(), mail, "lozinka-ukloni-1"); err != nil {
		return err
	}
	g.users.mu.Lock()
	g.users.Accounts[mail].Confirmed = true
	g.users.mu.Unlock()
	if _, ok := two.siblingLink(); !ok {
		return errors.New("drugi sajt nije na nalogu prvog")
	}

	// a stranger's signature does nothing
	stranger, _ := newNode(nodeConfig{dataDir: filepath.Join(root, "tudji"), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
	req := signOwnerReq(stranger.id, siteRemoveWhat)
	req.PubKey = two.id.PubB64()
	rb, _ := json.Marshal(req)
	rs, err := http.Post(t.gwURL+"/_moba/api/ukloni-sajt", "application/json", bytes.NewReader(rb))
	if err != nil {
		return err
	}
	rs.Body.Close()
	if rs.StatusCode != http.StatusForbidden {
		return fmt.Errorf("tuđ potpis: %d", rs.StatusCode)
	}
	if _, ok := g.accounts.Get(site); !ok {
		return errors.New("tuđ potpis je obrisao sajt")
	}
	// the first site stays
	if _, err := set.remove(first); err == nil {
		return errors.New("prvi sajt je uklonjen")
	}

	// through the panel: the shown site must be the one asked for
	srv := httptest.NewServer(first.panelHandler())
	defer srv.Close()
	call := func(body string) (int, string) {
		r, _ := http.NewRequest("POST", srv.URL+"/api/sajtovi/ukloni", strings.NewReader(body))
		r.Header.Set("X-Moba-Panel", panelToken)
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: siteCookie, Value: site}) // #nosec G124 -- kolačić zahteva u testu, ne postavlja se u pregledaču
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			return 0, err.Error()
		}
		defer resp.Body.Close()
		var b strings.Builder
		buf := make([]byte, 4096)
		n, _ := resp.Body.Read(buf)
		b.Write(buf[:n])
		back := false
		for _, c := range resp.Cookies() {
			back = back || (c.Name == siteCookie && c.Value == first.id.SiteID())
		}
		if resp.StatusCode == 200 && !back {
			return 0, "kolačić ne vraća panel na prvi sajt"
		}
		return resp.StatusCode, b.String()
	}
	first.noRestart = true
	if code, _ := call(`{"site":"` + first.id.SiteID() + `"}`); code != http.StatusConflict {
		return fmt.Errorf("uklanjanje sajta koji nije prikazan: %d", code)
	}
	if code, body := call(`{"site":"` + site + `"}`); code != 200 || !strings.Contains(body, `"boot"`) {
		return fmt.Errorf("uklanjanje kroz panel: %d %s", code, body)
	}

	// the gateway forgot it
	if _, ok := g.accounts.Get(site); ok {
		return errors.New("nalog sajta je ostao na kapiji")
	}
	if _, ok := g.names.Lookup(name); ok {
		return errors.New("ime nije oslobođeno")
	}
	if g.users.Status(site).Email != "" || g.users.Status(first.id.SiteID()).Sites != 1 {
		return errors.New("sajt je ostao na korisničkom nalogu")
	}
	if g.users.Status(first.id.SiteID()).Email != mail {
		return errors.New("prvi sajt je izgubio nalog")
	}
	// gone from the list now, marked, and moved aside at the next start
	if len(set.others()) != 0 {
		return errors.New("sajt je ostao na spisku sajtova")
	}
	if _, err := os.Stat(filepath.Join(two.dataDir, removeMark)); err != nil {
		return errors.New("folder sajta nije označen za uklanjanje")
	}
	if d := extraSiteDirs(set.root); len(d) != 0 {
		return fmt.Errorf("označen sajt bi se ponovo otvorio: %v", d)
	}
	first2, _ := newNode(nodeConfig{dataDir: first.dataDir, gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
	set2, err := openSites(first2, set.root, mk)
	if err != nil {
		return err
	}
	if len(set2.others()) != 0 {
		return errors.New("posle ponovnog pokretanja uklonjen sajt je i dalje tu")
	}
	if _, err := os.Stat(two.dataDir); !os.IsNotExist(err) {
		return errors.New("podaci uklonjenog sajta nisu premešteni")
	}
	kept, _ := filepath.Glob(filepath.Join(set.root, "uklonjeni", "2-*", "identity.key"))
	if len(kept) != 1 {
		return errors.New("podaci uklonjenog sajta nisu sačuvani u „uklonjeni“")
	}
	// a new site in its place starts fresh
	nw, err := set2.add()
	if err != nil {
		return err
	}
	if nw.id.SiteID() == site || filepath.Base(nw.dataDir) != "2" || nw.settings.Name != "" {
		return errors.New("nov sajt na istom mestu nije nov")
	}
	return nil
}
