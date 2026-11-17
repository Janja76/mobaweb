package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// Custom domains, the part that helps the owner: what exactly is wrong in the
// DNS (in words a non-expert can act on), where at their DNS provider the
// records go, and later whether the domain and its https certificate still
// work. The owner's Moba turns problems into a notification and an email.

// ---------- lookups (replaceable in the self-test) ----------

func defaultLookupCNAME(host string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	c, err := net.DefaultResolver.LookupCNAME(ctx, host)
	c = strings.TrimSuffix(strings.ToLower(c), ".")
	if c == host {
		c = "" // no CNAME: the resolver answers with the name itself
	}
	return c, err
}

func defaultLookupIPs(host string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	var out []string
	for _, ip := range ips {
		if ip.IP.To4() != nil {
			out = append(out, ip.IP.String())
		}
	}
	return out, err
}

func defaultLookupNS(name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	ns, err := net.DefaultResolver.LookupNS(ctx, name)
	var out []string
	for _, n := range ns {
		out = append(out, strings.TrimSuffix(strings.ToLower(n.Host), "."))
	}
	return out, err
}

// defaultCertCheck: the certificate visitors get for host (verified the way a
// browser does).
func defaultCertCheck(host string) (until int64, issuer string, err error) {
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 8 * time.Second}, "tcp", net.JoinHostPort(host, "443"), &tls.Config{ServerName: host})
	if err != nil {
		return 0, "", err
	}
	defer conn.Close()
	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return 0, "", fmt.Errorf("nema sertifikata")
	}
	c := certs[0]
	issuer = c.Issuer.CommonName
	if len(c.Issuer.Organization) > 0 {
		issuer = c.Issuer.Organization[0]
	}
	return c.NotAfter.Unix(), issuer, nil
}

// ---------- the zone and the DNS provider ----------

// dnsZone: the part of the name that has its own DNS (mojafirma.rs for
// www.mojafirma.rs, mojafirma.co.rs for www.mojafirma.co.rs), and its name
// servers. Falls back to the last two labels.
func (g *Gateway) dnsZone(domain string) (string, []string) {
	if v, ok := zoneCache.Load(domain); ok && time.Since(v.(zoneHit).at) < time.Hour {
		return v.(zoneHit).zone, v.(zoneHit).ns
	}
	z, ns := g.findZone(domain)
	zoneCache.Store(domain, zoneHit{z, ns, time.Now()})
	return z, ns
}

type zoneHit struct {
	zone string
	ns   []string
	at   time.Time
}

var zoneCache sync.Map

func (g *Gateway) findZone(domain string) (string, []string) {
	labels := strings.Split(domain, ".")
	for i := 0; i < len(labels)-1; i++ {
		z := strings.Join(labels[i:], ".")
		if ns, err := g.lookupNS(z); err == nil && len(ns) > 0 {
			return z, ns
		}
	}
	if len(labels) >= 2 {
		return strings.Join(labels[len(labels)-2:], "."), nil
	}
	return domain, nil
}

// relHost: the name to type into a DNS panel ("www", "_moba.www", "@").
func relHost(name, zone string) string {
	if name == zone {
		return "@"
	}
	return strings.TrimSuffix(name, "."+zone)
}

type dnsProvider struct {
	match    []string // a name server ends with one of these
	name     string
	how, en  string // where the records are added
	proxyTip bool   // has a proxy that must be off (Cloudflare)
	apex     string // how a domain without www can point by name (CNAME flattening, ALIAS), or ""
}

