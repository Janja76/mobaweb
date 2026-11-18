package main

import (
	"bytes"
	"crypto/tls"
	"encoding/csv"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// MailSettings: optional e-mail notification for new form messages.
// Works with any SMTP server (e.g. Gmail with an app password: smtp.gmail.com:587).
type MailSettings struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	User    string `json:"user"`
	Pass    string `json:"pass,omitempty"`
	To      string `json:"to"`
	From    string `json:"-"` // set: sender (mail to users of the gateway's site goes from the operator's address)
}

// publicSettings is what the panel may see: never the SMTP password.
func (n *Node) publicSettings() map[string]any {
	s := n.settings // caller holds n.mu
	m := s.Mail
	return map[string]any{
		"site_dir": s.SiteDir, "name": s.Name, "replicate": s.Replicate, "replica_mb": s.ReplicaMB,
		"gateway": s.Gateway, "last_backup": s.LastBackup, "unpublished": s.Unpublished, "city": s.City, "active_dir": s.ActiveDir != "", "auto_publish": s.AutoPublish, "preview": s.Preview, "private": s.Private != nil, "domain": s.Domain, "optimize_images": !s.NoOptimizeImages, "expire": s.Expire, "copy_goal": s.CopyGoal, "tour_done": s.TourDone, "access_link": s.AccessLink, "scheduled": s.Scheduled, "auto": n.auto,
		"mail": map[string]any{"enabled": m.Enabled, "host": m.Host, "port": m.Port, "user": m.User,
			"to": m.To, "pass_set": m.Pass != ""},
	}
}

func (n *Node) SetMail(in MailSettings) error {
	in.Host = strings.TrimSpace(in.Host)
	in.User = strings.TrimSpace(in.User)
	in.To = strings.TrimSpace(in.To)
	if in.Enabled {
		if in.Host == "" || in.To == "" {
			return errors.New("upiši SMTP server i adresu na koju stižu obaveštenja")
		}
		if _, err := mail.ParseAddress(in.To); err != nil {
			return errors.New("adresa primaoca nije ispravna")
		}
	}
	if in.Port == 0 {
		in.Port = 587
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if in.Pass == "" {
		in.Pass = n.settings.Mail.Pass // empty field = keep the saved password
	}
	n.settings.Mail = in
	n.saveSettings()
	return nil
}

func (n *Node) notifyMail(s Submission) {
	defer guard("mejl obaveštenje")
	n.mu.Lock()
	m := n.settings.Mail
	name := n.settings.Name
	n.mu.Unlock()
	if !m.Enabled || m.Host == "" || m.To == "" {
		return
	}
	if err := sendSubmissionMail(m, name, s); err != nil {
		n.logf("mejl obaveštenje nije poslato: %v", err)
	}
}

func sendSubmissionMail(m MailSettings, siteName string, s Submission) error {
	if siteName == "" {
		siteName = s.Site
	}
	var body strings.Builder
	fmt.Fprintf(&body, "Nova poruka sa sajta %s\n", siteName)
	fmt.Fprintf(&body, "Forma: %s\n", s.Form)
	if s.Page != "" {
		fmt.Fprintf(&body, "Strana: %s\n", s.Page)
	}
	fmt.Fprintf(&body, "Vreme: %s\n\n", time.Unix(s.Time, 0).Format("02.01.2006. 15:04"))
	keys := make([]string, 0, len(s.Fields))
	for k := range s.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	replyTo := ""
	for _, k := range keys {
		v := strings.Join(s.Fields[k], ", ")
		fmt.Fprintf(&body, "%s:\n%s\n\n", k, v)
		if replyTo == "" && strings.Contains(strings.ToLower(k), "mail") {
			if a, err := mail.ParseAddress(strings.TrimSpace(v)); err == nil {
				replyTo = a.Address
			}
		}
	}
	body.WriteString("--\nPoslato iz Mobe. Sve poruke su i u panelu.\n")
	subject := fmt.Sprintf("Nova poruka sa sajta (%s)", s.Form)
	return sendMail(m, subject, body.String(), replyTo)
}

func sendMail(m MailSettings, subject, body, replyTo string) error {
	from := m.From
	if from == "" {
		from = m.User
		if _, err := mail.ParseAddress(from); err != nil {
			from = m.To
		}
	}
	var msg bytes.Buffer
	fmt.Fprintf(&msg, "From: Moba <%s>\r\n", from)
	fmt.Fprintf(&msg, "To: %s\r\n", m.To)
	if replyTo != "" {
		fmt.Fprintf(&msg, "Reply-To: %s\r\n", replyTo)
	}
	fmt.Fprintf(&msg, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&msg, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	msg.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
	msg.WriteString(strings.ReplaceAll(body, "\n", "\r\n"))

	addr := net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	var auth smtp.Auth
	if m.User != "" {
		auth = smtp.PlainAuth("", m.User, m.Pass, m.Host)
	}
	if m.Port == 465 { // implicit TLS
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 20 * time.Second}, "tcp", addr, &tls.Config{ServerName: m.Host})
		if err != nil {
			return err
		}
		c, err := smtp.NewClient(conn, m.Host)
		if err != nil {
			return err
		}
		defer c.Close()
		if auth != nil {
			if err := c.Auth(auth); err != nil {
				return err
			}
		}
		if err := c.Mail(from); err != nil {
			return err
		}
		if err := c.Rcpt(m.To); err != nil {
			return err
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write(msg.Bytes()); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		return c.Quit()
	}
	// 587/25: smtp.SendMail upgrades with STARTTLS when the server offers it
	done := make(chan error, 1)
	go func() { done <- smtp.SendMail(addr, auth, from, []string{m.To}, msg.Bytes()) }()
	select {
	case err := <-done:
		return err
	case <-time.After(30 * time.Second):
		return errors.New("SMTP server ne odgovara")
	}
}

// ---------- CSV export (for Excel: UTF-8 BOM, semicolon separator) ----------

func (n *Node) apiMessagesCSV(w http.ResponseWriter, r *http.Request) {
	list, _ := n.msgs.List()
	keySet := map[string]bool{}
	for _, m := range list {
		for k := range m.Fields {
			keySet[k] = true
		}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="moba-poruke-%s.csv"`, time.Now().Format("2006-01-02")))
	w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	cw.Write(append([]string{"Vreme", "Forma", "Strana"}, keys...))
	for _, m := range list {
		row := []string{time.Unix(m.Time, 0).Format("02.01.2006 15:04"), m.Form, m.Page}
		for _, k := range keys {
			row = append(row, csvSafe(strings.Join(m.Fields[k], ", ")))
		}
		cw.Write(row)
	}
	cw.Flush()
}

// csvSafe stops spreadsheet formula injection from visitor-typed text.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
