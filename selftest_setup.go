package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
)

// fakeInstall records what setup asks of Windows.
type fakeInstall struct {
	root      string
	run       string // the program in "Start with Windows" ("" = off)
	uninst    *uninstallInfo
	launched  []string
	stopped   int
	launchErr error
}

func (f *fakeInstall) InstallDir() string   { return filepath.Join(f.root, "Programs", "Moba") }
func (f *fakeInstall) StartMenuDir() string { return filepath.Join(f.root, "Start") }
func (f *fakeInstall) DesktopDir() string   { return filepath.Join(f.root, "Desktop") }
func (f *fakeInstall) Shortcut(lnk, target, dir string) error {
	return writeShellLink(lnk, target, dir, "Moba")
}
func (f *fakeInstall) SetRun(exe string, on bool) error {
	f.run = ""
	if on {
		f.run = exe
	}
	return nil
}
func (f *fakeInstall) SetUninstall(u uninstallInfo) error { f.uninst = &u; return nil }
func (f *fakeInstall) RemoveUninstall() error             { f.uninst = nil; return nil }
func (f *fakeInstall) Launch(exe string, args ...string) error {
	f.launched = append(f.launched, exe+" "+strings.Join(args, " "))
	return f.launchErr
}
func (f *fakeInstall) StopRunning() { f.stopped++ }

