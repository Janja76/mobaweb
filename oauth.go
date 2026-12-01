package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Sign-in with Google or GitHub (0.13.19), as an option beside e-mail and
// password. The gateway is an OAuth client (authorization code flow with PKCE
// and a state bound to the browser by a cookie); it asks only for the e-mail.
// It accepts only an e-mail the provider has verified, so no confirmation mail
// is needed. The account is still keyed by the e-mail: the same address with a
// password and through Google is one account.
//
// Three uses, all ending on the callback /nalog/oauth/cb/<provider>:
//   - link: Moba asks (signed with the site key) for a one-time link, the owner
//     opens it in the browser, and the site is linked to the verified e-mail;
//   - delete: an account without a password confirms the deletion this way
//     (the panel then deletes within oauthReauthTTL);
//   - login: the button on the sign-in page of mobaweb.net/nalog/.
//
// The client IDs and secrets are entered in the management (oauth.json in the
// gateway's folder, 0600, kept out of backups like notify.json).

const (
	oauthLinkTTL   = 10 * time.Minute
	oauthStateTTL  = 15 * time.Minute
	oauthReauthTTL = 10 * time.Minute
)

type OAuthConf struct {
	GoogleID     string `json:"google_id,omitempty"`
	GoogleSecret string `json:"google_secret,omitempty"`
	GitHubID     string `json:"github_id,omitempty"`
	GitHubSecret string `json:"github_secret,omitempty"`
}

type oauthProvider struct {
	Name, Label        string // "google", "Google"
	AuthURL, TokenURL  string
	UserURL, EmailsURL string // EmailsURL: GitHub only
	Scope              string
}

