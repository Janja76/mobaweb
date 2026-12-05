package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const version = "0.38.0"

const usage = `Moba ` + version + ` — hostuj sajt sa svog kompjutera

Bez komande (dupli klik): pokreće lokalnu kapiju i čvor i otvara panel.

Komande:
  moba node     pokreće čvor na tvom kompjuteru (tunel + panel + komšije)
  moba gateway  pokreće kapiju na serveru sa javnom IP adresom
  moba publish  objavljuje folder (preko Mobe koja radi, ili jednokratno); pre toga proveri sajt
  moba check    proverava folder sajta (linkovi, slike, ključevi u fajlovima…)
  moba status   stanje: adresa, kapija, poslednja objava, nalog
  moba history  poslednjih 20 objava
  moba rollback <broj>  ponovo objavljuje stariju verziju iz istorije
  moba selftest proverava sve funkcije kapije i Mobe na privremenoj kapiji (ne dira pravu)
  moba id       ispisuje identitet (ime sajta) ovog čvora

Primeri:
  moba gateway -listen :8080 -public http://moj-server.rs:8080
  moba node -gateway http://moj-server.rs:8080
  moba publish -gateway http://moj-server.rs:8080 ./moj-sajt

Pokreni "moba <komanda> -h" za sve opcije.
`

func defaultDataDir(name string) string {
	if d, err := os.UserConfigDir(); err == nil {
		dir := filepath.Join(d, "moba", name)
		// The project was called Hearth before: move old data over once.
		old := filepath.Join(d, "hearth", name)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			if _, err := os.Stat(old); err == nil {
				os.MkdirAll(filepath.Dir(dir), 0o700)
				if os.Rename(old, dir) == nil {
					log.Printf("podaci prebačeni iz %s", old)
				}
			}
		}
		return dir
	}
	return filepath.Join(".", ".moba-"+name)
}

