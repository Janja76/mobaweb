package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// smokeAfterUpgrade (0.13.29): what the upgrade asks the live server finds a
// dead web server and a site that is not shown, and with maintenance on it leaves the sites alone.
func (t *selfTest) smokeAfterUpgrade() error {
	g := t.g
	u, _ := url.Parse(t.gwURL)
	name := g.names.NameOf(t.site())
	if name == "" {
		name = "provera-" + randHex(3)
		if err := g.names.Assign(t.site(), name); err != nil {
			return err
		}
		defer g.names.Release(t.site())
	}
	// the gateway's names and cache as the check reads them, with only this site
	view := filepath.Join(t.root, "provera-posle")
	os.MkdirAll(filepath.Join(view, "cache", t.site()), 0o700)
	nb, _ := json.Marshal(map[string]NameRecord{name: {Site: t.site(), Claimed: 1}})
	os.WriteFile(filepath.Join(view, "names.json"), nb, 0o600)
	mb, err := os.ReadFile(filepath.Join(g.dataDir, "cache", t.site(), "manifest.json"))
	if err != nil {
		return err
	}
	os.WriteFile(filepath.Join(view, "cache", t.site(), "manifest.json"), mb, 0o600)
	conf := smokeConf{dataDir: view, main: u.Host, sites: t.domain, addr: u.Host, plain: true}
	has := func(list []string, s string) bool {
		for _, x := range list {
			if strings.Contains(x, s) {
				return true
			}
		}
		return false
	}

	r := gatewaySmoke(conf)
	if len(r.Fail) > 0 || !has(r.OK, "kapija odgovara preko HTTPS-a") || !has(r.OK, "objavljeni sajt se prikazuje ("+name+"."+t.domain+")") ||
		!has(r.OK, "stranica naloga") || !has(r.OK, "nepostojeći sajt") {
		return fmt.Errorf("ispravna kapija: u redu %v, problemi %v, napomene %v", r.OK, r.Fail, r.Note)
	}

	// nothing listens (the web server is down)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	dead := ln.Addr().String()
	ln.Close()
	c := conf
	c.addr = dead
	if r := gatewaySmoke(c); len(r.OK) > 0 || !has(r.Fail, "kapija (") || !has(r.Fail, "nijedan objavljeni sajt") {
		return fmt.Errorf("ugašen veb server nije primećen: u redu %v, problemi %v", r.OK, r.Fail)
	}

	// the site is not shown (blocked by the operator)
	before, _ := g.accounts.Get(t.site())
	if err := g.accounts.Update(t.site(), func(a *Account) { a.Status = accBlocked }); err != nil {
		return err
	}
	r = gatewaySmoke(conf)
	g.accounts.Update(t.site(), func(a *Account) { a.Status = before.Status })
	if !has(r.Fail, "nijedan objavljeni sajt se ne prikazuje: "+name+"."+t.domain+": odgovor") {
		return fmt.Errorf("sajt koji se ne prikazuje nije primećen: %v", r.Fail)
	}

	// a web server that answers 200 to everything (e.g. a default page instead of the gateway)
	dumb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_moba/api/public" {
			w.Write([]byte(`{"sites":1}`))
			return
		}
		w.Write([]byte("<html><form></form></html>"))
	}))
	c = conf
	c.addr = strings.TrimPrefix(dumb.URL, "http://")
	r = gatewaySmoke(c)
	dumb.Close()
	if !has(r.Fail, "nepostojeći sajt dobija stranicu kapije") {
		return fmt.Errorf("server koji svima odgovara 200 nije primećen: %v", r.Fail)
	}

	// -brzo leaves out what is not on its list
	q := &selfTest{quick: true}
	if !q.step("nešto što nije na spisku", func() error { return errors.New("ne sme da se pokrene") }) || q.fail != 0 || q.pass != 0 {
		return errors.New("selftest -brzo je pokrenuo korak koji nije na spisku")
	}

	// maintenance: the sites are expected to answer 503, so they are left out
	mt, _ := json.Marshal(Maintenance{On: true, Since: time.Now().Unix(), Until: time.Now().Add(time.Hour).Unix()})
	os.WriteFile(filepath.Join(view, maintFile), mt, 0o600)
	g.maint.set(Maintenance{On: true, Since: time.Now().Unix(), Until: time.Now().Add(time.Hour).Unix()})
	r = gatewaySmoke(conf)
	g.maint.set(Maintenance{})
	if len(r.Fail) > 0 || !has(r.Note, "održavanje je uključeno") {
		return fmt.Errorf("održavanje: problemi %v, napomene %v", r.Fail, r.Note)
	}
	return nil
}
