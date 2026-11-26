package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ---------- from Moba (signed with the site key) ----------

// NalogReq: what Moba asks about the site's account on the gateway's site.
type NalogReq struct {
	OwnerReq
	Action   string `json:"action"` // status / link / resend / password / unlink
	Email    string `json:"email,omitempty"`
	Password string `json:"password,omitempty"`
	// Sibling (0.13.38): action "sibling" — the first site of the same Moba signs
	// that this site goes to its account (no e-mail and password again)
	Sibling *OwnerReq `json:"sibling,omitempty"`
}

// siblingWhat: what the first site signs for another site of its Moba.
func siblingWhat(site string) string { return "nalog-sestra:" + site }

// nalogWhat binds the e-mail and the password to the signature.
func nalogWhat(action, email, pw string) string {
	h := sha256.Sum256([]byte(email + "\x00" + pw))
	return "nalog:" + action + ":" + hex.EncodeToString(h[:])
}

func signNalogReq(id *Identity, action, email, pw string) NalogReq {
	return NalogReq{OwnerReq: signOwnerReq(id, nalogWhat(action, email, pw)), Action: action, Email: email, Password: pw}
}

var sendUserMail = func(m MailSettings, to, subject, body string) error {
	m.From = m.User
	if _, err := mailAddr(m.From); err != nil {
		m.From = m.To // the operator's own address
	}
	m.To = to
	return sendMail(m, subject, body, "")
}

func mailAddr(s string) (string, error) {
	if !strings.Contains(s, "@") {
		return "", errors.New("nije mejl")
	}
	return normEmail(s)
}

// userMail sends a mail to a user of the gateway's site with the operator's mail settings.
func (g *Gateway) userMail(to, subject, body string) error {
	c := g.notify.get()
	if !c.Enabled || c.Host == "" || c.To == "" {
		return errors.New("kapija trenutno ne može da šalje mejlove; javi operateru")
	}
	body += "\n--\nMoba, " + g.getBase() + "/\nOvaj mejl je poslat jer je neko u programu Moba upisao ovu adresu za nalog. Ako to nisi ti, zanemari ga.\n"
	return sendUserMail(g.notify.mailSettings(c), to, subject, body)
}

func (g *Gateway) sendConfirm(email, token string) error {
	return g.userMail(email, "Potvrdi mejl za nalog na Mobi",
		"Zdravo,\n\nza tvoj sajt na Mobi otvoren je nalog na sajtu kapije. Potvrdi da je ovo tvoja adresa:\n\n"+
			g.getBase()+"/nalog/potvrda?t="+token+"\n\nLink važi 48 sati. Posle toga se prijavljuješ na "+g.getBase()+"/nalog/ svojim mejlom i lozinkom koju si izabrao u Mobi.\n")
}

