package main

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestGuessMail(t *testing.T) {
	oldMX, oldProbe := lookupMX, probeSMTP
	defer func() { lookupMX, probeSMTP = oldMX, oldProbe }()
	mx := map[string][]*net.MX{
		"firma.rs":    {{Host: "aspmx.l.google.com.", Pref: 1}},
		"kancelar.rs": {{Host: "kancelar-rs.mail.protection.outlook.com.", Pref: 0}},
		"hosting.rs":  {{Host: "mx.hosting-firma.net.", Pref: 10}},
		"nista.rs":    nil,
	}
	lookupMX = func(_ context.Context, d string) ([]*net.MX, error) {
		if m, ok := mx[d]; ok {
			return m, nil
		}
		return nil, errors.New("nema")
	}
	answers := map[string]bool{"mail.hosting.rs:465": true, "mx.hosting-firma.net:587": true}
	var mu sync.Mutex
	var probed []string // the probes run at the same time
	probeSMTP = func(h string, p int) bool {
		k := net.JoinHostPort(h, strconv.Itoa(p))
		mu.Lock()
		probed = append(probed, k)
		mu.Unlock()
		return answers[k]
	}
	cases := []struct {
		in               string
		host             string
		port             int
		found, blocked   bool
		appPass, probedF bool
	}{
		{"Pera <Pera.Peric@Gmail.com>", "smtp.gmail.com", 587, true, false, true, false},
		{"ana@hotmail.com", "", 0, true, true, false, false},
		{"x@icloud.com", "smtp.mail.me.com", 587, true, false, true, false},
		{"y@zohomail.eu", "smtp.zoho.eu", 465, true, false, false, false},
		{"z@pm.me", "", 0, true, true, false, false},
		{"prodaja@firma.rs", "smtp.gmail.com", 587, true, false, true, false},
		{"sef@kancelar.rs", "smtp.office365.com", 587, true, false, false, false},
		// hosting: mail.<domain> on 465 is preferred to the MX host on 587 (the order of the names)
		{"info@hosting.rs", "mail.hosting.rs", 465, true, false, false, true},
		{"a@nista.rs", "", 0, false, false, false, false},
		{"nije adresa", "", 0, false, false, false, false},
	}
	for _, c := range cases {
		g := guessMail(c.in)
		if g.Host != c.host || g.Port != c.port || g.Found != c.found || g.Blocked != c.blocked || g.AppPass != c.appPass || g.Probed != c.probedF {
			t.Errorf("%s: %+v", c.in, g)
		}
		if g.Found && !g.Blocked && g.User != strings.ToLower(g.User) {
			t.Errorf("%s: user %q", c.in, g.User)
		}
		if g.Blocked && (g.User != "" || g.Host != "") {
			t.Errorf("%s: a blocked provider fills in nothing: %+v", c.in, g)
		}
		if g.Help == "" {
			t.Errorf("%s: no help text", c.in)
		}
	}
	if g := guessMail("Pera.Peric@Gmail.com"); g.User != "pera.peric@gmail.com" || !strings.HasPrefix(g.Link, "https://myaccount.google.com/") {
		t.Errorf("gmail user/link: %+v", g)
	}
	// a known provider is never probed (no network for gmail.com and the like)
	probed = nil
	guessMail("a@gmail.com")
	if len(probed) != 0 {
		t.Errorf("probed for gmail: %v", probed)
	}
}

func TestMailErrText(t *testing.T) {
	gm := MailSettings{Host: "smtp.gmail.com", Port: 587}
	cases := map[string]string{
		"535 5.7.8 Username and Password not accepted":                                              "lozinka aplikacije (16 slova)",
		"534 5.7.9 Application-specific password required":                                          "lozinku aplikacije",
		"535 5.7.139 Authentication unsuccessful, basic authentication is disabled":                 "Microsoft",
		"dial tcp 1.2.3.4:587: i/o timeout":                                                         "port 465",
		"tls: failed to verify certificate: x509: certificate is valid for a.b, not smtp.gmail.com": "Sertifikat",
		"dial tcp: lookup smtp.gmial.com: no such host":                                             "ne postoji",
	}
	for in, want := range cases {
		if got := mailErrText(errors.New(in), gm); !strings.Contains(got, want) {
			t.Errorf("%q → %q, want it to contain %q", in, got, want)
		}
	}
	if got := mailErrText(errors.New("dial tcp: i/o timeout"), MailSettings{Host: "x", Port: 465}); !strings.Contains(got, "port 587") {
		t.Errorf("465 timeout: %q", got)
	}
	if got := mailErrText(errors.New("nešto treće"), gm); got != "nešto treće" {
		t.Errorf("unknown error must stay as it is: %q", got)
	}
}

// a closed port is not a mail server
func TestProbeSMTPClosed(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	if probeSMTPServer("127.0.0.1", port) {
		t.Fatal("a closed port answered")
	}
}
