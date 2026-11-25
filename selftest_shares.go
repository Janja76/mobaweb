package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// recoveryShares (0.13.24): the recovery key in three parts, any two open the
// copy, one alone opens nothing; part 3 is on the gateway, shown only to the
// signed-in account, with a mail notice.
func (t *selfTest) recoveryShares() error {
	// ---- the parts themselves ----
	for k := 0; k < 50; k++ {
		s := newRecoverySecret()
		p := splitRecovery(s)
		for a := 0; a < 3; a++ {
			for b := 0; b < 3; b++ {
				if a == b {
					continue
				}
				got, err := recoverySecretFrom(strings.ToLower(formatShare(byte(a+1), p[a])), formatShare(byte(b+1), p[b]))
				if err != nil || !bytes.Equal(got, s) {
					return fmt.Errorf("delovi %d i %d ne vraćaju ključ: %v", a+1, b+1, err)
				}
			}
			if bytes.Equal(p[a], s) {
				return errors.New("jedan deo je isti kao ključ")
			}
		}
	}
	s := newRecoverySecret()
	p := splitRecovery(s)
	d1, d2, d3 := formatShare(1, p[0]), formatShare(2, p[1]), formatShare(3, p[2])
	if _, err := recoverySecretFrom(d1, ""); err == nil || !strings.Contains(err.Error(), "drugi deo") {
		return fmt.Errorf("jedan deo sam: %v", err)
	}
	if _, err := recoverySecretFrom(d1, d1); err == nil {
		return errors.New("isti deo dva puta je prihvaćen")
	}
	typo := []byte(d2)
	typo[8] = map[bool]byte{true: 'B', false: 'A'}[typo[8] == 'A']
	if _, err := recoverySecretFrom(d1, string(typo)); err == nil || !strings.Contains(err.Error(), "drugi deo") {
		return fmt.Errorf("greška u prepisu dela: %v", err)
	}
	other := splitRecovery(newRecoverySecret())
	if got, err := recoverySecretFrom(d1, formatShare(2, other[1])); err == nil && bytes.Equal(got, s) {
		return errors.New("delovi dva različita ključa daju ključ")
	}
	if _, err := parseRecoveryKey(d3); err == nil {
		return errors.New("deo je prihvaćen kao ceo ključ")
	}
	// a whole key that happens to start with D1 is still a whole key
	for i := 0; i < 50000; i++ {
		x := newRecoverySecret()
		if k := formatRecoveryKey(x); strings.HasPrefix(k, "D1") {
			if got, err := recoverySecretFrom(k, ""); err != nil || !bytes.Equal(got, x) {
				return fmt.Errorf("ceo ključ koji počinje sa D1: %v", err)
			}
			break
		}
	}

	// ---- Moba and the gateway ----
	n := t.owner
	site := n.id.SiteID()
	if _, ok := n.recoveryConf(); ok {
		return errors.New("oporavak je već uključen pre probe")
	}
	if code, _, body := t.recCall(n, n.apiRecovery, "POST", `{"action":"new","mode":"delovi"}`); code == 200 || !strings.Contains(body, "nalog") {
		return fmt.Errorf("ključ u tri dela bez naloga: %d %s", code, body)
	}
	if err := n.postRecoveryShare(d3); err == nil || !strings.Contains(err.Error(), "nalog") {
		return fmt.Errorf("kapija je primila deo 3 za sajt bez naloga: %v", err)
	}
	if sh, _ := t.g.recovery.Share(site); sh != "" {
		return errors.New("deo 3 sajta bez naloga je na kapiji")
	}
	if _, err := t.g.users.LinkVerified(site, "oporavak@primer.rs", "google", "oporavak"); err != nil {
		return err
	}
	defer t.g.users.Unlink(site)
	code, k, body := t.recCall(n, n.apiRecovery, "POST", `{"action":"new","mode":"delovi"}`)
	if code != 200 {
		return fmt.Errorf("novi ključ u tri dela: %d %s", code, body)
	}
	k1, _ := k["key"].(string)
	k2, _ := k["key2"].(string)
	if x, _, ok := shareOf(k1); !ok || x != 1 {
		return fmt.Errorf("deo 1: %q", k1)
	}
	if x, _, ok := shareOf(k2); !ok || x != 2 || !strings.Contains(fmt.Sprint(k["qr2"]), "<svg") {
		return fmt.Errorf("deo 2 i QR kod za telefon: %q", k2)
	}
	if share3Re.MatchString(body) {
		return errors.New("deo 3 je stigao u panel (treba samo na kapiju)")
	}
	if code, _, _ = t.recCall(n, n.apiRecovery, "POST", `{"action":"confirm","last":"`+k1[len(k1)-4:]+`","last2":"ZZZZ"}`); code == 200 {
		return errors.New("pogrešna poslednja 4 znaka dela 2 su prihvaćena")
	}
	if sh, _ := t.g.recovery.Share(site); sh != "" {
		return errors.New("deo 3 je na kapiji pre potvrde")
	}
	code, res, body := t.recCall(n, n.apiRecovery, "POST", `{"action":"confirm","last":"`+k1[len(k1)-4:]+`","last2":"`+strings.ToLower(k2[len(k2)-4:])+`"}`)
	if code != 200 || res["err"] != nil {
		return fmt.Errorf("potvrda ključa u tri dela: %d %s", code, body)
	}
	k3, _ := t.g.recovery.Share(site)
	if x, _, ok := shareOf(k3); !ok || x != 3 {
		return fmt.Errorf("kapija nema deo 3: %q", k3)
	}
	if conf, ok := n.recoveryConf(); !ok || conf.Mode != "delovi" {
		return errors.New("Moba ne zna da je ključ u tri dela")
	}
	raw, _ := os.ReadFile(filepath.Join(n.dataDir, recoveryFile))
	for _, d := range []string{k1, k2, k3} {
		if strings.Contains(string(raw), d[3:12]) {
			return errors.New("deo ključa je upisan na računar")
		}
	}
	if _, ok := t.g.recovery.Get(site); !ok {
		return errors.New("kapija nema kopiju posle uključivanja ključa u tri dela")
	}

	// ---- part 3 on the account's page ----
	var mu sync.Mutex
	var mails []string
	origMail := sendUserMail
	sendUserMail = func(_ MailSettings, to, subj, body string) error {
		mu.Lock()
		mails = append(mails, to+"|"+subj+"|"+body)
		mu.Unlock()
		return nil
	}
	t.g.notify.mu.Lock()
	origN := t.g.notify.c
	t.g.notify.c = NotifyConf{Enabled: true, Host: "smtp.test", Port: 587, User: "kapija@moba.test", To: "operater@moba.test"}
	t.g.notify.mu.Unlock()
	defer func() {
		sendUserMail = origMail
		t.g.notify.mu.Lock()
		t.g.notify.c = origN
		t.g.notify.mu.Unlock()
	}()
	tok, err := t.g.users.LoginVerified("oporavak@primer.rs", "google", "oporavak")
	if err != nil {
		return err
	}
	cookie := t.g.userCookieName() + "=" + tok
	a, _ := t.visit("GET", "", "/nalog/", nil, map[string]string{"Cookie": cookie})
	if !strings.Contains(a.body, "Prikaži deo 3") || strings.Contains(a.body, k3[3:12]) {
		return errors.New("stranica naloga: dugme za deo 3, a deo se ne vidi dok se ne zatraži")
	}
	post := func(site, ck string) answer {
		a, _ := t.visit("POST", "", "/nalog/deo", strings.NewReader(url.Values{"site": {site}}.Encode()), map[string]string{"Cookie": ck, "Content-Type": "application/x-www-form-urlencoded"})
		return a
	}
	if a := post(site, ""); strings.Contains(a.body, k3[3:12]) {
		return errors.New("deo 3 se vidi bez prijave")
	}
	if a := post("tudji-sajt", cookie); share3Re.MatchString(a.body) {
		return errors.New("deo 3 tuđeg sajta se vidi")
	}
	if a := post(site, cookie); !strings.Contains(a.body, k3) {
		return fmt.Errorf("deo 3 se ne vidi ni posle prijave: %d", a.code)
	}
	if err := until(5*time.Second, "obaveštenje o prikazu dela 3", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(mails) > 0 && strings.HasPrefix(mails[len(mails)-1], "oporavak@primer.rs|") && strings.Contains(mails[len(mails)-1], "deo 3")
	}); err != nil {
		return err
	}

	// ---- a new computer: any two parts ----
	newDir := filepath.Join(t.root, "rec-delovi", "node")
	os.MkdirAll(newDir, 0o700)
	fresh := &Node{client: stClient, dataDir: newDir, noRestart: true, settings: Settings{Gateway: t.gwURL}}
	for _, pair := range [][2]string{{k1, k2}, {k1, k3}, {k3, k2}} {
		code, res, body := t.recCall(fresh, fresh.apiRecoveryRestore, "POST", `{"key":"`+pair[0]+`","key2":"`+strings.ToLower(pair[1])+`"}`)
		if code != 200 || res["site"] != site {
			return fmt.Errorf("vraćanje sa delovima %s i %s: %d %s", pair[0][:2], pair[1][:2], code, body)
		}
	}
	if code, _, _ := t.recCall(fresh, fresh.apiRecoveryRestore, "POST", `{"key":"`+k1+`"}`); code == 200 {
		return errors.New("jedan deo je vratio sajt")
	}
	// what the restarted Moba sees: the site and its account, without a new login
	back, err := newNode(nodeConfig{dataDir: newDir, gateway: t.gwURL, gatewayExplicit: true})
	if err != nil {
		return fmt.Errorf("pokretanje posle vraćanja: %v", err)
	}
	back.client = stClient
	if back.id.SiteID() != site {
		return fmt.Errorf("posle vraćanja sajt je %s, a ne %s", back.id.SiteID(), site)
	}
	if st, err := back.nalogCall("status", "", ""); err != nil || st.Email != "oporavak@primer.rs" || !st.Confirmed {
		return fmt.Errorf("posle vraćanja nalog nije tu: %+v %v", st, err)
	}
	if code, _, _ := t.recCall(fresh, fresh.apiRecoveryRestore, "POST", `{"key":"`+k1+`","key2":"`+formatShare(2, other[1])+`"}`); code == 200 {
		return errors.New("delovi dva različita ključa su vratili sajt")
	}

	// ---- back to one key: part 3 is taken away ----
	code, k, _ = t.recCall(n, n.apiRecovery, "POST", `{"action":"new"}`)
	key, _ := k["key"].(string)
	if code != 200 || key == "" {
		return errors.New("novi ključ u jednom delu")
	}
	if code, _, body = t.recCall(n, n.apiRecovery, "POST", `{"action":"confirm","last":"`+key[len(key)-4:]+`"}`); code != 200 {
		return fmt.Errorf("potvrda ključa u jednom delu: %d %s", code, body)
	}
	if sh, _ := t.g.recovery.Share(site); sh != "" {
		return errors.New("posle ključa u jednom delu deo 3 je ostao na kapiji")
	}
	if code, _, _ := t.recCall(fresh, fresh.apiRecoveryRestore, "POST", `{"key":"`+k1+`","key2":"`+k2+`"}`); code == 200 {
		return errors.New("stari delovi i dalje vraćaju sajt posle novog ključa")
	}
	// turned off: nothing stays
	if code, _, body = t.recCall(n, n.apiRecovery, "POST", `{"action":"off"}`); code != 200 {
		return fmt.Errorf("isključivanje: %d %s", code, body)
	}
	if _, ok := t.g.recovery.Get(site); ok {
		return errors.New("posle isključivanja kopija je ostala")
	}
	return nil
}

// share3Re: part 3 of a key begins with "D3-"; inside the random text of
// another part the same letters may stand after a letter or digit.
var share3Re = regexp.MustCompile(`(^|[^A-Za-z0-9])D3-`)