var dnsProviders = []dnsProvider{
	{[]string{"ns.cloudflare.com"}, "Cloudflare", "dash.cloudflare.com → izaberi domen → DNS → Records → Add record. Kod CNAME zapisa isključi narandžasti oblak (Proxy status: DNS only).", "dash.cloudflare.com → pick the domain → DNS → Records → Add record. For the CNAME record turn the orange cloud off (Proxy status: DNS only).", true, "CNAME"},
	{[]string{"loopia.se", "loopia.rs", "loopia.com"}, "Loopia", "Loopia Customer Zone → izaberi domen → DNS editor → dodaj zapis (poddomen pa vrsta zapisa).", "Loopia Customer Zone → pick the domain → DNS editor → add a record (subdomain, then record type).", false, ""},
	{[]string{"domaincontrol.com"}, "GoDaddy", "GoDaddy → My Products → domen → DNS → Add New Record.", "GoDaddy → My Products → the domain → DNS → Add New Record.", false, ""},
	{[]string{"registrar-servers.com"}, "Namecheap", "Namecheap → Domain List → Manage → Advanced DNS → Add New Record.", "Namecheap → Domain List → Manage → Advanced DNS → Add New Record.", false, "ALIAS"},
	{[]string{"dns-parking.com"}, "Hostinger", "Hostinger hPanel → Domeni → izaberi domen → DNS / Nameservers → DNS records.", "Hostinger hPanel → Domains → pick the domain → DNS / Nameservers → DNS records.", false, ""},
	{[]string{"hetzner.com", "hetzner.de", "your-server.de"}, "Hetzner", "Hetzner DNS Console (dns.hetzner.com) → zona domena → Add record.", "Hetzner DNS Console (dns.hetzner.com) → the domain’s zone → Add record.", false, ""},
	{[]string{"awsdns"}, "Amazon Route 53", "AWS konzola → Route 53 → Hosted zones → domen → Create record.", "AWS console → Route 53 → Hosted zones → the domain → Create record.", false, ""},
	{[]string{"ovh.net", "ovh.ca"}, "OVHcloud", "OVHcloud → Web Cloud → Domain names → domen → DNS zone → Add an entry.", "OVHcloud → Web Cloud → Domain names → the domain → DNS zone → Add an entry.", false, ""},
	{[]string{"digitalocean.com"}, "DigitalOcean", "DigitalOcean → Networking → Domains → domen → dodaj zapis.", "DigitalOcean → Networking → Domains → the domain → add a record.", false, ""},
	{[]string{"contabo.net"}, "Contabo", "Contabo Customer Control Panel → DNS Zone Management → domen.", "Contabo Customer Control Panel → DNS Zone Management → the domain.", false, ""},
	{[]string{"wixdns.net"}, "Wix", "Wix → Domains → domen → Manage DNS Records.", "Wix → Domains → the domain → Manage DNS Records.", false, ""},
	{[]string{"googledomains.com", "squarespacedns.com"}, "Squarespace Domains", "Squarespace → Domains → domen → DNS → Custom records.", "Squarespace → Domains → the domain → DNS → Custom records.", false, ""},
}

func providerFor(ns []string) *dnsProvider {
	for i := range dnsProviders {
		p := &dnsProviders[i]
		for _, n := range ns {
			for _, m := range p.match {
				if strings.HasSuffix(n, m) {
					return p
				}
			}
		}
	}
	return nil
}

// ---------- what is wrong, in words ----------

// diagnoseTXT: why the TXT record is not found where it must be.
func (g *Gateway) diagnoseTXT(domain, site, zone string) (sr, en string) {
	want := domainTXTValue(site)
	name := "_moba." + domain
	host := relHost(name, zone)
	if vals, err := g.lookupTXT(name); err == nil && len(vals) > 0 {
		return fmt.Sprintf("TXT zapis %s postoji, ali mu je vrednost „%s“; treba „%s“", name, strings.Join(vals, " "), want),
			fmt.Sprintf("the TXT record %s exists, but its value is “%s”; it must be “%s”", name, strings.Join(vals, " "), want)
	}
	has := func(n string) bool {
		vals, err := g.lookupTXT(n)
		if err != nil {
			return false
		}
		for _, v := range vals {
			if strings.TrimSpace(v) == want {
				return true
			}
		}
		return false
	}
	if has(name + "." + zone) { // the panel added the zone again
		return fmt.Sprintf("TXT zapis je upisan pod imenom %s.%s; tvoj DNS sam dodaje %s, pa u polje Ime (host) upiši samo %s", name, zone, zone, host),
			fmt.Sprintf("the TXT record was added as %s.%s; your DNS adds %s by itself, so type only %s in the Name (host) field", name, zone, zone, host)
	}
	if has(domain) {
		return fmt.Sprintf("TXT zapis je upisan na %s, a treba na %s: u polje Ime (host) upiši %s", domain, name, host),
			fmt.Sprintf("the TXT record was added to %s, but it belongs to %s: type %s in the Name (host) field", domain, name, host)
	}
	return fmt.Sprintf("u DNS-u još nema TXT zapisa %s = %s (Ime: %s); promena može da traje i do sat vremena", name, want, host),
		fmt.Sprintf("the DNS has no TXT record %s = %s yet (Name: %s); a change can take up to an hour", name, want, host)
}

