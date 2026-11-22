package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// userGate (0.13.15): with "Nalog obavezan" a new site publishes and claims a
// name only once it is linked to an account with a confirmed e-mail; one trial
// per e-mail; older sites get userGraceDays; the switch turns it all off.
func (t *selfTest) userGate() error {
	g := t.g
	// the panel shows the account as the first step while the gateway asks for it
	for _, x := range []string{`<div class="card reg" id="regBox" hidden></div>`, "drawNalog('regBox')", "ACC.need_user||ACC.user_by", "Prvi korak: nalog na mobaweb.net", "goCard('pc','bkCard')", "det.className='bkset';det.open=BKOPEN", "Uključi zakazivanje termina preko sajta", "mk('button','danger solid',T('Ukloni ovaj sajt sa naloga'"} {
		if !strings.Contains(panelHTML, x) {
			return fmt.Errorf("panel nema prvi korak za nalog: %q", x)
		}
	}
	// the home grid keeps Kapija beside the side card; "Ovaj računar" starts with the account
	if !strings.Contains(panelHTML, "querySelector(':scope>.card:not(.reg)')") || !strings.Contains(panelHTML, "ACC&&ACC.need_user?[{el:'regBox'") {
		return errors.New("panel: Kapija ili vodič ne prate prvi korak za nalog")
	}
	pc := panelHTML[strings.Index(panelHTML, `<section id="t-pc"`):]
	order := []string{`id="nalogBox"`, `id="authBox"`, "<h2>Mejl nalog i obaveštenja</h2>", "<h2>Komšije</h2>", `id="bkCard"`}
	for i := 1; i < len(order); i++ {
		if a, b := strings.Index(pc, order[i-1]), strings.Index(pc, order[i]); a < 0 || b < 0 || a > b {
			return fmt.Errorf("Ovaj računar: %s treba pre %s", order[i-1], order[i])
		}
	}
	var mu sync.Mutex
	var mails []string
	origMail := sendUserMail
	sendUserMail = func(m MailSettings, to, subject, body string) error {
		mu.Lock()
		mails = append(mails, body)
		mu.Unlock()
		return nil
	}
	g.notify.mu.Lock()
	origConf := g.notify.c
	g.notify.c = NotifyConf{Enabled: true, Host: "smtp.test", Port: 587, User: "kapija@moba.test", To: "operater@moba.test"}
	g.notify.mu.Unlock()
	origPol := g.accounts.Policy()
	defer func() {
		sendUserMail = origMail
		g.notify.mu.Lock()
		g.notify.c = origConf
		g.notify.mu.Unlock()
		g.accounts.SetPolicy(origPol)
	}()
	p := origPol
	p.RequireUser, p.Trial = true, true
	p.IPLimits = map[string]int{"127.0.0.1": 1000}
	g.formLimit = newRateLimiter(1000, 10*time.Minute)
	defer func() { g.formLimit = newRateLimiter(10, 10*time.Minute) }()
	time.Sleep(1100 * time.Millisecond) // the owner's account is older than the switch
	if err := g.accounts.SetPolicy(p); err != nil {
		return err
	}
	since0 := g.accounts.Policy().RequireUserSince
	if since0 == 0 {
		return errors.New("uključivanje ne pamti od kada važi")
	}
	time.Sleep(1100 * time.Millisecond)
	if err := g.accounts.SetPolicy(p); err != nil || g.accounts.Policy().RequireUserSince != since0 {
		return errors.New("ponovno čuvanje pravila pomera rok za stare sajtove")
	}
	// an older site: publishes without an account for userGraceDays, and is told until when
	if info := g.accountInfo(t.owner.id.SiteID()); info.NeedUser || info.UserBy == 0 {
		return fmt.Errorf("stari sajt: need_user=%v user_by=%d", info.NeedUser, info.UserBy)
	}
	writeFiles(t.siteDir(), map[string]string{"nalog-rok.html": "<title>r</title><p>stari sajt objavljuje bez naloga</p>"})
	if _, err := t.owner.Publish(t.siteDir()); err != nil || t.owner.publishWarn != "" {
		return fmt.Errorf("stari sajt u roku ne može da objavi: %v %s", err, t.owner.publishWarn)
	}
	mk := func(i int) (*Node, string, error) {
		n, err := newNode(nodeConfig{dataDir: filepath.Join(t.root, fmt.Sprintf("nalog-%d", i)), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
		if err != nil {
			return nil, "", err
		}
		dir := filepath.Join(t.root, fmt.Sprintf("nalog-sajt-%d", i))
		writeFiles(dir, map[string]string{"index.html": fmt.Sprintf("<title>n%d</title><p>sajt %d</p>", i, i)})
		return n, dir, nil
	}
	publish := func(n *Node, dir string) error {
		if _, err := n.Publish(dir); err != nil {
			return err
		}
		if n.publishWarn != "" {
			return errors.New(n.publishWarn)
		}
		return nil
	}
	a, adir, err := mk(1)
	if err != nil {
		return err
	}
	if info := g.accountInfo(a.id.SiteID()); !info.NeedUser {
		return errors.New("novi sajt bez naloga: kapija ne kaže da treba nalog")
	}
	if err := publish(a, adir); err == nil || !strings.Contains(err.Error(), "otvori nalog") {
		return fmt.Errorf("objava bez naloga: %v", err)
	}
	if _, ok := g.accounts.Get(a.id.SiteID()); ok {
		return errors.New("odbijena objava je ipak otvorila probni period")
	}
	if _, err := a.ClaimName("bez-naloga-ime"); err == nil || !strings.Contains(err.Error(), "otvori nalog") {
		return fmt.Errorf("ime bez naloga: %v", err)
	}
	// open the account from Moba; until the e-mail is confirmed, still no
	if _, err := a.nalogCall("link", "probni@primer.rs", "probna-lozinka-1"); err != nil {
		return err
	}
	if err := publish(a, adir); err == nil || !strings.Contains(err.Error(), "nije potvrđen") || !strings.Contains(err.Error(), "probni@primer.rs") {
		return fmt.Errorf("objava pre potvrde mejla: %v", err)
	}
	mu.Lock()
	m := ""
	if len(mails) > 0 {
		m = mails[len(mails)-1]
	}
	mu.Unlock()
	tok := regexp.MustCompile(`/nalog/potvrda\?t=([0-9a-f]{64})`).FindStringSubmatch(m)
	if tok == nil {
		return errors.New("nema mejla za potvrdu")
	}
	if r, _ := t.page("", "/nalog/potvrda?t="+tok[1]); r.code != 303 {
		return fmt.Errorf("potvrda mejla: %d", r.code)
	}
	if err := publish(a, adir); err != nil {
		return fmt.Errorf("objava posle potvrde: %v", err)
	}
	if x, ok := g.accounts.Get(a.id.SiteID()); !ok || x.Status != accTrial {
		return fmt.Errorf("posle potvrde nema probnog perioda: %+v", x)
	}
	if _, err := a.ClaimName("sa-nalogom"); err != nil {
		return fmt.Errorf("ime posle potvrde: %v", err)
	}
	// a second site on the same e-mail: no second trial
	b, bdir, err := mk(2)
	if err != nil {
		return err
	}
	if _, err := b.nalogCall("link", "probni@primer.rs", "probna-lozinka-1"); err != nil {
		return err
	}
	if err := publish(b, bdir); err == nil || !strings.Contains(err.Error(), "već postoji probni sajt") {
		return fmt.Errorf("drugi sajt na istom mejlu: %v", err)
	}
	if x, _ := g.accounts.Get(b.id.SiteID()); x.Status != accPending {
		return fmt.Errorf("drugi sajt nije na čekanju: %+v", x)
	}
	// the same e-mail again after the account was deleted: still no second trial
	if err := a.nalogCallErr("unlink"); err != nil {
		return err
	}
	if err := b.nalogCallErr("unlink"); err != nil {
		return err
	}
	c, cdir, err := mk(3)
	if err != nil {
		return err
	}
	if _, err := c.nalogCall("link", "probni@primer.rs", "probna-lozinka-1"); err != nil {
		return err
	}
	mu.Lock()
	m = mails[len(mails)-1]
	mu.Unlock()
	if tok = regexp.MustCompile(`/nalog/potvrda\?t=([0-9a-f]{64})`).FindStringSubmatch(m); tok == nil {
		return errors.New("nema drugog mejla za potvrdu")
	}
	t.page("", "/nalog/potvrda?t="+tok[1])
	if err := publish(c, cdir); err == nil || !strings.Contains(err.Error(), "već postoji probni sajt") {
		return fmt.Errorf("isti mejl posle brisanja naloga dobija nov probni period: %v", err)
	}
	// the grace for older sites ends
	g.accounts.mu.Lock()
	since := time.Now().Unix() - (userGraceDays+1)*86400
	g.accounts.pol.RequireUserSince = since
	g.accounts.mu.Unlock()
	own := t.owner.id.SiteID()
	ownAcc, _ := g.accounts.Get(own)
	defer g.accounts.Update(own, func(x *Account) { x.Created = ownAcc.Created })
	g.accounts.Update(own, func(x *Account) { x.Created = since - 3600 })
	if err := publish(t.owner, t.siteDir()); err == nil || !strings.Contains(err.Error(), "otvori nalog") {
		return fmt.Errorf("stari sajt posle roka: %v", err)
	}
	// the older site opens its account; a new site on that e-mail is its second
	if _, err := t.owner.nalogCall("link", "stari@primer.rs", "stara-lozinka-12"); err != nil {
		return err
	}
	mu.Lock()
	m = mails[len(mails)-1]
	mu.Unlock()
	if tok = regexp.MustCompile(`/nalog/potvrda\?t=([0-9a-f]{64})`).FindStringSubmatch(m); tok == nil {
		return errors.New("nema mejla za potvrdu starog sajta")
	}
	t.page("", "/nalog/potvrda?t="+tok[1])
	if err := publish(t.owner, t.siteDir()); err != nil {
		return fmt.Errorf("stari sajt sa nalogom: %v", err)
	}
	e, edir, err := mk(5)
	if err != nil {
		return err
	}
	if _, err := e.nalogCall("link", "stari@primer.rs", "stara-lozinka-12"); err != nil {
		return err
	}
	if err := publish(e, edir); err == nil || !strings.Contains(err.Error(), "već postoji probni sajt") {
		return fmt.Errorf("novi sajt na nalogu starog sajta: %v", err)
	}
	t.owner.nalogCallErr("unlink")
	// a gateway whose policy.json is from before 0.13.15 switches it on, with a date
	pd := filepath.Join(t.root, "stara-pravila")
	os.MkdirAll(pd, 0o700)
	os.WriteFile(filepath.Join(pd, "policy.json"), []byte(`{"trial":true,"trial_days":30,"trial_mb":10,"grace_days":5,"trials_per_ip":3}`), 0o600)
	if old, err := openAccounts(pd, nil); err != nil || !old.Policy().RequireUser || old.Policy().RequireUserSince == 0 {
		return fmt.Errorf("stara pravila: %v %+v", err, old.Policy())
	}
	// switched off: as before 0.13.15
	p.RequireUser = false
	if err := g.accounts.SetPolicy(p); err != nil {
		return err
	}
	d, ddir, err := mk(4)
	if err != nil {
		return err
	}
	if err := publish(d, ddir); err != nil {
		return fmt.Errorf("isključeno pravilo, objava bez naloga: %v", err)
	}
	return publish(t.owner, t.siteDir())
}