// oauthProviders: the real endpoints (the self-test points them at a fake).
var oauthProviders = map[string]oauthProvider{
	"google": {Name: "google", Label: "Google", AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token", UserURL: "https://openidconnect.googleapis.com/v1/userinfo", Scope: "openid email"},
	"github": {Name: "github", Label: "GitHub", AuthURL: "https://github.com/login/oauth/authorize", TokenURL: "https://github.com/login/oauth/access_token", UserURL: "https://api.github.com/user", EmailsURL: "https://api.github.com/user/emails", Scope: "user:email"},
}

// oauthOrder: how the buttons are listed.
var oauthOrder = []string{"google", "github"}

type oauthFlow struct {
	Provider, Site, Purpose string
	Verifier                string
	Exp                     int64
}

type oauthStore struct {
	mu      sync.Mutex
	path    string
	c       OAuthConf
	links   map[string]oauthFlow // hash of the one-time link from Moba →
	states  map[string]oauthFlow // state →
	reauth  map[string]int64     // site → until when the deletion is confirmed
	client  *http.Client
	lastErr map[string]string // provider → the last error, for the management
}

func openOAuth(dataDir string) *oauthStore {
	o := &oauthStore{path: filepath.Join(dataDir, "oauth.json"), links: map[string]oauthFlow{}, states: map[string]oauthFlow{}, reauth: map[string]int64{}, lastErr: map[string]string{}, client: &http.Client{Timeout: 15 * time.Second}}
	if b, err := os.ReadFile(o.path); err == nil {
		json.Unmarshal(b, &o.c)
	}
	return o
}

func (o *oauthStore) noteErr(p, msg string) {
	o.mu.Lock()
	if msg == "" {
		delete(o.lastErr, p)
	} else {
		o.lastErr[p] = time.Now().Format("02.01.2006 15:04") + ": " + msg
	}
	o.mu.Unlock()
}

func (o *oauthStore) get() OAuthConf {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.c
}

func (c OAuthConf) creds(p string) (id, secret string) {
	switch p {
	case "google":
		return c.GoogleID, c.GoogleSecret
	case "github":
		return c.GitHubID, c.GitHubSecret
	}
	return "", ""
}

// enabled: the providers with an ID and a secret, in button order.
func (o *oauthStore) enabled() []string {
	c := o.get()
	var out []string
	for _, p := range oauthOrder {
		if id, sec := c.creds(p); id != "" && sec != "" {
			out = append(out, p)
		}
	}
	return out
}

func (o *oauthStore) isEnabled(p string) bool {
	for _, x := range o.enabled() {
		if x == p {
			return true
		}
	}
	return false
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (o *oauthStore) pruneLocked(now int64) {
	for k, f := range o.links {
		if f.Exp < now {
			delete(o.links, k)
		}
	}
	for k, f := range o.states {
		if f.Exp < now {
			delete(o.states, k)
		}
	}
	for k, e := range o.reauth {
		if e < now {
			delete(o.reauth, k)
		}
	}
}

// newLink: a one-time link for Moba's owner (purpose "link" or "delete").
func (o *oauthStore) newLink(provider, site, purpose string) string {
	tok, h := newToken()
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now().Unix()
	o.pruneLocked(now)
	o.links[h] = oauthFlow{Provider: provider, Site: site, Purpose: purpose, Exp: now + int64(oauthLinkTTL/time.Second)}
	return tok
}

func (o *oauthStore) takeLink(tok string) (oauthFlow, bool) {
	h := userTokenHash(tok)
	o.mu.Lock()
	defer o.mu.Unlock()
	f, ok := o.links[h]
	delete(o.links, h)
	return f, ok && f.Exp >= time.Now().Unix()
}

func (o *oauthStore) newState(f oauthFlow) string {
	st := randHex(24)
	f.Verifier = randHex(32)
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now().Unix()
	o.pruneLocked(now)
	f.Exp = now + int64(oauthStateTTL/time.Second)
	o.states[st] = f
	return st
}

func (o *oauthStore) takeState(st string) (oauthFlow, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	f, ok := o.states[st]
	delete(o.states, st)
	return f, ok && st != "" && f.Exp >= time.Now().Unix()
}

func (o *oauthStore) grantReauth(site string) {
	o.mu.Lock()
	o.reauth[site] = time.Now().Add(oauthReauthTTL).Unix()
	o.mu.Unlock()
}

func (o *oauthStore) hasReauth(site string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.reauth[site] >= time.Now().Unix()
}

// takeReauth: the confirmed deletion is used once.
func (o *oauthStore) takeReauth(site string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	ok := o.reauth[site] >= time.Now().Unix()
	delete(o.reauth, site)
	return ok
}

func pkceChallenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

func (g *Gateway) oauthRedirect(p string) string { return g.getBase() + "/nalog/oauth/cb/" + p }

func (g *Gateway) oauthCookieName() string {
	if strings.HasPrefix(g.getBase(), "https://") {
		return "__Host-moba_oauth"
	}
	return "moba_oauth"
}

// oauthStart: the browser goes to the provider; the state is bound to this browser.
func (g *Gateway) oauthStart(w http.ResponseWriter, r *http.Request, f oauthFlow) {
	pr, ok := oauthProviders[f.Provider]
	id, _ := g.oauth.get().creds(f.Provider)
	if !ok || !g.oauth.isEnabled(f.Provider) {
		g.userPage(w, http.StatusNotFound, "Prijava", "", `<div class="box narrow"><p class="msg err">Ova prijava trenutno nije uključena na kapiji.</p><p><a href="/nalog/">Nazad na prijavu</a></p></div>`)
		return
	}
	st := g.oauth.newState(f)
	g.oauth.mu.Lock()
	ver := g.oauth.states[st].Verifier
	g.oauth.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: g.oauthCookieName(), Value: st, Path: "/", MaxAge: int(oauthStateTTL / time.Second), // #nosec G124 -- Secure je uključen kad kapija radi preko https; HttpOnly i SameSite su postavljeni
		HttpOnly: true, Secure: strings.HasPrefix(g.getBase(), "https://"), SameSite: http.SameSiteLaxMode})
	q := url.Values{"client_id": {id}, "redirect_uri": {g.oauthRedirect(f.Provider)}, "response_type": {"code"}, "scope": {pr.Scope}, "state": {st},
		"code_challenge": {pkceChallenge(ver)}, "code_challenge_method": {"S256"}}
	if f.Provider == "google" {
		q.Set("prompt", "select_account")
	}
	if f.Purpose == "gsc" { // 0.27.0: the owner's Search Console, also when he is not there (refresh token)
		q.Set("scope", "openid email "+gscScope)
		q.Set("access_type", "offline")
		q.Set("prompt", "consent select_account")
		q.Set("include_granted_scopes", "true")
	}
	if f.Provider == "github" {
		q.Set("allow_signup", "true")
	}
	http.Redirect(w, r, pr.AuthURL+"?"+q.Encode(), http.StatusFound) // #nosec G710 -- odredište je fiksna adresa servisa za prijavu
}