func (g *Gateway) handleNalogAPI(w http.ResponseWriter, r *http.Request) {
	var req NalogReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	site, err := verifyOwnerReq(req.OwnerReq, nalogWhat(req.Action, req.Email, req.Password))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if req.Action != "status" && !g.formLimit.Allow("nalog:"+site) {
		http.Error(w, "previše pokušaja; sačekaj nekoliko minuta", http.StatusTooManyRequests)
		return
	}
	fail := func(err error) { http.Error(w, err.Error(), http.StatusBadRequest) }
	switch req.Action {
	case "status":
	case "link":
		if _, ok := g.accounts.Get(site); !ok {
			// with "Nalog obavezan" the account comes before the first publication;
			// new keys are free to make, so mail to new sites is limited per address too
			if !g.accounts.Policy().RequireUser {
				fail(errors.New("sajt još nije objavljen na ovoj kapiji; prvo ga objavi"))
				return
			}
			if g.blocked(site) {
				http.Error(w, "zabranjeno", http.StatusForbidden)
				return
			}
			if !g.formLimit.Allow("nalog-adresa:" + g.clientIP(r)) {
				http.Error(w, "previše novih naloga sa ove adrese; sačekaj nekoliko minuta", http.StatusTooManyRequests)
				return
			}
		}
		c := g.notify.get()
		if !c.Enabled || c.Host == "" {
			fail(errors.New("kapija trenutno ne može da šalje mejlove, pa ne može ni da potvrdi nalog; javi operateru"))
			return
		}
		tok, err := g.users.Link(site, req.Email, req.Password)
		if err != nil {
			fail(err)
			return
		}
		if tok != "" {
			if err := g.sendConfirm(g.users.Status(site).Email, tok); err != nil {
				log.Printf("nalog: mejl za potvrdu nije poslat: %v", err)
				http.Error(w, "nalog je zapisan, ali mejl za potvrdu nije poslat ("+err.Error()+"); pokušaj „Pošalji ponovo“", http.StatusBadGateway)
				return
			}
		}
	case "sibling":
		// another site of the same Moba: the first site (already on a confirmed
		// account) signs that this one joins its account
		if req.Sibling == nil {
			fail(errors.New("nedostaje potpis prvog sajta"))
			return
		}
		first, err := verifyOwnerReq(*req.Sibling, siblingWhat(site))
		if err != nil {
			http.Error(w, "potpis prvog sajta: "+err.Error(), http.StatusForbidden)
			return
		}
		if g.blocked(site) {
			http.Error(w, "zabranjeno", http.StatusForbidden)
			return
		}
		if err := g.users.LinkSibling(site, first); err != nil {
			fail(err)
			return
		}
	case "resend":
		email, tok, err := g.users.Resend(site)
		if err != nil {
			fail(err)
			return
		}
		if tok != "" {
			if err := g.sendConfirm(email, tok); err != nil {
				http.Error(w, "mejl nije poslat: "+err.Error(), http.StatusBadGateway)
				return
			}
		}
	case "password":
		if err := g.users.SetPassword(site, req.Password); err != nil {
			fail(err)
			return
		}
	case "oauth":
		// a one-time link for the browser: Email names the provider, Password the purpose
		prov, purpose := req.Email, req.Password
		if !g.oauth.isEnabled(prov) {
			fail(errors.New("prijava preko tog servisa nije uključena na ovoj kapiji"))
			return
		}
		switch purpose {
		case "link":
			if _, ok := g.accounts.Get(site); !ok {
				if !g.accounts.Policy().RequireUser {
					fail(errors.New("sajt još nije objavljen na ovoj kapiji; prvo ga objavi"))
					return
				}
				if g.blocked(site) {
					http.Error(w, "zabranjeno", http.StatusForbidden)
					return
				}
				if !g.formLimit.Allow("nalog-adresa:" + g.clientIP(r)) {
					http.Error(w, "previše novih naloga sa ove adrese; sačekaj nekoliko minuta", http.StatusTooManyRequests)
					return
				}
			}
		case "delete":
			if g.users.Status(site).Email == "" {
				fail(errUserNoAccount)
				return
			}
		default:
			fail(errors.New("nepoznata radnja"))
			return
		}
		st := g.nalogStatus(site)
		st.Link = g.getBase() + "/nalog/oauth/start?t=" + g.oauth.newLink(prov, site, purpose)
		writeJSON(w, st)
		return
	case "unlink":
		if err := g.users.Unlink(site); err != nil {
			fail(err)
			return
		}
	case "delete":
		// the owner deletes the account and every site on it, for good; only the
		// trial markers stay (one-way hash of the e-mail, the site keys)
		email, sites, err := g.users.DeleteAccount(site, req.Password, req.Password == "" && g.oauth.takeReauth(site))
		if err != nil {
			fail(err)
			return
		}
		g.accounts.MarkTrialUsed(mailMarker(email))
		g.ledger.add("nalog", mailMarker(email))
		g.ledger.add("sajt", sites...)
		for _, s := range sites {
			g.accounts.MarkTrialUsed(s)
			if err := g.purgeSite(s); err != nil {
				log.Printf("nalog: brisanje sajta %s: %v", s, err)
			}
		}
		log.Printf("nalog obrisan na zahtev vlasnika (%d sajtova)", len(sites))
		writeJSON(w, map[string]any{"ok": true, "sites": len(sites)})
		return
	default:
		fail(errors.New("nepoznata radnja"))
		return
	}
	writeJSON(w, g.nalogStatus(site))
}

// nalogStatus: the account of the site, with what the gateway offers for signing in.
func (g *Gateway) nalogStatus(site string) UserStatus {
	st := g.users.Status(site)
	st.Providers = g.oauth.enabled()
	st.Reauth = g.oauth.hasReauth(site)
	return st
}

// ---------- pages: <main domain>/nalog/ ----------

func (g *Gateway) userCookieName() string {
	if strings.HasPrefix(g.getBase(), "https://") {
		return "__Host-moba_nalog"
	}
	return "moba_nalog"
}

func (g *Gateway) userSession(r *http.Request) (*UserAccount, string) {
	c, err := r.Cookie(g.userCookieName())
	if err != nil {
		return nil, ""
	}
	return g.users.Session(c.Value), c.Value
}

