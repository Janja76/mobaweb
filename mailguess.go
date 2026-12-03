package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The e-mail wizard (0.30.0): from the owner's address it recognises the
// provider (a known list, then the domain's MX records, then trying the usual
// server names), fills in the server and the port, and says how to get the
// password the provider wants (most want an app password, not the usual one).

type MailGuess struct {
	Found    bool   `json:"found"`
	Provider string `json:"provider,omitempty"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	User     string `json:"user,omitempty"`
	AppPass  bool   `json:"app_pass,omitempty"` // the provider wants an app password
	Link     string `json:"link,omitempty"`     // where that password is made
	Help     string `json:"help,omitempty"`
	Blocked  bool   `json:"blocked,omitempty"` // the provider does not let programs send with a password
	Probed   bool   `json:"probed,omitempty"`  // found by trying the server, not from the list
}

type mailProvider struct {
	domains  []string
	name     string
	host     string
	port     int
	appPass  bool
	blocked  bool
	link     string
	helpSr   string
	helpEn   string
	mxSuffix []string // the provider's MX hosts (for addresses on one's own domain)
}

var gmailHelpSr = "Gmail ne prima tvoju običnu lozinku. U Google nalogu uključi „Potvrdu u dva koraka“, pa otvori stranicu za lozinke aplikacija, napravi jednu (ime npr. „Moba“) i ovde upiši tih 16 slova."
var gmailHelpEn = "Gmail does not take your usual password. Turn on 2-Step Verification in your Google account, then open the app passwords page, make one (name it e.g. “Moba”) and type those 16 letters here."

var zohoHelpSr = "Ako imaš uključenu potvrdu u dva koraka, napravi lozinku aplikacije u Zoho nalogu (Security → App Passwords); inače je to tvoja obična lozinka."
var zohoHelpEn = "If two-factor sign-in is on, make an app password in your Zoho account (Security → App Passwords); otherwise it is your usual password."

var mailProviders = []mailProvider{
	{domains: []string{"gmail.com", "googlemail.com"}, name: "Gmail", host: "smtp.gmail.com", port: 587, appPass: true,
		link: "https://myaccount.google.com/apppasswords", helpSr: gmailHelpSr, helpEn: gmailHelpEn, mxSuffix: []string{".google.com", ".googlemail.com"}},
	{domains: []string{"outlook.com", "hotmail.com", "live.com", "msn.com", "outlook.rs", "hotmail.rs", "live.rs"}, name: "Outlook / Hotmail", blocked: true,
		helpSr: "Microsoft od septembra 2024. ne dozvoljava programima da šalju mejl sa Outlook i Hotmail naloga lozinkom, ni lozinkom aplikacije. Za slanje koristi drugi nalog (npr. Gmail); obaveštenja i dalje mogu da stižu na ovu adresu: upiši je u „Šalji na adresu“.",
		helpEn: "Since September 2024 Microsoft does not let programs send mail from Outlook and Hotmail accounts with a password, not even an app password. Use another account for sending (e.g. Gmail); notices can still come to this address: type it in “Send to”."},
	{domains: []string{"yahoo.com", "ymail.com", "rocketmail.com", "yahoo.co.uk", "yahoo.de", "yahoo.fr", "yahoo.it"}, name: "Yahoo", host: "smtp.mail.yahoo.com", port: 465, appPass: true,
		link:   "https://login.yahoo.com/account/security",
		helpSr: "Yahoo traži lozinku aplikacije: Yahoo nalog → Bezbednost naloga → „Generiši lozinku aplikacije“ (ime npr. „Moba“), pa je ovde upiši.",
		helpEn: "Yahoo wants an app password: Yahoo account → Account security → “Generate app password” (name it e.g. “Moba”), then type it here.", mxSuffix: []string{".yahoodns.net"}},
	{domains: []string{"icloud.com", "me.com", "mac.com"}, name: "iCloud", host: "smtp.mail.me.com", port: 587, appPass: true,
		link:   "https://account.apple.com",
		helpSr: "iCloud traži lozinku za aplikaciju: Apple nalog → Prijava i bezbednost → Lozinke za aplikacije → „+“ (ime npr. „Moba“), pa je ovde upiši.",
		helpEn: "iCloud wants an app-specific password: Apple Account → Sign-In and Security → App-Specific Passwords → “+” (name it e.g. “Moba”), then type it here."},
	{domains: []string{"gmx.com", "gmx.net", "gmx.de", "gmx.at", "gmx.ch"}, name: "GMX", host: "mail.gmx.net", port: 587,
		helpSr: "U GMX podešavanjima (E-mail → POP3 i IMAP) uključi pristup preko POP3/IMAP, bez toga slanje ne radi. Lozinka je tvoja obična lozinka za GMX.",
		helpEn: "In the GMX settings (E-mail → POP3 & IMAP) turn on POP3/IMAP access; sending does not work without it. The password is your usual GMX password."},
	{domains: []string{"zoho.eu", "zohomail.eu"}, name: "Zoho Mail", host: "smtp.zoho.eu", port: 465, helpSr: zohoHelpSr, helpEn: zohoHelpEn, mxSuffix: []string{".zoho.eu"}},
	{domains: []string{"zoho.com", "zohomail.com"}, name: "Zoho Mail", host: "smtp.zoho.com", port: 465, helpSr: zohoHelpSr, helpEn: zohoHelpEn, mxSuffix: []string{".zoho.com"}},
	{domains: []string{"yandex.com", "yandex.ru", "ya.ru"}, name: "Yandex", host: "smtp.yandex.com", port: 465, appPass: true,
		link:   "https://id.yandex.com/security/app-passwords",
		helpSr: "Yandex traži lozinku aplikacije (Yandex ID → Bezbednost → Lozinke aplikacija → Pošta), pa je ovde upiši.",
		helpEn: "Yandex wants an app password (Yandex ID → Security → App passwords → Mail), then type it here."},
	{domains: []string{"proton.me", "protonmail.com", "protonmail.ch", "pm.me"}, name: "Proton Mail", blocked: true,
		helpSr: "Proton Mail šalje mejl iz programa samo preko svog programa Proton Mail Bridge (plaćeni paket). Za slanje koristi drugi nalog (npr. Gmail); obaveštenja mogu da stižu na ovu adresu: upiši je u „Šalji na adresu“.",
		helpEn: "Proton Mail sends from other programs only through its Proton Mail Bridge (a paid plan). Use another account for sending (e.g. Gmail); notices can still come to this address: type it in “Send to”."},
}

// Microsoft 365 for companies (address on the company's domain, MX at Microsoft)
var m365 = mailProvider{name: "Microsoft 365", host: "smtp.office365.com", port: 587, mxSuffix: []string{".protection.outlook.com", ".mail.protection.outlook.com"},
	helpSr: "Ovo je Microsoft 365 nalog firme. Slanje lozinkom radi samo ako je administrator za ovaj nalog dozvolio „Authenticated SMTP“, a Microsoft to postepeno gasi. Pošalji probni mejl; ako ne prođe, za slanje koristi drugi nalog (npr. Gmail).",
	helpEn: "This is a company Microsoft 365 account. Sending with a password only works if the administrator allowed “Authenticated SMTP” for it, and Microsoft is switching this off. Send a test mail; if it fails, use another account for sending (e.g. Gmail)."}

// lookupMX and probeSMTP are variables for the tests.
var lookupMX = func(ctx context.Context, domain string) ([]*net.MX, error) {
	return net.DefaultResolver.LookupMX(ctx, domain)
}
var probeSMTP = probeSMTPServer

func (p mailProvider) guess(addr string, help bool) MailGuess {
	g := MailGuess{Found: true, Provider: p.name, Host: p.host, Port: p.port, User: addr, AppPass: p.appPass, Link: p.link, Blocked: p.blocked}
	if help {
		g.Help = tr(p.helpSr, p.helpEn)
	}
	if p.blocked {
		g.Host, g.Port, g.User = "", 0, ""
	}
	return g
}

func guessMail(addr string) MailGuess {
	a, err := mail.ParseAddress(strings.TrimSpace(addr))
	if err != nil || !strings.Contains(a.Address, "@") {
		return MailGuess{Help: tr("Upiši celu adresu, npr. ime@gmail.com.", "Type the whole address, e.g. name@gmail.com.")}
	}
	email := strings.ToLower(a.Address)
	domain := email[strings.LastIndex(email, "@")+1:]
	for _, p := range mailProviders {
		for _, d := range p.domains {
			if d == domain {
				return p.guess(email, true)
			}
		}
	}
	// the address is on its own domain: who receives its mail says who sends it
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mxs, _ := lookupMX(ctx, domain)
	var mxHosts []string
	for _, mx := range mxs {
		h := strings.ToLower(strings.TrimSuffix(mx.Host, "."))
		mxHosts = append(mxHosts, h)
		for _, p := range append(append([]mailProvider{}, mailProviders...), m365) {
			for _, s := range p.mxSuffix {
				if strings.HasSuffix(h, s) {
					g := p.guess(email, true)
					if p.name == "Gmail" {
						g.Provider = "Google Workspace (Gmail)"
					}
					return g
				}
			}
		}
	}
	// hosting (cPanel and the like): try the usual names, the first that answers wins
	cands := []string{"mail." + domain, "smtp." + domain}
	for i, h := range mxHosts {
		if i < 2 && !contains(cands, h) {
			cands = append(cands, h)
		}
	}
	type try struct {
		host string
		port int
	}
	var tries []try
	for _, h := range cands {
		tries = append(tries, try{h, 587}, try{h, 465})
	}
	ok := make([]bool, len(tries))
	var wg sync.WaitGroup
	for i, t := range tries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok[i] = probeSMTP(t.host, t.port)
		}()
	}
	wg.Wait()
	for i, t := range tries {
		if ok[i] {
			return MailGuess{Found: true, Probed: true, Provider: domain, Host: t.host, Port: t.port, User: email,
				Help: tr("Server je pronađen ("+t.host+", port "+strconv.Itoa(t.port)+"). Korisnik je obično cela adresa, a lozinka ona za ovaj mejl nalog (kod hostinga: lozinka naloga iz cPanela ili od onoga ko ti je otvorio mejl).",
					"Found the server ("+t.host+", port "+strconv.Itoa(t.port)+"). The user is usually the whole address, and the password the one for this mailbox (with hosting: the mailbox password from cPanel or from whoever set up the mail).")}
		}
	}
	return MailGuess{User: email, Help: tr("Nisam prepoznao provajdera za "+domain+". Upiši SMTP server i port iz uputstva tvog provajdera (često mail."+domain+" i port 587).",
		"I did not recognise the provider of "+domain+". Type the SMTP server and port from your provider's instructions (often mail."+domain+" and port 587).")}
}

// probeSMTPServer: the server answers and gives an encrypted connection with a
// certificate for this very name (what sending needs).
func probeSMTPServer(host string, port int) bool {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	d := &net.Dialer{Timeout: 4 * time.Second}
	cfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if port == 465 {
		c, err := tls.DialWithDialer(d, "tcp", addr, cfg)
		if err != nil {
			return false
		}
		c.Close()
		return true
	}
	conn, err := d.Dial("tcp", addr)
	if err != nil {
		return false
	}
	conn.SetDeadline(time.Now().Add(6 * time.Second))
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return false
	}
	defer c.Close()
	if err := c.Hello("localhost"); err != nil {
		return false
	}
	if ok, _ := c.Extension("STARTTLS"); !ok {
		return false
	}
	return c.StartTLS(cfg) == nil
}

// mailErrText: what a failed test mail means, in words the owner can act on.
func mailErrText(err error, m MailSettings) string {
	e := err.Error()
	le := strings.ToLower(e)
	host := strings.ToLower(m.Host)
	switch {
	case strings.Contains(le, "5.7.139") || strings.Contains(le, "basic authentication is disabled") || strings.Contains(le, "smtpclientauthentication is disabled"):
		return tr("Microsoft ne dozvoljava slanje lozinkom za ovaj nalog. Za slanje koristi drugi nalog (npr. Gmail).", "Microsoft does not allow sending with a password for this account. Use another account for sending (e.g. Gmail).")
	case strings.Contains(le, "application-specific password") || strings.Contains(le, "5.7.9") || strings.Contains(le, "534"):
		return tr("Server traži lozinku aplikacije, ne tvoju običnu lozinku. Klikni „Podesi“ gore za uputstvo.", "The server wants an app password, not your usual password. Click “Set up” above for how.")
	case strings.Contains(le, "535") || strings.Contains(le, "5.7.8") || strings.Contains(le, "authentication failed") || strings.Contains(le, "not accepted") || strings.Contains(le, "invalid credentials"):
		if strings.Contains(host, "gmail") {
			return tr("Gmail nije prihvatio korisnika i lozinku. Treba lozinka aplikacije (16 slova), ne obična lozinka, a korisnik je cela adresa.", "Gmail did not accept the user and password. It needs an app password (16 letters), not the usual password, and the user is the whole address.")
		}
		return tr("Server nije prihvatio korisnika i lozinku. Korisnik je obično cela adresa; mnogi provajderi traže lozinku aplikacije.", "The server did not accept the user and password. The user is usually the whole address; many providers want an app password.")
	case strings.Contains(le, "x509") || strings.Contains(le, "certificate"):
		return tr("Sertifikat servera ne odgovara imenu „"+m.Host+"“. Upiši ime servera koje daje tvoj provajder (kod hostinga često ime servera, a ne mail.tvojdomen).", "The server's certificate does not match the name “"+m.Host+"”. Type the server name your provider gives (with hosting often the server's own name, not mail.yourdomain).")
	case strings.Contains(le, "no such host"):
		return tr("Server „"+m.Host+"“ ne postoji. Proveri ime servera.", "The server “"+m.Host+"” does not exist. Check its name.")
	case strings.Contains(le, "timeout") || strings.Contains(le, "refused") || strings.Contains(le, "ne odgovara") || strings.Contains(le, "unreachable"):
		other := 465
		if m.Port == 465 {
			other = 587
		}
		return tr("Server „"+m.Host+"“ ne odgovara na portu "+strconv.Itoa(m.Port)+". Probaj port "+strconv.Itoa(other)+".", "The server “"+m.Host+"” does not answer on port "+strconv.Itoa(m.Port)+". Try port "+strconv.Itoa(other)+".")
	}
	return e
}

// apiMailGuess: POST {email} → what the wizard fills in.
func (n *Node) apiMailGuess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	writeJSON(w, guessMail(req.Email))
}
