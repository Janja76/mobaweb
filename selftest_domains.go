package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
)

// twoDomains: the gateway on its own domain (glavni.test) and the users' sites on
// another (moba.test), as mobaweb.net and mobaweb.rs.
func (t *selfTest) twoDomains() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	g, err := newGateway(gwConfig{dataDir: filepath.Join(t.root, "dva-domena"), base: "http://glavni.test:" + port, domain: "moba.test", maxSiteMB: 5, noUserGate: true})
	if err != nil {
		ln.Close()
		return err
	}
	srv := httptest.NewUnstartedServer(g)
	srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	defer srv.Close()
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(host, p string) (int, string, string) {
		req, _ := http.NewRequest("GET", srv.URL+p, nil)
		req.Host = host + ":" + port
		req.Header.Set("User-Agent", browserUA)
		resp, err := noFollow.Do(req)
		if err != nil {
			return 0, "", err.Error()
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return resp.StatusCode, resp.Header.Get("Location"), string(b)
	}
	base := "http://glavni.test:" + port
	if g.mainHost() != "glavni.test" {
		return fmt.Errorf("glavni domen kapije: %q", g.mainHost())
	}
	type want struct {
		host, path string
		code       int
		loc        string // expected Location, or a part of the body for 200
	}
	for _, c := range []want{
		// the main domain: management, API and the computers' connections
		{"glavni.test", "/_moba/admin", 200, "<"},
		{"glavni.test", "/_moba/api/public", 200, "{"},
		// users' content never on the main domain
		{"glavni.test", "/s/neki-sajt/strana.html?x=1", 301, "http://neki-sajt.moba.test:" + port + "/strana.html?x=1"},
		{"nesto.glavni.test", "/", 404, ""},
		// the bare sites' domain: what older Moba versions use still works …
		{"moba.test", "/_moba/api/public", 200, "{"},
		{"moba.test", "/_moba/tunnel", 400, ""}, // the tunnel answers (here: without Upgrade)
		{"moba.test", "/s/nepoznat/", 404, ""},  // old /s/ links still lead to sites
		// … everything else moves to the main domain
		{"moba.test", "/_moba/admin", 301, base + "/_moba/admin"},
		{"moba.test", "/cenovnik.html?a=b", 301, base + "/cenovnik.html?a=b"},
		{"moba.test", "/_moba/", 301, base + "/_moba/"},
	} {
		code, loc, body := get(c.host, c.path)
		if code != c.code {
			return fmt.Errorf("%s%s: %d, očekivano %d", c.host, c.path, code, c.code)
		}
		if c.code == 301 && loc != c.loc {
			return fmt.Errorf("%s%s preusmerava na %q, očekivano %q", c.host, c.path, loc, c.loc)
		}
		if c.code == 200 && !strings.Contains(body, c.loc) {
			return fmt.Errorf("%s%s: neočekivan odgovor %s", c.host, c.path, short(body))
		}
	}
	// a site on the sites' domain is still a site (here: unknown → the "no such site" page, not the gateway)
	if code, _, body := get("nepoznat.moba.test", "/"); code != 404 || strings.Contains(body, "Upravljanje") {
		return fmt.Errorf("sajt na domenu sajtova: %d", code)
	}
	// nobody can connect the gateway's own domains as "their own domain"
	for _, d := range []string{"glavni.test", "www.glavni.test", "moba.test", "x.moba.test"} {
		if !g.ownHost(d) {
			return fmt.Errorf("%s nije prepoznat kao adresa kapije (mogao bi se povezati kao sopstveni domen)", d)
		}
	}
	if g.ownHost("mojafirma.rs") || g.ownHost("glavni.test.zlo.rs") {
		return errors.New("tuđ domen prepoznat kao adresa kapije")
	}
	if g.isCustomHost("glavni.test") {
		return errors.New("glavni domen kapije tretiran kao sopstveni domen korisnika")
	}
	// one-domain setup (as before): nothing changes
	g1 := &Gateway{domain: "moba.test", base: "https://moba.test"}
	if g1.mainHost() != "" || !g1.ownHost("moba.test") || g1.ownHost("glavni.test") {
		return errors.New("podešavanje sa jednim domenom se promenilo")
	}
	return nil
}