// nalogCSS: only inside .nalog, so it sits well inside the website's own page.
const nalogCSS = `.nalog{color:#141d38;font-size:16px;line-height:1.55}.nalog-s{padding:48px 0 80px}.nalog-sub{display:flex;align-items:center;gap:14px;flex-wrap:wrap;margin-top:14px;font-size:18px;color:#c9d4ee}.nalog-sub b{color:#fff}.nalog-sub form{margin:0}
.nalog-sub button{font:inherit;font-weight:600;padding:8px 14px;border:1px solid rgba(255,255,255,.35);border-radius:10px;background:transparent;color:#fff;cursor:pointer}
.nalog *{box-sizing:border-box}.nalog .top{display:flex;align-items:center;gap:12px;flex-wrap:wrap;margin:0 0 16px}.nalog .top h1{flex:1;margin:0;font-size:30px}
.nalog .top form{margin:0}.nalog .box{background:#fff;border:1px solid #dfe5f1;border-radius:16px;padding:22px;margin:0 0 18px}
.nalog .narrow{max-width:440px;margin:10px auto 30px}.nalog h1{font-size:26px;margin:0 0 12px}.nalog h2{font-size:20px;margin:0 0 4px;overflow-wrap:anywhere}
.nalog h3{font-size:15px;margin:18px 0 8px;color:#46526f}.nalog label{display:block;font-weight:600;margin:12px 0 4px}
.nalog input{width:100%;padding:10px 12px;font:inherit;border:1px solid #c8d1e3;border-radius:10px;background:#fff}
.nalog input:focus,.nalog button:focus,.nalog a:focus{outline:3px solid #9cc0ff;outline-offset:1px}
.nalog button{font:inherit;font-weight:600;padding:10px 16px;border:0;border-radius:10px;background:#1f6fe5;color:#fff;cursor:pointer}.nalog button.sec{background:#e9eef8;color:#141d38}
.nalog .msg{padding:10px 14px;border-radius:10px;margin:0 0 14px;background:#eaf6ee;color:#185c2c}.nalog .msg.err{background:#fdecec;color:#8a1c1c}
.nalog .muted{color:#5b6684}.nalog .grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));gap:12px;margin-top:14px}
.nalog .cell{border:1px solid #e6ebf5;border-radius:12px;padding:12px 14px}.nalog .cell b{display:block;font-size:13px;color:#5b6684;font-weight:600;margin-bottom:4px}
.nalog .ok{color:#185c2c}.nalog .warn{color:#8a5a00}.nalog .bad{color:#8a1c1c}.nalog .bars{display:flex;align-items:flex-end;gap:2px;height:90px;border-bottom:1px solid #dfe5f1}
.nalog .bars i{flex:1;background:#7ea4ff;border-radius:3px 3px 0 0;min-height:1px}.nalog .days{display:flex;justify-content:space-between;font-size:12px;color:#5b6684}
.nalog ul{margin:0;padding-left:20px}.nalog a{color:#1f6fe5}.nalog .notice{border-left:4px solid #e0a100;padding:8px 12px;background:#fff8e6;border-radius:6px;margin:8px 0}
.nalog ul.pages{list-style:none;padding:0}.nalog ul.pages li{display:flex;gap:10px;flex-wrap:wrap;align-items:baseline;padding:8px 0;border-bottom:1px solid #eef1f7}.nalog ul.pages .n{margin-left:auto;font-weight:600}
.nalog a.oa{display:block;text-align:center;padding:11px 16px;border:1px solid #c8d1e3;border-radius:10px;background:#fff;color:#141d38;font-weight:600;text-decoration:none}.nalog a.oa:hover{background:#f2f6fd}
.nalog a.btn{display:inline-block;font-weight:600;padding:11px 18px;border-radius:10px;background:#1f6fe5;color:#fff;text-decoration:none}
.nalog p.key{font:600 19px/1.5 ui-monospace,Menlo,monospace;letter-spacing:.05em;background:#f4f7fc;border:1px dashed #9fb3d9;border-radius:10px;padding:12px 14px;user-select:all;word-break:break-word}
.nalog ol.steps{padding-left:20px;line-height:1.6}.nalog ol.steps li{margin:4px 0}
.nalog .or{text-align:center;color:#5b6684;font-size:14px;margin:14px 0 0}
.nalog .note{font-size:14px;background:#f2f6fd;border-radius:10px;padding:10px 14px;margin-top:14px}
@media (max-width:680px){.nalog .top h1{font-size:24px;flex-basis:100%}}
@media (hover:none) and (pointer:coarse){.nalog .pc-only{display:none}}`

// siteTemplate: the website's page nalog/index.html (its header, menu and footer),
// with <!--NALOG--> where the account goes; "" if there is none.
func (g *Gateway) siteTemplate() string {
	if g.siteDir == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(g.siteDir, "nalog", "index.html"))
	if err != nil || !strings.Contains(string(b), "<!--NALOG-->") {
		return ""
	}
	return string(b)
}

// userPage: inside the website's own page when there is one, else a plain page.
func (g *Gateway) userPage(w http.ResponseWriter, status int, title, header, body string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin") // (no-referrer would make browsers send "Origin: null" with the forms)
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; script-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
	tpl := g.siteTemplate()
	content := `<style>` + nalogCSS + `</style>`
	if tpl != "" { // the website's own page: its page header, its width
		sub := "Stanje sajta, rok i statistika. Sva podešavanja su u aplikaciji Moba."
		if header != "" {
			sub = header
		}
		content += `<section class="page-hero"><div class="wrap"><h1>` + esc(title) + `</h1><div class="nalog-sub">` + sub + `</div></div></section><section class="nalog-s"><div class="wrap"><div class="nalog">` + body + `</div></div></section>`
	} else {
		content += `<div class="nalog"><div class="top"><h1>` + esc(title) + `</h1>` + header + `</div>` + body + `</div>`
	}
	w.WriteHeader(status)
	if tpl != "" {
		io.WriteString(w, strings.Replace(tpl, "<!--NALOG-->", content, 1)) // #nosec G705 -- izlaz je čist tekst ili su podaci posetioca escape-ovani (esc/htmlEscape)
		return
	}
	// #nosec G705 -- naslov je escape-ovan (esc), a sadržaj pravi kapija i escape-uje podatke posetioca
	fmt.Fprintf(w, `<!doctype html><html lang="sr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s · Moba</title>
<style>body{margin:0;background:#f4f7fc;font-family:system-ui,-apple-system,"Segoe UI",sans-serif;padding:24px 16px}</style></head><body>%s</body></html>`, esc(title), content)
}

func esc(s string) string { return html.EscapeString(s) }