// oauthEmail: the code for an access token, then the verified e-mail and the user's ID there.
func (g *Gateway) oauthEmail(p, code, verifier string) (email, sub string, err error) {
	pr := oauthProviders[p]
	id, sec := g.oauth.get().creds(p)
	form := url.Values{"code": {code}, "client_id": {id}, "client_secret": {sec}, "redirect_uri": {g.oauthRedirect(p)}, "grant_type": {"authorization_code"}, "code_verifier": {verifier}}
	req, _ := http.NewRequest(http.MethodPost, pr.TokenURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var tok struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := g.oauthJSON(req, &tok); err != nil || tok.AccessToken == "" {
		if err == nil {
			err = fmt.Errorf("%s nije dao pristup (%s)", pr.Label, tok.Error)
		}
		return "", "", err
	}
	get := func(u string, v any) error {
		req, _ := http.NewRequest(http.MethodGet, u, nil)
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		req.Header.Set("Accept", "application/json")
		return g.oauthJSON(req, v)
	}
	if p == "google" {
		var u struct {
			Sub           string `json:"sub"`
			Email         string `json:"email"`
			EmailVerified bool   `json:"email_verified"`
		}
		if err := get(pr.UserURL, &u); err != nil {
			return "", "", err
		}
		if !u.EmailVerified || u.Email == "" {
			return "", "", errors.New("Google nije potvrdio mejl ovog naloga")
		}
		return u.Email, u.Sub, nil
	}
	var u struct {
		ID int64 `json:"id"`
	}
	if err := get(pr.UserURL, &u); err != nil {
		return "", "", err
	}
	var ems []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := get(pr.EmailsURL, &ems); err != nil {
		return "", "", err
	}
	for _, e := range ems {
		if e.Primary && e.Verified && e.Email != "" {
			return e.Email, fmt.Sprint(u.ID), nil
		}
	}
	return "", "", errors.New("GitHub nalog nema potvrđen glavni mejl; potvrdi ga na GitHub-u ili otvori nalog mejlom i lozinkom")
}

// errOAuthSetup: the provider does not accept the gateway's client ID or secret
// (or the address for coming back); this is for the operator, not the visitor.
type errOAuthSetup struct{ code string }

func (e errOAuthSetup) Error() string { return "podešavanje prijave na kapiji: " + e.code }

func (g *Gateway) oauthJSON(req *http.Request, v any) error {
	req.Header.Set("User-Agent", "Moba-kapija")
	resp, err := g.oauth.client.Do(req)
	if err != nil {
		return errors.New("servis za prijavu trenutno nije dostupan; pokušaj ponovo za koji minut")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		json.Unmarshal(raw, &e)
		log.Printf("prijava preko servisa: %s %d %s", req.URL.Host, resp.StatusCode, e.Error)
		switch e.Error {
		case "invalid_client", "unauthorized_client", "redirect_uri_mismatch", "incorrect_client_credentials":
			return errOAuthSetup{e.Error}
		}
		if resp.StatusCode == http.StatusUnauthorized && req.Method == http.MethodPost {
			return errOAuthSetup{"invalid_client"}
		}
		return fmt.Errorf("servis za prijavu je odbio zahtev (%d); pokušaj ponovo", resp.StatusCode)
	}
	// GitHub answers 200 with {"error":...} from the token endpoint
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &e) == nil && e.Error != "" {
		log.Printf("prijava preko servisa: %s %s", req.URL.Host, e.Error)
		switch e.Error {
		case "incorrect_client_credentials", "redirect_uri_mismatch", "invalid_client":
			return errOAuthSetup{e.Error}
		}
		return fmt.Errorf("servis za prijavu je odbio zahtev (%s); pokušaj ponovo", e.Error)
	}
	return json.Unmarshal(raw, v)
}

func (g *Gateway) oauthPage(w http.ResponseWriter, status int, title, msg, cls string) {
	g.userPage(w, status, title, "", `<div class="box narrow"><p class="msg `+cls+`">`+esc(msg)+`</p><p><a href="/nalog/">Na nalog</a></p></div>`)
}

func (g *Gateway) setUserSession(w http.ResponseWriter, tok string) {
	http.SetCookie(w, &http.Cookie{Name: g.userCookieName(), Value: tok, Path: "/", MaxAge: int(userSessionTTL / time.Second), // #nosec G124 -- Secure je uključen kad kapija radi preko https; HttpOnly i SameSite su postavljeni
		HttpOnly: true, Secure: strings.HasPrefix(g.getBase(), "https://"), SameSite: http.SameSiteLaxMode})
	g.hintCookie(w, true)
}

