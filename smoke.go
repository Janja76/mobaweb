package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// gateway-smoke (0.13.29): after an upgrade, the live server is asked what a
// visitor and an owner would ask, through Caddy and with the real
// certificates: the gateway answers, the Moba site, the
// account and admin pages open, real published sites are shown and an unknown
// name gets the gateway's page. Nothing is written. The functions themselves
// (publishing, history, bookings, accounts) are checked by `moba selftest
// -brzo` with the new program on the same server, next to the real gateway.

type smokeConf struct {
	dataDir string // the gateway's data folder (names, cached sites, maintenance)
	main    string // the gateway's own domain (mobaweb.net)
	sites   string // the domain of the users' sites (mobaweb.rs)
	addr    string // where to connect: Caddy on this server (127.0.0.1:443)
	plain   bool   // http instead of https (self-test)
}

type smokeResult struct {
	OK   []string
	Fail []string
	Note []string
}

func gatewaySmoke(c smokeConf) smokeResult {
	var res smokeResult
	scheme := "https"
	if c.plain {
		scheme = "http"
	}
	d := &net.Dialer{Timeout: 5 * time.Second}
	cl := &http.Client{Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return d.DialContext(ctx, network, c.addr) // every name goes to this server, like curl --resolve
			},
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, // the real certificates must be valid
		}}
	get := func(host, path string) (int, string, error) {
		req, _ := http.NewRequest(http.MethodGet, scheme+"://"+host+path, nil) // #nosec G704 -- adrese kapije sa ovog servera
		req.Header.Set("User-Agent", "moba-provera-posle-nadogradnje")
		resp, err := cl.Do(req)
		if err != nil {
			return 0, "", err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		return resp.StatusCode, string(b), nil
	}
	check := func(what, host, path string, want func(int, string) bool) {
		code, body, err := get(host, path)
		switch {
		case err != nil:
			res.Fail = append(res.Fail, fmt.Sprintf("%s (%s%s): %v", what, host, path, err))
		case !want(code, body):
			res.Fail = append(res.Fail, fmt.Sprintf("%s (%s%s): odgovor %d", what, host, path, code))
		default:
			res.OK = append(res.OK, what)
		}
	}

	// the gateway answers with the new program
	// (which program answers, the upgrade checks by the running process: the
	// gateway does not tell its version to the world)
	code, body, err := get(c.main, "/_moba/api/public")
	var pub struct {
		Sites *int `json:"sites"`
	}
	switch {
	case err != nil:
		res.Fail = append(res.Fail, fmt.Sprintf("kapija (%s/_moba/api/public): %v", c.main, err))
	case code != 200 || json.Unmarshal([]byte(body), &pub) != nil || pub.Sites == nil:
		res.Fail = append(res.Fail, fmt.Sprintf("kapija (%s/_moba/api/public): odgovor %d", c.main, code))
	default:
		res.OK = append(res.OK, fmt.Sprintf("kapija odgovara preko HTTPS-a (%d %s)", *pub.Sites, plural(*pub.Sites, "sajt", "sajta", "sajtova")))
	}
	is200 := func(code int, _ string) bool { return code == 200 }
	check("sajt o Mobi", c.main, "/", is200)
	check("stranica naloga (prijava)", c.main, "/nalog/", func(code int, b string) bool { return code == 200 && strings.Contains(b, "<form") })
	check("upravljanje (prijava)", c.main, "/_moba/admin", is200)

	// the users' sites (real published ones from the gateway's own cache), unless maintenance is on
	if c.sites == "" {
		return res
	}
	var mt Maintenance
	if b, err := os.ReadFile(filepath.Join(c.dataDir, maintFile)); err == nil && json.Unmarshal(b, &mt) == nil && mt.On {
		res.Note = append(res.Note, "održavanje je uključeno: sajtovi se ne proveravaju")
		return res
	}
	check("nepostojeći sajt dobija stranicu kapije", "nema-takvog-sajta-"+randHex(3)+"."+c.sites, "/", func(code int, _ string) bool { return code == 404 })
	var names map[string]NameRecord
	if b, err := os.ReadFile(filepath.Join(c.dataDir, "names.json")); err == nil {
		json.Unmarshal(b, &names)
	}
	type cand struct {
		name    string
		claimed int64
	}
	var cs []cand
	for n, r := range names {
		if _, err := os.Stat(filepath.Join(c.dataDir, "cache", r.Site, "manifest.json")); err == nil {
			cs = append(cs, cand{n, r.Claimed})
		}
	}
	if len(cs) == 0 {
		res.Note = append(res.Note, "na kapiji još nema objavljenog sajta sa imenom: sajtovi se ne proveravaju")
		return res
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].claimed < cs[j].claimed }) // the oldest sites first: most likely approved and live
	if len(cs) > 5 {
		cs = cs[:5]
	}
	var tried []string
	for _, x := range cs {
		host := x.name + "." + c.sites
		code, _, err := get(host, "/")
		if err == nil && code == 200 {
			res.OK = append(res.OK, "objavljeni sajt se prikazuje ("+host+")")
			return res
		}
		if err != nil {
			tried = append(tried, host+": "+err.Error())
		} else {
			tried = append(tried, fmt.Sprintf("%s: odgovor %d", host, code))
		}
	}
	res.Fail = append(res.Fail, "nijedan objavljeni sajt se ne prikazuje: "+strings.Join(tried, "; "))
	return res
}

func cliGatewaySmoke(args []string) {
	fs := flag.NewFlagSet("gateway-smoke", flag.ExitOnError)
	data := fs.String("data", "/var/lib/moba", "folder za podatke kapije")
	main := fs.String("main", "", "domen kapije (npr. mobaweb.net)")
	sites := fs.String("sites", "", "domen sajtova korisnika (npr. mobaweb.rs)")
	addr := fs.String("addr", "127.0.0.1:443", "gde se proverava (Caddy na ovom serveru)")
	plain := fs.Bool("http", false, "bez HTTPS-a (samo za probe)")
	fs.Parse(args)
	if *main == "" {
		fatal("upotreba: moba gateway-smoke -main mobaweb.net -sites mobaweb.rs")
	}
	r := gatewaySmoke(smokeConf{dataDir: *data, main: *main, sites: *sites, addr: *addr, plain: *plain})
	for _, s := range r.OK {
		fmt.Println("  ✓ " + s)
	}
	for _, s := range r.Note {
		fmt.Println("  · " + s)
	}
	for _, s := range r.Fail {
		fmt.Println("  ✗ " + s)
	}
	if len(r.Fail) > 0 {
		os.Exit(1)
	}
}