func (g *Gateway) loginForm(w http.ResponseWriter, status int, msg, msgClass, email string) {
	m := ""
	if msg != "" {
		m = `<p class="msg ` + msgClass + `">` + esc(msg) + `</p>`
	}
	g.userPage(w, status, "Prijava na nalog", "", `<div class="box narrow">`+m+g.oauthButtons()+`
<form method="post" action="/nalog/prijava"><label for="e">Mejl</label><input id="e" name="email" type="email" autocomplete="username" required value="`+esc(email)+`">
<label for="p">Lozinka</label><input id="p" name="lozinka" type="password" autocomplete="current-password" required>
<p><button type="submit">Prijavi se</button></p></form>
<p><a href="/nalog/zaboravljena">Zaboravljena lozinka?</a></p>
<p class="note"><b>Nemaš nalog?</b> Nalog se otvara (registruje) samo u aplikaciji Moba: Ovaj računar → „Nalog na sajtu kapije“. Ovde se samo gleda; sva podešavanja sajta ostaju u Mobi.</p></div>`)
}

func (g *Gateway) handleNalog(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSuffix(r.URL.Path, "/")
	if r.Method == http.MethodPost && !g.sameOrigin(r) {
		http.Error(w, "zahtev sa drugog sajta je odbijen", http.StatusForbidden)
		return
	}
	ip := g.clientIP(r)
	switch {
	case p == "/nalog" && r.Method == http.MethodGet:
		a, _ := g.userSession(r)
		if a == nil {
			if _, err := r.Cookie("moba_prijava"); err == nil {
				g.hintCookie(w, false)
			}
			msg := map[string]string{"potvrdjen": "Mejl je potvrđen. Prijavi se.", "lozinka": "Lozinka je promenjena. Prijavi se novom lozinkom.", "odjava": "Odjavljen si.", "svuda": "Odjavljen si na svim uređajima."}[r.URL.Query().Get("p")]
			g.loginForm(w, http.StatusOK, msg, "", "")
			return
		}
		g.userDashboard(w, a, r.URL.Query().Get("p") == "povezan")
	case p == "/nalog/oauth/dostupno":
		// for the sign-in box in the header of mobaweb.net (static pages)
		w.Header().Set("Cache-Control", "no-store")
		l := g.oauth.enabled()
		if l == nil {
			l = []string{}
		}
		writeJSON(w, l)
	case strings.HasPrefix(p, "/nalog/oauth/") && r.Method == http.MethodGet:
		g.handleOAuth(w, r, p)
	case p == "/nalog/ja":
		// for the website's header: who is signed in (the session cookie is HttpOnly)
		w.Header().Set("Cache-Control", "no-store")
		a, _ := g.userSession(r)
		if a == nil {
			g.hintCookie(w, false)
			http.Error(w, "nisi prijavljen", http.StatusUnauthorized)
			return
		}
		writeJSON(w, map[string]string{"email": a.Email})
	case p == "/nalog/prijava" && r.Method == http.MethodPost:
		r.ParseForm()
		email := strings.ToLower(strings.TrimSpace(r.PostForm.Get("email")))
		if !g.loginLimit.Allow("nalog-ip:"+ip) || !g.loginLimit.Allow("nalog-mejl:"+email) {
			g.loginForm(w, http.StatusTooManyRequests, "Previše pokušaja. Sačekaj desetak minuta.", "err", email)
			return
		}
		tok, err := g.users.Login(email, r.PostForm.Get("lozinka"))
		if err != nil {
			g.loginForm(w, http.StatusUnauthorized, err.Error(), "err", email)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: g.userCookieName(), Value: tok, Path: "/", MaxAge: int(userSessionTTL / time.Second), // #nosec G124 -- Secure je uključen kad kapija radi preko https; HttpOnly i SameSite su postavljeni
			HttpOnly: true, Secure: strings.HasPrefix(g.getBase(), "https://"), SameSite: http.SameSiteLaxMode})
		g.hintCookie(w, true)
		http.Redirect(w, r, "/nalog/", http.StatusSeeOther)
	case p == "/nalog/potvrda":
		if _, err := g.users.ConfirmEmail(r.URL.Query().Get("t")); err != nil {
			g.userPage(w, http.StatusBadRequest, "Potvrda mejla", "", `<div class="box narrow"><p class="msg err">`+esc(err.Error())+`</p><p>U Mobi, u kartici „Nalog na sajtu“, klikni „Pošalji ponovo“.</p></div>`)
			return
		}
		http.Redirect(w, r, "/nalog/?p=potvrdjen", http.StatusSeeOther)
	case p == "/nalog/zaboravljena":
		form := `<form method="post" action="/nalog/zaboravljena"><label for="e">Mejl naloga</label><input id="e" name="email" type="email" required><p><button type="submit">Pošalji link</button></p></form>`
		if r.Method != http.MethodPost {
			g.userPage(w, http.StatusOK, "Zaboravljena lozinka", "", `<div class="box narrow"><p class="muted">Poslaćemo ti link za novu lozinku. Lozinku možeš da promeniš i u Mobi.</p>`+form+`<p><a href="/nalog/">Nazad na prijavu</a></p></div>`)
			return
		}
		r.ParseForm()
		email := strings.ToLower(strings.TrimSpace(r.PostForm.Get("email")))
		if g.contactLimit.Allow("reset-ip:"+ip) && g.contactLimit.Allow("reset-mejl:"+email) {
			if to, tok := g.users.StartReset(email); tok != "" {
				go func() {
					defer guard("mejl za novu lozinku")
					if err := g.userMail(to, "Nova lozinka za nalog na Mobi", "Zdravo,\n\nneko (verovatno ti) je zatražio novu lozinku za nalog na Mobi. Link za novu lozinku:\n\n"+
						g.getBase()+"/nalog/nova-lozinka?t="+tok+"\n\nLink važi sat vremena i radi jednom. Ako nisi ti tražio, zanemari ovaj mejl: lozinka ostaje ista.\n"); err != nil {
						log.Printf("nalog: mejl za novu lozinku nije poslat: %v", err)
					}
				}()
			}
		}
		// the same answer whether the account exists or not
		g.userPage(w, http.StatusOK, "Zaboravljena lozinka", "", `<div class="box narrow"><h2>Proveri mejl</h2><p>Ako za tu adresu postoji potvrđen nalog, poslali smo link za novu lozinku. Link važi sat vremena.</p><p><a href="/nalog/">Nazad na prijavu</a></p></div>`)
	case p == "/nalog/nova-lozinka":
		tok := r.URL.Query().Get("t")
		if r.Method == http.MethodPost {
			r.ParseForm()
			tok = r.PostForm.Get("t")
		}
		if !g.users.ResetValid(tok) {
			g.userPage(w, http.StatusBadRequest, "Nova lozinka", "", `<div class="box narrow"><p class="msg err">`+esc(errUserToken.Error())+`</p><p><a href="/nalog/zaboravljena">Zatraži novi link</a></p></div>`)
			return
		}
		msg := ""
		if r.Method == http.MethodPost {
			pw := r.PostForm.Get("lozinka")
			if pw != r.PostForm.Get("lozinka2") {
				msg = "Lozinke se ne slažu."
			} else if err := g.users.FinishReset(tok, pw); err != nil {
				msg = err.Error()
			} else {
				http.Redirect(w, r, "/nalog/?p=lozinka", http.StatusSeeOther)
				return
			}
		}
		m := ""
		if msg != "" {
			m = `<p class="msg err">` + esc(msg) + `</p>`
		}
		g.userPage(w, http.StatusOK, "Nova lozinka", "", `<div class="box narrow">`+m+`<form method="post" action="/nalog/nova-lozinka"><input type="hidden" name="t" value="`+esc(tok)+`">
<label for="p">Nova lozinka (najmanje 10 znakova)</label><input id="p" name="lozinka" type="password" autocomplete="new-password" required minlength="10">
<label for="p2">Ponovi lozinku</label><input id="p2" name="lozinka2" type="password" autocomplete="new-password" required minlength="10">
<p><button type="submit">Sačuvaj lozinku</button></p></form><p class="muted">Posle promene odjavljuješ se na svim uređajima.</p></div>`)
	case p == "/nalog/deo" && r.Method == http.MethodPost:
		g.showShare(w, r)
	case p == "/nalog/odjava" && r.Method == http.MethodPost:
		if _, tok := g.userSession(r); tok != "" {
			g.users.Logout(tok)
		}
		http.SetCookie(w, &http.Cookie{Name: g.userCookieName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: strings.HasPrefix(g.getBase(), "https://"), SameSite: http.SameSiteLaxMode}) // #nosec G124 -- Secure je uključen kad kapija radi preko https; HttpOnly i SameSite su postavljeni
		g.hintCookie(w, false)
		http.Redirect(w, r, "/nalog/?p=odjava", http.StatusSeeOther)
	case p == "/nalog/odjava-svuda" && r.Method == http.MethodPost:
		if a, _ := g.userSession(r); a != nil {
			g.users.LogoutAll(a.Email)
		}
		http.SetCookie(w, &http.Cookie{Name: g.userCookieName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: strings.HasPrefix(g.getBase(), "https://"), SameSite: http.SameSiteLaxMode}) // #nosec G124 -- Secure je uključen kad kapija radi preko https; HttpOnly i SameSite su postavljeni
		g.hintCookie(w, false)
		http.Redirect(w, r, "/nalog/?p=svuda", http.StatusSeeOther)
	default:
		http.NotFound(w, r)
	}
}