func main() {
	log.SetFlags(log.Ltime)
	loadBrand()
	if len(os.Args) < 2 {
		if setupMode() { // MobaSetup.exe: install for this user (Windows)
			runSetup()
			return
		}
		runStart(false)
		return
	}
	if os.Args[1] == "--portabl" { // from setup: "run without installing"
		runStart(false)
		return
	}
	if os.Args[1] == "--tray" { // started with Windows: stay quietly in the tray
		runStart(true)
		return
	}
	cmd, args := os.Args[1], os.Args[2:]
	switch cmd {
	case "setup":
		runSetup()
	case "uninstall":
		runUninstall()
	case "help", "-h", "--help", "/?":
		fmt.Print(usage)
	case "make-icon":
		fs := flag.NewFlagSet("make-icon", flag.ExitOnError)
		out := fs.String("out", ".", "folder")
		fs.Parse(os.Args[2:])
		if err := makeIcons(*out); err != nil {
			fatal(err.Error())
		}
		fmt.Println("moba.ico i rsrc_windows_amd64.syso u", *out)
	case "gateway-backup":
		// encrypted copy of the gateway's data, for the nightly backup on the server
		fs := flag.NewFlagSet("gateway-backup", flag.ExitOnError)
		data := fs.String("data", "/var/lib/moba", "folder za podatke kapije")
		out := fs.String("out", "", "fajl koji se pravi (.mobakapija)")
		full := fs.Bool("full", false, "i kopije sajtova odobrenih naloga")
		all := fs.Bool("all", false, "sve, i ključ za upravljanje i tajnu za dva koraka (samo za kopiju koja ostaje na serveru)")
		onlyLedger := fs.Bool("obrisano", false, "samo spisak obrisanih naloga i sajtova (šalje se u oblak odmah posle brisanja)")
		pwFile := fs.String("password-file", "", "fajl sa lozinkom (umesto MOBA_BACKUP_PASSWORD)")
		fs.Parse(os.Args[2:])
		pw := os.Getenv("MOBA_BACKUP_PASSWORD")
		if *pwFile != "" {
			b, err := os.ReadFile(*pwFile)
			if err != nil {
				fatal(err.Error())
			}
			pw = strings.TrimSpace(string(b))
		}
		if *out == "" || len([]rune(pw)) < 10 {
			fatal("upotreba: moba gateway-backup -out fajl.mobakapija -password-file lozinka.txt [-full]  (lozinka bar 10 znakova)")
		}
		mode := archiveData
		if *full {
			mode = archiveSites
		}
		if *all {
			mode = archiveAll
		}
		if *onlyLedger {
			mode = archiveLedger
		}
		plain, err := archiveDataDirMode(*data, mode)
		if err != nil {
			fatal(err.Error())
		}
		blob, err := encryptBackup(pw, plain)
		if err != nil {
			fatal(err.Error())
		}
		if err := os.WriteFile(*out+".tmp", blob, 0o600); err != nil { // #nosec G703 -- putanju daje operater u komandnoj liniji
			fatal(err.Error())
		}
		if err := os.Rename(*out+".tmp", *out); err != nil {
			fatal(err.Error())
		}
		fmt.Printf("%s (%d KB)\n", *out, (len(blob)+1023)/1024)
	case "gateway-check-backup":
		// opens a gateway backup and starts a temporary gateway from it, on this computer only
		fs := flag.NewFlagSet("gateway-check-backup", flag.ExitOnError)
		in := fs.String("in", "", "fajl rezervne kopije (.mobakapija, ili stariji .tar.gz.enc)")
		pwFile := fs.String("password-file", "", "fajl sa lozinkom (umesto MOBA_BACKUP_PASSWORD ili upisivanja)")
		jsonOut := fs.String("json", "", "upiši i rezultat u ovaj fajl (JSON)")
		fs.Parse(os.Args[2:])
		if *in == "" {
			fatal("upotreba: moba gateway-check-backup -in kopija.mobakapija [-password-file lozinka.txt] [-json rezultat.json]")
		}
		pw := os.Getenv("MOBA_BACKUP_PASSWORD")
		if *pwFile != "" {
			b, err := os.ReadFile(*pwFile)
			if err != nil {
				fatal(err.Error())
			}
			pw = strings.TrimSpace(string(b))
		}
		if pw == "" {
			fmt.Print("Lozinka kopije: ")
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			pw = strings.TrimRight(line, "\r\n")
		}
		rep, err := checkGatewayBackup(*in, pw)
		rep.print(os.Stdout)
		if *jsonOut != "" {
			raw, _ := json.MarshalIndent(rep, "", "  ")
			os.WriteFile(*jsonOut, raw, 0o600) // #nosec G703 -- putanju daje operater u komandnoj liniji
		}
		if err != nil || len(rep.Problems) > 0 {
			os.Exit(1)
		}
	case "loadtest":
		// a short load test of your own site over the internet (moba loadtest -site https://ime.mobaweb.rs)
		fs := flag.NewFlagSet("loadtest", flag.ExitOnError)
		site := fs.String("site", "", "adresa tvog sajta, npr. https://ime.mobaweb.rs")
		gw := fs.String("gateway", defaultGatewayOr("https://mobaweb.net"), "adresa kapije")
		paths := fs.String("paths", "/", "putanje na sajtu, odvojene zarezom (npr. /,/slika.jpg)")
		levels := fs.String("levels", "10,50,100", "broj posetilaca odjednom, po nivoima")
		dur := fs.Duration("duration", 5*time.Second, "trajanje svakog nivoa (1s–30s)")
		fs.Parse(os.Args[2:])
		o, err := loadOptionsFromArgs(*site, *gw, *paths, *levels, *dur)
		if err != nil || *site == "" {
			if err == nil {
				err = errors.New("upotreba: moba loadtest -site https://ime.mobaweb.rs [-paths /,/slika.jpg] [-levels 10,50,100] [-duration 5s]")
			}
			fatal(err.Error())
		}
		if _, good := runLoadTest(o, os.Stdout); !good {
			os.Exit(1)
		}
	case "gateway-notify":
		// one mail to the operator with the gateway's mail settings (the daily server check uses it)
		fs := flag.NewFlagSet("gateway-notify", flag.ExitOnError)
		data := fs.String("data", "/var/lib/moba", "folder za podatke kapije")
		subject := fs.String("subject", "", "naslov mejla")
		bodyFile := fs.String("body-file", "-", "fajl sa tekstom mejla (- = sa ulaza)")
		check := fs.Bool("check", false, "samo proveri da li je slanje podešeno (ništa ne šalje)")
		fs.Parse(os.Args[2:])
		if *check {
			if err := notifyConfigured(*data); err != nil {
				fatal(err.Error())
			}
			fmt.Println("slanje mejla operateru je podešeno")
			return
		}
		if *subject == "" {
			fatal("upotreba: moba gateway-notify -subject NASLOV [-body-file tekst.txt] [-data /var/lib/moba]")
		}
		var body []byte
		var err error
		if *bodyFile == "-" {
			body, err = io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
		} else {
			body, err = os.ReadFile(*bodyFile)
		}
		if err != nil {
			fatal(err.Error())
		}
		if err := notifyOperatorDirect(*data, *subject, string(body)); err != nil {
			fatal("mejl nije poslat: " + err.Error())
		}
		fmt.Println("mejl poslat")
	case "gateway-smoke":
		cliGatewaySmoke(os.Args[2:])
	case "gateway-health":
		// the daily server check (moba-nadzor, root) leaves its summary for the admin page
		fs := flag.NewFlagSet("gateway-health", flag.ExitOnError)
		data := fs.String("data", "/var/lib/moba", "folder za podatke kapije")
		probe := fs.String("probe", "", "rezultat mesečne probe oporavka (proba-kopije.json)")
		fs.Parse(os.Args[2:])
		if err := writeServerCheck(*data, os.Stdin, *probe, time.Now()); err != nil {
			fatal("izveštaj o zdravlju nije zapisan: " + err.Error())
		}
	case "gateway-restore":
		fs := flag.NewFlagSet("gateway-restore", flag.ExitOnError)
		in := fs.String("in", "", "fajl rezervne kopije (.mobakapija)")
		data := fs.String("data", "/var/lib/moba", "folder za podatke kapije")
		ledgerIn := fs.String("obrisano", "", "najnoviji spisak obrisanih iz oblaka (obrisano.mobakapija, ista lozinka); spaja se sa spiskom iz kopije")
		sitesOnly := fs.Bool("sites-only", false, "samo fajlovi sajtova (nedeljna kopija preko novije dnevne): sajtovi odobrenih naloga, bez onih uklonjenih posle te kopije")
		fs.Parse(os.Args[2:])
		if *in == "" {
			fatal("navedi fajl: moba gateway-restore -in kopija.mobakapija")
		}
		pw := os.Getenv("MOBA_BACKUP_PASSWORD")
		if pw == "" {
			fmt.Print("Lozinka kopije: ")
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			pw = strings.TrimRight(line, "\r\n")
		}
		msg, err := gatewayRestore(*in, *data, pw, *ledgerIn, *sitesOnly)
		if err != nil {
			fatal(err.Error())
		}
		fmt.Print(msg)
	case "gateway":
		fs := flag.NewFlagSet("gateway", flag.ExitOnError)
		listen := fs.String("listen", ":8080", "adresa na kojoj kapija sluša")
		data := fs.String("data", defaultDataDir("gateway"), "folder za podatke kapije")
		public := fs.String("public", "http://localhost:8080", "javna adresa kapije (kako je vide posetioci)")
		domain := fs.String("domain", "", "opciono: domen za adrese tipa <sajt>.<domen> (treba wildcard DNS)")
		maxMB := fs.Int64("max-site-mb", defaultMaxSiteMB, "najveća dozvoljena veličina sajta u MB")
		trust := fs.Bool("trust-proxy", false, "kapija je iza Caddy/nginx: IP posetioca čitaj iz X-Forwarded-For")
		minProto := fs.Int("min-protocol", 1, "najstarija verzija protokola čvora koja se prihvata")
		latest := fs.String("latest", version, "najnovija verzija Mobe (čvorovi sa starijom vide obaveštenje)")
		download := fs.String("download", "", "adresa sa koje se preuzima nova verzija Mobe")
		siteDir := fs.String("site-dir", "/var/www/mobaweb", "folder sajta o Mobi (izgled stranice /nalog uzima iz nalog/index.html)")
		fs.Parse(args)
		fatal(runGateway(gwConfig{listen: *listen, dataDir: *data, base: *public, domain: *domain, maxSiteMB: *maxMB, trustProxy: *trust,
			minProto: *minProto, latest: *latest, download: *download, siteDir: *siteDir}))
	case "node":
		fs := flag.NewFlagSet("node", flag.ExitOnError)
		gw := fs.String("gateway", cliDefaultGateway(), "adresa kapije")
		data := fs.String("data", defaultDataDir("node"), "folder za podatke čvora")
		panel := fs.String("panel", "127.0.0.1:7777", "adresa lokalnog panela")
		rep := fs.Bool("replicate", true, "čuvaj kopije tuđih sajtova (pri prvom pokretanju)")
		maxMB := fs.Int64("max-site-mb", defaultMaxSiteMB, "najveća veličina jednog sajta u MB")
		fs.Parse(args)
		explicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "gateway" {
				explicit = true
			}
		})
		fatal(runNode(nodeConfig{dataDir: *data, gateway: *gw, gatewayExplicit: explicit, panel: *panel, replicate: *rep, maxSiteMB: *maxMB}))
	case "publish":
		cliPublish(args)
	case "check":
		cliCheck(args)
	case "status":
		cliStatus(args)
	case "history":
		cliHistory(args)
	case "rollback":
		cliRollback(args)
	case "selftest":
		cliSelfTest(args)
	case "cloudflare-ip": // for moba-provera: exit 0 when the address belongs to Cloudflare
		if len(args) == 1 && isCloudflare(args[0]) {
			os.Exit(0)
		}
		os.Exit(1)
	case "verzija", "version", "--version": // 0.26.0: the update checks that a new program starts
		fmt.Println(version)
	case "napravi-mac-app": // 0.29.0: Moba.app for macOS (izdanje.sh)
		if err := runMakeMacApp(args); err != nil {
			fmt.Fprintln(os.Stderr, "greška:", err)
			os.Exit(1)
		}
	case "graditelj-primer": // 0.31.0: an example site of the builder, to look at
		if err := runGBuilderSample(args); err != nil {
			fmt.Fprintln(os.Stderr, "greška:", err)
			os.Exit(1)
		}
	case "linux-servis": // 0.29.0: Moba as a systemd --user service (a computer without a desktop)
		if err := runLinuxService(); err != nil {
			fmt.Fprintln(os.Stderr, "greška:", err)
			os.Exit(1)
		}
	case "kljuc-izdanja":
		if err := runReleaseKey(args); err != nil {
			fmt.Fprintln(os.Stderr, "greška:", err)
			os.Exit(1)
		}
	case "potpisi-izdanje":
		if err := runSignRelease(args); err != nil {
			fmt.Fprintln(os.Stderr, "greška:", err)
			os.Exit(1)
		}
	case "id":
		fs := flag.NewFlagSet("id", flag.ExitOnError)
		data := fs.String("data", defaultDataDir("node"), "folder za podatke čvora")
		fs.Parse(args)
		id, err := loadOrCreateIdentity(*data)
		if err != nil {
			fatal(err)
		}
		fmt.Println(id.SiteID())
	default:
		fmt.Print(usage)
		os.Exit(1)
	}
}

