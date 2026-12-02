package main

// The gateway's health for outside monitoring (0.28.0): /_moba/zdravlje says
// only "ok" (200) or "problem" (503), so a keyword monitor (UptimeRobot, every
// 5 minutes) warns the operator long before the morning check. The reasons are
// not public; the management's health card shows them. A problem is:
//   - the disk is getting full (less than 15% free; publishing stops later)
//   - the main domain's certificate expires in less than a week
//   - the nightly backup failed, is missing or is older than 30 hours

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// healthCertAddr: where Caddy answers on this server; healthCertHost: the name
// asked for ("" = the gateway's main domain). The self-test points both elsewhere.
var (
	healthCertAddr = "127.0.0.1:443"
	healthCertHost = ""
)

var healthCert struct {
	sync.Mutex
	at   time.Time
	days int
	ok   bool
}

// certDays: days until the main domain's certificate expires, checked at most every hour.
func (g *Gateway) certDays() (int, bool) {
	healthCert.Lock()
	defer healthCert.Unlock()
	if !healthCert.at.IsZero() && time.Since(healthCert.at) < time.Hour {
		return healthCert.days, healthCert.ok
	}
	healthCert.at, healthCert.ok = time.Now(), false
	host := healthCertHost
	if u, err := url.Parse(g.getBase()); err == nil && host == "" {
		host = u.Hostname()
	}
	if host == "" || host == "localhost" || net.ParseIP(host) != nil {
		return 0, false
	}
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", healthCertAddr,
		&tls.Config{ServerName: host, InsecureSkipVerify: true}) // #nosec G402 -- čita se samo datum isteka sopstvenog sertifikata
	if err != nil {
		return 0, false // Caddy does not answer: the uptime monitor sees that anyway
	}
	defer conn.Close()
	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return 0, false
	}
	healthCert.days, healthCert.ok = int(time.Until(certs[0].NotAfter).Hours()/24), true
	return healthCert.days, true
}

// healthProblems: the keys of what is wrong now (empty: all is well).
func (g *Gateway) healthProblems(now time.Time) []string {
	rows, _ := g.healthReport(now)
	var out []string
	for _, r := range rows {
		switch {
		case r.Key == "disk" && r.State != "ok",
			r.Key == "sertifikat" && r.State == "bad",
			r.Key == "kopija" && r.State == "bad":
			out = append(out, r.Key)
		}
	}
	return out
}

// GET/HEAD /_moba/zdravlje
func (g *Gateway) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if len(g.healthProblems(time.Now())) > 0 {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("problem\n"))
		return
	}
	w.Write([]byte("ok\n"))
}