// diagnoseReach: why the domain does not reach the gateway.
func (g *Gateway) diagnoseReach(domain, zone string) (sr, en string, proxied bool) {
	target := domainsTarget + "." + g.domain
	ips, _ := g.lookupIPs(domain)
	for _, ip := range ips {
		if isCloudflare(ip) {
			return fmt.Sprintf("%s ide preko Cloudflare proxy-ja (narandžasti oblak). U Cloudflare-u, kod zapisa za %s, prebaci Proxy status na „DNS only“ (sivi oblak); kapija tada sama pravi sertifikat", domain, relHost(domain, zone)),
				fmt.Sprintf("%s goes through the Cloudflare proxy (orange cloud). In Cloudflare, on the record for %s, switch Proxy status to “DNS only” (grey cloud); the gateway then makes the certificate itself", domain, relHost(domain, zone)), true
		}
	}
	if c, _ := g.lookupCNAME(domain); c != "" && c != target {
		return fmt.Sprintf("%s pokazuje na %s (CNAME), a treba na %s", domain, c, target),
			fmt.Sprintf("%s points to %s (CNAME), but it must point to %s", domain, c, target), false
	}
	if len(ips) == 0 {
		return fmt.Sprintf("za %s u DNS-u još nema zapisa (CNAME %s); promena može da traje i do sat vremena", domain, target),
			fmt.Sprintf("the DNS has no record for %s yet (CNAME %s); a change can take up to an hour", domain, target), false
	}
	want, _ := g.lookupIPs(target)
	match := false
	for _, a := range ips {
		for _, b := range want {
			match = match || a == b
		}
	}
	if !match && len(want) > 0 {
		return fmt.Sprintf("%s pokazuje na adresu %s, a treba na %s (najlakše: CNAME %s)", domain, strings.Join(ips, ", "), strings.Join(want, ", "), target),
			fmt.Sprintf("%s points to %s, but it must point to %s (easiest: CNAME %s)", domain, strings.Join(ips, ", "), strings.Join(want, ", "), target), false
	}
	return fmt.Sprintf("%s pokazuje na kapiju, ali još ne odgovara; pokušaj ponovo za nekoliko minuta", domain),
		fmt.Sprintf("%s points to the gateway but does not answer yet; try again in a few minutes", domain), false
}

// ---------- health of connected domains ----------

const certWarnDays = 14

// checkHealth: does the connected domain still reach the gateway, and is its
// certificate valid for long enough? The result is a problem to show (and to
// send to the owner), not a disconnection: only the TXT record decides that.
func (g *Gateway) checkHealth(e *DomainEntry) {
	now := time.Now()
	e.CertChecked = now.Unix()
	if until, issuer, err := g.certCheck(e.Domain); err != nil {
		e.CertErr = err.Error()
	} else {
		e.CertUntil, e.CertIssuer, e.CertErr = until, issuer, ""
	}
	sr, en := "", ""
	if !g.reaches(e.Domain) {
		zone, _ := g.dnsZone(e.Domain)
		sr, en, _ = g.diagnoseReach(e.Domain, zone)
	} else if e.CertErr != "" && now.Unix()-e.Since > 3600 {
		sr = "https sertifikat za " + e.Domain + " ne radi: " + e.CertErr
		en = "the https certificate for " + e.Domain + " does not work: " + e.CertErr
	} else if e.CertUntil != 0 && e.CertUntil-now.Unix() < certWarnDays*86400 {
		days := (e.CertUntil - now.Unix()) / 86400
		sr = fmt.Sprintf("https sertifikat za %s ističe za %d dana, a nije obnovljen", e.Domain, days)
		en = fmt.Sprintf("the https certificate for %s expires in %d days and has not been renewed", e.Domain, days)
	}
	if sr == "" {
		e.Problem, e.ProblemEN, e.ProblemSince = "", "", 0
	} else {
		if e.Problem == "" {
			e.ProblemSince = now.Unix()
		}
		e.Problem, e.ProblemEN = sr, en
	}
}

// ---------- Moba side: tell the owner ----------

// sendAlertMail is replaceable in the self-test.
var sendAlertMail = func(m MailSettings, subject, body string) error { return sendMail(m, subject, body, "") }

