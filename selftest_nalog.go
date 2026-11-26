package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// userAccounts: the account on the gateway's site (0.12.0), from opening it in
// Moba to the read-only page, password changes and sign-outs.
func (t *selfTest) userAccounts() error {
	g, n := t.g, t.owner
	// mail goes to a list instead of an SMTP server
	var mu sync.Mutex
	var mails []string
	origMail := sendUserMail
	sendUserMail = func(m MailSettings, to, subject, body string) error {
		mu.Lock()
		mails = append(mails, to+"|"+subject+"|"+body)
		mu.Unlock()
		return nil
	}
	g.notify.mu.Lock()
	origConf := g.notify.c
	g.notify.c = NotifyConf{Enabled: true, Host: "smtp.test", Port: 587, User: "kapija@moba.test", To: "operater@moba.test"}
	g.notify.mu.Unlock()
	origLimit := g.loginLimit
	g.loginLimit = newRateLimiter(1000, 10*time.Minute)
	g.formLimit = newRateLimiter(1000, 10*time.Minute)
	defer func() {
		sendUserMail = origMail
		g.notify.mu.Lock()
		g.notify.c = origConf
		g.notify.mu.Unlock()
		g.loginLimit = origLimit
		g.formLimit = newRateLimiter(10, 10*time.Minute)
	}()
	lastMail := func() string {
		mu.Lock()
		defer mu.Unlock()
		if len(mails) == 0 {
			return ""
		}
		return mails[len(mails)-1]
	}
	mailCount := func() int { mu.Lock(); defer mu.Unlock(); return len(mails) }
	tokenIn := func(m, path string) string {
		re := regexp.MustCompile(regexp.QuoteMeta(path) + `\?t=([0-9a-f]{64})`)
		if x := re.FindStringSubmatch(m); x != nil {
			return x[1]
		}
		return ""
	}
	// Moba's panel: /api/nalog
	panel := func(method, body string) (int, string) {
		req := httptest.NewRequest(method, "/api/nalog", strings.NewReader(body))
		rec := httptest.NewRecorder()
		n.apiNalog(rec, req)
		return rec.Code, rec.Body.String()
	}
	origin := strings.TrimSuffix(t.gwURL, "/")
	form := func(p string, v url.Values, cookie string) (answer, error) {
		h := map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": origin}
		if cookie != "" {
			h["Cookie"] = cookie
		}
		return t.visit("POST", "", p, strings.NewReader(v.Encode()), h)
	}
	login := func(email, pw string) (answer, string, error) {
		a, err := form("/nalog/prijava", url.Values{"email": {email}, "lozinka": {pw}}, "")
		if err != nil {
			return a, "", err
		}
		for _, c := range (&http.Response{Header: a.hdr}).Cookies() {
			if c.Name == "moba_nalog" && c.Value != "" {
				if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
					return a, "", errors.New("kolačić naloga nije HttpOnly i SameSite=Lax")
				}
				return a, "moba_nalog=" + c.Value, nil
			}
		}
		return a, "", nil
	}
	dash := func(cookie string) (answer, error) {
		return t.visit("GET", "", "/nalog/", nil, map[string]string{"Cookie": cookie})
	}

	// 1) no account yet
	if code, body := panel("GET", ""); code != 200 || !strings.Contains(body, `"email":""`) {
		return fmt.Errorf("stanje bez naloga: %d %s", code, short(body))
	}
	// 2) opening it: a weak password is refused; a good one sends a confirmation mail
	if code, body := panel("POST", `{"action":"link","email":"vlasnik@primer.rs","password":"kratka"}`); code == 200 || !strings.Contains(body, "10 znakova") {
		return fmt.Errorf("kratka lozinka prihvaćena: %d %s", code, short(body))
	}
	if code, body := panel("POST", `{"action":"link","email":"Vlasnik@Primer.rs","password":"dobra-lozinka-1"}`); code != 200 || !strings.Contains(body, `"confirmed":false`) {
		return fmt.Errorf("otvaranje naloga: %d %s", code, short(body))
	}
	m := lastMail()
	tok := tokenIn(m, "/nalog/potvrda")
	if !strings.HasPrefix(m, "vlasnik@primer.rs|") || tok == "" {
		return fmt.Errorf("mejl za potvrdu nije kako treba: %q", short(m))
	}
	if a, _, _ := login("vlasnik@primer.rs", "dobra-lozinka-1"); a.code != 401 || !strings.Contains(a.body, "potvr") {
		return fmt.Errorf("prijava pre potvrde mejla: %d", a.code)
	}
	if a, _ := t.page("", "/nalog/potvrda?t="+strings.Repeat("0", 64)); a.code != 400 {
		return fmt.Errorf("lažna potvrda: %d", a.code)
	}
	if a, _ := t.page("", "/nalog/potvrda?t="+tok); a.code != 303 || !strings.Contains(a.hdr.Get("Location"), "potvrdjen") {
		return fmt.Errorf("potvrda mejla: %d", a.code)
	}
	if st := g.users.Status(t.site()); !st.Confirmed || st.Email != "vlasnik@primer.rs" {
		return fmt.Errorf("posle potvrde: %+v", st)
	}

	// 3) signing in, and what the account shows
	if a, c, _ := login("vlasnik@primer.rs", "pogresna-lozinka"); a.code != 401 || c != "" {
		return fmt.Errorf("pogrešna lozinka: %d", a.code)
	}
	if a, c, _ := login("nepostoji@primer.rs", "dobra-lozinka-1"); a.code != 401 || c != "" || !strings.Contains(a.body, "pogrešan mejl ili lozinka") {
		return fmt.Errorf("nepostojeći nalog: %d", a.code)
	}
	a, cookie, err := login("VLASNIK@primer.rs", "dobra-lozinka-1")
	if err != nil {
		return err
	}
	if a.code != 303 || cookie == "" {
		return fmt.Errorf("prijava: %d, kolačić %q", a.code, cookie)
	}
	if a, _ := t.visit("GET", "", "/nalog/ja", nil, map[string]string{"Cookie": cookie}); a.code != 200 || !strings.Contains(a.body, `"email":"vlasnik@primer.rs"`) {
		return fmt.Errorf("/nalog/ja za prijavljenog: %d %s", a.code, short(a.body))
	}
	if a, _ := t.visit("GET", "", "/nalog/ja", nil, map[string]string{"Cookie": "moba_nalog=lazni; moba_prijava=1"}); a.code != 401 || !strings.Contains(strings.Join(a.hdr.Values("Set-Cookie"), ";"), "moba_prijava=;") {
		return fmt.Errorf("/nalog/ja bez prijave: %d (treba 401 i brisanje oznake)", a.code)
	}
	// the program box: the public setup for Windows and the download page for the rest, never the panels' link
	g.mu.Lock()
	oldLatest, oldDL := g.latest, g.download
	g.latest, g.download = "9.9.9", "https://kapija.test/preuzmi/tajni-kljuc/9.9.9/MobaSetup.exe"
	g.mu.Unlock()
	pd, _ := dash(cookie)
	g.mu.Lock()
	g.latest, g.download = oldLatest, oldDL
	g.mu.Unlock()
	if !strings.Contains(pd.body, `href="/preuzmi/MobaSetup.exe"`) || !strings.Contains(pd.body, "Preuzmi za Windows") || !strings.Contains(pd.body, `href="/pristup.html#preuzimanje">macOS i Linux`) || strings.Contains(pd.body, "tajni-kljuc") {
		return errors.New("nalog: preuzimanje Mobe nije za Windows i ostale sisteme posebno, ili pokazuje link panela")
	}
	d, _ := dash(cookie)
	label := strings.TrimSuffix(strings.TrimPrefix(g.siteURL(t.site()), "http://"), "/")
	// visits of the home page, so the list of pages has something to show
	for i := 0; i < 3; i++ {
		t.page(t.site(), "/")
	}
	for _, want := range []string{label, "Posete u poslednjih 30 dana", "Moba " + version + " je povezana", `<span class="pc-only"><br><a href="http://127.0.0.1:7777/" target="_blank" rel="noopener">Otvori Mobu</a>`, ".nalog .pc-only{display:none}", `target="_blank" rel="noopener">Otvori sajt</a>`, "Prostor:", "Odjavi me sa svih uređaja", "vlasnik@primer.rs", "<b>Proba</b>"} {
		if !strings.Contains(d.body, want) {
			return fmt.Errorf("stranica naloga nema %q", want)
		}
	}
	if !strings.Contains(d.hdr.Get("Content-Security-Policy"), "frame-ancestors 'none'") || d.hdr.Get("X-Frame-Options") != "DENY" || d.hdr.Get("Cache-Control") != "no-store" || d.hdr.Get("Referrer-Policy") != "same-origin" {
		return errors.New("stranici naloga nedostaju zaštitna zaglavlja")
	}
	if strings.Contains(strings.ToLower(d.body), "<script") {
		return errors.New("stranica naloga ima skriptu (treba samo HTML)")
	}
	if !strings.Contains(a.hdr.Get("Set-Cookie")+strings.Join(a.hdr.Values("Set-Cookie"), ";"), "moba_prijava=1") {
		return errors.New("posle prijave nema kolačića-oznake za zaglavlje sajta (moba_prijava)")
	}
	// inside the website's own page: its header and footer, the account in the middle
	tdir := filepath.Join(t.root, "sajt-o-mobi")
	os.MkdirAll(filepath.Join(tdir, "nalog"), 0o755)                                                                                                                                        // #nosec G301 -- privremeni folder selftesta
	os.WriteFile(filepath.Join(tdir, "nalog", "index.html"), []byte(`<html><body><header>ZAGLAVLJE-SAJTA</header><main><!--NALOG--></main><footer>PODNOZJE</footer></body></html>`), 0o644) // #nosec G306 -- privremeni fajl selftesta
	g.siteDir = tdir
	d2, _ := dash(cookie)
	g.siteDir = ""
	if !strings.Contains(d2.body, "ZAGLAVLJE-SAJTA") || !strings.Contains(d2.body, "PODNOZJE") || !strings.Contains(d2.body, "Posete u poslednjih 30 dana") || strings.Contains(d2.body, "<!--NALOG-->") {
		return errors.New("nalog nije prikazan unutar stranice sajta o Mobi")
	}
	// the old address leads to the new one
	if a, _ := t.page("", "/_moba/nalog/potvrda?t=abc"); a.code != 301 || a.hdr.Get("Location") != "/nalog/potvrda?t=abc" {
		return fmt.Errorf("stara adresa /_moba/nalog: %d %s", a.code, a.hdr.Get("Location"))
	}
	if a, _ := t.page("", "/nalog/"); !strings.Contains(a.body, "samo u aplikaciji Moba") {
		return errors.New("stranica za prijavu ne kaže da se nalog otvara samo u Mobi")
	}
	// a form from another site is refused
	if a, _ := t.visit("POST", "", "/nalog/odjava-svuda", strings.NewReader(""), map[string]string{"Cookie": cookie, "Origin": "http://zlo.test"}); a.code != 403 {
		return fmt.Errorf("odjava sa tuđeg sajta: %d (treba 403)", a.code)
	}
	if d, _ := dash(cookie); !strings.Contains(d.body, "Odjavi me") {
		return errors.New("tuđ sajt je odjavio korisnika")
	}

	// 4) one account sees only its own sites
	other := "drugisajt0000000000000000"
	if _, err := g.users.Link(other, "drugi@primer.rs", "druga-lozinka-1"); err != nil {
		return err
	}
	g.users.mu.Lock()
	g.users.Accounts["drugi@primer.rs"].Confirmed = true
	g.users.mu.Unlock()
	_, c2, _ := login("drugi@primer.rs", "druga-lozinka-1")
	if d2, _ := dash(c2); c2 == "" || strings.Contains(d2.body, label) || strings.Contains(d2.body, "vlasnik@primer.rs") {
		return errors.New("drugi nalog vidi tuđ sajt")
	} else if !strings.Contains(d2.body, "trenutno nema sajtova") {
		return errors.New("sajt koji nije na kapiji (obrisan) prikazan je na nalogu")
	}

	// 5) the same e-mail from Moba again: the password must match; the account stays confirmed
	before := mailCount()
	if code, body := panel("POST", `{"action":"link","email":"vlasnik@primer.rs","password":"neka-druga-lozinka"}`); code == 200 || !strings.Contains(body, "drugom lozinkom") {
		return fmt.Errorf("isti mejl, druga lozinka: %d %s", code, short(body))
	}
	if code, body := panel("POST", `{"action":"link","email":"vlasnik@primer.rs","password":"dobra-lozinka-1"}`); code != 200 || !strings.Contains(body, `"confirmed":true`) || mailCount() != before {
		return fmt.Errorf("ponovno povezivanje: %d %s", code, short(body))
	}
	// somebody else's site cannot be put on this account from Moba without the key: the gateway checks the signature
	forged := signNalogReq(n.id, "link", "napadac@primer.rs", "napadac-lozinka")
	forged.Email = "vlasnik@primer.rs"
	if a, _ := t.visit("POST", "", "/_moba/api/nalog", strings.NewReader(mustJSON(forged)), map[string]string{"Content-Type": "application/json"}); a.code != 403 {
		return fmt.Errorf("izmenjen potpisan zahtev prihvaćen: %d", a.code)
	}

	// 6) a new password from Moba ends every session
	if code, body := panel("POST", `{"action":"password","password":"nova-lozinka-22"}`); code != 200 {
		return fmt.Errorf("nova lozinka iz Mobe: %d %s", code, short(body))
	}
	if d, _ := dash(cookie); strings.Contains(d.body, "Odjavi me") {
		return errors.New("posle promene lozinke stara prijava i dalje važi")
	}
	if a, _, _ := login("vlasnik@primer.rs", "dobra-lozinka-1"); a.code != 401 {
		return errors.New("stara lozinka i dalje radi")
	}
	if _, cookie, _ = login("vlasnik@primer.rs", "nova-lozinka-22"); cookie == "" {
		return errors.New("nova lozinka ne radi")
	}

	// 7) a forgotten password: a mail with a one-time link; unknown e-mails get the same answer and no mail
	before = mailCount()
	a, _ = form("/nalog/zaboravljena", url.Values{"email": {"nepostoji@primer.rs"}}, "")
	same := a.body
	time.Sleep(100 * time.Millisecond)
	if a.code != 200 || mailCount() != before {
		return errors.New("zaboravljena lozinka za nepostojeći nalog poslala mejl")
	}
	// … nor for an account whose e-mail was never confirmed
	if _, err := g.users.Link("nepotvrdjen000000000000000", "nepotvrdjen@primer.rs", "neka-lozinka-55"); err != nil {
		return err
	}
	form("/nalog/zaboravljena", url.Values{"email": {"nepotvrdjen@primer.rs"}}, "")
	time.Sleep(100 * time.Millisecond)
	if mailCount() != before {
		return errors.New("zaboravljena lozinka za nepotvrđen nalog poslala mejl")
	}
	g.users.RemoveSite("nepotvrdjen000000000000000")
	a, _ = form("/nalog/zaboravljena", url.Values{"email": {"vlasnik@primer.rs"}}, "")
	if a.body != same {
		return errors.New("odgovor otkriva da li nalog postoji")
	}
	if err := until(3*time.Second, "mejl za novu lozinku", func() bool { return mailCount() > before }); err != nil {
		return err
	}
	rt := tokenIn(lastMail(), "/nalog/nova-lozinka")
	if rt == "" {
		return fmt.Errorf("mejl za novu lozinku nema link: %q", short(lastMail()))
	}
	if a, _ := form("/nalog/nova-lozinka", url.Values{"t": {rt}, "lozinka": {"treca-lozinka-333"}, "lozinka2": {"nije-ista-333"}}, ""); !strings.Contains(a.body, "ne slažu") {
		return errors.New("nove lozinke koje se ne slažu su prihvaćene")
	}
	if a, _ := form("/nalog/nova-lozinka", url.Values{"t": {rt}, "lozinka": {"treca-lozinka-333"}, "lozinka2": {"treca-lozinka-333"}}, ""); a.code != 303 {
		return fmt.Errorf("nova lozinka preko mejla: %d", a.code)
	}
	if a, _ := form("/nalog/nova-lozinka", url.Values{"t": {rt}, "lozinka": {"cetvrta-lozinka-4"}, "lozinka2": {"cetvrta-lozinka-4"}}, ""); a.code != 400 {
		return errors.New("link za novu lozinku radi dva puta")
	}
	if d, _ := dash(cookie); strings.Contains(d.body, "Odjavi me") {
		return errors.New("posle nove lozinke preko mejla stara prijava i dalje važi")
	}
	if _, cookie, _ = login("vlasnik@primer.rs", "treca-lozinka-333"); cookie == "" {
		return errors.New("lozinka postavljena preko mejla ne radi")
	}

	// 8) sign out everywhere; sign out
	_, c3, _ := login("vlasnik@primer.rs", "treca-lozinka-333")
	if a, _ := form("/nalog/odjava-svuda", nil, cookie); a.code != 303 || !strings.Contains(strings.Join(a.hdr.Values("Set-Cookie"), ";"), "moba_prijava=;") {
		return fmt.Errorf("odjava svuda: %d (i kolačić-oznaka treba da se obriše)", a.code)
	}
	if d, _ := dash(c3); strings.Contains(d.body, "Odjavi me") {
		return errors.New("odjava svuda nije odjavila drugi uređaj")
	}

	// 9) the accounts survive a restart of the gateway
	if u := openUsers(g.dataDir); u.Status(t.site()).Email != "vlasnik@primer.rs" || len(u.Accounts) != 2 {
		return errors.New("nalozi se ne čuvaju na disku")
	}
	if raw := readFileString(g.dataDir, "nalozi.json"); strings.Contains(raw, "treca-lozinka") || strings.Contains(raw, rt) {
		return errors.New("lozinka ili link je zapisan otvoreno")
	}

	// 10) too many attempts
	g.loginLimit = newRateLimiter(3, 10*time.Minute)
	for i := 0; i < 3; i++ {
		login("vlasnik@primer.rs", "pogresno-pogresno")
	}
	if a, _, _ := login("vlasnik@primer.rs", "treca-lozinka-333"); a.code != http.StatusTooManyRequests {
		return fmt.Errorf("posle previše pokušaja: %d (treba 429)", a.code)
	}

	// 11) taking the site off the account (from Moba); the operator deleting a site
	if code, body := panel("POST", `{"action":"unlink"}`); code != 200 || !strings.Contains(body, `"email":""`) {
		return fmt.Errorf("uklanjanje sa naloga: %d %s", code, short(body))
	}
	if _, ok := g.users.Accounts["vlasnik@primer.rs"]; ok {
		return errors.New("nalog bez sajtova nije obrisan")
	}
	g.users.RemoveSite(other)
	if len(g.users.Accounts) != 0 {
		return errors.New("brisanje sajta nije skinulo sajt sa naloga")
	}
	return nil
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func readFileString(dir, name string) string {
	b, _ := os.ReadFile(filepath.Join(dir, name)) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
	return string(b)
}