// handleOAuth: /nalog/oauth/start, /nalog/oauth/<provider> (sign in), /nalog/oauth/cb/<provider>.
func (g *Gateway) handleOAuth(w http.ResponseWriter, r *http.Request, p string) {
	rest := strings.TrimPrefix(p, "/nalog/oauth/")
	ip := g.clientIP(r)
	switch {
	case rest == "start":
		f, ok := g.oauth.takeLink(r.URL.Query().Get("t"))
		if !ok {
			g.oauthPage(w, http.StatusBadRequest, "Prijava", "Link nije ispravan ili je istekao. Klikni dugme ponovo u Mobi.", "err")
			return
		}
		g.oauthStart(w, r, f)
	case oauthProviders[rest].Name != "":
		if !g.loginLimit.Allow("nalog-ip:" + ip) {
			g.oauthPage(w, http.StatusTooManyRequests, "Prijava", "Previše pokušaja. Sačekaj desetak minuta.", "err")
			return
		}
		g.oauthStart(w, r, oauthFlow{Provider: rest, Purpose: "login"})
	case strings.HasPrefix(rest, "cb/"):
		g.oauthCallback(w, r, strings.TrimPrefix(rest, "cb/"))
	default:
		http.NotFound(w, r)
	}
}

func (g *Gateway) oauthCallback(w http.ResponseWriter, r *http.Request, prov string) {
	q := r.URL.Query()
	st := q.Get("state")
	c, err := r.Cookie(g.oauthCookieName())
	http.SetCookie(w, &http.Cookie{Name: g.oauthCookieName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: strings.HasPrefix(g.getBase(), "https://"), SameSite: http.SameSiteLaxMode}) // #nosec G124 -- brisanje kolačića
	if err != nil || c.Value != st {
		// the answer belongs to a sign-in started in another browser (or by somebody else)
		g.oauthPage(w, http.StatusBadRequest, "Prijava", "Prijava nije počela u ovom pregledaču. Pokušaj ponovo.", "err")
		return
	}
	f, ok := g.oauth.takeState(st)
	if !ok || f.Provider != prov {
		g.oauthPage(w, http.StatusBadRequest, "Prijava", "Prijava je istekla. Pokušaj ponovo.", "err")
		return
	}
	label := oauthProviders[prov].Label
	if q.Get("error") != "" || q.Get("code") == "" {
		g.oauthPage(w, http.StatusOK, "Prijava", "Prijava preko "+label+"-a je otkazana.", "err")
		return
	}
	if f.Purpose == "gsc" && prov == "google" {
		if g.blocked(f.Site) {
			http.Error(w, "zabranjeno", http.StatusForbidden)
			return
		}
		g.gscOwnerCallback(w, r, f, q.Get("code"))
		return
	}
	email, sub, err := g.oauthEmail(prov, q.Get("code"), f.Verifier)
	var setup errOAuthSetup
	if errors.As(err, &setup) {
		hint := "proveri Client ID i tajnu u upravljanju (najčešće je tajna pogrešno kopirana; napravi novu i upiši je)"
		if setup.code == "redirect_uri_mismatch" {
			hint = "adresa za povratak kod servisa nije " + g.oauthRedirect(prov)
		}
		g.oauth.noteErr(prov, label+" ne prihvata podešavanje ("+setup.code+"): "+hint)
		g.oauthPage(w, http.StatusBadGateway, "Prijava", "Prijava preko "+label+"-a trenutno ne radi zbog podešavanja na kapiji; operater je obavešten u upravljanju. Do tada se prijavi mejlom i lozinkom.", "err")
		return
	}
	if err != nil {
		g.oauthPage(w, http.StatusBadGateway, "Prijava", err.Error(), "err")
		return
	}
	g.oauth.noteErr(prov, "")
	switch f.Purpose {
	case "link":
		if g.blocked(f.Site) {
			http.Error(w, "zabranjeno", http.StatusForbidden)
			return
		}
		tok, err := g.users.LinkVerified(f.Site, email, prov, sub)
		if err != nil {
			g.oauthPage(w, http.StatusBadRequest, "Nalog", err.Error(), "err")
			return
		}
		log.Printf("nalog: sajt je povezan preko %s", label)
		g.setUserSession(w, tok)
		http.Redirect(w, r, "/nalog/?p=povezan", http.StatusSeeOther)
	case "delete":
		ne, _ := normEmail(email)
		if cur := g.users.Status(f.Site).Email; cur == "" || cur != ne {
			g.oauthPage(w, http.StatusForbidden, "Brisanje naloga", "Ovaj "+label+" nalog nije nalog ovog sajta. Prijavi se onim kojim si otvorio nalog.", "err")
			return
		}
		g.oauth.grantReauth(f.Site)
		g.userPage(w, http.StatusOK, "Brisanje naloga", "", `<div class="box narrow"><h2>Potvrđeno</h2><p>Vrati se u Mobu i klikni „Obriši nalog zauvek“ u narednih 10 minuta. Dok to ne uradiš, ništa nije obrisano.</p></div>`)
	default: // login
		tok, err := g.users.LoginVerified(email, prov, sub)
		if errors.Is(err, errUserNoMail) {
			g.userPage(w, http.StatusOK, "Za ovaj mejl još nema naloga", "", g.noAccountHTML(email, prov))
			return
		}
		if err != nil {
			g.oauthPage(w, http.StatusOK, "Prijava", err.Error(), "err")
			return
		}
		g.setUserSession(w, tok)
		http.Redirect(w, r, "/nalog/", http.StatusSeeOther)
	}
}

