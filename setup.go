package main

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Setup (0.13.30): MobaSetup.exe is the same program as Moba.exe. Started under
// a name with "setup" in it, it opens a small page in the browser and installs
// itself for this user only (no administrator, no UAC): %LOCALAPPDATA%\Programs\Moba,
// a shortcut in the Start menu and, if chosen, on the desktop, "Start with
// Windows" (checked by default) and an entry in "Apps" for removing it.
// Moba.exe from the ZIP stays portable. The data stays where it always was
// (%APPDATA%\moba), so an installed Moba continues where the portable one stopped.

const (
	installedExe      = "Moba.exe"
	installMarkerFile = "instalacija.json"
	panelHome         = "http://127.0.0.1:7777/"
)

type setupOpts struct {
	Desktop   bool `json:"desktop"`
	Autostart bool `json:"autostart"`
	Launch    bool `json:"launch"`
}

type uninstallInfo struct {
	DisplayName, DisplayVersion, Publisher, DisplayIcon, InstallLocation, UninstallString string
	EstimatedSizeKB                                                                       uint32
}

type installMarker struct {
	Version   string `json:"version"`
	Installed int64  `json:"installed"`
	Desktop   bool   `json:"desktop"`
	Autostart bool   `json:"autostart"`
}

// installOS: what setup does to the system (Windows; a fake one in the self-test).
type installOS interface {
	InstallDir() string
	StartMenuDir() string
	DesktopDir() string
	Shortcut(lnk, target, dir string) error
	SetRun(exe string, on bool) error
	SetUninstall(u uninstallInfo) error
	RemoveUninstall() error
	Launch(exe string, args ...string) error
	StopRunning() // a running Moba (installed or portable) closes, so its program can be replaced
}

// setupLog: what setup did, in instalacija.log next to the program (for help
// when something is missing, e.g. a shortcut).
var setupLogPath string

func setupLog(format string, a ...any) {
	if setupLogPath == "" {
		return
	}
	f, err := os.OpenFile(setupLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644) // #nosec G302 G304 -- dnevnik instalacije u folderu programa
	if err != nil {
		return
	}
	fmt.Fprintf(f, "%s "+format+"\n", append([]any{time.Now().Format("2006-01-02 15:04:05")}, a...)...)
	f.Close()
}

// isSetupName: MobaSetup.exe, also as the browser saves a second copy ("MobaSetup (1).exe").
func isSetupName(exe string) bool {
	return strings.Contains(strings.ToLower(filepath.Base(exe)), "setup")
}

func readInstallMarker(dir string) (installMarker, bool) {
	var m installMarker
	b, err := os.ReadFile(filepath.Join(dir, installMarkerFile))
	if err != nil || json.Unmarshal(b, &m) != nil || m.Version == "" {
		return installMarker{}, false
	}
	return m, true
}

func samePath(a, b string) bool {
	a, _ = filepath.Abs(a)
	b, _ = filepath.Abs(b)
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// copyProgram puts self in place of dst; a running program can be renamed on
// Windows but not overwritten, so the old one is moved aside first.
func copyProgram(self, dst string) (int64, error) {
	in, err := os.Open(self) // #nosec G304 -- sam ovaj program
	if err != nil {
		return 0, err
	}
	defer in.Close()
	tmp := dst + ".novo"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755) // #nosec G302 G304 -- program mora da bude izvršan
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return 0, err
	}
	old := dst + ".staro"
	os.Remove(old)
	if _, err := os.Stat(dst); err == nil {
		if err := os.Rename(dst, old); err != nil {
			os.Remove(tmp)
			return 0, fmt.Errorf("stari program se ne može zameniti: %v", err)
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Rename(old, dst)
		return 0, err
	}
	os.Remove(old) // fails while the old one still runs; the next setup removes it
	return n, nil
}

// links: the shortcuts the last install made (shown on the page).
var links []string

