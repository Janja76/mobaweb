package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Email to the operator: messages from the website (access requests, questions,
// abuse reports), new accounts, and trials refused because of the per-address
// limit. Uses the operator's own mail account (SMTP), like the notices Moba
// sends to site owners. The password stays on the server and is not part of
// backups.

type NotifyConf struct {
	Enabled   bool   `json:"enabled"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	Pass      string `json:"pass,omitempty"`
	To        string `json:"to"`
	OnContact bool   `json:"on_contact"` // poruke sa sajta
	OnAccount bool   `json:"on_account"` // novi nalozi i odbijeni probni nalozi
}

type notifier struct {
	mu   sync.Mutex
	path string
	c    NotifyConf
	seen map[string]time.Time // address → last "limit" notice (one a day)
}

func openNotifier(dataDir string) *notifier {
	n := &notifier{path: filepath.Join(dataDir, "notify.json"), seen: map[string]time.Time{}}
	n.c = NotifyConf{Port: 587, OnContact: true, OnAccount: true}
	if b, err := os.ReadFile(n.path); err == nil {
		json.Unmarshal(b, &n.c)
	}
	return n
}

func (n *notifier) get() NotifyConf {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.c
}

func (n *notifier) mailSettings(c NotifyConf) MailSettings {
	return MailSettings{Enabled: true, Host: c.Host, Port: c.Port, User: c.User, Pass: c.Pass, To: c.To}
}

// send happens in the background; a failure is logged, never shown to visitors.
func (g *Gateway) mailOperator(kind, subject, body, replyTo string) {
	c := g.notify.get()
	if !c.Enabled || c.Host == "" || c.To == "" || (kind == "contact" && !c.OnContact) || (kind == "account" && !c.OnAccount) {
		return
	}
	if _, err := mail.ParseAddress(replyTo); err != nil {
		replyTo = ""
	}
	go func() {
		defer guard("mejl operateru")
		if err := sendMail(g.notify.mailSettings(c), subject, body, replyTo); err != nil {
			g.sec.audit("", "mejl nije poslat", err.Error())
		}
	}()
}

func (g *Gateway) contactMail(x Contact) {
	kind := map[string]string{"access": "zahtev za pristup", "question": "pitanje", "abuse": "PRIJAVA ZLOUPOTREBE"}[x.Kind]
	body := fmt.Sprintf("Vrsta: %s\nIme: %s\nKontakt: %s\nJezik: %s\n\n%s\n\n—\nSve poruke: %s/_moba/admin (Poruke)\n",
		kind, x.Name, x.Contact, map[bool]string{true: "engleski", false: "srpski"}[x.Lang == "en"], x.Message, g.getBase())
	g.mailOperator("contact", "Moba: "+kind+" ("+clip(x.Name, 40)+")", body, x.Contact)
}

func (g *Gateway) newAccount(x Account) {
	what := "novi probni nalog"
	if x.Status == accPending {
		what = "novi nalog čeka odobrenje"
	}
	body := fmt.Sprintf("%s\nSajt: %s\nAdresa: %s\n%s\n\n—\nUpravljanje: %s/_moba/admin (Sajtovi)\n", what, x.Site, x.IP, x.Note, g.getBase())
	g.mailOperator("account", "Moba: "+what, body, "")
}

// limitRefused: a trial was refused because of the per-address limit. The
// operator sees it in Messages (once a day per address) and can add an
// exception for that address under Rules — typical for a school.
func (g *Gateway) limitRefused(e *ipLimitError) {
	g.notify.mu.Lock()
	last := g.notify.seen[e.ip]
	fresh := time.Since(last) > 24*time.Hour
	if fresh {
		g.notify.seen[e.ip] = time.Now()
	}
	g.notify.mu.Unlock()
	if !fresh {
		return
	}
	msg := fmt.Sprintf("Sa adrese %s je odbijen nov probni nalog: sa nje je već otvoreno %d u poslednjih 30 dana.\nAko je to škola ili firma u kojoj više ljudi deli jednu adresu, dodaj izuzetak u Pravilima (npr. %s = 40).", e.ip, e.n, e.ip)
	x := Contact{ID: fmt.Sprintf("s%x", time.Now().UnixNano()), Time: time.Now().Unix(), Kind: "system", Name: "Kapija", Message: msg, IP: e.ip}
	g.contacts.Add(x)
	g.mailOperator("account", "Moba: odbijen probni nalog ("+e.ip+")", msg+"\n\n—\n"+g.getBase()+"/_moba/admin\n", "")
}

// ---------- admin ----------

func (g *Gateway) adminNotify(w http.ResponseWriter, r *http.Request, test bool) {
	if r.Method == http.MethodGet {
		c := g.notify.get()
		has := c.Pass != ""
		c.Pass = ""
		writeJSON(w, map[string]any{"conf": c, "has_pass": has})
		return
	}
	var c NotifyConf
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&c) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	c.Host, c.User, c.To = strings.TrimSpace(c.Host), strings.TrimSpace(c.User), strings.TrimSpace(c.To)
	if c.Port == 0 {
		c.Port = 587
	}
	g.notify.mu.Lock()
	if c.Pass == "" {
		c.Pass = g.notify.c.Pass // empty field = keep the saved password
	}
	g.notify.mu.Unlock()
	if c.Enabled || test {
		if c.Host == "" || c.Port < 1 || c.Port > 65535 {
			http.Error(w, "upiši SMTP server i port", http.StatusBadRequest)
			return
		}
		if _, err := mail.ParseAddress(c.To); err != nil {
			http.Error(w, "adresa primaoca nije ispravna", http.StatusBadRequest)
			return
		}
	}
	if test {
		err := sendMail(g.notify.mailSettings(c), "Moba: probni mejl sa kapije", "Obaveštenja sa kapije "+g.getBase()+" stižu na ovu adresu.\n", "")
		if err != nil {
			http.Error(w, "mejl nije poslat: "+err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	g.notify.mu.Lock()
	g.notify.c = c
	err := writeJSONFile(g.notify.path, c)
	g.notify.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	g.sec.audit(g.clientIP(r), "obaveštenja mejlom izmenjena", "")
	writeJSON(w, map[string]any{"ok": true})
}

// notifyOperatorDirect sends one mail to the operator right now, with the mail
// settings of the gateway (notify.json in its data folder). Used by the daily
// server check (moba-nadzor), so it works also when the gateway itself is down.
func notifyOperatorDirect(dataDir, subject, body string) error {
	if err := notifyConfigured(dataDir); err != nil {
		return err
	}
	n := openNotifier(dataDir)
	return sendAlertMail(n.mailSettings(n.get()), subject, body)
}

func notifyConfigured(dataDir string) error {
	c := openNotifier(dataDir).get()
	if !c.Enabled || c.Host == "" || c.To == "" {
		return errors.New("slanje mejla operateru nije podešeno (Upravljanje kapijom → Obaveštenja mejlom)")
	}
	return nil
}
