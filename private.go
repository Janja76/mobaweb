package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Private sites: visitors need a password. The signed manifest carries only a
// salted PBKDF2 hash; the gateway checks the password and gives the visitor a
// signed cookie for 30 days. A private site is never copied to neighbours
// (their computers would hold it readable), and its bundle is not given out.
// Changing the password logs everybody out (the cookie is bound to the hash).

const (
	privateIter    = 120000
	privateCookie  = "moba_pristup"
	privateDays    = 30
	privateMinPass = 6
)

func makeAccess(password string) (*Access, error) {
	if len([]rune(password)) < privateMinPass {
		return nil, fmt.Errorf(tr("lozinka mora imati bar %d znakova", "the password must have at least %d characters"), privateMinPass)
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	h, err := pbkdf2.Key(sha256.New, password, salt, privateIter, 32)
	if err != nil {
		return nil, err
	}
	return &Access{Salt: base64.StdEncoding.EncodeToString(salt), Hash: base64.StdEncoding.EncodeToString(h), Iter: privateIter}, nil
}

func (a *Access) check(password string) bool {
	salt, err1 := base64.StdEncoding.DecodeString(a.Salt)
	want, err2 := base64.StdEncoding.DecodeString(a.Hash)
	if err1 != nil || err2 != nil || a.Iter < 10000 || a.Iter > 2000000 || len(password) > 200 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, a.Iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// ---------- gateway ----------

type privateGate struct {
	key   []byte
	mu    sync.Mutex
	tries map[string][]time.Time // site|ip → wrong passwords in the last 10 minutes
	path  string
	links map[string]accessLink // token → site, expiry: entry without the password
}

type accessLink struct {
	Site  string `json:"site"`
	Until int64  `json:"until"`
}

func (pg *privateGate) saveLinksLocked() {
	b, _ := json.Marshal(pg.links)
	if os.WriteFile(pg.path+".tmp", b, 0o600) == nil {
		os.Rename(pg.path+".tmp", pg.path)
	}
}

// link: the site of a valid entry link.
func (pg *privateGate) link(token string) (accessLink, bool) {
	pg.mu.Lock()
	defer pg.mu.Unlock()
	l, ok := pg.links[token]
	if !ok || l.Until < time.Now().Unix() {
		return accessLink{}, false
	}
	return l, true
}

func (pg *privateGate) newLink(site string, days int) (string, int64) {
	b := make([]byte, 15)
	rand.Read(b)
	token := strings.TrimRight(base64.RawURLEncoding.EncodeToString(b), "=")
	until := time.Now().Add(time.Duration(days) * 24 * time.Hour).Unix()
	pg.mu.Lock()
	now := time.Now().Unix()
	for t, l := range pg.links {
		if l.Until < now {
			delete(pg.links, t)
		}
	}
	pg.links[token] = accessLink{site, until}
	pg.saveLinksLocked()
	pg.mu.Unlock()
	return token, until
}

func (pg *privateGate) revoke(site string) {
	pg.mu.Lock()
	for t, l := range pg.links {
		if l.Site == site {
			delete(pg.links, t)
		}
	}
	pg.saveLinksLocked()
	pg.mu.Unlock()
}

func openPrivateGate(dataDir string) *privateGate {
	p := filepath.Join(dataDir, "private.key")
	key, err := os.ReadFile(p) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
	if err != nil || len(key) != 32 {
		key = make([]byte, 32)
		rand.Read(key)
		os.WriteFile(p, key, 0o600)
	}
	pg := &privateGate{key: key, tries: map[string][]time.Time{}, path: filepath.Join(dataDir, "private-links.json"), links: map[string]accessLink{}}
	if b, err := os.ReadFile(pg.path); err == nil {
		json.Unmarshal(b, &pg.links)
	}
	return pg
}

// cookieValue: "until.mac" after the password, "until.token.mac" after an
// entry link (then the link must still exist: revoking it logs those visitors out).
func (pg *privateGate) cookieValue(site string, a *Access, until int64, token string) string {
	mac := hmac.New(sha256.New, pg.key)
	fmt.Fprintf(mac, "%s|%d|%s|%s", site, until, a.Hash, token)
	v := strconv.FormatInt(until, 10) + "."
	if token != "" {
		v += token + "."
	}
	return v + hex.EncodeToString(mac.Sum(nil))
}

func (pg *privateGate) allowed(r *http.Request, site string, a *Access) bool {
	c, err := r.Cookie(privateCookie)
	if err != nil {
		return false
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 2 && len(parts) != 3 {
		return false
	}
	until, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || until < time.Now().Unix() {
		return false
	}
	token := ""
	if len(parts) == 3 {
		token = parts[1]
		if l, ok := pg.link(token); !ok || l.Site != site {
			return false
		}
	}
	return hmac.Equal([]byte(c.Value), []byte(pg.cookieValue(site, a, until, token)))
}

func (pg *privateGate) limited(key string) bool {
	pg.mu.Lock()
	defer pg.mu.Unlock()
	cut := time.Now().Add(-10 * time.Minute)
	l := pg.tries[key][:0]
	for _, t := range pg.tries[key] {
		if t.After(cut) {
			l = append(l, t)
		}
	}
	pg.tries[key] = l
	return len(l) >= 10
}

func (pg *privateGate) wrong(key string) {
	pg.mu.Lock()
	pg.tries[key] = append(pg.tries[key], time.Now())
	pg.mu.Unlock()
}

// privateAccess: for a private site without a valid cookie it shows the
// password page and returns false.
func (g *Gateway) privateAccess(w http.ResponseWriter, r *http.Request, site, base string) bool {
	st := g.store.Get(site)
	if st == nil || st.Manifest.Access == nil {
		return true
	}
	if g.private.allowed(r, site, st.Manifest.Access) {
		w.Header().Set("Cache-Control", "private, no-cache")
		return true
	}
	privatePage(w, http.StatusUnauthorized, base, "")
	return false
}

func isPrivate(m *Manifest) bool { return m != nil && m.Access != nil }

// POST <site>/_moba/pristup  (form field "lozinka")
func (g *Gateway) handlePrivateLogin(w http.ResponseWriter, r *http.Request, site, base string) {
	st := g.store.Get(site)
	if st == nil || st.Manifest.Access == nil {
		http.Redirect(w, r, base+"/", http.StatusSeeOther) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
		return
	}
	if r.Method != http.MethodPost {
		if k := r.URL.Query().Get("k"); k != "" { // an entry link from the owner
			l, ok := g.private.link(k)
			if !ok || l.Site != site {
				privatePage(w, http.StatusUnauthorized, base, "Ovaj link za ulaz je istekao ili ga je vlasnik poništio. Upiši lozinku.|This entry link has expired or the owner revoked it. Enter the password.")
				return
			}
			g.setPrivateCookie(w, site, st.Manifest.Access, l.Until, k, base)
			http.Redirect(w, r, base+"/", http.StatusSeeOther) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
			return
		}
		privatePage(w, http.StatusOK, base, "")
		return
	}
	key := site + "|" + g.clientIP(r)
	if g.private.limited(key) {
		privatePage(w, http.StatusTooManyRequests, base, "Previše pogrešnih pokušaja. Pokušaj ponovo za 10 minuta.|Too many wrong attempts. Try again in 10 minutes.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if !st.Manifest.Access.check(r.FormValue("lozinka")) {
		g.private.wrong(key)
		privatePage(w, http.StatusUnauthorized, base, "Lozinka nije tačna.|The password is not correct.")
		return
	}
	g.setPrivateCookie(w, site, st.Manifest.Access, time.Now().Add(privateDays*24*time.Hour).Unix(), "", base)
	http.Redirect(w, r, base+"/", http.StatusSeeOther) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
}

func (g *Gateway) setPrivateCookie(w http.ResponseWriter, site string, a *Access, until int64, token, base string) {
	http.SetCookie(w, &http.Cookie{Name: privateCookie, Value: g.private.cookieValue(site, a, until, token), Path: base + "/", // #nosec G124 -- Secure je uključen kad kapija radi preko https; HttpOnly i SameSite su postavljeni
		Expires: time.Unix(until, 0), HttpOnly: true, Secure: strings.HasPrefix(g.getBase(), "https://"), SameSite: http.SameSiteLaxMode})
}

// POST /_moba/api/access-link  body: owner request "access-link|<days>" or "access-revoke"
func (g *Gateway) handleAccessLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OwnerReq
		Days   int  `json:"days"`
		Revoke bool `json:"revoke"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	what := "access-link|" + strconv.Itoa(req.Days)
	if req.Revoke {
		what = "access-revoke"
	}
	site, err := verifyOwnerReq(req.OwnerReq, what)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if req.Revoke {
		g.private.revoke(site)
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	st := g.store.Get(site)
	if st == nil || st.Manifest.Access == nil {
		http.Error(w, "link za ulaz postoji samo za privatan sajt", http.StatusBadRequest)
		return
	}
	if req.Days < 1 || req.Days > 90 {
		req.Days = 7
	}
	token, until := g.private.newLink(site, req.Days)
	u := g.siteURL(site)
	if e, ok := g.domains.BySite(site); ok && e.State == "ok" {
		u = "https://" + e.Domain + "/"
	}
	writeJSON(w, map[string]any{"url": u + "_moba/pristup?k=" + token, "until": until})
}

func privatePage(w http.ResponseWriter, status int, base, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("X-Frame-Options", "DENY")
	w.WriteHeader(status)
	msgSR, msgEN, _ := strings.Cut(msg, "|")
	errHTML := ""
	if msgSR != "" {
		errHTML = `<p class="e" data-sr="` + html.EscapeString(msgSR) + `" data-en="` + html.EscapeString(msgEN) + `">` + html.EscapeString(msgSR) + `</p>`
	}
	fmt.Fprintf(w, `<!doctype html><html lang="sr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Privatan sajt</title><style>
body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f3f6fb;font:16px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif;color:#1b2440}
form{background:#fff;border:1px solid #e1e7f2;border-radius:16px;padding:28px;width:min(360px,calc(100vw - 40px));box-shadow:0 10px 30px rgba(20,40,90,.08)}
h1{font-size:20px;margin:0 0 6px}p{margin:0 0 16px;color:#5a6680;font-size:15px}input{width:100%%;box-sizing:border-box;padding:11px 12px;border:1px solid #c9d3e6;border-radius:10px;font:inherit;margin-bottom:12px}
button{width:100%%;padding:11px;border:0;border-radius:10px;background:#1f6feb;color:#fff;font:600 16px system-ui,sans-serif;cursor:pointer}.e{color:#b3261e;font-weight:600}
</style></head><body><form method="post" action="%s/_moba/pristup">
<h1 data-sr="Privatan sajt" data-en="Private site">Privatan sajt</h1>
<p data-sr="Za ovaj sajt je potrebna lozinka. Dobija se od vlasnika sajta." data-en="This site needs a password. You get it from the site's owner.">Za ovaj sajt je potrebna lozinka. Dobija se od vlasnika sajta.</p>%s
<input type="password" name="lozinka" autocomplete="current-password" autofocus required aria-label="Lozinka">
<button data-sr="Uđi" data-en="Enter">Uđi</button></form>
<script>if(!/^sr/i.test(navigator.language||'')){document.documentElement.lang='en';document.title='Private site';document.querySelectorAll('[data-en]').forEach(e=>e.textContent=e.dataset.en)}</script>%s</body></html>`, html.EscapeString(base), errHTML, pwToggleJS)
}

// ---------- Moba side ----------

func (n *Node) accessOpt() func(*Manifest) {
	n.mu.Lock()
	a := n.settings.Private
	n.mu.Unlock()
	return func(m *Manifest) {
		if a != nil {
			c := *a
			m.Access = &c
		}
	}
}

// SetPrivate turns the password on (password != "") or off, and publishes again.
func (n *Node) SetPrivate(on bool, password string) error {
	var a *Access
	if on {
		var err error
		if a, err = makeAccess(password); err != nil {
			return err
		}
	}
	n.mu.Lock()
	n.settings.Private = a
	n.saveSettings()
	published := n.settings.LastPublished != 0 && !n.settings.Unpublished
	n.mu.Unlock()
	if on {
		n.logf("sajt je privatan: posetioci traže lozinku")
	} else {
		n.logf("sajt više nije privatan")
	}
	if !published {
		return nil
	}
	dir, isFolder := n.sourceDir()
	if dir == "" {
		return errors.New(tr("upiši folder sa sajtom i objavi ga ponovo", "enter the site folder and publish again"))
	}
	if _, err := n.publish(dir, isFolder); err != nil {
		return err
	}
	n.mu.Lock()
	warn := n.publishWarn
	n.mu.Unlock()
	if warn != "" {
		return errors.New(warn)
	}
	return nil
}

func (n *Node) AccessLink(days int, revoke bool) (*PreviewLink, error) {
	what := "access-link|" + strconv.Itoa(days)
	if revoke {
		what = "access-revoke"
	}
	req := struct {
		OwnerReq
		Days   int  `json:"days"`
		Revoke bool `json:"revoke"`
	}{signOwnerReqWhat(n.id, what, time.Now().Unix()), days, revoke}
	b, _ := json.Marshal(req)
	resp, err := n.client.Post(n.gw()+"/_moba/api/access-link", "application/json", strings.NewReader(string(b)))
	if err != nil {
		return nil, fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil, errors.New(tr("ova kapija još ne pravi linkove za ulaz (potrebna je novija verzija kapije)", "this gateway does not make entry links yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(strings.TrimSpace(string(body)))
	}
	if revoke {
		n.mu.Lock()
		n.settings.AccessLink = nil
		n.saveSettings()
		n.mu.Unlock()
		n.logf("svi linkovi za ulaz su poništeni")
		return nil, nil
	}
	var pl PreviewLink
	if err := json.Unmarshal(body, &pl); err != nil {
		return nil, err
	}
	n.mu.Lock()
	n.settings.AccessLink = &pl
	n.saveSettings()
	n.mu.Unlock()
	n.logf("napravljen link za ulaz u privatan sajt (važi do %s)", time.Unix(pl.Until, 0).Format("02.01.2006."))
	return &pl, nil
}

func (n *Node) apiAccessLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Days   int  `json:"days"`
		Revoke bool `json:"revoke"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	pl, err := n.AccessLink(req.Days, req.Revoke)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"link": pl})
}

func (n *Node) apiPrivate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On       bool   `json:"on"`
		Password string `json:"password"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if err := n.SetPrivate(req.On, req.Password); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}