// noAccountHTML: someone came to sign in through a provider without an
// account. Nothing is saved; the page tells how to start, with Moba.
func (g *Gateway) noAccountHTML(email, prov string) string {
	label := oauthProviders[prov].Label
	return `<div class="box narrow"><h2>Za ovaj mejl još nema naloga</h2>
<p>` + esc(label) + ` je potvrdio mejl <b>` + esc(email) + `</b>, ali na mobaweb.net za njega nema naloga, i ništa nije sačuvano. Nalog se otvara u aplikaciji Moba, jer je uvek vezan za sajt na tvom računaru.</p>
<ol class="steps"><li>Preuzmi Mobu za svoj računar (Windows, macOS ili Linux).</li><li>Pokreni je; panel se otvara u pregledaču.</li><li>Na početnoj klikni „Nastavi preko ` + esc(label) + `-a“. Lozinka i mejl za potvrdu ne trebaju.</li></ol>
<p><a class="btn" href="/pristup.html">Preuzmi Mobu</a></p>
<p><a href="/nalog/">Nazad na prijavu</a></p></div>`
}

// oauthButtons: for the sign-in page.
func (g *Gateway) oauthButtons() string {
	var b strings.Builder
	for _, p := range g.oauth.enabled() {
		fmt.Fprintf(&b, `<p><a class="oa" href="/nalog/oauth/%s">Prijavi se preko %s-a</a></p>`, p, oauthProviders[p].Label)
	}
	if b.Len() == 0 {
		return ""
	}
	return b.String() + `<p class="or">ili mejlom i lozinkom</p>`
}

// ---------- management ----------

func (g *Gateway) adminOAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		c := g.oauth.get()
		g.oauth.mu.Lock()
		le := map[string]string{}
		for k, v := range g.oauth.lastErr {
			le[k] = v
		}
		g.oauth.mu.Unlock()
		writeJSON(w, map[string]any{"errors": le, "google_id": c.GoogleID, "github_id": c.GitHubID, "google_secret": c.GoogleSecret != "", "github_secret": c.GitHubSecret != "",
			"google_redirect": g.oauthRedirect("google"), "github_redirect": g.oauthRedirect("github"), "enabled": g.oauth.enabled()})
		return
	}
	var c OAuthConf
	var clear struct {
		Google bool `json:"clear_google"`
		GitHub bool `json:"clear_github"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil || json.Unmarshal(raw, &c) != nil || json.Unmarshal(raw, &clear) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	c.GoogleID, c.GitHubID = strings.TrimSpace(c.GoogleID), strings.TrimSpace(c.GitHubID)
	c.GoogleSecret, c.GitHubSecret = strings.TrimSpace(c.GoogleSecret), strings.TrimSpace(c.GitHubSecret)
	g.oauth.mu.Lock()
	old := g.oauth.c
	if c.GoogleSecret == "" { // empty field = keep the saved secret
		c.GoogleSecret = old.GoogleSecret
	}
	if c.GitHubSecret == "" {
		c.GitHubSecret = old.GitHubSecret
	}
	if clear.Google {
		c.GoogleID, c.GoogleSecret = "", ""
	}
	if clear.GitHub {
		c.GitHubID, c.GitHubSecret = "", ""
	}
	g.oauth.c = c
	g.oauth.lastErr = map[string]string{} // new keys: the old errors no longer apply
	err = writeJSONFile(g.oauth.path, c)
	g.oauth.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	g.sec.audit(g.clientIP(r), "prijava preko Google-a i GitHub-a: podešavanje", strings.Join(g.oauth.enabled(), ", "))
	writeJSON(w, map[string]any{"ok": true, "enabled": g.oauth.enabled()})
}