// domainAlert: what is wrong with the connected domain now ("" = nothing).
func domainAlert(old, di *DomainInfo) (key, sr, en string) {
	switch {
	case di.Domain == "":
		return "", "", ""
	case old != nil && old.Domain == di.Domain && old.State == "ok" && di.State != "ok":
		return "off", "sopstveni domen " + di.Domain + " više ne radi: " + di.Err,
			"the custom domain " + di.Domain + " no longer works: " + firstNonEmpty(di.ErrEN, di.Err)
	case di.State == "ok" && di.TXTMissing > 0:
		off := time.Unix(di.TXTMissing+3*86400, 0).Format("02.01.2006.")
		return "txt", "TXT zapis " + di.TXTName + " je nestao iz DNS-a; ako se ne vrati, domen " + di.Domain + " se isključuje " + off,
			"the TXT record " + di.TXTName + " is gone from the DNS; unless it comes back, " + di.Domain + " is disconnected on " + off
	case di.State == "ok" && di.Problem != "":
		return "p:" + di.Problem, di.Problem, firstNonEmpty(di.ProblemEN, di.Problem)
	}
	return "", "", ""
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// alertDomain logs, notifies and emails a new domain problem once, and says
// when it is gone.
func (n *Node) alertDomain(old, di *DomainInfo) {
	key, sr, en := domainAlert(old, di)
	n.mu.Lock()
	prev := n.settings.DomainAlert
	if key == prev {
		n.mu.Unlock()
		return
	}
	n.settings.DomainAlert = key
	n.saveSettings()
	m := n.settings.Mail
	name := n.settings.Name
	n.mu.Unlock()
	if key == "" {
		if prev != "" && di.Domain != "" && di.State == "ok" {
			n.logf("sopstveni domen %s ponovo radi", di.Domain)
		}
		return
	}
	n.logf("sopstveni domen: %s", sr)
	msg := tr(sr, en)
	if n.OnAlert != nil {
		go func() { defer guard("obaveštenje"); n.OnAlert(tr("Problem sa domenom", "Domain problem"), msg) }()
	}
	if m.Enabled && m.Host != "" && m.To != "" {
		if name == "" {
			name = n.id.SiteID()
		}
		body := tr("Moba je primetila problem sa sopstvenim domenom sajta "+name+":\n\n", "Moba noticed a problem with the custom domain of the site "+name+":\n\n") + msg +
			tr("\n\nDetalji i uputstvo su u Mobi, u kartici „Sopstveni domen“.\n--\nPoslato iz Mobe.", "\n\nDetails and help are in Moba, on the “Own domain” tab.\n--\nSent by Moba.")
		go func() {
			defer guard("mejl obaveštenje")
			if err := sendAlertMail(m, tr("Problem sa domenom ", "Domain problem: ")+di.Domain, body); err != nil {
				n.logf("mejl obaveštenje nije poslato: %v", err)
			}
		}()
	}
}

// ---------- is the domain registered at all? does it have email? ----------

// Second-level endings under which names are registered (mojafirma.co.rs).
var secondLevel = map[string]bool{
	"co.rs": true, "org.rs": true, "edu.rs": true, "in.rs": true, "ac.rs": true, "gov.rs": true, "upr.rs": true,
	"co.me": true, "net.me": true, "org.me": true, "edu.me": true, "its.me": true, "priv.me": true,
	"com.mk": true, "org.mk": true, "net.mk": true, "edu.mk": true, "inf.mk": true,
	"com.ba": true, "co.ba": true, "org.ba": true, "net.ba": true, "edu.ba": true,
	"from.hr": true, "iz.hr": true, "com.hr": true,
	"co.uk": true, "org.uk": true, "me.uk": true, "ac.uk": true, "ltd.uk": true, "plc.uk": true,
	"com.au": true, "net.au": true, "org.au": true, "co.at": true, "or.at": true,
	"com.tr": true, "com.pl": true, "co.il": true, "co.nz": true, "co.za": true, "com.br": true, "com.cy": true,
}

// registrable: the name someone buys (mojafirma.rs for www.mojafirma.rs).
func registrable(domain string) string {
	l := strings.Split(domain, ".")
	if len(l) >= 3 && secondLevel[strings.Join(l[len(l)-2:], ".")] {
		return strings.Join(l[len(l)-3:], ".")
	}
	if len(l) >= 2 {
		return strings.Join(l[len(l)-2:], ".")
	}
	return domain
}

func isNotFound(err error) bool {
	var de *net.DNSError
	return errors.As(err, &de) && de.IsNotFound
}

// unregistered: nobody has bought the name yet (the DNS says it does not exist).
func (g *Gateway) unregistered(domain string) bool {
	_, err := g.lookupNS(registrable(domain))
	return isNotFound(err)
}

func defaultLookupMX(name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	mx, err := net.DefaultResolver.LookupMX(ctx, name)
	var out []string
	for _, m := range mx {
		out = append(out, strings.TrimSuffix(strings.ToLower(m.Host), "."))
	}
	return out, err
}
