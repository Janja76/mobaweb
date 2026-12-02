package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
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

// searchConsole (0.27.0): the gateway's service account (key in the management,
// never shown or backed up), the daily fetch split by site, the sitemaps, the
// report for the owner; and the owner's own Google account for an own domain
// (consent with a refresh token, the property of the domain, unlink revokes).
func (t *selfTest) searchConsole() error {
	g := t.g
	site := t.site()
	name := g.names.NameOf(site)
	if name == "" {
		return errors.New("probni sajt nema ime")
	}
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	der, _ := x509.MarshalPKCS8PrivateKey(rk)
	keyJSON, _ := json.Marshal(map[string]string{"type": "service_account", "client_email": "moba@projekat.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": "https://oauth2.googleapis.com/token"})
	// ---- the fake Google ----
	var mu sync.Mutex
	queries, sitemaps, revoked := 0, map[string]bool{}, ""
	challenge := ""
	prop := "sc-domain:" + g.domain
	page := "https://" + name + "." + g.domain
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		who := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch {
		case r.URL.Path == "/token":
			switch r.PostForm.Get("grant_type") {
			case "urn:ietf:params:oauth:grant-type:jwt-bearer":
				parts := strings.Split(r.PostForm.Get("assertion"), ".")
				if len(parts) != 3 {
					w.WriteHeader(400)
					return
				}
				sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
				h := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
				var cl map[string]any
				cb, _ := base64.RawURLEncoding.DecodeString(parts[1])
				json.Unmarshal(cb, &cl)
				if rsa.VerifyPKCS1v15(&rk.PublicKey, crypto.SHA256, h[:], sig) != nil || cl["scope"] != gscScope || cl["iss"] != "moba@projekat.iam.gserviceaccount.com" {
					w.WriteHeader(401)
					io.WriteString(w, `{"error":"invalid_grant"}`)
					return
				}
				writeJSON(w, map[string]any{"access_token": "SA", "expires_in": 3600})
			case "refresh_token":
				if r.PostForm.Get("refresh_token") != "RT-1" || r.PostForm.Get("client_secret") != "TAJNA-GUGL" {
					w.WriteHeader(400)
					io.WriteString(w, `{"error":"invalid_grant"}`)
					return
				}
				writeJSON(w, map[string]any{"access_token": "OW"})
			case "authorization_code":
				h := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
				mu.Lock()
				ok := r.PostForm.Get("code") == "C1" && base64.RawURLEncoding.EncodeToString(h[:]) == challenge
				mu.Unlock()
				if !ok {
					w.WriteHeader(400)
					io.WriteString(w, `{"error":"invalid_grant"}`)
					return
				}
				writeJSON(w, map[string]any{"access_token": "OW", "refresh_token": "RT-1", "scope": "openid email " + gscScope})
			}
		case r.URL.Path == "/revoke":
			mu.Lock()
			revoked = r.PostForm.Get("token")
			mu.Unlock()
		case r.URL.Path == "/userinfo" && who == "OW":
			writeJSON(w, map[string]any{"email": "vlasnik@primer.rs", "email_verified": true, "sub": "1"})
		case r.URL.Path == "/wm/sites" && who == "SA":
			writeJSON(w, map[string]any{"siteEntry": []map[string]string{{"siteUrl": prop, "permissionLevel": "siteFullUser"}}})
		case r.URL.Path == "/wm/sites" && who == "OW":
			writeJSON(w, map[string]any{"siteEntry": []map[string]string{{"siteUrl": "https://drugi.rs/", "permissionLevel": "siteOwner"}, {"siteUrl": "sc-domain:primer-domen.rs", "permissionLevel": "siteOwner"}}})
		case strings.HasSuffix(r.URL.Path, "/searchAnalytics/query") && (who == "SA" || who == "OW"):
			var q struct {
				Dimensions []string `json:"dimensions"`
			}
			json.NewDecoder(r.Body).Decode(&q)
			mu.Lock()
			queries++
			mu.Unlock()
			base := page
			if who == "OW" {
				base = "https://www.primer-domen.rs"
			}
			type row = map[string]any
			var rows []row
			if len(q.Dimensions) == 1 {
				rows = []row{{"keys": []string{base + "/onama.html"}, "clicks": 3, "impressions": 40, "position": 4.5},
					{"keys": []string{base + "/"}, "clicks": 1, "impressions": 10, "position": 2},
					{"keys": []string{"https://tudji." + g.domain + "/"}, "clicks": 50, "impressions": 500, "position": 1},
					{"keys": []string{"https://" + name + "/"}, "clicks": 70, "impressions": 700, "position": 1}} // not on the gateway's domain
			} else {
				rows = []row{{"keys": []string{base + "/onama.html", "Cvecara Dorcol"}, "clicks": 2, "impressions": 20, "position": 3},
					{"keys": []string{"https://tudji." + g.domain + "/", "tudja pretraga"}, "clicks": 50, "impressions": 500, "position": 1}}
			}
			if who == "OW" { // the owner's own property: other numbers than the gateway's
				for _, x := range rows {
					x["clicks"] = x["clicks"].(int) * 2
				}
			}
			writeJSON(w, map[string]any{"rows": rows})
		case strings.Contains(r.URL.Path, "/sitemaps/") && r.Method == http.MethodPut && (who == "SA" || who == "OW"):
			p, _ := url.PathUnescape(r.URL.EscapedPath())
			mu.Lock()
			sitemaps[p[strings.Index(p, "/sitemaps/")+len("/sitemaps/"):]] = true
			mu.Unlock()
		default:
			w.WriteHeader(403)
			io.WriteString(w, `{"error":{"message":"nema pristupa"}}`)
		}
	}))
	defer fake.Close()
	oTok, oAPI, oRev := gscTokenURL, gscAPI, gscRevokeURL
	oProv := oauthProviders["google"]
	g.oauth.mu.Lock()
	oConf := g.oauth.c
	g.oauth.mu.Unlock()
	defer func() {
		gscTokenURL, gscAPI, gscRevokeURL = oTok, oAPI, oRev
		oauthProviders["google"] = oProv
		g.oauth.mu.Lock()
		g.oauth.c = oConf
		g.oauth.mu.Unlock()
		g.gsc.mu.Lock()
		g.gsc.key, g.gsc.tok = nil, ""
		g.gsc.owners = map[string]*gscOwner{}
		g.gsc.data = gscData{Sites: map[string]map[string]*gscDay{}, Sitemaps: map[string]int64{}, Days: map[string]int64{}}
		g.gsc.mu.Unlock()
		g.domains.Remove(site)
	}()
	gscTokenURL, gscAPI, gscRevokeURL = fake.URL+"/token", fake.URL+"/wm", fake.URL+"/revoke"
	oauthProviders["google"] = oauthProvider{Name: "google", Label: "Google", AuthURL: fake.URL + "/auth", TokenURL: fake.URL + "/token", UserURL: fake.URL + "/userinfo", Scope: "openid email"}

	// ---- the management ----
	admin := func(body string) (int, string) {
		rec := httptest.NewRecorder()
		m := http.MethodGet
		var rd io.Reader
		if body != "" {
			m, rd = http.MethodPost, strings.NewReader(body)
		}
		g.adminGSC(rec, httptest.NewRequest(m, "/_moba/admin/gsc", rd))
		return rec.Code, rec.Body.String()
	}
	if code, _ := admin(`{"key":"{\"type\":\"authorized_user\"}"}`); code != 400 {
		return errors.New("upravljanje je primilo nešto što nije ključ servisnog naloga")
	}
	kb, _ := json.Marshal(map[string]string{"key": string(keyJSON)})
	if code, body := admin(string(kb)); code != 200 {
		return fmt.Errorf("čuvanje ključa: %d %s", code, body)
	}
	if code, body := admin(""); code != 200 || strings.Contains(body, "PRIVATE") || !strings.Contains(body, "moba@projekat") || !strings.Contains(body, prop) {
		return fmt.Errorf("upravljanje pokazuje privatni ključ ili ne zna svojstvo: %s", body)
	}
	if code, body := admin(`{"test":true}`); code != 200 || !strings.Contains(body, "vidi") {
		return fmt.Errorf("proba ključa: %d %s", code, body)
	}
	// ---- the daily fetch ----
	now := time.Now()
	// a run asked for while another is going (the daily one) waits for it, not skipped
	g.gsc.runMu.Lock()
	done := make(chan error, 1)
	go func() { done <- g.gscRun(now) }()
	select {
	case <-done:
		g.gsc.runMu.Unlock()
		return errors.New("preuzimanje dok drugo traje je preskočeno umesto da sačeka")
	case <-time.After(50 * time.Millisecond):
	}
	g.gsc.runMu.Unlock()
	if err := <-done; err != nil {
		return err
	}
	rep := g.gscReport(site, now)
	if rep == nil || rep.Source != "kapija" || rep.Clicks != 4*7 || rep.Impr != 50*7 || len(rep.Days) != 7 {
		return fmt.Errorf("izveštaj za sajt: %+v", rep)
	}
	if rep.Pos != 4 { // (4.5×40 + 2×10) / 50
		return fmt.Errorf("prosečna pozicija %v (treba 4)", rep.Pos)
	}
	if len(rep.Queries) != 1 || rep.Queries[0].K != "cvecara dorcol" || rep.Queries[0].C != 14 || len(rep.Pages) != 2 || rep.Pages[0].K != "/onama.html" {
		return fmt.Errorf("pretrage i stranice: %+v %+v", rep.Queries, rep.Pages)
	}
	for _, q := range rep.Queries {
		if q.K == "tudja pretraga" {
			return errors.New("sajt vidi pretrage tuđeg sajta")
		}
	}
	mu.Lock()
	n1, sm := queries, sitemaps[g.siteURL(site)+"sitemap.xml"]
	mu.Unlock()
	if !sm {
		return fmt.Errorf("sitemap nije poslat (%v)", sitemaps)
	}
	if err := g.gscRun(now); err != nil {
		return err
	}
	mu.Lock()
	n2 := queries
	mu.Unlock()
	if n2 != n1 {
		return errors.New("isti dani se preuzimaju ponovo")
	}
	raw, err := t.owner.fetchOwnerStats()
	if err != nil {
		return err
	}
	var st struct {
		Google *GSCReport `json:"google"`
	}
	if json.Unmarshal(raw, &st) != nil || st.Google == nil || st.Google.Clicks != 28 {
		return errors.New("Moba ne dobija Search Console u statistici")
	}

	// ---- the owner's own Google account (own domain) ----
	g.domains.put(&DomainEntry{Site: site, Domain: "www.primer-domen.rs", State: "ok"})
	if r := g.gscReport(site, now); r == nil || !r.OwnNeed {
		return errors.New("sajt na sopstvenom domenu ne dobija poziv da poveže svoj Google nalog")
	}
	if _, err := t.owner.OwnerGSC("link", ""); err == nil {
		return errors.New("link za Google bez prijave preko Google-a na kapiji")
	}
	g.oauth.mu.Lock()
	g.oauth.c.GoogleID, g.oauth.c.GoogleSecret = "gid", "TAJNA-GUGL"
	g.oauth.mu.Unlock()
	s0, err := t.owner.OwnerGSC("status", "")
	if err != nil || s0["connected"] != false || s0["google"] != true {
		return fmt.Errorf("stanje pre povezivanja: %v %v", s0, err)
	}
	lk, err := t.owner.OwnerGSC("link", "")
	if err != nil {
		return err
	}
	cl := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	lu, _ := url.Parse(lk["url"].(string))
	resp, err := cl.Get(t.gwURL + lu.RequestURI())
	if err != nil {
		return err
	}
	resp.Body.Close()
	to, _ := url.Parse(resp.Header.Get("Location"))
	aq := to.Query()
	if !strings.Contains(aq.Get("scope"), gscScope) || aq.Get("access_type") != "offline" || aq.Get("state") == "" {
		return fmt.Errorf("Google se traži bez Search Console-a ili trajnog pristupa: %s", to)
	}
	mu.Lock()
	challenge = aq.Get("code_challenge")
	mu.Unlock()
	cookie := ""
	for _, c := range resp.Cookies() {
		if c.MaxAge >= 0 {
			cookie = c.Name + "=" + c.Value
		}
	}
	creq, _ := http.NewRequest(http.MethodGet, t.gwURL+"/nalog/oauth/cb/google?code=C1&state="+url.QueryEscape(aq.Get("state")), nil)
	creq.Header.Set("Cookie", cookie)
	cresp, err := cl.Do(creq)
	if err != nil {
		return err
	}
	cb, _ := io.ReadAll(cresp.Body)
	cresp.Body.Close()
	if cresp.StatusCode != 200 || !strings.Contains(string(cb), "sc-domain:primer-domen.rs") {
		return fmt.Errorf("povratak sa Google-a: %d %s", cresp.StatusCode, short(stripTags(string(cb))))
	}
	s1, err := t.owner.OwnerGSC("status", "")
	if err != nil || s1["connected"] != true || s1["property"] != "sc-domain:primer-domen.rs" || s1["email"] != "vlasnik@primer.rs" {
		return fmt.Errorf("stanje posle povezivanja: %v %v", s1, err)
	}
	if _, err := t.owner.OwnerGSC("property", "https://tudji-sajt.rs/"); err == nil {
		return errors.New("izabrano svojstvo koje nije na povezanom nalogu")
	}
	g.gsc.mu.Lock()
	delete(g.gsc.data.Sites, site)
	g.gsc.data.Days = map[string]int64{}
	g.gsc.mu.Unlock()
	if err := g.gscRun(now); err != nil {
		return err
	}
	rep = g.gscReport(site, now)
	if rep == nil || rep.Source != "vlasnik" || rep.OwnNeed || rep.Clicks != 56 || len(rep.Queries) != 1 || rep.Queries[0].C != 28 {
		return fmt.Errorf("izveštaj sa vlasnikovog naloga: %+v", rep)
	}
	mu.Lock()
	ownSM := sitemaps["https://www.primer-domen.rs/sitemap.xml"]
	mu.Unlock()
	if !ownSM {
		return errors.New("sitemap sopstvenog domena nije poslat")
	}
	// secrets stay out of the backup
	plain, err := archiveDataDir(filepath.Join(t.root, "kapija"), true)
	if err != nil {
		return err
	}
	for _, secret := range []string{"gsc-kljuc.json", "gsc-vlasnici.json"} {
		if tarHas(plain, secret) {
			return fmt.Errorf("rezervna kopija sadrži %s", secret)
		}
	}
	// unlink: Google forgets the access, the data goes
	if _, err := t.owner.OwnerGSC("unlink", ""); err != nil {
		return err
	}
	if err := until(5*time.Second, "opoziv pristupa", func() bool { mu.Lock(); defer mu.Unlock(); return revoked == "RT-1" }); err != nil {
		return err
	}
	if s2, _ := t.owner.OwnerGSC("status", ""); s2["connected"] != false {
		return errors.New("posle odvezivanja Google nalog je i dalje povezan")
	}
	return nil
}
