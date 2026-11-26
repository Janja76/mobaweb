package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"time"
)

// siblingAccount (0.13.38): another site in the same Moba joins the first
// site's account by itself (both keys sign), so the owner does not sign in
// again and the guide does not send him to choose a name the gateway refuses.
// Not before the first site's e-mail is confirmed, not past the account's
// limit, and not with a signature of a site that is not the first one.
func (t *selfTest) siblingAccount() error {
	g := t.g
	g.formLimit = newRateLimiter(1000, 10*time.Minute)
	oldRetry := siblingRetry
	siblingRetry = 0
	defer func() { siblingRetry = oldRetry }()
	root := filepath.Join(t.root, "isti-nalog")
	first, err := newNode(nodeConfig{dataDir: filepath.Join(root, "1"), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
	if err != nil {
		return err
	}
	mk := func(dir string) (*Node, error) {
		return newNode(nodeConfig{dataDir: filepath.Join(root, dir), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50, primary: first})
	}
	second, err := mk("2")
	if err != nil {
		return err
	}
	acc := func(n *Node) string { return g.users.Status(n.id.SiteID()).Email }

	// the first site has no account: nothing happens, quietly
	if _, ok := second.siblingLink(); ok || acc(second) != "" {
		return errors.New("drugi sajt je povezan iako prvi nema nalog")
	}
	// an account waiting for confirmation is not enough
	mail := "isti-nalog@primer.rs"
	if _, err := g.users.Link(first.id.SiteID(), mail, "lozinka-isti-1"); err != nil {
		return err
	}
	if _, ok := second.siblingLink(); ok || acc(second) != "" {
		return errors.New("drugi sajt je povezan sa nepotvrđenim nalogom")
	}
	if !strings.Contains(second.siblingErr, "nije potvrđen") {
		return fmt.Errorf("razlog bez potvrde: %q", second.siblingErr)
	}
	g.users.mu.Lock()
	g.users.Accounts[mail].Confirmed = true
	g.users.mu.Unlock()

	// the panel's state of the account does it: the same account, confirmed
	srv := httptest.NewServer(second.panelHandler())
	defer srv.Close()
	req0, _ := http.NewRequest("GET", srv.URL+"/api/nalog", nil)
	req0.Header.Set("X-Moba-Panel", panelToken)
	r0, err := http.DefaultClient.Do(req0)
	if err != nil {
		return err
	}
	b0, _ := io.ReadAll(r0.Body)
	r0.Body.Close()
	st, body := r0.StatusCode, string(b0)
	if st != 200 || acc(second) != mail || !strings.Contains(body, mail) {
		return fmt.Errorf("drugi sajt nije na nalogu prvog: %d %s (%q)", st, body, acc(second))
	}
	if s := g.users.Status(second.id.SiteID()); !s.Confirmed {
		return errors.New("drugi sajt je na nepotvrđenom nalogu")
	}
	// the gateway's "may I publish" follows at once
	second.refreshAccount()
	second.mu.Lock()
	need := second.account != nil && second.account.NeedUser
	second.mu.Unlock()
	if need {
		return errors.New("posle veze kapija i dalje traži nalog za drugi sajt")
	}

	// a stranger's key cannot put a site on someone's account
	stranger, err := newNode(nodeConfig{dataDir: filepath.Join(root, "tudji"), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
	if err != nil {
		return err
	}
	third, err := mk("3")
	if err != nil {
		return err
	}
	req := signNalogReq(third.id, "sibling", "", "")
	sib := signOwnerReq(stranger.id, siblingWhat(third.id.SiteID()))
	req.Sibling = &sib
	if _, err := third.nalogPost(req); err == nil || acc(third) != "" {
		return errors.New("tuđ ključ bez naloga je povezao sajt")
	}
	// the first site's signature for another site does not fit this one
	req = signNalogReq(third.id, "sibling", "", "")
	sib = signOwnerReq(first.id, siblingWhat(second.id.SiteID()))
	req.Sibling = &sib
	if _, err := third.nalogPost(req); err == nil || acc(third) != "" {
		return errors.New("potpis prvog sajta za drugi sajt važi i za treći")
	}
	req = signNalogReq(third.id, "sibling", "", "")
	req.Sibling = nil
	if _, err := third.nalogPost(req); err == nil || !strings.Contains(err.Error(), "nedostaje potpis prvog sajta") {
		return fmt.Errorf("veza bez potpisa prvog sajta: %v", err)
	}

	// the account's limit holds
	old := g.users.maxSites
	g.users.maxSites = func() int { return 2 }
	defer func() { g.users.maxSites = old }()
	if _, ok := third.siblingLink(); ok || acc(third) != "" {
		return errors.New("treći sajt je povezan preko granice naloga")
	}
	g.users.maxSites = func() int { return 3 }
	if _, ok := third.siblingLink(); !ok || acc(third) != mail {
		return errors.New("treći sajt nije povezan ispod granice")
	}
	// with "Nalog obavezan", the regular check of the account joins a new site
	// by itself, without the panel
	pol := g.accounts.Policy()
	if !pol.RequireUser {
		p2 := pol
		p2.RequireUser = true
		if err := g.accounts.SetPolicy(p2); err != nil {
			return err
		}
		defer g.accounts.SetPolicy(pol)
	}
	g.users.maxSites = func() int { return 4 }
	fourth, err := mk("4")
	if err != nil {
		return err
	}
	fourth.refreshAccount()
	fourth.mu.Lock()
	need = fourth.account == nil || fourth.account.NeedUser
	fourth.mu.Unlock()
	if acc(fourth) != mail || need {
		return fmt.Errorf("provera naloga nije povezala nov sajt: %q, čeka nalog %v", acc(fourth), need)
	}
	if g.users.LinkSibling(first.id.SiteID(), first.id.SiteID()) == nil {
		return errors.New("sajt je sam sebi prvi sajt")
	}
	return nil
}