// adminUsers: GET /_moba/admin/nalozi — all accounts with their sites and
// what each site is on the gateway ("" = not published here yet).
func (g *Gateway) adminUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "samo GET", http.StatusMethodNotAllowed)
		return
	}
	type siteRow struct {
		Site   string `json:"site"`
		URL    string `json:"url"`
		Status string `json:"status"` // account kind: trial / active / pending / blocked
		State  string `json:"state"`  // ok / grace / suspended / pending / blocked; "" = nothing published
		Until  int64  `json:"until,omitempty"`
	}
	type row struct {
		AdminUser
		SiteRows []siteRow `json:"site_rows"`
	}
	list := g.users.AdminList()
	out := make([]row, 0, len(list))
	for _, a := range list {
		rw := row{AdminUser: a, SiteRows: []siteRow{}}
		for _, s := range a.Sites {
			sr := siteRow{Site: s}
			if acc, ok := g.accounts.Get(s); ok {
				sr.Status, sr.Until, sr.URL, sr.State = acc.Status, acc.Until, g.siteURL(s), g.accounts.State(s)
			}
			rw.SiteRows = append(rw.SiteRows, sr)
		}
		out = append(out, rw)
	}
	writeJSON(w, map[string]any{"accounts": out})
}

// shareBoxes: for each site of the account with a key in three parts, a
// button that shows part 3 (it is never on the page until asked for).
func (g *Gateway) shareBoxes(a *UserAccount) string {
	var b strings.Builder
	for _, site := range a.Sites {
		if sh, _ := g.recovery.Share(site); sh == "" {
			continue
		}
		label := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(g.siteURL(site), "https://"), "http://"), "/")
		fmt.Fprintf(&b, `<div class="box"><h2>Ključ za oporavak: %s</h2><p>Ključ za oporavak ovog sajta je u tri dela: deo 1 je na papiru, deo 2 na telefonu, a deo 3 je ovde. Bilo koja dva vraćaju sajt na novom računaru. Deo 3 ti treba samo ako ti nedostaje papir ili telefon.</p>
<form method="post" action="/nalog/deo"><input type="hidden" name="site" value="%s"><button class="sec" type="submit">Prikaži deo 3</button></form><p class="muted">Kad se deo 3 prikaže, na mejl naloga stiže obaveštenje.</p></div>`, esc(label), esc(site))
	}
	return b.String()
}