// setupWindows (0.13.30): MobaSetup.exe installs the program for this user,
// with shortcuts, "Start with Windows" checked by default and an entry for
// removing it; again over itself as an upgrade; the page cannot be driven by
// another site; removing keeps the data unless asked.
func (t *selfTest) setupWindows() error {
	root := filepath.Join(t.root, "setup")
	f := &fakeInstall{root: root}
	self := filepath.Join(root, "Preuzimanja", "MobaSetup (1).exe")
	os.MkdirAll(filepath.Dir(self), 0o700)
	os.MkdirAll(f.DesktopDir(), 0o700) // the desktop always exists; the Start menu folder is made by setup
	os.WriteFile(self, []byte("program 1"), 0o600)

	for name, want := range map[string]bool{"MobaSetup.exe": true, "MobaSetup (1).exe": true, "mobasetup.EXE": true, "Moba.exe": false, "moba-windows-amd64.exe": false} {
		if isSetupName(`C:\Users\x\Downloads\`+name) != want {
			return fmt.Errorf("%s: setup je %v", name, !want)
		}
	}

	// the shortcut a computer without PowerShell gets, read back
	lnk := filepath.Join(root, "proba.lnk")
	target := `C:\Users\Miloš\AppData\Local\Programs\Moba\Moba.exe`
	if err := writeShellLink(lnk, target, `C:\Users\Miloš\AppData\Local\Programs\Moba`, "Moba"); err != nil {
		return err
	}
	if b, _ := os.ReadFile(lnk); true {
		if got, err := shellLinkTarget(b); err != nil || got != target {
			return fmt.Errorf("prečica vodi na %q (%v)", got, err)
		}
	}

	// the page: default choices, a token, and nothing without the token
	s := newSetupServer(f, self)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept-Language", "sr-RS,sr;q=0.9,en;q=0.8")
		s.ServeHTTP(rec, req)
		return rec
	}
	post := func(path, body, tok string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		if tok != "" {
			req.Header.Set("X-Moba-Setup", tok)
		}
		s.ServeHTTP(rec, req)
		var m map[string]any
		json.Unmarshal(rec.Body.Bytes(), &m)
		return rec.Code, m
	}
	if rec := get("/"); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/s/"+s.token+"/" {
		return fmt.Errorf("početna setup-a: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	page := get("/s/" + s.token + "/").Body.String()
	for _, want := range []string{`id="auto" checked`, `id="desk" checked`, `id="run" checked`, ">Instaliraj<", "Pokreni sa Windowsom", s.token} {
		if !strings.Contains(page, want) {
			return fmt.Errorf("na stranici setup-a nema %q", want)
		}
	}
	en := httptest.NewRecorder()
	er := httptest.NewRequest(http.MethodGet, "/s/"+s.token+"/", nil)
	er.Header.Set("Accept-Language", "en-US,en;q=0.9")
	s.ServeHTTP(en, er)
	if b := en.Body.String(); !strings.Contains(b, ">Install<") || !strings.Contains(b, "Start with Windows") || !strings.Contains(b, `id="auto" checked`) {
		return errors.New("stranica setup-a na engleskom")
	}
	if code, _ := post("/s/"+s.token+"/instaliraj", `{"autostart":true}`, ""); code != http.StatusForbidden {
		return fmt.Errorf("instalacija bez ključa stranice: %d", code)
	}
	if code, _ := post("/s/"+s.token+"/instaliraj", `{"autostart":true}`, "pogresan"); code != http.StatusForbidden {
		return fmt.Errorf("instalacija sa pogrešnim ključem: %d", code)
	}
	if len(f.launched) > 0 || f.stopped > 0 {
		return errors.New("bez ključa je nešto urađeno")
	}

	// install with the defaults
	code, res := post("/s/"+s.token+"/instaliraj", `{"autostart":true,"desktop":true,"launch":true}`, s.token)
	exe := filepath.Join(f.InstallDir(), "Moba.exe")
	if l, _ := res["links"].([]any); len(l) != 2 {
		return fmt.Errorf("stranica ne kaže gde su prečice: %v", res["links"])
	}
	if b, _ := os.ReadFile(filepath.Join(f.InstallDir(), "instalacija.log")); !strings.Contains(string(b), "radna površina true") {
		return errors.New("nema dnevnika instalacije")
	}
	if code != 200 || res["ok"] != true || res["exe"] != exe {
		return fmt.Errorf("instalacija: %d %v", code, res)
	}
	if b, _ := os.ReadFile(exe); string(b) != "program 1" {
		return errors.New("program nije prepisan u folder za programe")
	}
	for _, l := range []string{filepath.Join(f.StartMenuDir(), "Moba.lnk"), filepath.Join(f.DesktopDir(), "Moba.lnk")} {
		b, err := os.ReadFile(l)
		if err != nil {
			return fmt.Errorf("nema prečice %s", l)
		}
		if got, _ := shellLinkTarget(b); got != exe {
			return fmt.Errorf("prečica %s vodi na %q", l, got)
		}
	}
	if f.run != exe {
		return fmt.Errorf("pokretanje sa Windowsom: %q", f.run)
	}
	if f.uninst == nil || f.uninst.UninstallString != `"`+exe+`" uninstall` || f.uninst.DisplayVersion != version || f.uninst.InstallLocation != f.InstallDir() {
		return fmt.Errorf("upis za uklanjanje: %+v", f.uninst)
	}
	if f.stopped != 1 || len(f.launched) != 1 || f.launched[0] != exe+" --tray" {
		return fmt.Errorf("pokrenuta Moba posle instalacije: zaustavljeno %d, pokrenuto %v", f.stopped, f.launched)
	}
	if m, ok := readInstallMarker(f.InstallDir()); !ok || m.Version != version || !m.Autostart || !m.Desktop {
		return fmt.Errorf("zapis o instalaciji: %+v", m)
	}

	// again, as an upgrade: the page says so and remembers the choices; the
	// running program is replaced; unchecked choices are taken off
	page = get("/s/" + s.token + "/").Body.String()
	if !strings.Contains(page, "je već instalirana") || !strings.Contains(page, ">Instaliraj ponovo<") {
		return errors.New("stranica ne zna da je Moba već instalirana")
	}
	os.WriteFile(filepath.Join(f.InstallDir(), installMarkerFile), []byte(`{"version":"0.1.0","desktop":false,"autostart":true}`), 0o600)
	page = get("/s/" + s.token + "/").Body.String()
	if !strings.Contains(page, ">Nadogradi na "+version+"<") || strings.Contains(page, `id="desk" checked`) || !strings.Contains(page, `id="auto" checked`) {
		return errors.New("stranica za nadogradnju ne pamti izbore ili ne nudi nadogradnju")
	}
	os.WriteFile(self, []byte("program 2"), 0o600)
	if code, res := post("/s/"+s.token+"/instaliraj", `{"autostart":false,"desktop":false,"launch":false}`, s.token); code != 200 || res["ok"] != true {
		return fmt.Errorf("ponovna instalacija: %d %v", code, res)
	}
	if b, _ := os.ReadFile(exe); string(b) != "program 2" {
		return errors.New("nadogradnja nije zamenila program")
	}
	if _, err := os.Stat(exe + ".staro"); err == nil {
		return errors.New("stari program je ostao pored novog")
	}
	if _, err := os.Stat(filepath.Join(f.DesktopDir(), "Moba.lnk")); err == nil {
		return errors.New("prečica na radnoj površini ostala, a nije izabrana")
	}
	if _, err := os.Stat(filepath.Join(f.StartMenuDir(), "Moba.lnk")); err != nil {
		return errors.New("prečica u Start meniju nestala")
	}
	if f.run != "" || len(f.launched) != 1 || f.stopped != 2 {
		return fmt.Errorf("bez pokretanja sa Windowsom i bez otvaranja: %q %v %d", f.run, f.launched, f.stopped)
	}

	if p := get("/s/" + s.token + "/").Body.String(); strings.Contains(p, `id="auto" checked`) || strings.Contains(p, `id="desk" checked`) {
		return errors.New("posle instalacije bez pokretanja sa Windowsom stranica opet nudi čekirano")
	}

	// a Moba that does not start: said plainly
	f.launchErr = errors.New("pristup odbijen")
	if _, res := post("/s/"+s.token+"/instaliraj", `{"autostart":true,"launch":true}`, s.token); res["ok"] != false || !strings.Contains(fmt.Sprint(res["error"]), "nije pokrenula") {
		return fmt.Errorf("neuspelo pokretanje: %v", res)
	}
	f.launchErr = nil

	// run without installing
	if _, res := post("/s/"+s.token+"/portabl", ``, s.token); res["ok"] != true || f.launched[len(f.launched)-1] != self+" --portabl" {
		return fmt.Errorf("bez instalacije: %v %v", res, f.launched)
	}

	// the update link: the gateway gives MobaSetup.exe (older Mobas get the page with both
	// choices); an installed Moba takes it, a portable one Moba.exe and is offered setup
	const base = "https://mobaweb.net/preuzmi/k/0.13.30/"
	for _, c := range []struct {
		in        string
		installed bool
		main, alt string
	}{
		{base + "MobaSetup.exe", true, base + "MobaSetup.exe", ""},
		{base + "MobaSetup.exe", false, base + "Moba.exe", base + "MobaSetup.exe"},
		{base + "Moba.exe", true, base + "MobaSetup.exe", ""},
		{base + "Moba.exe", false, base + "Moba.exe", ""},
		{"", false, "", ""},
		{"https://mobaweb.net/pristup.html#preuzimanje", true, "https://mobaweb.net/pristup.html#preuzimanje", ""},
	} {
		if m, a := setupDownload(c.in, c.installed); m != c.main || a != c.alt {
			return fmt.Errorf("link za novu verziju %q (instalirana %v): %q %q", c.in, c.installed, m, a)
		}
	}

	// removing: shortcuts, "Start with Windows" and the entry go; the data stays unless asked
	data := filepath.Join(root, "AppData", "moba")
	os.MkdirAll(filepath.Join(data, "node"), 0o700)
	os.WriteFile(filepath.Join(data, "node", "identity.key"), []byte("k"), 0o600)
	f.run = exe
	dir, err := doUninstall(f, data, false)
	if err != nil || dir != f.InstallDir() {
		return fmt.Errorf("uklanjanje: %q %v", dir, err)
	}
	if f.run != "" || f.uninst != nil {
		return errors.New("posle uklanjanja ostalo je pokretanje sa Windowsom ili upis u Aplikacije")
	}
	if _, err := os.Stat(filepath.Join(f.StartMenuDir(), "Moba.lnk")); err == nil {
		return errors.New("posle uklanjanja ostala je prečica u Start meniju")
	}
	if _, err := os.Stat(filepath.Join(data, "node", "identity.key")); err != nil {
		return errors.New("uklanjanje je obrisalo podatke, a nije traženo")
	}
	if _, err := doUninstall(f, data, true); err != nil {
		return err
	}
	if _, err := os.Stat(data); err == nil {
		return errors.New("podaci nisu obrisani, a traženo je")
	}
	return nil
}