// doInstall installs self and returns the installed program.
func doInstall(o installOS, self string, opt setupOpts) (string, error) {
	dir := o.InstallDir()
	if dir == "" {
		return "", errors.New("nije poznat folder za programe ovog korisnika")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil { // #nosec G301 -- folder programa, kao kod drugih programa
		return "", err
	}
	setupLogPath = filepath.Join(dir, "instalacija.log")
	setupLog("Moba %s: instalacija iz %s (radna površina %v, sa Windowsom %v)", version, self, opt.Desktop, opt.Autostart)
	o.StopRunning()
	dst := filepath.Join(dir, installedExe)
	size := int64(0)
	if !samePath(self, dst) {
		n, err := copyProgram(self, dst)
		if err != nil {
			return "", err
		}
		size = n
	} else if fi, err := os.Stat(dst); err == nil {
		size = fi.Size()
	}
	links = nil
	if sm := o.StartMenuDir(); sm != "" {
		os.MkdirAll(sm, 0o755) // #nosec G301 -- Start meni korisnika
		if err := o.Shortcut(filepath.Join(sm, "Moba.lnk"), dst, dir); err != nil {
			return "", fmt.Errorf("prečica u Start meniju: %v", err)
		}
		links = append(links, filepath.Join(sm, "Moba.lnk"))
	} else {
		setupLog("Windows nije dao folder Start menija")
	}
	switch d := o.DesktopDir(); {
	case d == "" && opt.Desktop:
		setupLog("Windows nije dao folder radne površine")
		return "", errors.New("prečica na radnoj površini: Windows nije dao folder radne površine")
	case d == "":
	case opt.Desktop:
		lnk := filepath.Join(d, "Moba.lnk")
		if err := o.Shortcut(lnk, dst, dir); err != nil {
			setupLog("prečica na radnoj površini %s: %v", lnk, err)
			return "", fmt.Errorf("prečica na radnoj površini (%s): %v", lnk, err)
		}
		if _, err := os.Stat(lnk); err != nil {
			return "", fmt.Errorf("prečica na radnoj površini (%s) nije napravljena: %v", lnk, err)
		}
		links = append(links, lnk)
	default:
		os.Remove(filepath.Join(d, "Moba.lnk"))
	}
	if err := o.SetRun(dst, opt.Autostart); err != nil {
		return "", fmt.Errorf("pokretanje sa Windowsom: %v", err)
	}
	if err := o.SetUninstall(uninstallInfo{
		DisplayName: "Moba", DisplayVersion: version, Publisher: "Moba (mobaweb.net)",
		DisplayIcon: dst + ",0", InstallLocation: dir, UninstallString: `"` + dst + `" uninstall`,
		EstimatedSizeKB: uint32(size / 1024),
	}); err != nil {
		return "", fmt.Errorf("upis za uklanjanje: %v", err)
	}
	mb, _ := json.Marshal(installMarker{Version: version, Installed: time.Now().Unix(), Desktop: opt.Desktop, Autostart: opt.Autostart})
	os.WriteFile(filepath.Join(dir, installMarkerFile), mb, 0o644) // #nosec G306 -- samo verzija i izbori
	if opt.Launch {
		if err := o.Launch(dst, "--tray"); err != nil {
			return dst, fmt.Errorf("Moba je instalirana, ali se nije pokrenula: %v", err)
		}
	}
	return dst, nil
}

// doUninstall takes Moba off the system; the program folder is returned for
// removal after this program ends (it may be the one running).
func doUninstall(o installOS, dataDir string, dataToo bool) (string, error) {
	o.StopRunning()
	o.SetRun("", false)
	if sm := o.StartMenuDir(); sm != "" {
		os.Remove(filepath.Join(sm, "Moba.lnk"))
	}
	if d := o.DesktopDir(); d != "" {
		os.Remove(filepath.Join(d, "Moba.lnk"))
	}
	if err := o.RemoveUninstall(); err != nil {
		return "", err
	}
	if dataToo && dataDir != "" {
		if err := os.RemoveAll(dataDir); err != nil {
			return "", fmt.Errorf("podaci nisu obrisani: %v", err)
		}
	}
	return o.InstallDir(), nil
}

// ---------- the setup page ----------

type setupServer struct {
	o     installOS
	self  string
	token string
	mu    sync.Mutex
	busy  bool
	done  chan struct{}
	once  sync.Once
}

func newSetupServer(o installOS, self string) *setupServer {
	return &setupServer{o: o, self: self, token: randHex(16), done: make(chan struct{})}
}

func (s *setupServer) finish(after time.Duration) {
	go func() {
		time.Sleep(after)
		s.once.Do(func() { close(s.done) })
	}()
}

func (s *setupServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	switch r.URL.Path {
	case "/favicon.ico":
		serveFavicon(w, r)
		return
	case "/", "/s/" + s.token + "/":
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/s/"+s.token+"/", http.StatusFound)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src data: 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self' "+strings.TrimSuffix(panelHome, "/"))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, s.page(setupEN(r)))
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	// the token is in the page only: another site in the browser cannot install
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Moba-Setup")), []byte(s.token)) != 1 {
		http.Error(w, "zabranjeno", http.StatusForbidden)
		return
	}
	s.mu.Lock()
	if s.busy {
		s.mu.Unlock()
		http.Error(w, "instalacija je već u toku", http.StatusConflict)
		return
	}
	s.busy = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.busy = false; s.mu.Unlock() }()
	switch r.URL.Path {
	case "/s/" + s.token + "/instaliraj":
		var opt setupOpts
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&opt); err != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		exe, err := doInstall(s.o, s.self, opt)
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error(), "installed": exe != ""})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "exe": exe, "panel": panelHome, "launch": opt.Launch, "links": links})
		s.finish(90 * time.Second) // the page waits for the new Moba's panel
	case "/s/" + s.token + "/portabl":
		s.o.StopRunning()
		if err := s.o.Launch(s.self, "--portabl"); err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true, "panel": panelHome})
		s.finish(30 * time.Second)
	case "/s/" + s.token + "/zatvori":
		writeJSON(w, map[string]any{"ok": true})
		s.finish(300 * time.Millisecond)
	default:
		http.NotFound(w, r)
	}
}