// showShare: part 3, to the signed-in owner of the site, with a mail notice.
func (g *Gateway) showShare(w http.ResponseWriter, r *http.Request) {
	a, _ := g.userSession(r)
	if a == nil {
		http.Redirect(w, r, "/nalog/", http.StatusSeeOther)
		return
	}
	site := r.FormValue("site")
	mine := false
	for _, s := range a.Sites {
		mine = mine || s == site
	}
	sh, _ := g.recovery.Share(site)
	if !mine || sh == "" {
		g.oauthPage(w, http.StatusNotFound, "Ključ za oporavak", "Za ovaj sajt na nalogu nema trećeg dela ključa za oporavak.", "err")
		return
	}
	if !g.formLimit.Allow("nalog-deo:" + a.Email) {
		g.oauthPage(w, http.StatusTooManyRequests, "Ključ za oporavak", "Previše pokušaja. Sačekaj desetak minuta.", "err")
		return
	}
	label := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(g.siteURL(site), "https://"), "http://"), "/")
	log.Printf("nalog: prikazan deo 3 ključa za oporavak (%s)", site)
	go g.userMail(a.Email, "Moba: prikazan deo ključa za oporavak", "Na mobaweb.net je upravo prikazan deo 3 ključa za oporavak sajta "+label+".\n\nAko si to bio ti, ovo je samo potvrda.\nAko nisi: odmah promeni lozinku naloga (ili se odjavi sa svih uređaja) i u Mobi napravi nov ključ za oporavak. Samo ovaj deo nije dovoljan da se sajt preuzme; za to treba još papir ili telefon.\n")
	g.userPage(w, http.StatusOK, "Ključ za oporavak, deo 3", "", `<div class="box narrow"><h2>Deo 3: `+esc(label)+`</h2>
<p class="key">`+esc(sh)+`</p>
<p>Na novom računaru, u Mobi: „Vrati sajt sa drugog računara“ (na prvom ekranu nove Mobe ili u „Ovaj računar“). Upiši ovaj deo i deo sa papira ili sa telefona, pa „Vrati sa kapije“.</p>
<p class="muted">Ovaj deo sam ne otvara ništa. Ne šalji ga mejlom zajedno sa drugim delom.</p>
<p><a href="/nalog/">Nazad na nalog</a></p></div>`)
}

func dateSR(unix int64) string { return time.Unix(unix, 0).Format("2.1.2006.") }

func plural(n int, one, few, many string) string {
	if n%10 == 1 && n%100 != 11 {
		return one
	}
	if n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14) {
		return few
	}
	return many
}

