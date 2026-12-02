package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// publicHealth (0.28.0): /_moba/zdravlje says only ok (200) or problem (503)
// for an uptime monitor: a disk getting full, a certificate about to expire, a
// failed or old backup; the reasons are not public.
func (t *selfTest) publicHealth() error {
	g := t.g
	bs := filepath.Join(g.dataDir, "backup-status.json")
	old, hadOld := os.ReadFile(bs)
	defer func() {
		if hadOld == nil {
			os.WriteFile(bs, old, 0o600)
		} else {
			os.Remove(bs)
		}
	}()
	defer func(d func(string) (int64, int64)) { healthDisk = d }(healthDisk)
	defer func(a, h string) {
		healthCertAddr, healthCertHost = a, h
		healthCert.Lock()
		healthCert.at = time.Time{}
		healthCert.Unlock()
	}(healthCertAddr, healthCertHost)
	get := func() (int, string, error) {
		resp, err := stClient.Get(t.gwURL + "/_moba/zdravlje")
		if err != nil {
			return 0, "", err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), nil
	}
	backup := func(localOK, remoteOK bool, age time.Duration) {
		b, _ := json.Marshal(map[string]any{"time": time.Now().Add(-age).Unix(), "local_ok": localOK, "remote": "r2", "remote_ok": remoteOK})
		os.WriteFile(bs, b, 0o600)
	}
	// a TLS server standing in for Caddy, with a certificate that expires in `days`
	certFor := func(days int) (net.Listener, error) {
		k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "zdravlje.test"}, DNSNames: []string{"zdravlje.test"},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Duration(days)*24*time.Hour + time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
		if err != nil {
			return nil, err
		}
		ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: k}}})
		if err != nil {
			return nil, err
		}
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				c.(*tls.Conn).Handshake()
				c.Close()
			}
		}()
		healthCertAddr, healthCertHost = ln.Addr().String(), "zdravlje.test"
		healthCert.Lock()
		healthCert.at = time.Time{}
		healthCert.Unlock()
		return ln, nil
	}
	healthDisk = func(string) (int64, int64) { return 60 << 30, 100 << 30 }
	backup(true, true, time.Hour)
	ln, err := certFor(60)
	if err != nil {
		return err
	}
	if code, body, err := get(); err != nil || code != 200 || body != "ok\n" {
		return fmt.Errorf("sve u redu, a zdravlje kaže %d %q %v", code, body, err)
	}
	ln.Close()
	for _, c := range []struct {
		name string
		set  func() error
	}{
		{"disk skoro pun", func() error { healthDisk = func(string) (int64, int64) { return 10 << 30, 100 << 30 }; return nil }},
		{"kopija nije uspela", func() error { backup(false, false, time.Hour); return nil }},
		{"kopija stara", func() error { backup(true, true, 40*time.Hour); return nil }},
		{"kopija nije stigla u oblak", func() error { backup(true, false, time.Hour); return nil }},
		{"sertifikat ističe", func() error { l, err := certFor(3); ln = l; return err }},
	} {
		healthDisk = func(string) (int64, int64) { return 60 << 30, 100 << 30 }
		backup(true, true, time.Hour)
		if l, err := certFor(60); err == nil {
			ln = l
		}
		ln.Close()
		if err := c.set(); err != nil {
			return err
		}
		code, body, err := get()
		if err != nil {
			return err
		}
		if code != 503 || strings.TrimSpace(body) != "problem" {
			return fmt.Errorf("%s: zdravlje kaže %d %q (treba 503 problem, bez razloga)", c.name, code, body)
		}
		if ln != nil {
			ln.Close()
		}
	}
	// the reason is in the management's health card
	if rows, _ := g.healthReport(time.Now()); len(rows) > 0 {
		found := false
		for _, r := range rows {
			found = found || (r.Key == "sertifikat" && r.State == "bad")
		}
		if !found {
			return fmt.Errorf("upravljanje ne pokazuje sertifikat koji ističe: %+v", rows)
		}
	}
	_ = http.StatusOK
	return nil
}