// setupEN: the page in English unless the browser asks for Serbian (or a close language).
func setupEN(r *http.Request) bool {
	l := strings.ToLower(strings.TrimSpace(r.Header.Get("Accept-Language")))
	for _, p := range []string{"sr", "hr", "bs", "sh", "cnr", "mk", "sl"} {
		if strings.HasPrefix(l, p) {
			return false
		}
	}
	return l != ""
}

func (s *setupServer) page(en bool) string {
	t := func(sr, e string) string {
		if en {
			return e
		}
		return sr
	}
	m, had := readInstallMarker(s.o.InstallDir())
	title := t("Instalacija Mobe", "Installing Moba")
	lead := t("Moba se instalira samo za tebe, bez administratorske lozinke, u folder sa ostalim programima. Sajt i podešavanja koje već imaš ostaju.",
		"Moba is installed for you only, without an administrator password, in the folder with your other programs. The site and settings you already have stay.")
	btn := t("Instaliraj", "Install")
	if had {
		if m.Version == version {
			title, lead, btn = t("Moba "+version+" je već instalirana", "Moba "+version+" is already installed"),
				t("Možeš da je instaliraš ponovo, npr. da vratiš prečice. Sajt i podešavanja ostaju.", "You can install it again, e.g. to bring back the shortcuts. The site and settings stay."),
				t("Instaliraj ponovo", "Install again")
		} else {
			title, lead, btn = t("Nadogradnja Mobe", "Upgrading Moba"),
				t("Instalirana je Moba "+m.Version+". Nova verzija dolazi na njeno mesto; sajt, podaci i podešavanja ostaju.", "Moba "+m.Version+" is installed. The new version takes its place; the site, data and settings stay."),
				t("Nadogradi na "+version, "Upgrade to "+version)
		}
	}
	desk, auto := "checked", "checked"
	if had && !m.Desktop {
		desk = ""
	}
	if had && !m.Autostart {
		auto = ""
	}
	msgs, _ := json.Marshal(map[string]string{
		"busy":     t("Instaliram…", "Installing…"),
		"opening":  t("Instalirano. Otvaram Mobu…", "Installed. Opening Moba…"),
		"done":     t("Instalirano. Mobu pokrećeš iz Start menija; ovaj prozor možeš da zatvoriš.", "Installed. Start Moba from the Start menu; you can close this window."),
		"failed":   t("Instalacija nije uspela.", "The installation failed."),
		"noPanel":  t("Moba se još nije javila. Pokreni je iz Start menija (Moba).", "Moba has not answered yet. Start it from the Start menu (Moba)."),
		"portBusy": t("Pokrećem Mobu bez instalacije…", "Starting Moba without installing…"),
		"portDone": t("Moba je pokrenuta bez instalacije; panel se otvara u novoj kartici. Ovaj prozor možeš da zatvoriš.", "Moba is running without installing; the panel opens in a new tab. You can close this window."),
		"portFail": t("Moba se nije pokrenula.", "Moba did not start."),
		"links":    t("Prečice:", "Shortcuts:"),
	})
	icon := "data:image/png;base64," + base64.StdEncoding.EncodeToString(iconPNG(64))
	r := strings.NewReplacer("{{LANG}}", t("sr", "en"), "{{TITLE}}", html.EscapeString(title), "{{LEAD}}", html.EscapeString(lead), "{{BTN}}", html.EscapeString(btn),
		"{{VER}}", version, "{{DIR}}", html.EscapeString(s.o.InstallDir()), "{{DESK}}", desk, "{{AUTO}}", auto,
		"{{TOKEN}}", s.token, "{{ICON}}", icon, "{{PANEL}}", panelHome, "{{MSG}}", string(msgs),
		"{{SUB}}", t("sajt sa tvog računara", "a website from your own computer"),
		"{{L_AUTO}}", t("Pokreni sa Windowsom", "Start with Windows"),
		"{{S_AUTO}}", t("Moba se posle paljenja računara tiho pokrene pored sata, pa je sajt dostupan i kad zaboraviš da je uključiš.", "Moba starts quietly by the clock when the computer starts, so the site is up even when you forget to start it."),
		"{{L_DESK}}", t("Prečica na radnoj površini", "Desktop shortcut"),
		"{{S_DESK}}", t("Prečica u Start meniju se pravi uvek.", "A Start menu shortcut is always made."),
		"{{L_RUN}}", t("Otvori Mobu posle instalacije", "Open Moba after installing"),
		"{{FOLDER}}", t("Folder", "Folder"),
		"{{PORT}}", t("Pokreni bez instalacije", "Run without installing"))
	return r.Replace(setupHTML)
}