// userSiteView: what the account shows about one site (read-only).
func (g *Gateway) userSiteView(site string) string {
	var b strings.Builder
	addr := g.siteURL(site)
	label := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(addr, "https://"), "http://"), "/")
	fmt.Fprintf(&b, `<section class="box"><h2>%s</h2><p class="muted"><a href="%s" target="_blank" rel="noopener">Otvori sajt</a></p>`, esc(label), esc(addr))
	info := g.accountInfo(site)
	x, _ := g.accounts.Get(site)
	st := g.store.Get(site)
	now := time.Now().Unix()
	var notices []string

	// the account
	status := map[string]string{"trial": "Probni period", "active": "Odobren", "pending": "Čeka odobrenje", "blocked": "Uklonjen"}[info.Status]
	cls := "ok"
	switch info.State {
	case stPending:
		cls = "warn"
		notices = append(notices, "Nalog čeka odobrenje operatera; sajt se do tada ne prikazuje posetiocima.")
	case stSuspended:
		cls, status = "bad", status+", ugašen"
		notices = append(notices, "Period korišćenja je istekao i sajt je ugašen. Javi se operateru da ga produži.")
	case stBlocked:
		cls = "bad"
	case "grace":
		cls, status = "warn", status+", istekao (poček)"
		notices = append(notices, fmt.Sprintf("Period korišćenja je istekao; sajt se gasi %s ako se ne produži.", dateSR(info.OffAt)))
	}
	rok := "bez roka"
	if info.Until != 0 {
		d := int((info.Until - now) / 86400)
		if d >= 0 {
			rok = fmt.Sprintf("do %s (još %d %s)", dateSR(info.Until), d, plural(d, "dan", "dana", "dana"))
			if d <= 7 && info.State == stOK {
				notices = append(notices, fmt.Sprintf("Period korišćenja ističe za %d %s. Za produženje se javi operateru.", d, plural(d, "dan", "dana", "dana")))
			}
		} else {
			rok = "isteklo " + dateSR(info.Until)
		}
	}
	limit := g.store.maxBytes >> 20
	if x.MaxMB > 0 {
		limit = x.MaxMB
	}
	used := "još nije objavljen"
	if st != nil {
		used = fmt.Sprintf("%.1f MB od %d MB", float64(st.Manifest.TotalSize())/(1<<20), limit)
	}
	fmt.Fprintf(&b, `<div class="grid"><div class="cell"><b>Nalog</b><span class="%s">%s</span><br>Rok: %s<br>Prostor: %s</div>`, cls, esc(status), esc(rok), esc(used))

	// the site
	g.mu.RLock()
	online := g.owners[site] != nil
	ver := ""
	if o := g.owners[site]; o != nil {
		ver = o.version
	}
	latest := g.latest
	holders := 0
	for s := range g.sessions {
		if s.site != site && s.hasReplica(site) {
			holders++
		}
	}
	g.mu.RUnlock()
	conn := `<span class="ok">Moba je povezana</span>`
	if online && ver != "" {
		conn = `<span class="ok">Moba ` + esc(ver) + ` je povezana</span>`
		if latest != "" && newerVersion(latest, ver) {
			conn += `<br><span class="warn">Postoji novija verzija ` + esc(latest) + `; Moba je preuzima sama.</span>`
		}
	}
	if !online {
		conn = `<span class="warn">Moba trenutno nije povezana</span>`
	}
	// only on a computer: on a phone (touch, no mouse) there is no Moba to open
	conn += `<span class="pc-only"><br><a href="http://127.0.0.1:7777/" target="_blank" rel="noopener">Otvori Mobu</a> <span class="muted">(radi na računaru gde je Moba)</span></span>`
	last := "—"
	if st != nil {
		last = time.Unix(0, st.Manifest.Version).Format("2.1.2006. u 15:04")
	}
	copies := fmt.Sprintf("%d na mreži", holders)
	if want := g.copyGoals.Get(site); want > 0 {
		copies += fmt.Sprintf(" (cilj %d)", want)
	}
	if st != nil && isPrivate(st.Manifest) {
		copies = "privatan sajt, bez kopija"
	}
	fmt.Fprintf(&b, `<div class="cell"><b>Sajt</b>%s<br>Poslednja objava: %s<br>Kopije kod komšija: %s</div>`, conn, esc(last), esc(copies))

	// messages waiting for the owner's computer (the gateway cannot read them)
	waiting := 0
	if es, err := os.ReadDir(g.inboxDir(site)); err == nil {
		for _, e := range es {
			if strings.HasSuffix(e.Name(), ".msg") {
				waiting++
			}
		}
	}
	msg := "nema poruka na čekanju"
	if waiting > 0 {
		msg = fmt.Sprintf("%d %s čeka da se Moba poveže", waiting, plural(waiting, "poruka", "poruke", "poruka"))
	}
	fmt.Fprintf(&b, `<div class="cell"><b>Poruke</b>%s<br><span class="muted">Poruke su šifrovane za tvoj računar; čitaš ih u Mobi.</span></div></div>`, esc(msg))

	// custom domain
	if e, ok := g.domains.BySite(site); ok && e.State != "ok" && e.Err != "" {
		notices = append(notices, "Sopstveni domen "+e.Domain+": "+e.Err)
	}
	if len(notices) > 0 {
		b.WriteString("<h3>Obaveštenja</h3>")
		for _, n := range notices {
			b.WriteString(`<div class="notice">` + esc(n) + `</div>`)
		}
	}

	// statistics
	rep := g.ownerStats.Report(site, 30)
	total, max := 0, 1
	for _, d := range rep.Days {
		total += d.Views
		if d.Views > max {
			max = d.Views
		}
	}
	fmt.Fprintf(&b, `<h3>Posete u poslednjih 30 dana: %d</h3><div class="bars" role="img" aria-label="Posete po danima">`, total)
	for _, d := range rep.Days {
		fmt.Fprintf(&b, `<i style="height:%d%%" title="%s: %d"></i>`, d.Views*100/max, esc(d.Day), d.Views)
	}
	b.WriteString(`</div>`)
	if len(rep.Days) > 0 {
		first := rep.Days[0].Day
		if t, err := time.Parse("2006-01-02", first); err == nil {
			first = t.Format("2.1.")
		}
		fmt.Fprintf(&b, `<div class="days"><span>%s</span><span>danas</span></div>`, esc(first))
	}
	if len(rep.Pages) > 0 {
		b.WriteString(`<h3>Najposećenije stranice (30 dana)</h3><ul class="pages">`)
		for i, kv := range rep.Pages {
			if i == 5 {
				break
			}
			name := pageTitle(st, kv.K)
			if name == "" && (kv.K == "/" || kv.K == "") {
				name = "Početna strana"
			}
			if name == "" {
				name = kv.K
			}
			fmt.Fprintf(&b, `<li><b>%s</b> <span class="muted">%s</span> <span class="n">%d %s</span></li>`, esc(name), esc(kv.K), kv.N, plural(kv.N, "poseta", "posete", "poseta"))
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(`</section>`)
	return b.String()
}

func (g *Gateway) userDashboard(w http.ResponseWriter, a *UserAccount, linked bool) {
	var b strings.Builder
	if linked {
		b.WriteString(`<p class="msg">Sajt je povezan sa nalogom. Možeš da se vratiš u Mobu; kartica „Nalog na sajtu kapije“ se sama osveži.</p>`)
	}
	for _, s := range a.Sites {
		if _, ok := g.accounts.Get(s); !ok {
			continue // removed from the gateway
		}
		b.WriteString(g.userSiteView(s))
	}
	b.WriteString(g.shareBoxes(a))
	if b.Len() == 0 {
		b.WriteString(`<div class="box"><p>Na ovom nalogu trenutno nema sajtova.</p></div>`)
	}
	g.mu.RLock()
	latest := g.latest
	g.mu.RUnlock()
	b.WriteString(`<div class="box"><h2>Program Moba</h2>`)
	if latest != "" {
		// the public download addresses (0.13.32): for Windows the setup, for
		// macOS and Linux the download page; earlier this was the panels' link to Moba.exe
		fmt.Fprintf(&b, `<p>Najnovija verzija: <b>%s</b>. <a href="/preuzmi/MobaSetup.exe" download>Preuzmi za Windows</a> (MobaSetup.exe) · <a href="/pristup.html#preuzimanje">macOS i Linux</a>.`, esc(latest))
		b.WriteString(` Kad stigne nova verzija, Moba to javi u panelu i ponudi preuzimanje.</p>`)
	}
	b.WriteString(`<p class="muted">Sva podešavanja sajta, poruke i objave su u Mobi na tvom računaru. Ovaj nalog služi samo za pregled.</p></div>`)
	sec := `<p>Lozinku menjaš u Mobi (kartica „Nalog na sajtu“) ili preko <a href="/nalog/zaboravljena">zaboravljene lozinke</a>. Posle promene odjavljuješ se svuda.</p>`
	if via := a.via(); len(via) > 0 {
		names := make([]string, len(via))
		for i, v := range via {
			names[i] = oauthProviders[v].Label + "-a"
		}
		if a.hasPassword() {
			sec = `<p>Prijavljuješ se lozinkom ili preko ` + esc(strings.Join(names, " ili ")) + `.</p>` + sec
		} else {
			sec = `<p>Nalog nema lozinku; prijavljuješ se preko ` + esc(strings.Join(names, " ili ")) + `. Lozinku možeš da dodaš u Mobi ili preko <a href="/nalog/zaboravljena">zaboravljene lozinke</a>, ako želiš i prijavu mejlom.</p>`
		}
	}
	b.WriteString(`<div class="box"><h2>Bezbednost naloga</h2>` + sec + `
<form method="post" action="/nalog/odjava-svuda"><button class="sec" type="submit">Odjavi me sa svih uređaja</button></form></div>`)
	header := `<span>Prijavljen si kao <b>` + esc(a.Email) + `</b></span><form method="post" action="/nalog/odjava"><button class="sec" type="submit">Odjava</button></form>`
	g.userPage(w, http.StatusOK, "Moj nalog", header, b.String())
}

// hintCookie "moba_prijava=1": no secret, only so the website's header can say
// "Moj nalog" instead of "Prijava" (the session cookie itself is HttpOnly).
func (g *Gateway) hintCookie(w http.ResponseWriter, on bool) {
	c := &http.Cookie{Name: "moba_prijava", Value: "1", Path: "/", MaxAge: int(userSessionTTL / time.Second), Secure: strings.HasPrefix(g.getBase(), "https://"), SameSite: http.SameSiteLaxMode} // #nosec G124 -- Secure je uključen kad kapija radi preko https; HttpOnly i SameSite su postavljeni
	if !on {
		c.Value, c.MaxAge = "", -1
	}
	http.SetCookie(w, c)
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// pageTitle: the <title> of a page of the site (from the gateway's copy), "" if unknown.
func pageTitle(st *StoredSite, p string) string {
	if st == nil {
		return ""
	}
	return titleOfPage(p, func(rel string) (io.ReadCloser, bool) {
		if _, ok := st.Manifest.Files[rel]; !ok {
			return nil, false
		}
		f, err := os.Open(filepath.Join(st.Dir, "files", filepath.FromSlash(rel)))
		return f, err == nil
	})
}

// titleOfPage: the <title> of the page an address shows ("" if none); open
// gives the site file (false when there is no such file).
func titleOfPage(p string, open func(rel string) (io.ReadCloser, bool)) string {
	rel := strings.TrimPrefix(p, "/")
	if !validPath(strings.TrimSuffix(rel, "/")) && rel != "" {
		return ""
	}
	cands := []string{rel}
	if rel == "" || strings.HasSuffix(rel, "/") {
		cands = []string{rel + "index.html"}
	} else if path.Ext(rel) == "" {
		cands = append(cands, rel+".html", rel+"/index.html")
	}
	for _, c := range cands {
		f, ok := open(c)
		if !ok {
			continue
		}
		head := make([]byte, 32<<10)
		n, _ := io.ReadFull(f, head)
		f.Close()
		if m := titleRe.FindSubmatch(head[:n]); m != nil {
			t := strings.Join(strings.Fields(html.UnescapeString(string(m[1]))), " ")
			if r := []rune(t); len(r) > 80 {
				t = string(r[:80]) + "…"
			}
			return t
		}
		return ""
	}
	return ""
}
