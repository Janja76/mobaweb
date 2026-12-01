package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// selfUpdate (0.26.0): the release key locked with a password, the signature
// added to the server package only when every program matches the list, Moba
// accepts only a newer version signed by a key it knows and a program with the
// right size and SHA-256, the swap keeps the previous program and can go back,
// a version that came back is skipped, and the update waits for the night or
// the start of the computer.
func (t *selfTest) selfUpdate() error {
	for _, k := range releaseKeys { // the keys built into Moba are whole Ed25519 keys
		if p, err := base64.StdEncoding.DecodeString(k); err != nil || len(p) != ed25519.PublicKeySize {
			return fmt.Errorf("ugrađeni ključ izdanja nije ispravan: %q", k)
		}
	}
	dir := filepath.Join(t.root, "nadogradnja")
	os.MkdirAll(dir, 0o750)
	// the key
	if _, _, err := newReleaseKey("kratka"); err == nil {
		return errors.New("prihvaćena kratka lozinka ključa izdanja")
	}
	kf, pub, err := newReleaseKey("lozinka-izdanja-1")
	if err != nil {
		return err
	}
	if bytes.Contains(kf, []byte("lozinka-izdanja-1")) {
		return errors.New("lozinka je u fajlu ključa")
	}
	if _, err := openReleaseKey(kf, "pogresna-lozinka-1"); err == nil {
		return errors.New("ključ izdanja se otvara pogrešnom lozinkom")
	}
	priv, err := openReleaseKey(kf, "lozinka-izdanja-1")
	if err != nil {
		return err
	}
	if p, _ := releaseKeyPub(kf); p != pub {
		return errors.New("javni deo ključa izdanja")
	}
	// the server package: the programs and the list
	prog := []byte("#!/bin/sh\necho 9.9.9\n" + strings.Repeat("x", 3000))
	other := []byte("drugi sistem")
	sum := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	info := releaseInfo{Product: "moba", Version: "9.9.9", Files: map[string]releaseFile{
		releasePlatform(): {Name: "moba-ovde", SHA256: sum(prog), Size: int64(len(prog))},
		"plan9-mips":      {Name: "moba-drugde", SHA256: sum(other), Size: int64(len(other))}}}
	list, _ := json.Marshal(info)
	mkzip := func(p []byte) string {
		zp := filepath.Join(dir, "mobaweb-server.zip")
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, b := range map[string][]byte{"mobaweb-server/preuzimanje/izdanje.json": list, "mobaweb-server/preuzimanje/moba-ovde": p,
			"mobaweb-server/preuzimanje/moba-drugde": other, "mobaweb-server/instaliraj.sh": []byte("echo")} {
			w, _ := zw.Create(name)
			w.Write(b)
		}
		zw.Close()
		os.WriteFile(zp, buf.Bytes(), 0o600)
		return zp
	}
	if _, err := signReleaseZip(mkzip(append([]byte("Y"), prog[1:]...)), priv); err == nil {
		return errors.New("potpisan paket u kome program nije isti kao u spisku")
	}
	zp := mkzip(prog)
	if _, err := signReleaseZip(zp, priv); err != nil {
		return err
	}
	if _, err := signReleaseZip(zp, priv); err != nil { // signing again replaces the signature
		return err
	}
	zr, err := zip.OpenReader(zp)
	if err != nil {
		return err
	}
	var sig []byte
	names := 0
	for _, f := range zr.File {
		names++
		if f.Name == "mobaweb-server/preuzimanje/izdanje.json.sig" {
			sig, _ = readZipFile(f, 4096)
		}
	}
	zr.Close()
	if sig == nil || names != 5 {
		return fmt.Errorf("potpis nije u paketu (%d fajlova)", names)
	}
	// Moba checks the signature
	if _, err := verifyRelease(list, string(sig), []string{pub}); err != nil {
		return err
	}
	if _, err := verifyRelease(bytes.Replace(list, []byte("9.9.9"), []byte("9.9.8"), 1), string(sig), []string{pub}); err == nil {
		return errors.New("prihvaćen izmenjen spisak izdanja")
	}
	_, pub2, _ := newReleaseKey("lozinka-izdanja-2")
	if _, err := verifyRelease(list, string(sig), []string{pub2}); err == nil {
		return errors.New("prihvaćeno izdanje drugog ključa")
	}
	// the gateway's /preuzmi/ with the list, the signature and the program
	served := map[string][]byte{"izdanje.json": list, "izdanje.json.sig": sig, "moba-ovde": prog}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := served[strings.TrimPrefix(r.URL.Path, "/preuzmi/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	defer srv.Close()
	oldKeys, oldMarker := releaseKeys, updMarkerPath
	defer func() { releaseKeys, updMarkerPath = oldKeys, oldMarker }()
	updMarkerPath = func() string { return filepath.Join(dir, "nadogradnja.json") }
	u := newUpdater(t.owner)
	u.base = func() string { return srv.URL }
	releaseKeys = nil
	if got, _ := u.check(); got != nil || u.state().State != "bez-kljuca" {
		return errors.New("bez ugrađenog ključa Moba traži nadogradnju")
	}
	releaseKeys = []string{pub}
	got, err := u.check()
	if err != nil || got == nil || got.Version != "9.9.9" || u.state().State != "dostupna" {
		return fmt.Errorf("nova verzija nije prepoznata: %v %v", err, u.state())
	}
	b, err := u.fetch(got)
	if err != nil || !bytes.Equal(b, prog) {
		return fmt.Errorf("preuzimanje programa: %v", err)
	}
	served["moba-ovde"] = append([]byte("y"), prog[1:]...)
	if _, err := u.fetch(got); err == nil {
		return errors.New("prihvaćen program koji nije isti kao u spisku")
	}
	served["moba-ovde"] = prog
	delete(served, "izdanje.json.sig")
	if got, _ := u.check(); got != nil {
		return errors.New("prihvaćeno nepotpisano izdanje")
	}
	served["izdanje.json.sig"] = sig
	// the same or an older version is not an update
	oldList := list
	info.Version = version
	list, _ = json.Marshal(info)
	served["izdanje.json"] = list
	served["izdanje.json.sig"] = []byte(base64.StdEncoding.EncodeToString(signWith(priv, list)))
	if got, _ := u.check(); got != nil || u.state().State != "najnovija" {
		return errors.New("ista verzija je ponuđena kao nova")
	}
	served["izdanje.json"], served["izdanje.json.sig"] = oldList, sig
	// a version that came back is skipped for a day
	writeMarker(updMarker{Skip: "9.9.9", Until: time.Now().Add(time.Hour).Unix()})
	if got, _ := u.check(); got != nil || u.state().State != "vracena" {
		return errors.New("vraćena verzija se ponovo nudi")
	}
	writeMarker(updMarker{})
	// swapping keeps the previous program; going back restores it
	exe := filepath.Join(dir, "moba")
	os.WriteFile(exe, []byte("stari"), 0o600)
	if err := swapBinary(exe, []byte("novi")); err != nil {
		return err
	}
	if b, _ := os.ReadFile(exe); string(b) != "novi" {
		return errors.New("novi program nije na mestu")
	}
	if b, _ := os.ReadFile(exe + ".stara"); string(b) != "stari" {
		return errors.New("prethodni program nije sačuvan")
	}
	if err := rollbackBinary(exe); err != nil {
		return err
	}
	if b, _ := os.ReadFile(exe); string(b) != "stari" {
		return errors.New("prethodni program nije vraćen")
	}
	// after the restart: the new version waits for the gateway; failing to start too often goes back
	writeMarker(updMarker{From: "0.0.1", To: "9.9.9"})
	for i := 1; i <= 3; i++ {
		if s := markerStep("9.9.9"); s != "wait" {
			return fmt.Errorf("pokretanje %d posle nadogradnje: %q", i, s)
		}
	}
	if s := markerStep("9.9.9"); s != "back" {
		return errors.New("posle više neuspelih pokretanja nova verzija ostaje")
	}
	if s := markerStep("0.0.1"); s != "" {
		return errors.New("stara verzija misli da je nova")
	}
	// the program says its version (the update starts the new one this way first)
	// (not under "go test": that program runs the tests instead)
	if b := strings.TrimSuffix(filepath.Base(exePath), ".exe"); !strings.HasSuffix(b, ".test") {
		if v, err := probeVersion(exePath); err != nil || v != version {
			return fmt.Errorf("program ne kaže svoju verziju: %q %v", v, err)
		}
	}
	// when: at night, or soon after the start
	day := time.Date(2026, 12, 2, 14, 0, 0, 0, time.Local)
	if updateWindow(day, day.Add(-2*time.Hour)) || !updateWindow(day, day.Add(-5*time.Minute)) || !updateWindow(time.Date(2026, 12, 2, 3, 0, 0, 0, time.Local), day.Add(-30*time.Hour)) {
		return errors.New("pogrešno vreme za nadogradnju")
	}
	return nil
}

func signWith(priv ed25519.PrivateKey, raw []byte) []byte {
	return ed25519.Sign(priv, append([]byte(releaseCtx), raw...))
}
