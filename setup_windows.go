//go:build windows

package main

import (
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	procSHGetKnownFolderPath = shell32.NewProc("SHGetKnownFolderPath")
	procRegCreateKeyExW      = advapi32.NewProc("RegCreateKeyExW")
	procRegDeleteTreeW       = advapi32.NewProc("RegDeleteTreeW")
	folderDesktop            = syscall.GUID{Data1: 0xB4BFCC3A, Data2: 0xDB2C, Data3: 0x424C, Data4: [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
	folderPrograms           = syscall.GUID{Data1: 0xA77F5D77, Data2: 0x2E2B, Data3: 0x44C3, Data4: [8]byte{0xA6, 0xA2, 0xAB, 0xA6, 0x01, 0x05, 0x4A, 0x51}}
	folderUserProgramFiles   = syscall.GUID{Data1: 0x5CD7AEE2, Data2: 0x2219, Data3: 0x4A67, Data4: [8]byte{0xB8, 0x5D, 0x6C, 0x9C, 0xE1, 0x56, 0x60, 0xCB}}
	uninstallKey             = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Moba`
	mbYesNo, mbIconQ, mbDef2 = uintptr(0x4), uintptr(0x20), uintptr(0x100)
	idYes                    = uintptr(6)
)

// knownFolder: the user's real folder (the desktop may be in OneDrive).
func knownFolder(id *syscall.GUID) string {
	var p *uint16
	if r, _, _ := procSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&p))); r != 0 || p == nil {
		return ""
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	return syscall.UTF16ToString(unsafe.Slice(p, 32768))
}

type winInstall struct{}

func (winInstall) InstallDir() string {
	if d := knownFolder(&folderUserProgramFiles); d != "" { // %LOCALAPPDATA%\Programs
		return filepath.Join(d, "Moba")
	}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "Programs", "Moba")
	}
	return ""
}
func (winInstall) StartMenuDir() string { return knownFolder(&folderPrograms) }

// DesktopDir: the desktop the user sees (it may be moved to OneDrive, with a
// translated name); if Windows does not say, the usual places.
func (winInstall) DesktopDir() string {
	if d := knownFolder(&folderDesktop); d != "" {
		return d
	}
	if out, err := hiddenCmd("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "[Environment]::GetFolderPath('Desktop')").Output(); err == nil {
		if d := strings.TrimSpace(string(out)); d != "" {
			return d
		}
	}
	for _, d := range []string{filepath.Join(os.Getenv("OneDrive"), "Desktop"), filepath.Join(os.Getenv("USERPROFILE"), "Desktop")} {
		if fi, err := os.Stat(d); err == nil && fi.IsDir() && filepath.IsAbs(d) {
			return d
		}
	}
	return ""
}

// Shortcut: through the Windows shell (PowerShell, the paths in the
// environment, not in the command); if that is blocked, written directly.
func (winInstall) Shortcut(lnk, target, dir string) error {
	ps := `$s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:MOBA_LNK);$s.TargetPath=$env:MOBA_EXE;$s.WorkingDirectory=$env:MOBA_DIR;$s.IconLocation=$env:MOBA_EXE+',0';$s.Description='Moba: sajt sa tvog računara';$s.Save()`
	c := hiddenCmd("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", ps)
	c.Env = append(os.Environ(), "MOBA_LNK="+lnk, "MOBA_EXE="+target, "MOBA_DIR="+dir)
	out, err := c.CombinedOutput()
	if fi, serr := os.Stat(lnk); err == nil && serr == nil && fi.Size() > 0 {
		setupLog("prečica (PowerShell): %s", lnk)
		return nil
	}
	setupLog("PowerShell nije napravio prečicu %s: %v %s", lnk, err, strings.TrimSpace(string(out)))
	if err := writeShellLink(lnk, target, dir, "Moba"); err != nil {
		return err
	}
	setupLog("prečica (Moba): %s", lnk)
	return nil
}

func (winInstall) SetRun(exe string, on bool) error { return setAutostartPath(exe, on) }

func regSetString(k syscall.Handle, name, val string) error {
	n, _ := syscall.UTF16PtrFromString(name)
	v, _ := syscall.UTF16FromString(val)
	if r, _, _ := procRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(n)), 0, regSZ, uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)*2)); r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func regSetDword(k syscall.Handle, name string, val uint32) error {
	n, _ := syscall.UTF16PtrFromString(name)
	if r, _, _ := procRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(n)), 0, 4 /* REG_DWORD */, uintptr(unsafe.Pointer(&val)), 4); r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func (winInstall) SetUninstall(u uninstallInfo) error {
	var k syscall.Handle
	key, _ := syscall.UTF16PtrFromString(uninstallKey)
	if r, _, _ := procRegCreateKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(key)), 0, 0, 0, keySetValue, 0, uintptr(unsafe.Pointer(&k)), 0); r != 0 {
		return syscall.Errno(r)
	}
	defer procRegCloseKey.Call(uintptr(k))
	for _, kv := range [][2]string{{"DisplayName", u.DisplayName}, {"DisplayVersion", u.DisplayVersion}, {"Publisher", u.Publisher},
		{"DisplayIcon", u.DisplayIcon}, {"InstallLocation", u.InstallLocation}, {"UninstallString", u.UninstallString},
		{"URLInfoAbout", "https://mobaweb.net"}, {"InstallDate", time.Now().Format("20060102")}} {
		if err := regSetString(k, kv[0], kv[1]); err != nil {
			return err
		}
	}
	regSetDword(k, "NoModify", 1)
	regSetDword(k, "NoRepair", 1)
	return regSetDword(k, "EstimatedSize", u.EstimatedSizeKB)
}

func (winInstall) RemoveUninstall() error {
	key, _ := syscall.UTF16PtrFromString(uninstallKey)
	if r, _, _ := procRegDeleteTreeW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(key))); r != 0 && r != 2 { // 2: there is no such key
		return syscall.Errno(r)
	}
	return nil
}

// Launch starts the program like a double-click: with its own console, which it hides itself.
func (winInstall) Launch(exe string, args ...string) error {
	c := exec.Command(exe, args...) // #nosec G204 -- instalirana ili ova ista Moba
	c.Dir = filepath.Dir(exe)
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000010} // CREATE_NEW_CONSOLE
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

func (winInstall) StopRunning() { quitRunning(panelHome, "127.0.0.1:7777") }

func setupMode() bool {
	exe, err := os.Executable()
	return err == nil && isSetupName(exe)
}

// installedHere: this Moba runs from the installed folder (the panel then offers MobaSetup.exe for updates).
func installedHere() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return samePath(filepath.Dir(exe), winInstall{}.InstallDir())
}

// runSetup: the setup page on a free local port, in the browser.
func runSetup() {
	guiMode = hideConsoleIfOwned()
	self, err := os.Executable()
	if err != nil {
		fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fatal(err)
	}
	s := newSetupServer(winInstall{}, self)
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	openBrowser("http://" + ln.Addr().String() + "/")
	select {
	case <-s.done:
	case <-time.After(2 * time.Hour):
	}
}

func askYesNo(msg string) bool {
	t, _ := syscall.UTF16PtrFromString("Moba")
	m, _ := syscall.UTF16PtrFromString(msg)
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbYesNo|mbIconQ|mbDef2|mbTopMost)
	return r == idYes
}

func showInfo(msg string) {
	t, _ := syscall.UTF16PtrFromString("Moba")
	m, _ := syscall.UTF16PtrFromString(msg)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40|mbTopMost)
}

// runUninstall: "Uninstall" in Windows settings → Apps.
func runUninstall() {
	guiMode = hideConsoleIfOwned()
	if !askYesNo("Ukloniti Mobu sa ovog računara?\n\nSajt na mobaweb.rs prestaje da radi dok ga ne pokreneš sa nekog računara. Nalog na mobaweb.net ostaje.") {
		return
	}
	data := filepath.Dir(defaultDataDir("node"))
	dataToo := askYesNo("Obrisati i podatke Mobe (sajt, ključ sajta, poruke, podešavanja)?\n\n„Ne“ ih ostavlja u " + data + ", pa nova instalacija nastavlja gde si stao. Pre brisanja sačuvaj rezervnu kopiju ili ključ za oporavak.\n\nObrisati podatke?")
	dir, err := doUninstall(winInstall{}, data, dataToo)
	if err != nil {
		showError("Uklanjanje nije uspelo: " + err.Error())
		return
	}
	// the program folder goes after this program ends (it is the one running)
	if dir != "" && strings.EqualFold(filepath.Base(dir), "Moba") {
		c := hiddenCmd("cmd.exe")
		c.SysProcAttr.CmdLine = `cmd.exe /c ping -n 3 127.0.0.1 >nul & rmdir /s /q "` + dir + `"` // cmd ne razume Go-ove navodnike
		c.Start()
	}
	showInfo("Moba je uklonjena.")
}

// quitRunning: the Moba answering on the panel, of any version, is asked to
// close (setup replaces its program); true when its ports are free.
func quitRunning(panelURL, panelAddr string) bool {
	if portFree(panelAddr) {
		return true
	}
	tok, _ := os.ReadFile(panelTokenPath())
	asked := false
	if t := strings.TrimSpace(string(tok)); t != "" {
		c := &http.Client{Timeout: 3 * time.Second}
		req, _ := http.NewRequest("POST", panelURL+"api/quit", strings.NewReader(`{"version":"`+myVersion+`"}`)) // #nosec G704 -- adresa je lokalni panel 127.0.0.1
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Moba-Panel", t)
		if resp, err := c.Do(req); err == nil { // #nosec G704 -- adresa je lokalni panel 127.0.0.1
			asked = resp.StatusCode == http.StatusOK
			resp.Body.Close()
		}
	}
	if !asked && !forceCloseOld(panelAddr) {
		return false
	}
	for i := 0; i < 75; i++ {
		if portFree(panelAddr) && portFree("127.0.0.1:8080") {
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

// 0.29.0: the same names as on macOS and Linux (autostart_unix.go); setAutostart is in tray_windows.go.
func translocated(string) bool { return false }
func runLinuxService() error   { return errors.New("ovo je za Linux") }