const setupHTML = `<!doctype html><html lang="{{LANG}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{TITLE}}</title><link rel="icon" href="/favicon.ico">
<style>
:root{--bg:#f4f7fc;--card:#fff;--ink:#141d38;--muted:#6b7693;--fire:#1f6fe5;--fire-d:#1657b8;--soft:#e8f0fd;--ok:#1c7a4c;--bad:#b3261e;--line:#dfe5f1}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:15px/1.55 "Segoe UI",system-ui,sans-serif;display:flex;min-height:100vh;align-items:center;justify-content:center;padding:24px}
.box{background:var(--card);border:1px solid var(--line);border-radius:16px;max-width:520px;width:100%;padding:32px 32px 26px;box-shadow:0 10px 30px rgba(20,29,56,.07)}
.top{display:flex;gap:14px;align-items:center;margin-bottom:14px}.top img{width:48px;height:48px}.top h1{font-size:21px;margin:0;line-height:1.25}.top span{color:var(--muted);font-size:13px}
p{margin:0 0 18px;color:#3a4566}
label{display:flex;gap:10px;align-items:flex-start;padding:10px 0;border-top:1px solid var(--line);cursor:pointer}label:last-of-type{border-bottom:1px solid var(--line)}
input[type=checkbox]{flex:none;width:18px;height:18px;margin:2px 0 0;accent-color:var(--fire)}label b{font-weight:600;display:block}label small{color:var(--muted);font-size:13px}
.where{font-size:12.5px;color:var(--muted);margin:14px 0 20px;word-break:break-all}
.row{display:flex;gap:10px;align-items:center;flex-wrap:wrap}
button{font:inherit;font-weight:600;border-radius:10px;padding:11px 20px;border:1px solid var(--fire);background:var(--fire);color:#fff;cursor:pointer}button:hover{background:var(--fire-d)}
button.ghost{background:#fff;color:var(--fire)}button.ghost:hover{background:var(--soft)}button:disabled{opacity:.55;cursor:default}
button:focus-visible,input:focus-visible{outline:3px solid #9cc0f5;outline-offset:2px}
#msg{margin-top:16px;font-size:14px}#msg.err{color:var(--bad)}#msg.ok{color:var(--ok)}
.sp{display:inline-block;width:14px;height:14px;border:2px solid var(--soft);border-top-color:var(--fire);border-radius:50%;animation:r 1s linear infinite;vertical-align:-2px;margin-right:8px}
@keyframes r{to{transform:rotate(360deg)}}@media(prefers-reduced-motion:reduce){.sp{animation:none}}
</style></head><body><main class="box">
<div class="top"><img src="{{ICON}}" alt=""><div><h1>{{TITLE}}</h1><span>Moba {{VER}} · {{SUB}}</span></div></div>
<p>{{LEAD}}</p>
<form id="f">
<label><input type="checkbox" id="auto" {{AUTO}}><span><b>{{L_AUTO}}</b><small>{{S_AUTO}}</small></span></label>
<label><input type="checkbox" id="desk" {{DESK}}><span><b>{{L_DESK}}</b><small>{{S_DESK}}</small></span></label>
<label><input type="checkbox" id="run" checked><span><b>{{L_RUN}}</b></span></label>
<div class="where">{{FOLDER}}: {{DIR}}</div>
<div class="row"><button type="submit" id="go">{{BTN}}</button><button type="button" class="ghost" id="port">{{PORT}}</button></div>
</form>
<div id="msg" role="status" aria-live="polite"></div>
</main>
<script>
const M={{MSG}},TOK='{{TOKEN}}',PANEL='{{PANEL}}',$=id=>document.getElementById(id),msg=$('msg');
function say(t,c,spin){msg.className=c||'';msg.textContent='';if(spin){const s=document.createElement('span');s.className='sp';msg.appendChild(s)}msg.appendChild(document.createTextNode(t))}
function lock(on){$('go').disabled=on;$('port').disabled=on}
async function post(p,body){const r=await fetch(p,{method:'POST',headers:{'Content-Type':'application/json','X-Moba-Setup':TOK},body:JSON.stringify(body||{})});if(!r.ok)throw new Error(await r.text());return r.json()}
function waitPanel(){let n=0;const t=setInterval(async()=>{n++;try{await fetch(PANEL+'favicon.ico',{mode:'no-cors',cache:'no-store'});clearInterval(t);location.href=PANEL}catch(e){if(n>60){clearInterval(t);say(M.noPanel,'err')}}},1000)}
$('f').onsubmit=async e=>{e.preventDefault();lock(true);say(M.busy,'',true);
 try{const r=await post('instaliraj',{autostart:$('auto').checked,desktop:$('desk').checked,launch:$('run').checked});
  if(!r.ok){say(r.error||M.failed,'err');lock(false);return}
  const ln=(r.links||[]).length?' '+M.links+' '+r.links.join(' · '):'';
  if(r.launch){say(M.opening+ln,'ok',true);waitPanel()}else say(M.done+ln,'ok')}
 catch(err){say(err.message,'err');lock(false)}};
$('port').onclick=async()=>{lock(true);say(M.portBusy,'',true);
 try{const r=await post('portabl');if(!r.ok){say(r.error||M.portFail,'err');lock(false);return}say(M.portDone,'ok')}catch(err){say(err.message,'err');lock(false)}};
</script></body></html>`

// setupDownload: the gateway links to MobaSetup.exe (since 0.13.30, so that
// older, portable Mobas get the page with both choices). An installed Moba is
// updated with MobaSetup.exe, a portable one with Moba.exe from the same folder,
// and is offered MobaSetup.exe as the second choice ("install Moba").
func setupDownload(download string, installed bool) (main, setup string) {
	dir, file := download[:strings.LastIndex(download, "/")+1], download[strings.LastIndex(download, "/")+1:]
	if file != "Moba.exe" && file != "MobaSetup.exe" {
		return download, "" // another platform or an unknown link: as given
	}
	if installed {
		return dir + "MobaSetup.exe", ""
	}
	if file == "MobaSetup.exe" {
		return dir + "Moba.exe", download
	}
	return download, "" // an older gateway: only Moba.exe is there
}