// guiMode: started by double-click with the console hidden; errors go to a dialog.
var guiMode bool

// fatal prints the error and keeps it visible: a dialog in tray mode, or a
// "press Enter" pause when a double-clicked console would otherwise vanish.
func fatal(v ...any) {
	log.Print(v...)
	splashDone()
	if guiMode {
		showError(fmt.Sprint(v...))
	} else if runtime.GOOS == "windows" {
		fmt.Print("\nPritisni Enter za zatvaranje...")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(1)
}

func portFree(addr string) bool {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func isLocalGateway(addr string) bool {
	u, err := url.Parse(addr)
	if err != nil {
		return false
	}
	h := u.Hostname()
	return (h == "127.0.0.1" || h == "localhost") && u.Port() == "8080"
}

// setupLogFile mirrors the log into <config>/moba/moba.log (kept under ~5 MB).
func setupLogFile(toConsole bool) string {
	dir := filepath.Dir(defaultDataDir("node"))
	os.MkdirAll(dir, 0o700)
	p := filepath.Join(dir, "moba.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 5<<20 {
		os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return ""
	}
	if toConsole {
		log.SetOutput(io.MultiWriter(os.Stderr, f))
	} else {
		log.SetOutput(f)
	}
	return p
}

// runStart is what a double-click does: node + panel, plus a local test
// gateway when no real gateway is configured. On Windows it lives in the tray.
func runStart(quiet bool) {
	if !quiet {
		showSplash() // first thing: the big animated mark, until the panel opens in the browser
	}
	panel := "127.0.0.1:7777"
	panelURL := "http://" + panel + "/"
	waitForPort(panel) // after a restore the previous Moba is still closing
	waitForPort("127.0.0.1:8080")
	if l, err := net.Listen("tcp", panel); err != nil {
		// already running: an older version makes way for this one; otherwise just show its panel
		if !replaceOlder(panelURL, panel) {
			openBrowser(panelURL)
			time.Sleep(time.Second)
			return
		}
	} else {
		l.Close()
	}
	guiMode = hideConsoleIfOwned()
	logPath := setupLogFile(!guiMode)
	setupCrashLog(defaultDataDir("node"))
	log.Printf("%s %s", brand.Product, version)

	n, err := newNode(nodeConfig{dataDir: defaultDataDir("node"), gateway: "http://127.0.0.1:8080",
		panel: panel, replicate: true, maxSiteMB: defaultMaxSiteMB})
	if err != nil {
		fatal(err)
	}
	savePanelToken()   // lets a newer Moba ask this one to close
	startUpdater(n)    // 0.26.0: automatic, signed update
	refreshAutostart() // "Start with Windows" points at this program, wherever it is now
	if isLocalGateway(n.gw()) && portFree("127.0.0.1:8080") && portFree("0.0.0.0:8080") {
		n.mu.Lock()
		lan, ip := n.settings.LanGateway, n.settings.LanIP
		n.mu.Unlock()
		lg, err := startLocalGateway(defaultDataDir("gateway"), lan, ip)
		if err != nil {
			fatal(err)
		}
		n.Local = lg
	}
	n.mu.Lock()
	setUILang(n.settings.Lang)
	if n.settings.Lang == "" && brand.Lang == "en" {
		setUILang("en")
	}
	n.mu.Unlock()
	if notify, ok := startTray(panelURL, brand.Product+tr(" — tvoj sajt radi", " — your site is running"), nil); ok {
		n.OnAlert = func(title, msg string) { notify(title, msg) }
		n.OnMessage = func(s Submission) {
			if s.Collection != "" {
				notify(tr("Nova stavka sa sajta", "New item from your site"), tr("Kolekcija „"+s.Collection+"“ — klikni da otvoriš panel.", "Collection “"+s.Collection+"” — click to open the panel."))
				return
			}
			notify(tr("Nova poruka sa sajta", "New message from your site"), tr("Forma „"+s.Form+"“ — klikni da otvoriš panel.", "Form “"+s.Form+"” — click to open the panel."))
		}
	}
	// the other sites of this Moba (0.13.33), online together with the first one
	if _, err := openSites(n, filepath.Join(filepath.Dir(defaultDataDir("node")), "sajtovi"), func(dir string, first *Node) (*Node, error) {
		x, err := newNode(nodeConfig{dataDir: dir, gateway: "http://127.0.0.1:8080", panel: panel, maxSiteMB: defaultMaxSiteMB, primary: first})
		if err != nil {
			return nil, err
		}
		x.OnAlert, x.OnMessage = first.OnAlert, first.OnMessage
		return x, nil
	}); err != nil {
		fatal(err)
	}
	if !guiMode {
		fmt.Println("🤝 " + brand.Product + " " + version)
		fmt.Println("")
		fmt.Println("  Panel:  " + panelURL)
		fmt.Println("  Ne zatvaraj ovaj prozor dok program treba da radi.")
		if logPath != "" {
			fmt.Println("  Log:    " + logPath)
		}
		fmt.Println("")
	}
	go func() {
		time.Sleep(1200 * time.Millisecond)
		if !quiet {
			openBrowser(panelURL)
		}
	}()
	fatal(n.Run(panel))
}

var (
	browserMu   sync.Mutex
	browserLast time.Time
)

// openBrowser: the panel in the default browser; 0.22.0: not twice within three
// seconds (a double click, the tray and a second start at once), since every
// new tab makes the older ones close.
func openBrowser(u string) {
	browserMu.Lock()
	if time.Since(browserLast) < 3*time.Second {
		browserMu.Unlock()
		return
	}
	browserLast = time.Now()
	browserMu.Unlock()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u) // #nosec G204 -- pokreće se sama Moba ili pregledač/izbor foldera sa fiksnim argumentima
	case "darwin":
		cmd = exec.Command("open", u) // #nosec G204 -- pokreće se sama Moba ili pregledač/izbor foldera sa fiksnim argumentima
	default:
		cmd = exec.Command("xdg-open", u) // #nosec G204 -- pokreće se sama Moba ili pregledač/izbor foldera sa fiksnim argumentima
	}
	cmd.Start()
}

func goVersion() string { return runtime.Version() }
