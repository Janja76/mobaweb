package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// More domains for one site: mojafirma.com, mojafirma.co.rs… next to the main
// www.mojafirma.rs. Each needs its own TXT record (so whoever controls it
// agrees) and must point at the gateway; then it redirects to the main
// domain, so visitors and Google see one address. Up to maxExtraDomains.

const maxExtraDomains = 5

type ExtraDomain struct {
	Domain       string `json:"domain"`
	Alt          string `json:"alt,omitempty"` // the other variant, when it also points here
	State        string `json:"state"`         // pending / ok
	Err          string `json:"error,omitempty"`
	ErrEN        string `json:"error_en,omitempty"`
	Unregistered bool   `json:"unregistered,omitempty"`
	Asked        int64  `json:"asked"`
	Checked      int64  `json:"checked"`
	Missing      int64  `json:"missing,omitempty"`
}

type ExtraInfo struct {
	Domain       string `json:"domain"`
	Alt          string `json:"alt,omitempty"`
	State        string `json:"state"`
	Err          string `json:"error,omitempty"`
	ErrEN        string `json:"error_en,omitempty"`
	Unregistered bool   `json:"unregistered,omitempty"`
	Registrable  string `json:"registrable,omitempty"`
	TXTName      string `json:"txt_name"`
	Host         string `json:"host"`
	TXTHost      string `json:"txt_host"`
	Zone         string `json:"zone"`
	TXTMissing   int64  `json:"txt_missing,omitempty"`
}

// verifyExtra checks one extra domain (TXT record, then whether it reaches us).
func (g *Gateway) verifyExtra(site string, x *ExtraDomain) {
	x.Checked = time.Now().Unix()
	x.Unregistered = false
	zone, _ := g.dnsZone(x.Domain)
	switch {
	case !g.hasTXT(x.Domain, site) && g.unregistered(x.Domain):
		reg := registrable(x.Domain)
		x.State, x.Unregistered = "pending", true
		x.Err = "domen " + reg + " još nije registrovan (niko ga nije kupio)"
		x.ErrEN = "the domain " + reg + " is not registered yet (nobody has bought it)"
	case !g.hasTXT(x.Domain, site):
		x.State = "pending"
		x.Err, x.ErrEN = g.diagnoseTXT(x.Domain, site, zone)
	case !g.reaches(x.Domain):
		x.State = "pending"
		x.Err, x.ErrEN, _ = g.diagnoseReach(x.Domain, zone)
	default:
		if x.State != "ok" {
			log.Printf("domen %s vodi na sajt %s (preusmerava na glavni domen)", x.Domain, site)
		}
		x.State, x.Err, x.ErrEN, x.Missing = "ok", "", "", 0
		x.Alt = ""
		if o := otherVariant(x.Domain); o != "" && g.reaches(o) {
			x.Alt = o
		}
	}
}

// tickExtras: the daily TXT check of connected extra domains and new tries for
// waiting ones. Reports whether anything changed.
func (g *Gateway) tickExtras(e *DomainEntry, now int64) bool {
	changed := false
	for i := range e.Extra {
		x := &e.Extra[i]
		switch {
		case x.State == "ok" && now-x.Checked > 86400:
			x.Checked, changed = now, true
			if g.hasTXT(x.Domain, e.Site) {
				x.Missing = 0
			} else if x.Missing == 0 {
				x.Missing = now
			} else if now-x.Missing > 3*86400 {
				x.State, x.Err = "pending", "TXT zapis _moba."+x.Domain+" je uklonjen iz DNS-a; domen je isključen"
				x.ErrEN = "the TXT record _moba." + x.Domain + " was removed from the DNS; the domain is disconnected"
				log.Printf("domen %s isključen: nema TXT zapisa", x.Domain)
			}
		case x.State == "pending" && now-x.Asked < 3*86400 && now-x.Checked > 600:
			g.verifyExtra(e.Site, x)
			changed = true
		}
	}
	return changed
}

// extraFor: the extra domain entry that host belongs to.
func (e *DomainEntry) extraFor(host string) *ExtraDomain {
	for i := range e.Extra {
		if e.Extra[i].Domain == host || (e.Extra[i].Alt != "" && e.Extra[i].Alt == host) {
			return &e.Extra[i]
		}
	}
	return nil
}

// handleExtra: add or remove one extra domain (an owner request).
func (g *Gateway) handleExtra(w http.ResponseWriter, site string, req DomainReq) {
	e, ok := g.domains.BySite(site)
	if !ok || e.State != "ok" {
		http.Error(w, "prvo poveži glavni domen", http.StatusBadRequest)
		return
	}
	d, err := normalizeDomain(req.Extra)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.ExtraRemove {
		out := e.Extra[:0]
		for _, x := range e.Extra {
			if x.Domain != d {
				out = append(out, x)
			}
		}
		e.Extra = out
		g.domains.put(e)
		log.Printf("domen %s više ne vodi na sajt %s", d, site)
		writeJSON(w, g.domainInfo(site, e))
		return
	}
	if d == g.domain || strings.HasSuffix(d, "."+g.domain) {
		http.Error(w, "to je adresa same kapije; upiši svoj domen", http.StatusBadRequest)
		return
	}
	if d == e.Domain || d == e.Alt {
		http.Error(w, "to je već glavni domen sajta", http.StatusBadRequest)
		return
	}
	for _, h := range []string{d, otherVariant(d)} {
		if other, ok := g.domains.ByHost(h); ok && h != "" && other.Site != site {
			http.Error(w, "domen "+h+" je već povezan sa drugim sajtom", http.StatusConflict)
			return
		}
	}
	x := e.extraFor(d)
	if x == nil {
		if len(e.Extra) >= maxExtraDomains {
			http.Error(w, fmt.Sprintf("sajt može imati najviše %d dodatnih domena", maxExtraDomains), http.StatusBadRequest)
			return
		}
		e.Extra = append(e.Extra, ExtraDomain{Domain: d, State: "pending"})
		x = &e.Extra[len(e.Extra)-1]
	}
	x.Asked = time.Now().Unix()
	g.verifyExtra(site, x)
	g.domains.put(e)
	writeJSON(w, g.domainInfo(site, e))
}

func (g *Gateway) extraInfos(e *DomainEntry) []ExtraInfo {
	var out []ExtraInfo
	for _, x := range e.Extra {
		zone, _ := g.dnsZone(x.Domain)
		name := "_moba." + x.Domain
		out = append(out, ExtraInfo{Domain: x.Domain, Alt: x.Alt, State: x.State, Err: x.Err, ErrEN: x.ErrEN,
			Unregistered: x.Unregistered, Registrable: registrable(x.Domain), TXTName: name,
			Host: relHost(x.Domain, zone), TXTHost: relHost(name, zone), Zone: zone, TXTMissing: x.Missing})
	}
	return out
}
