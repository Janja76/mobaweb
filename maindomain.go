package main

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Two domains (0.11.0): the gateway's own domain (from -public, e.g. mobaweb.net:
// the website, the management, the computers' connections, downloads) and the
// domain of the users' sites (-domain, e.g. mobaweb.rs: ime.mobaweb.rs). A site
// that misbehaves can then hurt only the sites' domain, never the operator's.
//
// The bare sites' domain keeps answering what older Moba versions use
// (/_moba/tunnel, /_moba/api/…, /s/…); everything else there moves to the main domain.

// mainHost: the gateway's own host when it is a domain of its own; "" in the
// one-domain setup (and for a gateway run by hand on an address or localhost).
func (g *Gateway) mainHost() string {
	if g.domain == "" {
		return ""
	}
	u, err := url.Parse(g.getBase())
	if err != nil {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	if h == "" || h == "localhost" || net.ParseIP(h) != nil || h == g.domain || strings.HasSuffix(h, "."+g.domain) {
		return ""
	}
	return h
}

// ownHost: an address of the gateway itself (the sites' domain, the main domain
// and anything under them); never a user's own domain.
func (g *Gateway) ownHost(h string) bool {
	h = strings.ToLower(strings.TrimSuffix(h, "."))
	for _, d := range []string{g.domain, g.mainHost()} {
		if d != "" && (h == d || strings.HasSuffix(h, "."+d)) {
			return true
		}
	}
	return false
}

// legacyApexPath: what older Moba versions still use on the bare sites' domain.
func legacyApexPath(p string) bool {
	return p == "/_moba/tunnel" || strings.HasPrefix(p, "/_moba/api/") || strings.HasPrefix(p, "/s/")
}

// splitDomains routes between the two domains; true = answered.
func (g *Gateway) splitDomains(w http.ResponseWriter, r *http.Request, host string) bool {
	mh := g.mainHost()
	if mh == "" {
		return false
	}
	p := r.URL.Path
	switch {
	case host == mh || strings.HasSuffix(host, "."+mh):
		if host != mh {
			http.NotFound(w, r) // only the bare main domain (www is redirected by Caddy)
			return true
		}
		// users' content never shows on the main domain: /s/<ime>/… goes to ime.<sites' domain>
		if rest, ok := strings.CutPrefix(p, "/s/"); ok {
			label, sub, _ := strings.Cut(rest, "/")
			if label == "" || strings.ContainsAny(label, ".:@\\") {
				http.NotFound(w, r)
				return true
			}
			to := g.sitesOrigin(label) + "/" + sub
			if r.URL.RawQuery != "" {
				to += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, to, http.StatusMovedPermanently) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
			return true
		}
		g.serveMain(w, r)
		return true
	case host == g.domain && !legacyApexPath(p):
		http.Redirect(w, r, g.getBase()+r.URL.RequestURI(), http.StatusMovedPermanently) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
		return true
	}
	return false
}

// sitesOrigin: scheme://<label>.<sites' domain>[:port], like the sites' own addresses.
func (g *Gateway) sitesOrigin(label string) string {
	scheme, port := "https", ""
	if u, err := url.Parse(g.getBase()); err == nil {
		scheme = u.Scheme
		if u.Port() != "" {
			port = ":" + u.Port()
		}
	}
	return scheme + "://" + strings.ToLower(label) + "." + g.domain + port
}
