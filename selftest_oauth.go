package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// oauthLogin (0.13.19): sign-in with Google or GitHub against a fake provider.
func (t *selfTest) oauthLogin() error {
	g := t.g
	// ---- the fake provider: codes carry the user, the token endpoint checks PKCE ----
	type who struct {
		email     string
		verified  bool
		challenge string
		redirect  string
	}
	var mu sync.Mutex
	codes, tokens := map[string]who{}, map[string]who{}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			r.ParseForm()
			mu.Lock()
			u, ok := codes[r.PostForm.Get("code")]
			delete(codes, r.PostForm.Get("code"))
			mu.Unlock()
			h := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
			sec := r.PostForm.Get("client_secret")
			if sec == "y" { // 401 without an error code
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if sec == "x" {
				w.WriteHeader(http.StatusUnauthorized)
				io.WriteString(w, `{"error":"invalid_client"}`)
				return
			}
			if !ok || base64.RawURLEncoding.EncodeToString(h[:]) != u.challenge || r.PostForm.Get("redirect_uri") != u.redirect || (sec != "TAJNA-GUGL" && sec != "TAJNA-HAB") {
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"error":"invalid_grant"}`)
				return
			}
			tok := randHex(8)
			mu.Lock()
			tokens[tok] = u
			mu.Unlock()
			writeJSON(w, map[string]string{"access_token": tok})
		default:
			mu.Lock()
			u, ok := tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
			mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			switch r.URL.Path {
			case "/userinfo":
				writeJSON(w, map[string]any{"sub": "g-" + u.email, "email": u.email, "email_verified": u.verified})
			case "/user":
				writeJSON(w, map[string]any{"id": 4242})
			case "/emails":
				writeJSON(w, []map[string]any{{"email": "sporedni@primer.rs", "primary": false, "verified": true}, {"email": u.email, "primary": true, "verified": u.verified}})
			}
		}
	}))
	defer fake.Close()
	origProv := map[string]oauthProvider{}
	for k, v := range oauthProviders {
		origProv[k] = v
	}
	oauthProviders["google"] = oauthProvider{Name: "google", Label: "Google", AuthURL: fake.URL + "/auth", TokenURL: fake.URL + "/token", UserURL: fake.URL + "/userinfo", Scope: "openid email"}
	oauthProviders["github"] = oauthProvider{Name: "github", Label: "GitHub", AuthURL: fake.URL + "/auth", TokenURL: fake.URL + "/token", UserURL: fake.URL + "/user", EmailsURL: fake.URL + "/emails", Scope: "user:email"}
	g.oauth.mu.Lock()
	origConf := g.oauth.c
	g.oauth.mu.Unlock()
	origPol := g.accounts.Policy()
	defer func() {
		for k, v := range origProv {
			oauthProviders[k] = v
		}
		g.oauth.mu.Lock()
		g.oauth.c = origConf
		g.oauth.mu.Unlock()
		g.accounts.SetPolicy(origPol)
		g.formLimit = newRateLimiter(10, 10*time.Minute)
		g.loginLimit = newRateLimiter(8, 10*time.Minute)
	}()
	p := origPol
	p.RequireUser, p.Trial = true, true
	p.IPLimits = map[string]int{"127.0.0.1": 1000}
	g.formLimit = newRateLimiter(1000, 10*time.Minute)
	g.loginLimit = newRateLimiter(1000, 10*time.Minute)
	if err := g.accounts.SetPolicy(p); err != nil {
		return err
	}

	// ---- the management: secrets are kept and never shown ----
	admin := func(body string) (int, string) {
		rec := httptest.NewRecorder()
		m := http.MethodGet
		var rd io.Reader
		if body != "" {
			m, rd = http.MethodPost, strings.NewReader(body)
		}
		g.adminOAuth(rec, httptest.NewRequest(m, "/_moba/admin/oauth", rd))
		return rec.Code, rec.Body.String()
	}
	if len(g.oauth.enabled()) != 0 {
		return errors.New("prijava preko servisa je uključena bez ključeva")
	}
	if code, _ := admin(`{"google_id":"gid","google_secret":"TAJNA-GUGL","github_id":"hid","github_secret":"TAJNA-HAB"}`); code != 200 {
		return fmt.Errorf("upravljanje: čuvanje ključeva %d", code)
	}
	admin(`{"google_id":"gid","github_id":"hid"}`) // empty secret fields keep the saved ones
	if code, body := admin(""); code != 200 || strings.Contains(body, "TAJNA") || !strings.Contains(body, `"google_secret":true`) || !strings.Contains(body, "/nalog/oauth/cb/github") {
		return fmt.Errorf("upravljanje pokazuje tajne ili ih ne čuva: %s", body)
	}
	if e := g.oauth.enabled(); len(e) != 2 || e[0] != "google" || e[1] != "github" {
		return fmt.Errorf("uključeni servisi: %v", e)
	}

	// ---- the browser: start, the provider, the callback ----
	cl := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(u, cookie string) (*http.Response, string, error) {
		req, _ := http.NewRequest(http.MethodGet, u, nil)
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		resp, err := cl.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b), nil
	}
	local := func(link string) string { // the gateway's address in the self-test
		u, _ := url.Parse(link)
		return t.gwURL + u.RequestURI()
	}
	cookieOf := func(resp *http.Response, name string) string {
		for _, c := range resp.Cookies() {
			if c.Name == name && c.MaxAge >= 0 {
				return c.Name + "=" + c.Value
			}
		}
		return ""
	}
	// signIn: from a start address to the answer of the callback (the user signs in as email)
	var lastState, lastCookie, lastPath string
	var lastWho who
	signIn := func(start, email string, verified bool, cookie func(string) string) (*http.Response, string, error) {
		resp, _, err := get(start, "")
		if err != nil {
			return nil, "", err
		}
		loc, _ := url.Parse(resp.Header.Get("Location"))
		if resp.StatusCode != http.StatusFound || !strings.HasPrefix(loc.String(), fake.URL+"/auth") {
			return nil, "", fmt.Errorf("početak prijave: %d %s", resp.StatusCode, loc)
		}
		q := loc.Query()
		if q.Get("code_challenge_method") != "S256" || q.Get("state") == "" || q.Get("client_id") == "" || !strings.Contains(q.Get("redirect_uri"), "/nalog/oauth/cb/") {
			return nil, "", fmt.Errorf("zahtev servisu: %s", loc.RawQuery)
		}
		code := randHex(8)
		mu.Lock()
		codes[code] = who{email, verified, q.Get("code_challenge"), q.Get("redirect_uri")}
		mu.Unlock()
		ck := cookieOf(resp, g.oauthCookieName())
		if cookie != nil {
			ck = cookie(ck)
		}
		cb, _ := url.Parse(q.Get("redirect_uri"))
		lastState, lastCookie, lastPath = q.Get("state"), ck, cb.Path
		lastWho = who{email, verified, q.Get("code_challenge"), q.Get("redirect_uri")}
		return get(t.gwURL+cb.Path+"?code="+code+"&state="+url.QueryEscape(q.Get("state")), ck)
	}
	mk := func(i int) (*Node, string, error) {
		n, err := newNode(nodeConfig{dataDir: filepath.Join(t.root, fmt.Sprintf("oauth-%d", i)), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
		if err != nil {
			return nil, "", err
		}
		dir := filepath.Join(t.root, fmt.Sprintf("oauth-sajt-%d", i))
		writeFiles(dir, map[string]string{"index.html": fmt.Sprintf("<title>o%d</title><p>sajt %d</p>", i, i)})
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
	panel := func(n *Node, body map[string]string) (int, map[string]any) {
		b, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		n.apiNalog(rec, httptest.NewRequest(http.MethodPost, "/api/nalog", bytes.NewReader(b)))
		var m map[string]any
		json.Unmarshal(rec.Body.Bytes(), &m)
		if m == nil {
			m = map[string]any{"err": strings.TrimSpace(rec.Body.String())}
		}
		return rec.Code, m
	}
	link := func(n *Node, prov, purpose string) (string, error) {
		code, m := panel(n, map[string]string{"action": "oauth", "email": prov, "password": purpose})
		l, _ := m["link"].(string)
		if code != 200 || l == "" {
			return "", fmt.Errorf("Moba ne dobija link za %s: %d %v", prov, code, m)
		}
		return l, nil
	}

	a, adir, err := mk(1)
	if err != nil {
		return err
	}
	if st, _ := a.nalogCall("status", "", ""); len(st.Providers) != 2 {
		return fmt.Errorf("Moba ne vidi Google i GitHub: %+v", st)
	}
	// a link from Moba, finished in another browser (no state cookie): nothing happens
	l, err := link(a, "google", "link")
	if err != nil {
		return err
	}
	resp, body, err := signIn(local(l), "gugl.korisnik@gmail.com", true, func(string) string { return "" })
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusSeeOther || g.users.Status(a.id.SiteID()).Email != "" || !strings.Contains(body, "nije počela u ovom pregledaču") {
		return fmt.Errorf("odgovor servisa bez kolačića iz pregledača: %d", resp.StatusCode)
	}
	// the one-time link works once
	if resp, _, _ := get(local(l), ""); resp == nil || resp.StatusCode != http.StatusBadRequest {
		return errors.New("jednokratni link iz Mobe radi dva puta")
	}
	// an e-mail Google did not verify is refused
	l, _ = link(a, "google", "link")
	if resp, _, err = signIn(local(l), "gugl.korisnik@gmail.com", false, nil); err != nil || resp.StatusCode == http.StatusSeeOther || g.users.Status(a.id.SiteID()).Email != "" {
		return fmt.Errorf("nepotvrđen mejl sa Google-a: %v", err)
	}
	// the right way: linked, confirmed, signed in, publishes
	l, _ = link(a, "google", "link")
	resp, _, err = signIn(local(l), "gugl.korisnik@gmail.com", true, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusSeeOther || !strings.HasSuffix(resp.Header.Get("Location"), "p=povezan") {
		return fmt.Errorf("povezivanje preko Google-a: %d", resp.StatusCode)
	}
	sess := cookieOf(resp, g.userCookieName())
	if st := g.users.Status(a.id.SiteID()); st.Email != "gugl.korisnik@gmail.com" || !st.Confirmed || st.Password || len(st.Via) != 1 {
		return fmt.Errorf("nalog posle Google-a: %+v", st)
	}
	if _, body, _ := get(t.gwURL+"/nalog/?p=povezan", sess); !strings.Contains(body, "Sajt je povezan sa nalogom") || !strings.Contains(body, "Nalog nema lozinku") {
		return errors.New("stranica naloga posle povezivanja")
	}
	if err := publish(a, adir); err != nil {
		return fmt.Errorf("objava posle Google-a: %v", err)
	}
	// a password cannot be used to link to an account opened without one
	origMail := sendUserMail
	sendUserMail = func(MailSettings, string, string, string) error { return nil }
	g.notify.mu.Lock()
	origN := g.notify.c
	g.notify.c = NotifyConf{Enabled: true, Host: "smtp.test", Port: 587, User: "kapija@moba.test", To: "operater@moba.test"}
	g.notify.mu.Unlock()
	defer func() {
		sendUserMail = origMail
		g.notify.mu.Lock()
		g.notify.c = origN
		g.notify.mu.Unlock()
	}()
	if code, m := panel(a, map[string]string{"action": "link", "email": "gugl.korisnik@gmail.com", "password": "neka-lozinka-12"}); code == 200 || !strings.Contains(fmt.Sprint(m), "bez lozinke") {
		return fmt.Errorf("lozinka za nalog bez lozinke: %d %v", code, m)
	}
	// GitHub: the primary e-mail must be verified
	b, bdir, err := mk(2)
	if err != nil {
		return err
	}
	l, _ = link(b, "github", "link")
	if resp, body, err = signIn(local(l), "hab@primer.rs", false, nil); err != nil || resp.StatusCode == http.StatusSeeOther || !strings.Contains(body, "potvrđen glavni mejl") {
		return fmt.Errorf("GitHub bez potvrđenog glavnog mejla: %v", err)
	}
	l, _ = link(b, "github", "link")
	if resp, _, err = signIn(local(l), "hab@primer.rs", true, nil); err != nil || resp.StatusCode != http.StatusSeeOther {
		return fmt.Errorf("povezivanje preko GitHub-a: %v", err)
	}
	if st := g.users.Status(b.id.SiteID()); st.Email != "hab@primer.rs" || !st.Confirmed || len(st.Via) != 1 || st.Via[0] != "github" {
		return fmt.Errorf("nalog posle GitHub-a: %+v", st)
	}
	if err := publish(b, bdir); err != nil {
		return fmt.Errorf("objava posle GitHub-a: %v", err)
	}
	// the same state again (even with a fresh code): refused
	mu.Lock()
	codes["ponovo"] = lastWho
	mu.Unlock()
	if resp, _, err := get(t.gwURL+lastPath+"?code=ponovo&state="+url.QueryEscape(lastState), lastCookie); err != nil || resp.StatusCode == http.StatusSeeOther {
		return errors.New("isto stanje prijave radi dva puta")
	}
	// the same Gmail without dots: the same e-mail for the trial
	c, cdir, err := mk(3)
	if err != nil {
		return err
	}
	l, _ = link(c, "google", "link")
	if resp, _, err = signIn(local(l), "guglkorisnik@gmail.com", true, nil); err != nil || resp.StatusCode != http.StatusSeeOther {
		return fmt.Errorf("povezivanje drugog sajta: %v", err)
	}
	if err := publish(c, cdir); err == nil || !strings.Contains(err.Error(), "već postoji probni sajt") {
		return fmt.Errorf("Gmail bez tačaka dobija nov probni period: %v", err)
	}
	if trialEmail("Ime.Prezime+skola@googlemail.com") != "imeprezime@gmail.com" || trialEmail("ime.prezime+x@primer.rs") != "ime.prezime+x@primer.rs" {
		return errors.New("osnovni oblik Gmail adrese")
	}

	// ---- sign-in on the website ----
	if _, body, _ := get(t.gwURL+"/nalog/", ""); !strings.Contains(body, `href="/nalog/oauth/google"`) || !strings.Contains(body, "Prijavi se preko GitHub-a") {
		return errors.New("stranica za prijavu nema dugmad za Google i GitHub")
	}
	if _, body, _ := get(t.gwURL+"/nalog/oauth/dostupno", ""); strings.TrimSpace(body) != `["google","github"]` {
		return fmt.Errorf("spisak servisa za zaglavlje sajta: %s", body)
	}
	resp, _, err = signIn(t.gwURL+"/nalog/oauth/github", "hab@primer.rs", true, nil)
	if err != nil || resp.StatusCode != http.StatusSeeOther || cookieOf(resp, g.userCookieName()) == "" {
		return fmt.Errorf("prijava na sajtu preko GitHub-a: %v", err)
	}
	if resp, body, err = signIn(t.gwURL+"/nalog/oauth/google", "niko@gmail.com", true, nil); err != nil || cookieOf(resp, g.userCookieName()) != "" || !strings.Contains(body, "Za ovaj mejl još nema naloga") || !strings.Contains(body, `href="/pristup.html"`) || !strings.Contains(body, "Nastavi preko Google-a") {
		return fmt.Errorf("prijava mejlom bez naloga: %v", err)
	}
	if g.users.Status(a.id.SiteID()).Email == "" || func() bool {
		g.users.mu.Lock()
		defer g.users.mu.Unlock()
		return g.users.Accounts["niko@gmail.com"] != nil
	}() {
		return errors.New("prijava bez naloga je napravila nalog")
	}
	// a wrong secret: a clear message for the visitor, the cause in the management
	g.oauth.mu.Lock()
	g.oauth.c.GitHubSecret = "x"
	g.oauth.mu.Unlock()
	resp, body, err = signIn(t.gwURL+"/nalog/oauth/github", "hab@primer.rs", true, nil)
	if err != nil || cookieOf(resp, g.userCookieName()) != "" || !strings.Contains(body, "zbog podešavanja na kapiji") {
		return fmt.Errorf("pogrešna tajna: poruka posetiocu: %v %.300s", err, body)
	}
	if _, ab := admin(""); !strings.Contains(ab, "invalid_client") || !strings.Contains(ab, "napravi novu") {
		return fmt.Errorf("pogrešna tajna: upravljanje ne pokazuje uzrok: %s", ab)
	}
	g.oauth.mu.Lock()
	g.oauth.c.GitHubSecret = "y"
	g.oauth.mu.Unlock()
	if _, body, err = signIn(t.gwURL+"/nalog/oauth/github", "hab@primer.rs", true, nil); err != nil || !strings.Contains(body, "zbog podešavanja na kapiji") {
		return fmt.Errorf("odbijen ključ bez koda greške: %v", err)
	}
	admin(`{"google_id":"gid","github_id":"hid","github_secret":"TAJNA-HAB"}`)
	if _, ab := admin(""); strings.Contains(ab, "invalid_client") {
		return errors.New("posle novih ključeva stara greška je ostala u upravljanju")
	}

	// ---- the management: every account, also without a published site (0.13.25) ----
	if _, err := g.users.LinkVerified("sajt-bez-objave-0000000000000000", "jos.nije@primer.rs", "google", "jn"); err != nil {
		return err
	}
	defer g.users.Unlink("sajt-bez-objave-0000000000000000")
	rec := httptest.NewRecorder()
	g.adminUsers(rec, httptest.NewRequest(http.MethodGet, "/_moba/admin/nalozi", nil))
	var ul struct {
		Accounts []struct {
			Email    string `json:"email"`
			Last     int64  `json:"last"`
			Password bool   `json:"password"`
			SiteRows []struct {
				Site, State string
			} `json:"site_rows"`
		} `json:"accounts"`
	}
	json.Unmarshal(rec.Body.Bytes(), &ul)
	seen := map[string]bool{}
	for _, x := range ul.Accounts {
		seen[x.Email] = true
		switch x.Email {
		case "jos.nije@primer.rs":
			if len(x.SiteRows) != 1 || x.SiteRows[0].State != "" {
				return fmt.Errorf("upravljanje: nalog bez objavljenog sajta: %+v", x)
			}
		case "hab@primer.rs":
			if x.Last == 0 || x.Password || len(x.SiteRows) != 1 || x.SiteRows[0].State != "ok" {
				return fmt.Errorf("upravljanje: nalog sa objavljenim sajtom: %+v", x)
			}
		}
	}
	if !seen["jos.nije@primer.rs"] || !seen["hab@primer.rs"] || !seen["gugl.korisnik@gmail.com"] {
		return fmt.Errorf("upravljanje ne vidi sve naloge: %v", seen)
	}
	if strings.Contains(rec.Body.String(), "salt") || strings.Contains(rec.Body.String(), "hash") {
		return errors.New("upravljanje dobija lozinke naloga")
	}

	// ---- deleting an account without a password ----
	if code, m := panel(a, map[string]string{"action": "delete", "password": ""}); code == 200 || g.users.Status(a.id.SiteID()).Email == "" {
		return fmt.Errorf("brisanje naloga bez lozinke i bez potvrde: %d %v", code, m)
	}
	l, _ = link(a, "google", "delete")
	if resp, _, err = signIn(local(l), "neko.drugi@gmail.com", true, nil); err != nil || resp.StatusCode != http.StatusForbidden || g.oauth.hasReauth(a.id.SiteID()) {
		return fmt.Errorf("potvrda brisanja tuđim nalogom: %v", err)
	}
	l, _ = link(a, "google", "delete")
	if resp, _, err = signIn(local(l), "gugl.korisnik@gmail.com", true, nil); err != nil || resp.StatusCode != http.StatusOK {
		return fmt.Errorf("potvrda brisanja: %v", err)
	}
	if st, _ := a.nalogCall("status", "", ""); !st.Reauth {
		return errors.New("Moba ne vidi da je brisanje potvrđeno")
	}
	if code, m := panel(a, map[string]string{"action": "delete", "password": ""}); code != 200 {
		return fmt.Errorf("brisanje posle potvrde: %d %v", code, m)
	}
	if g.users.Status(a.id.SiteID()).Email != "" || g.store.Get(a.id.SiteID()) != nil || g.oauth.hasReauth(a.id.SiteID()) {
		return errors.New("posle brisanja nalog ili sajtovi su ostali")
	}
	b.nalogCallErr("unlink")
	c.nalogCallErr("unlink")
	return nil
}
