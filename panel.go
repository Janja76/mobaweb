package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// The panel listens only on localhost. POSTs require a custom header, which a
// foreign web page cannot send without a CORS preflight we never answer, and the
// Host check blocks DNS-rebinding attacks.

func (n *Node) servePanel(addr string) error {
	log.Printf("panel: http://%s/", addr)
	writePanelFile(n.dataDir, addr)
	waitForPort(addr)
	srv := &http.Server{Addr: addr, Handler: n.panelHandler(), ReadHeaderTimeout: 20 * time.Second, IdleTimeout: 2 * time.Minute}
	return srv.ListenAndServe()
}

// panelMux: the routes of one site (every site of this Moba has its own).
func (n *Node) panelMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; font-src 'self'; img-src 'self' data:")
		lang := "sr"
		n.mu.Lock()
		if n.settings.Lang != "" {
			lang = n.settings.Lang
		} else if brand.Lang == "en" {
			lang = "en"
		}
		n.mu.Unlock()
		if !n.authorized(r) {
			splashDone() // the login page is open in the browser: the splash must not cover it
			w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; font-src 'self'")
			page := strings.Replace(loginHTML, "__LANG__", lang, 1)
			w.Write([]byte(strings.ReplaceAll(page, "'X-Moba-Panel':'1'", "'X-Moba-Panel':'"+panelToken+"'")))
			return
		}
		page := strings.Replace(panelHTML, "<script>", "<script>"+strings.Replace(panelI18N, "__LANG__", lang, 1)+"</script><script>", 1)
		page = strings.ReplaceAll(page, "'X-Moba-Panel':'1'", "'X-Moba-Panel':'"+panelToken+"'")
		w.Write([]byte(page))
	})
	serveFonts(mux)
	mux.HandleFunc("/favicon.ico", serveFavicon)
	mux.HandleFunc("/api/cities", apiCities)
	mux.HandleFunc("/api/seo", n.apiSEO)
	mux.HandleFunc("/api/preusmerenja", n.apiRedirects) // 0.25.0
	mux.HandleFunc("/api/nadogradnja", n.apiUpdate)     // 0.26.0
	mux.HandleFunc("/api/novosti", n.apiNews)
	mux.HandleFunc("/api/gsc", n.apiGSC)          // 0.27.0: Search Console of the own domain
	mux.HandleFunc("/api/racunar", n.apiComputer) // 0.29.0: start with the computer, close Moba (macOS, Linux)
	mux.HandleFunc("/api/maptile", n.apiMapTile)
	mux.HandleFunc("/api/geocode", n.apiGeocode)
	mux.HandleFunc("/api/status", n.apiStatus)
	mux.HandleFunc("/api/publish", n.apiPublish)
	mux.HandleFunc("/api/check", n.apiCheck)
	mux.HandleFunc("/api/stats", n.apiStats)
	mux.HandleFunc("/api/telefon", n.apiPhone)
	mux.HandleFunc("/api/preview", n.apiPreview)
	mux.HandleFunc("/api/previewlink", n.apiPreviewLink)
	mux.HandleFunc("/api/schedule", n.apiSchedule)
	mux.HandleFunc("/api/private", n.apiPrivate)
	mux.HandleFunc("/api/domain", n.apiDomain)
	mux.HandleFunc("/api/expire", n.apiExpire)
	mux.HandleFunc("/api/copies", n.apiCopyGoal)
	mux.HandleFunc("/api/quit", n.apiQuit)
	mux.HandleFunc("/api/bookings", n.apiBookings)
	mux.HandleFunc("/api/biz", n.apiBiz)
	mux.HandleFunc("/api/forms", n.apiForms)
	mux.HandleFunc("/api/login", n.apiLogin)
	mux.HandleFunc("/api/auth", n.apiAuth)
	mux.HandleFunc("/api/nalog", n.apiNalog)
	mux.HandleFunc("/api/accesslink", n.apiAccessLink)
	mux.HandleFunc("/api/history", n.apiHistory)
	mux.HandleFunc("/api/history/restore", n.apiHistoryRestore)
	mux.HandleFunc("/api/history/diff", n.apiHistoryDiff)
	mux.HandleFunc("/api/mail/guess", n.apiMailGuess)
	mux.HandleFunc("/api/graditelj", n.apiGBuilder)
	mux.HandleFunc("/api/graditelj/obrisi", n.apiGBuilderDelete)
	mux.HandleFunc("/api/graditelj/izvezi", n.apiGBuilderExport)
	mux.HandleFunc("/graditelj/pregled/", n.apiGBuilderPreview)
	mux.HandleFunc("/api/unpublish", n.apiUnpublish)
	mux.HandleFunc("/api/settings", n.apiSettings)
	mux.HandleFunc("/api/name", n.apiName)
	mux.HandleFunc("/api/pickdir", n.apiPickDir)
	mux.HandleFunc("/api/messages", n.apiMessages)
	mux.HandleFunc("/api/messages.csv", n.apiMessagesCSV)
	mux.HandleFunc("/api/gateway", n.apiGateway)
	mux.HandleFunc("/api/lan", n.apiLAN)
	mux.HandleFunc("/api/scan", n.apiScan)
	mux.HandleFunc("/api/backup", n.apiBackup)
	mux.HandleFunc("/api/restore", n.apiRestore)
	mux.HandleFunc("/api/restart", n.apiRestart)
	mux.HandleFunc("/api/recovery", n.apiRecovery)
	mux.HandleFunc("/api/recovery/restore", n.apiRecoveryRestore)
	mux.HandleFunc("/api/formlink", n.apiFormLink)
	mux.HandleFunc("/api/import", n.apiImport)
	mux.HandleFunc("/api/data", n.apiData)
	mux.HandleFunc("/api/data/", n.apiData)
	mux.HandleFunc("/api/slike", n.apiPhotos)   // 0.22.0: pictures for the data
	mux.HandleFunc("/api/ostecen", n.apiBroken) // 0.23.0: a damaged file, started again
	mux.HandleFunc("/api/mail", n.apiMail)
	return mux
}

// panelHandler: the guard of the panel (local only, the page's token, the
// panel login of this computer), then the routes of the chosen site.
func (n *Node) panelHandler() http.Handler {
	own := n.panelMux()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" && host != "[::1]" && host != "::1" {
			http.Error(w, "panel je dostupan samo lokalno", http.StatusForbidden)
			return
		}
		// A page of another site (opened in the same browser) must not be able to
		// drive the panel: the request has to come from the panel's own page, and a
		// change needs the token that only that page was given at this start.
		if o := r.Header.Get("Origin"); o != "" {
			if u, err := url.Parse(o); err != nil || u.Host != r.Host {
				http.Error(w, "zabranjeno", http.StatusForbidden)
				return
			}
		}
		if sf := r.Header.Get("Sec-Fetch-Site"); sf != "" && sf != "same-origin" && sf != "none" && !linkToPanel(r) {
			http.Error(w, "zabranjeno", http.StatusForbidden)
			return
		}
		if tok := r.Header.Get("X-Moba-Panel"); r.Method == http.MethodPost && subtle.ConstantTimeCompare([]byte(tok), []byte(panelToken)) != 1 && subtle.ConstantTimeCompare([]byte(tok), []byte(panelCLIToken)) != 1 {
			http.Error(w, "zabranjeno (osveži stranicu panela)", http.StatusForbidden)
			return
		}
		if !openWithoutLogin(r.URL.Path) && !n.authorized(r) {
			w.Header().Set("X-Moba-Login", "1")
			http.Error(w, tr("prijavi se na panel", "log in to the panel"), http.StatusUnauthorized)
			return
		}
		if n.sites != nil && n.sites.serve(w, r) {
			return
		}
		if n.sites != nil && !panelGlobal(r.URL.Path) {
			if x := n.sites.pick(r); x != n {
				x.mux().ServeHTTP(w, r)
				return
			}
		}
		own.ServeHTTP(w, r)
	})
	return h
}

// panelGlobal: what belongs to this computer, not to one site: the panel
// login, quitting the program.
func panelGlobal(p string) bool {
	return p == "/api/login" || p == "/api/auth" || p == "/api/quit" || p == "/api/telefon"
}

// linkToPanel: the browser opens the panel page itself by a link from another
// site ("Otvori Mobu" on mobaweb.net). That only shows the page (in its own tab,
// not in a frame); everything the page then does is same-origin and needs its token.
func linkToPanel(r *http.Request) bool {
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.URL.Path == "/" &&
		r.Header.Get("Sec-Fetch-Mode") == "navigate" && r.Header.Get("Sec-Fetch-Dest") == "document" &&
		r.Header.Get("Origin") == ""
}

func (n *Node) apiStatus(w http.ResponseWriter, r *http.Request) {
	splashDone() // the panel is open in the browser
	own := n.id.SiteID()
	type rep struct {
		Site    string `json:"site"`
		Version int64  `json:"version"`
		KB      int64  `json:"kb"`
	}
	var reps []rep
	var ownInfo map[string]any
	for _, st := range n.store.List() {
		if st.Manifest.Site == own {
			ownInfo = map[string]any{"version": st.Manifest.Version, "files": len(st.Manifest.Files),
				"kb": (st.Manifest.TotalSize() + 1023) / 1024}
			continue
		}
		reps = append(reps, rep{st.Manifest.Site, st.Manifest.Version, (st.BundleSize + 1023) / 1024})
	}
	unread, unreadBook := n.msgs.Unread()
	var local any
	if n.Local != nil {
		lan, u := n.Local.Status()
		local = map[string]any{"lan": lan, "url": u, "ips": lanCandidates()}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	dlMain, dlSetup := setupDownload(n.download, installedHere())
	writeJSON(w, map[string]any{
		"unread": unread, "unread_book": unreadBook,
		"first": n.primary == nil, "latest": n.latest, "download": dlMain, "download_setup": dlSetup, "installed": installedHere(), "os": runtime.GOOS, "refused": n.refused,
		"account": n.account, "publish_warn": n.publishWarn,
		"local_gw": local,
		"site":     own, "gateway": n.settings.Gateway, "connected": n.connected, "url": n.publicURL,
		"last_error": n.lastErr, "settings": n.publicSettings(), "own": ownInfo, "replicas": reps,
		"log": n.log, "version": version, "boot": bootID,
		"restore_pending": restorePending(n.dataDir), "restart_err": n.restartErr,
		"broken": brokenView(n.dataDir),
		"brand":  map[string]any{"product": brand.Product, "support": brand.Support, "managed": brand.Gateway != "", "gateway": brand.Gateway},
	})
}

// brokenView: this site's damaged files, for the panel (corrupt.go).
func brokenView(dir string) []map[string]any {
	out := []map[string]any{}
	for _, c := range corruptUnder(dir) {
		out = append(out, map[string]any{"name": filepath.Base(c.Path), "copy": filepath.Base(c.Copy), "at": c.At})
	}
	return out
}

// apiBroken: the owner starts a damaged part again (the damaged copy stays).
func (n *Node) apiBroken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Name string }
	if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil || !corruptRelease(n.dataDir, filepath.Base(req.Name)) {
		http.Error(w, tr("nema takvog oštećenog fajla", "no such damaged file"), http.StatusNotFound)
		return
	}
	n.logf("oštećen fajl %s: vlasnik je izabrao da taj deo počne ispočetka", filepath.Base(req.Name))
	writeJSON(w, map[string]any{"ok": true})
}

func (n *Node) apiPublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Dir string `json:"dir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	dir := strings.TrimSpace(req.Dir)
	if dir == "" {
		n.mu.Lock()
		dir = n.settings.SiteDir
		n.mu.Unlock()
	}
	if dir == "" {
		http.Error(w, "upiši putanju do foldera sa sajtom", http.StatusBadRequest)
		return
	}
	m, err := n.Publish(dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n.mu.Lock()
	warn := n.publishWarn
	n.mu.Unlock()
	writeJSON(w, map[string]any{"version": m.Version, "files": len(m.Files), "warning": warn})
}

var pickBusy sync.Mutex

func (n *Node) apiPickDir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	if !pickBusy.TryLock() {
		http.Error(w, "prozor za izbor foldera je već otvoren", http.StatusConflict)
		return
	}
	defer pickBusy.Unlock()
	n.mu.Lock()
	start := n.settings.SiteDir
	n.mu.Unlock()
	dir, err := pickDir(start)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	res := map[string]any{"dir": dir}
	if dir != "" {
		if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
			res["warning"] = "u ovom folderu nema index.html"
		}
	}
	writeJSON(w, res)
}

func (n *Node) apiMessages(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, _ := n.msgs.List()
		unread, book := n.msgs.Unread()
		if list == nil {
			list = []Submission{}
		}
		n.mu.Lock()
		mailReady := n.settings.Mail.Enabled && n.settings.Mail.Host != ""
		n.mu.Unlock()
		writeJSON(w, map[string]any{"messages": list, "unread": unread, "unread_book": book, "mail_ready": mailReady})
	case http.MethodPost:
		var req struct {
			Action string `json:"action"`
			ID     string `json:"id"`
			Status string `json:"status"`
			Note   string `json:"note"`
			Text   string `json:"text"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		var err error
		switch req.Action {
		case "read_all":
			err = n.msgs.MarkAllRead()
		case "read":
			err = n.msgs.MarkRead(req.ID, false)
		case "reply":
			to, rerr := n.ReplyMessage(req.ID, req.Text)
			if rerr != nil {
				http.Error(w, rerr.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, map[string]any{"ok": true, "to": to})
			return
		case "read_bookings":
			err = n.msgs.MarkRead("", true)
		case "delete":
			err = n.msgs.Delete(req.ID)
		case "status":
			if err = n.SetOrderStatus(req.ID, req.Status, req.Note); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		case "spam", "not_spam":
			err = n.msgs.Update(req.ID, func(s *Submission) { s.Spam = req.Action == "spam" })
		default:
			http.Error(w, "nepoznata akcija", http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	default:
		http.Error(w, "GET ili POST", http.StatusMethodNotAllowed)
	}
}

func (n *Node) apiGateway(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Gateway string `json:"gateway"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if err := n.SetGateway(req.Gateway); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (n *Node) apiLAN(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	if n.Local == nil {
		http.Error(w, "probna kapija nije pokrenuta iz Mobe", http.StatusBadRequest)
		return
	}
	var req struct {
		On bool   `json:"on"`
		IP string `json:"ip"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if err := n.Local.SetLAN(req.On, req.IP); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n.mu.Lock()
	n.settings.LanGateway = req.On
	if req.IP != "" {
		n.settings.LanIP = req.IP
	}
	n.saveSettings()
	fc := n.fc
	n.mu.Unlock()
	if fc != nil {
		fc.Close() // reconnect so the gateway sends the new public address
	}
	_, u := n.Local.Status()
	writeJSON(w, map[string]any{"ok": true, "url": u})
}

func (n *Node) apiMail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		MailSettings
		Test bool `json:"test"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if err := n.SetMail(req.MailSettings); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Test {
		n.mu.Lock()
		m := n.settings.Mail
		n.mu.Unlock()
		if m.Host == "" || m.To == "" {
			http.Error(w, "upiši SMTP server i adresu primaoca", http.StatusBadRequest)
			return
		}
		if err := sendMail(m, "Moba: probni mejl", "Ako vidiš ovu poruku, obaveštenja rade.\n", ""); err != nil {
			http.Error(w, tr("Probni mejl nije poslat. ", "The test mail was not sent. ")+mailErrText(err, m), http.StatusBadGateway)
			return
		}
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (n *Node) apiName(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		res, err := n.CheckName(r.URL.Query().Get("name"))
		if err != nil {
			http.Error(w, "kapija nije dostupna", http.StatusBadGateway)
			return
		}
		writeJSON(w, res)
	case http.MethodPost:
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		u, err := n.ClaimName(req.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		n.logf("ime je tvoje: %s", u)
		writeJSON(w, map[string]any{"url": u})
	default:
		http.Error(w, "GET ili POST", http.StatusMethodNotAllowed)
	}
}

func (n *Node) apiSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Replicate *bool   `json:"replicate"`
		ReplicaMB *int64  `json:"replica_mb"`
		City      *string `json:"city"`
		Lang      *string `json:"lang"`
		Auto      *int    `json:"auto_publish"`
		OptImg    *bool   `json:"optimize_images"`
		TourDone  *bool   `json:"tour_done"`
		AutoUpd   *bool   `json:"auto_update"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if req.AutoUpd != nil { // 0.26.0: the program is the computer's (the first site)
		p := n
		if n.primary != nil {
			p = n.primary
		}
		p.mu.Lock()
		p.settings.NoAutoUpdate = !*req.AutoUpd
		p.saveSettings()
		p.mu.Unlock()
	}
	if n.primary != nil {
		// another site: space for neighbours belongs to the computer (the first site);
		// the language is the computer's too
		req.Replicate, req.ReplicaMB = nil, nil
		if req.Lang != nil && (*req.Lang == "sr" || *req.Lang == "en") {
			p := n.primary
			p.mu.Lock()
			p.settings.Lang = *req.Lang
			p.saveSettings()
			p.mu.Unlock()
		}
	}
	n.mu.Lock()
	if req.Replicate != nil {
		n.settings.Replicate = *req.Replicate
	}
	if req.ReplicaMB != nil && *req.ReplicaMB >= 10 && *req.ReplicaMB <= 1<<20 {
		n.settings.ReplicaMB = *req.ReplicaMB
	}
	if req.Lang != nil && (*req.Lang == "sr" || *req.Lang == "en") {
		n.settings.Lang = *req.Lang
		setUILang(*req.Lang)
	}
	if req.TourDone != nil {
		n.settings.TourDone = *req.TourDone
	}
	if req.OptImg != nil {
		n.settings.NoOptimizeImages = !*req.OptImg
	}
	if req.Auto != nil && autoDelays[*req.Auto] {
		n.settings.AutoPublish = *req.Auto
	}
	if req.City != nil {
		if _, ok := cityByID[*req.City]; ok || *req.City == "" {
			n.settings.City = *req.City
		}
	}
	n.saveSettings()
	n.mu.Unlock()
	if req.City != nil {
		go n.announce()
	}
	go n.replicateOnce()
	writeJSON(w, map[string]any{"ok": true})
}

// panelToken: made anew at every start; only the panel's own page receives it.
var panelToken = func() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}()

const panelHTML = `<!doctype html><html lang="sr"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>Moba</title><link rel="icon" href="/favicon.ico">
<style>
@font-face{font-family:"Inter";src:url(/fonts/inter-latin-wght-normal.woff2) format("woff2");font-weight:100 900;font-style:normal;font-display:swap;unicode-range:U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD}@font-face{font-family:"Inter";src:url(/fonts/inter-latin-ext-wght-normal.woff2) format("woff2");font-weight:100 900;font-style:normal;font-display:swap;unicode-range:U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C0,U+2113,U+2C60-2C7F,U+A720-A7FF}@font-face{font-family:"Inter";src:url(/fonts/inter-latin-wght-italic.woff2) format("woff2");font-weight:100 900;font-style:italic;font-display:swap;unicode-range:U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD}



:root{--bg:#f4f7fc;--card:#fff;--ink:#141d38;--muted:#6b7693;--fire:#1f6fe5;--fire-d:#1657b8;--navy:#0f1a3c;--soft:#e8f0fd;--ok:#1c7a4c;--line:#dfe5f1;--head:"Inter",system-ui,sans-serif}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:15.5px/1.55 "Inter",system-ui,-apple-system,"Segoe UI",sans-serif;-webkit-font-smoothing:antialiased}
main{max-width:900px;margin:0 auto;padding:0 20px 60px}
header{display:flex;align-items:center;gap:13px;margin:0 0 26px;padding:22px 0;background:var(--navy);box-shadow:0 0 0 100vmax var(--navy);clip-path:inset(0 -100vmax)}header{color:#fff}header .muted{color:#aebce0}header a{color:#cfe0ff}
.lg{width:42px;height:42px;border-radius:12px;background:var(--fire);display:grid;place-items:center;flex:none}.lg svg{width:24px;height:24px}
#lang{margin-left:auto;display:flex;border:1.5px solid rgba(255,255,255,.3);border-radius:10px;overflow:hidden}#lang button{background:none;color:#aebce0;padding:5px 10px;font-size:13px;border-radius:0}#lang button.on{background:#fff;color:var(--navy)}
header h1{font:italic 800 27px/1.1 var(--head);letter-spacing:-.03em;margin:0}.dot{width:10px;height:10px;border-radius:50%;background:#bbb;display:inline-block;margin-right:6px}
.dot.on{background:var(--ok)}.card{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:22px;margin-bottom:16px;box-shadow:0 1px 2px rgba(15,26,60,.04)}
.card h2{font:650 18px/1.2 var(--head);letter-spacing:-.01em;color:var(--ink);margin:0 0 14px}
.url{font-size:18px;word-break:break-all}a{color:var(--fire)}
[hidden]{display:none!important}
input:not([type=checkbox]):not([type=radio]){width:100%;padding:10px 12px;border:1px solid var(--line);border-radius:10px;font:inherit;background:#fff;color:var(--ink)}
input:focus-visible,select:focus-visible,textarea:focus-visible,button:focus-visible{outline:3px solid #8fb8ff;outline-offset:1px}
a.btn{display:inline-block;background:var(--fire);color:#fff;border-radius:10px;padding:10px 18px;font-weight:600;text-decoration:none}a.btn:hover{filter:brightness(1.08)}
button{background:var(--fire);color:#fff;border:0;border-radius:10px;padding:10px 18px;font:inherit;font-weight:600;cursor:pointer}
button:hover{background:var(--fire-d)}button:disabled{opacity:.5}button.ghost{background:#fff;color:var(--fire);border:1.5px solid #bcd3f7;white-space:nowrap}button.ghost:hover{background:var(--soft)}.row{display:flex;gap:10px;align-items:center}.muted{color:var(--muted)}
.grid{display:grid;grid-template-columns:1fr 1fr;gap:16px}@media(max-width:640px){.grid{grid-template-columns:1fr}}
.stat{font:700 30px/1 var(--head)}.log{font:12px/1.6 ui-monospace,Menlo,monospace;color:#46526f;max-height:220px;overflow:auto;white-space:pre-wrap}
.nav{display:flex;gap:6px;margin:-8px 0 20px;border-bottom:1px solid var(--line);flex-wrap:wrap}
.nav button:hover{background:none;color:var(--fire)}.nav button{background:none;color:var(--muted);border:0;border-bottom:2px solid transparent;border-radius:0;padding:10px 14px;font-weight:600}
.nav button.on{color:var(--fire);border-bottom-color:var(--fire)}.nav .badge{margin-left:4px}
.sec{font-weight:600;margin:14px 0 6px}.prop{border:1px solid var(--line);border-radius:10px;padding:10px 12px;margin-bottom:8px;background:#fafcff}
.prop .hint,.hint{font-size:13px;color:var(--muted);margin-top:6px}.ok{color:var(--ok);font-size:14px}.warn{background:#fff6e6;border:1px solid #f1d6a8;border-radius:10px;padding:10px 12px;font-size:14px;margin-top:10px}
.msg{margin-top:10px;font-size:14px}
.tabs{display:flex;flex-wrap:wrap;gap:8px;margin-bottom:12px}.tab{background:#fff;color:var(--ink);border:1px solid var(--line);font-weight:500}.tab:hover{background:var(--soft)}
.tab.on{border-color:var(--fire);color:var(--fire)}.tab .badge{margin-left:6px}.sub{background:#fafcff;border:1px solid var(--line);border-radius:10px;padding:12px;margin-bottom:12px}.rsgrid{display:grid;grid-template-columns:1fr 1fr;gap:12px;align-items:start}.rsgrid .sub{margin:0}@media(max-width:760px){.rsgrid{grid-template-columns:1fr}}.regrest{margin-top:16px;padding-top:14px;border-top:1px solid var(--line)}.regrest p{margin:0 0 8px;font-size:14px}
select,textarea{width:100%;padding:10px 12px;border:1px solid var(--line);border-radius:10px;font:inherit;background:#fff;color:var(--ink)}
.tbl{border-collapse:collapse;width:100%;font-size:14px}.tbl th,.tbl td{text-align:left;padding:7px 8px;border-bottom:1px solid var(--line);vertical-align:top}
.tbl th{color:var(--muted);font-weight:500}.tbl tr.pend{background:#fff6e6}.tbl tr.new td:first-child{border-left:3px solid var(--fire)}
.tbl td.act{white-space:nowrap;text-align:right}.tbl td.act button{margin-left:8px}
/* 0.22.0: a picture field with its picker; the picture grid */
.imgf{display:flex;gap:8px;align-items:center}.imgf input{flex:1;min-width:0}
.phgrid{display:grid;grid-template-columns:repeat(auto-fill,minmax(120px,1fr));gap:10px;max-height:380px;overflow:auto;margin-top:8px}
.phgrid .ph{display:flex;flex-direction:column;gap:4px;padding:6px;background:#fff;border:1px solid var(--line);border-radius:10px;cursor:pointer;text-align:left;color:var(--ink);font-weight:400}
.phgrid .ph:hover{border-color:var(--fire)}.phgrid .ph img{width:100%;aspect-ratio:1;object-fit:cover;border-radius:6px;background:#f3f5f9}
.phgrid .ph span{font-size:12px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.mrow .meta .mact{margin-left:auto}
.badge{background:var(--fire);color:#fff;border-radius:99px;padding:1px 9px;font-size:12px;letter-spacing:0;vertical-align:middle}
.mchips{display:flex;gap:6px;flex-wrap:wrap;margin:4px 0 12px}.mchips button{background:#fff;color:var(--ink);border:1px solid var(--line);border-radius:99px;padding:6px 12px;font-size:14px;font-weight:500}.mchips button.on{background:var(--ink);color:#fff;border-color:var(--ink)}.mchips button b{margin-left:6px;font-weight:700}
.bkban{display:flex;gap:12px;align-items:center;justify-content:space-between;flex-wrap:wrap;background:#f0f6ff;border:1px solid #cfe0fb;border-radius:12px;padding:10px 14px;margin:0 0 12px;font-size:14.5px}
.mrow{border:1px solid var(--line);border-radius:12px;margin:8px 0;background:#fff;overflow:hidden}.mrow.unread{border-left:4px solid var(--fire)}
.mrow>.mh{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:4px 12px;align-items:center;width:100%;background:none;color:var(--ink);border:0;border-radius:0;padding:10px 14px;text-align:left;font-weight:400;cursor:pointer}
.mrow>.mh:hover{background:#f7faff}.mh .who{font-weight:650}.mrow.unread .mh .who::before{content:"";display:inline-block;width:8px;height:8px;border-radius:50%;background:var(--fire);margin-right:7px;vertical-align:1px}
.mh .due{font-size:12.5px;font-weight:650;color:#1d4fb8;margin-left:10px;white-space:nowrap}.mh .due.late{color:#a3221a}
.mh .kind{font-size:12px;font-weight:600;color:var(--muted);margin-left:8px}.mh .pv{grid-column:1;color:var(--muted);font-size:14px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.mh .when{grid-row:1;grid-column:2;font-size:12.5px;color:var(--muted);white-space:nowrap}
.mh .chip{grid-column:2;justify-self:end;font-size:12px;font-weight:650;border-radius:99px;padding:2px 9px;background:#eef2f8;color:#334}.chip.st-primljeno{background:#fff1e0;color:#9a4b00}.chip.st-u-pripremi{background:#e6f0ff;color:#1d4fb8}.chip.st-spremno{background:#e3f6ea;color:#1c6b3a}.chip.st-otkazano{background:#f3f3f3;color:#777;text-decoration:line-through}
.bktag{display:inline-block;margin-left:8px;font-size:12px;font-weight:650;border-radius:99px;padding:1px 8px;background:#eef2f8;color:#334}.bktag.now{background:#e3f6ea;color:#1c6b3a}.bktag.late{background:#fff1e0;color:#9a4b00}.bkpast{margin:10px 0 14px}.bkpast summary{cursor:pointer;color:var(--muted);font-size:14.5px}
.rep{background:#f5f8fd;border-radius:10px;padding:8px 12px;margin:8px 0;font-size:14.5px;white-space:pre-wrap}.repw{margin:10px 0}.repw textarea{width:100%;margin-bottom:8px}
.seosum{display:flex;gap:18px;align-items:center;flex-wrap:wrap;margin:4px 0 14px}.seosc{font:800 40px/1 var(--head);font-variant-numeric:tabular-nums}.seosc small{font-size:16px;color:var(--muted);font-weight:600}.seosc.ok{color:#1c6b3a}.seosc.mid{color:#9a4b00}.seosc.bad{color:#a3221a}
.seoi{border:1px solid var(--line);border-radius:10px;margin:6px 0;background:#fff}.seoi>summary{list-style:none;cursor:pointer;padding:9px 12px;display:flex;gap:10px;align-items:baseline}.seoi>summary::-webkit-details-marker{display:none}.seoi .lv{font-size:11.5px;font-weight:700;border-radius:99px;padding:1px 8px;flex:none}.lv.vazno{background:#fdecea;color:#a3221a}.lv.preporuka{background:#fff1e0;color:#9a4b00}.lv.info{background:#eef2f8;color:#334}.seoi .ex{padding:0 12px 10px 12px;font-size:14px}.seoi .ex p{margin:4px 0}.seoi code{font-size:12.5px;background:#f5f8fd;border-radius:5px;padding:1px 5px;word-break:break-all}
.serp{border:1px solid var(--line);border-radius:12px;padding:12px 14px;margin:8px 0 10px;background:#fff;font-family:Arial,sans-serif;max-width:640px}.serp .u{color:#202124;font-size:13px}.serp .t{color:#1a0dab;font-size:19px;line-height:1.3;margin:3px 0}.serp .d{color:#4d5156;font-size:14px;line-height:1.45}.serp .none{color:#a3221a}
.seoloc{margin:12px 0;display:grid;gap:8px}.osm .vp{position:relative;height:320px;overflow:hidden;border:1px solid var(--line);border-radius:10px;background:#e9eef3;cursor:crosshair;touch-action:none;user-select:none}.osm .tl img{position:absolute;width:256px;height:256px;pointer-events:none}.osm .pin{position:absolute;width:22px;height:22px;margin:-26px 0 0 -11px;border-radius:50% 50% 50% 0;transform:rotate(-45deg);background:#d93025;border:2px solid #fff;box-shadow:0 1px 4px rgba(0,0,0,.4);pointer-events:none}.osm .pin.gh{background:#6b7a90}.osm .zb{position:absolute;left:8px;top:8px;display:grid;gap:4px}.osm .zb button{width:32px;height:32px;padding:0;font-size:18px;background:#fff;color:#223;border:1px solid var(--line);border-radius:8px}.osm .attr{position:absolute;right:0;bottom:0;font-size:11px;background:rgba(255,255,255,.8);padding:1px 6px}.osm .nomap{font-size:13px;color:var(--muted);margin-top:4px}
.seosg{background:#f3f8f1;border:1px solid #cfe3c8;border-radius:8px;padding:8px 10px;margin-top:6px;display:flex;gap:8px;align-items:baseline;flex-wrap:wrap}.seosg span{flex:1;min-width:200px}
.seopg>summary{display:flex;justify-content:space-between;gap:10px}.seopg .sc{font-weight:700}.seobiz{display:grid;grid-template-columns:1fr 1fr;gap:8px;margin:10px 0}.seobiz label{display:grid;gap:4px;font-size:13.5px;color:var(--muted)}@media(max-width:700px){.seobiz{grid-template-columns:1fr}}
.phrow{display:flex;justify-content:space-between;align-items:center;gap:10px;border:1px solid var(--line);border-radius:10px;padding:10px 12px;margin:8px 0;background:#fff}.phpair{margin-top:12px;border:1px dashed #9fb3d9;border-radius:12px;padding:12px 14px;background:#f8fbff}.phpair ol{margin:0 0 4px 18px;padding:0}.phcode{font:700 30px/1.2 ui-monospace,Menlo,monospace;letter-spacing:.08em;user-select:all}
.mrow .mb{padding:4px 14px 14px;border-top:1px solid var(--line)}.mrow dl{display:grid;grid-template-columns:max-content minmax(0,1fr);gap:6px 18px;margin:12px 0;font-size:15px}.mrow dt{color:var(--muted)}.mrow dd{margin:0;white-space:pre-wrap;overflow-wrap:anywhere}.mrow .mb .meta{margin-top:10px;display:flex;justify-content:space-between;gap:10px;flex-wrap:wrap;font-size:13px;color:var(--muted)}
.badge:empty{display:none}.m{border-top:1px solid var(--line);padding:12px 0}.m.unread{border-left:3px solid var(--fire);padding-left:10px}
.m .ord{margin-top:8px;align-items:center}
.fe{margin-top:14px;border-top:1px solid var(--line);padding-top:12px}.fe-g{display:grid;grid-template-columns:1fr 1fr;gap:10px}.fe-l{display:block;font-size:13px;color:var(--muted)}.fe-l input,.fe-l textarea{display:block;width:100%;margin-top:4px;box-sizing:border-box}
.fe h3{margin:14px 0 6px;font-size:15px}.fe-row{display:grid;grid-template-columns:1fr 190px auto auto auto auto;gap:6px;align-items:center;margin-bottom:6px}.fe-row input[type=text]{min-width:0}.fe-row>input[hidden]{display:none}.fe-row>input:last-child{grid-column:1/-1}
.fe-req{font-size:13px;white-space:nowrap}.fe-pv iframe{width:100%;height:440px;border:1px solid var(--line);border-radius:10px;background:#fff}
@media(max-width:700px){.fe-g{grid-template-columns:1fr}.fe-row{grid-template-columns:1fr 1fr}}.m .ord select{padding:6px 8px}.m .ord input{min-width:160px}
.m .meta{font-size:12px;color:var(--muted);display:flex;justify-content:space-between;gap:8px}.m dl{margin:6px 0 0;display:grid;grid-template-columns:max-content 1fr;gap:2px 12px}
.m dt{color:var(--muted)}.m dd{margin:0;white-space:pre-wrap;word-break:break-word}.x{background:none;color:var(--muted);padding:0;font-weight:400}.x:hover{background:none;color:var(--ink)}.err{color:#b3261e}ul{padding-left:18px;margin:6px 0}
.mark{width:44px;height:44px;flex:none;transition:filter .4s}.mark.down{filter:grayscale(1) opacity(.55)}.mark.down .mk-run{display:none}.mark.down *{animation:none!important}.mk-n{animation:mkn 2.5s ease-in-out infinite;transform-box:fill-box;transform-origin:center}.mk-run{animation:mkr 5s linear infinite}@keyframes mkn{0%,70%,100%{opacity:.75;transform:scale(1)}35%{opacity:1;transform:scale(1.25)}}@keyframes mkr{to{stroke-dashoffset:-60}}@media (prefers-reduced-motion:reduce){.mk-n,.mk-run{animation:none}}
dialog.mdl{border:0;border-radius:14px;padding:22px 24px 18px;max-width:min(440px,calc(100vw - 32px));color:var(--ink);background:#fff;box-shadow:0 20px 60px rgba(15,26,60,.3);font:inherit}
.tools{display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin-top:10px}.tools .muted{font-size:13px}
button.sm{padding:6px 12px;font-size:14px}
button.danger{background:#fff;color:#b3261e;border:1.5px solid #efb4ae;white-space:nowrap}button.danger:hover{background:#fde8e6;color:#8f1d16}button.danger.solid{background:#c62828;color:#fff;border-color:#c62828}button.danger.solid:hover{background:#a51f1f;border-color:#a51f1f;color:#fff}
.autorow{display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-top:10px;font-size:14px}.autorow select{width:auto;padding:6px 10px;font-size:14px}.autorow .err{font-size:13px}
.chk{margin-top:12px;border:1px solid var(--line);border-radius:12px;padding:12px 14px;background:#fafcff;font-size:14px}
.chk .hd{display:flex;gap:10px;align-items:center;margin-bottom:6px}.chk .hd b{font:650 15px/1.3 var(--head)}.chk .hd .x{margin-left:auto}
.chk ul{list-style:none;padding:0;margin:0;max-height:340px;overflow:auto}
.chk li{padding:7px 0;border-top:1px solid var(--line);display:grid;grid-template-columns:96px 1fr;gap:2px 10px}
.lv{font-size:12px;font-weight:600;border-radius:99px;padding:1px 8px;justify-self:start;align-self:start;white-space:nowrap}
.lv.error{background:#fde8e6;color:#b3261e}.lv.warn{background:#fff1d6;color:#8a5a00}.lv.tip{background:var(--soft);color:var(--fire-d)}
.chk .f{font:12px/1.4 ui-monospace,Menlo,monospace;color:var(--muted);word-break:break-all}.chk .t{word-break:break-word}
dialog.mdl.wide{max-width:min(680px,calc(100vw - 32px));width:100%}dialog.mdl.wide .chk{margin:0 0 16px;background:#fff}
.hv{border-top:1px solid var(--line);padding:11px 0;display:flex;gap:14px;align-items:flex-start;font-size:14px}
.mwiz{border:1px solid var(--line);border-radius:10px;padding:12px;margin:0 0 14px}.mwiz .msg a{font-weight:600}
.gbhint{display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px;background:var(--soft);border:1px solid var(--line);border-radius:12px;padding:12px 16px;margin:0 0 16px;font-size:14.5px}.gbhint span{flex:1;min-width:200px}
.gbkinds{display:grid;grid-template-columns:repeat(auto-fill,minmax(190px,1fr));gap:10px}.gbkinds button{background:#fff;color:var(--ink);border:1.5px solid var(--line);text-align:left;padding:14px;border-radius:12px;font-weight:600;line-height:1.3}.gbkinds button:hover{border-color:var(--fire);background:var(--soft)}.gbkinds small{display:block;font-weight:400;color:var(--muted);margin-top:4px}
.gbtop{position:sticky;top:0;z-index:30;display:flex;flex-wrap:wrap;align-items:center;gap:8px;padding:10px 12px;margin:-4px 0 12px;background:#fff;border:1px solid var(--line);border-radius:12px;box-shadow:0 6px 18px rgba(16,27,59,.06)}
.gbcol{-webkit-appearance:none;appearance:none;width:46px!important;height:32px;padding:0!important;border:1px solid var(--line);border-radius:8px;background:none;cursor:pointer}.gbcol::-webkit-color-swatch-wrapper{padding:3px}.gbcol::-webkit-color-swatch{border:0;border-radius:5px}.gbcol::-moz-color-swatch{border:0;border-radius:5px}
.gbpal{display:flex;flex-wrap:wrap;gap:6px;margin-top:10px}.gbpal button{width:44px;height:26px;padding:0;border-radius:7px;border:1.5px solid var(--line);overflow:hidden;display:flex;background:#fff}.gbpal button i{flex:1}.gbpal button.on{outline:2px solid var(--fire);outline-offset:1px}
.gbw{display:grid;grid-template-columns:minmax(340px,420px) 1fr;gap:18px;align-items:start}@media (max-width:1100px){.gbw{grid-template-columns:1fr}}
.gbw>*{min-width:0}.gbr{position:sticky;top:70px}.gbpv{padding:0;overflow:hidden}.gbbar{display:flex;flex-wrap:wrap;align-items:center;gap:8px;padding:10px 12px;border-bottom:1px solid var(--line)}.gbacc>summary{list-style:none;cursor:pointer;display:flex;align-items:center;gap:10px}.gbacc>summary::-webkit-details-marker{display:none}.gbacc>summary h2{margin:0;flex:1}.gbacc>summary::after{content:"";width:9px;height:9px;border-right:2px solid var(--muted);border-bottom:2px solid var(--muted);transform:rotate(45deg);transition:transform .15s}.gbacc[open]>summary{margin-bottom:12px}.gbacc[open]>summary::after{transform:rotate(-135deg)}.gbmade{margin-left:6px;font-size:11px;font-weight:600;padding:1px 6px;border-radius:999px;background:var(--soft);color:var(--muted)}.gblock{margin-bottom:12px}.gbdelbtn:disabled{opacity:.45;cursor:not-allowed}.gbdelbtn{background:#c0392b;border-color:#c0392b;color:#fff}.gbdelbtn:hover{background:#a93226;border-color:#a93226}
.gbddrow{display:flex;align-items:center;gap:8px;margin-top:10px}.gbddrow>span{width:44px;font-size:14px}.gbdd{position:relative;flex:1;min-width:0}
.gbdd>button{width:100%;display:flex;align-items:center;gap:10px;background:#fff;color:var(--ink);border:1px solid var(--line);border-radius:10px;padding:6px 10px;font-weight:500;text-align:left}.gbdd>button::after{content:"";width:7px;height:7px;border-right:2px solid var(--muted);border-bottom:2px solid var(--muted);transform:rotate(45deg);margin:-4px 4px 0 auto;flex:none}
.gbdd ul{position:absolute;z-index:40;left:0;right:0;top:calc(100% + 4px);margin:0;padding:4px;list-style:none;background:#fff;border:1px solid var(--line);border-radius:10px;box-shadow:0 12px 32px rgba(15,26,60,.16);max-height:360px;overflow:auto}
.gbdd li{display:flex;align-items:center;gap:10px;padding:6px 8px;border-radius:8px;cursor:pointer}.gbdd li:hover,.gbdd li.act{background:var(--soft)}.gbdd li.on{outline:2px solid var(--fire);outline-offset:-2px}
.gbdd .sw{display:flex;align-items:center;gap:6px;width:92px;height:34px;padding:0 8px;border-radius:7px;border:1px solid;flex:none;font-size:17px;overflow:hidden}.gbdd .sw i{width:12px;height:12px;border-radius:50%;flex:none}.gbdd .sw i:first-of-type{margin-left:auto}
.gbdd .pl{display:flex;width:92px;height:26px;border-radius:7px;overflow:hidden;flex:none;border:1px solid var(--line)}.gbdd .pl i{flex:1}.gbdd .pl i:first-child{flex:2}
.gbdd .tx{min-width:0;line-height:1.25}.gbdd .tx b{display:block;font-weight:600}.gbdd .tx small{display:block;color:var(--muted);font-size:12px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.gbpick.gbdlg{inset:auto;top:50%;left:50%;transform:translate(-50%,-50%);width:min(580px,92vw);max-height:82vh}.gbdlg .danger:not(.ghost){background:#c0392b;border-color:#c0392b;color:#fff}.gbdlg label.it{display:flex;gap:8px;align-items:flex-start;font-size:14px;padding:6px 0;border-bottom:1px solid var(--line)}.gbdlg label.it small{display:block;color:var(--muted)}
.seg{display:flex;border:1px solid var(--line);border-radius:9px;overflow:hidden}.seg button{background:#fff;color:var(--ink);border-radius:0;padding:5px 11px;font-size:13px;font-weight:500}.seg button.on{background:var(--navy);color:#fff}
.gbframe{position:relative;height:calc(100vh - 110px);min-height:480px;overflow:hidden;background:#e9edf4;display:flex;justify-content:center}.gbframe iframe{border:0;background:#fff;width:1280px;height:calc((100vh - 110px)/var(--z,1));transform:scale(var(--z,1));transform-origin:top center;flex:none}.gbframe.tel iframe{width:390px;--z:1;transform:none;height:100%;box-shadow:0 0 0 1px var(--line)}.gbframe iframe.next{position:absolute;visibility:hidden}
.gbstyles{display:grid;grid-template-columns:repeat(4,1fr);gap:6px;margin-top:10px}.gbstyles button{background:#fff;color:var(--ink);border:1.5px solid var(--line);border-radius:10px;padding:8px 4px;font-size:12.5px;font-weight:600}.gbstyles button.on{border-color:var(--fire);background:var(--soft)}.gbstyles i{display:block;height:18px;border-radius:5px;margin-bottom:5px}
.gbp{margin:0 0 6px}.gbh{display:flex;align-items:center;gap:6px;padding:8px 8px 8px 12px;background:#eef3fc;border:1px solid #d6e2f7;border-left:4px solid var(--fire);border-radius:10px}.gbh:hover{background:#e4edfb}.gbp.open .gbh{background:var(--fire);border-color:var(--fire);color:#fff;position:sticky;top:66px;z-index:5}.gbp.open .gbh .n small{color:rgba(255,255,255,.8)}.gbp.open .gbh .mv{background:rgba(255,255,255,.15);color:#fff;border-color:rgba(255,255,255,.35)}
.gbaddrow{display:flex;gap:8px;margin-top:10px;padding:8px 8px 8px 12px;background:#eef3fc;border:1px dashed #b9cdf0;border-left:4px solid var(--fire);border-radius:10px;align-items:center}.gbaddrow select{flex:1}.gbh .n{flex:1;cursor:pointer;min-width:0}.gbh .n b{display:block;font-weight:600}.gbh .n small{display:block;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.gbh .mv{background:#fff;color:var(--muted);border:1px solid var(--line);width:28px;height:28px;padding:0;border-radius:7px}.gbp.off .n{opacity:.5}
.gbf{display:grid;gap:8px;padding:10px 4px 14px}
.gbfoc{position:relative;display:inline-block;cursor:crosshair}.gbfoc img{width:220px;max-width:100%;border-radius:8px;display:block}.gbfoc i{position:absolute;width:16px;height:16px;border-radius:50%;border:3px solid #fff;box-shadow:0 0 0 2px var(--fire);transform:translate(-50%,-50%);pointer-events:none}.gbf label,.gbf .gblab{font-size:12.5px;font-weight:600;color:var(--muted);display:grid;gap:4px}.gbf textarea{width:100%;font:inherit;padding:8px 10px;border:1px solid var(--line);border-radius:10px;min-height:70px}
.gbpics{display:flex;flex-wrap:wrap;gap:6px}.gbpics img{width:64px;height:64px;object-fit:cover;border-radius:8px;border:1px solid var(--line)}
.gbpick{position:fixed;inset:5% 8%;background:#fff;border-radius:14px;box-shadow:0 20px 60px rgba(0,0,0,.3);z-index:90;display:flex;flex-direction:column;padding:16px}.gbpick .phgrid{flex:1;overflow:auto;display:grid;grid-template-columns:repeat(auto-fill,minmax(120px,1fr));gap:8px;margin-top:10px}.gbpick .phgrid button{background:#fff;border:2px solid var(--line);padding:0;border-radius:10px;overflow:hidden;color:var(--ink);font-size:11px}.gbpick .phgrid button.on{border-color:var(--fire)}.gbpick .phgrid img{width:100%;aspect-ratio:1;object-fit:cover;display:block}
.hcmp{display:flex;flex-wrap:wrap;gap:8px;align-items:center;font-size:14px;margin-bottom:10px}.hcmp select{width:auto;max-width:100%}
.hfl a{display:block;cursor:pointer;font-family:ui-monospace,Consolas,monospace;font-size:13px;padding:1px 0}.hfl .ad{color:var(--ok,#1a7f37)}.hfl .rm{color:var(--err,#cf222e)}
.hdf{margin:8px 0 12px;border:1px solid var(--line);border-radius:8px;overflow:auto;max-height:480px;font:12.5px/1.45 ui-monospace,Consolas,monospace}.hdf .hd{padding:6px 10px;font-family:inherit;background:var(--soft,#f6f8fa);border-bottom:1px solid var(--line);position:sticky;top:0}
.hdf .l{display:flex;white-space:pre-wrap;word-break:break-all}.hdf .n{flex:0 0 76px;color:var(--mut,#888);text-align:right;padding-right:8px;user-select:none}.hdf .t{flex:1;padding-left:6px}.hdf .p{background:#e6ffec}.hdf .m{background:#ffebe9}.hdf .g{color:var(--mut,#888);background:var(--soft,#f6f8fa);padding:2px 10px}
@media (prefers-color-scheme:dark){.hdf .p{background:#12361f}.hdf .m{background:#4a1d1d}}
.hv:first-child{border-top:0;padding-top:0}.hv .when{font-weight:600;font-size:15px}.hv .on{color:var(--ok);font-weight:600;font-size:13px;margin-left:6px}
.hv .ch{color:var(--muted);margin-top:2px}.hv .act{margin-left:auto;display:flex;gap:6px;flex:none}
.pl{color:var(--ok)}.mn{color:#b3261e}.hv details{margin-top:4px}.hv summary{cursor:pointer;color:var(--fire);font-size:13px}
.hv .fl{font:12px/1.6 ui-monospace,Menlo,monospace;color:#46526f;margin-top:4px;word-break:break-all}
.tiles{display:grid;grid-template-columns:repeat(4,1fr);gap:12px;margin:14px 0 18px}.tile{border:1px solid var(--line);border-radius:12px;padding:12px 14px}.onstrip{display:grid;grid-template-columns:repeat(30,1fr);gap:3px;margin:-6px 0 12px}.onstrip i{height:14px;border-radius:3px;background:var(--line)}.onstrip i.h{background:#9cc0f5}.onstrip i.f{background:var(--fire)}
.tile .n{font:700 26px/1.1 var(--head);color:var(--ink);font-variant-numeric:tabular-nums}.tile .l{font-size:13px;color:var(--muted);margin-top:4px}
@media(max-width:700px){.tiles{grid-template-columns:repeat(2,1fr)}}
.chart{position:relative}.chart svg{width:100%;height:auto;display:block}.chart .bar{fill:var(--fire)}.chart .bar.z{fill:var(--line)}.chart .hit{fill:transparent;cursor:default}
.chart .hit:hover+.bar,.chart .bar.hl{fill:var(--fire-d)}.chart text{font:11px system-ui,sans-serif;fill:var(--muted)}.chart .gl{stroke:var(--line);stroke-width:1}
.chart .read{font-size:13px;color:var(--muted);min-height:20px;margin-top:6px}
.card.reg{border:2px solid var(--fire);box-shadow:0 0 0 4px var(--soft)}.card.reg input{display:block;width:100%}.grid2{display:grid;grid-template-columns:1fr 1fr;gap:18px}@media(max-width:800px){.grid2{grid-template-columns:1fr}}.grid2 .card{margin:0}
.kv{list-style:none;margin:0;padding:0}.kv li{padding:7px 0;border-top:1px solid var(--line);font-size:14px}.kv li:first-child{border-top:0}
.kv .r{display:flex;gap:10px}.kv .k{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-family:ui-monospace,Menlo,monospace;font-size:13px}.kv .v{font-variant-numeric:tabular-nums;font-weight:600}
#recKey{font:600 22px/1.5 ui-monospace,Menlo,monospace;letter-spacing:.06em;background:#f4f7fc;border:1px dashed #9fb3d9;border-radius:10px;padding:12px 14px;margin:10px 0;word-spacing:.3em;user-select:all}
.rec-qr svg{width:150px;height:150px;display:block}
#recSheet{font-family:inherit;color:#111}#recSheet .k{font:700 24px/1.6 ui-monospace,Menlo,monospace;letter-spacing:.08em;word-spacing:.35em;border:2px solid #111;border-radius:10px;padding:14px 18px;margin:16px 0}
#recSheet svg{width:170px;height:170px}#recSheet ol{padding-left:20px;line-height:1.55}#recSheet .warn{border-left:4px solid #b42318;padding:8px 12px;background:#fff4f2}
@media print{body{background:#fff!important}body *{visibility:hidden!important}#recSheet,#recSheet *{visibility:visible!important}#recSheet{display:block!important;position:absolute;left:0;top:0;width:100%;padding:24px}}
.kv .k.tt{font-family:inherit;font-size:14px;font-weight:600}.kv .pth{color:var(--muted);font:400 12px ui-monospace,Menlo,monospace;margin-left:6px}.kv .b{height:3px;border-radius:2px;background:var(--fire);opacity:.35;margin-top:5px}
.cp{display:flex;gap:10px;align-items:center;padding:8px 0;border-top:1px solid var(--line);font-size:14px}.cp:first-child{border-top:0}.cp .c{flex:1}
.pill{font-size:12px;font-weight:600;border-radius:99px;padding:2px 9px;white-space:nowrap}.pill.ok{background:#e3f4ea;color:var(--ok)}.pill.old{background:var(--soft);color:var(--fire-d)}.pill.bad{background:#fde8e6;color:#b3261e}.pill.noanswer,.pill.offline{background:#eef1f6;color:var(--muted)}
.dns{width:100%;border-collapse:collapse;font-size:14px;margin:10px 0}.dns th,.dns td{text-align:left;padding:7px 8px;border-top:1px solid var(--line);vertical-align:top}.dns th{font-weight:600;color:var(--muted);font-size:12px;border-top:0}
.dns code{font:13px ui-monospace,Menlo,monospace;background:#f3f6fb;padding:2px 6px;border-radius:6px;word-break:break-all;cursor:copy}.dmok{display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-top:10px}
#tour{position:fixed;inset:0;z-index:60;pointer-events:none}
#tourHole{position:fixed;border-radius:12px;box-shadow:0 0 0 9999px rgba(15,26,60,.55);outline:3px solid #6fa0f0;transition:left .25s,top .25s,width .25s,height .25s;pointer-events:none}
#tourBox{position:fixed;pointer-events:auto;background:#fff;border-radius:14px;padding:16px 18px;width:min(360px,calc(100vw - 24px));box-sizing:border-box;box-shadow:0 12px 40px rgba(15,26,60,.35)}
#tourStep{font-size:13px;margin-bottom:4px}#tourBox .mdl-row{display:flex;gap:10px;justify-content:flex-end;align-items:center}#tourSkip{margin-right:auto}#tourTxt{margin:0 0 14px;line-height:1.5}
.bktop h3{margin:0 0 8px}.bktop>button{margin-top:4px}details.bkset{margin-top:18px;border-top:1px solid var(--line);padding-top:12px}details.bkset>summary{cursor:pointer;font-weight:600;font-size:16px;padding:4px 0}details.bkset[open]>summary{margin-bottom:10px}.bkdays{display:grid;grid-template-columns:80px 130px 10px 130px 14px 130px 10px 130px;justify-content:start;gap:6px 10px;align-items:center;margin:8px 0}.bkdays input[type=time]{padding:6px 8px;width:130px}#bkBox input[type=date]{width:auto}#bkBox .autorow select{width:auto}.bkchip{display:inline-flex;gap:6px;align-items:center;background:var(--soft);border-radius:99px;padding:3px 6px 3px 10px;margin:3px;font-size:13px}.bkchip button{padding:0 6px;background:none;color:var(--muted)}table.bk{width:100%;border-collapse:collapse;font-size:14px;margin-top:8px}table.bk td,table.bk th{text-align:left;padding:6px 8px;border-top:1px solid var(--line);vertical-align:top}table.bk tr.off td{opacity:.55;text-decoration:line-through}table.bk tr.off td:last-child{text-decoration:none}
.helphd{display:flex;align-items:center;gap:10px}.helphd h2{margin:0}.helphd button{margin-left:auto}

.help details.hgrp{border-top:0;padding:0;margin:0}summary.helphd{cursor:pointer;list-style:none}summary.helphd::-webkit-details-marker{display:none}summary.helphd::before{content:"";width:8px;height:8px;border-right:2px solid var(--muted);border-bottom:2px solid var(--muted);transform:rotate(-45deg);transition:transform .15s;margin:0 4px 0 2px;flex:none}
details.hgrp[open]>summary.helphd::before{transform:rotate(45deg)}.hcount{font-size:13px}details.hgrp[open]>summary.helphd{margin-bottom:6px}
.help details.hgrp>details:first-of-type{margin-top:8px}
.help details{border-top:1px solid var(--line);padding:10px 0}.help details:first-of-type{margin-top:10px}
.help summary{cursor:pointer;font-weight:600}.helpbody p{margin:8px 0 0;line-height:1.55;font-size:15px}.helpbody code{font:13px ui-monospace,Menlo,monospace;background:#f3f6fb;padding:1px 5px;border-radius:5px;word-break:break-all}
dialog.mdl::backdrop{background:rgba(15,26,60,.5)}
dialog.mdl p{margin:0 0 16px;white-space:pre-line;line-height:1.5}
dialog.mdl input{width:100%;box-sizing:border-box;margin-bottom:16px}
dialog.mdl .mdl-row{display:flex;gap:10px;justify-content:flex-end}

/* ---- 0.10.29: new look (top strip, white bar, cards with icon headers) ---- */
:root{--bg:#eef2f8;--line:#e2e8f1;--soft:#eaf1fd;--navy:#101b3b}
body{background:var(--bg)}
main{max-width:1120px}
body{overflow-x:hidden;overflow-x:clip}.topbar{position:relative;z-index:30;display:flex;align-items:center;gap:14px;height:40px;background:var(--navy);color:#c9d5f0;font-size:13px;margin:0 calc(50% - 50vw);padding:0 calc(50vw - 50%)}
.tb-st{display:flex;align-items:center;gap:8px;min-width:0;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.tb-dot{width:8px;height:8px;border-radius:50%;background:#4ade80;flex:none}.tb-dot.down{background:#94a3b8}
.tb-r{margin-left:auto;display:flex;align-items:center;gap:12px}.topbar a{color:#cfe0ff}
#lang{margin:0;border:1px solid rgba(255,255,255,.25);border-radius:8px}#lang button{padding:3px 9px;font-size:12px}
header{display:flex;align-items:center;gap:12px;margin:0 0 24px;padding:14px 0;background:#fff;color:var(--ink);box-shadow:0 0 0 100vmax #fff,0 1px 0 100vmax var(--line);clip-path:inset(0 -100vmax -1px)}
header{position:sticky;top:var(--tbh);z-index:25}
:root{--tbh:40px}.topbar{position:sticky;top:0;transition:height .2s,font-size .2s}header{transition:padding .2s}header .mark{transition:width .2s,height .2s,filter .4s}
@media(max-width:560px){.topbar .tb-st #sub{display:none}.acct>button>span:nth-child(2){max-width:110px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}}html.sc{--tbh:30px}html.sc .topbar{height:30px;font-size:12px}html.sc #lang button{padding-top:2px;padding-bottom:2px}html.sc header{padding:6px 0}html.sc header .mark{width:30px;height:30px}html.sc .acct>button{padding:1px 8px 1px 1px;font-size:12px}html.sc .acct>button .av{width:22px;height:22px;font-size:10px}
section>.card{scroll-margin-top:var(--scm,120px)}html{scrollbar-gutter:stable}
header h1{font:italic 800 25px/1 var(--head);letter-spacing:-.03em;color:var(--ink);margin:0 8px 0 0}.mark{width:40px;height:40px}
header .nav{margin:0 0 0 auto;border:0;gap:2px;flex-wrap:wrap;justify-content:flex-end}
.nav button{color:var(--ink);font-weight:500;padding:8px 11px;border-bottom:0;border-radius:8px}.nav button:hover{background:var(--soft);color:var(--fire)}
.nav button.on{color:var(--fire);background:var(--soft)}
@media(max-width:900px){header{flex-wrap:wrap}header .nav{margin:0;justify-content:flex-start;width:100%}}
.acct{position:relative}.acct>button{display:flex;align-items:center;gap:8px;background:#1b2a57;color:#fff;border-radius:99px;padding:3px 10px 3px 3px;font-size:13px;font-weight:600}.acct>button:hover{background:#24376f}
.av{display:grid;place-items:center;width:26px;height:26px;border-radius:50%;background:var(--fire);color:#fff;font:700 11px/1 var(--head);letter-spacing:.02em;flex:none}.av.lg{width:40px;height:40px;font-size:14px}
.acctMenu{position:absolute;right:0;top:calc(100% + 8px);z-index:50;width:290px;background:#16224a;color:#e6ecfb;border-radius:12px;box-shadow:0 18px 50px rgba(8,14,35,.45);overflow:hidden;font-size:14px}
.acctMenu .ah{display:flex;gap:12px;align-items:center;padding:14px 16px;border-bottom:1px solid rgba(255,255,255,.08)}.acctMenu .ah b{display:block;font-size:15px;color:#fff}.acctMenu .ah span{font-size:12px;color:#9fb0d8}
.acctMenu button{display:flex;gap:12px;align-items:center;width:100%;background:none;color:#e6ecfb;border-radius:0;padding:10px 16px;font-weight:500;text-align:left}.acctMenu button:hover,.acctMenu button:focus-visible{background:rgba(255,255,255,.07)}
.acctMenu button svg{width:17px;height:17px;flex:none;opacity:.85}.acctMenu hr{border:0;border-top:1px solid rgba(255,255,255,.08);margin:4px 0}.acctMenu .out{color:#ff8a80}
.acctMenu .sitesH{padding:8px 16px 2px;color:#9fb0d8;font-size:12px}.acctMenu .site{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.acctMenu .site.cur{font-weight:700}.acctMenu .st{margin-left:auto;font-size:12px;font-weight:500;color:#9fb0d6;white-space:nowrap}.acctMenu .sw{background:rgba(255,255,255,.05);border-top:1px solid rgba(255,255,255,.08);padding:12px 16px}.acctMenu .sw small{display:block;color:#9fb0d8;font-weight:400;font-size:12px}.acctMenu .sw .ic{display:grid;place-items:center;width:30px;height:30px;border-radius:8px;background:var(--fire)}
.card{border-radius:12px;border-color:var(--line);padding:20px 22px;box-shadow:0 1px 2px rgba(16,27,59,.04)}
.card>h2:first-child{display:flex;align-items:center;gap:12px;margin:-20px -22px 18px;padding:14px 22px;border-bottom:1px solid var(--line);font:600 17px/1.25 var(--head)}
.card>h2:first-child .badge{margin-left:2px}.helphd h2{margin:0!important;padding:0!important;border:0!important}
.ico{display:grid;place-items:center;width:34px;height:34px;border-radius:9px;background:var(--soft);color:var(--fire);flex:none}.ico svg{width:18px;height:18px}
button,a.btn{border-radius:8px}button.ghost{color:var(--ink);border:1px solid #cfd7e6;background:#fff}button.ghost:hover{background:#f5f8fd;color:var(--fire)}
input:not([type=checkbox]):not([type=radio]),select,textarea{border-radius:8px;border-color:#d5dcea}
.hero{background:var(--navy);color:#fff;border-radius:12px;padding:22px 24px;margin-bottom:16px}.hero h2{font:700 24px/1.2 var(--head);margin:0;letter-spacing:-.01em}.hero p{margin:4px 0 0;color:#aebce0}
.htiles{display:grid;grid-template-columns:repeat(4,1fr);gap:14px;margin-bottom:16px}@media(max-width:760px){.htiles{grid-template-columns:repeat(2,1fr)}}
.htile{display:flex;gap:14px;align-items:center;background:#fff;border:1px solid var(--line);border-radius:12px;padding:16px;color:var(--ink);text-align:left;font-weight:400}.htile:hover{background:#fff;border-color:#bcd0f2;box-shadow:0 2px 10px rgba(16,27,59,.06)}
.htile .n{font:700 26px/1 var(--head);font-variant-numeric:tabular-nums}.htile .l{font-size:13.5px;color:var(--muted);margin-top:4px}.htile .ico{width:42px;height:42px;border-radius:10px}
.home{display:grid;grid-template-columns:270px minmax(0,1fr);gap:16px 20px;margin-bottom:16px}.home>.side{grid-column:1;grid-row:1/span 3;display:flex;flex-direction:column}.home:has(>.reg:not([hidden]))>.side{grid-row:1/span 4}.home>.side>.card{flex:1;margin:0;display:flex;flex-direction:column}
.home>.hero,.home>.htiles,.home>.card{grid-column:2;margin:0}.side .lk{margin-top:auto}
@media(max-width:860px){.home{grid-template-columns:minmax(0,1fr)}.home>.side{grid-row:auto;order:9}.home>.hero,.home>.htiles,.home>.card{grid-column:1}}
.side .card{padding:0;overflow:hidden}.side .who{display:flex;gap:12px;align-items:center;padding:16px 18px}.side .who b{display:block;font-size:16px}.side .who span{font-size:13px;color:var(--muted);word-break:break-all}.side .who .av{color:#fff;font-size:14px;word-break:normal}
.side .addr{padding:0 18px 14px;font-size:14px;word-break:break-all}.side .st{display:flex;gap:8px;align-items:center;font-size:13.5px;padding:0 18px 14px;color:var(--muted)}
.side .rsn{margin:0 18px 14px;padding:12px;border:1px solid var(--line);border-radius:10px;background:#fafcff}.side .rsn p{margin:0 0 8px;font-size:13.5px;color:var(--muted)}.side .rsn button{width:100%}.side .lk{border-top:1px solid var(--line);padding:6px 0}.side .lk button{display:flex;gap:10px;align-items:center;width:100%;background:none;color:var(--ink);font-weight:500;padding:9px 18px;border-radius:0;font-size:14.5px;text-align:left}.side .lk button:hover{background:#f5f8fd;color:var(--fire)}.side .lk svg{width:17px;height:17px;color:var(--muted)}
.reccode{font:700 20px/1.3 ui-monospace,Menlo,monospace;letter-spacing:.06em;background:#f5f8fd;border:1px dashed #9db7e6;border-radius:10px;padding:12px 14px;margin:10px 0;text-align:center}
.qr{width:180px;height:180px;background:#fff;border:1px solid var(--line);border-radius:10px;padding:8px}.qr svg{width:100%;height:100%}

/* ---- 0.19.0: left list (like the gateway's management), top bar, overview ---- */
:root{--bg:#f4f5fb;--line:#e4e6f1;--ink:#17162e;--muted:#6f6e8a;--fire:#4b3fd1;--fire-d:#3d32b8;--soft:#ecebfd;--navy:#16152f;--side:#16152f;--side2:#232148;--side-ink:#c9c8e6;--side-mut:#8a89ad;--sw:248px;--tbh:56px;--ok:#1f7a4a}
html{scrollbar-gutter:auto}body{background:var(--bg);font-size:15px}
.shell{display:grid;grid-template-columns:var(--sw) minmax(0,1fr);min-height:100vh;transition:grid-template-columns .18s}
html.snmin{--sw:64px}
main{max-width:none;margin:0;padding:0 28px 60px;min-width:0}
main>section{max-width:1180px}
.sidenav{position:sticky;top:0;height:100vh;background:var(--side);color:var(--side-ink);display:flex;flex-direction:column;z-index:40}
.sn-brand{display:flex;align-items:center;gap:10px;height:var(--tbh);padding:0 16px;border-bottom:1px solid rgba(255,255,255,.07);flex:none}
.sn-brand .mark{width:30px;height:30px}
.sn-brand h1,header h1{font:italic 800 22px/1 var(--head);letter-spacing:-.03em;color:#fff;margin:0}
.sn-ver{margin-left:auto;font-size:11.5px;color:var(--side-mut);white-space:nowrap}
.sidenav .acct{margin:12px 12px 6px;position:relative}
.sidenav .acct>button{width:100%;display:flex;align-items:center;gap:10px;background:var(--side2);border:1px solid rgba(255,255,255,.06);border-radius:10px;padding:8px 10px;color:#fff;font-weight:600;font-size:14px;text-align:left}
.sidenav .acct>button:hover{background:#2c2a57}
.sidenav .acct>button>span:nth-child(2){flex:1;min-width:0;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.sidenav .acct>button>span:last-child{color:var(--side-mut);font-size:12px}
.sidenav .acct .av{width:28px;height:28px;border-radius:8px;background:#2f6d3a}
.sidenav .acctMenu{left:0;right:auto;top:calc(100% + 6px);width:276px;background:#232148;max-height:calc(100vh - 140px);overflow:auto}
.sidenav .nav{display:block;margin:0;border:0;padding:4px 10px 12px;flex:1;overflow-y:auto}
.sidenav .nav .grp{font-size:11.5px;font-weight:600;color:var(--side-mut);padding:14px 10px 6px;white-space:nowrap}
.sidenav .nav button{display:flex;align-items:center;gap:11px;width:100%;background:none;color:var(--side-ink);border:0;border-radius:8px;padding:8px 10px;font-weight:500;font-size:14.5px;text-align:left;white-space:nowrap;position:relative}
.sidenav .nav button:hover{background:rgba(255,255,255,.06);color:#fff}
.sidenav .nav button.on{background:var(--fire);color:#fff}
.sidenav .nav button svg{width:18px;height:18px;flex:none}
.sidenav .nav .nl{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis}
.sidenav .nav .badge{margin:0;background:#ff6b5b;font-weight:700;font-size:11px;padding:0 7px;line-height:18px}
.sidenav .nav button.on .badge{background:#fff;color:var(--fire)}
.sn-foot{display:flex;align-items:center;gap:8px;padding:10px 12px;border-top:1px solid rgba(255,255,255,.07);font-size:12.5px;color:var(--side-ink);flex:none}
.sn-foot #sub{flex:1;min-width:0;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.sn-col{background:none;color:var(--side-mut);width:30px;height:30px;padding:0;border-radius:7px;font-weight:400;flex:none}.sn-col:hover{background:rgba(255,255,255,.08);color:#fff}
html.snmin .sn-brand h1,html.snmin .sn-ver,html.snmin .nav .nl,html.snmin .sn-foot #sub,html.snmin .sidenav .acct>button>span:not(.av){display:none}
html.snmin .sn-brand{justify-content:center;padding:0}html.snmin .sidenav .acct>button{justify-content:center;padding:8px 0}
html.snmin .nav .grp{font-size:0;height:1px;padding:0;margin:8px;background:rgba(255,255,255,.08)}
html.snmin .sidenav .nav button{justify-content:center;padding:9px 0}
html.snmin .sidenav .nav .badge{position:absolute;top:2px;right:4px;padding:0 5px;font-size:10px;line-height:15px}
html.snmin .sn-foot{flex-direction:column}
.topbar{position:sticky;top:0;z-index:30;display:flex;align-items:center;gap:14px;height:var(--tbh);margin:0 -28px 22px;padding:0 28px;background:rgba(255,255,255,.94);backdrop-filter:blur(8px);color:var(--ink);font-size:14px;border-bottom:1px solid var(--line)}
html.sc{--tbh:56px}html.sc .topbar{height:var(--tbh);font-size:14px}
.topbar .burger{display:none;background:none;color:var(--ink);font-size:20px;padding:4px 8px;font-weight:400}
.crumbs{display:flex;align-items:center;gap:8px;min-width:0;white-space:nowrap;color:var(--muted)}.crumbs b{color:var(--ink);font-weight:600}.crumbs #crSite{overflow:hidden;text-overflow:ellipsis;max-width:280px}
.topbar .tb-r{margin-left:auto;display:flex;align-items:center;gap:12px}
.topbar a{color:var(--fire)}
.topbar #lang{border:1px solid var(--line);border-radius:8px;overflow:hidden}.topbar #lang button{background:#fff;color:var(--muted);padding:5px 10px;font-size:12.5px;border-radius:0}.topbar #lang button.on{background:var(--ink);color:#fff}
.sn-back{display:none}
section>.card{scroll-margin-top:calc(var(--tbh) + 16px)}
.card{border-radius:12px}.card>h2:first-child{font-size:16px}
.ico{background:var(--soft);color:var(--fire)}
button.ghost{border-color:#d6d8ea}
.fld{margin-top:16px}.fld .lbl{font-size:13.5px;font-weight:600;color:var(--muted);margin-bottom:6px}
#nameRow.off input{background:#f4f5fb;color:var(--muted)}
/* overview */
.ovh{display:flex;align-items:flex-end;gap:16px;margin:0 0 18px}.ovh h2{margin:0;font:650 24px/1.2 var(--head);letter-spacing:-.01em}.ovh p{margin:4px 0 0;color:var(--muted)}
.ovst{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:16px;align-items:center}
.ovst .u{font-size:18px;font-weight:650;display:flex;gap:10px;align-items:center;flex-wrap:wrap;word-break:break-all}.ovst .u a{color:var(--ink);text-decoration:none}.ovst .u a:hover{color:var(--fire)}
.ovst .meta{display:flex;gap:6px 18px;flex-wrap:wrap;color:var(--muted);font-size:13.5px;margin-top:6px}.ovst .meta b{color:var(--ink);font-weight:500}
.ovst .acts{display:flex;flex-direction:column;gap:8px}
.ovk{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px;margin-bottom:16px}
.ovk .card{margin:0;padding:16px 18px;cursor:pointer;transition:border-color .15s}.ovk .card:hover{border-color:#c5c1f2}
.ovk .l{color:var(--muted);font-size:13.5px;font-weight:500}.ovk .v{font:650 26px/1.15 var(--head);letter-spacing:-.02em;margin-top:6px;font-variant-numeric:tabular-nums}.ovk .v small{font-size:15px;color:var(--muted);font-weight:500}.ovk .s{font-size:13px;color:var(--muted);margin-top:3px}
.ovk svg.sp{display:block;width:100%;height:30px;margin-top:10px}
.ovg{display:grid;grid-template-columns:minmax(0,1.5fr) minmax(0,1fr);gap:16px;margin-bottom:16px}.ovg>.card{margin:0}
.ovch{position:relative;height:220px}.ovch svg{width:100%;height:100%;overflow:visible}.ovch text{font:11px Inter,system-ui,sans-serif;fill:var(--muted)}
.ovtip{position:absolute;pointer-events:none;background:var(--ink);color:#fff;font-size:12px;border-radius:7px;padding:5px 8px;white-space:nowrap;transform:translate(-50%,-115%);opacity:0;transition:opacity .1s}
.ovl{margin:-6px -22px -20px}.ovl .it{display:grid;grid-template-columns:auto minmax(0,1fr) auto;gap:12px;align-items:center;padding:11px 22px;border-top:1px solid var(--line);background:none;color:var(--ink);border-radius:0;font-weight:400;text-align:left;width:100%}.ovl .it:first-child{border-top:0}.ovl .it:hover{background:#fafaff}
.ovl .t{font-weight:600}.ovl .t small{font-weight:400;color:var(--muted);margin-left:6px}.ovl .t.new::before{content:"";display:inline-block;width:7px;height:7px;border-radius:50%;background:var(--fire);margin-right:7px;vertical-align:1px}
.ovl .pv{color:var(--muted);font-size:13.5px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.ovl .w{font-size:12.5px;color:var(--muted);white-space:nowrap;text-align:right}
.ovl .av{width:32px;height:32px;font-size:12px}
.ovl .rc{width:32px;height:32px;border-radius:9px;display:grid;place-items:center;font-weight:700}.rc.warn{background:#fff2e2;color:#b25e00;border:0;padding:0;margin:0}.rc.info{background:var(--soft);color:var(--fire)}.rc.ok{background:#e5f4ec;color:var(--ok)}
.ovl .rc svg{width:16px;height:16px}
.ovl .empty{padding:18px 22px;color:var(--muted)}
.meter{height:6px;background:#eceef6;border-radius:99px;overflow:hidden;margin-top:6px}.meter i{display:block;height:100%;background:var(--fire);border-radius:99px}
@media(max-width:1000px){.ovk{grid-template-columns:repeat(2,minmax(0,1fr))}}@media(max-width:900px){.ovg{grid-template-columns:minmax(0,1fr)}}
@media(max-width:800px){
 .shell,html.snmin .shell{grid-template-columns:minmax(0,1fr)}
 .sidenav{position:fixed;left:-290px;top:0;width:272px;transition:left .2s;box-shadow:0 0 40px rgba(0,0,0,.35)}
 html.snopen .sidenav{left:0}html.snopen .sn-back{display:block;position:fixed;inset:0;background:rgba(15,14,40,.45);z-index:35}
 html.snmin .sn-brand h1,html.snmin .sn-ver,html.snmin .nav .nl,html.snmin .sn-foot #sub,html.snmin .sidenav .acct>button>span:not(.av){display:revert}
 .sn-col{display:none}.topbar .burger{display:block}main{padding:0 14px 50px}.topbar{margin:0 -14px 16px;padding:0 10px}
 .crumbs #crSite,.crumbs .crs,.topbar #support{display:none}.fld .row{flex-wrap:wrap}.fld .row input{flex:1 1 100%}.ovst{grid-template-columns:1fr}.ovst .acts{flex-direction:row;flex-wrap:wrap}
}
.acctMenu button.site{display:flex;align-items:center;gap:10px}.acctMenu button.site .go{margin-left:auto;display:inline-flex;opacity:.75}.acctMenu button.site:hover .go{opacity:1;color:#fff}.acctMenu button.site .go svg{width:16px;height:16px;margin:0}

/* 0.19.1: the content takes the whole width; the overview fits on one screen */
.sidenav .nav button{padding:6px 10px}.sidenav .nav .grp{padding:10px 10px 4px}.sidenav .acct{margin:10px 12px 4px}
main>section{max-width:none}
#t-over .card{padding:14px 18px;margin:0}#t-over .card>h2:first-child{margin:-14px -18px 8px;padding:10px 18px;font-size:15px}#t-over .card>h2:first-child .ico{width:28px;height:28px}#t-over .card>h2:first-child .ico svg{width:16px;height:16px}
.ovst .acts{flex-direction:row;align-self:start}.ovl .t,.ovl .pv{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.ovl .it{padding:8px 18px}.ovl .av{width:30px;height:30px}.ovh h2{font-size:20px}.ovh{margin-bottom:12px}.ovk .card{padding:12px 16px}
.ovh{margin:0 0 14px}.ovh h2{font-size:21px}.ovh p{margin-top:2px}
.ovst{margin-bottom:14px!important}.ovst .u{font-size:17px}
.ovchips{display:flex;flex-wrap:wrap;gap:8px;margin-top:10px}
.ovchip{display:inline-flex;align-items:center;gap:7px;border:1px solid var(--line);background:#fff;color:var(--ink);border-radius:99px;padding:3px 11px 3px 4px;font-size:12.5px;font-weight:500}.ovchip:hover{border-color:#c5c1f2;background:#fafaff}
.ovchip i{width:20px;height:20px;border-radius:50%;display:grid;place-items:center;font-style:normal;font-size:11px;font-weight:700}.ovchip.ok i{background:#e5f4ec;color:var(--ok)}.ovchip.warn i{background:#fff2e2;color:#b25e00}
.ovk{gap:14px;margin-bottom:14px}.ovk .v{font-size:24px}.ovk svg.sp{margin-top:6px;height:26px}
.ovg3{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:14px}
.ovch{height:clamp(120px,calc(100vh - 525px),420px)}
#t-over{margin-bottom:-40px}.ovg3>.card:not(:first-child){height:0;min-height:100%;overflow:hidden;display:flex;flex-direction:column}.ovg3>.card .ovl{overflow:hidden}
.ovl{margin:-4px -18px -16px}.ovl .it{padding:9px 18px}.ovl .empty{padding:14px 18px}
@media(max-width:1250px){.ovg3{grid-template-columns:minmax(0,1fr) minmax(0,1fr)}.ovch{height:220px}.ovg3>.card:not(:first-child){height:auto;min-height:0}}
@media(max-width:760px){.ovg3{grid-template-columns:minmax(0,1fr)}}
/* 0.20.1: on a phone nothing goes past the right edge: the messages' toolbar wraps, a long "rok" goes to its own line, and booked slots are cards, not a wide table */
.mtools,.mtools>.row{flex-wrap:wrap;gap:8px 12px}
@media(max-width:560px){.mh .who{overflow-wrap:anywhere}.mh .due{display:block;margin-left:0;white-space:normal}.mtools #readAll{white-space:normal}
 table.bk,table.bk tbody,table.bk tr,table.bk td{display:block;width:100%}table.bk tr:first-child{display:none}table.bk tr{border-top:1px solid var(--line);padding:8px 0}
 table.bk td{border:0;padding:1px 2px}table.bk td:first-child{font-weight:650}table.bk td:empty{display:none}table.bk td:last-child button{margin-top:6px}.bkdays{overflow-x:auto;padding-bottom:4px}}

#seoPrint{display:none}
@media print{
 @page{size:A4;margin:16mm 14mm}
 html.printing body>*:not(#seoPrint){display:none!important}
 html.printing body{background:#fff;font-size:10.5pt;color:#111}
 html.printing #seoPrint{display:block!important}html.printing #seoPrint,html.printing #seoPrint *{visibility:visible!important}
 #seoPrint .sp-h{border-bottom:2px solid #4b3fd1;padding-bottom:8px;margin-bottom:12px}#seoPrint .sp-k{color:#4b3fd1;font-weight:700;font-size:10pt}#seoPrint h1{font:700 20pt/1.2 Inter,system-ui,sans-serif;margin:2px 0;color:#111;font-style:normal;letter-spacing:0}#seoPrint .sp-d{color:#555}
 #seoPrint .sp-sum{display:flex;gap:18px;align-items:center;margin:0 0 14px}#seoPrint .sp-sc{font:800 30pt/1 Inter,sans-serif}#seoPrint .sp-sc small{font-size:12pt;color:#666}#seoPrint .sp-sc.ok{color:#1c6b3a}#seoPrint .sp-sc.mid{color:#9a4b00}#seoPrint .sp-sc.bad{color:#a3221a}#seoPrint .sp-sum p{margin:2px 0}
 #seoPrint h2{font-size:14pt;margin:18px 0 8px;color:#111}#seoPrint h2.sp-br{break-before:page}
 #seoPrint h3{font-size:11.5pt;margin:0 0 4px;color:#111}#seoPrint .sp-n{color:#666;font-weight:400;font-size:10pt}
 #seoPrint .sp-f,#seoPrint .sp-p{break-inside:avoid;border:1px solid #ddd;border-radius:8px;padding:8px 10px;margin:0 0 10px}
 #seoPrint p{margin:3px 0}#seoPrint .sp-m{color:#555;font-size:9.5pt}
 #seoPrint .sp-f th:first-child{width:30%}#seoPrint .sp-f th:nth-child(2){width:32%}#seoPrint .sp-h{display:block;position:static}
 #seoPrint table{width:100%;border-collapse:collapse;margin-top:6px;font-size:9.5pt}#seoPrint th{text-align:left;background:#f3f3f8;padding:4px 6px;border-bottom:1px solid #ccc}#seoPrint td{padding:4px 6px;border-bottom:1px solid #eee;vertical-align:top}#seoPrint tr{break-inside:avoid}#seoPrint td.sp-c{text-align:center}
 #seoPrint .lv{font-size:8.5pt;font-weight:700;border-radius:99px;padding:0 6px;-webkit-print-color-adjust:exact;print-color-adjust:exact}
 #seoPrint .serp{border:1px solid #ddd;margin:6px 0;max-width:none}#seoPrint ul{margin:6px 0 0 18px;padding:0}#seoPrint li{margin:3px 0}
 #seoPrint .sp-foot{margin-top:16px;color:#666;font-size:9pt}
}
/* 0.26.0: news for Moba: a title may take two lines */
.ovn .t{white-space:normal!important;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;line-height:1.3}
/* 0.27.0: Search Console */
.gsct{width:100%;border-collapse:collapse;font-size:14px;margin-top:6px}
.gsct th{text-align:right;font-weight:600;color:var(--muted);font-size:12.5px;padding:6px 8px;border-bottom:1px solid var(--line)}
.gsct th:first-child,.gsct td:first-child{text-align:left;padding-left:0}
.gsct td{text-align:right;padding:7px 8px;border-bottom:1px solid var(--line);font-variant-numeric:tabular-nums}
.gsct td:first-child{word-break:break-word}
.gsct tr:last-child td{border-bottom:0}
.gscg{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:22px;margin-top:14px}
@media(max-width:900px){.gscg{grid-template-columns:minmax(0,1fr)}}
/* 0.25.0: redirects */
.rdl{list-style:none;margin:12px 0;padding:0}
.rdl li{display:flex;flex-wrap:wrap;align-items:center;gap:6px 12px;padding:10px 0;border-top:1px solid var(--line)}
.rdl li:first-child{border-top:0}
.rdl .rdp{flex:1;min-width:0;display:flex;flex-wrap:wrap;align-items:center;gap:6px;word-break:break-all}
.rdl .rdp code{background:var(--soft);border-radius:6px;padding:2px 7px;font-size:13.5px}
.rdl .ar{color:var(--muted)}
.rdl li .muted{flex-basis:100%;font-size:13px}
.rdl li.off .rdp{opacity:.6}
.rdb{margin-left:auto;margin-right:10px;padding:3px 10px!important;font-size:12.5px!important}
.rdto{margin-left:auto;margin-right:10px;font-size:12.5px;color:var(--ok)}
.mdl label.rdf{display:block;font-size:13.5px;color:var(--muted);margin:0 0 6px}
.mdl select{width:100%;box-sizing:border-box;margin-bottom:16px}
</style></head><body><div id="tour" hidden><div id="tourHole"></div><div id="tourBox" role="dialog" aria-live="polite"><div id="tourStep" class="muted"></div><p id="tourTxt"></p><div class="mdl-row"><button id="tourSkip" class="x"></button><button id="tourBack" class="ghost sm" hidden></button><button id="tourNext" class="sm"></button></div></div></div><div class="shell" id="shell"><aside class="sidenav" id="sidenav" aria-label="Meni">
<div class="sn-brand"><svg class="mark" viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="15.6" fill="#1a2a5e"/><path d="M16,16L16.00,5.80M16,16L25.70,12.85M16,16L22.00,24.25M16,16L10.00,24.25M16,16L6.30,12.85M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z" fill="none" stroke="#6fa0f0" stroke-width="1.4" stroke-linejoin="round"/><path class="mk-run" d="M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z" fill="none" stroke="#fff" stroke-width="1.6" stroke-linecap="round" stroke-dasharray="7 53" pathLength="60"/><circle class="mk-n" style="animation-delay:0.0s" cx="16.00" cy="5.80" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:0.5s" cx="25.70" cy="12.85" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:1.0s" cx="22.00" cy="24.25" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:1.5s" cx="10.00" cy="24.25" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:2.0s" cx="6.30" cy="12.85" r="2.7" fill="#9fc6ff"/><circle cx="16" cy="16" r="4.6" fill="#fff"/><circle cx="16" cy="16" r="2.9" fill="#1f6fe5"/></svg><h1 id="prod" data-product="Moba">moba</h1><span class="sn-ver" id="snVer"></span></div>
<div class="acct" id="acct"></div>
<nav class="nav" id="nav">
<button data-t="over" data-ic="home" class="on"><span class="nl">Pregled</span></button>
<div class="grp">Sajt</div>
<button data-t="home" data-ic="up"><span class="nl">Objava</span></button>
<button data-t="gradi" data-ic="build"><span class="nl">Napravi sajt</span></button>
<button data-t="stats" data-ic="chart"><span class="nl">Statistika</span></button>
<button data-t="seo" data-ic="search"><span class="nl">Google i pretraga</span></button>
<button data-t="domain" data-ic="globe"><span class="nl">Sopstveni domen</span></button>
<div class="grp">Posao</div>
<button data-t="msgs" data-ic="msg"><span class="nl">Poruke</span><span id="navMsgs" class="badge"></span></button>
<button data-t="msgs" data-f="orders" data-ic="bag"><span class="nl">Porudžbine</span><span id="navOrd" class="badge"></span></button>
<button data-t="book" data-ic="cal"><span class="nl">Rezervacije</span><span id="navBook" class="badge"></span></button>
<button data-t="forms" data-ic="form"><span class="nl">Forme</span></button>
<button data-t="data" data-ic="db"><span class="nl">Podaci (baza)</span><span id="navData" class="badge"></span></button>
<div class="grp">Moba</div>
<button data-t="pc" data-ic="pc"><span class="nl">Ovaj računar</span><span id="navPc" class="badge"></span></button>
<button data-t="phone" data-ic="phone"><span class="nl">Telefon</span></button>
<button data-t="mesh" data-ic="share"><span class="nl">Kopije kod komšija</span></button>
<button data-t="help" data-ic="help"><span class="nl">Pomoć</span></button>
</nav>
<div class="sn-foot"><span class="tb-dot" id="tbDot" aria-hidden="true"></span><span id="sub">…</span><button class="sn-col" id="snCol" type="button" title="Skupi listu" aria-label="Skupi listu">⇤</button></div>
</aside><div class="sn-back" id="snBack"></div>
<main>
<div class="topbar"><button class="burger" id="burger" type="button" aria-label="Meni">☰</button><div class="crumbs"><span id="crSite"></span><span class="crs" aria-hidden="true">/</span><b id="crumb">Pregled</b></div><span class="tb-r"><a id="support" hidden target="_blank" rel="noopener">Podrška</a><div id="lang" role="group" aria-label="Jezik / Language"><button data-l="sr">SR</button><button data-l="en">EN</button></div><button id="topPub" type="button" class="sm">Objavi</button></span></div>
<div id="updBox" class="warn" hidden style="margin:-6px 0 18px"></div>
<div id="brokenBox" class="warn" hidden style="margin:-6px 0 18px;background:#fde8e6;border-color:#f3b4ab;color:#7d1d14"></div>


<section id="t-over"><div id="ovBox"></div></section>
<section id="t-gradi" hidden>
<div class="card" id="gbStart" hidden><h2>Napravi sajt bez pisanja koda</h2>
<div class="muted" style="font-size:14px;margin:-6px 0 14px">Izaberi čime se baviš. Moba napravi celu stranicu sa primerom teksta i cena; ti zatim menjaš tekst, fotografije i delove. Cene i ponudu menjaš u Podacima, a sajt se sam osveži. Svaka stranica ima i ćirilicu.</div>
<div class="gbkinds" id="gbKinds"></div>
<div class="muted" style="font-size:13px;margin-top:12px">Gotov sajt izvezeš u folder i objaviš ga kao i svaki drugi (Objava → folder sa sajtom). Ako već imaš sajt u folderu, on ostaje gde jeste. Treba ti pomoć? <a id="gbHelp" target="_blank" rel="noopener">Obrati se podršci</a>.</div></div>
<div id="gbWork" hidden>
<div class="gbtop"><div class="seg" id="gbDev"><button type="button" class="on" data-v="pc">Računar</button><button type="button" data-v="tel">Telefon</button></div><div class="seg" id="gbScr"><button type="button" class="on" data-v="">LAT</button><button type="button" data-v="cir/">ЋИР</button><button type="button" data-v="en/" id="gbScrEn" hidden>EN</button></div><span class="muted" id="gbSaved"></span><span style="flex:1"></span><button class="gbdelbtn" id="gbDel" type="button">Obriši ovaj sajt</button><button class="ghost" id="gbView" type="button">Pregled sajta</button><button id="gbExp" type="button">Izvezi u folder</button></div>
<div class="msg" id="gbMsg"></div>
<div class="gbw">
<div class="gbl">
<details class="card gbacc" name="gbacc" id="gbAccLook"><summary><h2>Izgled</h2></summary>
<div class="row" style="gap:8px"><select id="gbKind" aria-label="Delatnost"></select><button class="ghost sm" id="gbRestart" type="button">Resetuj stil</button></div>
<div class="gbddrow"><span>Stil</span><div class="gbdd" id="gbStyles"></div></div>
<label class="row" style="gap:8px;margin-top:10px">Slova <select id="gbFont" style="flex:1"></select></label>
<div class="gbddrow"><span>Paleta</span><div class="gbdd" id="gbPal"></div></div>
<div class="row" style="gap:10px;margin-top:10px;flex-wrap:wrap"><label class="row" style="gap:6px">Glavna <input type="color" id="gbAcc" class="gbcol"></label><label class="row" style="gap:6px">Druga <input type="color" id="gbAcc2" class="gbcol"></label><button class="ghost sm" id="gbAcc2Sug" type="button" title="Predloži drugu boju uz glavnu">Predloži</button><button class="ghost sm" id="gbAccReset" type="button">Resetuj na podrazumevane boje</button></div>
<div class="muted" style="font-size:12.5px;margin-top:4px">Pravilo 60-30-10: najveći deo stranice je svetla podloga, druga boja boji trake, podnožje i detalje, a glavna je samo na dugmadima, da se ona vide.</div>
<label class="row" style="gap:8px;margin-top:12px"><input type="checkbox" id="gbEn"> Engleska verzija sajta (/en/)</label><div class="muted" style="font-size:12.5px;margin-top:2px">Pored svakog teksta se pojavi polje za engleski; prazno polje ostaje na srpskom.</div>
<div class="row" style="gap:10px;margin-top:10px"><span class="muted" id="gbLogoTxt">Bez logoa</span><button class="ghost sm" id="gbLogo" type="button">Logo…</button></div>
</details>
<details class="card gbacc" name="gbacc" id="gbAccParts" open><summary><h2>Delovi stranice</h2></summary><div class="muted" style="font-size:13px;margin:0 0 8px">Klik na deo otvara njegov tekst. Strelice menjaju redosled, prekidač ga sakriva.</div><div id="gbList"></div>
<div class="gbaddrow"><b style="font-size:13px">+ Novi deo</b><select id="gbAddSel" aria-label="Novi deo"></select><button class="sm" id="gbAdd" type="button">Dodaj deo</button></div></details>
<details class="card gbacc" name="gbacc" id="gbBizCard"><summary><h2>Kontakt, radno vreme i mapa</h2></summary><div class="muted" style="font-size:13px;margin:0 0 8px">Isti podaci idu i Google-u (Google i pretraga). Radno vreme biraš dugmetom „Izaberi dane i sate…“, a mesto na mapi „Pronađi adresu na mapi“: čuva se odmah.</div><div id="gbBizBox"></div>
<div style="display:grid;gap:8px;margin-top:12px"><label class="row" style="gap:6px"><input type="checkbox" id="gbViber"> Telefon ima Viber</label><input type="text" id="gbIg" placeholder="Instagram (korisničko ime)" autocomplete="off"><input type="text" id="gbFb" placeholder="Facebook (adresa stranice)" autocomplete="off"><input type="text" id="gbNote" placeholder="Napomena uz radno vreme (npr. praznicima ne radimo)" autocomplete="off"><input type="text" id="gbNoteEn" placeholder="Napomena uz radno vreme, engleski" autocomplete="off" hidden></div></details>
</div>
<div class="gbr"><div class="card gbpv"><div class="gbframe" id="gbFrameBox"><iframe id="gbFrame" title="Pregled sajta"></iframe></div></div></div>
</div></div>
</section>
<section id="t-home" hidden>
<div class="warn" id="rsPend" hidden></div>
<div class="card reg" id="regBox" hidden></div>
<div class="gbhint" id="gbHint" hidden><b>Nemaš sajt?</b> <span>Napravi ga sam uz našu pomoć, ili se obrati podršci.</span> <button class="sm" type="button" id="gbHintGo">Napravi sajt</button> <a id="gbHintHelp" target="_blank" rel="noopener">Obrati se podršci</a></div>
<div class="card"><h2>Tvoj sajt</h2>
<div class="url" id="url">—</div>
<div class="muted" id="ownInfo" style="margin-top:6px"></div>
<div id="accInfo" hidden style="margin-top:10px;font-size:14px"></div>
<div class="fld"><div class="lbl">Ime sajta (adresa na kapiji)</div>
<div class="row" id="nameRow"><input type="text" id="name" placeholder="npr. latica" maxlength="32" autocomplete="off"><button id="claim" class="ghost">Zauzmi</button></div>
<div class="msg muted" id="nameMsg">Izaberi čitljivo ime umesto ID-ja. Ko prvi zauzme, njegovo je.</div></div>
<div class="fld"><div class="lbl">Folder sa sajtom</div>
<div class="row"><input type="text" id="dir" placeholder="Putanja do foldera sa sajtom, npr. C:\Sajtovi\latica"><button id="pick" class="ghost">Izaberi…</button><button id="pub">Objavi</button></div></div>
<div class="msg" id="pubMsg"></div>
<div class="tools"><button id="chk" class="ghost sm">Proveri sajt</button><button id="prev" class="ghost sm">Pregledaj pre objave</button><button id="plink" class="ghost sm">Link za pregled</button><button id="sched" class="ghost sm">Zakaži objavu</button><span class="muted">Linkovi, slike i ključevi u fajlovima se proveravaju na ovom računaru; ništa se ne šalje.</span></div>
<div class="autorow"><label for="autoSel">Automatski objavi</label><select id="autoSel"><option value="0">isključeno</option><option value="5">5 sekundi posle izmene</option><option value="15">15 sekundi posle izmene</option><option value="60">1 minut posle izmene</option></select><span id="autoInfo" class="muted"></span></div>
<label class="row" style="margin-top:8px;font-size:14px"><input type="checkbox" id="optImg"> Smanji velike slike pri objavi (do 2000 px i manje kopije za telefone; originali u folderu ostaju, a iz fotografija se brišu i GPS podaci)</label>
<div id="plInfo" class="autorow" hidden></div>
<div id="schInfo" class="autorow" hidden></div>
<div id="chkOut"></div>
<div id="activeInfo" class="warn" hidden></div>
<div id="unpubRow" hidden style="margin-top:12px;font-size:14px"><button id="unpub" class="danger">Ukloni sajt sa mreže</button> <button id="expBtn" class="ghost sm">Zakaži uklanjanje</button> <span class="muted">Briše kopije na kapiji i kod komšija. Fajlovi na tvom računaru ostaju.</span></div>
<div id="expInfo" class="autorow" hidden></div></div>

<div class="card"><h2>Pristup sajtu</h2>
<label class="row"><input type="checkbox" id="prOn"> Privatan sajt: posetioci upisuju lozinku</label>
<div id="prBox" hidden style="margin-top:10px"><div class="row" style="gap:10px"><input type="password" id="prPw" autocomplete="new-password" placeholder="Nova lozinka (bar 6 znakova)" style="flex:1"><button id="prSave">Sačuvaj i objavi</button></div></div>
<div id="alBox" hidden style="margin-top:12px"><div class="autorow"><span>Link za ulaz bez lozinke, važi</span><select id="alDays"><option value="1">1 dan</option><option value="7" selected>7 dana</option><option value="30">30 dana</option><option value="90">90 dana</option></select><button id="alMake" class="ghost sm">Napravi link</button><button id="alRevoke" class="danger sm">Poništi sve linkove</button></div><div id="alInfo" class="autorow" hidden></div></div>
<div class="muted" style="font-size:14px;margin-top:8px">Kapija pita za lozinku i pamti posetioca 30 dana. Lozinka ostaje samo kod tebe (na kapiju ide samo njen otisak), a privatan sajt se ne kopira kod komšija. Nova lozinka odjavljuje sve.</div>
<div class="msg" id="prMsg"></div></div>

<div class="card" id="histCard" hidden><h2>Istorija objava</h2>
<div class="muted" style="font-size:14px;margin:-6px 0 12px">Poslednjih 20 objava čuva se na ovom računaru. Staru verziju možeš da pogledaš ili da je ponovo objaviš.</div>
<div class="hcmp" id="histCmp"><span>Uporedi</span><select id="hA" aria-label="Starija objava"></select><span aria-hidden="true">↔</span><select id="hB" aria-label="Novija objava"></select><button class="ghost sm" id="hGo" type="button">Prikaži razlike</button></div>
<div id="hOut"></div>
<div id="histList"></div></div>
<div class="card" id="gwCard"><h2>Kapija</h2><div id="gw"></div><div class="muted" id="gwErr"></div>
<div id="lanBox" hidden style="margin-top:12px"><label class="row"><input type="checkbox" id="lanOn"> Dostupno u kućnoj mreži (telefon i drugi računari na istom WiFi-ju)</label>
<div class="row" id="lanIpRow" hidden style="margin-top:6px"><span class="muted" style="font-size:13px;white-space:nowrap">Adresa računara:</span><select id="lanIp" style="max-width:220px"></select></div>
<div class="muted" id="lanInfo" style="font-size:13px;margin-top:4px"></div></div>
<details id="gwAdv" style="margin-top:12px"><summary class="muted" id="gwAdvSum">Napredno: druga kapija</summary>
<div class="row" style="margin-top:10px"><input type="text" id="gwIn" placeholder="https://domen.rs ili http://192.168.1.10:8080"><button id="gwSave" class="ghost">Poveži</button></div>
<div class="row" style="margin-top:8px"><button id="gwReset" class="x" hidden>Vrati podrazumevanu kapiju</button></div>
<div class="muted hint" id="gwAdvHint" hidden>Ovo menjaj samo ako znaš šta radiš. Ime sajta važi na kapiji na kojoj je zauzeto.</div></details>
<div class="msg" id="gwMsg"></div></div>

</section>
<section id="t-seo" hidden>
<div class="card" id="seoCard"><h2>Google i pretraga (SEO)</h2><div id="seoBox" class="muted">…</div></div><div class="card" id="redirCard"><h2 id="redirH"></h2><div id="redirBox"></div></div>
</section>
<section id="t-phone" hidden>
<div class="card" id="phoneCard"><h2>Telefon</h2><div id="phoneBox" class="muted">…</div></div>
</section>
<section id="t-mesh" hidden>
<div class="card" id="nbCard"><h2>Komšije</h2>
<label class="row"><input type="checkbox" id="rep"> Čuvaj kopije tuđih sajtova</label>
<div class="row" style="margin-top:10px"><span class="muted">Prostor (MB)</span><input type="number" id="mb" min="10" style="max-width:120px"><button id="save">Sačuvaj</button></div>
<div style="margin-top:14px;border-top:1px solid var(--line);padding-top:12px"><div class="muted" style="font-size:14px;margin-bottom:6px">Grad za mapu mreže (nije obavezno)</div>
<div class="row"><select id="city"><option value="">— ne prikazuj na mapi —</option></select><button id="cityGeo" class="ghost">Po lokaciji</button></div>
<div class="hint" id="cityMsg">Na mapi se vidi samo grad, bez imena i adrese.</div></div>
<div style="margin-top:12px"><span class="stat" id="repCount">0</span> <span class="muted">sajtova čuvaš za druge</span><ul id="repList"></ul></div></div>
<div class="card"><h2>Kopije kod komšija</h2><div class="muted" style="font-size:14px;margin:-6px 0 10px" id="stCopySum"></div><div id="stCopies"></div>
<div class="autorow" style="margin-top:12px"><span>Najmanje kopija na mreži</span><select id="cpGoal"><option value="0">bez cilja</option><option value="2">2</option><option value="3">3</option><option value="4">4</option><option value="5">5</option></select></div>
<div class="muted" style="font-size:13px;margin-top:6px" id="cpGoalInfo">Dok sajt ima manje kopija od cilja, kapija ga nudi komšijama prvog, a komšija bez slobodnog mesta mu ustupa mesto kopije sajta koji ima više kopija nego što mu treba.</div><div id="cpMsg" class="msg"></div></div>
</section>
<section id="t-domain" hidden>
<div class="card"><h2>Sopstveni domen</h2>
<div class="muted" style="font-size:14px;margin:-6px 0 10px">Sajt na tvom domenu (npr. www.mojafirma.rs), sa sertifikatom za https koji se pravi sam. Domen se kupuje kod registra; ovde ga samo povezuješ.</div>
<div id="dmForm"><div class="row" style="gap:10px"><input type="text" id="dmIn" placeholder="www.mojafirma.rs" autocomplete="off" spellcheck="false" style="flex:1"><button id="dmGo">Poveži</button><button id="dmBuy" class="ghost">Kupi domen</button></div><div class="muted" id="dmHint" style="font-size:13px;margin-top:6px" hidden></div></div>
<label class="row" style="margin-top:8px"><input type="checkbox" id="dmRedir"> Adresu na kapiji preusmeri na moj domen (posetioci i Google vide samo domen)</label>
<div id="dmState"></div>
<div class="msg" id="dmMsg"></div></div>
<div class="card" id="gscOwn"></div>

</section>
<section id="t-stats" hidden>
<div class="card" id="stHealthCard"><h2>Stanje sajta</h2>
<div class="tiles" id="stHealth" style="grid-template-columns:repeat(3,1fr)"></div><div class="onstrip" id="stOnStrip" aria-hidden="true"></div>
<div class="muted" style="font-size:14px" id="stHealthNote">Moba na mreži: koliko je vremena tvoja Moba bila povezana sa kapijom u poslednjih 30 dana. Kad nije, sajt i dalje prikazuju komšije koje čuvaju kopiju ili kapija iz svoje kopije. Trake su dani: tamnoplava je ceo dan na mreži, svetla deo dana.</div></div>
<div class="card"><div style="display:flex;gap:10px;align-items:center"><h2 style="margin:0">Posete u poslednjih 30 dana</h2><button id="stReload" class="ghost sm" style="margin-left:auto">Osveži</button></div>
<div class="muted" style="font-size:14px;margin-top:6px">Broje se prikazane stranice, bez robota pretraživača. Kapija ne pamti adrese, kolačiće ni bilo šta o posetiocu; od stranice sa koje je neko došao pamti se samo domen.</div>
<div class="msg" id="stMsg"></div>
<div class="tiles" id="stTiles"></div><div class="chart" id="stChart"></div></div>
<div class="grid2" style="margin-bottom:18px"><div class="card"><h2>Najčitanije stranice</h2><ul class="kv" id="stPages"></ul></div><div class="card"><h2>Odakle dolaze</h2><ul class="kv" id="stRefs"></ul></div></div>
<div class="card"><h2>Stranice koje ne postoje</h2><div class="muted" style="font-size:14px;margin:-6px 0 10px">Posetioci su tražili ove adrese i dobili grešku 404. Najčešće je to pokvaren link na tvom ili na tuđem sajtu.</div><ul class="kv" id="stMiss"></ul></div>
<div class="card" id="gscCard" hidden></div>
</section>

<section id="t-data" hidden>
<div class="card"><h2>Podaci (baza) <span id="dataBadge" class="badge"></span></h2>
<div class="tabs" id="colls"></div>
<div id="newMenu" class="sub" hidden>
 <div style="font-weight:600;margin-bottom:8px">Nova kolekcija</div>
 <div class="row" style="flex-wrap:wrap"><button id="nmTpl" class="ghost">Iz šablona</button><button id="nmImp" class="ghost">Uvoz iz fajla (Excel, CSV, JSON)</button><button id="nmMan" class="x">Ručno (napredno)</button><button id="nmClose" class="x" style="margin-left:auto">Zatvori</button></div>
 <div id="tplList" hidden style="margin-top:12px"></div>
</div>
<div id="impBox" class="sub" hidden>
 <div style="font-weight:600;margin-bottom:8px" id="impTitle">Uvoz</div>
 <input type="file" id="impFile" accept=".csv,.txt,.xlsx,.json">
 <div class="muted" style="font-size:13px;margin-top:4px">Excel (.xlsx, prvi list), CSV (Excel „Sačuvaj kao CSV“, Supabase, WooCommerce) ili JSON. Prvi red su nazivi kolona.</div>
 <div id="impNew" hidden class="grid" style="gap:10px;margin-top:10px"><input type="text" id="impName" placeholder="Ime kolekcije"><select id="impMode"><option value="public">Javno: uređuješ ti, svi vide</option><option value="private">Privatno: posetioci dodaju, vidiš samo ti</option><option value="moderated">Uz odobrenje</option></select></div>
 <div id="impPrev" style="margin-top:10px"></div>
 <label class="row" id="impReplRow" hidden style="margin-top:8px"><input type="checkbox" id="impRepl"> Obriši postojeće stavke pre uvoza</label>
 <div class="row" style="margin-top:10px"><button id="impGo" hidden>Uvezi</button><button id="impCancel" class="ghost">Odustani</button></div>
 <div class="msg" id="impMsg"></div>
</div>
<div id="snipBox" class="sub" hidden>
 <div class="row" style="justify-content:space-between"><b id="snipTitle">HTML za sajt</b><span class="row"><button id="snipCopy" class="ghost">Kopiraj</button><button id="snipClose" class="x">Zatvori</button></span></div>
 <div class="muted" style="font-size:13px;margin:4px 0 8px">Nalepi ovaj blok na stranu gde želiš podatke, pa ga oblikuj po želji. Moba ga posle sama prepozna. Slika je putanja do fajla u folderu sajta (npr. slike/torta.jpg); biraš je ili dodaješ dugmetom „Izaberi sliku…“ kod unosa stavke.</div>
 <label class="row" id="snipCurRow" style="gap:8px;margin:0 0 8px" hidden><span class="muted" style="font-size:13px">Valuta za cenu</span><select id="snipCur" style="width:auto"><option value="rsd">dinar (1.200 din)</option><option value="eur">evro (1.200 €)</option><option value="usd">dolar (1.200 $)</option><option value="bam">konvertibilna marka (1.200 KM)</option><option value="none">bez valute</option></select></label>
 <pre class="log" id="snipCode" style="background:#fff;padding:10px;border-radius:8px;border:1px solid var(--line);max-height:320px"></pre>
</div>
<div id="newColl" class="sub" hidden>
 <div class="grid" style="gap:10px"><input type="text" id="cName" placeholder="Ime, npr. proizvodi" maxlength="40">
 <select id="cMode"><option value="public">Javno: uređuješ ti, svi vide</option><option value="private">Privatno: posetioci dodaju, vidiš samo ti</option><option value="moderated">Uz odobrenje: posetioci dodaju, objavljuje se kad odobriš</option></select>
 <input type="text" id="cFields" placeholder="Polja, odvojena zarezom: naziv, cena, opis, slika" style="grid-column:1/-1"></div>
 <div class="row" style="margin-top:10px"><button id="cSave">Sačuvaj kolekciju</button><button id="cCancel" class="ghost">Odustani</button></div>
 <div class="msg" id="cMsg"></div></div>
<div id="collView" hidden>
 <div class="muted" id="cvInfo" style="font-size:14px"></div>
 <div class="row" style="margin:10px 0;flex-wrap:wrap"><button id="cvEdit" class="ghost">Polja…</button><button id="cvImp" class="ghost">Uvoz</button><button id="cvSnip" class="ghost">HTML za sajt</button><a id="cvCsv" class="muted" style="font-size:14px">Izvoz CSV</a><button id="cvDel" class="x" style="margin-left:auto">Obriši kolekciju</button></div>
 <div id="editor" class="sub"><div id="edFields" class="grid" style="gap:10px;align-items:start"></div>
  <div class="row" style="margin-top:10px"><button id="edSave">Dodaj stavku</button><button id="edCancel" class="ghost" hidden>Odustani od izmene</button></div><div class="msg" id="edMsg"></div></div>
 <div style="overflow-x:auto"><table class="tbl" id="recs"></table></div>
</div>
<details style="margin-top:12px"><summary class="muted">Kako da koristim podatke na sajtu?</summary>
<pre class="log" id="helpData" style="background:#faf7f2;padding:10px;border-radius:8px">&lt;!-- prikaz javne kolekcije --&gt;
&lt;div id="proizvodi"&gt;&lt;/div&gt;
&lt;script&gt;
fetch('_data/proizvodi').then(r =&gt; r.json()).then(items =&gt; {
  const box = document.getElementById('proizvodi');
  items.forEach(p =&gt; {
    const d = document.createElement('div');
    d.textContent = p.naziv + ' — ' + p.cena + ' din';
    box.appendChild(d);
  });
});
&lt;/script&gt;

&lt;!-- posetilac dodaje u privatnu kolekciju (npr. porudžbine) --&gt;
&lt;form action="_data/porudzbine" method="post"&gt;
  &lt;input name="ime"&gt; &lt;input name="telefon"&gt; &lt;input name="buket"&gt;
  &lt;input name="_gotcha" style="display:none" tabindex="-1" autocomplete="off"&gt;
  &lt;input type="hidden" name="_next" value="/hvala.html"&gt;
  &lt;button&gt;Poruči&lt;/button&gt;
&lt;/form&gt;</pre>
<div class="muted" style="font-size:13px">Javni podaci se objavljuju zajedno sa sajtom i rade i kad si offline, jer ih tada služe komšije. Svaka izmena se objavi sama za par sekundi. Privatne kolekcije se nikad ne objavljuju. Posetioci šalju stavke šifrovano, kao poruke sa forme, a JavaScript može da šalje i JSON (<code>fetch('_data/porudzbine', {method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({...})})</code>).</div></details></div>

</section>
<section id="t-msgs" hidden>
<div class="card"><h2>Poruke sa sajta <span id="unread" class="badge"></span></h2>
<div id="msgBook"></div><div class="mchips" id="msgChips" role="tablist" aria-label="Vrste poruka"></div>
<div class="row mtools" style="justify-content:space-between"><span class="muted" id="msgHint"></span><span class="row"><button id="spamSw" class="ghost sm" hidden></button><a href="/api/messages.csv" class="muted" style="font-size:14px">Izvoz u Excel (CSV)</a><button id="readAll" class="ghost">Označi sve kao pročitano</button></span></div>
<div id="msgs"></div>
</div>

</section>
<section id="t-forms" hidden>
<div class="card" id="feBox"></div>

<div class="card"><h2>Predlozi sa sajta</h2>
<div class="row" style="justify-content:space-between"><span class="muted" id="scanHint" style="font-size:14px"></span><button id="scanBtn" class="ghost">Pregledaj sajt ponovo</button></div>
<div id="scanForms"></div><div id="scanColls"></div><div id="scanWarn"></div></div>

<div class="card"><h2>Forma napisana ručno</h2>
<div class="muted" style="font-size:14px;margin:-6px 0 10px">Ako formu pišeš sam u HTML-u (ili je već imaš na sajtu), dovoljno je da šalje na <code>_forms/ime-forme</code>.</div>
<details><summary class="muted">Kako da dodam formu na sajt?</summary>
<pre class="log" id="helpForm" style="background:#faf7f2;padding:10px;border-radius:8px">&lt;form action="_forms/kontakt" method="post"&gt;
  &lt;input name="ime" required&gt;
  &lt;input name="email" type="email"&gt;
  &lt;textarea name="poruka"&gt;&lt;/textarea&gt;
  &lt;input name="_gotcha" style="display:none" tabindex="-1" autocomplete="off"&gt;
  &lt;input type="hidden" name="_next" value="/hvala.html"&gt;
  &lt;button&gt;Pošalji&lt;/button&gt;
&lt;/form&gt;
&lt;script src="_forma.js" defer&gt;&lt;/script&gt;</pre>
<div class="muted" style="font-size:13px">„kontakt“ je ime forme (može ih biti više). <code>_gotcha</code> hvata botove, <code>_next</code> je opciona strana posle slanja. Sa redom <code>_forma.js</code> poruka se šifruje već u pregledaču posetioca, pa je ni kapija ne vidi; bez njega kapija poruku vidi samo dok je prima, odmah je šifruje tvojim ključem i čuva šifrovanu dok ti ne budeš online. Forma sa fajlovima i stari pregledači šalju na drugi način, a poruka stiže isto.</div>
<div class="muted" style="font-size:13px;margin-top:6px">Formu koju šalješ iz svog JavaScript-a šifruješ ovako: <code>await mobaForma.posalji('kontakt', {ime: 'Ana', poruka: '…'})</code> (posle učitavanja <code>_forma.js</code>).</div></details></div>

<div class="card" id="bizBox"></div>

</section>
<section id="t-book" hidden>
<div class="card"><h2>Rezervacije termina</h2>
<div class="muted" style="font-size:14px;margin:-6px 0 10px">Posetioci biraju slobodan termin na sajtu. Kapija ne dozvoljava da dvoje dobiju isti termin, i kad je tvoj računar ugašen. Ime i kontakt stižu šifrovani, samo tebi.</div>
<div id="bkBox"></div></div>

</section>
<section id="t-pc" hidden>
<div class="card" id="nalogBox"></div>
<div class="card" id="authBox"></div>
<div class="card" id="updCard"></div>
<div class="card" id="pcProg" hidden></div>
<div class="card"><h2>Mejl nalog i obaveštenja</h2>
<div class="muted" style="font-size:14px;margin:-6px 0 10px">Tvoj mejl nalog za obaveštenja o novim porukama, potvrde i podsetnike za termine i mejlove kupcima o porudžbinama.</div>
<div class="mwiz"><div style="font-weight:600;margin-bottom:6px">Brzo podešavanje</div><div class="row" style="gap:8px;flex-wrap:wrap"><input type="email" id="mWiz" placeholder="Tvoj mejl, npr. ime@gmail.com" autocomplete="email" style="flex:1;min-width:220px"><button id="mWizGo" class="ghost" type="button">Podesi</button></div>
<div class="muted" style="font-size:13px;margin-top:4px">Moba prepozna tvog provajdera, popuni server i port i kaže koja lozinka treba. Zatim upiši lozinku i pošalji probni mejl.</div><div class="msg" id="mWizOut"></div></div>
<label class="row"><input type="checkbox" id="mOn"> Pošalji mi mejl kad stigne nova poruka</label>
<div class="grid" style="margin-top:10px;gap:10px">
<input type="text" id="mHost" placeholder="SMTP server, npr. smtp.gmail.com" autocomplete="off"><input type="number" id="mPort" placeholder="Port (587)">
<input type="text" id="mUser" placeholder="Korisnik (tvoj mejl)" autocomplete="off" data-lpignore="true"><input type="password" id="mPass" placeholder="Lozinka aplikacije" autocomplete="new-password">
<input type="text" id="mTo" placeholder="Šalji na adresu" style="grid-column:1/-1" autocomplete="off"></div>
<div class="row" style="margin-top:10px"><button id="mSave">Sačuvaj</button><button id="mTest" class="ghost">Pošalji probni mejl</button></div>
<div class="msg" id="mMsg"></div>
<div class="muted" style="font-size:13px;margin-top:6px">Lozinka se čuva samo na ovom računaru.</div></div>

<div class="card" id="bkCard"><h2>Rezervna kopija</h2>
<div id="bkInfo" style="font-size:14px"></div>
<div class="grid" style="gap:10px;margin-top:10px"><input type="password" id="bkPass" placeholder="Lozinka za kopiju (bar 8 znakova)" autocomplete="new-password"><input type="password" id="bkPass2" placeholder="Ponovi lozinku" autocomplete="new-password"></div>
<div class="row" style="margin-top:10px"><button id="bkMake">Preuzmi rezervnu kopiju</button></div>
<div class="msg" id="bkMsg"></div>
<div class="muted hint">Kopija sadrži ključ tvog sajta (vlasništvo nad imenom), podatke, poruke, podešavanja i poslednju objavljenu verziju. Bez ključa niko, pa ni ti, ne može ponovo da objavi sajt pod ovim imenom. Čuvaj kopiju i lozinku van ovog računara, jer se zaboravljena lozinka ne može vratiti.</div>
</div>

<div class="card" id="rsCard"><h2>Vrati sajt sa drugog računara</h2>
<div class="muted" style="font-size:14px;margin:-6px 0 12px">Prelaziš na novi računar ili je stari propao? Sajt, ime, poruke i podešavanja vraćaš fajlom rezervne kopije ili ključem za oporavak, ako ga imaš odštampanog. Nalog na mobaweb.net se vraća sa sajtom, bez nove prijave.</div>
<div class="rsgrid"><div class="sub"><b>Imaš fajl rezervne kopije (.moba)</b>
<input type="file" id="rsFile" accept=".moba" style="margin-top:10px;display:block">
<input type="password" id="rsPass" placeholder="Lozinka kopije" style="margin-top:10px" autocomplete="off">
<div class="row" style="margin-top:10px"><button id="rsGo">Vrati iz fajla</button></div>
<div class="msg" id="rsMsg"></div>
<div class="muted hint">Trenutni podaci na ovom računaru se ne brišu: ostaju sačuvani u folderu „node-pre-restore-…“. Moba se posle vraćanja sama ponovo pokreće.</div></div>
<div class="sub"><b id="rkTitle">Nemaš fajl? Vrati sa kapije ključem za oporavak</b>
<input id="rkKey" placeholder="XXXX-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX" autocomplete="off" spellcheck="false" style="margin-top:10px;font-family:ui-monospace,Menlo,monospace;letter-spacing:.04em">
<input id="rkKey2" hidden placeholder="D2-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX-XXXX" autocomplete="off" spellcheck="false" style="margin-top:8px;font-family:ui-monospace,Menlo,monospace;letter-spacing:.04em">
<div class="row" style="margin-top:10px"><button id="rkGo">Vrati sa kapije</button></div>
<div class="msg" id="rkMsg"></div>
<div class="muted hint" id="rkHint">Upiši ključ sa odštampanog lista (crtice i mala slova nisu bitni). Moba preuzima šifrovanu kopiju sa kapije, otvara je ključem i ponovo se pokreće; objavljeni sajt stiže sa kapije posle toga.</div>
<div class="muted hint">Ključ u tri dela (D1, D2, D3): upiši bilo koja dva. Deo 3 je na mobaweb.net/nalog, posle prijave na nalog.</div></div></div></div>

<div class="card" id="recCard"><h2 id="recTitle">Ključ za oporavak</h2><div id="recBox"></div><div id="recSheet" hidden></div></div>

<div class="card"><h2>Dnevnik</h2><div class="log" id="log"></div></div>
</section>
<section id="t-help" hidden>
<div id="helpBox"></div>
</section>
</main></div>
<script>
function modal(text,o){o=o||{};return new Promise(res=>{const d=document.createElement('dialog');d.className='mdl';
 const p=document.createElement('p');p.textContent=text;d.appendChild(p);
 let inp=null;if(o.input!==undefined){inp=document.createElement('input');inp.type='text';inp.value=o.input;d.appendChild(inp)}
 const r=document.createElement('div');r.className='mdl-row';
 const done=v=>{d.close();d.remove();res(v)};
 if(o.cancel!==false){const c=document.createElement('button');c.className='ghost';c.textContent='Odustani';c.onclick=()=>done(inp?null:false);r.appendChild(c)}
 const ok=document.createElement('button');ok.textContent=o.ok||'U redu';ok.onclick=()=>done(inp?inp.value:true);r.appendChild(ok);
 d.appendChild(r);d.addEventListener('cancel',e=>{e.preventDefault();done(inp?null:false)});
 if(inp)inp.onkeydown=e=>{if(e.key==='Enter')ok.click()};
 document.body.appendChild(d);d.showModal();(inp||ok).focus();if(inp)inp.select()})}
const mAsk=(t,ok)=>modal(t,{ok:ok||'Potvrdi'}),mTell=t=>modal(t,{cancel:false}),mText=(t,v)=>modal(t,{input:v,ok:'Sačuvaj'});
const $=id=>document.getElementById(id);

function fmtB(b){const u=['B','KB','MB','GB'];let i=0;while(b>=1024&&i<3){b/=1024;i++}return (i?b.toFixed(b<10?1:0):b)+' '+u[i]}
function fmtD(d,long){const x=new Date(d+'T12:00:00');return x.toLocaleDateString(LANG==='en'?'en-GB':'sr-Latn-RS',long?{weekday:'short',day:'numeric',month:'numeric'}:{day:'numeric',month:'numeric'})}
function kvList(el,items,empty){el.textContent='';if(!items||!items.length){const li=document.createElement('li');li.className='muted';li.textContent=empty;el.appendChild(li);return}
 const mx=items[0].n||1;items.forEach(i=>{const li=document.createElement('li');const r=document.createElement('div');r.className='r';const k=document.createElement('span');k.className='k';k.textContent=i.k==='…'?T('(ostalo)','(other)'):(i.t||(i.k==='/'?T('Početna strana','Home page'):i.k));k.title=i.k;if(i.t||i.k==='/'){k.classList.add('tt');const pth=document.createElement('span');pth.className='pth';pth.textContent=' '+i.k;k.appendChild(pth)}
 const v=document.createElement('span');v.className='v';v.textContent=i.n;r.append(k,v);const b=document.createElement('div');b.className='b';b.style.width=Math.max(2,i.n/mx*100)+'%';li.append(r,b);el.appendChild(li)})}
let chartDays=null;addEventListener('resize',()=>{clearTimeout(drawChart.t);drawChart.t=setTimeout(()=>{if(chartDays&&$('stChart').offsetParent)drawChart(chartDays)},150)});
function drawChart(days){chartDays=days;const el=$('stChart');el.textContent='';const W=Math.max(320,Math.round(el.clientWidth||600)),H=Math.min(220,Math.max(140,Math.round(W*.16))),P=22,n=days.length,bw=W/n,mx=Math.max(1,...days.map(d=>d.views));
 const ns='http://www.w3.org/2000/svg',svg=document.createElementNS(ns,'svg');svg.setAttribute('viewBox','0 0 '+W+' '+(H+P));svg.setAttribute('role','img');
 const tot=days.reduce((a,d)=>a+d.views,0);svg.setAttribute('aria-label',T('Posete po danima, ukupno ','Visits per day, total ')+tot);
 const mk=(t,a)=>{const e=document.createElementNS(ns,t);for(const k in a)e.setAttribute(k,a[k]);return e};
 svg.appendChild(mk('line',{x1:0,x2:W,y1:H+.5,y2:H+.5,class:'gl'}));
 const tm=mk('text',{x:2,y:11});tm.textContent=mx;svg.appendChild(tm);svg.appendChild(mk('line',{x1:0,x2:W,y1:.5,y2:.5,class:'gl','stroke-dasharray':'3 4'}));
 const read=document.createElement('div');read.className='read';
 days.forEach((d,i)=>{const h=d.views?Math.max(3,d.views/mx*(H-16)):2,x=i*bw+bw*.18,w=bw*.64,y=H-h;
  const hit=mk('rect',{x:i*bw,y:0,width:bw,height:H,class:'hit'});const bar=mk('rect',{x,y,width:w,height:h,rx:Math.min(3,w/2),class:d.views?'bar':'bar z'});
  const say=()=>{read.textContent=fmtD(d.day,true)+': '+d.views+T(' poseta',' visits')+(d.nf?' · 404: '+d.nf:'')+' · '+fmtB(d.bytes)};
  hit.addEventListener('mouseenter',()=>{bar.classList.add('hl');say()});hit.addEventListener('mouseleave',()=>{bar.classList.remove('hl');read.textContent=''});
  svg.append(hit,bar);if(i%7===(n-1)%7){const last=i===n-1,t=mk('text',{x:last?W-1:i*bw+bw/2,y:H+15,'text-anchor':last?'end':'middle'});t.textContent=fmtD(d.day);svg.appendChild(t)}});
 el.append(svg,read)}
var COPY={ok:['Kopija je ispravna','Copy is correct'],old:['Stara verzija, osvežava se sama','Old version, updates by itself'],bad:['Kopija se ne poklapa; kapija je ne prikazuje','Copy does not match; the gateway does not show it'],noanswer:['Ne odgovara','Not answering'],offline:['Van mreže','Offline']};
var stBusy=false;
async function loadStats(){if(stBusy)return;stBusy=true;const m=$('stMsg');m.className='msg';txt(m,T('Učitavam sa kapije…','Loading from the gateway…'));
 try{const resp=await fetch('/api/stats');if(!resp.ok)throw new Error((await resp.text()).trim());const r=await resp.json();txt(m,'');
  const days=r.days||[],sum=days.reduce((a,d)=>a+d.views,0),nf=days.reduce((a,d)=>a+d.nf,0),by=days.reduce((a,d)=>a+d.bytes,0),today=days.length?days[days.length-1].views:0;
  {const h=$('stHealth');h.textContent='';const cps=r.copies||[],okc=cps.filter(c=>c.state==='ok').length,pct=r.window_sec>=3600?Math.round(100*r.online_sec/r.window_sec):null,
   pub=r.version?new Date(r.version/1e6).toLocaleDateString(LANG==='en'?'en-GB':'sr-Latn-RS'):'–';
   [[pct===null?'–':pct+'%',T('Moba na mreži (30 dana)','Moba online (30 days)')],[pub,T('poslednja objava','last publish')],[String(okc),T('ispravnih kopija kod komšija','correct copies at neighbours')]].forEach(t=>{const d=mk('div','tile');d.append(mk('div','n',t[0]),mk('div','l',t[1]));h.appendChild(d)});
   const st=$('stOnStrip');st.textContent='';days.forEach(d=>{const i=document.createElement('i'),f=Math.min(1,(d.on||0)/86400);if(f>=0.9)i.className='f';else if(f>0)i.className='h';i.title=d.day+': '+(d.on>=3600?Math.round(d.on/360)/10+' h':Math.round((d.on||0)/60)+' min');st.appendChild(i)})}
  const tiles=$('stTiles');tiles.textContent='';[[sum,T('poseta za 30 dana','visits in 30 days')],[today,T('danas','today')],[fmtB(by),T('preneto za 30 dana','transferred in 30 days')],[nf,T('grešaka 404','404 errors')]].forEach(t=>{const d=document.createElement('div');d.className='tile';const a=document.createElement('div');a.className='n';a.textContent=t[0];const b=document.createElement('div');b.className='l';b.textContent=t[1];d.append(a,b);tiles.appendChild(d)});
  drawChart(days);
  kvList($('stPages'),r.pages,T('Još nema poseta.','No visits yet.'));{const rs=(r.refs||[]).slice();if(r.direct)rs.push({k:'',t:T('Direktno (upisana adresa, aplikacije, obeleživači)','Direct (typed address, apps, bookmarks)'),n:r.direct});rs.sort((a,b)=>b.n-a.n);kvList($('stRefs'),rs,T('Još nema poseta.','No visits yet.'))}kvList($('stMiss'),r.missing,T('Nema. Svi linkovi koje su posetioci otvorili rade.','None. Every link visitors opened works.'));getRedirs().then(()=>redirBtns($('stMiss'),r.missing,loadStats));drawGsc(r.google);
  const cps=r.copies||[],on=cps.filter(c=>c.online),ok=cps.filter(c=>c.state==='ok').length,box=$('stCopies');box.textContent='';
  txt($('stCopySum'),!cps.length?T('Još niko ne čuva kopiju tvog sajta. Kopije čuvaju računari sa uključenim „Čuvaj sajtove drugih“. Kad si ti van mreže, sajt i dalje prikazuje kapija iz svoje kopije.','Nobody keeps a copy of your site yet. Copies are kept by computers with “Keep other sites” on. When you are offline, the gateway still shows the site from its own copy.')
   :T('Komšije koje čuvaju kopiju (poslednjih 30 dana): '+cps.length+' · sada na mreži: '+on.length+' · sa ispravnom kopijom: '+ok+'. Kapija svaku kopiju proverava pre prikaza, pa izmenjena kopija nikad ne stiže do posetilaca.','Neighbours keeping a copy (last 30 days): '+cps.length+' · online now: '+on.length+' · with a correct copy: '+ok+'. The gateway checks every copy before showing it, so a changed copy never reaches visitors.'));
  $('cpGoal').value=String(r.want||0);if(r.want){const w=document.createElement('div');w.className='muted';w.style.cssText='font-size:14px;margin:0 0 8px';w.textContent=on.length>=r.want?T('Cilj je ispunjen: na mreži je sada '+on.length+', a cilj je najmanje '+r.want+'.','Goal met: '+on.length+' of at least '+r.want+' copies are online now.'):T('Do cilja fali još '+(r.want-on.length)+' (sada na mreži '+on.length+' od najmanje '+r.want+'). Kapija tvoj sajt nudi komšijama prvog.','Still '+(r.want-on.length)+' short of the goal ('+on.length+' of at least '+r.want+' online now). The gateway offers your site to neighbours first.');box.appendChild(w)}
  cps.forEach(c=>{const d=document.createElement('div');d.className='cp';const a=document.createElement('span');a.className='c';a.textContent=c.city||T('Grad nije naveden','City not given');
   const p=document.createElement('span');p.className='pill '+c.state;const l=COPY[c.state]||[c.state,c.state];p.textContent=T(l[0],l[1])+(c.state==='offline'?' · '+new Date(c.seen*1000).toLocaleDateString(LANG==='en'?'en-GB':'sr-Latn-RS'):'');d.append(a,p);box.appendChild(d)});
  trIf($('t-stats'));
 }catch(e){m.className='msg err';txt(m,e.message)}stBusy=false}
$('stReload').onclick=()=>loadStats();
$('cpGoal').onchange=async()=>{const m=$('cpMsg'),v=+$('cpGoal').value;try{await post('/api/copies',{copies:v});m.className='msg';txt(m,v?T('Cilj je sačuvan: najmanje '+v+' '+(v<5?'kopije':'kopija')+'. Komšije ga ispunjavaju u narednih nekoliko minuta.','Goal saved: at least '+v+' copies. Neighbours meet it over the next few minutes.'):T('Cilj je isključen.','The goal is off.'));loadStats()}catch(e){m.className='msg err';txt(m,e.message)}};

// ---------- first-run guide: three clicks to a published site ----------
var TOUR=null;
function tourSteps(){const pub=!!window._ownV,nm=($('name').value||'').trim()&&$('claim').disabled;const L=[
 ...(ACC&&ACC.need_user&&!window._first?[{el:'regBox',t:T('Ovaj sajt se sam poveže sa istim nalogom kao prvi sajt u ovoj Mobi, čim je mejl tog naloga potvrđen; ništa ne upisuješ. Ako prvi sajt još nema nalog, otvori ga na prvom sajtu (meni gore desno) i potvrdi mejl. Može i ovde da upišeš mejl i lozinku nekog naloga. Zatim klikni „Dalje“.','This site joins the same account as the first site in this Moba by itself, as soon as that account’s e-mail is confirmed; you enter nothing. If the first site has no account yet, open one on the first site (menu at the top right) and confirm the e-mail. You can also enter an account’s e-mail and password here. Then click “Next”.')}]:[]),
 ...(ACC&&ACC.need_user&&window._first?[{el:'regBox',t:T('Prvo otvori nalog: upiši mejl i lozinku, klikni „Otvori nalog“ i potvrdi mejl linkom koji stigne. Bez toga kapija ne pušta objavu ni izbor imena. Kad potvrdiš mejl, klikni „Dalje“. Sajt već imaš na drugom računaru? Klikni „Preskoči vodič“, pa „Vrati sajt sa drugog računara“.','First open an account: enter your e-mail and a password, click “Open account” and confirm the e-mail with the link you receive. Until then the gateway does not allow publishing or choosing a name. Once confirmed, click “Next”. Already have the site on another computer? Click “Skip the guide”, then “Restore a site from another computer”.')}]:[]),
 {el:'nameRow',n:'1/4',t:T('Izaberi ime sajta: upiši ga (npr. latica) i klikni „Zauzmi“. Ime postaje adresa sajta, npr. latica.mobaweb.rs. Ko prvi zauzme ime, njegovo je. Ovaj korak možeš i da preskočiš: sajt tada ima adresu sa svojim ID-jem. Zatim klikni „Dalje“.','Choose a site name: type it (e.g. latica) and click “Claim”. The name becomes the site’s address, e.g. latica.mobaweb.rs. Whoever claims a name first owns it. You can skip this step: the site then has an address with its ID. Then click “Next”.')},
 {el:'pick',n:'2/4',t:T('Klikni „Izaberi…“ i izaberi folder sa sajtom, onaj u kome je index.html (putanju možeš i da upišeš). Zatim klikni „Dalje“.','Click “Browse…” and pick the folder with your site, the one with index.html in it (you can also type the path). Then click “Next”.')},
 {el:'pub',n:'3/4',t:T('Klikni „Objavi“. Moba proveri sajt, potpiše ga tvojim ključem i pošalje kapiji. Kad objava prođe, klikni „Dalje“.','Click “Publish”. Moba checks the site, signs it with your key and sends it to the gateway. When publishing is done, click “Next”.')},
 {el:'url',n:'4/4',t:pub?T('Sajt je na mreži, a ovo je njegova adresa. Klikni je da ga otvoriš i pošalji je kome hoćeš.','Your site is online, and this is its address. Click it to open the site and send it to anyone you like.'):T('Ovde je adresa tvog sajta. Kad ga objaviš, klikni je da ga otvoriš i pošalji je kome hoćeš.','This is your site’s address. Once you publish, click it to open the site and send it to anyone you like.')},
 {el:null,end:true}
];const k=L.length-1;L.forEach((x,i)=>{if(!x.end)x.n=(i+1)+'/'+k});return L}
// The guide waits for the user at every step: "Next" goes on, "Back" goes back.
function tourStart(){showTab('home');TOUR={i:0};$('tour').hidden=false;tourShow();
 clearInterval(window._tourTick);window._tourTick=setInterval(tourPlace,400)}
function tourEnd(){TOUR=null;clearInterval(window._tourTick);$('tour').hidden=true;post('/api/settings',{tour_done:true}).catch(()=>{})}
function tourShow(){const st=tourSteps()[TOUR.i];
 txt($('tourStep'),st.end?'':T('Korak ','Step ')+st.n);
 const p=$('tourTxt');p.textContent='';
 if(st.end){p.appendChild(mk('b','',window._ownV?T('Sajt je na mreži.','Your site is online.'):T('To su svi koraci.','Those are all the steps.')));p.appendChild(document.createElement('br'));
  p.appendChild(document.createTextNode(T('Istraži sam ostale napredne opcije Mobe: proveru i pregled pre objave, zakazanu i automatsku objavu, ime sajta i sopstveni domen, privatan sajt, statistiku, forme i podatke. Svaka je opisana u kartici Pomoć.','Explore Moba’s other advanced options on your own: checking and previewing before publishing, scheduled and automatic publishing, a site name and your own domain, private sites, statistics, forms and data. Each one is described in the Help tab.')))}
 else p.textContent=st.t;
 $('tourNext').textContent=st.end?T('Otvori Pomoć','Open Help'):T('Dalje','Next');
 $('tourBack').hidden=TOUR.i===0;$('tourBack').textContent=T('Nazad','Back');
 $('tourSkip').textContent=st.end?T('Zatvori','Close'):T('Preskoči vodič','Skip the guide');
 if(st.el){const e=$(st.el);try{e.scrollIntoView({block:'center',behavior:'smooth'})}catch(x){e.scrollIntoView()}}
 tourPlace();$('tourNext').focus({preventScroll:true})}
function tourPlace(){if(!TOUR)return;const st=tourSteps()[TOUR.i],h=$('tourHole'),b=$('tourBox');
 if(!st.el){h.style.cssText='left:50%;top:40%;width:0;height:0';b.style.left=Math.max(12,(innerWidth-b.offsetWidth)/2)+'px';b.style.top=Math.max(12,(innerHeight-b.offsetHeight)/2)+'px';return}
 const r=$(st.el).getBoundingClientRect(),pad=6;
 h.style.cssText='left:'+(r.left-pad)+'px;top:'+(r.top-pad)+'px;width:'+(r.width+2*pad)+'px;height:'+(r.height+2*pad)+'px';
 const bw=b.offsetWidth,bh=b.offsetHeight;let top=r.bottom+pad+12;if(top+bh>innerHeight-12)top=Math.max(12,r.top-pad-12-bh);
 b.style.left=Math.min(Math.max(12,r.left+r.width/2-bw/2),innerWidth-bw-12)+'px';b.style.top=top+'px'}
$('tourNext').onclick=()=>{const st=tourSteps()[TOUR.i];if(st.end){tourEnd();showTab('help');return}TOUR.i++;tourShow()};
$('tourBack').onclick=()=>{if(TOUR.i>0){TOUR.i--;tourShow()}};
$('tourSkip').onclick=()=>tourEnd();
addEventListener('keydown',e=>{if(TOUR&&e.key==='Escape')tourEnd()});
addEventListener('resize',tourPlace);addEventListener('scroll',tourPlace,{passive:true});
// on scroll the top bar (identity, language, sites) stays, only lower (with a margin, so it does not flicker at the edge)
// 0.19.1: nothing shrinks when the page scrolls (the left list stays as it is)

// ---------- Help: every function, by tab ----------
function helpData(){return [
 {tab:null,h:['Početak','Getting started'],items:[
  ['Kako Moba radi','How Moba works','Moba objavljuje sajt iz foldera na tvom računaru. Sajt potpiše tvojim ključem i pošalje kapiji, serveru sa javnom adresom, koja ga prikazuje posetiocima. Kopije čuvaju i komšije, drugi računari sa Mobom, pa sajt radi i kad je tvoj računar ugašen.\nTvoj računar ništa ne otvara prema internetu: Moba sama zove kapiju. Kapija i komšije proveravaju potpis svakog fajla, pa niko usput ne može da izmeni tvoj sajt.','Moba publishes a site from a folder on your computer. It signs the site with your key and sends it to the gateway, a server with a public address that shows it to visitors. Neighbours, other computers running Moba, keep copies too, so the site works even when your computer is off.\nYour computer opens nothing towards the internet: Moba calls the gateway itself. The gateway and the neighbours check the signature of every file, so nobody along the way can change your site.'],
  ['Najbrža objava: tri klika','Fastest publishing: three clicks','Pre objave izaberi ime sajta (poddomen) i klikni „Zauzmi“; to nije obavezno. Zatim:\n1. „Izaberi…“ i folder u kome je index.html.\n2. „Objavi“.\n3. Klikni adresu sajta iznad polja sa folderom i pošalji je kome hoćeš.\nVodič kroz ove korake pokrećeš dugmetom „Pokreni vodič“ na vrhu ove kartice.','Before publishing, choose a site name (subdomain) and click “Claim”; this is optional. Then:\n1. “Browse…” and the folder with index.html in it.\n2. “Publish”.\n3. Click the site address above the folder field and send it to anyone.\nThe guide through these steps starts with the “Start the guide” button at the top of this tab.'],
  ['Ikonica pored sata','The icon by the clock','Moba radi u pozadini, kao ikonica pored sata. Klik otvara ovaj panel, a desni klik daje meni: Otvori panel, Pokreni sa Windowsom, Izlaz. Kad stigne poruka sa sajta, pojavi se obaveštenje.\nSa uključenim „Pokreni sa Windowsom“ Moba se posle paljenja računara tiho pokreće, bez otvaranja panela. Novi dupli klik na Mobu samo otvori panel.\nNova verzija: kad je dostupna, panel to javi i ponudi „Preuzmi novu verziju“. Pokreni preuzeti fajl (MobaSetup.exe kod instalirane Mobe, Moba.exe kod one bez instalacije): stara Moba se sama zatvori, a sajt, podaci i podešavanja ostaju.\nInstalirana Moba je u Start meniju, a uklanja se u Podešavanja → Aplikacije; podaci se brišu samo ako to izabereš.\nViše sajtova: meni gore desno → „Dodaj sajt“ (do 5 u jednoj Mobi, svi rade istovremeno); „Sajtovi u ovoj Mobi“ bira koji sajt panel pokazuje. Nov sajt se sam poveže sa nalogom prvog sajta, a ključ za oporavak važi za sve. Sajt koji ti više ne treba (osim prvog) skloni sa „Ukloni ovaj sajt iz Mobe“: kapija ga briše i oslobađa ime, a folder sa stranicama ostaje.','Moba runs in the background, as an icon by the clock. A click opens this panel, and a right-click gives a menu: Open panel, Start with Windows, Exit. When a message arrives from your site, a notification appears.\nWith “Start with Windows” on, Moba starts quietly after the computer is turned on, without opening the panel. Another double-click on Moba just opens the panel.\nA new version: when one is available, the panel says so and offers “Download the new version”. Run the downloaded file (MobaSetup.exe for an installed Moba, Moba.exe for one without installing): the old Moba closes by itself, and the site, data and settings stay.\nAn installed Moba is in the Start menu and is removed in Settings → Apps; the data is deleted only if you choose so.\nMore sites: the menu at the top right → “Add a site” (up to 5 in one Moba, all running at once); “Sites in this Moba” picks which site the panel shows. A new site joins the first site’s account by itself, and the recovery key covers all of them. A site you no longer need (except the first) goes with “Remove this site from Moba”: the gateway deletes it and frees the name, and the folder with pages stays.']]},
 {tab:'over',h:['Pregled','Overview'],items:[
  ['Pregled','Overview','Prva strana panela: adresa i stanje sajta, kad je objavljen, posete u poslednjih 7 i 30 dana, poruke i porudžbine koje čekaju, sledeći termin, ocena za Google, poslednje poruke, preporuke (šta vredi uraditi sledeće) i stanje (kapija, rezervna kopija, kopije kod komšija, prostor). Klik na broj ili red vodi na mesto gde se to menja. Leva lista se skuplja dugmetom ⇤ dole levo; na telefonu je u meniju ☰.','The first page of the panel: the site’s address and state, when it was published, visits in the last 7 and 30 days, messages and orders waiting, the next booking, the score for Google, the latest messages, advice (what is worth doing next) and the state (gateway, backup, copies at neighbours, space). A click on a number or a row leads to where it is changed. The left list collapses with the ⇤ button at the bottom left; on a phone it is in the ☰ menu.'],
 ]},
 {tab:'home',h:['Objava','Publishing'],items:[
  ['Kapija','Gateway','Zelena tačka znači da je Moba povezana sa kapijom i da se sajt prikazuje. Kad veza pukne, Moba se sama ponovo povezuje.\n„Dostupno u kućnoj mreži“ (samo sa probnom kapijom na računaru) otvara sajt telefonu i drugim računarima na istom WiFi-ju.\n„Napredno: druga kapija“ menjaj samo ako ti je operater dao drugu adresu. Ime sajta važi na kapiji na kojoj je zauzeto.','A green dot means Moba is connected to the gateway and the site is being shown. When the connection drops, Moba reconnects by itself.\n“Available on the home network” (only with the test gateway on this computer) opens the site to your phone and other computers on the same WiFi.\nChange “Advanced: another gateway” only if your operator gave you another address. A site name is valid on the gateway where it was claimed.'],
  ['Objava sajta','Publishing the site','Upiši ili izaberi folder sa sajtom (u njemu treba da bude index.html) i klikni „Objavi“. Moba proveri sajt, potpiše svaki fajl i pošalje kapiji samo ono što se promenilo. Sajt odmah radi na adresi iznad, a za minut ga preuzmu i komšije. Fajlovi u folderu se ne menjaju.','Type or choose the folder with your site (it should contain index.html) and click “Publish”. Moba checks the site, signs every file and sends the gateway only what changed. The site works at the address above right away, and the neighbours pick it up within a minute. The files in the folder are not changed.'],
  ['Proveri sajt','Check site','Traži linkove i slike koje ne postoje, razliku u velikim i malim slovima u imenima fajlova (na Windowsu radi, na internetu ne), putanje sa računara (C:\\…), resurse preko http://, tajne ključeve ostavljene u fajlovima, javne .sql, .bak i .env fajlove, stranice bez naslova i opisa, prevelike slike i rok važenja stranice koji Moba ne razume.\nProvera se pokreće sama pre svake objave; ako nađe greške, pita da li ipak da objavi. Sve se radi na računaru, ništa se ne šalje.','Looks for links and images that do not exist, upper/lower-case differences in file names (works on Windows, not on the internet), paths from your computer (C:\\…), resources over http://, secret keys left in files, public .sql, .bak and .env files, pages without a title or description, oversized images and page expiry times Moba does not understand.\nThe check runs by itself before every publish; if it finds errors, it asks whether to publish anyway. Everything happens on your computer; nothing is sent.'],
  ['Pregledaj pre objave','Preview before publishing','Otvara sajt iz foldera u pregledaču, onakav kakav bi bio posle objave, a da ga niko drugi ne vidi. Forme se u pregledu ne šalju.','Opens the site from the folder in your browser, as it would be after publishing, without anybody else seeing it. Forms are not sent in the preview.'],
  ['Link za pregled','Preview link','Privremeni link preko kapije za verziju koja još nije objavljena, npr. da je klijent pogleda pre objave. Link važi broj dana koji izabereš i možeš ranije da ga ukloniš. Javna adresa sajta se ne menja.','A temporary link through the gateway to a version that is not published yet, e.g. for a client to look at before publishing. The link is valid for the number of days you choose, and you can remove it earlier. The site’s public address does not change.'],
  ['Zakaži objavu','Schedule publishing','Sajt iz foldera, onakav kakav je sada, čeka na kapiji i objavljuje se u zadato vreme (od minut do 60 dana unapred), i kad je tvoj računar ugašen. Zakazanu objavu možeš da otkažeš. Ako u međuvremenu objaviš noviju verziju, zakazana se ne objavljuje.','The site from the folder, as it is now, waits on the gateway and is published at the set time (from a minute to 60 days ahead), also when your computer is off. You can cancel it. If you publish a newer version in the meantime, the scheduled one is not published.'],
  ['Automatski objavi','Publish automatically','Moba prati folder i sama objavljuje 5 sekundi, 15 sekundi ili 1 minut posle poslednje izmene. Više fajlova sačuvanih odjednom daje jednu objavu. Ako provera nađe greške, ne objavljuje i piše zašto.','Moba watches the folder and publishes by itself 5 seconds, 15 seconds or 1 minute after the last change. Several files saved at once make one publish. If the check finds errors, it does not publish and says why.'],
  ['Smanji velike slike','Make large images smaller','Uključeno samo. JPEG i PNG slike veće od 150 KB se u objavljenoj kopiji smanjuju na najviše 2000 px po dužoj strani i bolje kompresuju. Fotografija se okrene kako treba, a iz nje se brišu EXIF podaci, među njima i GPS lokacija. Za veće slike na stranama (oznaka img) objavljuju se i manje kopije, široke 480, 960 i 1440 px, pa telefon preuzme sliku svoje veličine umesto pune. Originali u folderu se ne menjaju. Isključi ako sajt treba da prikazuje slike u punoj veličini; za jednu sliku dodaj data-moba="bez-srcset" u njenu oznaku img.','On by default. JPEG and PNG images over 150 KB are made at most 2000 px on the longer side and better compressed in the published copy. Photos are turned the right way up and their EXIF data, including the GPS location, is removed. For larger images on the pages (img tags) smaller copies 480, 960 and 1440 px wide are published as well, so a phone downloads an image of its own size instead of the full one. The originals in the folder are not changed. Turn it off if the site must show full-size images; for a single image add data-moba="bez-srcset" to its img tag.'],
  ['Stranica koja ističe','A page that expires','U <head> stranice dodaj \u0060<meta name="moba-expires" content="2026-12-31 18:00">\u0060. Posle tog vremena posetioci umesto stranice vide poruku da više nije dostupna, i kad je tvoj računar ugašen, a Google je tada izbacuje iz rezultata. Sam datum znači kraj tog dana. Dobro za akcije, prijave i oglase.','Add \u0060<meta name="moba-expires" content="2026-12-31 18:00">\u0060 to the page’s <head>. After that time visitors see a notice that the page is no longer available instead of the page, also when your computer is off, and Google drops it from the results. A date alone means the end of that day. Good for sales, sign-ups and ads.'],
  ['Ukloni sajt sa mreže','Take the site off the network','„Ukloni sajt sa mreže“ briše sajt sa kapije i kod komšija. Fajlovi i podaci na tvom računaru ostaju, a sajt vraćaš običnom objavom.\n„Zakaži uklanjanje“ radi isto u zadato vreme (do godinu dana unapred), i kad je računar ugašen; može da se otkaže.','“Take the site off the network” deletes the site from the gateway and the neighbours. The files and data on your computer stay, and you bring the site back by publishing.\n“Schedule removal” does the same at a set time (up to a year ahead), also when the computer is off; it can be cancelled.'],
  ['Izbor imena za sajt (poddomen)','Choosing a site name (subdomain)','Umesto ID-ja sajt može imati čitljivo ime, pa dobija kratku adresu na Mobinom domenu (poddomen), npr. latica.mobaweb.rs. Ime pripada onome ko ga prvi zauzme i vezano je za ključ tvog sajta. Neka imena su rezervisana. Ime biraš u kartici Tvoj sajt, iznad foldera sa sajtom. Dok je sajt na tvom sopstvenom domenu, izbor imena je isključen.','Instead of the ID the site can have a readable name, and gets a short address on Moba’s domain (a subdomain), e.g. latica.mobaweb.rs. A name belongs to whoever claims it first and is tied to your site’s key. Some names are reserved. You choose the name in the Your site card, above the site folder. While the site is on your own domain, choosing a name is turned off.'],
  ['Privatan sajt','Private site','Posetioci moraju da upišu lozinku. Na kapiju ide samo otisak lozinke, a pregledač posle tačne lozinke pamti posetioca 30 dana. Nova lozinka odjavljuje sve. Privatan sajt se ne kopira kod komšija; prikazuje ga kapija iz svoje kopije. Lozinka određuje ko vidi sajt, ali to nije šifrovanje: kapija čuva kopiju fajlova sajta da bi ga prikazivala, pa ih njen operater tehnički može pročitati. Ono što treba da vidiš samo ti (poruke, rezervacije, privatne kolekcije) šifrovano je za tebe.','Visitors must enter a password. Only a fingerprint of the password goes to the gateway, and after the right password the browser remembers the visitor for 30 days. A new password signs everyone out. A private site is not copied to neighbours; the gateway shows it from its own copy. The password decides who sees the site, but it is not encryption: the gateway keeps a copy of the site files in order to show them, so its operator can technically read them. What only you should see (messages, bookings, private collections) is encrypted for you.'],
  ['Link za ulaz bez lozinke','Entry link without the password','Za privatan sajt: link koji važi 1, 7, 30 ili 90 dana i otvara sajt bez lozinke. Dobar za klijente i goste. „Poništi sve linkove“ odmah gasi sve linkove i odjavljuje one koji su ušli preko njih; lozinka i dalje važi.','For a private site: a link valid for 1, 7, 30 or 90 days that opens the site without the password. Good for clients and guests. “Revoke all links” turns off every link at once and signs out whoever came in through them; the password still works.'],
  ['Preusmerenja','Redirects','Kad preimenuješ ili obrišeš stranicu, stara adresa daje grešku 404, a Google je još pamti. U Google i pretraga → Preusmerenja (ili u Statistici, kod adrese koja ne postoji) izaberi „Preusmeri na…“ i stranicu koja je zamenila staru: posetilac i Google stižu na nju („preseljeno zauvek“, 301), a pozicija u pretrazi se prenosi. Spisak ide uz objavu, potpisan ključem sajta, pa radi i kad je računar ugašen, a niko ne može da doda svoje. Samo adrese ovog sajta, bez lanaca, najviše 200; stranica koja postoji uvek ima prednost.','When you rename or delete a page, the old address gives error 404, and Google still remembers it. In Google and search → Redirects (or in Statistics, next to an address that does not exist) choose “Redirect to…” and the page that replaced the old one: visitors and Google reach it (“moved permanently”, 301), and the position in search carries over. The list goes with the publish, signed with the site key, so it works when the computer is off and nobody can add their own. Only addresses of this site, no chains, at most 200; a page that exists always wins.'],
  ['sitemap.xml i robots.txt','sitemap.xml and robots.txt','Ako sajt nema svoj sitemap.xml ili robots.txt, kapija ih napravi sama: spisak svih stranica sajta (bez 404.html i stranica koje su istekle), sa adresama na sopstvenom domenu kad je povezan. Tako Google brže nađe sve stranice. Ako ih sajt ima, objavljuju se njegovi. Privatan sajt ih nema.','If the site has no sitemap.xml or robots.txt of its own, the gateway makes them: a list of all the site’s pages (without 404.html and expired pages), with addresses on the custom domain when one is connected. That helps Google find every page sooner. If the site has its own, those are served. A private site has none.'],
  ['Napravi sajt (graditelj)','Build a site (the builder)','Sajt od delova, bez pisanja koda: izabereš delatnost (frizer, restoran, radnja, majstor, škola, smeštaj, prostor za proslave, iznajmljivanje opreme, atelje, blog) i dobiješ celu stranicu sa primerom teksta, cena i formom. Delove uključuješ, isključuješ i pomeraš, menjaš tekst, fotografije, stil i boju, a desno odmah vidiš sajt na računaru i telefonu, na latinici, ćirilici i (ako uključiš) engleskom. Tim, recenzije i česta pitanja su takođe u Podacima. Cene i ponuda su u Podacima: posle izmene sajt se sam osveži. Adresa, telefon, radno vreme i mesto na mapi su isti kao za Google. Na sajtu je slika mape; Google mapa se učitava tek kad posetilac klikne. „Objavi sajt“ ga stavlja na mrežu umesto sajta iz foldera (folder ostaje), a „Izvezi u folder“ daje obične fajlove za drugi hosting; za objavu i izvoz treba nalog sa potvrđenim mejlom, a graditelj možeš da probaš i bez njega.','A site made of parts, without code: choose the kind of business (hairdresser, restaurant, shop, tradesman, school, accommodation, party venue, equipment rental, studio, blog) and get the whole page with example text, prices and a form. Turn parts on and off, move them, change the text, photos, style and colour, and see the site at once on the right, on a computer and a phone, in Latin and Cyrillic. Prices and the offer are in the Data: after a change the site updates itself. The address, phone, hours and place on the map are the same as for Google. The site shows a picture of the map; the Google map loads only when a visitor clicks. “Publish the site” puts it online instead of the folder’s site (the folder stays); publishing needs an account with a confirmed e-mail, while the builder can be tried without one.'],
  ['Istorija objava','Publishing history','Poslednjih 20 objava čuva se na ovom računaru. Za svaku vidiš šta je dodato, izmenjeno i obrisano; klik na fajl pokazuje koji su redovi drugačiji. „Uporedi“ na vrhu pokazuje razlike između bilo koje dve objave (npr. #14 i #15). „Pogledaj“ je otvara u pregledaču, a „Vrati ovu“ je ponovo objavljuje kao novu verziju. Folder se pri tom ne menja: sledeće „Objavi“ opet šalje folder.','The last 20 publishes are kept on this computer. For each one you see what was added, changed and deleted; clicking a file shows which lines are different. “Compare” at the top shows the differences between any two publishes (e.g. #14 and #15). “View” opens it in the browser, and “Restore this” publishes it again as a new version. The folder is not changed: the next “Publish” sends the folder again.']]},
 {tab:'domain',h:['Sopstveni domen','Own domain'],items:[
  ['Sopstveni domen','Your own domain','Sajt na tvom domenu, npr. www.mojafirma.rs. Domen se kupuje kod registra; ovde ga samo povezuješ. Moba pokaže dva zapisa (CNAME i TXT) koja upisuješ u DNS kod registra. Kad ih registar objavi (obično za nekoliko minuta, nekad i par sati), klikni „Poveži“; ako nešto fali, Moba kaže šta. Sertifikat za https se pravi sam.\nAko domen još niko nije kupio, Moba to kaže i ponudi „Kupi domen“ (kupovina kroz Mobu je u pripremi; do tada se domen kupuje kod bilo kog registra). Ako na domenu radi mejl, Moba podseti da MX zapise ne diraš. Najbolje je povezati www.mojafirma.rs: tada mojafirma.rs preusmerava na www, a www ne zavisi od adrese servera.\nMoba prepozna gde se vodi DNS domena (npr. Cloudflare, Loopia, GoDaddy) i kaže gde se u tom panelu dodaju zapisi i šta tačno da upišeš u polje Ime. Ako nešto ne valja, kaže šta: zapis pod pogrešnim imenom, CNAME koji pokazuje negde drugde, Cloudflare proxy (narandžasti oblak) koji treba isključiti.\nKad je domen povezan, kapija svaki dan proverava da li stiže do nje i da li https sertifikat važi. Ako nešto prestane da radi, Moba javi obaveštenjem pored sata i mejlom (ako je obaveštenje mejlom uključeno), i javi kad opet proradi.\nDrugi domeni (do 5, npr. ista firma sa .com ili staro ime) se dodaju ispod povezanog domena. Svaki traži svoj TXT zapis i CNAME, pa preusmerava na glavni domen.\nKad domen nije preusmeren, stranice na adresi kapije Google-u ipak kažu da je njihova prava adresa na domenu (zaglavlje rel=canonical), a sitemap.xml navodi adrese na domenu. Za domen bez www, kod provajdera koji to dozvoljavaju (Cloudflare, Namecheap) Moba predloži CNAME ili ALIAS zapis umesto adrese servera.\nPo izboru adresa na kapiji preusmerava na domen, pa posetioci i Google vide samo domen.','The site on your domain, e.g. www.mycompany.com. You buy the domain from a registrar; here you only connect it. Moba shows two records (CNAME and TXT) to add to the DNS at the registrar. Once the registrar publishes them (usually within minutes, sometimes a few hours), click “Connect”; if something is missing, Moba says what. The https certificate is made by itself.\nIf nobody has bought the domain yet, Moba says so and offers “Buy a domain” (buying through Moba is coming soon; until then a domain is bought from any registrar). If the domain has email, Moba reminds you not to touch the MX records. It is best to connect www.mycompany.com: then mycompany.com redirects to www, and www does not depend on the server’s address.\nMoba recognises where the domain’s DNS is kept (e.g. Cloudflare, Loopia, GoDaddy) and says where in that panel the records go and exactly what to type in the Name field. If something is wrong, it says what: a record under the wrong name, a CNAME pointing elsewhere, the Cloudflare proxy (orange cloud) that must be off.\nOnce the domain is connected, the gateway checks every day that it still reaches the gateway and that the https certificate is valid. If something stops working, Moba tells you with a notification by the clock and by email (when email notification is on), and tells you when it works again.\nOther domains (up to 5, e.g. the same company with .com or an old name) are added below the connected domain. Each needs its own TXT record and CNAME, then redirects to the main domain.\nWhen the domain is not redirected, pages at the gateway address still tell Google that their real address is on the domain (a rel=canonical header), and sitemap.xml lists addresses on the domain. For a domain without www, with providers that allow it (Cloudflare, Namecheap), Moba suggests a CNAME or ALIAS record instead of the server’s address.\nOptionally the gateway address redirects to the domain, so visitors and Google see only the domain.']]},
 {tab:'stats',h:['Statistika','Statistics'],items:[
  ['Posete','Visits','Posete po danima za 30 dana, najčitanije stranice, sajtovi sa kojih posetioci dolaze (samo domen, npr. google.com) i adrese koje ne postoje (greška 404, najčešće pokvaren link). Ne pamti se ništa o posetiocu: ni IP adresa, ni kolačić. Roboti pretraživača se ne broje. Brojeve vidi samo vlasnik.','Visits per day for 30 days, the most read pages, the sites visitors come from (only the domain, e.g. google.com) and addresses that do not exist (error 404, most often a broken link). Nothing about the visitor is kept: no IP address, no cookie. Search engine robots are not counted. Only the owner sees the numbers.']]},
 {tab:'seo',h:['Google i pretraga','Google and search'],items:[
  ['Google i pretraga (SEO)','Google and search (SEO)','Na vrhu Statistike Moba pregleda stranice iz foldera sajta i daje ocenu od 0 do 100 za sajt i za svaku stranicu. Nalazi su poređani po važnosti; klik na nalaz kaže zašto je važan i kako se popravlja (naslov, opis, glavni naslov H1, podešenost za telefon, jezik, opisi slika, skrivene stranice, stranice bez linka, teške stranice). Posebno su „Brzina stranica“ (skripte koje zadržavaju prikaz, mnogo CSS-a i skripti, spoljni fontovi, slike bez mera) i „Iz pretrage“ (koliko poseta dolazi iz Google-a i drugih pretraživača, na koje stranice, i adrese iz pretrage koje ne postoje). Za naslov i opis Moba predlaže tekst iz same stranice, uz dugme Kopiraj. Pod „Stranice“ se vidi kako stranica izgleda u Google rezultatu. „Izvezi PDF“ pravi izveštaj sa svim nalazima, stranicama na koje se odnose i predlozima; u prozoru za štampu izaberi „Sačuvaj kao PDF“. „Podaci o firmi za Google“ (naziv, delatnost, adresa, telefon, radno vreme) Moba pri objavi dodaje na početnu stranicu, a svim stranicama oznake za deljenje linka (Facebook, Viber, WhatsApp); fajlovi u folderu se ne menjaju. „Pronađi adresu na mapi“ pokaže gde adresa pokazuje, a klikom na mapu biraš tačno mesto (Google ga dobija kao koordinate); mapu (OpenStreetMap) i pretragu adrese traži Moba, pa OpenStreetMap dobija samo upisanu adresu. sitemap.xml i robots.txt kapija daje sama. Pozicije u pretrazi zna samo Google: sajt prijavi u Google Search Console.','At the top of Statistics Moba looks through the pages in the site folder and gives a score from 0 to 100 for the site and for each page. Findings are ordered by importance; a click tells why it matters and how to fix it (title, description, main H1 heading, phone view, language, image descriptions, hidden pages, pages without a link, heavy pages). “Page speed” (scripts that hold up showing, a lot of CSS and scripts, outside fonts, images without size) and “From search” (how many visits come from Google and other search engines, to which pages, and addresses from search that do not exist) are separate. For the title and description Moba proposes text from the page itself, with a Copy button. Under “Pages” you see how a page looks in a Google result. “Export PDF” makes a report with all findings, the pages they are about and the proposals; in the print window choose “Save as PDF”. Moba adds the “Business details for Google” (name, kind, address, phone, opening hours) to the home page when publishing, and link-sharing tags (Facebook, Viber, WhatsApp) to all pages; the files in the folder are not changed. “Find the address on the map” shows where the address points, and a click on the map picks the exact place (Google gets it as coordinates); Moba fetches the map (OpenStreetMap) and the address search, so OpenStreetMap only gets the address you entered. The gateway provides sitemap.xml and robots.txt itself. Positions in search only Google knows: add the site to Google Search Console.'],
 ]},
 {tab:'msgs',h:['Poruke','Messages'],items:[
  ['Poruke sa sajta','Messages from your site','Forma sa \u0060action="_forms/kontakt"\u0060 šalje poruke ovde, šifrovane. Kad je računar ugašen, poruke čekaju šifrovane na kapiji i stižu kad se vratiš. Poruke se izvoze u CSV za Excel.','A form with \u0060action="_forms/contact"\u0060 sends messages here, encrypted. When the computer is off, messages wait encrypted on the gateway and arrive when you are back. Messages export to CSV for Excel.'],
  ['Neželjene poruke','Unwanted messages','Pravila su u kartici Forme. Poruka koja sadrži neku od tvojih reči, ili ima više linkova nego što dozvoliš, ide u „Neželjeno“ (dugme iznad poruka): ne broji se kao nova i ne stiže ti mejl. Ništa se ne briše samo; „Nije neželjeno“ je vraća. Kapija može i da odbije poruke preko dnevnog broja sa jedne adrese. Skriveno polje _gotcha i ograničenje od 10 poruka za 10 minuta rade uvek.','The rules are in the Forms tab. A message that contains one of your words, or has more links than you allow, goes to “Unwanted” (the button above the messages): it does not count as new and no email is sent. Nothing is deleted by itself; “Not unwanted” brings it back. The gateway can also refuse messages over a daily number from one address. The hidden _gotcha field and the limit of 10 messages in 10 minutes always work.']]},
 {tab:'forms',h:['Forme','Forms'],items:[
  ['Uređivač formi','Form editor','Kartica Forme → „Uređivač formi“ → „+ Nova forma…“: izaberi polazni oblik (Kontakt, Porudžbina, Prijava, Upit za ponudu ili prazna), pa menjaj polja: naziv, vrstu (kratak ili duži tekst, mejl, telefon, broj, datum, vreme, padajući izbor, jedan od ponuđenih, kvačica), da li je obavezno i redosled (↑ ↓). Pregled se menja dok kucaš.\n„Sačuvaj formu“ je čuva za kasnije izmene. „Napravi stranicu“ napravi gotovu stranicu u folderu sajta (nikad ne prepisuje postojeću), a „Kopiraj HTML“ daje formu za tvoju stranicu. Zatim dodaj link u meni i objavi sajt. Uz „Porudžbina sa kodom“ forma odmah dobija praćenje porudžbine.','The Forms tab → “Form editor” → “+ New form…”: pick a starting point (Contact, Order, Sign-up, Request a quote or empty), then change the fields: label, type (short or long text, email, phone, number, date, time, drop-down, one of the choices, checkbox), whether it is required and the order (↑ ↓). The preview changes as you type.\n“Save the form” keeps it for later changes. “Make the page” makes a ready page in the site folder (never over an existing one), and “Copy the HTML” gives the form for your own page. Then add a link in the menu and publish the site. With “Order with a code” the form gets order tracking right away.'],
  ['Predlozi sa sajta','Suggestions from your site','Moba čita tvoj sajt i pokazuje forme i JavaScript koji čita podatke. Jednim klikom povežeš formu kao poruke ili kao kolekciju. Tvoj HTML se ne menja: Moba preusmeri formu tek u kopiji koja se objavljuje.','Moba reads your site and shows its forms and the JavaScript that reads data. One click connects a form as messages or as a collection. Your HTML is not changed: Moba redirects the form only in the published copy.'],
  ['Porudžbine sa kodom','Orders with a code','U kartici Forme → „Pravila za poruke i porudžbine“ upiši ime forme (npr. porudzbina iz \u0060action="_forms/porudzbina"\u0060) i sačuvaj. Posle slanja te forme kupac dobija kod i link za proveru; stranicu za proveru daje kapija na adresi sajta + \u0060/_status\u0060. Status (Primljeno, U pripremi, Spremno, Poslato, Isporučeno, Otkazano) i kratku napomenu menjaš kod svake porudžbine u spisku poruka. Kapija čuva samo otisak koda i status, ne i porudžbinu.\nUz kvačicu „Pošalji kupcu kod mejlom“ kupac koji je ostavio mejl dobija kod i mejl pri svakoj promeni statusa, preko tvog mejl naloga.','In the Forms tab → “Rules for messages and orders” enter the form name (e.g. porudzbina from \u0060action="_forms/porudzbina"\u0060) and save. After sending that form the customer gets a code and a link to check it; the gateway gives the check page at the site address + \u0060/_status\u0060. You change the status (Received, Being prepared, Ready, Sent, Delivered, Cancelled) and a short note next to each order in the message list. The gateway keeps only a fingerprint of the code and the status, not the order.\nWith “Email the customer the code” a customer who left an email gets the code and an email on every status change, through your mail account.']]},
 {tab:'book',h:['Rezervacije','Bookings'],items:[
  ['Rezervacije termina','Bookings','U kartici Rezervacije podesiš radne dane i vreme, trajanje termina, broj mesta u terminu, koliko dana unapred i koliko najkasnije pre termina se zakazuje, i neradne dane. Moba zatim pokaže dva reda koda za stranicu sajta: tamo posetioci vide slobodne termine i rezervišu.\nKapija ne dozvoljava da dvoje dobije isti termin, i kad je tvoj računar ugašen. Ime, telefon, mejl i napomena stižu šifrovani, samo tebi (i kao poruka, sa obaveštenjem). Kapija čuva samo koji su termini zauzeti.\nPosetilac posle rezervacije dobije kod i link kojim proverava ili otkazuje termin. Ti otkazuješ dugmetom „Otkaži“ pored rezervacije; termin se tada oslobađa, a osobi javljaš sam. Izgled bloka na sajtu menjaš CSS-om (promenljiva --mbk-accent i klase .mbk).','On the Bookings tab you set the working days and hours, the length of a slot, the places per slot, how many days ahead and how late before a slot people may book, and days off. Moba then shows two lines of code for a page of your site: there visitors see the free slots and book.\nThe gateway never lets two people get the same slot, also when your computer is off. The name, phone, email and note arrive encrypted, only to you (also as a message, with a notification). The gateway keeps only which slots are taken.\nAfter booking, the visitor gets a code and a link to check or cancel the booking. You cancel with “Cancel” next to a booking; the slot becomes free, and you let the person know yourself. The look of the block on your site is changed with CSS (the --mbk-accent variable and the .mbk classes).'],
  ['Kako da dodam zakazivanje na sajt?','How do I add booking to my site?','1. Kartica Rezervacije: podesi radno vreme i klikni „Uključi rezervacije“.\n2. Klikni „Napravi stranicu zakazi.html“ (gotova stranica u folderu sajta), ili kopiraj dva reda koda u svoju stranicu, tamo gde treba da stoje termini.\n3. Dodaj link do stranice u meni sajta, npr. \u0060<a href="zakazi.html">Zakaži termin</a>\u0060, i objavi sajt.\nBoju bloka menjaš u svom CSS-u: \u0060.mbk{--mbk-accent:#c2185b}\u0060.','1. The Bookings tab: set the working hours and click “Turn on bookings”.\n2. Click “Make the page zakazi.html” (a ready page in the site folder), or copy the two lines of code into your own page, where the slots should be.\n3. Add a link to the page in the site menu, e.g. \u0060<a href="zakazi.html">Book a slot</a>\u0060, and publish the site.\nChange the block colour in your CSS: \u0060.mbk{--mbk-accent:#c2185b}\u0060.'],
  ['Pauza, ručni termini i potvrda mejlom','Breaks, manual bookings and email confirmation','Pauza: uz radno vreme dana upiši „pauza od – do“ (npr. 12:00–13:00); termini u pauzi se ne nude.\n„Upiši termin ručno“: kad neko zakaže telefonom, zauzmi termin ovde, pa ga niko na sajtu ne može dobiti. Ime i telefon ostaju samo na ovom računaru; kapija zna samo da je termin zauzet.\n„Pošalji posetiocu potvrdu mejlom“: ako je posetilac ostavio mejl, dobija termin, kod rezervacije i link za proveru i otkazivanje. Uz „podsetnik dan pre termina“ dobija i podsetnik oko 24 sata pre termina (ako je zakazao bar dan ranije). Šalje se preko tvog mejl naloga (Ovaj računar → „Mejl nalog i obaveštenja“), pa mora biti podešen; na potvrdu posetilac može da ti odgovori.','Break: next to a day\u2019s working hours enter “break from – to” (e.g. 12:00–13:00); slots in the break are not offered.\n“Add a booking by hand”: when someone books by phone, take the slot here so nobody on the site can get it. The name and phone stay only on this computer; the gateway only knows the slot is taken.\n“Email the visitor a confirmation”: if the visitor left an email, they get the slot, the booking code and a link to check and cancel. With “a reminder the day before” they also get a reminder about 24 hours before the slot (if they booked at least a day earlier). It is sent through your mail account (This computer → “Email account and notifications”), so that must be set up; the visitor can reply to it.']]},
 {tab:'data',h:['Podaci (baza)','Data (database)'],items:[
  ['Kolekcije (mala baza)','Collections (a small database)','Javna (ponuda, cenovnik, događaji): pišeš ti, čitaju svi na \u0060_data/ime\u0060. Privatna (porudžbine, rezervacije): pišu posetioci, čitaš samo ti. Uz odobrenje (recenzije): pišu posetioci, a svi vide tek kad odobriš. Svaka izmena se objavi sama.\nKolekcija se pravi iz šablona (uz gotov HTML za sajt), uvozom iz Excela, CSV-a ili JSON-a, ili ručno. Svaka ima CSV izvoz.','Public (offer, price list, events): you write, everyone reads at \u0060_data/name\u0060. Private (orders, bookings): visitors write, only you read. With approval (reviews): visitors write, and everyone sees it only once you approve. Every change is published by itself.\nA collection is made from a template (with ready HTML for the site), by importing Excel, CSV or JSON, or by hand. Each one has a CSV export.']]},
 {tab:'pc',h:['Ovaj računar','This computer'],items:[
  ['Obaveštenje mejlom','Email notification','Moba može da ti pošalje mejl za svaku novu poruku, preko tvog mejl naloga (npr. Gmail sa „lozinkom aplikacije“). Lozinka ostaje na ovom računaru.','Moba can email you for every new message, through your own email account (e.g. Gmail with an “app password”). The password stays on this computer.'],
  ['Prijava na panel','Panel login','Bez lozinke panel otvara svako ko sedne za ovaj računar. U kartici Ovaj računar → „Prijava na panel“ postaviš lozinku (bar 8 znakova); tada panel traži prijavu i zaključava se posle neaktivnosti (5 min do 4 sata, ili nikad). Samo osvežavanje stranice se ne računa kao rad. „Zapamti me 30 dana“ pri prijavi drži prijavu i posle ponovnog pokretanja Mobe.\nPrijava u dva koraka: posle lozinke traži se 6-cifreni kod iz aplikacije na telefonu (Google ili Microsoft Authenticator, 2FAS, Aegis…). Uključuje se skeniranjem koda.\nKod za oporavak dobijaš kad postaviš lozinku, samo tada: sačuvaj ga van računara. Na stranici za prijavu, „Zaboravio si lozinku?“, on otvara panel i uklanja lozinku. Posle 5 pogrešnih pokušaja prijava čeka, sve duže. Lozinka i ključ za kod ostaju samo na ovom računaru; komanda moba radi i dalje (koristi svoj ključ iz foldera sa podacima).','Without a password, anyone at this computer can open the panel. In This computer → “Panel login” set a password (at least 8 characters); then the panel asks for a login and locks after inactivity (5 min to 4 hours, or never). The page refreshing itself does not count as activity. “Remember me for 30 days” keeps the login also after Moba restarts.\nTwo-step login: after the password a 6-digit code from a phone app is needed (Google or Microsoft Authenticator, 2FAS, Aegis…). You turn it on by scanning a code.\nYou get a recovery code when you set the password, only then: keep it off the computer. On the login page, “Forgot the password?”, it opens the panel and removes the password. After 5 wrong tries the login waits, longer each time. The password and the code key stay only on this computer; the moba command keeps working (it uses its own key from the data folder).'],
  ['Rezervna kopija','Backup','Šifrovana kopija svega što je potrebno da sajt nastavi na drugom računaru: ključ sajta (vlasništvo nad imenom), podaci, poruke, podešavanja i poslednja objavljena verzija. Čuvaj je van ovog računara (USB, oblak). Bez ključa niko, pa ni ti, ne može ponovo da objavi sajt pod ovim imenom, a zaboravljena lozinka kopije se ne može vratiti.\n„Vrati sajt sa drugog računara“ je vraća na novom računaru; trenutni podaci se ne brišu, nego se sklanjaju u poseban folder.','An encrypted copy of everything the site needs to carry on on another computer: the site key (ownership of the name), data, messages, settings and the last published version. Keep it off this computer (USB, cloud). Without the key nobody, not even you, can publish under this name again, and a forgotten backup password cannot be recovered.\n“Restore a site from another computer” brings it back on a new computer; the current data is not deleted but moved to a separate folder.'],
  ['Ključ za oporavak','Recovery key','Ako računar propadne, a nemaš fajl rezervne kopije, sajt vraća ključ za oporavak. Moba šalje šifrovanu kopiju ključa sajta, podataka, poruka i podešavanja na kapiju i ponovo je šalje kad se nešto promeni. Kopiju otvara samo ključ koji odštampaš: kapija i ovaj računar ga ne čuvaju, pa kapija ne može da je pročita. Na novom računaru: „Vrati sajt sa drugog računara“ → upiši ključ; objavljena verzija sajta stiže sa kapije.\nKo ima odštampani ključ, može da preuzme sajt: čuvaj ga kao ključ od kuće. „Novi ključ“ poništava stari, a „Isključi“ briše kopiju sa kapije.','If the computer fails and you have no backup file, the recovery key brings the site back. Moba sends an encrypted copy of the site key, data, messages and settings to the gateway and sends it again when something changes. Only the key you print opens the copy: neither the gateway nor this computer keeps it, so the gateway cannot read it. On a new computer: “Restore a site from another computer” → enter the key; the published version of the site comes from the gateway.\nWhoever has the printed key can take over the site: keep it like a house key. “New key” cancels the old one and “Turn off” deletes the copy from the gateway.'],
  ['Dnevnik','Log','Sve što Moba radi, sa vremenom: objave, veza sa kapijom, kopije, greške. Prvo mesto koje treba pogledati kad nešto ne radi.','Everything Moba does, with the time: publishes, the gateway connection, copies, errors. The first place to look when something does not work.']]},
 {tab:'phone',h:['Telefon','Phone'],items:[
  ['Telefon','Phone','Poruke, porudžbine i rezervacije stižu na telefon čim ih sajt primi, i kad je računar ugašen. Na telefonu otvori mobaweb.net/telefon i dodirni „Dodaj na početni ekran“; otvori Mobu sa početnog ekrana, pa ovde „Poveži telefon“ i skeniraj kod ili upiši slova (važi 10 minuta). Jedno povezivanje važi za sve sajtove u ovoj Mobi. Poruke se šalju šifrovano za taj telefon, pa ih usluga za obaveštenja (Google, Apple) ne može pročitati; na telefonu ostaju samo na telefonu, a Moba ih dobija kao i do sada. Na iPhone-u radi od iOS 16.4. Telefon odvezuješ ovde ili u podešavanjima na telefonu.\nSa telefona menjaš i stanje porudžbine i odgovaraš posetiocu, i kad je računar ugašen: telefon potpisuje nalog svojim ključem, kapija novo stanje odmah pokazuje kupcu, a Moba nalog izvršava kad se računar uključi (odgovor ide sa tvog mejl naloga). Poruke koje telefon propusti stižu kad ga otvoriš, a nov telefon dobije i poslednjih 50 poruka. Jezik aplikacije biraš u njenim podešavanjima.','Messages, orders and bookings reach the phone the moment the site gets them, also when the computer is off. On the phone open mobaweb.net/phone and tap “Add to home screen”; open Moba from the home screen, then “Pair a phone” here and scan the code or type the letters (valid for 10 minutes). One pairing covers every site in this Moba. Messages are sent encrypted for that phone, so the notification service (Google, Apple) cannot read them; on the phone they stay only on the phone, and Moba gets them as before. On iPhone it works from iOS 16.4. Unpair the phone here or in the settings on the phone.\nFrom the phone you also change an order’s status and reply to a visitor, also when the computer is off: the phone signs the order with its own key, the gateway shows the new status to the customer at once, and Moba carries it out when the computer is on (the reply goes from your mail account). Messages the phone misses arrive when you open it, and a new phone also gets the last 50 messages. Choose the app’s language in its settings.'],
 ]},
 {tab:'mesh',h:['Kopije kod komšija','Copies at neighbours'],items:[
  ['Komšije','Neighbours','Kad je uključeno „Čuvaj kopije tuđih sajtova“, tvoj računar u prostoru koji odrediš čuva javne stranice drugih sajtova, kao što drugi čuvaju tvoj. Tuđe poruke i privatni podaci ne stižu do tebe. Grad za mapu mreže nije obavezan; na mapi se vidi samo grad.','With “Keep copies of other sites” on, your computer keeps the public pages of other sites in the space you set, just as others keep yours. Other people’s messages and private data never reach you. The city for the network map is optional; only the city shows on the map.'],
  ['Kopije kod komšija','Copies at neighbours','Koliko računara čuva kopiju sajta, koji su sada na mreži i da li je kopija ispravna. Kapija proverava svaku kopiju pre prikaza, pa izmenjena kopija nikad ne stiže do posetilaca. Komšije se vide samo po gradu koji su same izabrale.','How many computers keep a copy of the site, which are online now and whether the copy is correct. The gateway checks every copy before showing it, so a changed copy never reaches visitors. Neighbours are shown only by the city they chose.'],
  ['Najmanje kopija na mreži','At least this many copies online','Cilj od 2 do 5 kopija. Dok sajt ima manje, kapija ga nudi komšijama prvog, a komšija bez slobodnog mesta mu ustupa mesto kopije sajta koji ima više kopija nego što mu treba. Ne važi za privatan sajt.','A goal of 2 to 5 copies. While the site has fewer, the gateway offers it to neighbours first, and a neighbour with no free space gives it the place of a copy of a site that has more copies than it needs. Not for private sites.'],
 ]},
 {tab:null,h:['Za programere','For developers'],items:[
  ['Komandna linija','Command line','\u0060moba status\u0060, \u0060moba check\u0060, \u0060moba publish\u0060, \u0060moba history\u0060, \u0060moba rollback <broj>\u0060 i \u0060moba selftest\u0060. Kad Moba radi, komande idu preko nje. Objava posle svakog commit-a: \u0060moba publish\u0060 u Git hook-u post-commit. Ključ sajta (folder podataka Mobe) ne kopiraj na tuđi server: ko ima ključ, objavljuje u ime tvog sajta.','\u0060moba status\u0060, \u0060moba check\u0060, \u0060moba publish\u0060, \u0060moba history\u0060, \u0060moba rollback <number>\u0060 and \u0060moba selftest\u0060. While Moba runs, commands go through it. Publishing after every commit: \u0060moba publish\u0060 in a post-commit Git hook. Do not copy the site key (Moba’s data folder) to someone else’s server: whoever has the key publishes as your site.']]}
]}
function codeText(el,s){s.split('\u0060').forEach((p,i)=>{if(!p)return;if(i%2){const c=document.createElement('code');c.textContent=p;el.appendChild(c)}else el.appendChild(document.createTextNode(p))})}
function showHelp(){const box=$('helpBox');if(box.dataset.l===LANG)return;box.dataset.l=LANG;box.textContent='';const en=LANG==='en';
 const top=mk('div','card');top.appendChild(mk('h2','',T('Pomoć','Help')));
 const intro=mk('div','muted',T('Opis svake funkcije Mobe, po karticama. Upiši reč da nađeš ono što ti treba.','A description of every Moba function, by tab. Type a word to find what you need.'));intro.style.cssText='font-size:14px;margin:-6px 0 12px';top.appendChild(intro);
 const row=mk('div','row');const q=document.createElement('input');q.type='search';q.id='helpQ';q.placeholder=T('Traži, npr. domen, lozinka, slike…','Search, e.g. domain, password, images…');q.style.flex='1';
 const tb=mk('button','ghost',T('Pokreni vodič','Start the guide'));tb.onclick=()=>tourStart();row.append(q,tb);top.appendChild(row);box.appendChild(top);
 const all=[];
 helpData().forEach(g=>{const c=mk('div','card help');const grp=document.createElement('details');grp.className='hgrp';const hd=mk('summary','helphd');hd.appendChild(mk('h2','',en?g.h[1]:g.h[0]));
  {const n=g.items.length,m=n%10,h=n%100;hd.appendChild(mk('span','muted hcount',n+(LANG==='en'?(n===1?' topic':' topics'):(m>=2&&m<=4&&(h<10||h>=20)?' teme':' tema'))))}
  if(g.tab){const go=mk('button','ghost sm',T('Otvori karticu','Open the tab'));go.onclick=e=>{e.preventDefault();e.stopPropagation();showTab(g.tab)};hd.appendChild(go)}grp.appendChild(hd);c.appendChild(grp);
  g.items.forEach(it=>{const d=document.createElement('details');const s=document.createElement('summary');s.textContent=en?it[1]:it[0];d.appendChild(s);
   const body=mk('div','helpbody');(en?it[3]:it[2]).split('\n').forEach(par=>{const p=document.createElement('p');codeText(p,par);body.appendChild(p)});d.appendChild(body);grp.appendChild(d);
   all.push({d,c,grp,k:((en?it[1]:it[0])+' '+(en?it[3]:it[2])).toLowerCase()})});
  box.appendChild(c)});
 q.oninput=()=>{const w=q.value.trim().toLowerCase();const shown=new Set();all.forEach(x=>{const ok=!w||x.k.includes(w);x.d.hidden=!ok;x.d.open=!!w&&ok;if(ok)shown.add(x.c)});all.forEach(x=>{x.c.hidden=!shown.has(x.c);x.grp.open=!!w&&shown.has(x.c)})}}
// The logo moves while Moba works; grey and still when Moba does not answer
// (closed, crashed) or is not connected to the gateway. The tab icon follows.
var MARK_ST=null;
function markState(st){if(st===MARK_ST)return;MARK_ST=st;const m=document.querySelector('.sn-brand .mark');if(!m)return;
 m.classList.toggle('down',!!st);{const d=$('tbDot');if(d)d.classList.toggle('down',!!st)}
 const tip=st==='off'?T('Moba ne odgovara','Moba is not responding'):st==='nogw'?T('Moba nije povezana sa kapijom','Moba is not connected to the gateway'):T('Moba radi','Moba is running');
 m.setAttribute('aria-label',tip);let t=m.querySelector('title');if(!t){t=document.createElementNS('http://www.w3.org/2000/svg','title');m.prepend(t)}t.textContent=tip;
 const base=((document.querySelector('#prod')||{}).dataset||{}).product||'Moba';document.title=st==='off'?base+' '+T('(ne radi)','(not running)'):base;
 const ic=document.querySelector('link[rel=icon]');if(ic){let x=m.outerHTML.replace(/<title>.*?<\/title>/,'').replace('<svg','<svg xmlns="http://www.w3.org/2000/svg"').replace(/class="[^"]*"/g,'').replace(/ aria-[a-z]+="[^"]*"/g,'');
  if(st)[['#1a2a5e','#7b808a'],['#6fa0f0','#b9bdc5'],['#9fc6ff','#d3d6db'],['#1f6fe5','#7b808a']].forEach(p=>{x=x.split(p[0]).join(p[1])});
  // a new <link> element: browsers do not always repaint the tab when only href changes back
  const n=document.createElement('link');n.rel='icon';n.type='image/svg+xml';n.href='data:image/svg+xml,'+encodeURIComponent(x);ic.replaceWith(n)}}
// ---------- Bookings (Rezervacije termina) ----------
var BK=null;
function bkDefault(){return{name:'termini',title:'',tz:Intl.DateTimeFormat().resolvedOptions().timeZone||'Europe/Belgrade',hours:[[],[[540,1020]],[[540,1020]],[[540,1020]],[[540,1020]],[[540,1020]],[]],slot_min:30,capacity:1,days_ahead:30,notice_min:60,closed:[]}}
async function loadBookings(){try{BK=await (await fetch('/api/bookings')).json();drawBookings()}catch(e){}}
function hm(m){return String(Math.floor(m/60)).padStart(2,'0')+':'+String(m%60).padStart(2,'0')}
function mins(v){const p=(v||'').split(':');return (+p[0])*60+(+p[1]||0)}
function sel(opts,val){const s=document.createElement('select');opts.forEach(o=>{const x=document.createElement('option');x.value=o[0];x.textContent=o[1];if(String(o[0])===String(val))x.selected=true;s.appendChild(x)});return s}
var BKOPEN=false;
function drawBookings(){const box=$('bkBox');box.textContent='';const c=JSON.parse(JSON.stringify((BK.cals&&BK.cals[0])||bkDefault()));const saved=!!(BK.cals&&BK.cals.length);
 // on top: the booked slots (or, before bookings are on, how to turn them on); every setting below, folded by default
 const top=mk('div','bktop'),det=document.createElement('details'),set=mk('div','');det.className='bkset';det.open=BKOPEN;det.ontoggle=()=>{BKOPEN=det.open};
 det.appendChild(mk('summary','',T('Podešavanja','Settings')));det.appendChild(set);box.append(top,det);
 if(!saved){top.appendChild(mk('h3','',T('Uključi zakazivanje termina preko sajta','Turn on booking through your site')));top.appendChild(mk('p','muted',T('Posetioci biraju slobodan termin u tvom radnom vremenu, a rezervacije stižu ovde. Podesi radno vreme i trajanje termina, pa klikni „Uključi rezervacije“.','Visitors pick a free slot within your working hours, and bookings arrive here. Set the working hours and the slot length, then click “Turn on bookings”.')));
  const go=mk('button','',T('Podesi termine','Set up the slots'));go.onclick=()=>{det.open=true;BKOPEN=true;det.scrollIntoView({behavior:'smooth',block:'start'})};top.appendChild(go)}
 else top.appendChild(mk('h3','',T('Zakazani termini','Booked slots')));

 const ti=document.createElement('input');ti.type='text';ti.placeholder=T('Naslov iznad termina (nije obavezno), npr. Zakaži šišanje','Title above the slots (optional), e.g. Book a haircut');ti.value=c.title||'';set.appendChild(ti);
 set.appendChild(mk('div','muted',T('Radno vreme:','Working hours:')));
 const g=mk('div','bkdays');const dn=T('ned,pon,uto,sre,čet,pet,sub','Sun,Mon,Tue,Wed,Thu,Fri,Sat').split(',');const rows=[];
 g.append(mk('span',''),mk('span','muted',T('od','from')),mk('span',''),mk('span','muted',T('do','to')),mk('span',''),mk('span','muted',T('pauza od (nije obavezno)','break from (optional)')),mk('span',''),mk('span','muted',T('do','to')));
 [1,2,3,4,5,6,0].forEach(d=>{const on=document.createElement('input');on.type='checkbox';const hs=c.hours[d]||[],first=hs[0],last=hs[hs.length-1];on.checked=!!first;
  const tm=v=>{const i=document.createElement('input');i.type='time';if(v!=null)i.value=hm(v);return i};
  const a=tm(first?first[0]:540),b=tm(last?last[1]:1020),pa=tm(hs.length>1?hs[0][1]:null),pb=tm(hs.length>1?hs[1][0]:null);
  const l=mk('label','',dn[d]);l.prepend(on);l.style.cssText='display:flex;gap:6px;align-items:center;margin:0';g.append(l,a,mk('span','muted','–'),b,mk('span',''),pa,mk('span','muted','–'),pb);rows.push({d,on,a,b,pa,pb})});set.appendChild(g);
 const slot=sel([[15,'15 min'],[20,'20 min'],[30,'30 min'],[45,'45 min'],[60,T('1 sat','1 hour')],[90,T('1,5 sat','1.5 hours')],[120,T('2 sata','2 hours')]],c.slot_min);
 const cap=document.createElement('input');cap.type='number';cap.min=1;cap.max=100;cap.value=c.capacity;cap.style.width='80px';
 const ahead=sel([[7,T('7 dana','7 days')],[14,T('14 dana','14 days')],[30,T('30 dana','30 days')],[60,T('60 dana','60 days')],[90,T('90 dana','90 days')],[180,T('180 dana','180 days')]],c.days_ahead);
 const notice=sel([[0,T('bilo kad','any time')],[60,T('1 sat ranije','1 hour before')],[120,T('2 sata ranije','2 hours before')],[240,T('4 sata ranije','4 hours before')],[1440,T('dan ranije','a day before')],[2880,T('2 dana ranije','2 days before')]],c.notice_min);
 const r1=mk('div','autorow');r1.append(mk('span','',T('Termin traje','A slot lasts')),slot,mk('span','',T('mesta u terminu','places per slot')),cap);set.appendChild(r1);
 const r2=mk('div','autorow');r2.append(mk('span','',T('Rezervacije unapred','Book ahead')),ahead,mk('span','',T('najkasnije','at the latest')),notice);set.appendChild(r2);
 set.appendChild(mk('div','muted',T('Neradni dani:','Days off:')));const chips=mk('div','');const closed=(c.closed||[]).slice();
 function drawChips(){chips.textContent='';closed.sort().forEach((d,i)=>{const ch=mk('span','bkchip',new Date(d+'T12:00:00').toLocaleDateString(LANG==='en'?'en-GB':'sr-Latn-RS'));const x=mk('button','','×');x.type='button';x.onclick=()=>{closed.splice(closed.indexOf(d),1);drawChips()};ch.appendChild(x);chips.appendChild(ch)})}drawChips();
 const cd=document.createElement('input');cd.type='date';const ca=mk('button','ghost sm',T('Dodaj','Add'));ca.onclick=()=>{if(cd.value&&!closed.includes(cd.value)){closed.push(cd.value);drawChips()}};const r3=mk('div','autorow');r3.append(cd,ca);set.append(chips,r3);
 const cml=mk('label','row');cml.style.cssText='margin-top:10px;font-size:14px';const cm=document.createElement('input');cm.type='checkbox';cm.checked=!!c.confirm_mail;cml.append(cm,document.createTextNode(T(' Pošalji posetiocu potvrdu mejlom (termin, kod i link za otkazivanje), preko tvog mejl naloga (Ovaj računar → „Mejl nalog i obaveštenja“)',' Email the visitor a confirmation (slot, code and cancel link), through your mail account (This computer → “Email account and notifications”)')));set.appendChild(cml);
 const rml=mk('label','row');rml.style.cssText='margin-top:6px;font-size:14px';const rm=document.createElement('input');rm.type='checkbox';rm.checked=!!c.remind_mail;rml.append(rm,document.createTextNode(T(' Pošalji posetiocu podsetnik mejlom dan pre termina (za termine zakazane bar dan ranije)',' Email the visitor a reminder the day before the slot (for slots booked at least a day earlier)')));set.appendChild(rml);
 const save=mk('button','',saved?T('Sačuvaj promene','Save changes'):T('Uključi rezervacije','Turn on bookings'));const msgE=mk('div','msg bkmsg');
 save.onclick=async()=>{const h=[[],[],[],[],[],[],[]];rows.forEach(r=>{if(r.on.checked)h[r.d]=[[mins(r.a.value),mins(r.b.value)]]});
  const nc={name:c.name,title:ti.value.trim(),tz:c.tz||bkDefault().tz,hours:h,slot_min:+slot.value,capacity:+cap.value,days_ahead:+ahead.value,notice_min:+notice.value,closed:closed.sort()};
  for(const r of rows){if(!r.on.checked||!r.pa.value||!r.pb.value)continue;const A=mins(r.a.value),B=mins(r.b.value),X=mins(r.pa.value),Y=mins(r.pb.value);
   if(!(A<X&&X<Y&&Y<B)){msgE.className='msg err';txt(msgE,T('Pauza mora biti unutar radnog vremena (od < pauza od < pauza do < do).','The break must be inside the working hours (from < break from < break to < to).'));return}nc.hours[r.d]=[[A,X],[Y,B]]}
  nc.confirm_mail=cm.checked;nc.remind_mail=rm.checked;
  save.disabled=true;msgE.className='msg';txt(msgE,T('Čuvam…','Saving…'));try{BK=await post('/api/bookings',{cal:nc});drawBookings();const m=$('bkBox').querySelector('.bkmsg');if(m){txt(m,T('Sačuvano. Rezervacije rade po novom rasporedu.','Saved. Bookings now follow the new schedule.'))}}catch(e){msgE.className='msg err';txt(msgE,e.message);save.disabled=false}};
 const sr=mk('div','');sr.style.marginTop='12px';sr.append(save);set.append(sr,msgE);
 if(saved){let path='/';try{const u=$('url').querySelector('a');if(u)path=new URL(u.href).pathname}catch(e){}
  const code='<div data-moba-termini="'+c.name+'"></div>\n<script src="'+path+'_book.js" defer><\/script>';
  set.appendChild(mk('div','',T('Kod za stranicu sajta na kojoj se zakazuje (ubaci ga, pa objavi sajt):','Code for the site page where people book (paste it in, then publish the site):'))).style.marginTop='14px';
  const ta=document.createElement('textarea');ta.readOnly=true;ta.rows=2;ta.value=code;ta.style.cssText='width:100%;font:13px ui-monospace,Menlo,monospace';const cp=mk('button','ghost sm',T('Kopiraj','Copy'));cp.onclick=async()=>{try{await navigator.clipboard.writeText(code);cp.textContent=T('Kopirano','Copied')}catch(e){ta.select()}};set.append(ta);
  const mp=mk('button','ghost sm',T('Napravi stranicu zakazi.html','Make the page zakazi.html'));const mpm=mk('div','msg');
  mp.onclick=async()=>{mp.disabled=true;try{const r=await post('/api/bookings',{make_page:c.name});mpm.className='msg';txt(mpm,T('Napravljena je stranica '+r.page+'. Dodaj link do nje u meni sajta (npr. <a href="zakazi.html">Zakaži termin</a>) i objavi sajt.','The page '+r.page+' is made. Add a link to it in the site menu (e.g. <a href="zakazi.html">Book a slot</a>) and publish the site.'))}catch(e){mpm.className='msg err';txt(mpm,e.message);mp.disabled=false}};
  const hr0=mk('div','autorow');hr0.append(cp,mp);set.append(hr0,mpm);
  const hd=document.createElement('details');hd.style.marginTop='10px';hd.appendChild(mk('summary','muted',T('Kako da dodam zakazivanje na sajt?','How do I add booking to my site?')));
  [T('1. Gore podesi radno vreme i klikni „Sačuvaj promene“ (prvi put „Uključi rezervacije“).','1. Set the working hours above and click “Save changes” (the first time “Turn on bookings”).'),
   T('2. Najlakše: „Napravi stranicu zakazi.html“ napravi gotovu stranicu u folderu sajta. Ili kopiraj dva reda koda iznad i ubaci ih u bilo koju svoju stranicu, tamo gde treba da stoje termini (npr. ispod naslova „Zakaži“).','2. Easiest: “Make the page zakazi.html” makes a ready page in the site folder. Or copy the two lines of code above into any of your pages, where the slots should be (e.g. under a “Book” heading).'),
   T('3. Dodaj link do te stranice u meni sajta, npr. <a href="zakazi.html">Zakaži termin</a>.','3. Add a link to that page in the site menu, e.g. <a href="zakazi.html">Book a slot</a>.'),
   T('4. Objavi sajt (kartica Sajt → Objavi). Posetioci tada vide slobodne termine i rezervišu; rezervacije stižu ovde i kao poruke.','4. Publish the site (Site tab → Publish). Visitors then see the free slots and book; bookings arrive here and as messages.'),
   T('Izgled: blok koristi font tvoje stranice; boju menjaš u svom CSS-u, npr. .mbk{--mbk-accent:#c2185b}. Na stranici sa lang="en" blok je na engleskom.','Look: the block uses your page’s font; change its colour in your CSS, e.g. .mbk{--mbk-accent:#c2185b}. On a page with lang="en" the block is in English.')].forEach(x=>{const p=mk('p','',x);p.style.cssText='margin:8px 0 0;font-size:14px';hd.appendChild(p)});set.appendChild(hd);
  // the owner takes a slot (a booking by phone)
  const ad=document.createElement('details');ad.style.marginTop='10px';ad.appendChild(mk('summary','muted',T('Upiši termin ručno (npr. zakazan telefonom)','Add a booking by hand (e.g. made by phone)')));
  const ar=mk('div','autorow');const dt=document.createElement('input');dt.type='datetime-local';dt.step=60;const an=document.createElement('input');an.type='text';an.placeholder=T('Ime','Name');const ap=document.createElement('input');ap.type='text';ap.placeholder=T('Telefon ili mejl','Phone or email');const ano=document.createElement('input');ano.type='text';ano.placeholder=T('Napomena','Note');
  [an,ap,ano].forEach(x=>x.style.width='160px');const ab=mk('button','sm',T('Zauzmi termin','Take the slot'));const am=mk('div','msg');
  ab.onclick=async()=>{if(!dt.value||!an.value.trim()){am.className='msg err';txt(am,T('Upiši datum, vreme i ime.','Enter the date, time and name.'));return}const t=Math.floor(new Date(dt.value).getTime()/1000);const v=ap.value.trim();
   try{BK=await post('/api/bookings',{add:{cal:c.name,t,name:an.value,phone:v.includes('@')?'':v,email:v.includes('@')?v:'',note:ano.value}});drawBookings()}catch(e){am.className='msg err';txt(am,e.message)}};
  ar.append(dt,an,ap,ano,ab);ad.append(mk('div','muted',T('Termin se zauzima na kapiji, pa ga niko na sajtu ne može dobiti. Podaci o osobi ostaju samo na ovom računaru. Vreme mora biti početak termina u radnom vremenu.','The slot is taken on the gateway, so nobody on the site can get it. The person’s details stay only on this computer. The time must be the start of a slot within working hours.')),ar,am);top.appendChild(ad);
  const bs=BK.bookings||[];
  if(!bs.length){top.insertBefore(mk('div','muted',T('Još nema rezervacija.','No bookings yet.')),ad);return}
  // 0.15.0: upcoming first, by time; a slot stays there until an hour after it
  // ends (someone may be late), then it goes to "Past slots", closed
  const slotMin=(BK.cals&&BK.cals[0]&&BK.cals[0].slot_min)||30,GRACE=60*60,nowS=Date.now()/1000;
  const endOf=b=>b.slot+slotMin*60,isPast=b=>endOf(b)+GRACE<nowS;
  const up=bs.filter(b=>!isPast(b)).sort((x,y)=>x.slot-y.slot),past=bs.filter(isPast).sort((x,y)=>y.slot-x.slot);
  const dayTag=t=>{const d=new Date(t*1000),n=new Date(),tm=new Date(n);tm.setDate(n.getDate()+1);return d.toDateString()===n.toDateString()?T('danas','today'):d.toDateString()===tm.toDateString()?T('sutra','tomorrow'):''};
  const table=(list,withTags)=>{const tb=document.createElement('table');tb.className='bk';const hr=document.createElement('tr');[T('Termin','Slot'),T('Ime','Name'),T('Kontakt','Contact'),T('Napomena','Note'),''].forEach(x=>hr.appendChild(mk('th','',x)));tb.appendChild(hr);
   list.forEach(b=>{const tr=document.createElement('tr');if(b.state)tr.className='off';const when=new Date(b.slot*1000).toLocaleString(LANG==='en'?'en-GB':'sr-Latn-RS',{weekday:'short',day:'numeric',month:'numeric',hour:'2-digit',minute:'2-digit'});
    const wt=mk('td','');wt.appendChild(document.createTextNode(when));
    if(withTags&&!b.state){let tag='',cls='';if(nowS>=b.slot&&nowS<endOf(b)){tag=T('u toku','now');cls='now'}else if(nowS>=endOf(b)){tag=T('prošao, čeka se do ','over, waiting until ')+new Date((endOf(b)+GRACE)*1000).toLocaleTimeString(LANG==='en'?'en-GB':'sr-Latn-RS',{hour:'2-digit',minute:'2-digit'});cls='late'}else tag=dayTag(b.slot);if(tag)wt.appendChild(mk('span','bktag '+cls,tag))}
    tr.appendChild(wt);[b.name+(b.by_owner?T(' (upisao si ručno)',' (added by you)'):''),[b.phone,b.email].filter(Boolean).join(', '),b.note||''].forEach(x=>tr.appendChild(mk('td','',x)));const last=document.createElement('td');
    if(b.state)last.appendChild(mk('span','muted',b.state==='kupac'?T('otkazao kupac','cancelled by the visitor'):T('otkazano','cancelled')));
    else if(b.slot*1000>Date.now()){const x=mk('button','ghost sm',T('Otkaži','Cancel'));x.onclick=async()=>{if(!await mAsk(T('Otkazati termin '+when+' ('+b.name+')? Termin se oslobađa. Javi se osobi sam (telefon ili mejl).','Cancel the booking '+when+' ('+b.name+')? The slot becomes free. Let the person know yourself (phone or email).'),T('Otkaži termin','Cancel booking')))return;try{BK=await post('/api/bookings',{cancel:b.id});drawBookings()}catch(e){await modal(e.message,{cancel:false})}};last.appendChild(x)}
    tr.appendChild(last);tb.appendChild(tr)});return tb};
  if(up.length)top.insertBefore(table(up,true),ad);else top.insertBefore(mk('div','muted',T('Nema predstojećih termina.','No upcoming bookings.')),ad);
  if(past.length){const dp=document.createElement('details');dp.className='bkpast';dp.appendChild(mk('summary','',T('Prošli termini ('+past.length+')','Past slots ('+past.length+')')));dp.appendChild(table(past,false));top.insertBefore(dp,ad)}}}
// one panel tab: a newly opened tab (e.g. a click on the tray icon) asks the older ones to close
(function(){if(!window.BroadcastChannel)return;const ch=new BroadcastChannel('moba-panel'),me=Math.random().toString(36).slice(2);
 const T2=(a,b)=>(document.documentElement.lang==='en'?b:a);
 function elsewhere(){if(document.getElementById('mobaElse'))return;const o=document.createElement('div');o.id='mobaElse';
  o.style.cssText='position:fixed;inset:0;z-index:100;background:rgba(16,27,59,.72);display:grid;place-items:center;padding:20px;font:16px/1.5 system-ui,sans-serif';
  const b=document.createElement('div');b.style.cssText='background:#fff;color:#141d38;border-radius:14px;padding:22px 24px;max-width:420px;text-align:center;box-shadow:0 20px 60px rgba(0,0,0,.3)';
  const p=document.createElement('p');p.style.margin='0 0 16px';p.textContent=T2('Moba je otvorena u drugoj kartici pregledača. Ovu karticu možeš da zatvoriš.','Moba is open in another browser tab. You can close this tab.');
  const u=document.createElement('button');u.textContent=T2('Koristi ovu karticu','Use this tab');u.style.cssText='background:#1f6fe5;color:#fff;border:0;border-radius:8px;padding:10px 18px;font:inherit;font-weight:600;cursor:pointer';
  u.onclick=()=>{ch.postMessage({t:'novi',id:me});o.remove();location.reload()};b.append(p,u);o.appendChild(b);document.body.appendChild(o)}
 ch.onmessage=e=>{const m=e.data||{};if(m.t==='novi'&&m.id!==me){window.close();setTimeout(elsewhere,400)}};
 // 0.22.0: only a really new tab announces itself; a tab that reloads (Moba restarted,
 // the language changed) stays what it was, so the newest tab does not get the question
 let fresh=true;try{fresh=!sessionStorage.getItem('moba-tab');sessionStorage.setItem('moba-tab','1')}catch(e){}
 if(fresh)ch.postMessage({t:'novi',id:me})})();
// ---- 0.10.29: new look, account menu, panel login ----
let lastAct=Date.now();['pointerdown','keydown','wheel','touchstart','mousemove'].forEach(e=>addEventListener(e,()=>{lastAct=Date.now()},{passive:true,capture:true}));
{const _f=window.fetch.bind(window);window.fetch=async(u,o)=>{o=Object.assign({},o||{});const h=new Headers(o.headers||{});h.set('X-Moba-Idle',String(Math.max(0,Math.floor((Date.now()-lastAct)/1000))));o.headers=h;
 const r=await _f(u,o);if(r.status===401&&r.headers.get('X-Moba-Login')){location.reload()}return r}}
const ICONS={
 build:'<rect x="3" y="3" width="18" height="5" rx="1"/><rect x="3" y="11" width="8" height="10" rx="1"/><rect x="14" y="11" width="7" height="4" rx="1"/><rect x="14" y="18" width="7" height="3" rx="1"/>',
 server:'<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/>',
 tag:'<path d="M3 12V4a1 1 0 0 1 1-1h8l9 9-9 9z"/><circle cx="8" cy="8" r="1.5"/>',
 up:'<path d="M12 16V4M7 9l5-5 5 5"/><path d="M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3"/>',
 lock:'<rect x="4" y="10" width="16" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>',
 hist:'<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5M12 7v5l3 2"/>',
 globe:'<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>',
 chart:'<path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/>',
 cal:'<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M3 10h18M8 3v4M16 3v4"/>',
 db:'<ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/>',
 eye:'<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
 mail:'<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/>',
 shield:'<path d="M12 3 4 6v6c0 5 3.5 8 8 9 4.5-1 8-4 8-9V6z"/>',
 form:'<rect x="4" y="3" width="16" height="18" rx="2"/><path d="M8 8h8M8 12h8M8 16h5"/>',
 users:'<circle cx="9" cy="8" r="3.5"/><path d="M2.5 20a6.5 6.5 0 0 1 13 0"/><path d="M16 4.5a3.5 3.5 0 0 1 0 7M21.5 20a6.5 6.5 0 0 0-4-6"/>',
 restore:'<path d="M3 12a9 9 0 1 0 3-6.7"/><path d="M3 4v5h5"/><path d="M12 8v4l3 2"/>',
 box:'<path d="M3 7l9-4 9 4v10l-9 4-9-4z"/><path d="M3 7l9 4 9-4M12 11v10"/>',
 list:'<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>',
 help:'<circle cx="12" cy="12" r="9"/><path d="M9.5 9a2.5 2.5 0 1 1 3.5 2.3c-.6.3-1 .9-1 1.6v.6M12 17h.01"/>',
 clock:'<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
 user:'<circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/>',
 out:'<path d="M15 4h4a1 1 0 0 1 1 1v14a1 1 0 0 1-1 1h-4M10 17l5-5-5-5M15 12H3"/>',
 swap:'<path d="M7 4 3 8l4 4M3 8h14M17 20l4-4-4-4M21 16H7"/>',
 plus:'<path d="M12 5v14M5 12h14"/>',
 msg:'<path d="M4 5h16v11H8l-4 4z"/>',
 home:'<path d="M3 11l9-7 9 7"/><path d="M5 10v10h14V10"/>',
 search:'<circle cx="11" cy="11" r="7"/><path d="M20 20l-3.5-3.5"/>',
 bag:'<path d="M6 7h12l-1 13H7z"/><path d="M9 7a3 3 0 0 1 6 0"/>',
 pc:'<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>',
 phone:'<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/>',
 share:'<circle cx="6" cy="12" r="2.5"/><circle cx="18" cy="6" r="2.5"/><circle cx="18" cy="18" r="2.5"/><path d="M8.2 10.9l7.6-3.8M8.2 13.1l7.6 3.8"/>',
 dot:'<circle cx="12" cy="12" r="4"/>'};
function icon(k){return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'+(ICONS[k]||ICONS.dot)+'</svg>'}
document.querySelectorAll('#nav button[data-ic]').forEach(b=>{b.insertAdjacentHTML('afterbegin',icon(b.dataset.ic));const l=b.querySelector('.nl');if(l)b.title=l.textContent});
const ICON_FOR=[['najčitanije','list'],['most read','list'],['odakle','globe'],['where visitors','globe'],['telefon','phone'],['phone','phone'],['google','search'],['poslednje poruke','msg'],['latest messages','msg'],['preporuke','list'],['advice','list'],['posete u poslednjih','chart'],['stanje','server'],['state','server'],['komšije','share'],['neighbours','share'],['stanje sajta','chart'],['site status','chart'],['vrati sajt','restore'],['restore a site','restore'],['oporavak','shield'],['recovery','shield'],['prijava na panel','lock'],['panel login','lock'],['rezervna','box'],['backup','box'],['kapij','server'],['gateway','server'],['imena','tag'],['name','tag'],['tvoj sajt','up'],['your site','up'],['pristup','lock'],['access','lock'],['istorij','hist'],['history','hist'],['domen','globe'],['domain','globe'],['statist','chart'],['visit','chart'],['poset','chart'],['kopij','server'],['cop','server'],['komšij','users'],['neighbour','users'],['rezervac','cal'],['booking','cal'],['predlo','eye'],['suggest','eye'],['uređivač','form'],['editor','form'],['pravila','shield'],['rules','shield'],['obavešten','mail'],['notification','mail'],['poruk','msg'],['message','msg'],['podac','db'],['data','db'],['kolekc','db'],['dnevnik','list'],['log','list'],['pomoć','help'],['help','help'],['zakaz','clock'],['schedul','clock'],['istič','clock'],['expir','clock']];
function decorate(root){(root||document).querySelectorAll('.card>h2:first-child').forEach(h=>{if(h.querySelector('.ico')||h.closest('.helphd'))return;const t=h.textContent.toLowerCase();const m=ICON_FOR.find(([k])=>t.includes(k));
 const s=document.createElement('span');s.className='ico';s.innerHTML=icon(m?m[1]:'dot');h.prepend(s)})}
new MutationObserver(()=>decorate()).observe(document.querySelector('main'),{childList:true,subtree:true});
function initials(n){n=(n||'').replace(/[^\p{L}\p{N} -]/gu,' ').trim();if(!n)return 'M';const p=n.split(/[ -]+/).filter(Boolean);return ((p[0]||'')[0]+(p.length>1?p[1][0]:(p[0][1]||''))).toUpperCase()}
function hello(){const h=new Date().getHours();return h<11?T('Dobro jutro','Good morning'):h<18?T('Dobar dan','Good afternoon'):T('Dobro veče','Good evening')}
let HOME=null,AUTH={enabled:false},HT={visits:'–',book:'–',copies:'–'};
// ---- 0.19.0: the overview (Pregled): the site, the numbers, the latest messages, advice, state ----
function goCard(tab,id){showTab(tab);const el=$(id);if(el)setTimeout(()=>el.scrollIntoView({behavior:'smooth',block:'start'}),50)}
function setTile(){} // kept for older calls
let OVS=null,OVT=0;
function buildHome(){if(HOME)return;const box=$('ovBox');HOME={};
 const h=mk('div','ovh');const ht=mk('div','');HOME.hi=mk('h2','','');HOME.sub=mk('p','','');ht.append(HOME.hi,HOME.sub);h.appendChild(ht);box.appendChild(h);
 const st=mk('div','card ovst');const l=mk('div','');HOME.u=mk('div','u');HOME.meta=mk('div','meta');HOME.hl=mk('div','ovchips');l.append(HOME.u,HOME.meta,HOME.hl);const ac=mk('div','acts');
 HOME.pub=mk('button','',T('Objavi sajt','Publish the site'));HOME.pub.type='button';HOME.pub.onclick=()=>{showTab('home');const b=$('pub');if(b){b.scrollIntoView({behavior:'smooth',block:'center'});b.focus()}};
 HOME.open=mk('button','ghost',T('Otvori sajt ↗','Open the site ↗'));HOME.open.type='button';
 HOME.rsn=mk('button','ghost',T('Vrati sajt sa drugog računara','Restore a site from another computer'));HOME.rsn.type='button';HOME.rsn.onclick=()=>goCard('pc','rsCard');
 ac.append(HOME.pub,HOME.open,HOME.rsn);st.append(l,ac);box.appendChild(st);
 const k=mk('div','ovk');HOME.k={};
 const tile=(id,lbl,go)=>{const c=mk('div','card');c.tabIndex=0;c.setAttribute('role','button');c.onclick=()=>go();c.onkeydown=e=>{if(e.key==='Enter')go()};const v=mk('div','v','–'),sub=mk('div','s','');c.append(mk('div','l',lbl),v,sub);k.appendChild(c);HOME.k[id]={c,v,sub};return c};
 tile('vis',T('Posete, 7 dana','Visits, 7 days'),()=>showTab('stats'));tile('todo',T('Za obradu','To do'),()=>showTab('msgs'));tile('book',T('Sledeći termin','Next booking'),()=>showTab('book'));tile('seo',T('Google i pretraga','Google and search'),()=>showTab('seo'));
 box.appendChild(k);
 // 0.19.1: one row under the numbers, so the whole overview fits on one screen
 const g1=mk('div','ovg3');const ch=mk('div','card');ch.appendChild(mk('h2','',T('Posete, 30 dana','Visits, 30 days')));HOME.chart=mk('div','ovch');ch.appendChild(HOME.chart);
 const ms=mk('div','card');ms.appendChild(mk('h2','',T('Poslednje poruke','Latest messages')));HOME.msgs=mk('div','ovl');ms.appendChild(HOME.msgs);
 const rc=mk('div','card');rc.appendChild(mk('h2','',T('Preporuke','Advice')));HOME.rec=mk('div','ovl');rc.appendChild(HOME.rec);
 const nw=mk('div','card');nw.appendChild(mk('h2','',T('Novosti za Mobu','News for Moba')));HOME.news=mk('div','ovl ovn');nw.appendChild(HOME.news);g1.append(ch,ms,rc,nw);box.appendChild(g1);
 addEventListener('resize',()=>{if(HOME.days&&!$('t-over').hidden)ovChart(HOME.days)});setInterval(()=>{if(!$('t-over').hidden)loadOver()},5*60*1000)}
function homeTiles(){loadOver()}
// 0.26.0: news for Moba: the version (and the update) on top, then what new versions bring
function updLine(s,up){const v=s.version,a=up&&up.auto;up=up||{};
 if(up.done)return['✓','ok',T('Moba je nadograđena na ','Moba was updated to ')+v,T('Ranije: ','Before: ')+up.done,null];
 if(up.state==='dostupna'||up.state==='preuzimam'||up.state==='spremna')return['up','info',T('Stiže Moba ','Moba ')+up.latest+T('',' is coming'),up.state!=='dostupna'?T('Preuzima se i proverava…','Downloading and checking…'):a?T('Nadograđuje se sama noću ili pri sledećem paljenju računara.','It updates itself at night or the next time the computer is turned on.'):T('Klikni da nadogradiš sada.','Click to update now.'),a||up.state!=='dostupna'?()=>goCard('pc','updCard'):updNow];
 if(up.state==='greska')return['!','warn',T('Nadogradnja nije uspela','The update did not work'),up.err||'',()=>goCard('pc','updCard')];
 if(up.state==='vracena')return['!','warn',T('Moba ','Moba ')+up.latest+T(' je vraćena na ',' went back to ')+v,T('Nova verzija se nije pokrenula kako treba; pokušaće ponovo sutra.','The new version did not start properly; it tries again tomorrow.'),()=>goCard('pc','updCard')];
 if(s.latest&&up.state&&up.state!=='bez-kljuca')return['up','info',T('Stigla je Moba ','Moba ')+s.latest+T('',' is out'),T('Klikni da se Moba sama nadogradi.','Click and Moba updates itself.'),updNow];
 if(s.latest&&s.download)return['up','info',T('Stigla je Moba ','Moba ')+s.latest+T('',' is out'),T('Preuzmi je i pokreni; ova se sama zatvori.','Download and start it; this one closes by itself.'),()=>window.open(s.download,'_blank','noopener')];
 return['✓','ok','Moba '+v,up.state==='najnovija'?(a?T('Najnovija verzija · nadograđuje se sama','The newest version · updates itself'):T('Najnovija verzija','The newest version')):T('Verzija na ovom računaru','The version on this computer'),()=>goCard('pc','updCard')]}
function ovNews(s,up,nws){if(!HOME||!HOME.news)return;const box=HOME.news;box.textContent='';const l=updLine(s,up);ovRow(box,l[0],l[1],l[2],l[3],'',l[4]);
 const list=Array.isArray(nws)?nws:[],vs=list.filter(x=>x&&x.v&&newer(x.v,s.version)),show=(vs.length?vs:list).slice(0,4),gw=(s.settings.gateway||'').replace(/\/$/,'');
 show.forEach(x=>{const r=ovRow(box,vs.length?'up':'dot',vs.length?'info':'ok',LANG==='en'?x.en:x.sr,LANG==='en'?x.ent:x.srt,'',gw?()=>window.open(gw+(LANG==='en'?'/en/news.html':'/vesti.html')+'#v'+x.v.replace(/\./g,'-'),'_blank','noopener'):null);r.title=LANG==='en'?x.ent:x.srt});
 if(!list.length&&!nws)box.appendChild(mk('div','empty',T('Novosti sada nisu dostupne.','The news is not available now.')))}
function newer(a,b){const x=String(a).split('.').map(Number),y=String(b).split('.').map(Number);for(let i=0;i<3;i++){if((x[i]||0)!==(y[i]||0))return(x[i]||0)>(y[i]||0)}return false}
async function updNow(){if(!await mAsk(T('Preuzeti i postaviti novu verziju Mobe sada? Moba se zatvori i ponovo otvori za oko minut; sajt za to vreme prikazuju komšije i kapija.','Download and put the new version of Moba in place now? Moba closes and opens again in about a minute; meanwhile neighbours and the gateway show the site.'),T('Nadogradi','Update')))return;try{await post('/api/nadogradnja',{now:true});mTell(T('Nadogradnja je počela. Panel se sam vraća kad se nova Moba pokrene.','The update has started. The panel comes back by itself when the new Moba starts.'))}catch(e){mTell(e.message)}}
// 0.29.0: macOS and Linux have no icon by the clock: start with the computer and closing are here
async function drawProg(){const c=$('pcProg');if(!c)return;let s=null;try{const x=await fetch('/api/racunar');if(x.ok)s=await x.json()}catch(e){}if(!s||s.os==='windows'){c.hidden=true;return}c.hidden=false;c.textContent='';
 const mac=s.os==='darwin';c.appendChild(mk('h2','',T('Moba na ovom računaru','Moba on this computer')));
 c.appendChild(mk('div','muted',T('Moba radi u pozadini i kad zatvoriš ovaj panel. Panel ponovo otvaraš '+(mac?'dvoklikom na Mobu u Aplikacijama.':'iz menija aplikacija ili pokretanjem programa.')+' Dok je Moba zatvorena ili je računar ugašen, sajt prikazuju kapija i komšije.','Moba runs in the background also when you close this panel. You open the panel again '+(mac?'by double-clicking Moba in Applications.':'from the applications menu or by starting the program.')+' While Moba is closed or the computer is off, the gateway and neighbours show the site.')));
 if(s.translocated){const m=mk('div','msg err');txt(m,T('Moba je pokrenuta iz Preuzimanja. Prevuci Moba.app u folder Aplikacije (Applications) i otvori je odande: tek tada može da se pokreće sa računarom i da se sama nadograđuje.','Moba was started from Downloads. Drag Moba.app to the Applications folder and open it from there: only then can it start with the computer and update itself.'));c.appendChild(m)}
 const lb=mk('label','row');lb.style.cssText='gap:10px;margin:12px 0;align-items:center';const cb=document.createElement('input');cb.type='checkbox';cb.checked=!!s.autostart;cb.disabled=!!s.translocated;
 cb.onchange=async()=>{try{await post('/api/racunar',{autostart:cb.checked})}catch(e){mTell(e.message)}drawProg()};lb.append(cb,mk('span','',T('Pokreni Mobu sa računarom','Start Moba with the computer')));c.appendChild(lb);
 const q=mk('button','ghost sm danger',T('Zatvori Mobu','Close Moba'));q.onclick=async()=>{if(!await mAsk(T('Zatvoriti Mobu? Sajt i dalje prikazuju kapija i komšije, a poruke čekaju na kapiji dok je ponovo ne otvoriš.','Close Moba? The gateway and neighbours keep showing the site, and messages wait at the gateway until you open it again.'),T('Zatvori','Close')))return;try{await post('/api/racunar',{quit:true});document.body.textContent='';const m=mk('div','msg');m.style.margin='40px';txt(m,T('Moba je zatvorena. Ponovo je otvoriš '+(mac?'iz Aplikacija.':'iz menija aplikacija ili pokretanjem programa.'),'Moba is closed. Open it again '+(mac?'from Applications.':'from the applications menu or by starting the program.')));document.body.appendChild(m)}catch(e){mTell(e.message)}};c.appendChild(q)}
async function drawUpd(){const c=$('updCard');if(!c)return;let up=null;try{const x=await fetch('/api/nadogradnja');if(x.ok)up=await x.json()}catch(e){}if(!up)return;const s=OVS;c.textContent='';
 c.appendChild(mk('h2','',T('Nadogradnja Mobe','Updating Moba')));
 c.appendChild(mk('div','muted',T('Moba sama preuzme novu verziju, proveri da ju je potpisao izdavač i postavi je noću, ili pri paljenju računara ako je bio ugašen. Prethodna verzija ostaje sačuvana i vraća se ako nova ne radi.','Moba downloads a new version by itself, checks that the publisher signed it and puts it in place at night, or when the computer is turned on if it was off. The previous version is kept and comes back if the new one does not work.')));
 {const p=mk('div','muted');p.style.marginTop='6px';const a=document.createElement('a');a.href='https://github.com/Janja76/mobaweb';a.target='_blank';a.rel='noopener';a.textContent='GitHub';p.append(T('Kod Mobe je javan (licenca FSL-1.1-ALv2): ','Moba’s code is public (license FSL-1.1-ALv2): '),a);c.appendChild(p)}
 const lb=mk('label','row');lb.style.cssText='gap:10px;margin:12px 0;align-items:center';const cb=document.createElement('input');cb.type='checkbox';cb.checked=!!up.auto;cb.onchange=async()=>{try{await post('/api/settings',{auto_update:cb.checked});drawUpd()}catch(e){mTell(e.message)}};lb.append(cb,mk('span','',T('Nadograđuj automatski','Update automatically')));c.appendChild(lb);
 const l=s?updLine(s,up):null;if(l){const m=mk('div','msg'+(l[1]==='warn'?' err':''));txt(m,l[2]+(l[3]?' · '+l[3]:''));c.appendChild(m)}
 if(up.state==='bez-kljuca')c.appendChild(mk('div','muted',T('Ova verzija Mobe još ne zna ključ izdavača, pa se nova preuzima ručno (obaveštenje na Pregledu).','This version of Moba does not know the publisher’s key yet, so a new one is downloaded by hand (a notice on the Overview).')));
 else{const b=mk('button','ghost sm',up.state==='dostupna'?T('Nadogradi sada','Update now'):T('Proveri sada','Check now'));b.onclick=async()=>{if(up.state==='dostupna')return updNow();b.disabled=true;try{await post('/api/nadogradnja',{now:true})}catch(e){}setTimeout(drawUpd,4000)};c.appendChild(b)}}
function ovRow(box,ic,cls,title,sub,right,go){const b=mk('button','it');b.type='button';const i=mk('span','rc '+cls);if(ICONS[ic])i.innerHTML=icon(ic);else i.textContent=ic;const t=mk('div','');t.append(mk('div','t',title),mk('div','pv',sub||''));b.append(i,t,mk('div','w',right||''));if(go)b.onclick=go;else b.disabled=true;box.appendChild(b);return b}
function spark(vals,col){const W=200,H=30,max=Math.max(1,...vals),min=Math.min(...vals);const ns='http://www.w3.org/2000/svg',s=document.createElementNS(ns,'svg');s.setAttribute('class','sp');s.setAttribute('viewBox','0 0 '+W+' '+H);s.setAttribute('preserveAspectRatio','none');s.setAttribute('aria-hidden','true');const p=document.createElementNS(ns,'path');
 p.setAttribute('d',vals.map((v,i)=>(i?'L':'M')+(i*W/Math.max(1,vals.length-1)).toFixed(1)+' '+(H-2-(v-min)/((max-min)||1)*(H-4)).toFixed(1)).join(' '));p.setAttribute('fill','none');p.setAttribute('stroke',col);p.setAttribute('stroke-width','2');p.setAttribute('vector-effect','non-scaling-stroke');s.appendChild(p);return s}
function ovChart(days){const box=HOME.chart;box.textContent='';const W=box.clientWidth||600,H=box.clientHeight||220,pl=36,pb=22,pt=8,iw=W-pl-8,ih=H-pb-pt;const v=days.map(d=>d.views);
 const mx=Math.max(4,...v);const step=Math.pow(10,Math.floor(Math.log10(mx)));let top=Math.ceil(mx/step)*step;if(top/step<3)top=Math.ceil(mx/(step/2))*(step/2);
 const x=i=>pl+i*(iw/Math.max(1,v.length-1)),y=n=>pt+ih-(n/top)*ih;let s='';
 for(let g=0;g<=4;g++){const n=Math.round(top*g/4);s+='<line x1="'+pl+'" x2="'+(W-8)+'" y1="'+y(n)+'" y2="'+y(n)+'" stroke="#eceef6"/><text x="'+(pl-8)+'" y="'+(y(n)+4)+'" text-anchor="end">'+n+'</text>'}
 [0,Math.round((v.length-1)/2),v.length-1].forEach((i,j)=>{if(!days[i])return;const d=new Date(days[i].day+'T12:00:00');s+='<text x="'+x(i)+'" y="'+(H-4)+'" text-anchor="'+(j===0?'start':j===2?'end':'middle')+'">'+d.getDate()+'. '+(d.getMonth()+1)+'.</text>'});
 const path=v.map((n,i)=>(i?'L':'M')+x(i).toFixed(1)+' '+y(n).toFixed(1)).join(' ');
 if(v.length){s+='<path d="'+path+' L'+x(v.length-1)+' '+y(0)+' L'+x(0)+' '+y(0)+'Z" fill="#4b3fd1" opacity=".07"/><path d="'+path+'" fill="none" stroke="#4b3fd1" stroke-width="2" stroke-linejoin="round"/>'}
 s+='<line class="cx" y1="'+pt+'" y2="'+(pt+ih)+'" stroke="#d9dbea" opacity="0"/><circle class="cd" r="4" fill="#4b3fd1" stroke="#fff" stroke-width="2" opacity="0"/>';
 box.innerHTML='<svg viewBox="0 0 '+W+' '+H+'" role="img" aria-label="'+T('Posete po danima','Visits per day')+'">'+s+'</svg>';const tip=mk('div','ovtip');box.appendChild(tip);
 box.onmousemove=e=>{if(!v.length)return;const r=box.getBoundingClientRect();let i=Math.round((e.clientX-r.left-pl)/(iw/Math.max(1,v.length-1)));i=Math.max(0,Math.min(v.length-1,i));const c=box.querySelector('.cx'),d=box.querySelector('.cd');
  c.setAttribute('x1',x(i));c.setAttribute('x2',x(i));c.setAttribute('opacity',1);d.setAttribute('cx',x(i));d.setAttribute('cy',y(v[i]));d.setAttribute('opacity',1);const dd=new Date(days[i].day+'T12:00:00');
  tip.textContent=dd.toLocaleDateString(LANG==='en'?'en-GB':'sr-Latn-RS',{weekday:'short',day:'numeric',month:'numeric'})+' · '+v[i]+T(' poseta',' visits');tip.style.left=x(i)+'px';tip.style.top=y(v[i])+'px';tip.style.opacity=1};
 box.onmouseleave=()=>{box.querySelectorAll('.cx,.cd').forEach(e=>e.setAttribute('opacity',0));tip.style.opacity=0}}
async function loadOver(){buildHome();const s=OVS;if(!s)return;OVT=Date.now();
 const [st,mr,bk,seo,up,nws]=await Promise.all(['/api/stats','/api/messages','/api/bookings','/api/seo','/api/nadogradnja','/api/novosti'].map(u=>fetch(u).then(x=>x.ok?x.json():null).catch(()=>null)));ovNews(s,up,nws);
 // visits
 {const d=(st&&st.days)||[],k=HOME.k.vis;HOME.days=d.slice(-30);const w=d.slice(-7).reduce((a,x)=>a+x.views,0),pw=d.slice(-14,-7).reduce((a,x)=>a+x.views,0);k.v.textContent=st?w.toLocaleString('sr-Latn-RS'):'–';
  k.sub.textContent=!st?T('statistika nije dostupna','statistics not available'):pw?((w>=pw?'▲ ':'▼ ')+Math.abs(Math.round(100*(w-pw)/pw))+T('% u odnosu na prošlu nedelju','% compared with last week')):T('prva nedelja','first week');
  const old=k.c.querySelector('svg.sp');if(old)old.remove();if(d.length>1)k.c.appendChild(spark(d.slice(-14).map(x=>x.views),'#4b3fd1'));ovChart(HOME.days)}
 // messages to do and the latest
 {const all=((mr&&mr.messages)||[]).filter(m=>!m.spam&&!m.booking),todo=all.filter(m=>mTodo(m)),ord=todo.filter(m=>m.order).length,k=HOME.k.todo;k.v.textContent=mr?String(todo.length):'–';
  k.sub.textContent=mr?(todo.length?T('poruke: '+(todo.length-ord)+' · porudžbine: '+ord,'messages: '+(todo.length-ord)+' · orders: '+ord):T('sve je obrađeno','nothing to do')):'';
  HOME.msgs.textContent='';const last=all.slice().sort((a,b)=>b.time-a.time).slice(0,4);
  if(!last.length)HOME.msgs.appendChild(mk('div','empty',T('Još nema poruka sa sajta.','No messages from the site yet.')));
  last.forEach(m=>{const who=mField(m,WHO)||T('Bez imena','No name');const b=mk('button','it');b.type='button';b.append(mk('span','av',initials(who)));const t=mk('div','');const tt=mk('div','t'+(m.read?'':' new'),who);tt.appendChild(mk('small','',m.order?T('Porudžbina','Order'):formName(m.form)));
   t.append(tt,mk('div','pv',mField(m,LONGF)||Object.keys(m.fields).filter(x=>!WHO.includes(x)).map(x=>m.fields[x].join(', ')).filter(Boolean).join(' · ')));b.append(t,mk('div','w',mWhen(m.time)));b.onclick=()=>{OPENM.add(m.id);MSGF='all';showTab('msgs')};HOME.msgs.appendChild(b)});
  const k2=HOME.k.book,now=Date.now()/1000,up=((bk&&bk.bookings)||[]).filter(x=>x.slot>now&&!x.state).sort((a,b)=>a.slot-b.slot);
  if(up.length){const d=new Date(up[0].slot*1000),td=new Date(),tm=new Date(Date.now()+864e5),hm=d.toLocaleTimeString('sr-Latn-RS',{hour:'2-digit',minute:'2-digit'});k2.v.style.fontSize='21px';
   k2.v.textContent=(d.toDateString()===td.toDateString()?T('danas ','today '):d.toDateString()===tm.toDateString()?T('sutra ','tomorrow '):d.toLocaleDateString(LANG==='en'?'en-GB':'sr-Latn-RS',{weekday:'short',day:'numeric',month:'numeric'})+' ')+hm;
   const f=up[0].fields||{},nk=Object.keys(f).find(x=>/ime|name/i.test(x));k2.sub.textContent=(up[0].name||(nk?(f[nk]||[''])[0]:'')||up[0].label||'')+(up.length>1?T(' · još '+(up.length-1),' · '+(up.length-1)+' more'):'')}
  else{k2.v.style.fontSize='';k2.v.textContent='–';k2.sub.textContent=T('nema zakazanih termina','no upcoming bookings')}}
 // SEO
 {const k=HOME.k.seo,rep=seo&&seo.report;if(rep){k.v.textContent='';k.v.append(document.createTextNode(String(rep.score)),mk('small','','/100'));const n=(rep.top||[]).length;k.sub.textContent=(n?T('preporuka: '+n,'advice: '+n):T('sve je u redu','all is well'))+((st&&st.search_total)?T(' · iz pretrage: '+st.search_total,' · from search: '+st.search_total):'')}else{k.v.textContent='–';k.sub.textContent=T('izaberi folder sajta','choose the site folder')}}
 // advice
 {HOME.rec.textContent='';let n=0;const add=(...a)=>{n++;ovRow(HOME.rec,...a)};
  if(s.account&&s.account.need_user&&!s.account.user_by)add('!','warn',T('Otvori nalog i potvrdi mejl','Open an account and confirm the e-mail'),T('Bez toga kapija ne pušta objavu ni izbor imena.','Until then the gateway does not allow publishing or choosing a name.'),'',()=>goCard('home','regBox'));
  if(!s.own)add('up','info',T('Objavi sajt','Publish the site'),T('Izaberi ime i folder sa sajtom, pa klikni Objavi.','Choose a name and the site folder, then click Publish.'),'',()=>showTab('home'));
  if(s.own&&!s.settings.last_backup)add('!','warn',T('Napravi rezervnu kopiju','Make a backup'),T('Ako ovaj računar otkaže, bez kopije gubiš ime sajta i podatke.','If this computer fails, without a backup you lose the site name and the data.'),'',()=>goCard('pc','bkCard'));
  const top=seo&&seo.report&&(seo.report.top||[])[0];if(top)add(top.level==='vazno'?'!':'i',top.level==='vazno'?'warn':'info',seoTxt(top.code,0,top.n,true),T('Google i pretraga: klik pokazuje zašto i kako.','Google and search: a click shows why and how.'),'',()=>showTab('seo'));
  if(s.own&&!s.settings.domain)add('globe','info',T('Sajt na tvom domenu','The site on your own domain'),T('Npr. www.mojafirma.rs, sa https sertifikatom koji se pravi sam.','E.g. www.mycompany.rs, with an https certificate made by itself.'),'',()=>showTab('domain'));
  if(!n)ovRow(HOME.rec,'✓','ok',T('Sve je podešeno','Everything is set up'),T('Nema ničeg što treba uraditi.','Nothing needs doing.'),'',null)}
 // state: small marks in the site card
 {HOME.hl.textContent='';const chip=(ok,label,title,go)=>{const c=mk('button','ovchip '+(ok?'ok':'warn'));c.type='button';c.append(mk('i','',ok?'✓':'!'),document.createTextNode(label));c.title=title||'';c.onclick=go;HOME.hl.appendChild(c)};
  chip(s.connected,s.connected?T('Kapija','Gateway'):T('Kapija nije povezana','Gateway not connected'),s.connected?(s.settings.gateway||'').replace(/^https?:\/\//,''):T('Sajt prikazuju komšije ili kapija iz svoje kopije.','Neighbours or the gateway show the site from their copy.'),()=>goCard('home','gwCard'));
  chip(!!s.settings.last_backup,s.settings.last_backup?T('Rezervna kopija ','Backup ')+new Date(s.settings.last_backup*1000).toLocaleDateString('sr-Latn-RS'):T('Nema rezervne kopije','No backup'),'',()=>goCard('pc','bkCard'));
  const on=((st&&st.copies)||[]).filter(c=>c.online).length;chip(on>0,T('Kopije kod komšija: ','Copies at neighbours: ')+on,T('Koliko kopija sajta je sada na mreži','How many copies of the site are online now'),()=>showTab('mesh'));
  const a=s.account,max=a&&(a.max_mb||a.trial_mb),kb=s.own?s.own.kb:0;if(max){const pc=Math.round(100*kb/1024/max);chip(pc<90,T('Prostor ','Space ')+pc+'%',(kb/1024).toLocaleString('sr-Latn-RS',{maximumFractionDigits:1})+' MB '+T('od ','of ')+max+' MB',()=>showTab('home'))}}}
function homeUpd(s){buildHome();OVS=s;const nm=s.settings.name||'';HOME.hi.textContent=hello()+(nm?', '+nm:'');
 HOME.sub.textContent=new Date().toLocaleDateString(LANG==='en'?'en-GB':'sr-Latn-RS',{weekday:'long',day:'numeric',month:'long'})+T(' · tvoj sajt, poruke, rezervacije i statistika na jednom mestu',' · your site, messages, bookings and statistics in one place');
 HOME.u.textContent='';if(s.url){const a=document.createElement('a');a.href=s.url;a.target='_blank';a.rel='noopener';a.textContent=s.url.replace(/^https?:\/\//,'').replace(/\/$/,'');HOME.u.appendChild(a)}else HOME.u.appendChild(document.createTextNode(T('Adresa će se pojaviti kad se Moba poveže sa kapijom','The address appears when Moba connects to the gateway')));
 HOME.u.appendChild(mk('span','pill '+(s.connected&&s.own?'ok':s.own?'offline':'old'),s.connected&&s.own?T('● Na mreži','● Online'):s.own?T('Moba nije povezana','Moba is not connected'):T('Nije objavljen','Not published')));
 HOME.meta.textContent='';const mt=(a,b)=>{const x=mk('span','',a);if(b)x.appendChild(mk('b','',b));HOME.meta.appendChild(x)};
 if(s.own)mt(T('Objavljeno ','Published '),new Date(s.own.version/1e6).toLocaleString('sr-Latn-RS',{day:'numeric',month:'numeric',year:'numeric',hour:'2-digit',minute:'2-digit'}));
 if(s.settings.site_dir)mt(T('Folder ','Folder '),s.settings.site_dir);if(s.own)mt('',s.own.files+T(' fajlova · ',' files · ')+s.own.kb+' KB');
 if(s.account&&s.account.until)mt(T('Nalog važi do ','Account valid until '),new Date(s.account.until*1000).toLocaleDateString('sr-Latn-RS'));
 HOME.open.hidden=!s.url||!s.own;HOME.open.onclick=()=>window.open(s.url,'_blank','noopener');HOME.rsn.hidden=!!s.own;HOME.pub.textContent=s.own?T('Objavi ponovo','Publish again'):T('Objavi sajt','Publish the site');
 txt($('crSite'),nm||s.site);txt($('snVer'),'v'+s.version);
 txt($('navBook'),s.unread_book?String(s.unread_book):'');drawAcct(s);
 if(Date.now()-OVT>60000&&!$('t-over').hidden)loadOver()}
let ACCT_K='',SITES=[],SMAX=5;
async function loadSites(){try{const r=await (await fetch('/api/sajtovi')).json();SITES=r.sites||[];SMAX=r.max||5}catch(e){}}
async function addSite(){if(!confirm(T('Napraviti nov sajt u ovoj Mobi?\n\nNov sajt dobija svoj ključ, svoje ime i svoj folder sa fajlovima, i radi zajedno sa ostalima. Sam se poveže sa istim nalogom kao prvi sajt (bez nove prijave): na nalogu može do 5 sajtova. Probni period dobija onoliko sajtova koliko dozvoljavaju pravila kapije; ostale odobrava operater kapije.','Make a new site in this Moba?\n\nA new site gets its own key, its own name and its own folder of files, and runs together with the others. It joins the same account as the first site by itself (no new sign-in): an account holds up to 5 sites. As many sites get a trial as the gateway’s rules allow; the operator of the gateway approves the others.')))return;
 try{await post('/api/sajtovi/novi',{});location.reload()}catch(e){alert(e.message)}}
async function removeSite(s){const nm=s.settings.name||s.site;
 if(!await mAsk(T('Ukloniti sajt „'+nm+'“ iz ove Mobe?\n\nKapija ga briše za stalno: sajt nestaje sa mreže, ime „'+nm+'“ se oslobađa, sajt se skida sa tvog naloga na sajtu, a brišu se i njegova statistika, kopija za oporavak, poruke koje čekaju na kapiji i sopstveni domen. Odobrenje, ako ga je imao, ne prelazi na nov sajt.\n\nNa ovom računaru folder sa stranicama ostaje netaknut, a podaci sajta (poruke, porudžbine, podaci) se premeštaju u folder „uklonjeni“ u podacima Mobe. Ako ti trebaju, prvo napravi rezervnu kopiju ovog sajta.\n\nMoba se zatim ponovo pokreće, bez ovog sajta.','Remove the site “'+nm+'” from this Moba?\n\nThe gateway deletes it for good: the site goes off the network, the name “'+nm+'” is freed, the site leaves your account on the site, and its statistics, recovery copy, messages waiting at the gateway and own domain are deleted too. An approval, if it had one, does not pass to a new site.\n\nOn this computer the folder with pages stays untouched, and the site’s data (messages, orders, data) moves to the “uklonjeni” folder in Moba’s data. If you need it, make a backup of this site first.\n\nMoba then restarts, without this site.'),T('Ukloni sajt','Remove the site')))return;
 let r;try{r=await post('/api/sajtovi/ukloni',{site:s.site})}catch(e){alert(e.message);return}
 const ov=mk('div','warn',T('Sajt je uklonjen. Moba se ponovo pokreće…','The site is removed. Moba is restarting…'));ov.style.cssText='position:fixed;left:50%;top:40%;transform:translate(-50%,-50%);z-index:99;padding:18px 22px;box-shadow:0 18px 50px rgba(8,14,35,.3)';document.body.appendChild(ov);
 let n=0;const t=setInterval(async()=>{n++;try{const x=await fetch('/api/status');if(x.ok){const st=await x.json();if(st.boot&&st.boot!==r.boot){clearInterval(t);location.reload();return}if(st.restart_err||n>=40){clearInterval(t);ov.textContent=T('Sajt je uklonjen, ali Moba se nije sama ponovo pokrenula. Zatvori je (ikonica pored sata → Zatvori) i pokreni ponovo.','The site is removed, but Moba did not restart by itself. Close it (icon by the clock → Exit) and start it again.')}}}catch(e){}if(n>120)clearInterval(t)},1000)}
function drawAcct(s){const nm=s.settings.name||'',k=nm+'|'+s.site+'|'+AUTH.enabled+'|'+AUTH.totp+'|'+LANG+'|'+JSON.stringify(SITES);if(k===ACCT_K)return;ACCT_K=k;const box=$('acct');const wasOpen=!!box.querySelector('.acctMenu:not([hidden])');box.textContent='';
 const b=mk('button','');b.type='button';b.setAttribute('aria-haspopup','menu');b.setAttribute('aria-expanded','false');b.append(mk('span','av',initials(nm||'Moba')),mk('span','',nm||'Moba'),mk('span','','▾'));
 const m=mk('div','acctMenu');m.setAttribute('role','menu');m.hidden=true;
 const ah=mk('div','ah');const t=mk('div','');t.append(mk('b','',nm||T('Tvoj sajt','Your site')),mk('span','','ID: '+s.site));ah.append(mk('span','av lg',initials(nm||'Moba')),t);m.appendChild(ah);
 const item=(ic,l,f,cls)=>{const x=mk('button',cls||'');x.type='button';x.setAttribute('role','menuitem');x.innerHTML=icon(ic);x.appendChild(document.createTextNode(l));x.onclick=()=>{close();f()};m.appendChild(x);return x};
 // more sites in one Moba (0.13.33): each is online; this switches which one the panel shows;
 // 0.19.1: right under the current site, the others with a switch sign on the right
 if(SITES.length){m.appendChild(mk('div','sitesH',T('Sajtovi u ovoj Mobi','Sites in this Moba')));
  SITES.forEach((x,i)=>{const it=item(x.current?'dot':'globe',(x.name||T('Sajt '+(i+1)+' (još bez imena)','Site '+(i+1)+' (no name yet)'))+(x.online?'':T(' · van mreže',' · offline')),async()=>{if(x.current)return;try{await post('/api/sajtovi/izaberi',{site:x.site});location.reload()}catch(e){alert(e.message)}},'site'+(x.current?' cur':''));if(x.current)it.setAttribute('aria-current','true');else{const g=mk('span','go');g.innerHTML=icon('swap');it.appendChild(g);it.title=T('Pređi na ovaj sajt','Switch to this site')}})}
 if(SITES.length<SMAX){const sw=mk('button','sw');sw.type='button';sw.setAttribute('role','menuitem');const ic=mk('span','ic');ic.innerHTML=icon('plus');const sx=mk('span','');sx.append(document.createTextNode(T('Dodaj sajt','Add a site')),mk('small','',T('Do '+SMAX+' sajtova na jednom nalogu','Up to '+SMAX+' sites on one account')));sw.append(ic,sx);sw.onclick=()=>{close();addSite()};m.appendChild(sw)}
 m.appendChild(document.createElement('hr'));
 // 0.20.2: only what is common to all sites in this Moba (the account, the panel's login and 2FA,
 // the one recovery key, the phone); what belongs to one site (its backup too) is in the list on the left
 m.appendChild(mk('div','sitesH',T('Zajedničko za sve sajtove','Common to all sites')));
 item('user',T('Nalog na mobaweb.net','Account on mobaweb.net'),()=>goCard('pc','nalogBox'));
 const lg=item('shield',T('Prijava i 2FA','Login and 2FA'),()=>goCard('pc','authBox'));
 lg.appendChild(mk('span','st',!AUTH.enabled?T('isključena','off'):AUTH.totp?T('uključena','on'):T('bez 2FA','no 2FA')));
 item('restore',T('Ključ za oporavak','Recovery key'),()=>goCard('pc','recCard'));
 item('phone',T('Telefon za obaveštenja','Phone for notifications'),()=>showTab('phone'));item('help',T('Pomoć','Help'),()=>showTab('help'));
 if(AUTH.enabled){m.appendChild(document.createElement('hr'));item('out',T('Zaključaj panel (odjava)','Lock the panel (log out)'),async()=>{try{await post('/api/auth',{action:'logout'})}catch(e){}location.reload()},'out')}
 // 0.13.40: another site (not the first) can leave this Moba for good
 if(s.first===false){const rm=item('x',T('Ukloni ovaj sajt iz Mobe','Remove this site from Moba'),()=>removeSite(s),'out');rm.title=T('Briše sajt sa kapije i oslobađa ime; folder sa stranicama ostaje','Deletes the site from the gateway and frees the name; the folder with pages stays')}
 function close(){m.hidden=true;b.setAttribute('aria-expanded','false')}
 b.onclick=e=>{e.stopPropagation();m.hidden=!m.hidden;b.setAttribute('aria-expanded',String(!m.hidden));if(!m.hidden){const f=m.querySelector('button[role=menuitem]');if(f)f.focus()}};
 m.addEventListener('keydown',e=>{const it=[...m.querySelectorAll('button[role=menuitem]:not([disabled])')],i=it.indexOf(document.activeElement);if(e.key==='Escape'){close();b.focus()}else if(e.key==='ArrowDown'){e.preventDefault();it[(i+1)%it.length].focus()}else if(e.key==='ArrowUp'){e.preventDefault();it[(i-1+it.length)%it.length].focus()}});
 if(!window._acctDoc){window._acctDoc=1;document.addEventListener('click',e=>{const mm=document.querySelector('.acctMenu');if(mm&&!$('acct').contains(e.target)){mm.hidden=true;const bb=$('acct').querySelector('button');if(bb)bb.setAttribute('aria-expanded','false')}})}
 box.append(b,m);if(wasOpen){m.hidden=false;b.setAttribute('aria-expanded','true')}}
// the panel login card
let REGKEY='',REGPOLL=0,ACC=null,UPDS=null,UPDS_AT=0;
// on the first step: moving to a new computer does not start over
function regRest(box){const d=mk('div','regrest');d.appendChild(mk('p','',T('Sajt već postoji na drugom računaru, ili je stari računar propao? Ne otvaraj nov nalog: vrati sajt rezervnom kopijom ili ključem za oporavak, i nalog se vraća sa njim.','The site already exists on another computer, or the old computer failed? Do not open a new account: restore the site with a backup or the recovery key, and the account comes back with it.')));const b=mk('button','ghost',T('Vrati sajt sa drugog računara','Restore a site from another computer'));b.type='button';b.onclick=()=>goCard('pc','rsCard');d.appendChild(b);box.appendChild(d)}
// the account box (Računar) and, while the gateway requires it, the same form as the first step on the home tab
// after a restore: reload only when a new Moba answers (another boot id); if the
// same one keeps answering, the restart failed and the panel says what to do
function waitRestart(m,b0){window.RSWAIT=1;let n=0;const t=setInterval(async()=>{n++;try{const x=await fetch('/api/status');if(x.ok){const s=await x.json();if(s.boot&&s.boot!==b0){clearInterval(t);location.reload();return}if(s.restart_err||n>=40){clearInterval(t);restartFail(m)}}}catch(e){}if(n>120)clearInterval(t)},1000)}
function restartFail(m){m.className='msg err';m.hidden=false;m.textContent='';m.appendChild(document.createTextNode(T('Moba se nije sama ponovo pokrenula, pa sajt još nije vraćen. Kopija je spremna i čeka: zatvori Mobu (ikonica pored sata → Zatvori) i pokreni je ponovo, ili pokušaj ovde. ','Moba did not restart by itself, so the site is not restored yet. The backup is ready and waiting: close Moba (the icon next to the clock → Quit) and start it again, or try here. ')));
 const b=mk('button','sm',T('Pokreni ponovo','Restart'));b.onclick=async()=>{b.disabled=true;try{const r=await post('/api/restart',{});m.className='msg';txt(m,T('Moba se ponovo pokreće…','Moba is restarting…'));waitRestart(m,r.boot)}catch(e){b.disabled=false;txt(m,e.message)}};m.appendChild(b)}
function drawNaloge(){drawNalog();if(ACC&&(ACC.need_user||ACC.user_by)){$('regBox').hidden=false;$('regBox').dataset.k=''}drawNalog('regBox')}
async function drawNalog(id){const reg=id==='regBox',box=$(id||'nalogBox');if(!box||(reg&&box.hidden))return;
 let st;try{const r=await fetch('/api/nalog');if(!r.ok)throw new Error(await r.text());st=await r.json()}catch(e){if(!reg){box.textContent='';box.appendChild(mk('h2','',T('Nalog na sajtu kapije','Account on the gateway site')));box.appendChild(mk('p','',T('Stanje naloga trenutno nije dostupno: ','The account state is not available right now: ')+e.message))}return}
 if(reg&&st.email&&st.confirmed){box.hidden=true;return}
 if(reg){const k=(st.email||'')+'|'+st.confirmed;if(box.dataset.k===k&&box.childElementCount)return;box.dataset.k=k}
 box.textContent='';
 box.appendChild(mk('h2','',reg?T('Prvi korak: nalog na mobaweb.net','First step: an account on mobaweb.net'):T('Nalog na sajtu kapije','Account on the gateway site')));
 if(reg){const by=(ACC&&ACC.user_by)||0;box.appendChild(mk('p','',by?T('Kapija od sada traži nalog sa potvrđenim mejlom. Poveži ovaj sajt sa nalogom do '+new Date(by*1000).toLocaleDateString('sr-Latn-RS')+'; posle toga objava čeka nalog. Sajt radi i dalje.','The gateway now asks for an account with a confirmed e-mail. Connect this site to an account by '+new Date(by*1000).toLocaleDateString('en-GB')+'; after that, publishing waits for the account. The site keeps working.'):T('Pre objave i izbora imena kapija traži nalog sa potvrđenim mejlom. Sajt možeš da pripremaš i pregledaš na ovom računaru i bez naloga. Probni period počinje prvom objavom posle potvrde.','Before publishing and choosing a name, the gateway asks for an account with a confirmed e-mail. You can prepare and preview the site on this computer without one. The trial period starts with the first publication after confirming.')));
  if(!st.email)box.lastChild.appendChild(document.createTextNode(T(' Već imaš nalog? Upiši isti mejl i lozinku i sajt se dodaje na njega.',' Already have an account? Enter the same e-mail and password and the site is added to it.')))}
 const p=(t)=>{const x=mk('p','',t);x.style.cssText='margin:0 0 10px;font-size:14px';return x};
 const inp=(type,ph,ac)=>{const i=document.createElement('input');i.type=type;i.placeholder=ph;i.autocomplete=ac;return i};
 const msg=mk('div','msg');
 const PV={google:'Google',github:'GitHub'},prov=(st.providers||[]).filter(x=>PV[x]),hasPw=st.password!==false,via=(st.via||[]).filter(x=>PV[x]);
 const viaTxt=(l)=>l.map(x=>PV[x]+'-a').join(T(' ili ',' or '));
 const oaWatch=()=>{clearInterval(window.OAPOLL);const k0=JSON.stringify([st.email,st.confirmed,!!st.reauth]);let n=0;window.OAPOLL=setInterval(async()=>{if(++n>200){clearInterval(window.OAPOLL);return}try{const s=await (await fetch('/api/nalog')).json();if(JSON.stringify([s.email,s.confirmed,!!s.reauth])!==k0){clearInterval(window.OAPOLL);if($('regBox'))$('regBox').dataset.k='';drawNaloge();if(typeof refresh==='function')refresh()}}catch(e){}},3000)};
 const oaGo=async(b,pv,purpose,m)=>{m=m||msg;const win=window.open('about:blank','_blank');b.disabled=true;m.className='msg';txt(m,'');
  try{const r=await post('/api/nalog',{action:'oauth',email:pv,password:purpose});if(win){win.opener=null;win.location.href=r.link}
   m.className='msg ok';txt(m,T('Završi prijavu preko '+PV[pv]+'-a u prozoru pregledača koji se otvorio. Ova kartica se sama osveži kad se vratiš.','Finish signing in with '+PV[pv]+' in the browser window that opened. This card refreshes by itself when you come back.'));
   if(!win){const a=document.createElement('a');a.href=r.link;a.target='_blank';a.rel='noopener';a.textContent=' '+T('Otvori prijavu','Open the sign-in');m.appendChild(a)}
   b.disabled=false;oaWatch()}catch(e){if(win)win.close();m.className='msg err';txt(m,e.message);b.disabled=false}};
 const oaBtns=(purpose,list,lab,m)=>{const row=mk('div','oarow');row.style.cssText='display:flex;gap:8px;flex-wrap:wrap;margin:0 0 10px';list.forEach(pv=>{const b=mk('button','ghost oa',lab(PV[pv]));b.onclick=()=>oaGo(b,pv,purpose,m);row.appendChild(b)});return row};
 const act=async(b,body,ok)=>{b.disabled=true;msg.className='msg';txt(msg,'');try{await post('/api/nalog',body);if(ok){msg.className='msg ok';txt(msg,ok)}setTimeout(drawNaloge,ok?1500:0)}catch(e){msg.className='msg err';txt(msg,e.message);b.disabled=false}};
 const pwPair=()=>{const a=inp('password',T('Lozinka (bar 10 znakova)','Password (at least 10 characters)'),'new-password'),b=inp('password',T('Ponovi lozinku','Repeat the password'),'new-password');const g=mk('div','grid');g.style.gap='10px';g.append(a,b);return [g,a,b]};
 const same=(a,b)=>{if(a.value!==b.value){msg.className='msg err';txt(msg,T('Lozinke se ne poklapaju.','The passwords do not match.'));return false}return true};
 if(!st.email){
  if(!reg)box.appendChild(p(T('Sa nalogom vidiš stanje sajta, rok i statistiku i kad nisi za ovim računarom: na telefonu ili drugom računaru, prijavom mejlom i lozinkom. Nalog služi samo za pregled; sva podešavanja ostaju ovde, u Mobi. Kapija čuva samo mejl i otisak lozinke.','With an account you see the state of the site, the term and the statistics even away from this computer: on a phone or another computer, with your e-mail and password. The account is only for viewing; every setting stays here, in Moba. The gateway keeps only the e-mail and a hash of the password.')));
  if(prov.length){box.appendChild(oaBtns('link',prov,(x)=>T('Nastavi preko '+x+'-a','Continue with '+x)));const o=p(T('Mejl potvrđuje '+prov.map(x=>PV[x]).join(' ili ')+', pa ne čekaš mejl za potvrdu. Ili otvori nalog mejlom i lozinkom:','The e-mail is confirmed by '+prov.map(x=>PV[x]).join(' or ')+', so you do not wait for a confirmation e-mail. Or open the account with an e-mail and a password:'));o.className='muted';box.appendChild(o)}
  const em=inp('email',T('Tvoj mejl','Your e-mail'),'email');em.style.marginBottom='10px';box.appendChild(em);
  const [g,a,b]=pwPair();box.appendChild(g);
  const go=mk('button','',T('Otvori nalog','Open the account'));go.style.marginTop='10px';
  go.onclick=()=>{if(same(a,b))act(go,{action:'link',email:em.value,password:a.value},T('Poslali smo mejl za potvrdu. Otvori link iz njega.','We sent a confirmation e-mail. Open the link in it.'))};
  box.append(go,msg);if(reg)regRest(box);return}
 if(!st.confirmed){
  const w=mk('div','warn',T('Nalog za '+st.email+' čeka potvrdu: otvori link iz mejla koji ti je kapija poslala (proveri i neželjenu poštu).','The account for '+st.email+' waits for confirmation: open the link in the e-mail the gateway sent (check the spam folder too).'));w.style.margin='0 0 12px';box.appendChild(w);
  const rs=mk('button','',T('Pošalji mejl ponovo','Send the e-mail again'));rs.onclick=()=>act(rs,{action:'resend'},T('Mejl je poslat ponovo.','The e-mail was sent again.'));
  const un=mk('button','ghost',T('Odustani (ukloni nalog)','Cancel (remove the account)'));un.style.marginLeft='8px';un.onclick=async()=>{if(await mAsk(T('Ukloniti ovaj sajt sa naloga '+st.email+'?','Take this site off the account '+st.email+'?'),T('Ukloni','Remove')))act(un,{action:'unlink'})};
  box.append(rs,un);
  if(prov.length){const o=p(T('Ili potvrdi odmah preko '+viaTxt(prov)+'; sajt se vezuje za mejl tog naloga.','Or confirm right away with '+prov.map(x=>PV[x]).join(' or ')+'; the site is linked to the e-mail of that account.'));o.style.margin='14px 0 8px';box.append(o,oaBtns('link',prov,(x)=>T('Nastavi preko '+x+'-a','Continue with '+x)))}
  box.appendChild(msg);if(reg){regRest(box);clearTimeout(REGPOLL);REGPOLL=setTimeout(()=>{if(!box.hidden){box.dataset.k='';drawNalog('regBox')}},5000)}return}
 box.appendChild(p(T('Nalog: ','Account: ')+st.email+(st.sites>1?T(' (sajtova na nalogu: '+st.sites+')',' (sites on the account: '+st.sites+')'):'')+(via.length?T('; prijava preko '+viaTxt(via)+(hasPw?' ili lozinkom':''),'; sign-in with '+via.map(x=>PV[x]).join(' or ')+(hasPw?' or the password':'')):'')));
 const op=document.createElement('a');op.href=st.url;op.target='_blank';op.rel='noopener';op.className='btn';op.textContent=T('Otvori nalog na sajtu','Open the account on the site');box.appendChild(op);
 const h=mk('h3','',hasPw?T('Nova lozinka','New password'):T('Dodaj lozinku','Add a password'));h.style.margin='16px 0 6px';box.appendChild(h);
 box.appendChild(p(hasPw?T('Posle promene nalog se odjavljuje na svim uređajima.','After the change the account is signed out on every device.'):T('Nalog nema lozinku; prijavljuješ se preko '+viaTxt(via.length?via:prov)+'. Lozinka treba samo ako želiš i prijavu mejlom.','The account has no password; you sign in with '+(via.length?via:prov).map(x=>PV[x]).join(' or ')+'. A password is needed only if you also want to sign in with the e-mail.')));
 const [g,a,b]=pwPair();box.appendChild(g);
 const ch=mk('button','',hasPw?T('Promeni lozinku','Change the password'):T('Dodaj lozinku','Add the password'));ch.style.marginTop='10px';ch.onclick=()=>{if(same(a,b))act(ch,{action:'password',password:a.value},T('Lozinka je promenjena.','The password was changed.'))};
 box.append(ch,msg);
 const dh=mk('h3','',T('Brisanje naloga','Deleting the account'));dh.style.margin='22px 0 6px';
 const n=st.sites||1,dmsg=mk('div','msg');
 const dw=mk('div','warn',T('Brisanje je trajno i ne može da se poništi. Briše se nalog '+st.email+' i '+(n>1?'svih '+n+' sajtova na njemu':'sajt na njemu')+' sa kapije i mreže: ime, kopije, poruke na čekanju i zakazani termini. Plaćeno vreme se ne vraća, ni deo novca. Fajlovi na ovom računaru ostaju. Isti mejl posle toga nema novi probni period.','Deleting is permanent and cannot be undone. It deletes the account '+st.email+' and '+(n>1?'all '+n+' sites on it':'the site on it')+' from the gateway and the network: the name, the copies, waiting messages and bookings. Paid time is not refunded, not even in part. The files on this computer stay. The same e-mail gets no new trial period afterwards.'));dw.style.margin='0 0 10px';
 const dp=inp('password',T('Lozinka naloga','Account password'),'current-password');dp.style.marginBottom='8px';
 const rlist=via.filter(x=>prov.includes(x)).length?via.filter(x=>prov.includes(x)):prov;
 const cl=document.createElement('label');cl.style.cssText='display:flex;gap:8px;align-items:flex-start;font-size:14px;margin:0 0 10px';const cb=document.createElement('input');cb.type='checkbox';cb.style.width='auto';cl.append(cb,document.createTextNode(st.sites>1?T('Razumem: brišu se nalog i svih '+st.sites+' sajtova na njemu (i oni iz drugih Moba), a novac se ne vraća.','I understand: the account and all '+st.sites+' sites on it are deleted (also those in other Mobas), and the money is not refunded.'):T('Razumem: nalog i sajt se brišu, a novac se ne vraća.','I understand: the account and the site are deleted, and the money is not refunded.')));
 const del=mk('button','danger solid',T('Obriši nalog zauvek','Delete the account forever'));del.disabled=true;
 const rb=hasPw?null:oaBtns('delete',rlist,(x)=>T('Potvrdi preko '+x+'-a','Confirm with '+x),dmsg);if(rb)rb.querySelectorAll('button').forEach(b=>b.disabled=true);
 cb.onchange=()=>{del.disabled=!cb.checked;if(rb)rb.querySelectorAll('button').forEach(b=>b.disabled=!cb.checked)};
 del.onclick=async()=>{if(hasPw&&!dp.value){dmsg.className='msg err';txt(dmsg,T('Upiši lozinku naloga.','Enter the account password.'));return}
  if(!await mAsk(T('Poslednja provera: obrisati nalog '+st.email+' i sve sajtove na njemu? Novac se ne vraća.','Last check: delete the account '+st.email+' and every site on it? The money is not refunded.'),T('Obriši','Delete')))return;
  del.disabled=true;dmsg.className='msg';txt(dmsg,'');try{await post('/api/nalog',{action:'delete',password:hasPw?dp.value:''});dmsg.className='msg ok';txt(dmsg,st.sites>1?T('Nalog i sajtovi na njemu su obrisani sa kapije. Ostali sajtovi iz ove Mobe sklanjaš sa „Ukloni ovaj sajt iz Mobe“ (meni gore desno).','The account and its sites were deleted from the gateway. Remove the other sites of this Moba with “Remove this site from Moba” (menu at the top right).'):T('Nalog i sajt su obrisani.','The account and the site were deleted.'));setTimeout(()=>{drawNaloge();if(typeof refresh==='function')refresh()},1500)}catch(e){dmsg.className='msg err';txt(dmsg,e.message);del.disabled=!cb.checked}};
 if(hasPw)box.append(dh,dw,dp,cl,del,dmsg);
 else if(st.reauth){const ok=mk('div','msg ok',T('Brisanje je potvrđeno preko '+viaTxt(rlist)+'. Imaš 10 minuta da klikneš dugme ispod.','The deletion was confirmed with '+rlist.map(x=>PV[x]).join(' or ')+'. You have 10 minutes to click the button below.'));box.append(dh,dw,ok,cl,del,dmsg)}
 else{const o=p(T('Nalog nema lozinku, pa brisanje potvrđuješ prijavom preko '+viaTxt(rlist)+'. Posle toga se ovde otključava dugme za brisanje.','The account has no password, so you confirm the deletion by signing in with '+rlist.map(x=>PV[x]).join(' or ')+'. After that the delete button unlocks here.'));box.append(dh,dw,cl,o,rb,dmsg)}}
async function drawAuth(rec){try{AUTH=await (await fetch('/api/auth')).json()}catch(e){return}ACCT_K='';const box=$('authBox');box.textContent='';
 box.appendChild(mk('h2','',T('Prijava na panel','Panel login')));
 const p=(t)=>{const x=mk('p','',t);x.style.cssText='margin:0 0 10px;font-size:14px';return x};
 const pw=(ph,ac)=>{const i=document.createElement('input');i.type='password';i.placeholder=ph;i.autocomplete=ac||'new-password';return i};
 const msg=mk('div','msg');
 if(RECOVERED&&!AUTH.enabled){const w=mk('div','warn',T('Panel je otvoren kodom za oporavak i lozinka je uklonjena. Postavi novu lozinku.','The panel was opened with the recovery code and the password was removed. Set a new password.'));w.style.margin='0 0 12px';box.appendChild(w)}
 if(rec){box.appendChild(p(T('Kod za oporavak (prikazuje se samo sada). Sačuvaj ga van ovog računara, npr. odštampaj: ako zaboraviš lozinku, ovaj kod otvara panel.','Recovery code (shown only now). Keep it off this computer, e.g. print it: if you forget the password, this code opens the panel.')));
  const c=mk('div','reccode',rec);box.appendChild(c);const cp=mk('button','ghost sm',T('Kopiraj kod','Copy the code'));cp.onclick=async()=>{try{await navigator.clipboard.writeText(rec);cp.textContent=T('Kopirano','Copied')}catch(e){}};box.appendChild(cp)}
 if(!AUTH.enabled){box.appendChild(p(T('Panel sada otvara svako ko sedne za ovaj računar. Sa lozinkom se panel zaključava posle neaktivnosti, a prijava se može pojačati kodom iz aplikacije na telefonu. Lozinka ostaje samo na ovom računaru.','Anyone at this computer can open the panel now. With a password the panel locks after inactivity, and the login can be strengthened with a code from a phone app. The password stays only on this computer.')));
  const a=pw(T('Nova lozinka (bar 8 znakova)','New password (at least 8 characters)')),b=pw(T('Ponovi lozinku','Repeat the password'));const g=mk('div','grid');g.style.gap='10px';g.append(a,b);box.appendChild(g);
  const go=mk('button','',T('Zaštiti panel lozinkom','Protect the panel with a password'));go.style.marginTop='10px';
  go.onclick=async()=>{if(a.value!==b.value){msg.className='msg err';txt(msg,T('Lozinke se ne poklapaju.','The passwords do not match.'));return}go.disabled=true;
   try{const r=await post('/api/auth',{action:'set',password:a.value});drawAuth(r.recovery)}catch(e){msg.className='msg err';txt(msg,e.message);go.disabled=false}};box.append(go,msg);return}
 const ok=mk('div','ok',T('✓ Panel je zaštićen lozinkom','✓ The panel is protected with a password')+(AUTH.totp?T(' i kodom iz aplikacije',' and a code from the app'):'')+'.');ok.style.marginBottom='12px';box.appendChild(ok);
 // lock after
 const lr=mk('div','autorow');lr.style.marginTop='0';const ls=document.createElement('select');ls.setAttribute('aria-label',T('Zaključaj posle','Lock after'));
 [[5,'5 min'],[15,'15 min'],[30,'30 min'],[60,T('1 sat','1 hour')],[240,T('4 sata','4 hours')],[0,T('nikad','never')]].forEach(([v,l])=>{const o=document.createElement('option');o.value=v;o.textContent=l;if(v===AUTH.lock_min)o.selected=true;ls.appendChild(o)});
 ls.onchange=async()=>{try{await post('/api/auth',{action:'lock',minutes:parseInt(ls.value,10)});msg.className='msg';txt(msg,T('Sačuvano.','Saved.'))}catch(e){msg.className='msg err';txt(msg,e.message)}};
 const lo=mk('button','ghost sm',T('Zaključaj sada','Lock now'));lo.onclick=async()=>{try{await post('/api/auth',{action:'logout'})}catch(e){}location.reload()};
 const la=mk('button','ghost sm',T('Odjavi sve pregledače','Log out all browsers'));la.onclick=async()=>{try{await post('/api/auth',{action:'logout_all'})}catch(e){}location.reload()};
 lr.append(mk('span','',T('Zaključaj panel posle neaktivnosti:','Lock the panel after inactivity:')),ls,lo,la);box.appendChild(lr);
 // two-step login
 const tf=mk('div','sub');tf.style.marginTop='14px';tf.appendChild(mk('div','sec',T('Prijava u dva koraka','Two-step login')));
 if(!AUTH.totp){tf.appendChild(p(T('Posle lozinke traži se i 6-cifreni kod iz aplikacije na telefonu (Google Authenticator, Microsoft Authenticator, 2FAS, Aegis…).','After the password, a 6-digit code from a phone app is also needed (Google Authenticator, Microsoft Authenticator, 2FAS, Aegis…).')));
  const on=mk('button','ghost sm',T('Uključi','Turn on'));tf.appendChild(on);
  on.onclick=async()=>{on.disabled=true;try{const r=await post('/api/auth',{action:'totp_begin'});const q=mk('div','qr');q.innerHTML=r.qr;const row=mk('div','row');row.style.cssText='align-items:flex-start;gap:16px;margin-top:10px;flex-wrap:wrap';
   const right=mk('div','');right.style.flex='1';right.append(p(T('1. U aplikaciji dodaj nalog skeniranjem koda. Ako ne možeš da skeniraš, upiši ključ:','1. In the app add an account by scanning the code. If you cannot scan, enter the key:')),mk('div','reccode',r.secret.replace(/(.{4})/g,'$1 ').trim()),p(T('2. Upiši kod koji aplikacija pokazuje:','2. Enter the code the app shows:')));
   const ci=document.createElement('input');ci.type='text';ci.inputMode='numeric';ci.maxLength=7;ci.placeholder='123456';ci.style.maxWidth='140px';ci.autocomplete='one-time-code';const cf=mk('button','sm',T('Potvrdi','Confirm'));const r2=mk('div','row');r2.append(ci,cf);right.appendChild(r2);row.append(q,right);tf.appendChild(row);
   cf.onclick=async()=>{try{await post('/api/auth',{action:'totp_confirm',code:ci.value});drawAuth()}catch(e){msg.className='msg err';txt(msg,e.message)}};ci.focus()}catch(e){msg.className='msg err';txt(msg,e.message);on.disabled=false}}}
 else{tf.appendChild(p(T('Uključena: pri prijavi se traži i kod iz aplikacije.','On: the login also asks for the code from the app.')));const cur=pw(T('Trenutna lozinka','Current password'),'current-password');const off=mk('button','danger sm',T('Isključi','Turn off'));const r=mk('div','row');r.style.cssText='display:grid;grid-template-columns:minmax(0,300px) auto;justify-content:start';r.append(cur,off);tf.appendChild(r);
  off.onclick=async()=>{try{await post('/api/auth',{action:'totp_off',current:cur.value});drawAuth()}catch(e){msg.className='msg err';txt(msg,e.message)}}}
 box.appendChild(tf);
 // change or remove the password
 const ch=document.createElement('details');ch.style.marginTop='12px';ch.appendChild(mk('summary','muted',T('Promeni ili ukloni lozinku','Change or remove the password')));
 const c0=pw(T('Trenutna lozinka','Current password'),'current-password'),c1=pw(T('Nova lozinka (bar 8 znakova)','New password (at least 8 characters)')),c2=pw(T('Ponovi novu lozinku','Repeat the new password'));
 const cg=mk('div','grid');cg.style.cssText='gap:10px;margin-top:10px';c0.style.gridColumn='1/-1';cg.append(c0,c1,c2);
 const cs=mk('button','sm',T('Promeni lozinku','Change the password')),cr=mk('button','danger sm',T('Ukloni lozinku','Remove the password'));const crow=mk('div','row');crow.style.marginTop='10px';crow.append(cs,cr);
 cs.onclick=async()=>{if(c1.value!==c2.value){msg.className='msg err';txt(msg,T('Nove lozinke se ne poklapaju.','The new passwords do not match.'));return}try{const r=await post('/api/auth',{action:'set',current:c0.value,password:c1.value});drawAuth(r.recovery)}catch(e){msg.className='msg err';txt(msg,e.message)}};
 cr.onclick=async()=>{if(!await mAsk(T('Ukloniti lozinku? Panel će otvarati svako ko sedne za ovaj računar.','Remove the password? Anyone at this computer will be able to open the panel.'),T('Ukloni','Remove')))return;try{await post('/api/auth',{action:'remove',current:c0.value});drawAuth()}catch(e){msg.className='msg err';txt(msg,e.message)}};
 ch.append(cg,crow);box.append(ch,msg);
 box.appendChild(p(T('Zaboravljena lozinka: na stranici za prijavu „Zaboravio si lozinku?“ i kod za oporavak. Prijavljenih pregledača: ','Forgotten password: on the login page “Forgot the password?” and the recovery code. Logged-in browsers: ')+AUTH.sessions)).style.marginTop='12px'}
var TABS=['over','home','gradi','domain','stats','seo','msgs','forms','book','data','pc','phone','mesh','help'];
function showTab(t,f){if(!TABS.includes(t))t='over';if(t==='stats'||t==='pc'||t==='mesh')loadStats();if(t==='domain')loadGscOwn();if(t==='phone')loadPhones();if(t==='pc'){drawUpd();drawProg()}if(t==='seo')loadSEO();if(t==='gradi')loadGB();if(t==='over'&&OVS)loadOver();if(t==='book'){loadBookings();if(($('navBook').textContent||'')!==''){post('/api/messages',{action:'read_bookings'}).then(()=>{txt($('navBook'),'');if(typeof loadMsgs==='function')loadMsgs()}).catch(()=>{})}}if(t==='help')showHelp();
 if(t==='msgs'&&f!==undefined){if(MSGF!==f)OPENM.clear();MSGF=f||'';loadMsgs()}
 const nf=t==='msgs'&&MSGF==='orders'?'orders':'';let cur=null;document.querySelectorAll('#nav button').forEach(b=>{const on=b.dataset.t===t&&(b.dataset.f||'')===nf;b.classList.toggle('on',on);if(on)cur=b});
 txt($('crumb'),cur?cur.querySelector('.nl').textContent:'');document.documentElement.classList.remove('snopen');
 TABS.forEach(x=>{$('t-'+x).hidden=x!==t});
 try{history.replaceState(null,'','#'+t)}catch(e){}}
document.querySelectorAll('#nav button').forEach(b=>b.onclick=()=>showTab(b.dataset.t,b.dataset.t==='msgs'?(b.dataset.f||''):undefined));
$('burger').onclick=()=>document.documentElement.classList.toggle('snopen');$('snBack').onclick=()=>document.documentElement.classList.remove('snopen');
{const h=document.documentElement,set=m=>{h.classList.toggle('snmin',m);$('snCol').textContent=m?'⇥':'⇤';$('snCol').title=m?T('Raširi listu','Expand the list'):T('Skupi listu','Collapse the list')};try{set(localStorage.getItem('moba-snmin')==='1')}catch(e){}
 $('snCol').onclick=()=>{const m=!h.classList.contains('snmin');set(m);try{localStorage.setItem('moba-snmin',m?'1':'0')}catch(e){}if(HOME&&HOME.days)setTimeout(()=>ovChart(HOME.days),220)}}
$('topPub').onclick=()=>{showTab('home');const b=$('pub');if(b){b.scrollIntoView({behavior:'smooth',block:'center'});if(!b.disabled)b.click()}};
const RECOVERED=location.hash==='#oporavak';showTab(RECOVERED?'pc':location.hash.slice(1));
window.addEventListener('hashchange',()=>showTab(location.hash.slice(1)));

function post(u,b){return fetch(u,{method:'POST',headers:{'Content-Type':'application/json','X-Moba-Panel':'1'},body:JSON.stringify(b)}).then(async r=>{if(!r.ok)throw new Error((await r.text()).trim());return r.json()})}
let dirTouched=false,gwTouched=false,mailTouched=false;
document.addEventListener('input',e=>{if(e.target.id==='gwIn')gwTouched=true;if(['mOn','mHost','mPort','mUser','mPass','mTo'].includes(e.target.id))mailTouched=true});$('dir').addEventListener('input',()=>dirTouched=true);
let mbTouched=false;$('mb').addEventListener('input',()=>mbTouched=true);
function txt(el,s){el.textContent=s}
// the official Moba wordmark is lowercase; another product name (branded build) is shown as written
function wordmark(p){return p==='Moba'?'moba':p}
let CITIES=[],cityLoaded=false;
async function loadCities(){try{CITIES=await (await fetch('/api/cities')).json();const sel=$('city');const nm=c=>(LANG==='en'&&c.en)||c.name;CITIES.slice().sort((a,b)=>nm(a).localeCompare(nm(b),LANG==='en'?'en':'sr')).forEach(c=>{const o=document.createElement('option');o.value=c.id;o.textContent=nm(c);sel.appendChild(o)})}catch(e){}}
async function saveCity(v){const m=$('cityMsg');try{await post('/api/settings',{city:v});txt(m,v?'Sačuvano. Tvoj grad je na mapi mreže.':'Sačuvano. Nisi na mapi.')}catch(e){txt(m,e.message)}}
$('city').onchange=()=>saveCity($('city').value);
$('cityGeo').onclick=()=>{const m=$('cityMsg');if(!navigator.geolocation||!CITIES.length){txt(m,'Lokacija nije dostupna. Izaberi grad sa spiska.');return}txt(m,'Tražim lokaciju…');
 navigator.geolocation.getCurrentPosition(p=>{let best=null,bd=1e9;const k=Math.cos(p.coords.latitude*Math.PI/180);CITIES.forEach(c=>{const d=Math.hypot((c.lon-p.coords.longitude)*k,c.lat-p.coords.latitude);if(d<bd){bd=d;best=c}});
  if(best&&bd<1.2){$('city').value=best.id;saveCity(best.id)}else txt(m,'Nema grada sa spiska u tvojoj blizini. Izaberi najbliži ručno.')},()=>txt(m,'Lokacija nije dozvoljena ili nije dostupna. Izaberi grad sa spiska.'),{timeout:10000,maximumAge:600000})};
let SITEN=0;
// 0.23.0: a damaged file of this site: Moba does not write over it; restore a backup or start that part again
let BROKEN_K='';
function drawBroken(list){const box=$('brokenBox'),k=JSON.stringify(list)+LANG;if(k===BROKEN_K)return;BROKEN_K=k;box.hidden=!list.length;box.textContent='';if(!list.length)return;
 const WHAT={'messages.json':T('poruke','messages'),'settings.json':T('podešavanja','settings'),'bookings.json':T('rezervacije','bookings'),'collections.json':T('spisak kolekcija','the list of collections')};
 box.appendChild(mk('b','',T('Oštećen fajl, Moba ga ne prepisuje','A damaged file; Moba does not write over it')));
 list.forEach(f=>{const nm=f.name,what=WHAT[nm]||(T('podaci „','data “')+nm.replace(/\.json$/,'')+T('“','”'));
  const row=mk('div','');row.style.margin='8px 0';
  row.appendChild(mk('div','',T('Ne može da se pročita: ','Cannot be read: ')+what+' ('+nm+T('). Dok se ovo ne reši, izmene tog dela se ne čuvaju. Oštećeni sadržaj je sačuvan kao ','). Until this is solved, changes to that part are not saved. The damaged content is kept as ')+(f.copy||'—')+'.'));
  const go=mk('button','sm ghost',T('Vrati rezervnu kopiju','Restore a backup'));go.onclick=()=>goCard('pc','bkCard');
  const re=mk('button','sm danger',T('Počni taj deo ispočetka','Start that part again'));re.onclick=async()=>{if(!await mAsk(T('Početi „'+what+'“ ispočetka? Ono što je bilo u oštećenom fajlu ostaje samo u kopiji '+(f.copy||'')+'.','Start “'+what+'” again? What was in the damaged file stays only in the copy '+(f.copy||'')+'.'),T('Počni ispočetka','Start again')))return;try{await post('/api/ostecen',{name:nm});BROKEN_K='';refresh()}catch(e){alert(e.message)}};
  const r2=mk('div','row');r2.style.gap='8px';r2.style.marginTop='6px';r2.append(go,re);row.appendChild(r2);box.appendChild(row)})}
async function refresh(){
 if(SITEN++%10===0)await loadSites();
 try{const s=await (await fetch('/api/status')).json();
 if(window._ver&&s.version!==window._ver){location.reload();return}window._ver=s.version; // a newer Moba took over: its own panel
 homeUpd(s);
 drawBroken(s.broken||[]);
 {const nb=$('nbCard');if(nb)nb.hidden=s.first===false} // space for neighbours belongs to the computer: the first site
 txt($('sub'),'identitet '+s.site+' · v'+s.version);markState(s.connected?'':'nogw');
 const u=$('url');u.textContent='';
 if(s.url){const a=document.createElement('a');a.href=s.url;a.target='_blank';a.textContent=s.url;u.appendChild(a)}else txt(u,'Adresa će se pojaviti kad se poveže sa kapijom');
 txt($('ownInfo'),s.own?('Objavljeno '+new Date(s.own.version/1e6).toLocaleString('sr-Latn-RS')+' · '+s.own.files+' fajlova · '+s.own.kb+' KB'):(s.settings.unpublished?'Sajt je uklonjen sa mreže. Objavi ga ponovo kad želiš da se vrati.':'Još nisi objavio sajt.'));$('unpubRow').hidden=!s.own;
 {const ai=$('activeInfo');ai.hidden=!s.settings.active_dir||!s.own;if(!ai.hidden)txt(ai,T('Na mreži je vraćena starija verzija iz istorije. Fajlovi u folderu nisu menjani; kad klikneš „Objavi“, ponovo se objavljuje folder.','An older version from the history is live. The files in your folder were not changed; when you click “Publish”, the folder is published again.'));
 {const a=s.settings.auto||{},sel=$('autoSel');if(document.activeElement!==sel)sel.value=String(s.settings.auto_publish||0);const ai2=$('autoInfo');ai2.className=(a.status==='skipped'||a.status==='error')?'err':'muted';
  txt(ai2,!s.settings.auto_publish?'':a.status==='waiting'?T('Izmena primećena, objavljujem uskoro…','Change noticed, publishing shortly…'):a.status==='skipped'?T('Nije objavljeno: provera je našla greške ('+a.errors+'). Popravi ih (Proveri sajt) ili objavi ručno.','Not published: the check found errors ('+a.errors+'). Fix them (Check site) or publish by hand.'):a.status==='error'?T('Nije objavljeno: ','Not published: ')+a.msg:a.last?T('Poslednja automatska objava: ','Last automatic publication: ')+new Date(a.last*1000).toLocaleTimeString(LANG==='en'?'en-GB':'sr-Latn-RS'):T('Moba prati folder i objavljuje posle izmene. Sa greškama u proveri ne objavljuje.','Moba watches the folder and publishes after a change. With check errors it does not publish.'))}
 {const d=s.settings.domain;const k=JSON.stringify(d||null);if(k!==window._dmk){window._dmk=k;window._dm=d;showDomain(d)}
  const own=!!(d&&d.state==='ok'&&d.domain),nr=$('nameRow'),was=nr.classList.contains('off');nr.classList.toggle('off',own);$('name').disabled=own;if(own){$('claim').disabled=true;const m=$('nameMsg');m.className='msg muted';txt(m,T('Sajt je na tvom domenu '+d.domain+', pa ime na kapiji ovde ne biraš. Menja se tek kad u kartici Sopstveni domen ukloniš domen.','The site is on your domain '+d.domain+', so you do not choose a name on the gateway here. It changes only after you remove the domain in Your own domain.'))}else if(was){$('claim').disabled=false;txt($('nameMsg'),'')}}
 showSch(s.settings.scheduled);showExp(s.settings.expire);if(document.activeElement!==$('optImg'))$('optImg').checked=!!s.settings.optimize_images;$('alBox').hidden=!s.settings.private;{const k=JSON.stringify(s.settings.access_link||null);if(k!==window._alk){window._alk=k;showAL(s.settings.access_link)}}
window._priv=!!s.settings.private;$('prOn').checked=window._priv||!!window._privOpen;$('prBox').hidden=!$('prOn').checked;$('prSave').textContent=window._priv?T('Promeni lozinku','Change password'):T('Sačuvaj i objavi','Save and publish');
 {const pl=s.settings.preview;showPL(pl&&pl.until*1000>Date.now()?pl:null)}
 const hv=s.own?s.own.version:0;if(hv!==window._histV){window._histV=hv;loadHist()}}
 window._ownV=s.own?s.own.version:0;window._first=s.first!==false;if(!window._tourChecked){if(s.settings.tour_done||s.own||s.settings.unpublished)window._tourChecked=true;else if(s.account||(window._tourWait=(window._tourWait||0)+1)>4){window._tourChecked=true;setTimeout(tourStart,500)}} // the guide waits for the gateway's answer about the account, so its steps do not change under the user
 if(!dirTouched&&s.settings.site_dir)$('dir').value=s.settings.site_dir;
 OWN=s.site||OWN;
 if(!nameTouched&&s.settings.name)$('name').value=s.settings.name;
 GWURL=((s.settings&&s.settings.gateway)||GWURL).replace(/\/+$/,'');{const h=$('gbHint'),sd=(s.settings&&s.settings.site_dir)||'';if(h){const gb=/graditelj-sajt[\\/]*$/.test(sd);h.hidden=!!sd&&!gb;h.querySelector('b').textContent=gb?T('Sajt iz graditelja.','The builder’s site.'):T('Nemaš sajt?','No site yet?');h.querySelector('span').textContent=gb?T('Tekst, delove i izgled menjaš u „Napravi sajt“.','You change the text, parts and look under “Build a site”.'):T('Napravi ga sam uz našu pomoć, ili se obrati podršci.','Build it yourself with our help, or ask our support.');$('gbHintGo').textContent=gb?T('Uredi sajt','Edit the site'):T('Napravi sajt','Build a site');$('gbHintHelp').href=gbHelpURL();$('gbHintHelp').hidden=gb}}{const q=$('qlGw');if(q&&GWURL){try{q.lastChild.textContent=new URL(GWURL).host}catch(e){}}}
 if(!gwTouched)$('gwIn').value=s.settings.gateway||'';
 {const a=s.account,box=$('accInfo');box.textContent='';box.className='';
  const d=u=>new Date(u*1000).toLocaleDateString('sr-Latn-RS'),left=u=>Math.max(0,Math.ceil((u-Date.now()/1000)/86400)),kon=a&&a.contact?(' Kontakt: '+a.contact):'';
  let t='',cls='muted';
  if(a&&a.maint){const u=a.maint_until,late=u&&u<Date.now()/1000;t=T('Kapija je trenutno na održavanju. Posetioci tvog sajta vide stranicu „Održavanje servera u toku“','The gateway is under maintenance right now. Visitors to your site see a “Server maintenance in progress” page')+(u&&!late?T(', a povratak se očekuje '+new Date(u*1000).toLocaleString('sr-Latn-RS',{day:'numeric',month:'numeric',hour:'2-digit',minute:'2-digit'})+'.',', and it is expected back '+new Date(u*1000).toLocaleString('en-GB',{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'})+'.'):'.')+(a.maint_note?' '+a.maint_note:'')+T(' Ništa ne treba da radiš: sajt se vraća sam, a izmene objavljuješ normalno kad održavanje završi.',' You need to do nothing: the site comes back by itself; publish changes as usual when the maintenance is over.');cls='warn'}
  else if(a){
   if(a.state==='blocked'){t='Sajt je uklonjen sa kapije.'+kon;cls='warn'}
   else if(a.state==='pending'){t='Nalog čeka odobrenje operatera kapije. Do tada sajt nije objavljen.'+kon;cls='warn'}
   else if(a.state==='suspended'){t='Period korišćenja je istekao i sajt je ugašen. Javi se operateru da ga produži.'+kon;cls='warn'}
   else if(a.state==='grace'){t='Period je istekao '+d(a.until)+'. Sajt radi još do '+d(a.off_at)+', a onda se gasi ako ga operater ne produži.'+kon;cls='warn'}
   else if(a.exists&&a.status==='trial'&&a.trial_until&&a.until>=a.trial_until&&left(a.until)>7)t='Besplatno do '+d(a.until)+', za sajt do '+a.max_mb+' MB.';
   else if(a.exists&&a.status==='trial'){const n=left(a.until);t='Probni period: još '+n+(n===1?' dan':' dana')+' (do '+d(a.until)+'), za sajt do '+a.max_mb+' MB.'+(n<=7?(' Za nastavak se javi operateru.'+kon):'');if(n<=7)cls='warn'}
   else if(a.exists&&a.until){const n=left(a.until);t='Nalog važi do '+d(a.until)+'.'+(n<=7?(' Još '+n+(n===1?' dan.':' dana.')+kon):'');if(n<=7)cls='warn'}
   else if(!a.exists&&a.trial&&a.trial_until)t=(a.need_user?'Posle potvrde mejla, objava je besplatna do ':'Objava je besplatna do ')+d(a.trial_until)+', za sajt do '+a.trial_mb+' MB.';
   else if(!a.exists&&a.trial)t=(a.need_user?'Posle potvrde mejla, prvom objavom počinje probni period od ':'Prvom objavom počinje probni period od ')+a.trial_days+' dana, za sajt do '+a.trial_mb+' MB.';
   else if(!a.exists)t='Na ovoj kapiji sajt mora da odobri operater.'+kon;
  }
  if(t){box.hidden=false;box.className=cls==='warn'?'warn':'muted';if(cls==='warn')box.style.marginTop='10px';txt(box,t)}else box.hidden=true}
 {const rc=$('rsCard'),pc=$('t-pc'),bk=$('bkCard');if(rc&&pc&&bk){if(!s.own){if(pc.firstElementChild!==rc)pc.prepend(rc)}else if(bk.nextElementSibling!==rc)bk.after(rc)}} // a new Moba: restoring comes first
 {const p=$('rsPend');if(s.restore_pending&&!window.RSWAIT){if(p.hidden){p.hidden=false;p.textContent='';p.appendChild(document.createTextNode(T('Vraćeni sajt čeka da se Moba ponovo pokrene. ','A restored site is waiting for Moba to restart. ')));const b=mk('button','sm',T('Pokreni ponovo','Restart'));b.onclick=async()=>{b.disabled=true;try{const r=await post('/api/restart',{});txt(p,T('Moba se ponovo pokreće…','Moba is restarting…'));waitRestart(p,r.boot)}catch(e){b.disabled=false;txt(p,e.message)}};p.appendChild(b)}}else if(!window.RSWAIT)p.hidden=true}
 {ACC=s.account||null;try{if(sessionStorage.getItem('gbOpen')){sessionStorage.removeItem('gbOpen');showTab('gradi')}}catch(e){}try{if(sessionStorage.getItem('gbBack')&&ACC&&!ACC.need_user){sessionStorage.removeItem('gbBack');showTab('gradi');setTimeout(()=>{const m=$('gbMsg');m.className='msg ok';txt(m,T('Nalog je spreman. Klikni „Izvezi u folder“.','Your account is ready. Click “Export to a folder”.'))},600)}}catch(e){}const rb=$('regBox'),k=ACC&&(ACC.need_user||ACC.user_by)?('n'+ACC.need_user+'|'+(ACC.user_by||0)):'';if(k!==REGKEY){REGKEY=k;rb.hidden=!k;rb.dataset.k='';if(k)drawNalog('regBox')}}
 {const b=s.brand||{};if(b.product){$('prod').dataset.product=b.product;txt($('prod'),wordmark(b.product));document.title=b.product}
  if(!b.managed){$('gwAdv').open=true;$('gwAdvSum').hidden=true}
  $('gwAdvHint').hidden=!b.managed;$('gwReset').hidden=!(b.managed&&s.settings.gateway!==b.gateway);
  const sp=$('support');if(b.support){sp.hidden=false;sp.href=b.support}else sp.hidden=true}
 {const b=$('bkInfo');b.textContent='';if(s.settings.last_backup){b.className='ok';b.textContent='✓ Poslednja kopija: '+new Date(s.settings.last_backup*1000).toLocaleString('sr-Latn-RS')}else{b.className='warn';b.style.marginTop='0';b.textContent='Još nemaš rezervnu kopiju. Ako ovaj računar otkaže, gubiš ime sajta i podatke.'}$('navPc').textContent=s.settings.last_backup||!s.own?'':'!'}
 {const u=$('updBox');u.textContent='';if(s.refused||s.latest){u.hidden=false;u.appendChild(mk('b','',s.refused?T('Ova verzija Mobe je zastarela. ','This version of Moba is outdated. '):T('Dostupna je Moba '+s.latest+'. ','Moba '+s.latest+' is available. ')));
  u.appendChild(document.createTextNode(s.refused?T('Kapija je odbija dok je ne ažuriraš. ','The gateway refuses it until you update. '):T('Tvoja je '+s.version+'. ','Yours is '+s.version+'. ')));
  const gwu=((s.settings&&s.settings.gateway)||GWURL||'').replace(/\/+$/,'');
  // 0.31.2: where Moba updates itself, one button does it all (no download by hand)
  if(Date.now()-UPDS_AT>60000){UPDS_AT=Date.now();fetch('/api/nadogradnja').then(x=>x.ok?x.json():null).then(x=>{if(x){UPDS=x;refresh()}}).catch(()=>{})}
  if(UPDS&&UPDS.state&&UPDS.state!=='bez-kljuca'){const r=mk('div','');r.style.cssText='margin-top:10px;display:flex;gap:12px;align-items:center;flex-wrap:wrap';
   const b=mk('button','',T('Nadogradi sada','Update now'));b.type='button';b.onclick=updNow;r.appendChild(b);
   r.appendChild(mk('span','muted',T('Moba sama preuzme novu verziju, proveri potpis izdavača i ponovo se pokrene za oko minut; sajt, podaci i podešavanja ostaju.','Moba downloads the new version by itself, checks the publisher’s signature and starts again in about a minute; the site, data and settings stay.')));u.appendChild(r)}
  else if(s.os&&s.os!=='windows'&&/^https?:\/\//.test(gwu)){const r=mk('div','');r.style.cssText='margin-top:10px;display:flex;gap:12px;align-items:center;flex-wrap:wrap';
   const a=mk('a','btn',T('Preuzmi novu verziju','Download the new version'));a.href=gwu+'/pristup.html#preuzimanje';a.target='_blank';a.rel='noopener';r.appendChild(a);
   r.appendChild(mk('span','muted',T('Izaberi verziju za svoj sistem, zaustavi ovu Mobu (Ctrl+C u terminalu) i pokreni novu: sajt, podaci i podešavanja ostaju.','Pick the version for your system, stop this Moba (Ctrl+C in the terminal) and start the new one: the site, data and settings stay.')));u.appendChild(r)}
  else if(s.download&&/^https?:\/\//.test(s.download)){const r=mk('div','');r.style.cssText='margin-top:10px;display:flex;gap:12px;align-items:center;flex-wrap:wrap';
   const a=mk('a','btn',T('Preuzmi novu verziju','Download the new version'));a.href=s.download;a.rel='noopener';a.setAttribute('download','');r.appendChild(a);
   r.appendChild(mk('span','muted',s.installed?T('Pokreni preuzeti MobaSetup.exe i klikni „Nadogradi“: stara Moba se sama zatvori, a sajt, podaci i podešavanja ostaju.','Run the downloaded MobaSetup.exe and click “Upgrade”: the old Moba closes by itself, and the site, data and settings stay.'):T('Pokreni preuzeti Moba.exe: stara Moba se sama zatvori, a sajt, podaci i podešavanja ostaju.','Run the downloaded Moba.exe: the old Moba closes by itself, and the site, data and settings stay.')));u.appendChild(r);if(s.download_setup&&/^https?:\/\//.test(s.download_setup)){const q=mk('div','');q.style.cssText='margin-top:8px;font-size:14px';q.appendChild(document.createTextNode(T('Ili instaliraj Mobu: ','Or install Moba: ')));const b=mk('a','',T('preuzmi MobaSetup.exe','download MobaSetup.exe'));b.href=s.download_setup;b.rel='noopener';b.setAttribute('download','');q.appendChild(b);q.appendChild(document.createTextNode(T(' (Start meni, pokretanje sa Windowsom, uklanjanje kao kod drugih programa; sajt i podaci ostaju).',' (Start menu, starting with Windows, removing like other programs; the site and data stay).')));u.appendChild(q)}}
  else u.appendChild(document.createTextNode(T('Novu verziju dobijaš od operatera kapije.','You get the new version from the gateway operator.')))}else u.hidden=true}
 $('lanBox').hidden=!s.local_gw;if(s.local_gw){$('lanOn').checked=s.local_gw.lan;
  const ips=s.local_gw.ips||[],sel=$('lanIp'),cur=(s.local_gw.url.match(/\/\/([0-9.]+):/)||[])[1]||'';
  if(sel.dataset.k!==ips.join()+cur){sel.dataset.k=ips.join()+cur;sel.textContent='';ips.forEach(ip=>{const o=document.createElement('option');o.value=o.textContent=ip;if(ip===cur)o.selected=true;sel.appendChild(o)})}
  $('lanIpRow').hidden=!(s.local_gw.lan&&ips.length>1);if(s.local_gw.lan&&!$('lanInfo').textContent)txt($('lanInfo'),'Na telefonu otvori '+s.local_gw.url+'/s/'+(s.settings.name||'ime-sajta')+'/')}
 if(!mailTouched){const m=s.settings.mail||{};$('mOn').checked=!!m.enabled;$('mHost').value=m.host||'';$('mPort').value=m.port||'';$('mUser').value=m.user||'';$('mTo').value=m.to||'';$('mPass').placeholder=m.pass_set?'Lozinka je sačuvana (ostavi prazno)':'Lozinka aplikacije'}
 const g=$('gw');g.textContent='';const d=document.createElement('span');d.className='dot'+(s.connected?' on':'');g.appendChild(d);g.appendChild(document.createTextNode((s.connected?'Povezano · ':'Nije povezano · ')+s.gateway));
 txt($('gwErr'),s.connected?'':(s.last_error||''));
 $('rep').checked=s.settings.replicate;if(!mbTouched)$('mb').value=s.settings.replica_mb;
 if(!cityLoaded){cityLoaded=true;await loadCities();$('city').value=s.settings.city||''}
 const reps=s.replicas||[];txt($('repCount'),reps.length);const ul=$('repList');ul.textContent='';
 reps.forEach(r=>{const li=document.createElement('li');li.textContent=r.site+' · '+r.kb+' KB';ul.appendChild(li)});
 txt($('log'),(s.log||[]).slice().reverse().map(l=>typeof trLog==='function'?trLog(l):l).join('\n'));
 }catch(e){txt($('sub'),T('Moba ne odgovara. Pokreni je ponovo (dupli klik na Moba).','Moba is not responding. Start it again (double-click Moba).'));markState('off')}
}

function T(sr,en){return LANG==='en'?en:sr}
function trIf(el){if(LANG==='en'&&typeof trNode==='function')trNode(el)}
function lvName(l){return l==='error'?T('Greška','Error'):l==='warn'?T('Upozorenje','Warning'):T('Preporuka','Tip')}
function chkBox(r,closable){const box=document.createElement('div');box.className='chk';
 const hd=document.createElement('div');hd.className='hd';const b=document.createElement('b');
 const pr=r.errors+r.warns;b.textContent=pr?T('Problemi: '+pr+' · Preporuke: '+r.tips,'Problems: '+pr+' · Tips: '+r.tips):(r.tips?T('Nema problema · Preporuke: '+r.tips,'No problems · Tips: '+r.tips):T('Sve je u redu','All good'));hd.appendChild(b);
 const s=document.createElement('span');s.className='muted';s.textContent=T('Stranica: '+r.pages+' · fajlova: '+r.files,'Pages: '+r.pages+' · files: '+r.files);hd.appendChild(s);
 if(closable){const x=document.createElement('button');x.className='x';x.textContent='✕';x.title=T('Zatvori','Close');x.onclick=()=>box.remove();hd.appendChild(x)}
 box.appendChild(hd);
 if(r.issues.length){const ul=document.createElement('ul');r.issues.forEach(i=>{const li=document.createElement('li');
  const lv=document.createElement('span');lv.className='lv '+i.level;lv.textContent=lvName(i.level);li.appendChild(lv);
  const t=document.createElement('div');const tt=document.createElement('div');tt.className='t';tt.textContent=i.msg;t.appendChild(tt);
  if(i.file){const f=document.createElement('div');f.className='f';f.textContent=i.file;t.appendChild(f)}li.appendChild(t);ul.appendChild(li)});box.appendChild(ul)}
 if(r.more){const m=document.createElement('div');m.className='muted';m.style.marginTop='6px';m.textContent=T('I još '+r.more+' (prvo popravi ove).','And '+r.more+' more (fix these first).');box.appendChild(m)}
 trIf(box);return box}
async function runCheck(show){const r=await post('/api/check',{dir:$('dir').value});if(show){const o=$('chkOut');o.textContent='';o.appendChild(chkBox(r,true))}return r}
function chkDialog(r,okText){return new Promise(res=>{const d=document.createElement('dialog');d.className='mdl wide';
 const p=document.createElement('p');p.textContent=r.errors?T('Provera je našla greške: neki delovi sajta neće raditi na internetu.','The check found errors: some parts of the site will not work online.'):T('Provera je našla upozorenja.','The check found warnings.');d.appendChild(p);
 d.appendChild(chkBox(r,false));const row=document.createElement('div');row.className='mdl-row';
 const done=v=>{d.close();d.remove();res(v)};
 const c=document.createElement('button');c.className='ghost';c.textContent=T('Odustani i popravi','Cancel and fix');c.onclick=()=>done(false);row.appendChild(c);
 const ok=document.createElement('button');ok.textContent=okText||T('Objavi ipak','Publish anyway');ok.onclick=()=>done(true);row.appendChild(ok);d.appendChild(row);
 d.addEventListener('cancel',e=>{e.preventDefault();done(false)});trIf(d);document.body.appendChild(d);d.showModal();c.focus()})}

function plDialog(){return new Promise(res=>{const d=document.createElement('dialog');d.className='mdl';
 const h=document.createElement('p');h.textContent=T('Link za pregled pokazuje sajt iz foldera, onakav kakav je sada, bez objave. Pošalji ga klijentu ili prijatelju. Pretraživači ga ne indeksiraju, a forme u pregledu ne šalju poruke. Novi link zamenjuje stari.','A preview link shows the site from the folder as it is now, without publishing. Send it to a client or a friend. Search engines do not index it, and forms in the preview send nothing. A new link replaces the old one.');d.appendChild(h);
 const row=document.createElement('div');row.className='autorow';const l=document.createElement('label');l.textContent=T('Važi','Valid for');const s=document.createElement('select');
 [[1,T('1 dan','1 day')],[3,T('3 dana','3 days')],[7,T('7 dana','7 days')],[14,T('14 dana','14 days')]].forEach(o=>{const op=document.createElement('option');op.value=o[0];op.textContent=o[1];s.appendChild(op)});s.value='7';row.append(l,s);d.appendChild(row);
 const br=document.createElement('div');br.className='mdl-row';const done=v=>{d.close();d.remove();res(v)};
 const c=document.createElement('button');c.className='ghost';c.textContent=T('Odustani','Cancel');c.onclick=()=>done(0);
 const ok=document.createElement('button');ok.textContent=T('Napravi link','Make link');ok.onclick=()=>done(+s.value);br.append(c,ok);d.appendChild(br);
 d.addEventListener('cancel',e=>{e.preventDefault();done(0)});document.body.appendChild(d);d.showModal();ok.focus()})}
function showPL(pl){const box=$('plInfo');box.textContent='';box.hidden=!pl;if(!pl)return;
 const l=document.createElement('span');l.textContent=T('Link za pregled:','Preview link:');const a=document.createElement('a');a.href=pl.url;a.target='_blank';a.rel='noopener';a.textContent=pl.url.replace(/^https?:\/\//,'').replace(/\/$/,'');
 const u=document.createElement('span');u.className='muted';u.textContent=T('važi do ','valid until ')+new Date(pl.until*1000).toLocaleString(LANG==='en'?'en-GB':'sr-Latn-RS',{day:'numeric',month:'numeric',hour:'2-digit',minute:'2-digit'});
 const cp=document.createElement('button');cp.className='ghost sm';cp.textContent=T('Kopiraj','Copy');cp.onclick=async()=>{try{await navigator.clipboard.writeText(pl.url);cp.textContent=T('Kopirano','Copied')}catch(e){}};
 const rm=document.createElement('button');rm.className='danger sm';rm.textContent=T('Ukloni link','Remove link');rm.onclick=async()=>{rm.disabled=true;try{await post('/api/previewlink',{stop:true})}catch(e){await modal(e.message,{cancel:false})}refresh()};
 box.append(l,a,u,cp,rm)}
$('plink').onclick=async()=>{const days=await plDialog();if(!days)return;const b=$('plink'),m=$('pubMsg');b.disabled=true;m.className='msg';txt(m,T('Pravim link za pregled…','Making the preview link…'));
 try{const ck=await runCheck(false).catch(()=>null);if(ck&&ck.errors&&!await chkDialog(ck,T('Napravi link ipak','Make the link anyway'))){txt(m,'');b.disabled=false;return}
  const r=await post('/api/previewlink',{dir:$('dir').value,days});txt(m,T('Link za pregled je spreman.','The preview link is ready.'));showPL(r);try{await navigator.clipboard.writeText(r.url)}catch(e){}}
 catch(e){m.className='msg err';txt(m,e.message)}b.disabled=false};

function schDialog(text,okText){return new Promise(res=>{const d=document.createElement('dialog');d.className='mdl';
 const h=document.createElement('p');h.textContent=text||T('Sajt iz foldera, onakav kakav je sada, čeka na kapiji i objavljuje se u zadato vreme, i kad je tvoj računar ugašen. Jedna zakazana objava po sajtu; nova zamenjuje staru.','The site from the folder, as it is now, waits on the gateway and is published at the chosen time, also when your computer is off. One scheduled publication per site; a new one replaces the old.');d.appendChild(h);
 const i=document.createElement('input');i.type='datetime-local';const pad=x=>String(x).padStart(2,'0');const loc=t=>t.getFullYear()+'-'+pad(t.getMonth()+1)+'-'+pad(t.getDate())+'T'+pad(t.getHours())+':'+pad(t.getMinutes());
 const t0=new Date(Date.now()+3600e3);t0.setMinutes(0);i.value=loc(t0);i.min=loc(new Date(Date.now()+120e3));d.appendChild(i);
 const br=document.createElement('div');br.className='mdl-row';const done=v=>{d.close();d.remove();res(v)};
 const c=document.createElement('button');c.className='ghost';c.textContent=T('Odustani','Cancel');c.onclick=()=>done(0);
 const ok=document.createElement('button');ok.textContent=okText||T('Zakaži','Schedule');ok.onclick=()=>{const t=new Date(i.value).getTime();if(t)done(Math.floor(t/1000))};br.append(c,ok);d.appendChild(br);
 d.addEventListener('cancel',e=>{e.preventDefault();done(0)});document.body.appendChild(d);d.showModal();i.focus()})}
function showSch(si){const box=$('schInfo');box.textContent='';box.hidden=!si;if(!si)return;
 const l=document.createElement('span');l.textContent=T('Zakazana objava:','Scheduled publication:');const b=document.createElement('b');b.textContent=new Date(si.at*1000).toLocaleString(LANG==='en'?'en-GB':'sr-Latn-RS',{weekday:'short',day:'numeric',month:'numeric',hour:'2-digit',minute:'2-digit'});box.append(l,b);
 if(si.error){const e=document.createElement('span');e.className='err';e.textContent=T('nije uspela: ','failed: ')+si.error;box.appendChild(e)}
 const x=document.createElement('button');x.className='danger sm';x.textContent=T('Otkaži','Cancel');x.onclick=async()=>{x.disabled=true;try{await post('/api/schedule',{cancel:true})}catch(e){await modal(e.message,{cancel:false})}refresh()};box.appendChild(x)}
$('sched').onclick=async()=>{const at=await schDialog();if(!at)return;const b=$('sched'),m=$('pubMsg');b.disabled=true;m.className='msg';txt(m,T('Šaljem zakazanu verziju kapiji…','Sending the scheduled version to the gateway…'));
 try{const ck=await runCheck(false).catch(()=>null);if(ck&&ck.errors&&!await chkDialog(ck,T('Zakaži ipak','Schedule anyway'))){txt(m,'');b.disabled=false;return}
  const r=await post('/api/schedule',{dir:$('dir').value,at});txt(m,T('Objava je zakazana.','The publication is scheduled.'));showSch(r)}catch(e){m.className='msg err';txt(m,e.message)}b.disabled=false};
$('prOn').onchange=async()=>{const on=$('prOn').checked,m=$('prMsg');
 if(on){window._privOpen=true;$('prBox').hidden=false;$('prPw').focus();return}
 window._privOpen=false;$('prBox').hidden=true;if(!window._priv)return;
 if(!await mAsk(T('Sajt će ponovo biti javan, svima bez lozinke. Nastaviti?','The site will be public again, to everyone without a password. Continue?'),T('Ukloni lozinku','Remove password'))){$('prOn').checked=true;$('prBox').hidden=false;return}
 m.className='msg';txt(m,T('Objavljujem…','Publishing…'));try{await post('/api/private',{on:false});txt(m,T('Sajt je ponovo javan.','The site is public again.'))}catch(e){m.className='msg err';txt(m,e.message)}refresh()};
$('prSave').onclick=async()=>{const m=$('prMsg'),b=$('prSave');b.disabled=true;m.className='msg';txt(m,T('Objavljujem…','Publishing…'));
 try{await post('/api/private',{on:true,password:$('prPw').value});$('prPw').value='';window._privOpen=false;txt(m,T('Sajt je privatan. Pošalji lozinku onima koji treba da ga vide.','The site is private. Send the password to those who should see it.'))}catch(e){m.className='msg err';txt(m,e.message)}b.disabled=false;refresh()};

function dnsTable(d){const t=document.createElement('table');t.className='dns';const head=document.createElement('tr');[T('Vrsta','Type'),T('Ime (host)','Name (host)'),T('Vrednost','Value')].forEach(h=>{const th=document.createElement('th');th.textContent=h;head.appendChild(th)});t.appendChild(head);
 const parts=d.domain.split('.'),host=d.host||(parts.length>2?parts[0]:'@'),txtHost=d.txt_host||('_moba'+(host==='@'?'':'.'+host)),zone=d.zone||parts.slice(-2).join('.');
 // a provider that lets the domain itself point by name (CNAME flattening, ALIAS) does not tie it to the server's address
 const ar=d.apex_record,apexRow=note=>ar?[ar,'@',d.target+T('  ('+(ar==='CNAME'?(d.provider||'DNS')+' ga sam pretvara u adresu':'ALIAS zapis')+'; ne zavisi od adrese servera'+(note?'; '+note:'')+')','  ('+(ar==='CNAME'?(d.provider||'the DNS')+' turns it into an address itself':'an ALIAS record')+'; it does not depend on the server’s address'+(note?'; '+note:'')+')')]:['A','@',(d.ips||T('(adresa servera)','(server address)'))+(note?'  ('+note+')':'')];
 const rows=[];if(host!=='@')rows.push(['CNAME',host,d.target]);else rows.push(apexRow(''));
 rows.push(['TXT',txtHost,d.txt_value]);
 if(host==='www')rows.push(apexRow(T('nije obavezno: '+zone+' bez www preusmerava na www','optional: '+zone+' without www redirects to www')));
 rows.forEach(r=>{const tr=document.createElement('tr');r.forEach((c,i)=>{const td=document.createElement('td');if(i===0){td.textContent=c}else{const k=document.createElement('code');k.textContent=c.split('  (')[0];k.title=T('Klikni da kopiraš','Click to copy');k.onclick=()=>navigator.clipboard&&navigator.clipboard.writeText(k.textContent);td.appendChild(k);const rest=c.split('  (')[1];if(rest){const s=document.createElement('div');s.className='muted';s.style.fontSize='12px';s.textContent='('+rest;td.appendChild(s)}}tr.appendChild(td)});t.appendChild(tr)});return t}
function dmLine(cls,text){const e=document.createElement('div');e.className=cls;e.style.cssText='margin-top:8px;font-size:14px';e.textContent=text;return e}
function showDomain(d){const box=$('dmState');box.textContent='';const has=d&&d.domain;$('dmForm').hidden=!!has;
 if(!$('dmRedir').matches(':focus'))$('dmRedir').checked=!!(d&&d.redirect);if(!has)return;const en=LANG==='en';
 if(d.state==='ok'){const r=document.createElement('div');r.className='dmok';const ok=document.createElement('span');ok.className='pill ok';ok.textContent=T('Povezan','Connected');
  const a=document.createElement('a');a.href=d.url;a.target='_blank';a.rel='noopener';a.textContent=d.url;r.append(ok,a);
  if(d.alt){const s=document.createElement('span');s.className='muted';s.textContent=T('i '+d.alt+' (preusmerava)','and '+d.alt+' (redirects)');r.appendChild(s)}
  const x=document.createElement('button');x.className='danger sm';x.textContent=T('Odveži domen','Disconnect domain');x.onclick=dmRemove;r.appendChild(x);box.appendChild(r);
  const day=u=>new Date(u*1000).toLocaleDateString(en?'en-GB':'sr-Latn-RS');
  if(d.cert_until)box.appendChild(dmLine('muted',T('https sertifikat važi do '+day(d.cert_until)+(d.cert_issuer?' ('+d.cert_issuer+')':'')+'; obnavlja se sam.','The https certificate is valid until '+day(d.cert_until)+(d.cert_issuer?' ('+d.cert_issuer+')':'')+'; it renews by itself.')));
  else if(d.cert_error)box.appendChild(dmLine('muted',T('https sertifikat se još pravi ili ga kapija ne vidi: ','The https certificate is still being made, or the gateway cannot see it: ')+d.cert_error));
  if(d.txt_missing)box.appendChild(dmLine('warn',T('TXT zapis '+d.txt_name+' je nestao iz DNS-a. Ako se ne vrati do '+day(d.txt_missing+3*86400)+', domen se isključuje. Vrati zapis kod svog DNS-a: Ime '+(d.txt_host||d.txt_name)+', vrednost '+d.txt_value+'.','The TXT record '+d.txt_name+' is gone from the DNS. Unless it is back by '+day(d.txt_missing+3*86400)+', the domain is disconnected. Add it again at your DNS: Name '+(d.txt_host||d.txt_name)+', value '+d.txt_value+'.')));
  if(d.problem)box.appendChild(dmLine('warn',T('Problem od '+day(d.problem_since)+': ','Problem since '+day(d.problem_since)+': ')+(en&&d.problem_en?d.problem_en:d.problem)+T('. Moba javlja i mejlom, ako je obaveštenje mejlom uključeno.','. Moba also tells you by email when email notification is on.')));
  box.appendChild(dmExtras(d));
  return}
 if(d.unregistered){const f=mk('div','sub');f.style.cssText='margin-top:10px;font-size:15px';const reg=d.registrable||d.domain;
  f.appendChild(mk('b','',T('Domen '+reg+' je slobodan: još ga niko nije kupio. ','The domain '+reg+' is free: nobody has bought it yet. ')));f.appendChild(document.createTextNode(T('Prvo ga kupi (registruj), pa dodaj zapise iz tabele.','Buy (register) it first, then add the records from the table.')));
  const bb=mk('div','');bb.style.marginTop='10px';const b=mk('button','',T('Kupi domen '+reg,'Buy the domain '+reg));b.onclick=()=>dmBuyInfo(reg);bb.appendChild(b);f.appendChild(bb);box.appendChild(f)}
 const h=document.createElement('p');h.style.margin='10px 0 0';h.textContent=T('Domen '+d.domain+' još nije povezan. Tamo gde se vodi DNS domena dodaj ove zapise:','The domain '+d.domain+' is not connected yet. Where the domain’s DNS is kept, add these records:');box.appendChild(h);
 box.appendChild(dnsTable(d));
 const p=document.createElement('div');p.className='sub';p.style.cssText='margin-top:10px;font-size:14px';
 if(d.provider){p.appendChild(mk('b','',T('DNS ovog domena vodi '+d.provider+'. ','This domain’s DNS is kept by '+d.provider+'. ')));p.appendChild(document.createTextNode(en?d.provider_how_en:d.provider_how))}
 else p.textContent=(d.ns?T('DNS ovog domena vode serveri '+d.ns+'. ','This domain’s DNS is kept by the servers '+d.ns+'. '):'')+T('Zapise dodaješ u panelu tog provajdera (na hostingu sa cPanel-om: Domains → Zone Editor). ','You add the records in that provider’s panel (on cPanel hosting: Domains → Zone Editor). ');
 if(d.unregistered)p.hidden=true;
 p.appendChild(mk('div','muted',T('U polje „Ime“ upiši tačno ono iz tabele: većina panela sama dodaje '+(d.zone||'domen')+' na kraj.','In the “Name” field type exactly what the table says: most panels add '+(d.zone||'the domain')+' at the end by themselves.')));box.appendChild(p);
 if(d.mx)box.appendChild(dmLine('muted',T('Na ovom domenu radi mejl ('+d.mx+'). Mejl zapise (MX) ne diraj i ne menjaj servere imena: dodaj samo zapise iz tabele, pa mejl nastavlja da radi.','This domain has email ('+d.mx+'). Do not touch the email (MX) records or change the name servers: add only the records from the table, and email keeps working.')));
 box.appendChild(dmLine('muted',T('Promene u DNS-u mogu da traju do sat vremena; Moba proverava sama na 10 minuta.','DNS changes can take up to an hour; Moba checks by itself every 10 minutes.')));
 if(d.error){const e=dmLine('err',T('Sada: ','Now: ')+(en&&d.error_en?d.error_en:d.error));box.appendChild(e)}
 const r=document.createElement('div');r.className='dmok';const c=document.createElement('button');c.textContent=T('Proveri sada','Check now');
 c.onclick=async()=>{c.disabled=true;const m=$('dmMsg');m.className='msg';txt(m,T('Proveravam…','Checking…'));try{const x=await post('/api/domain',{});txt(m,x.state==='ok'?T('Domen je povezan.','The domain is connected.'):'');showDomain(x)}catch(e){m.className='msg err';txt(m,e.message)}c.disabled=false};
 const x=document.createElement('button');x.className='ghost sm';x.textContent=T('Odustani','Cancel');x.onclick=dmRemove;r.append(c,x);box.appendChild(r)}
// Buying a domain through Moba is not ready yet: say so, and what to do meanwhile.
function dmBuyInfo(dom){return modal(T('Kupovina domena kroz Mobu je u pripremi…','Buying a domain through Moba is coming soon…')+'\n\n'+T('Do tada '+(dom?'domen '+dom:'domen')+' možeš da kupiš (registruješ) kod bilo kog registra domena, pa ga ovde povežeš.','Until then you can buy (register) '+(dom?'the domain '+dom:'a domain')+' from any domain registrar and connect it here.'),{cancel:false})}
$('dmBuy').onclick=()=>dmBuyInfo('');
var SLD=['co.rs','org.rs','edu.rs','in.rs','ac.rs','co.me','net.me','org.me','com.mk','org.mk','com.ba','co.ba','co.uk','org.uk','com.au','co.at','com.tr','com.pl'];
function apexOf(d){const l=d.split('.');return l.length>=3&&SLD.includes(l.slice(-2).join('.'))?l.slice(-3).join('.'):l.slice(-2).join('.')}
$('dmIn').oninput=()=>{const v=$('dmIn').value.trim().toLowerCase().replace(/^https?:\/\//,'').replace(/\/.*$/,''),h=$('dmHint');
 const apex=v.includes('.')&&apexOf(v)===v;h.hidden=!apex;if(apex)h.textContent=T('Savet: poveži www.'+v+'. Tada '+v+' bez www preusmerava na www, a kod www ne zavisiš od adrese servera: ako se kapija ikad preseli, ne moraš ništa da menjaš u DNS-u.','Tip: connect www.'+v+'. Then '+v+' without www redirects to www, and www does not depend on the server’s address: if the gateway ever moves, you do not need to change anything in the DNS.')};
// More domains that lead to the same site (each redirects to the main domain).
function dmExtras(d){const w=mk('div','');w.style.cssText='margin-top:18px;border-top:1px solid var(--line);padding-top:14px';const en=LANG==='en';
 w.appendChild(mk('b','',T('Drugi domeni koji vode na ovaj sajt','Other domains that lead to this site')));
 const i=mk('div','muted',T('Npr. ista firma sa .com ili starim imenom. Svaki preusmerava na '+d.domain+', pa posetioci i Google vide jednu adresu. Najviše 5.','E.g. the same company with .com or an old name. Each redirects to '+d.domain+', so visitors and Google see one address. Up to 5.'));i.style.cssText='font-size:13px;margin:4px 0 8px';w.appendChild(i);
 (d.extra||[]).forEach(x=>{const r=mk('div','dmok');const p=mk('span','pill '+(x.state==='ok'?'ok':'old'),x.state==='ok'?T('Preusmerava','Redirects'):T('Čeka DNS','Waiting for DNS'));
  r.append(p,mk('b','',x.domain));if(x.alt)r.appendChild(mk('span','muted',T('i '+x.alt,'and '+x.alt)));
  const rm=mk('button','ghost sm',T('Ukloni','Remove'));rm.onclick=async()=>{rm.disabled=true;try{showDomain(await post('/api/domain',{extra:x.domain,extra_remove:true}))}catch(e){const m=$('dmMsg');m.className='msg err';txt(m,e.message);rm.disabled=false}};r.appendChild(rm);w.appendChild(r);
  if(x.state!=='ok'){if(x.unregistered){const b=mk('button','sm',T('Kupi domen '+x.registrable,'Buy the domain '+x.registrable));b.onclick=()=>dmBuyInfo(x.registrable);w.appendChild(b)}
   else w.appendChild(dnsTable({domain:x.domain,host:x.host,txt_host:x.txt_host,zone:x.zone,target:d.target,ips:d.ips,txt_value:d.txt_value}));
   if(x.error)w.appendChild(dmLine('err',T('Sada: ','Now: ')+(en&&x.error_en?x.error_en:x.error)))}
  else if(x.txt_missing)w.appendChild(dmLine('warn',T('TXT zapis '+x.txt_name+' je nestao iz DNS-a; vrati ga, inače se domen isključuje za 3 dana.','The TXT record '+x.txt_name+' is gone from the DNS; add it again, or the domain is disconnected in 3 days.')))});
 if((d.extra||[]).length<5){const row=mk('div','row');row.style.cssText='gap:10px;margin-top:10px';const inp=document.createElement('input');inp.type='text';inp.placeholder='mojafirma.com';inp.autocomplete='off';inp.spellcheck=false;inp.style.flex='1';
  const add=mk('button','ghost',T('Dodaj domen','Add domain'));add.onclick=async()=>{const v=inp.value.trim();if(!v)return;add.disabled=true;const m=$('dmMsg');m.className='msg';txt(m,T('Proveravam domen…','Checking the domain…'));
   try{const x=await post('/api/domain',{extra:v});txt(m,'');window._dmk=JSON.stringify(x);showDomain(x)}catch(e){m.className='msg err';txt(m,e.message)}add.disabled=false};
  inp.onkeydown=e=>{if(e.key==='Enter')add.click()};row.append(inp,add);w.appendChild(row)}
 return w}
async function dmRemove(){if(!await mAsk(T('Odvezati domen? Sajt ostaje na adresi na kapiji.','Disconnect the domain? The site stays at its gateway address.'),T('Odveži','Disconnect')))return;const m=$('dmMsg');try{await post('/api/domain',{remove:true});txt(m,'');showDomain(null)}catch(e){m.className='msg err';txt(m,e.message)}refresh()}
$('dmGo').onclick=async()=>{const b=$('dmGo'),m=$('dmMsg');b.disabled=true;m.className='msg';txt(m,T('Proveravam domen…','Checking the domain…'));
 try{const d=await post('/api/domain',{domain:$('dmIn').value,redirect:$('dmRedir').checked});txt(m,d.state==='ok'?T('Domen je povezan.','The domain is connected.'):'');showDomain(d)}catch(e){m.className='msg err';txt(m,e.message)}b.disabled=false};
$('dmRedir').onchange=async()=>{const s=window._dm;if(!s||!s.domain)return;const m=$('dmMsg');try{const d=await post('/api/domain',{domain:s.domain,redirect:$('dmRedir').checked});showDomain(d);txt(m,'')}catch(e){m.className='msg err';txt(m,e.message)}};

function fmtWhen(sec){return new Date(sec*1000).toLocaleString(LANG==='en'?'en-GB':'sr-Latn-RS',{weekday:'short',day:'numeric',month:'numeric',hour:'2-digit',minute:'2-digit'})}
function showExp(at){const box=$('expInfo');box.textContent='';box.hidden=!at;if(!at)return;const l=document.createElement('span');l.textContent=T('Sajt se uklanja sa mreže:','The site goes off the network:');const b=document.createElement('b');b.textContent=fmtWhen(at);
 const x=document.createElement('button');x.className='ghost sm';x.textContent=T('Otkaži','Cancel');x.onclick=async()=>{x.disabled=true;try{await post('/api/expire',{at:0})}catch(e){await modal(e.message,{cancel:false})}refresh()};box.append(l,b,x)}
$('expBtn').onclick=async()=>{const at=await schDialog(T('Sajt se u zadato vreme sam uklanja sa mreže (na kapiji i kod komšija), i kad je tvoj računar ugašen. Fajlovi i podaci na računaru ostaju, a sajt vraćaš običnom objavom.','At the set time the site takes itself off the network (gateway and neighbours), also when your computer is off. Files and data on your computer stay; you bring the site back by publishing.'),T('Zakaži uklanjanje','Schedule removal'));if(!at)return;
 const m=$('pubMsg');try{await post('/api/expire',{at});m.className='msg';txt(m,T('Uklanjanje je zakazano.','The removal is scheduled.'))}catch(e){m.className='msg err';txt(m,e.message)}refresh()};
$('optImg').onchange=async()=>{try{await post('/api/settings',{optimize_images:$('optImg').checked})}catch(e){const m=$('pubMsg');m.className='msg err';txt(m,e.message)}};
function showAL(l){const box=$('alInfo');box.textContent='';box.hidden=!l||l.until*1000<Date.now();if(box.hidden)return;
 const a=document.createElement('a');a.href=l.url;a.target='_blank';a.rel='noopener';a.textContent=l.url.replace(/^https?:\/\//,'');a.style.wordBreak='break-all';
 const u=document.createElement('span');u.className='muted';u.textContent=T('važi do ','valid until ')+fmtWhen(l.until);
 const cp=document.createElement('button');cp.className='ghost sm';cp.textContent=T('Kopiraj','Copy');cp.onclick=async()=>{try{await navigator.clipboard.writeText(l.url);cp.textContent=T('Kopirano','Copied')}catch(e){}};box.append(a,u,cp)}
$('alMake').onclick=async()=>{const m=$('prMsg');try{const r=await post('/api/accesslink',{days:+$('alDays').value});showAL(r.link);try{await navigator.clipboard.writeText(r.link.url)}catch(e){}m.className='msg';txt(m,T('Link za ulaz je napravljen i kopiran. Ko ga otvori, ulazi bez lozinke dok link važi.','The entry link is made and copied. Whoever opens it gets in without the password while it is valid.'))}catch(e){m.className='msg err';txt(m,e.message)}};
$('alRevoke').onclick=async()=>{if(!await mAsk(T('Poništiti sve linkove za ulaz? Ko je ušao preko njih, moraće da upiše lozinku.','Revoke all entry links? Whoever came in through them will have to enter the password.'),T('Poništi','Revoke')))return;const m=$('prMsg');try{await post('/api/accesslink',{revoke:true});showAL(null);m.className='msg';txt(m,T('Svi linkovi za ulaz su poništeni.','All entry links are revoked.'))}catch(e){m.className='msg err';txt(m,e.message)}};
$('autoSel').onchange=async()=>{const v=+$('autoSel').value;try{await post('/api/settings',{auto_publish:v})}catch(e){const m=$('pubMsg');m.className='msg err';txt(m,e.message)}refresh()};
$('chk').onclick=async()=>{const b=$('chk');b.disabled=true;try{await runCheck(true)}catch(e){const m=$('pubMsg');m.className='msg err';txt(m,e.message)}b.disabled=false};
$('prev').onclick=async()=>{const w=window.open('about:blank','_blank');try{const r=await post('/api/preview',{dir:$('dir').value});if(w)w.location=r.url;else location.href=r.url}catch(e){if(w)w.close();const m=$('pubMsg');m.className='msg err';txt(m,e.message)}};
function fmtT(v){return new Date(Number(v)/1e6).toLocaleString(LANG==='en'?'en-GB':'sr-Latn-RS',{day:'numeric',month:'numeric',year:'numeric',hour:'2-digit',minute:'2-digit'})}
// 0.30.0: differences between two publishes (a file list; a click shows the changed lines)
function hLabel(v,i,n){return '#'+(n-i)+' · '+fmtT(v.version)}
function hFiles(c,a,b){const box=document.createElement('div');box.className='hfl';const out=document.createElement('div');
 const add=(list,sign,cls)=>list.slice(0,300).forEach(f=>{const x=document.createElement('a');x.className=cls;x.textContent=sign+' '+f;x.tabIndex=0;x.setAttribute('role','button');
  const go=()=>hDiff(out,a,b,f);x.onclick=go;x.onkeydown=e=>{if(e.key==='Enter')go()};box.appendChild(x)});
 add(c.changed,'~','');add(c.added,'+','ad');add(c.removed,'−','rm');box.appendChild(out);return box}
async function hDiff(out,a,b,f){out.textContent='';const w=document.createElement('div');w.className='hdf';out.appendChild(w);const hd=document.createElement('div');hd.className='hd';w.appendChild(hd);txt(hd,f+' …');
 let d;try{const r=await fetch('/api/history/diff?a='+encodeURIComponent(a)+'&b='+encodeURIComponent(b)+'&file='+encodeURIComponent(f));if(!r.ok)throw new Error((await r.text()).trim());d=await r.json()}catch(e){txt(hd,f+': '+e.message);return}
 const kb=x=>(x/1024).toFixed(x<10240?1:0)+' KB';
 let head=f+' · ';if(!d.in_a)head+=T('nov fajl','new file');else if(!d.in_b)head+=T('obrisan','deleted');else head+='+'+d.added+' −'+d.removed;
 if(d.kind==='binarni')head=f+' · '+T('slika ili drugi fajl koji nije tekst','an image or another file that is not text')+': '+(d.in_a?kb(d.size_a):'–')+' → '+(d.in_b?kb(d.size_b):'–');
 if(d.kind==='prevelik')head=f+' · '+T('prevelik ili previše izmena za prikaz red po red','too big or too many changes to show line by line')+': '+kb(d.size_a)+' → '+kb(d.size_b);
 if(d.kind==='isti')head=f+' · '+T('isti u obe verzije','the same in both versions');
 const cl=document.createElement('button');cl.className='ghost sm';cl.style.cssText='float:right;padding:0 8px';cl.textContent='×';cl.setAttribute('aria-label',T('Zatvori','Close'));cl.onclick=()=>{out.textContent=''};hd.textContent=head;hd.appendChild(cl);
 (d.lines||[]).forEach(l=>{if(l.op==='…'){const g=document.createElement('div');g.className='g';g.textContent='…';w.appendChild(g);return}
  const row=document.createElement('div');row.className='l'+(l.op==='+'?' p':l.op==='-'?' m':'');const n=document.createElement('span');n.className='n';n.textContent=(l.a||'')+' '+(l.b||'');
  const t=document.createElement('span');t.className='t';t.textContent=(l.op===' '?'  ':l.op+' ')+(l.t||'');row.append(n,t);w.appendChild(row)})}
async function hCompare(){const a=$('hA').value,b=$('hB').value,out=$('hOut');out.textContent='';if(!a||!b||a===b)return;
 let r;try{const x=await fetch('/api/history/diff?a='+encodeURIComponent(a)+'&b='+encodeURIComponent(b));if(!x.ok)throw new Error((await x.text()).trim());r=await x.json()}catch(e){txt(out,e.message);return}
 const c=r.change,box=document.createElement('div');box.className='msg';const n=c.added.length+c.changed.length+c.removed.length;
 txt(box,n?(c.changed.length+T(' izmenjenih, ',' changed, ')+c.added.length+T(' novih, ',' new, ')+c.removed.length+T(' obrisanih. Klikni fajl da vidiš šta je u njemu drugačije.',' deleted. Click a file to see what is different in it.')):T('Fajlovi su isti u obe verzije.','The files are the same in both versions.'));
 out.appendChild(box);if(n)out.appendChild(hFiles(c,a,b))}
$('hGo').onclick=hCompare;
// ---- 0.31.0: the site builder ----
let GB=null,gbOpen=null,gbTimer=null,gbScroll=0;
const GB_NAMES={hero:['Naslovni deo','Hero'],onama:['O nama','About'],usluge:['Usluge i cene','Services and prices'],galerija:['Galerija','Gallery'],radovi:['Radovi','Works'],blog:['Blog','Blog'],tim:['Tim','Team'],recenzije:['Recenzije','Reviews'],pitanja:['Česta pitanja','FAQ'],termini:['Zakazivanje termina','Booking'],zauzetost:['Slobodni datumi','Free dates'],upit:['Upit / forma','Enquiry / form'],kontakt:['Kontakt','Contact']};
const GB_PAL=[['#7a3b69','#c9a227','Šljiva i med','Plum and honey'],['#1f5bd8','#ff8a3d','More i narandža','Sea and orange'],['#2f5d3a','#b8862b','Šuma','Woodland'],['#d6336c','#f5a623','Sorbet','Sorbet'],['#0f7a6b','#f2b134','Tirkiz i sunce','Teal and sun'],['#1b3a5c','#c8102e','Jedriličarski klub','Yacht club'],['#8c2f39','#d9a441','Vino','Wine'],['#2b2b2b','#e4572e','Grafit','Graphite'],['#5b3cc4','#22b5a5','Lavanda i menta','Lavender and mint'],['#b4532a','#2f6b4f','Terakota','Terracotta'],['#5c7a5a','#c97b4a','Žalfija','Sage'],['#22304a','#d4a017','Ponoć','Midnight'],['#b03a5b','#6b8f71','Ruža i list','Rose and leaf'],['#0e6e8c','#d8a25e','Pesak i more','Sand and sea'],['#6f4e37','#3b8686','Kafa','Coffee'],['#3d405b','#e07a5f','Kamin','Fireside']];
let gbFocus=null,gbSug=0;
const GB_KINDTXT={blog:['Tekstovi sa svojim stranicama, o meni, poruka','Posts with pages of their own, about me, message'],portfolio:['Radovi sa filterom, cene, upit za saradnju','Works with a filter, prices, enquiry'],frizer:['Termini, cenovnik, galerija','Bookings, price list, gallery'],restoran:['Jelovnik, rezervacija stola','Menu, table booking'],radnja:['Ponuda, porudžbina sa kodom','Offer, order with a code'],majstor:['Usluge, zahtev za ponudu','Services, quote request'],skola:['Programi, prijava','Courses, sign-up'],smestaj:['Cene, slobodni datumi, upit','Prices, free dates, enquiry'],proslave:['Paketi, slobodni termini','Packages, free slots'],oprema:['Katalog, upit za najam','Catalogue, rental enquiry'],prazno:['Samo naslov i kontakt','Only a title and contact']};
function gbName(t){const n=GB_NAMES[t]||[t,t];return T(n[0],n[1])}
function gbHelpURL(){return (GWURL||'https://mobaweb.net')+'/pristup.html?k=izrada#forma'}
// 0.39.0: a published site keeps its template: a new one is a new site in Moba
function gbLockNote(){const pub=GB.pub||{};document.querySelectorAll('.gblock').forEach(x=>x.remove());if(!pub.state)return;
 const d=mk('div','msg gblock');d.appendChild(mk('div','',pub.state==='builder'?T('Ovaj sajt je objavljen iz graditelja. Tekst, delove, stil i boje menjaš slobodno, a za drugi šablon napravi nov sajt u Mobi: on dobija svoju adresu, svoje Podatke, forme i rezervacije, pa se ništa ne meša. (Promena šablona i brisanje rade kad sajt ukloniš sa mreže na Objavi.)','This site is published from the builder. Change the text, parts, style and colours freely; for another template make a new site in Moba: it gets its own address, Data, forms and bookings, so nothing mixes. (Changing the template and deleting work once you take the site off the network under Publish.)'):T('Na ovom sajtu je već objavljen sajt iz foldera '+pub.dir+'. Novi sajt napravi kao poseban sajt u Mobi: dobija svoju adresu, svoje Podatke, forme i rezervacije, pa se ništa ne meša sa postojećim. (Ako baš hoćeš da postojeći zameniš sajtom iz graditelja, prvo ga ukloni sa mreže na Objavi.)','A site from the folder '+pub.dir+' is already published here. Make the new one as a separate site in Moba: it gets its own address, Data, forms and bookings, so nothing mixes with the present one. (If you really want to replace it with a site from the builder, first take it off the network under Publish.)')));
 const full=typeof SITES!=='undefined'&&SITES.length>=(SMAX||5);const b=mk('button','sm',T('Napravi nov sajt u Mobi','Make a new site in Moba'));b.type='button';b.style.marginTop='8px';b.disabled=full;b.onclick=gbNewSite;d.appendChild(b);
 if(full)d.appendChild(mk('div','muted',T('Ova Moba već ima '+SITES.length+' sajtova, koliko najviše može.','This Moba already has '+SITES.length+' sites, the most it can.')));
 const at=GB.site?$('gbWork'):$('gbStart');at.insertBefore(d,at.children[1]||null)}
async function gbNewSite(){if(!await mAsk(T('Napraviti nov sajt u ovoj Mobi i otvoriti graditelj na njemu? Postojeći sajt ostaje kakav je.','Make a new site in this Moba and open the builder on it? The present site stays as it is.'),T('Napravi nov sajt','Make a new site')))return;
 try{await post('/api/sajtovi/novi',{});try{sessionStorage.setItem('gbOpen','1')}catch(e){}location.reload()}catch(e){await modal(e.message,{cancel:false})}}
// "iz graditelja" beside the builder's own collections and forms (0.39.0)
let GBMADE=null;async function gbMade(){try{const j=await (await fetch('/api/graditelj')).json();GBMADE=new Set(j.site&&j.site.tracked?j.site.made||[]:[])}catch(e){GBMADE=new Set()}return GBMADE}
async function loadGB(){try{const r=await fetch('/api/graditelj');if(!r.ok)throw new Error((await r.text()).trim());GB=await r.json()}catch(e){return}
 $('gbHelp').href=gbHelpURL();const has=!!GB.site;$('gbStart').hidden=has;$('gbWork').hidden=!has;
 const pub=GB.pub||{};gbLockNote();
 if(!has){const k=$('gbKinds');k.textContent='';k.hidden=!!pub.state;if(!pub.state)GB.kinds.forEach(x=>{const b=mk('button','',x.Name);b.type='button';const d=GB_KINDTXT[x.ID];if(d)b.appendChild(mk('small','',T(d[0],d[1])));b.onclick=()=>gbStart(x.ID);k.appendChild(b)});return}
 const sel=$('gbKind');sel.textContent='';GB.kinds.forEach(x=>{const o=document.createElement('option');o.value=x.ID;o.textContent=x.Name;sel.appendChild(o)});sel.value=GB.site.kind;
 sel.disabled=!!pub.state;$('gbDel').disabled=pub.state==='builder';$('gbDel').title=pub.state==='builder'?T('Sajt je objavljen; prvo ga ukloni sa mreže na Objavi','The site is published; first take it off the network under Publish'):'';
 gbFonts();gbStyleDD();
 {const fs=$('gbFont');fs.textContent='';const st0=GB.styles.find(x=>x.id===GB.site.style);const o=document.createElement('option');o.value='';o.textContent=T('Kao u stilu','As in the style')+(st0?' ('+(st0.head===st0.body?st0.head:st0.head+' + '+st0.body)+')':'');fs.appendChild(o);(GB.fonts||[]).forEach(f=>{const x=document.createElement('option');x.value=f.id;x.textContent=f.name;fs.appendChild(x)});fs.value=GB.site.font||''}
 $('gbAcc').value=GB.site.accent||GB.accent||'#7a3b69';$('gbAcc2').value=GB.site.accent2||GB.site.accent||GB.accent||'#7a3b69';gbPal();$('gbLogoTxt').textContent=GB.site.logo||T('Bez logoa','No logo');
 $('gbEn').checked=!!GB.site.english;$('gbScrEn').hidden=!GB.site.english;$('gbNoteEn').hidden=!GB.site.english;$('gbNoteEn').value=GB.site.hours_note_en||'';
 $('gbViber').checked=!!GB.site.viber;$('gbIg').value=GB.site.instagram||'';$('gbFb').value=GB.site.facebook||'';$('gbNote').value=GB.site.hours_note||'';
 gbList();gbAddSel();
 {const box=$('gbBizBox');if(!box.dataset.done){try{const x=await (await fetch('/api/seo')).json();seoBiz(box,x.biz||{},()=>{gbFocus=(GB.site.sections.find(y=>y.type==='kontakt')||{}).id||null;gbReload()});box.querySelectorAll('details').forEach(d=>{d.open=true});box.dataset.done='1'}catch(e){}}}
 gbReload()}
async function gbStart(kind){if(GB&&GB.site){if(!await gbDelete(kind))return loadGB()}
 try{await post('/api/graditelj',{start:kind});$('gbBizBox').dataset.done='';$('gbBizBox').textContent='';await loadGB()}catch(e){await modal(e.message,{cancel:false})}}
$('gbKind').onchange=()=>gbStart($('gbKind').value);
// 0.34.0: the style, typefaces and colours of the kind of business, the text stays
$('gbRestart').onclick=()=>{const k=(GB.kinds||[]).find(x=>x.ID===GB.site.kind);GB.site.style=(k&&k.Style)||'klasika';GB.site.accent='';GB.site.accent2='';GB.site.font='';gbSave(true);loadGB()};
$('gbFont').onchange=()=>{GB.site.font=$('gbFont').value;gbSave(true)};
$('gbDel').onclick=async()=>{if(await gbDelete(''))loadGB()};
// only one of the three cards open (also where <details name> is not known)
document.querySelectorAll('.gbacc').forEach(d=>d.addEventListener('toggle',()=>{if(d.open)document.querySelectorAll('.gbacc').forEach(o=>{if(o!==d)o.open=false})}));
// 0.34.0: delete the site, and tick what goes with it (the collections, forms and calendars it uses)
async function gbDelete(next){let L;try{const r=await fetch('/api/graditelj/obrisi');if(!r.ok)throw new Error((await r.text()).trim());L=await r.json();L.items=L.items||[];if(L.locked)throw new Error(T('Sajt je objavljen iz graditelja: prvo ga ukloni sa mreže na Objavi.','The site is published from the builder: first take it off the network under Publish.'))}catch(e){await modal(e.message,{cancel:false});return false}
 return new Promise(res=>{const box=mk('div','gbpick hdlg gbdlg');const kn=next?((GB.kinds||[]).find(x=>x.ID===next)||{}).Name:'';
  box.appendChild(mk('b','',next?T('Nova delatnost: ','New kind of business: ')+kn:T('Obriši ovaj sajt','Delete this site')));
  box.appendChild(mk('div','muted',(next?T('Za novu delatnost trenutni sajt se briše. ','For a new kind of business the current site is deleted. '):'')+T('Briše se opis sajta (tekst, delovi, boje) i fotografije dodate u graditelju. Podaci o firmi za Google ostaju. ','The description of the site (text, parts, colours) and the photos added in the builder are deleted. The business details for Google stay. ')+(L.folder?T('Folder u koji je sajt izvezen ('+L.folder+') ostaje, ali više nije povezan sa graditeljem.','The folder the site was exported to ('+L.folder+') stays, but is no longer linked to the builder.'):'')));
  const g=mk('div','');g.style.cssText='flex:1;overflow:auto;margin-top:10px';const ins=[];
  if(L.items.length)g.appendChild(mk('div','',T('Obriši i ono što sajt koristi (označeno se briše, i ne može da se vrati; unapred je označeno samo ono što je napravio graditelj):','Delete also what the site uses (what is ticked goes, and cannot be brought back; ticked at first is only what the builder made):')));
  L.items.forEach(x=>{const la=mk('label','it');const c=document.createElement('input');c.type='checkbox';c.checked=!!x.mine;const d=mk('div','');
   const what={kolekcija:[T('Kolekcija u Podacima: ','Collection in the Data: ')+x.name,T('stavki: '+x.count,'items: '+x.count)],forma:[T('Forma: ','Form: ')+x.name,T('poruke koje su već stigle ostaju u Porukama','the messages already received stay in Messages')],kalendar:[T('Kalendar termina: ','Booking calendar: ')+x.name,x.count?T('zakazanih termina: '+x.count+'; posetioci više ne mogu da zakazuju, a ovi ostaju na spisku','booked: '+x.count+'; visitors can no longer book, these stay on the list'):T('posetioci više ne mogu da zakazuju','visitors can no longer book')]}[x.kind]||[x.name,''];
   d.append(mk('b','',what[0]),mk('small','',what[1]));if(!x.mine)d.appendChild(mk('small','',L.tracked?T('postojala je pre graditelja (možda je koristi drugi sajt); briše se samo ako je označiš','was there before the builder (another site may use it); deleted only if you tick it'):T('sajt je iz starije verzije, pa se ne zna da li ju je napravio graditelj; označi ako je samo njegova','the site is from an older version, so it is not known whether the builder made it; tick it if it is only the builder’s')));la.append(c,d);g.appendChild(la);ins.push([x,c])});
  const ft=mk('div','row');ft.style.cssText='gap:8px;justify-content:flex-end;margin-top:10px';const no=mk('button','ghost sm',T('Odustani','Cancel'));no.type='button';no.onclick=()=>{box.remove();res(false)};
  const ok=mk('button','sm danger',next?T('Obriši i počni','Delete and start'):T('Obriši sajt','Delete the site'));ok.type='button';
  ok.onclick=async()=>{ok.disabled=true;try{await post('/api/graditelj/obrisi',{items:ins.filter(([x,c])=>c.checked).map(([x])=>({kind:x.kind,name:x.name}))});box.remove();gbOpen=null;$('gbBizBox').dataset.done='';$('gbBizBox').textContent='';res(true)}catch(e){ok.disabled=false;await modal(e.message,{cancel:false})}};
  ft.append(no,ok);box.append(g,ft);document.body.appendChild(box)})}
$('gbAcc').oninput=()=>{GB.site.accent=$('gbAcc').value;gbPal();gbSave()};$('gbAcc2').oninput=()=>{GB.site.accent2=$('gbAcc2').value;gbPal();gbSave()};
$('gbAccReset').onclick=()=>{GB.site.accent='';GB.site.accent2='';const st=GB.styles.find(x=>x.id===GB.site.style);if(st){$('gbAcc').value=st.accent;$('gbAcc2').value=st.accent}gbPal();gbSave(true)};
function gbPal(){const a1=(GB.site.accent||'').toLowerCase(),a2=(GB.site.accent2||'').toLowerCase();
 const pi=p=>{const w=mk('span','pl');for(const c of [p[0],p[1],'']){const i=document.createElement('i');i.style.background=c||'#f4f4f4';w.appendChild(i)}const t=mk('span','tx');t.append(mk('b','',T(p[2],p[3])),mk('small','',p[0]+' · '+p[1]));return[w,t]};
 const cur=GB_PAL.find(p=>p[0]===a1&&p[1]===a2);
 gbDD('gbPal',GB_PAL,p=>p===cur,p=>pi(p),()=>cur?pi(cur):pi([a1||$('gbAcc').value,a2||$('gbAcc2').value,'Svoje boje','Own colours']),p=>{GB.site.accent=p[0];GB.site.accent2=p[1];$('gbAcc').value=p[0];$('gbAcc2').value=p[1];gbPal();gbSave(true)})}
// 0.35.0: a list that shows its colours (a native select cannot): the button shows the chosen item
function gbDD(id,items,isOn,draw,head,pick){const box=$(id);box.textContent='';const b=mk('button','');b.type='button';b.setAttribute('aria-haspopup','listbox');b.append(...head());box.appendChild(b);
 const close=()=>{const u=box.querySelector('ul');if(u)u.remove();b.setAttribute('aria-expanded','false');document.removeEventListener('click',out,true)};const out=e=>{if(!box.contains(e.target))close()};
 b.onclick=()=>{if(box.querySelector('ul'))return close();const u=document.createElement('ul');u.setAttribute('role','listbox');let act=-1;
  items.forEach((x,i)=>{const li=document.createElement('li');li.setAttribute('role','option');if(isOn(x)){li.className='on';act=i}li.append(...draw(x));li.onclick=()=>{close();pick(x)};u.appendChild(li)});
  box.appendChild(u);b.setAttribute('aria-expanded','true');document.addEventListener('click',out,true);const on=u.querySelector('.on');if(on)on.scrollIntoView({block:'nearest'});
  u.tabIndex=-1;u.focus();u.onkeydown=e=>{const L=u.children;if(e.key==='Escape'){close();b.focus()}else if(e.key==='ArrowDown'||e.key==='ArrowUp'){e.preventDefault();act=Math.max(0,Math.min(L.length-1,act+(e.key==='ArrowDown'?1:-1)));[...L].forEach((l,i)=>l.classList.toggle('act',i===act));L[act].scrollIntoView({block:'nearest'})}else if(e.key==='Enter'&&act>=0){e.preventDefault();L[act].click()}}}}
// the styles: the page colour, the ink, the accent, and "Aa" in the heading typeface
function gbStyleDD(){const sw=x=>{const w=mk('span','sw');w.style.cssText='background:'+x.paper+';color:'+x.ink+';border-color:'+x.line+';font-family:"'+x.head+'",sans-serif';w.appendChild(document.createTextNode('Aa'));const a=document.createElement('i');a.style.background=x.accent;const k=document.createElement('i');k.style.background=x.ink;w.append(a,k);const t=mk('span','tx');t.append(mk('b','',x.name),mk('small','',x.head===x.body?x.head:x.head+' + '+x.body));return[w,t]};
 const cur=()=>GB.styles.find(x=>x.id===GB.site.style)||GB.styles[0];
 gbDD('gbStyles',GB.styles,x=>x.id===GB.site.style,sw,()=>sw(cur()),x=>{GB.site.style=x.id;GB.site.accent='';GB.site.accent2='';const fo=$('gbFont').options[0];if(fo)fo.textContent=T('Kao u stilu','As in the style')+' ('+(x.head===x.body?x.head:x.head+' + '+x.body)+')';$('gbAcc').value=x.accent;$('gbAcc2').value=x.accent;gbStyleDD();gbPal();gbSave(true)})}
// the typefaces for the lists (from the builder, once)
function gbFonts(){if($('gbFontFaces'))return;const st=document.createElement('style');st.id='gbFontFaces';let css='';const fam=new Set();GB.styles.forEach(x=>{fam.add(x.head);fam.add(x.body)});
 fam.forEach(f=>{const sl=f.toLowerCase().replace(/ /g,'-');css+="@font-face{font-family:'"+f+"';font-weight:200 900;font-display:swap;src:url(/graditelj/pregled/slova/"+sl+"-latin-wght-normal.woff2) format('woff2');unicode-range:U+0000-00FF}@font-face{font-family:'"+f+"';font-weight:200 900;font-display:swap;src:url(/graditelj/pregled/slova/"+sl+"-latin-ext-wght-normal.woff2) format('woff2');unicode-range:U+0100-024F}";});
 st.textContent=css;document.head.appendChild(st)}
// a second colour that goes with the first: complementary, split, triad, analogous in turn
function hexHsl(h){const r=parseInt(h.slice(1,3),16)/255,g=parseInt(h.slice(3,5),16)/255,b=parseInt(h.slice(5,7),16)/255,mx=Math.max(r,g,b),mn=Math.min(r,g,b);let H=0,S=0,L=(mx+mn)/2;
 if(mx!==mn){const d=mx-mn;S=L>.5?d/(2-mx-mn):d/(mx+mn);H=mx===r?(g-b)/d+(g<b?6:0):mx===g?(b-r)/d+2:(r-g)/d+4;H*=60}return[H,S,L]}
function hslHex(H,S,L){const f=n=>{const k=(n+H/30)%12,a=S*Math.min(L,1-L),c=L-a*Math.max(-1,Math.min(k-3,9-k,1));return Math.round(c*255).toString(16).padStart(2,'0')};return'#'+f(0)+f(8)+f(4)}
$('gbAcc2Sug').onclick=()=>{const [H,S,L]=hexHsl($('gbAcc').value);const turn=[180,150,120,35][gbSug++%4];const c=hslHex((H+turn)%360,Math.max(.45,Math.min(.8,S)),Math.max(.4,Math.min(.58,L)));GB.site.accent2=c;$('gbAcc2').value=c;gbPal();gbSave(true)};
$('gbView').onclick=()=>{const scr=$('gbScr').querySelector('.on').dataset.v;window.open('/graditelj/pregled/'+scr+'?kao=objava','_blank','noopener')};
if(window.ResizeObserver)new ResizeObserver(()=>gbFit()).observe($('gbFrameBox'));
$('gbViber').onchange=()=>{GB.site.viber=$('gbViber').checked;gbSave()};
$('gbEn').onchange=()=>{GB.site.english=$('gbEn').checked;$('gbScrEn').hidden=!GB.site.english;$('gbNoteEn').hidden=!GB.site.english;if(!GB.site.english&&$('gbScr').querySelector('.on').dataset.v==='en/')$('gbScr').querySelector('button').click();gbList();gbSave(true)};
for(const [id,k] of [['gbIg','instagram'],['gbFb','facebook'],['gbNote','hours_note'],['gbNoteEn','hours_note_en']])$(id).oninput=()=>{GB.site[k]=$(id).value;gbSave()};
$('gbLogo').onclick=()=>gbPick(false,GB.site.logo?[GB.site.logo]:[],l=>{GB.site.logo=l[0]||'';$('gbLogoTxt').textContent=GB.site.logo||T('Bez logoa','No logo');gbSave()});
function gbAddSel(){const s=$('gbAddSel');s.textContent='';const have=GB.site.sections.map(x=>x.type);GB.types.forEach(t=>{if(t==='hero'&&have.includes('hero'))return;const o=document.createElement('option');o.value=t;o.textContent=gbName(t);s.appendChild(o)})}
$('gbAdd').onclick=async()=>{const t=$('gbAddSel').value;if(!t)return;let id=t,i=2;while(GB.site.sections.some(x=>x.id===id))id=t+'-'+(i++);const f={naslov:gbName(t)};
 if(['tim','recenzije','pitanja','radovi','blog'].includes(t)){try{const r=await post('/api/graditelj',{add:t});f.kolekcija=r.kolekcija;if(!(GB.collections||[]).includes(r.kolekcija))(GB.collections=GB.collections||[]).push(r.kolekcija)}catch(e){await modal(e.message,{cancel:false});return}}
 GB.site.sections.push({id,type:t,on:true,f});gbOpen=id;gbFocus=id;gbList();gbAddSel();gbSave(true)};
function gbList(){const L=$('gbList');L.textContent='';const S=GB.site.sections;
 S.forEach((x,i)=>{const p=mk('div','gbp'+(x.on?'':' off')+(gbOpen===x.id?' open':''));const h=mk('div','gbh');const n=mk('div','n');n.append(mk('b','',gbName(x.type)),mk('small','',x.f.naslov||''));n.onclick=()=>{gbOpen=gbOpen===x.id?null:x.id;gbList();if(gbOpen){gbFocus=x.id;gbScrollTo(x.id)}};
  const up=mk('button','mv','↑'),dn=mk('button','mv','↓');up.type=dn.type='button';up.title=T('Gore','Up');dn.title=T('Dole','Down');up.disabled=i===0;dn.disabled=i===S.length-1;
  up.onclick=()=>{S.splice(i-1,0,S.splice(i,1)[0]);gbList();gbSave(true)};dn.onclick=()=>{S.splice(i+1,0,S.splice(i,1)[0]);gbList();gbSave(true)};
  const sw=document.createElement('input');sw.type='checkbox';sw.checked=x.on;sw.title=T('Prikaži na sajtu','Show on the site');sw.onchange=()=>{x.on=sw.checked;p.classList.toggle('off',!x.on);gbSave(true)};
  h.append(n,up,dn,sw);p.appendChild(h);if(gbOpen===x.id)p.appendChild(gbFields(x,i));L.appendChild(p)})}
function gbInput(x,k,label,long,ph){const box=gbInput1(x,k,label,long,ph);if(!GB.site.english||k.endsWith('_en'))return box;const w=mk('div','');w.style.cssText='display:grid;gap:4px';w.append(box,gbInput1(x,k+'_en',label+T(' · engleski',' · English'),long,''));return w}
function gbInput1(x,k,label,long,ph){const la=mk('label','',label);const i=document.createElement(long?'textarea':'input');if(!long)i.type='text';i.value=x.f[k]||'';if(ph)i.placeholder=ph;i.oninput=()=>{x.f[k]=i.value;if(k==='naslov'){const sm=i.closest('.gbp').querySelector('small');if(sm)sm.textContent=i.value}gbSave()};la.appendChild(i);return la}
function gbSelect(x,k,label,opts,empty){const la=mk('label','',label);const s=document.createElement('select');if(empty){const o=document.createElement('option');o.value='';o.textContent=empty;s.appendChild(o)}
 opts.forEach(v=>{const o=document.createElement('option');if(Array.isArray(v)){o.value=v[0];o.textContent=v[1]}else{o.value=o.textContent=v}s.appendChild(o)});s.value=x.f[k]||'';s.onchange=()=>{x.f[k]=s.value;gbSave(true)};la.appendChild(s);return la}
function gbShape(x){const box=mk('div','');box.style.cssText='display:grid;gap:6px';const img=x.f.slika;if(!img)return box;
 const sel=gbSelect(x,'slika_odnos',T('Oblik slike na sajtu','Shape of the picture on the site'),[['4/5',T('Uspravna 4:5','Portrait 4:5')],['3/4',T('Uspravna 3:4','Portrait 3:4')],['1/1',T('Kvadrat','Square')],['4/3',T('Položena 4:3','Landscape 4:3')],['3/2',T('Položena 3:2','Landscape 3:2')],['16/9',T('Široka 16:9','Wide 16:9')],['auto',T('Kao fotografija (ne seče se)','As the photo (not cropped)')]],T('— kao u stilu —','— as in the style —'));box.appendChild(sel);
 const fo=mk('div','gbfoc');const im=document.createElement('img');im.src='/api/slike?g=1&f='+encodeURIComponent(img);im.alt='';const dot=document.createElement('i');fo.append(im,dot);
 const place=()=>{const m=/^(\d+)% (\d+)%$/.exec(x.f.slika_poz||'50% 50%')||[0,50,50];dot.style.left=m[1]+'%';dot.style.top=m[2]+'%'};place();
 fo.onclick=e=>{const r=im.getBoundingClientRect();const px=Math.round(Math.max(0,Math.min(100,(e.clientX-r.left)/r.width*100))),py=Math.round(Math.max(0,Math.min(100,(e.clientY-r.top)/r.height*100)));x.f.slika_poz=px+'% '+py+'%';place();gbFocus=x.id;gbSave(true)};
 const la=mk('label','',T('Šta mora da se vidi: klikni na to mesto na slici (lice, proizvod…)','What must stay in view: click that spot on the picture (a face, a product…)'));la.appendChild(fo);box.appendChild(la);return box}
function gbPics(x,k,multi,label){const la=mk('div','gblab');la.appendChild(mk('span','',label));const row=mk('div','row');row.style.gap='8px';const th=mk('div','gbpics');const cur=()=>(x.f[k]||'').split('\n').filter(Boolean);
 const draw=()=>{th.textContent='';cur().forEach(p=>{const im=document.createElement('img');im.src='/api/slike?g=1&f='+encodeURIComponent(p);im.alt='';im.title=p;th.appendChild(im)});if(!cur().length)th.appendChild(mk('span','muted',T('nije izabrana','none chosen')))};draw();
 const b=mk('button','ghost sm',multi?T('Izaberi fotografije…','Choose photos…'):T('Izaberi…','Choose…'));b.type='button';b.onclick=()=>gbPick(multi,cur(),l=>{x.f[k]=l.join('\n');if(!multi)delete x.f.slika_poz;draw();gbList();gbSave(true)});
 row.append(th,b);la.appendChild(row);if(!multi&&k==='slika'){const w=mk('div','');w.append(la,gbShape(x));return w}return la}
function gbFields(x,i){const f=mk('div','gbf'),t=x.type;
 f.appendChild(gbInput(x,'naslov',T('Naslov','Heading')));
 if(t!=='kontakt'&&t!=='galerija')f.appendChild(gbInput(x,'tekst',T('Tekst','Text'),true));
 if(t==='hero'){f.appendChild(gbInput(x,'dugme',T('Tekst na dugmetu','Button text')));f.appendChild(gbSelect(x,'cilj',T('Dugme vodi na','The button goes to'),GB.site.sections.filter(y=>y.type!=='hero').map(y=>[y.id,gbName(y.type)+(y.f.naslov?' · '+y.f.naslov:'')]),T('— prvi deo za upit —','— the first enquiry part —')));f.appendChild(gbPics(x,'slika',false,T('Fotografija','Photo')))}
 if(t==='onama'){f.appendChild(gbPics(x,'slika',false,T('Fotografija','Photo')));f.appendChild(gbInput(x,'oprema',T('Oznake (jedna po redu, npr. Wi-Fi, Parking)','Tags (one per line, e.g. Wi-Fi, Parking)'),true))}
 if(t==='usluge'){f.appendChild(gbSelect(x,'kolekcija',T('Stavke iz Podataka (kolekcija)','Items from the Data (collection)'),GB.collections||[],T('— izaberi —','— choose —')));
  const v=gbSelect(x,'_v',T('Prikaz','Layout'),[['cenovnik',T('Cenovnik (naziv … cena)','Price list (name … price)')],['katalog',T('Katalog sa slikama','Catalogue with pictures')]]);const vs=v.querySelector('select');vs.value=x.variant||'cenovnik';vs.onchange=()=>{x.variant=vs.value;gbSave(true)};f.appendChild(v);
  const go=mk('button','ghost sm',T('Uredi stavke u Podacima','Edit the items in the Data'));go.type='button';go.onclick=()=>showTab('data');f.appendChild(go);
  f.appendChild(mk('div','muted',T('Polja stavke: naziv, opis, cena, kategorija, slika. Posle izmene u Podacima sajt se sam osveži.','Item fields: naziv, opis, cena, kategorija, slika. After a change in the Data the site updates itself.')))}
 if(t==='galerija')f.appendChild(gbPics(x,'slike',true,T('Fotografije','Photos')));
 if(t==='blog')f.appendChild(gbSelect(x,'broj',T('Tekstova na početnoj','Posts on the home page'),[['3','3'],['6','6'],['9','9'],['12','12']]));
 if(t==='tim'||t==='recenzije'||t==='pitanja'||t==='radovi'||t==='blog'){f.appendChild(gbSelect(x,'kolekcija',T('Iz Podataka (kolekcija)','From the Data (collection)'),GB.collections||[],T('— izaberi —','— choose —')));
  const hint={tim:T('Polja: ime, uloga, opis, slika. Svaka osoba je jedna stavka.','Fields: ime, uloga, opis, slika. Each person is one item.'),recenzije:T('Polja: ime, tekst, ocena (1–5), izvor (npr. Google). Upiši samo prave recenzije, uz dozvolu onoga ko ih je napisao; izmišljene recenzije su zabranjene i Google ih kažnjava.','Fields: ime, tekst, ocena (1–5), izvor (e.g. Google). Enter only real reviews, with the permission of whoever wrote them; made-up reviews are not allowed and Google penalises them.'),pitanja:T('Polja: pitanje, odgovor. Dva primera su već upisana; promeni ih.','Fields: pitanje, odgovor. Two examples are already there; change them.'),blog:T('Svaki tekst je jedna stavka: naslov, datum (npr. 2026-12-04), uvod (kratko, za karticu i Google), tekst, slika. U tekstu prazan red pravi novi pasus, red sa „## “ podnaslov, a redovi sa „- “ spisak. Svaki tekst dobija svoju stranicu (blog/naslov-teksta/), a na početnoj su najnoviji. Za engleski: naslov_en, uvod_en, tekst_en.','Each post is one item: naslov, datum (e.g. 2026-12-04), uvod (short, for the card and Google), tekst, slika. In the text an empty line makes a new paragraph, a line with “## ” a subheading and lines with “- ” a list. Each post gets its own page (blog/post-title/), and the newest are on the home page. For English: naslov_en, uvod_en, tekst_en.'),radovi:T('Polja: naslov, opis, slika, kategorija, godina, link (do celog projekta, npr. na Behance). Svaki rad je jedna stavka; fotografiju biraš u Podacima dugmetom „Izaberi sliku…“. Kad radovi imaju bar dve kategorije, na sajtu se pojave dugmad za filter. Tri primera su već upisana; zameni ih.','Fields: naslov, opis, slika, kategorija, godina, link (to the whole project, e.g. on Behance). Each work is one item; you choose the photo in the Data with “Choose a picture…”. When the works have at least two categories, filter buttons appear on the site. Three examples are already there; replace them.')}[t];
  f.appendChild(mk('div','muted',hint));const go=mk('button','ghost sm',T('Uredi u Podacima','Edit in the Data'));go.type='button';go.onclick=()=>showTab('data');f.appendChild(go)}
 if(t==='termini'){f.appendChild(mk('div','muted',T('Zakazivanje radi kad u Rezervacijama napraviš kalendar: dani, sati i trajanje termina. Posetioci biraju slobodan termin, a ti ga dobiješ u Porukama. Dok kalendar ne postoji, ovaj deo se ne prikazuje na sajtu.','Booking works once you make a calendar under Bookings: days, hours and the length of a slot. Visitors choose a free slot and you get it in Messages. Until there is a calendar, this part is not shown on the site.')));if((GB.calendars||[]).length)f.appendChild(gbSelect(x,'kalendar',T('Kalendar','Calendar'),GB.calendars,T('— izaberi —','— choose —')));
  else{const m=mk('div','msg',T('Još nemaš kalendar termina. Napravi ga u Rezervacijama, pa ga izaberi ovde.','You have no booking calendar yet. Make one under Bookings, then choose it here.'));const go=mk('button','ghost sm',T('Otvori Rezervacije','Open Bookings'));go.type='button';go.onclick=()=>showTab('book');f.append(m,go)}}
 if(t==='zauzetost'){f.appendChild(mk('div','muted',T('Zauzete dane upisuješ u Podacima, u kolekciji „zauzeto“: od (dan dolaska) i do (dan odlaska), kao 2026-12-24.','You enter busy days in the Data, collection “zauzeto”: od (arrival) and do (departure), like 2026-12-24.')));const go=mk('button','ghost sm',T('Otvori Podatke','Open the Data'));go.type='button';go.onclick=()=>showTab('data');f.appendChild(go)}
 if(t==='upit'){f.appendChild(gbSelect(x,'forma',T('Forma','Form'),GB.forms||[],T('— izaberi —','— choose —')));const go=mk('button','ghost sm',T('Uredi forme','Edit the forms'));go.type='button';go.onclick=()=>showTab('forms');f.appendChild(go)}
 if(t==='kontakt')f.appendChild(mk('div','muted',T('Adresa, telefon, radno vreme i mesto na mapi su u kartici „Kontakt, radno vreme i mapa“ ispod.','The address, phone, opening hours and place on the map are in the “Contact, opening hours and map” card below.')));
 f.appendChild(gbInput(x,'meni',T('Naziv u meniju (nije obavezno)','Name in the menu (optional)')));
 {const cb=mk('button','ghost sm',T('Ćirilica ovog dela…','This part in Cyrillic…'));cb.type='button';cb.onclick=()=>gbCyr(x);f.appendChild(cb)}
 const del=mk('button','ghost sm danger',T('Ukloni ovaj deo','Remove this part'));del.type='button';del.onclick=async()=>{if(!await mAsk(T('Ukloniti deo „'+gbName(t)+'“ i njegov tekst?','Remove the part “'+gbName(t)+'” and its text?'),T('Ukloni','Remove')))return;GB.site.sections.splice(i,1);gbOpen=null;gbList();gbAddSel();gbSave(true)};
 const r=mk('div','row');r.appendChild(del);f.appendChild(r);return f}
// 0.33.0: the Cyrillic Moba makes, and what the owner writes instead (kept by the Latin text)
async function gbCyr(x){const keys=['naslov','tekst','dugme','oprema','meni'].filter(k=>(x.f[k]||'').trim());if(!keys.length){await modal(T('Ovaj deo još nema tekst.','This part has no text yet.'),{cancel:false});return}
 let auto=[];try{auto=(await post('/api/graditelj',{cyr:keys.map(k=>x.f[k])})).cyr}catch(e){await modal(e.message,{cancel:false});return}
 const box=mk('div','gbpick hdlg');box.appendChild(mk('b','',T('Ćirilica: ','Cyrillic: ')+gbName(x.type)));box.appendChild(mk('div','muted',T('Moba sama piše ćirilicu iz latinice. Ako neka reč nije dobro (npr. strano ime), ispravi je ovde; ispravka važi dok ne promeniš latinični tekst.','Moba writes the Cyrillic from the Latin by itself. If a word is wrong (e.g. a foreign name), correct it here; the correction holds until you change the Latin text.')));
 const g=mk('div','');g.style.cssText='flex:1;overflow:auto;display:grid;gap:10px;margin-top:10px';const ins=[];GB.site.cyr=GB.site.cyr||{};
 keys.forEach((k,i)=>{const lat=x.f[k],la=mk('label','',lat.length>60?lat.slice(0,60)+'…':lat);la.style.cssText='display:grid;gap:4px;font-size:12.5px;color:var(--muted)';const ta=document.createElement(lat.length>60?'textarea':'input');ta.value=GB.site.cyr[lat]||auto[i];if(ta.tagName==='TEXTAREA')ta.rows=4;la.appendChild(ta);g.appendChild(la);ins.push([lat,ta,auto[i]])});
 const ft=mk('div','row');ft.style.cssText='gap:8px;justify-content:flex-end;margin-top:10px';const no=mk('button','ghost sm',T('Odustani','Cancel'));no.type='button';no.onclick=()=>box.remove();
 const ok=mk('button','sm',T('Sačuvaj','Save'));ok.type='button';ok.onclick=()=>{ins.forEach(([lat,ta,a])=>{const v=ta.value.trim();if(v&&v!==a)GB.site.cyr[lat]=v;else delete GB.site.cyr[lat]});box.remove();const c=$('gbScr').querySelectorAll('button')[1];if(c)c.click();gbSave(true)};
 ft.append(no,ok);box.append(g,ft);document.body.appendChild(box)}
// 0.33.0: the site as plain files in a folder (needs the account, like publishing)
$('gbExp').onclick=async()=>{const m=$('gbMsg');
 if(ACC&&ACC.need_user){m.className='msg';m.textContent='';m.appendChild(mk('div','',T('Za izvoz u folder prvo otvori nalog (besplatno, minut posla) i potvrdi mejl. Posle toga se vraćaš ovde.','To export to a folder, first open an account (free, a minute) and confirm the e-mail. Then you come back here.')));const go=mk('button','sm',T('Otvori nalog','Open an account'));go.type='button';go.style.marginTop='8px';go.onclick=()=>{try{sessionStorage.setItem('gbBack','1')}catch(e){}goCard('home','regBox')};m.appendChild(go);return}
 let dir='';if(GB.site.folder&&await mAsk(T('Izvezi ponovo u isti folder: '+GB.site.folder+'?','Export to the same folder again: '+GB.site.folder+'?'),T('Isti folder','Same folder')))dir=GB.site.folder;
 if(!dir){try{m.className='msg muted';txt(m,T('Izaberi prazan folder u prozoru koji se otvorio…','Choose an empty folder in the window that opened…'));const r=await post('/api/pickdir',{});dir=r.dir||''}catch(e){}
  if(!dir)dir=await mText(T('Upiši celu putanju praznog foldera (npr. C:\\Users\\Ime\\Documents\\moj-sajt):','Enter the whole path of an empty folder (e.g. C:\\Users\\Name\\Documents\\my-site):'),'')}
 if(!dir){m.textContent='';return}
 try{const r=await post('/api/graditelj/izvezi',{dir});GB.site.folder=r.dir;m.className='msg ok';m.textContent='';
  m.appendChild(mk('div','',T('Izvezeno: ','Exported: ')+r.files+T(' fajlova u ',' files to ')+r.dir+T('. Folder ostaje povezan sa graditeljem: kad ga objaviš, Moba pri svakoj objavi ponovo napravi stranice, pa su cene iz Podataka i radno vreme uvek tačni.','. The folder stays linked to the builder: once you publish it, Moba makes the pages again at every publish, so the prices from the Data and the hours are always right.')));
  const go=mk('button','sm',T('Objavi ovaj folder','Publish this folder'));go.type='button';go.style.marginTop='8px';go.onclick=()=>{showTab('home');const d=$('dir');if(d){d.value=r.dir;dirTouched=true;d.scrollIntoView({block:'center'});d.focus()}};m.appendChild(go)}catch(e){m.className='msg err';txt(m,e.message)}};
function gbSave(now){clearTimeout(gbTimer);txt($('gbSaved'),T('Čuvam…','Saving…'));gbTimer=setTimeout(async()=>{try{await post('/api/graditelj',{site:GB.site});txt($('gbSaved'),T('Sačuvano','Saved'));gbReload()}catch(e){txt($('gbSaved'),'');const m=$('gbMsg');m.className='msg err';txt(m,e.message)}},now?50:700)}
function gbFit(){const box=$('gbFrameBox');if(box.classList.contains('tel')||!box.clientWidth){box.style.removeProperty('--z');return}box.style.setProperty('--z',Math.min(1,box.clientWidth/1280).toFixed(4))}
function gbScrollTo(id){try{const d=$('gbFrame').contentDocument,el=d&&d.getElementById(id);if(el)el.scrollIntoView({behavior:'smooth',block:'start'})}catch(e){}}
function gbReload(){const old=$('gbFrame');try{gbScroll=old.contentWindow.scrollY||0}catch(e){}const scr=$('gbScr').querySelector('.on').dataset.v;
 document.querySelectorAll('#gbFrameBox iframe.next').forEach(x=>x.remove());const fr=document.createElement('iframe');fr.className='next';fr.title=old.title;
 fr.onload=()=>{try{const el=gbFocus&&fr.contentDocument.getElementById(gbFocus);if(el)el.scrollIntoView({block:'start'});else fr.contentWindow.scrollTo(0,gbScroll);gbFocus=null;fr.contentDocument.addEventListener('click',e=>{const a=e.target.closest('a');const h=a&&a.getAttribute('href')||'';if(a&&(/^[a-z]+:/i.test(h)||h.startsWith('//')||a.target))e.preventDefault()},true)}catch(e){}
  const cur=$('gbFrame');if(cur&&cur!==fr)cur.remove();fr.id='gbFrame';fr.classList.remove('next')};
 fr.src='/graditelj/pregled/'+scr+'?t='+Date.now();$('gbFrameBox').appendChild(fr);gbFit()}
for(const g of ['gbDev','gbScr'])$(g).addEventListener('click',e=>{const b=e.target.closest('button');if(!b)return;$(g).querySelectorAll('button').forEach(x=>x.classList.toggle('on',x===b));if(g==='gbDev'){$('gbFrameBox').classList.toggle('tel',b.dataset.v==='tel');gbFit()}else gbReload()});
window.addEventListener('resize',()=>{if(!$('t-gradi').hidden)gbFit()});
// photos for the builder (its own folder slike/): pick one or several, or add from the computer
function gbPick(multi,cur,done){const old=document.querySelector('.gbpick');if(old)old.remove();const box=mk('div','gbpick');let sel=cur.slice();
 const hd=mk('div','row');hd.style.justifyContent='space-between';hd.appendChild(mk('b','',multi?T('Izaberi fotografije','Choose photos'):T('Izaberi fotografiju','Choose a photo')));
 const fi=document.createElement('input');fi.type='file';fi.accept='image/jpeg,image/png,image/webp,image/gif,image/avif';fi.multiple=multi;
 const ok=mk('button','sm',T('Gotovo','Done'));ok.type='button';ok.onclick=()=>{box.remove();done(sel)};const no=mk('button','ghost sm',T('Bez fotografije','No photo'));no.type='button';no.onclick=()=>{box.remove();done([])};
 const cl=mk('button','ghost sm',T('Zatvori','Close'));cl.type='button';cl.onclick=()=>box.remove();const r=mk('div','row');r.style.gap='8px';r.append(fi,no,ok,cl);hd.appendChild(r);
 const msg=mk('div','msg muted',T('Fotografije su u folderu sajta (slike/). Velike se pri objavi same smanje.','The photos are in the site folder (slike/). Large ones are made smaller when published.'));const g=mk('div','phgrid');box.append(hd,msg,g);document.body.appendChild(box);
 const draw=async()=>{g.textContent='';let ph=[];try{ph=(await (await fetch('/api/slike?g=1')).json()).photos||[]}catch(e){}
  ph.filter(p=>!/^mapa\.png$/.test(p.path)).forEach(p=>{const b=mk('button',sel.includes(p.path)?'on':'');b.type='button';const im=document.createElement('img');im.loading='lazy';im.alt='';im.src='/api/slike?g=1&f='+encodeURIComponent(p.path);b.append(im,mk('span','',p.path));
   b.onclick=()=>{if(multi){const i=sel.indexOf(p.path);if(i<0)sel.push(p.path);else sel.splice(i,1);b.classList.toggle('on')}else{box.remove();done([p.path])}};g.appendChild(b)})};
 fi.onchange=async()=>{for(const file of fi.files){if(file.size>10*1024*1024){msg.className='msg err';txt(msg,T('Slika je veća od 10 MB.','The picture is larger than 10 MB.'));continue}
  const data=await new Promise(res=>{const fr=new FileReader();fr.onload=()=>res(String(fr.result).split(',')[1]||'');fr.readAsDataURL(file)});
  try{msg.className='msg muted';txt(msg,T('Dodajem…','Adding…'));const x=await post('/api/slike?g=1',{name:file.name,content:data});if(multi)sel.push(x.path);else{box.remove();done([x.path]);return}txt(msg,T('Dodato.','Added.'))}catch(e){msg.className='msg err';txt(msg,e.message)}}
  draw()};draw()}
$('gbHintGo').onclick=()=>showTab('gradi');
async function loadHist(){try{const r=await (await fetch('/api/history')).json();const L=$('histList');L.textContent='';const vs=r.versions||[];$('histCard').hidden=!vs.length;
 {const A=$('hA'),B=$('hB'),ka=A.value,kb=B.value;A.textContent='';B.textContent='';vs.forEach((v,i)=>{for(const S of [A,B]){const o=document.createElement('option');o.value=v.version;o.textContent=hLabel(v,i,vs.length);S.appendChild(o)}});
  $('histCmp').hidden=vs.length<2;if(vs.length>1){A.value=vs.some(v=>v.version===ka)?ka:vs[1].version;B.value=vs.some(v=>v.version===kb)?kb:vs[0].version}}
 vs.forEach((v,i)=>{const row=document.createElement('div');row.className='hv';const info=document.createElement('div');
  const w=document.createElement('div');w.className='when';w.textContent=fmtT(v.version);
  if(v.version===r.current){const on=document.createElement('span');on.className='on';on.textContent=T('na mreži','live');w.appendChild(on)}info.appendChild(w);
  const ch=document.createElement('div');ch.className='ch';const c=v.change;const parts=[];
  if(v.restored)parts.push(T('vraćena verzija od ','restored version from ')+fmtT(v.restored));
  if(v.first)parts.push(T('najstarija sačuvana','oldest kept'));else{if(c.added.length)parts.push('+'+c.added.length+T(' novih',' new'));if(c.changed.length)parts.push(c.changed.length+T(' izmenjenih',' changed'));if(c.removed.length)parts.push('−'+c.removed.length+T(' obrisanih',' deleted'));if(!c.added.length&&!c.changed.length&&!c.removed.length&&!v.restored)parts.push(T('bez izmena u fajlovima','no changes in files'))}
  parts.push(v.files+T(' fajlova, ',' files, ')+v.kb+' KB');ch.textContent=parts.join(' · ');info.appendChild(ch);
  if(!v.first&&(c.added.length||c.changed.length||c.removed.length)){const d=document.createElement('details');const s=document.createElement('summary');s.textContent=T('Šta se promenilo','What changed');d.appendChild(s);
   const prev=vs[i+1]?vs[i+1].version:'0';d.appendChild(hFiles(c,prev,v.version));info.appendChild(d)}
  row.appendChild(info);const act=document.createElement('div');act.className='act';
  const pv=document.createElement('button');pv.className='ghost sm';pv.textContent=T('Pogledaj','View');pv.onclick=async()=>{const wn=window.open('about:blank','_blank');try{const x=await post('/api/preview',{version:v.version});if(wn)wn.location=x.url}catch(e){if(wn)wn.close();await modal(e.message,{cancel:false})}};act.appendChild(pv);
  if(v.version!==r.current){const rb=document.createElement('button');rb.className='sm';rb.textContent=T('Vrati ovu','Restore');rb.onclick=async()=>{
   if(!await mAsk(T('Ponovo objaviti verziju od '+fmtT(v.version)+'?\n\nPosetioci će odmah videti tu verziju. Fajlovi u tvom folderu se ne menjaju; sledeći put kad klikneš „Objavi“, objavljuje se opet folder.','Publish the version from '+fmtT(v.version)+' again?\n\nVisitors will see that version right away. The files in your folder are not changed; the next time you click “Publish”, the folder is published again.'),T('Vrati ovu verziju','Restore this version')))return;
   rb.disabled=true;try{const x=await post('/api/history/restore',{version:v.version});const m=$('pubMsg');if(x.warning){m.className='msg err';txt(m,'Kapija nije prihvatila objavu: '+x.warning)}else{m.className='msg';txt(m,T('Vraćena verzija od ','Restored the version from ')+fmtT(v.version)+'.')}}catch(e){await modal(e.message,{cancel:false})}refresh()};act.appendChild(rb)}
  row.appendChild(act);L.appendChild(row)});trIf(L)}catch(e){}}
$('pub').onclick=async()=>{const b=$('pub'),m=$('pubMsg');
 try{const g=await (await fetch('/api/graditelj')).json(),d=$('dir').value.trim(),p=g.pub||{};if(g.site&&g.site.folder&&d&&g.site.folder===d&&p.state==='folder'&&p.dir!==d&&!await mAsk(T('Ovaj folder iz graditelja zamenjuje sajt koji je sada objavljen iz foldera '+p.dir+'. Nastaviti?','This folder from the builder replaces the site now published from the folder '+p.dir+'. Go on?'),T('Zameni sajt','Replace the site')))return}catch(e){}
 b.disabled=true;m.className='msg';$('chkOut').textContent='';txt(m,T('Proveravam sajt…','Checking the site…'));
 try{const ck=await runCheck(false).catch(()=>null);if(ck&&(ck.errors||ck.warns)&&!await chkDialog(ck)){txt(m,T('Objava je otkazana. Popravi i klikni Objavi ponovo.','Publishing cancelled. Fix it and click Publish again.'));const o=$('chkOut');o.appendChild(chkBox(ck,true));b.disabled=false;return}
 txt(m,'Pakujem i potpisujem…');const r=await post('/api/publish',{dir:$('dir').value});if(r.warning){m.className='msg err';txt(m,'Kapija nije prihvatila objavu: '+r.warning)}else txt(m,T('Objavljeno: '+r.files+' fajlova.','Published: '+r.files+' files.')+(ck&&ck.tips?T(' Provera ima i preporuke ('+ck.tips+'): klikni „Proveri sajt“.',' The check also has tips ('+ck.tips+'): click “Check site”.'):''));dirTouched=false}catch(e){m.className='msg err';txt(m,e.message)}b.disabled=false;refresh();loadScan()};
$('unpub').onclick=async()=>{const m=$('pubMsg');if(!await mAsk('Ukloniti sajt sa mreže?\n\nSajt više neće moći da se otvori, a kopije na kapiji i kod komšija se brišu. Fajlovi, podaci i ime ostaju kod tebe, i sajt možeš ponovo da objaviš kad god želiš.','Ukloni sajt'))return;
 try{await post('/api/unpublish',{});m.className='msg';txt(m,'Sajt je uklonjen sa mreže.')}catch(e){m.className='msg err';txt(m,e.message)}refresh()};
$('pick').onclick=async()=>{const b=$('pick'),m=$('pubMsg');b.disabled=true;m.className='msg muted';txt(m,'Izaberi folder u prozoru koji se otvorio…');
 try{const r=await post('/api/pickdir',{});if(r.dir){$('dir').value=r.dir;dirTouched=true;m.className='msg'+(r.warning?' err':'');txt(m,r.warning?('Pažnja: '+r.warning):'Folder izabran. Klikni Objavi.')}else txt(m,'')}catch(e){m.className='msg err';txt(m,e.message==='Failed to fetch'?'Moba ne odgovara. Proveri crni prozor (da li je zatvoren ili ispisuje grešku).':e.message)}b.disabled=false};
$('save').onclick=async()=>{await post('/api/settings',{replicate:$('rep').checked,replica_mb:parseInt($('mb').value,10)});mbTouched=false;refresh()};
$('rep').onchange=()=>$('save').onclick();
let nameTouched=false,nameTimer=null;var OWN='',GWURL='';
$('name').addEventListener('input',()=>{nameTouched=true;const v=$('name').value.trim().toLowerCase();const m=$('nameMsg');clearTimeout(nameTimer);
 if(!v){m.className='msg muted';txt(m,'');return}
 nameTimer=setTimeout(async()=>{try{const r=await (await fetch('/api/name?name='+encodeURIComponent(v))).json();
  if(r.name!==$('name').value.trim().toLowerCase())return;
  if(r.site&&r.site===OWN){m.className='msg';txt(m,'✓ „'+r.name+'“ je tvoje trenutno ime');return}
  m.className='msg'+(r.available?'':' err');txt(m,r.available?'✓ „'+r.name+'“ je slobodno':'✗ '+r.reason)}catch(e){m.className='msg err';txt(m,'Kapija nije dostupna')}},350)});
$('claim').onclick=async()=>{const m=$('nameMsg'),b=$('claim');b.disabled=true;
 try{const r=await post('/api/name',{name:$('name').value});m.className='msg';txt(m,'Ime je tvoje: '+r.url);nameTouched=false}catch(e){m.className='msg err';txt(m,e.message)}b.disabled=false;refresh()};
let showSpam=false,BIZ=null;
let MSGF='',OPENM=new Set(),MAILREADY=false,REPLYDRAFT={};
// 0.15.0: the visitor's e-mail address in a message (a field with "mail", or any address)
function visitorMail(m){const ks=Object.keys(m.fields).sort();const re=/^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/;
 for(const k of ks)if(/mail/i.test(k)){const v=(m.fields[k][0]||'').trim();if(re.test(v))return v}
 for(const k of ks){const v=(m.fields[k][0]||'').trim();if(re.test(v))return v}return ''}
function replyBox(m,body){const to=visitorMail(m);
 (m.replies||[]).forEach(x=>{const d=mk('div','rep');d.appendChild(mk('div','muted',T('Odgovoreno ','Replied ')+new Date(x.time*1000).toLocaleString(LANG==='en'?'en-GB':'sr-Latn-RS')+T(' na ',' to ')+x.to+(x.via?T(' · sa telefona „',' · from the phone “')+x.via+T('“','”'):'')));d.appendChild(mk('div','',x.text));body.appendChild(d)});
 if(!to)return;const w=mk('div','repw');const b=mk('button','ghost sm',T('Odgovori','Reply'));w.appendChild(b);body.appendChild(w);
 b.onclick=()=>{b.hidden=true;const ta=document.createElement('textarea');ta.rows=5;ta.maxLength=10000;ta.placeholder=T('Odgovor za '+to,'Reply to '+to);ta.value=REPLYDRAFT[m.id]||'';ta.oninput=()=>{REPLYDRAFT[m.id]=ta.value};
  const row=mk('div','row');row.style.gap='8px';const msg=mk('div','msg');
  if(MAILREADY){const go=mk('button','sm',T('Pošalji odgovor','Send the reply'));go.onclick=async()=>{go.disabled=true;msg.className='msg';txt(msg,T('Šaljem…','Sending…'));
    try{const x=await post('/api/messages',{action:'reply',id:m.id,text:ta.value});delete REPLYDRAFT[m.id];msg.className='msg ok';txt(msg,T('Odgovor je poslat na '+x.to+'.','The reply was sent to '+x.to+'.'));setTimeout(loadMsgs,1200)}catch(e){msg.className='msg err';txt(msg,e.message);go.disabled=false}};row.appendChild(go)}
  const sub=T('Odgovor: ','Reply: ')+formName(m.form),q='\n\n'+Object.keys(m.fields).filter(k=>m.fields[k].join('').trim()).map(k=>'> '+k+': '+m.fields[k].join(', ')).join('\n');
  const ml=document.createElement('a');ml.className=MAILREADY?'muted':'btn sm';ml.textContent=MAILREADY?T('ili iz svog mejl programa','or from your mail program'):T('Otvori odgovor u mejl programu','Open the reply in your mail program');
  const upd=()=>{ml.href='mailto:'+encodeURIComponent(to)+'?subject='+encodeURIComponent(sub)+'&body='+encodeURIComponent(ta.value+q)};upd();ta.addEventListener('input',upd);row.appendChild(ml);
  const cn=mk('button','x',T('Odustani','Cancel'));cn.onclick=()=>{w.textContent='';w.appendChild(b);b.hidden=false};row.appendChild(cn);
  w.textContent='';w.append(ta,row,msg);if(!MAILREADY)w.appendChild(mk('div','muted hint',T('Da Moba šalje odgovor sama (sa tvog mejla), podesi mejl nalog: Ovaj računar → Mejl nalog i obaveštenja.','For Moba to send the reply itself (from your e-mail), set up the mail account: This computer → Mail account and notifications.')));ta.focus()}}
// 0.14.0: one line per message (who, what, when, order status), opened with a click;
// filters for what needs you; bookings live in their own tab, here only a note
const FORMN={porudzbina:['Porudžbina','Order'],kontakt:['Kontakt','Contact'],upit:['Upit','Enquiry'],prijava:['Prijava','Sign-up'],rezervacija:['Rezervacija','Booking']};
function formName(f){const x=FORMN[f];if(x)return LANG==='en'?x[1]:x[0];const t=String(f||'').replace(/[-_]+/g,' ');return t.charAt(0).toUpperCase()+t.slice(1)}
const FIELDN={ime:'Ime',ime_i_prezime:'Ime i prezime',telefon:'Telefon',email:'Mejl',mejl:'Mejl',kontakt:'Kontakt',poruka:'Poruka',porudzbina:'Porudžbina',napomena:'Napomena',broj_osoba:'Broj osoba',adresa:'Adresa',datum:'Datum',vreme:'Vreme',dan:'Dan',prilika:'Prilika',termin:'Termin',firma:'Firma',opis:'Opis'};
function fieldName(k){if(LANG!=='en'&&FIELDN[k])return FIELDN[k];const t=String(k).replace(/_/g,' ');return t.charAt(0).toUpperCase()+t.slice(1)}
function mField(m,keys){for(const k of keys){const v=m.fields[k];if(v&&v.join('').trim())return v.join(', ')}return ''}
const WHO=['ime','ime_i_prezime','name','full_name','naziv','firma','email','mejl','kontakt','telefon','phone'];
const LONGF=['porudzbina','poruka','message','upit','opis','tekst','napomena','note','sta_porucujete','pitanje','komentar'];
function mWhen(t){const d=new Date(t*1000),n=new Date(),loc=LANG==='en'?'en-GB':'sr-Latn-RS',hm=d.toLocaleTimeString(loc,{hour:'2-digit',minute:'2-digit'});
 if(d.toDateString()===n.toDateString())return T('danas ','today ')+hm;const y=new Date(n);y.setDate(n.getDate()-1);if(d.toDateString()===y.toDateString())return T('juče ','yesterday ')+hm;
 return d.toLocaleDateString(loc,{day:'numeric',month:'numeric'})+' '+hm}
const OPEN_ST=['primljeno','u-pripremi','spremno'];
// 0.15.0: when the order is wanted (pickup or delivery), from fields like "dan"/"datum" and "vreme"
const DUE_DATE=/^(dan|datum|date|rok|preuzimanje|dostava|isporuka|datum_.+|.+_datum|dan_.+)$/,DUE_TIME=/^(vreme|time|sat|termin|vreme_.+|.+_vreme)$/;
function dueOf(m){if(!m.order)return null;let d=null,tt='',hh=null;
 for(const k of Object.keys(m.fields)){const v=(m.fields[k]||[]).join(' ').trim();if(!v)continue;
  if(!d&&DUE_DATE.test(k)){let x=v.match(/^(\d{4})-(\d{2})-(\d{2})/);if(x)d=new Date(+x[1],x[2]-1,+x[3]);else if((x=v.match(/^(\d{1,2})\.\s*(\d{1,2})\.\s*(\d{4})?/))){d=new Date(x[3]?+x[3]:new Date().getFullYear(),x[2]-1,+x[1])}}
  if(!tt&&DUE_TIME.test(k)){tt=v;const y=v.match(/(\d{1,2})(?:[:.](\d{2}))?/);if(y)hh=[+y[1],y[2]?+y[2]:0]}}
 if(!d)return null;const t=new Date(d);if(hh)t.setHours(hh[0],hh[1],0,0);else t.setHours(23,59,0,0);
 const n=new Date(),tm=new Date(n);tm.setDate(n.getDate()+1);const loc=LANG==='en'?'en-GB':'sr-Latn-RS';
 const dl=d.toDateString()===n.toDateString()?T('danas','today'):d.toDateString()===tm.toDateString()?T('sutra','tomorrow'):d.toLocaleDateString(loc,{weekday:'short',day:'numeric',month:'numeric'});
 return{t:t.getTime()/1000,label:dl+(tt?' '+tt:''),late:t<n}}
function sortDue(list){const open=m=>m.order&&OPEN_ST.includes(m.order.status||'primljeno')&&dueOf(m);
 return list.slice().sort((a,b)=>{const da=open(a),db=open(b);if(da&&db)return da.t-db.t;if(da)return -1;if(db)return 1;return b.time-a.time})}
function mTodo(m){return !m.spam&&(!m.read||(m.order&&OPEN_ST.includes(m.order.status||'primljeno')))}
// ---- SEO (0.16.0): what Google needs and does not find, page by page ----
const SEOT={
 title_missing:['Stranica nema naslov (title)','The page has no title','Naslov je plavi red u Google rezultatu i ime kartice u pregledaču. Bez njega Google sam bira neki tekst sa stranice.','The title is the blue line in a Google result and the name of the browser tab. Without it Google picks some text from the page.','U <head> dodaj <title>Šta nudiš, gde | Ime firme</title>, 30 do 60 znakova.','In <head> add <title>What you offer, where | Business name</title>, 30 to 60 characters.'],
 title_short:['Naslov je kratak ({n} znakova)','The title is short ({n} characters)','Kratak naslov ne kaže dovoljno ni Google-u ni ljudima koji biraju na šta da kliknu.','A short title tells too little to Google and to people choosing what to click.','Dodaj šta nudiš i gde, npr. „Košenje trave Požega | Ime firme“ (30 do 60 znakova).','Add what you offer and where, e.g. “Lawn mowing Požega | Business name” (30 to 60 characters).'],
 title_long:['Naslov je dugačak ({n} znakova)','The title is long ({n} characters)','Google prikazuje oko 60 znakova, ostatak odseče.','Google shows about 60 characters and cuts the rest.','Skrati na najvažnije, do 60 znakova; ime firme stavi na kraj.','Shorten it to what matters most, up to 60 characters; put the business name last.'],
 title_dup:['Isti naslov ima {n} stranica','{n} pages have the same title','Google ne zna koju od tih stranica da pokaže za pretragu.','Google does not know which of those pages to show for a search.','Svakoj stranici daj naslov po njenom sadržaju.','Give every page a title about its own content.'],
 desc_missing:['Nema opisa (meta description)','No description (meta description)','Opis je sivi tekst ispod naslova u Google rezultatu. Bez njega Google uzme nasumičan deo stranice.','The description is the grey text under the title in a Google result. Without it Google takes a random part of the page.','U <head> dodaj <meta name="description" content="…">, 120 do 160 znakova: šta nudiš, za koga, gde, i poziv („Pozovite…“).','In <head> add <meta name="description" content="…">, 120 to 160 characters: what you offer, for whom, where, and a call (“Call us…”).'],
 desc_short:['Opis je kratak ({n} znakova)','The description is short ({n} characters)','Ceo opis se vidi u rezultatu; dužim opisom bolje objasniš zašto baš ti.','The whole description shows in the result; a longer one explains better why you.','Proširi na 120 do 160 znakova: usluge, mesto, šta te izdvaja.','Extend it to 120–160 characters: services, place, what sets you apart.'],
 desc_long:['Opis je dugačak ({n} znakova)','The description is long ({n} characters)','Google odseče opis posle oko 160 znakova.','Google cuts the description after about 160 characters.','Skrati na 160 znakova; najvažnije stavi na početak.','Shorten it to 160 characters; put what matters most first.'],
 desc_dup:['Isti opis ima {n} stranica','{n} pages have the same description','Isti opis na više stranica ne pomaže Google-u da ih razlikuje.','The same description on several pages does not help Google tell them apart.','Napiši opis za svaku stranicu posebno.','Write a description for each page.'],
 h1_missing:['Nema glavnog naslova (H1)','No main heading (H1)','H1 kaže Google-u o čemu je stranica.','The H1 tells Google what the page is about.','Dodaj jedan <h1> sa glavnom temom stranice, npr. „Uređenje dvorišta u Požegi“.','Add one <h1> with the page’s main topic.'],
 h1_many:['Više H1 naslova ({n})','Several H1 headings ({n})','Više H1 razvodnjava temu stranice.','Several H1s blur the page’s topic.','Ostavi jedan H1, ostale pretvori u H2.','Keep one H1 and turn the others into H2.'],
 head_skip:['Preskočen nivo podnaslova','A heading level is skipped','Npr. posle H2 odmah H4. Google i čitači ekrana bolje razumeju redom složene naslove.','E.g. H4 right after H2. Google and screen readers understand headings in order better.','Neka podnaslovi idu redom: H1, H2, H3.','Let headings go in order: H1, H2, H3.'],
 viewport_missing:['Stranica nije podešena za telefon','The page is not set up for phones','Google prvo gleda kako stranica izgleda na telefonu; bez ove oznake je sitna i teška za čitanje.','Google looks at the phone view first; without this tag the page is tiny and hard to read.','U <head> dodaj <meta name="viewport" content="width=device-width, initial-scale=1">.','In <head> add <meta name="viewport" content="width=device-width, initial-scale=1">.'],
 lang_missing:['Nije naveden jezik stranice','The page language is not set','Google i pregledač tako znaju na kom je jeziku tekst (i ko treba da ga vidi).','Google and the browser learn the language of the text (and who should see it).','Na početku stranice: <html lang="sr"> (ili "en" za engleske stranice).','At the start of the page: <html lang="en"> (or "sr" for Serbian pages).'],
 img_alt:['{n} slika bez opisa (alt)','{n} images without a description (alt)','Google ne vidi šta je na slici. Opis pomaže u pretrazi slika i slabovidima.','Google cannot see what is in an image. A description helps image search and people with poor sight.','U <img> dodaj alt="šta je na slici", npr. alt="Uređeno dvorište u Požegi". Za ukrasne slike alt="".','In <img> add alt="what the image shows". For decorative images alt="".'],
 noindex:['Stranica je skrivena od Google-a (noindex)','The page is hidden from Google (noindex)','Google ovu stranicu neće prikazivati u pretrazi.','Google will not show this page in search.','Ako želiš da se nađe, ukloni noindex iz <meta name="robots">.','If you want it found, remove noindex from <meta name="robots">.'],
 orphan:['Nijedna stranica ne vodi ovde','No page links here','Google stranice nalazi preko linkova, pa ovu može da ne nađe.','Google finds pages through links, so it may miss this one.','Dodaj link u meni ili na neku drugu stranicu.','Add a link in the menu or on another page.'],
 heavy:['Stranica je teška ({n} KB sa slikama)','The page is heavy ({n} KB with images)','Spore stranice su lošije na telefonu i u pretrazi.','Slow pages are worse on phones and in search.','Moba pri objavi smanjuje slike; ako je i dalje teška, smanji broj ili veličinu slika.','Moba shrinks images when publishing; if it is still heavy, use fewer or smaller images.'],
 og_auto:['Moba dodaje Open Graph pri objavi','Moba adds Open Graph when publishing','Kad neko podeli link (Facebook, Viber, WhatsApp), prikaže se naslov, opis i slika.','When someone shares the link (Facebook, Viber, WhatsApp), the title, description and an image show.','Ništa ne moraš da radiš; Moba ih dodaje u objavljenu kopiju.','Nothing to do; Moba adds them to the published copy.'],
 no_pages:['U folderu nema HTML stranica','The folder has no HTML pages','',' ','',''],
 favicon:['Sajt nema ikonicu (favicon)','The site has no icon (favicon)','Ikonica se vidi u kartici pregledača i pored rezultata na telefonu.','The icon shows in the browser tab and next to results on phones.','Dodaj favicon.ico ili <link rel="icon" href="ikonica.png"> u <head>.','Add favicon.ico or <link rel="icon" href="icon.png"> in <head>.'],
 link_text:['{n} linkova sa opštim tekstom („klikni ovde“, „više“)','{n} links with generic text (“click here”, “more”)','Tekst linka kaže Google-u (i čitačima ekrana) kuda link vodi. „Klikni ovde“ ne kaže ništa.','The link text tells Google (and screen readers) where the link leads. “Click here” says nothing.','Napiši u linku šta je na drugoj strani, npr. „Pogledaj cenovnik torti“ umesto „više“.','Write in the link what is on the other side, e.g. “See the cake prices” instead of “more”.'],
 bad_link:['{n} linkova koji nisu prave adrese','{n} links that are not real addresses','Link sa href="javascript:…" Google ne može da prati, pa stranicu iza njega možda ne nađe.','Google cannot follow a link with href="javascript:…", so it may not find the page behind it.','Neka link vodi na pravu adresu (href="stranica.html"); dugme koje samo nešto radi na stranici neka bude <button>.','Let the link lead to a real address (href="page.html"); a button that only does something on the page should be a <button>.'],
 render_block:['{n} skripti usporava prikaz','{n} scripts slow down showing the page','Skripta u <head> bez async ili defer: pregledač čeka da je preuzme i pokrene pre nego što pokaže stranicu.','A script in <head> without async or defer: the browser waits to download and run it before it shows the page.','U <script src="…"> dodaj defer, ili skriptu premesti na kraj stranice, pred </body>.','Add defer to <script src="…">, or move the script to the end of the page, before </body>.'],
 code_heavy:['Mnogo CSS-a i skripti ({n} KB)','A lot of CSS and scripts ({n} KB)','Sve to pregledač preuzme pre nego što stranica proradi, što se oseti na telefonu.','The browser downloads all of it before the page works, which is felt on a phone.','Izbaci biblioteke koje stranica ne koristi (cele teme, slajderi, ikonice) i koristi umanjene verzije (.min.js, .min.css).','Remove libraries the page does not use (whole themes, sliders, icon sets) and use the minified versions (.min.js, .min.css).'],
 img_dims:['{n} slika bez širine i visine','{n} images without width and height','Dok se slika učitava, pregledač ne zna koliko mesta da ostavi, pa tekst skače. Google to meri (CLS).','While the image loads, the browser does not know how much room to keep, so the text jumps. Google measures this (CLS).','U <img> dodaj width i height (prave mere slike u pikselima), a u CSS-u za sliku height:auto.','Add width and height to <img> (the image’s real size in pixels), and height:auto for the image in CSS.'],
 fonts_ext:['Fontovi se učitavaju sa drugog sajta','Fonts load from another site','Npr. Google Fonts: još jedna veza pre prikaza teksta, a Google tako vidi posetioce tvog sajta.','E.g. Google Fonts: one more connection before the text shows, and Google sees your site’s visitors that way.','Preuzmi fontove (npr. sa google-webfonts-helper) u folder sajta i učitaj ih odatle, sa font-display:swap.','Download the fonts (e.g. from google-webfonts-helper) into the site folder and load them from there, with font-display:swap.'],
 img_lazy:['Moba odlaže učitavanje {n} slika','Moba delays loading {n} images','Slike niže na stranici se učitavaju tek kad im posetilac priđe, pa se stranica brže prikaže.','Images further down the page load only when the visitor gets near them, so the page shows sooner.','Ništa ne moraš da radiš: pri objavi Moba dodaje loading="lazy" svim slikama osim prve dve.','Nothing to do: when publishing Moba adds loading="lazy" to all images except the first two.'],
 ld_own:['Sajt već ima svoje podatke za Google (JSON-LD)','The site already has its own data for Google (JSON-LD)','Moba ih ne menja i ne dodaje svoje.','Moba does not change them or add its own.','','']};
const LVT={vazno:['važno','important'],preporuka:['preporuka','advice'],info:['info','info']};
const SEOAGG={img_alt:['Slike bez opisa (alt)','Images without a description (alt)'],link_text:['Linkovi sa opštim tekstom („klikni ovde“, „više“)','Links with generic text (“click here”, “more”)'],bad_link:['Linkovi koji nisu prave adrese','Links that are not real addresses'],render_block:['Skripte usporavaju prikaz','Scripts slow down showing the page'],code_heavy:['Mnogo CSS-a i skripti','A lot of CSS and scripts']};
function seoTxt(c,i,n,agg){const x=SEOT[c];if(!x)return c;if(agg&&i===0&&SEOAGG[c])return LANG==='en'?SEOAGG[c][1]:SEOAGG[c][0];let t=LANG==='en'?x[i+1]:x[i];if(agg&&!c.endsWith('_dup'))t=t.replace(/ \(\{n\}[^)]*\)/,'').replace('{n} ','');t=t.charAt(0).toUpperCase()+t.slice(1);return t.replace('{n}',n||0)}
function pagesN(n){return LANG==='en'?n+(n===1?' page':' pages'):n+(n%10===1&&n%100!==11?' stranica':n%10>=2&&n%10<=4&&(n%100<12||n%100>14)?' stranice':' stranica')}
function seoItem(is,prefix,agg){const d=document.createElement('details');d.className='seoi';const s=document.createElement('summary');
 s.append(mk('span','lv '+is.level,LANG==='en'?LVT[is.level][1]:LVT[is.level][0]),mk('span','',(prefix||'')+seoTxt(is.code,0,is.n,agg)));d.appendChild(s);
 const ex=mk('div','ex');const why=seoTxt(is.code,2,is.n,agg),how=seoTxt(is.code,4,is.n,agg);if(why.trim())ex.appendChild(mk('p','',why));if(how.trim()){const p=mk('p','');p.appendChild(mk('b','',T('Kako: ','How: ')));p.appendChild(document.createTextNode(how));ex.appendChild(p)}
 if(is.value)ex.appendChild(mk('p','muted','„'+is.value+'“'));
 if(is.suggest){const sg=mk('div','seosg');sg.appendChild(mk('b','',T('Predlog iz teksta stranice: ','Proposal from the page’s text: ')));const tv=mk('span','',is.suggest);const cp=mk('button','ghost sm',T('Kopiraj','Copy'));cp.onclick=e=>{e.preventDefault();try{navigator.clipboard.writeText(is.suggest);cp.textContent=T('Kopirano','Copied')}catch(x){}};sg.append(tv,cp);ex.appendChild(sg)}
 d.appendChild(ex);return d}
const SEOSPEED=['heavy','render_block','code_heavy','img_dims','fonts_ext','img_lazy'];
// a page of the site for an address from the statistics ("/", "/blog/", "/kontakt")
function statPage(k){let p=String(k||'').replace(/^\//,'').split('?')[0];if(p===''||p.endsWith('/'))p+='index.html';else if(!/\.[a-z0-9]+$/i.test(p))p+='.html';return p}
function serp(base,pg){const b=mk('div','serp');const host=(base||'').replace(/^https?:\/\//,'');b.appendChild(mk('div','u',host+'/'+(pg.path==='index.html'?'':pg.path.replace(/index\.html$/,''))));
 const cut=(t,n)=>t.length>n?t.slice(0,n-1)+'…':t;b.appendChild(mk('div','t'+(pg.title?'':' none'),pg.title?cut(pg.title,60):T('(nema naslova)','(no title)')));b.appendChild(mk('div','d'+(pg.desc?'':' none'),pg.desc?cut(pg.desc,160):T('(nema opisa: Google bira tekst sa stranice)','(no description: Google picks text from the page)')));return b}
// ---- 0.19.1: the SEO report for printing or saving as PDF, with the pages each finding is about ----
function seoPrint(r,stt){const rep=r.report;if(!rep)return;const old=$('seoPrint');if(old)old.remove();
 const host=(r.base||'').replace(/^https?:\/\//,'').replace(/\/$/,'')||(OVS&&OVS.settings.name)||'sajt';
 const P=mk('div','');P.id='seoPrint';const loc=LANG==='en'?'en-GB':'sr-Latn-RS',now=new Date();
 const h=mk('div','sp-h');h.append(mk('div','sp-k',T('SEO izveštaj','SEO report')),mk('h1','',host),mk('div','sp-d',now.toLocaleString(loc,{day:'numeric',month:'long',year:'numeric',hour:'2-digit',minute:'2-digit'})));P.appendChild(h);
 const all=[];rep.pages.forEach(pg=>pg.issues.forEach(is=>{if(is.code!=='og_auto')all.push({pg,is})}));
 const ord={vazno:0,preporuka:1,info:2},byCode={};all.forEach(x=>{const c=x.is.code;(byCode[c]||(byCode[c]={code:c,level:x.is.level,list:[]})).list.push(x);if(ord[x.is.level]<ord[byCode[c].level])byCode[c].level=x.is.level});
 const groups=Object.values(byCode).sort((a,b)=>ord[a.level]-ord[b.level]||b.list.length-a.list.length);
 const cnt=l=>groups.filter(g=>g.level===l).length;
 const sm=mk('div','sp-sum');const sc=mk('div','sp-sc '+(rep.score>=90?'ok':rep.score>=70?'mid':'bad'));sc.append(document.createTextNode(String(rep.score)),mk('small','','/100'));
 const sd=mk('div','');sd.appendChild(mk('p','',T('Ocena je prosek ocena stranica ('+rep.pages.length+'). Svaka stranica kreće od 100, a svaki nalaz oduzima bodove po važnosti.','The score is the average of the pages’ scores ('+rep.pages.length+'). Each page starts at 100 and each finding takes points by importance.')));
 sd.appendChild(mk('p','',T('Važnih nalaza: '+cnt('vazno')+' · preporuka: '+cnt('preporuka')+' · informacija: '+cnt('info'),'Important findings: '+cnt('vazno')+' · advice: '+cnt('preporuka')+' · information: '+cnt('info'))));
 if(stt&&stt.search_total!==undefined){const tv=(stt.days||[]).reduce((a,d)=>a+d.views,0);sd.appendChild(mk('p','',T('Iz pretrage u poslednjih 30 dana: '+stt.search_total+' poseta ('+(tv?Math.round(100*stt.search_total/tv):0)+'% svih).','From search in the last 30 days: '+stt.search_total+' visits ('+(tv?Math.round(100*stt.search_total/tv):0)+'% of all).')))}
 sm.append(sc,sd);P.appendChild(sm);
 const lvl=l=>LANG==='en'?LVT[l][1]:LVT[l][0];
 // 1. the findings, each with the pages it is about
 P.appendChild(mk('h2','',T('1. Nalazi i stranice na koje se odnose','1. Findings and the pages they are about')));
 if(!groups.length&&!rep.site.length)P.appendChild(mk('p','',T('Nema nalaza.','No findings.')));
 groups.forEach((g,i)=>{const b=mk('section','sp-f');const t=mk('h3','');t.append(mk('span','lv '+g.level,lvl(g.level)),document.createTextNode(' '+(i+1)+'. '+seoTxt(g.code,0,g.list.length,true)+' '),mk('span','sp-n',T('(stranica: '+g.list.length+')','(pages: '+g.list.length+')')));b.appendChild(t);
  const why=seoTxt(g.code,2,0),how=seoTxt(g.code,4,0);if(why.trim())b.appendChild(mk('p','',why));if(how.trim()){const p=mk('p','');p.appendChild(mk('b','',T('Kako: ','How: ')));p.appendChild(document.createTextNode(how));b.appendChild(p)}
  const tb=document.createElement('table');const th=document.createElement('tr');[T('Stranica','Page'),T('Šta je nađeno','What was found'),T('Predlog','Proposal')].forEach(x=>th.appendChild(mk('th','',x)));tb.appendChild(th);
  g.list.forEach(x=>{const tr=document.createElement('tr');const c1=mk('td','');c1.append(mk('b','',x.pg.path),mk('div','sp-m',x.pg.title||T('(bez naslova)','(no title)')));
   const c2=mk('td','',seoTxt(x.is.code,0,x.is.n));if(x.is.value)c2.appendChild(mk('div','sp-m','„'+x.is.value+'“'));const c3=mk('td','',x.is.suggest||'');tr.append(c1,c2,c3);tb.appendChild(tr)});b.appendChild(tb);P.appendChild(b)});
 rep.site.forEach(is=>{const b=mk('section','sp-f');const t=mk('h3','');t.append(mk('span','lv '+is.level,lvl(is.level)),document.createTextNode(' '+seoTxt(is.code,0,is.n)+' '),mk('span','sp-n',T('(ceo sajt)','(whole site)')));b.appendChild(t);
  const why=seoTxt(is.code,2,is.n),how=seoTxt(is.code,4,is.n);if(why.trim())b.appendChild(mk('p','',why));if(how.trim()){const p=mk('p','');p.appendChild(mk('b','',T('Kako: ','How: ')));p.appendChild(document.createTextNode(how));b.appendChild(p)}P.appendChild(b)});
 // 2. the pages: score, findings, the Google result
 P.appendChild(mk('h2','sp-br',T('2. Stranice','2. Pages')));
 const tb=document.createElement('table');const th=document.createElement('tr');[T('Stranica','Page'),T('Ocena','Score'),T('Važno','Important'),T('Preporuke','Advice'),T('Težina','Weight')].forEach(x=>th.appendChild(mk('th','',x)));tb.appendChild(th);
 rep.pages.forEach(pg=>{const tr=document.createElement('tr');const c1=mk('td','');c1.append(mk('b','',pg.path),mk('div','sp-m',pg.title||''));const n=l=>String(pg.issues.filter(x=>x.level===l).length);tr.append(c1,mk('td','sp-c',String(pg.score)),mk('td','sp-c',n('vazno')),mk('td','sp-c',n('preporuka')),mk('td','sp-c',(pg.kb||0)+' KB'));tb.appendChild(tr)});P.appendChild(tb);
 rep.pages.forEach(pg=>{const b=mk('section','sp-p');b.appendChild(mk('h3','',pg.path+' · '+pg.score+'/100'));b.appendChild(serp(r.base,pg));
  const real=pg.issues.filter(x=>x.code!=='og_auto');if(!real.length)b.appendChild(mk('p','sp-m',T('Na ovoj stranici nema nalaza.','No findings on this page.')));
  const ul=document.createElement('ul');real.forEach(is=>{const li=document.createElement('li');li.append(mk('span','lv '+is.level,lvl(is.level)),document.createTextNode(' '+seoTxt(is.code,0,is.n)));if(is.value)li.appendChild(mk('div','sp-m','„'+is.value+'“'));if(is.suggest)li.appendChild(mk('div','sp-m',T('Predlog: ','Proposal: ')+is.suggest));ul.appendChild(li)});if(real.length)b.appendChild(ul);P.appendChild(b)});
 P.appendChild(mk('p','sp-foot',T('Izveštaj je napravila Moba iz fajlova u folderu sajta. Pozicije u pretrazi i broj pretraga zna samo Google: Google Search Console.','The report was made by Moba from the files in the site folder. Positions in search and the number of searches are known only to Google: Google Search Console.')));
 document.body.appendChild(P);const t0=document.title;document.title=T('SEO izvestaj ','SEO report ')+host+' '+now.toISOString().slice(0,10);document.documentElement.classList.add('printing');
 const done=()=>{document.documentElement.classList.remove('printing');document.title=t0;P.remove();removeEventListener('afterprint',done)};addEventListener('afterprint',done);setTimeout(()=>window.print(),50)}
// ---- Search Console (0.27.0): searches on Google in Statistics, and the own domain's connection
function gscTable(rows,head,fmt){const t=mk('table','gsct');const tr=document.createElement('tr');head.forEach(h=>tr.appendChild(mk('th','',h)));const th=document.createElement('thead');th.appendChild(tr);t.appendChild(th);const tb=document.createElement('tbody');
 const nf=n=>Number(n).toLocaleString(LANG==='en'?'en-GB':'sr-Latn-RS');rows.forEach(r=>{const x=document.createElement('tr');[fmt(r.k),nf(r.c),nf(r.i),r.pos?String(r.pos).replace('.',LANG==='en'?'.':','):'–'].forEach(v=>x.appendChild(mk('td','',String(v))));tb.appendChild(x)});t.appendChild(tb);return t}
function drawGsc(g){const c=$('gscCard');if(!c)return;c.textContent='';if(!g){c.hidden=true;return}c.hidden=false;
 c.appendChild(mk('h2','',T('Google pretraga (Search Console)','Google search (Search Console)')));
 if(g.own_need&&g.source!=='vlasnik'){const m=mk('div','msg');txt(m,T('Sajt je na tvom domenu, pa Google podatke o pretrazi daje tvom Google nalogu. Poveži ga u kartici Sopstveni domen → Google Search Console.','The site is on your own domain, so Google gives the search data to your Google account. Connect it in Own domain → Google Search Console.'));m.style.cursor='pointer';m.onclick=()=>goCard('domain','gscOwn');c.appendChild(m);if(!g.days||!g.days.length)return}
 if(g.fetching||!g.days||!g.days.length){c.appendChild(mk('div','muted',T('Podaci još stižu: Google ih daje sa 2–3 dana zakašnjenja, a novom sajtu treba i nekoliko dana da se pojavi u pretrazi.','The data is on its way: Google gives it 2–3 days late, and a new site also needs a few days to show up in search.')));return}
 const ctr=g.impr?Math.round(1000*g.clicks/g.impr)/10:0,f=n=>n.toLocaleString(LANG==='en'?'en-GB':'sr-Latn-RS');
 const tiles=mk('div','tiles');[[f(g.clicks),T('klikova iz Google-a','clicks from Google')],[f(g.impr),T('prikaza u rezultatima','times shown in results')],[String(ctr).replace('.',LANG==='en'?'.':',')+'%',T('klikne od prikazanih','click when shown')],[g.pos?String(g.pos).replace('.',LANG==='en'?'.':','):'–',T('prosečna pozicija','average position')]].forEach(x=>{const d=mk('div','tile');d.append(mk('div','n',x[0]),mk('div','l',x[1]));tiles.appendChild(d)});c.appendChild(tiles);
 const until=g.until?new Date(g.until+'T12:00:00').toLocaleDateString(LANG==='en'?'en-GB':'sr-Latn-RS',{day:'numeric',month:'numeric'}):'';
 c.appendChild(mk('div','muted',T('Poslednjih 28 dana, do '+until+' (Google kasni 2–3 dana). Retke pretrage Google ne pokazuje pojedinačno, ali su u zbiru.','The last 28 days, until '+until+' (Google is 2–3 days late). Google does not show rare searches one by one, but they are in the totals.')));
 const gr=mk('div','gscg');const a=mk('div','');a.appendChild(mk('h3','',T('Šta su ljudi tražili','What people searched for')));
 if(g.queries&&g.queries.length)a.appendChild(gscTable(g.queries,[T('Pretraga','Search'),T('Klikovi','Clicks'),T('Prikazi','Shown'),T('Pozicija','Position')],k=>k));else a.appendChild(mk('div','muted',T('Još nema pretraga dovoljno čestih da ih Google pokaže.','No searches frequent enough for Google to show yet.')));
 const b=mk('div','');b.appendChild(mk('h3','',T('Stranice u pretrazi','Pages in search')));if(g.pages&&g.pages.length)b.appendChild(gscTable(g.pages,[T('Stranica','Page'),T('Klikovi','Clicks'),T('Prikazi','Shown'),T('Pozicija','Position')],k=>k==='/'?T('Početna strana','Home page'):k));else b.appendChild(mk('div','muted','–'));
 gr.append(a,b);c.appendChild(gr);
 if(g.source==='vlasnik')c.appendChild(mk('div','muted',T('Izvor: tvoj Google nalog (Sopstveni domen → Google Search Console).','Source: your Google account (Own domain → Google Search Console).')))}
async function loadGscOwn(){const c=$('gscOwn');if(!c)return;let s=null,err='';try{const x=await fetch('/api/gsc');if(x.ok)s=await x.json();else err=(await x.text()).trim()}catch(e){err=e.message}drawGscOwn(s,err)}
async function gscAct(b){try{const r=await post('/api/gsc',b);if(b.action==='link'&&r.url){window.open(r.url,'_blank','noopener');drawGscOwn(null,'',true);return}drawGscOwn(r,'')}catch(e){drawGscOwn(null,e.message)}}
function drawGscOwn(s,err,waiting){const c=$('gscOwn');c.textContent='';c.appendChild(mk('h2','',T('Google Search Console','Google Search Console')));
 c.appendChild(mk('div','muted',T('Za sajt na tvom domenu Google podatke o pretrazi (šta su ljudi tražili, koliko puta je sajt prikazan i kliknut, na kojoj poziciji) daje vlasniku domena. Poveži svoj Google nalog jednom, pa ih vidiš u Statistici. Kapija čuva samo dozvolu za Search Console (čita podatke i šalje sitemap tvog domena), a ti je ovde odvezuješ kad hoćeš.','For a site on your own domain Google gives the search data (what people searched for, how often the site was shown and clicked, at which position) to the owner of the domain. Connect your Google account once and you see it in Statistics. The gateway keeps only the Search Console permission (it reads the data and sends your domain’s sitemap), and you remove it here whenever you like.')));
 const row=mk('div','row');row.style.cssText='gap:10px;margin-top:12px;flex-wrap:wrap;align-items:center';
 if(waiting){const m=mk('div','msg');txt(m,T('Google se otvorio u novoj kartici. Izaberi nalog i dozvoli pristup Search Console-u, pa se vrati ovde.','Google opened in a new tab. Choose the account and allow access to Search Console, then come back here.'));c.appendChild(m);const b=mk('button','ghost sm',T('Gotovo, proveri','Done, check'));b.onclick=loadGscOwn;row.appendChild(b);c.appendChild(row);return}
 if(err){const m=mk('div','msg err');txt(m,err);c.appendChild(m)}
 if(!s){c.appendChild(row);return}
 if(!s.connected){if(!s.domain)c.appendChild(mk('p','muted',T('Prvo poveži domen iznad. Sajt na adresi kapije ('+(OVS&&OVS.url||'')+') Search Console dobija preko kapije, bez tvog Google naloga.','Connect a domain above first. A site on the gateway address gets Search Console through the gateway, without your Google account.')));
  if(s.google===false){c.appendChild(mk('p','muted',T('Kapija još nema uključenu prijavu preko Google-a, pa povezivanje sada nije moguće.','The gateway does not have Google sign-in turned on yet, so connecting is not possible now.')));return}
  const b=mk('button','',T('Poveži Google nalog','Connect a Google account'));b.disabled=!s.domain;b.onclick=()=>gscAct({action:'link'});row.appendChild(b);c.appendChild(row);
  c.appendChild(mk('p','muted',T('Domen prvo dodaj u Search Console (search.google.com/search-console → Dodaj svojstvo → Domen, pa TXT zapis kod svog DNS-a), istim Google nalogom koji ovde povezuješ.','First add the domain in Search Console (search.google.com/search-console → Add property → Domain, then a TXT record at your DNS), with the same Google account you connect here.')));return}
 const m=mk('div','msg'+(s.property&&!s.err?' ok':' err'));
 txt(m,(s.email?T('Povezan Google nalog: ','Connected Google account: ')+s.email+'. ':'')+(s.property?T('Svojstvo: ','Property: ')+s.property+'.':T('Ovaj nalog nema u Search Console-u domen '+(s.domain||'')+'. Dodaj ga tamo (svojstvo „Domen“), pa klikni Proveri ponovo.','This account has no domain '+(s.domain||'')+' in Search Console. Add it there (a “Domain” property), then click Check again.'))+(s.err?' '+T('Poslednja greška: ','Last error: ')+s.err:''));c.appendChild(m);
 if(s.props&&s.props.length>1){const sel=document.createElement('select');s.props.forEach(p=>{const o=document.createElement('option');o.value=p;o.textContent=p;sel.appendChild(o)});sel.value=s.property||'';sel.onchange=()=>gscAct({action:'property',property:sel.value});row.appendChild(sel)}
 const r1=mk('button','ghost sm',T('Proveri ponovo','Check again'));r1.onclick=()=>gscAct({action:'refresh'});const r2=mk('button','ghost sm danger',T('Odveži','Disconnect'));
 r2.onclick=async()=>{if(await mAsk(T('Odvezati Google nalog? Kapija briše dozvolu i podatke o pretrazi ovog sajta, a Google povlači pristup.','Disconnect the Google account? The gateway deletes the permission and this site’s search data, and Google withdraws the access.'),T('Odveži','Disconnect')))gscAct({action:'unlink'})};
 row.append(r1,r2);c.appendChild(row)}
// ---- redirects (0.25.0): an old address → a page of the site (301), in the signed version
let RDR=null;
async function getRedirs(){try{const x=await fetch('/api/preusmerenja');if(x.ok)RDR=await x.json()}catch(e){}return RDR}
async function loadRedirs(){const box=$('redirBox');if(!box)return;txt($('redirH'),T('Preusmerenja','Redirects'));if(!await getRedirs()){box.className='msg err';txt(box,T('Spisak preusmerenja nije dostupan.','The list of redirects is not available.'));return}box.className='';drawRedirs()}
function drawRedirs(){const box=$('redirBox');if(!box||!RDR)return;box.textContent='';
 box.appendChild(mk('div','muted',T('Stara adresa (preimenovana ili obrisana stranica) vodi na stranicu koja postoji, kao „preseljeno zauvek“ (301). Posetioci i Google stižu na pravu stranicu, a pozicija u pretrazi se ne gubi. Važi i kad je računar ugašen. Posle izmene sajt se ponovo objavljuje iz foldera.','An old address (a renamed or deleted page) leads to a page that exists, as “moved permanently” (301). Visitors and Google reach the right page, and the position in search is kept. It works when the computer is off too. After a change the site is published again from the folder.')));
 if(!RDR.list.length)box.appendChild(mk('p','muted',T('Još nema preusmerenja. Dodaj ga ovde, ili u Statistici kod adrese koja ne postoji.','No redirects yet. Add one here, or in Statistics next to an address that does not exist.')));
 else{const ul=mk('ul','rdl');RDR.list.forEach(x=>{const li=mk('li',x.active?'':'off');const a=mk('div','rdp');a.append(mk('code','',x.from),mk('span','ar','→'),mk('code','',x.to));li.appendChild(a);
  const del=mk('button','ghost sm danger',T('Ukloni','Remove'));del.onclick=async()=>{if(!await mAsk(T('Ukloniti preusmerenje sa '+x.from+'? Sajt se ponovo objavljuje, a stara adresa opet daje grešku 404.','Remove the redirect from '+x.from+'? The site is published again, and the old address gives error 404 again.'),T('Ukloni','Remove')))return;del.disabled=true;await saveRedir({from:x.from,delete:true})};li.appendChild(del);
  if(!x.active&&x.why)li.appendChild(mk('div','muted',x.why));ul.appendChild(li)});box.appendChild(ul)}
 const row=mk('div','row');row.style.cssText='gap:10px;align-items:center;margin-top:10px';const add=mk('button','sm',T('Novo preusmerenje','New redirect'));add.onclick=()=>redirDialog('');row.appendChild(add);
 row.appendChild(mk('span','muted',RDR.list.length+' / '+RDR.max));box.appendChild(row)}
async function saveRedir(b){try{RDR=await post('/api/preusmerenja',b);drawRedirs();return ''}catch(e){getRedirs().then(drawRedirs);return e.message||String(e)}}
function redirOf(p){return RDR&&RDR.list.find(x=>x.from===p)}
async function redirDialog(from){if(!RDR)await getRedirs();if(!RDR){await mTell(T('Spisak preusmerenja nije dostupan.','The list of redirects is not available.'));return false}
 if(!RDR.pages||!RDR.pages.length){await mTell(T('Prvo objavi sajt: preusmerava se na stranicu objavljenog sajta.','Publish the site first: a redirect leads to a page of the published site.'));return false}
 return new Promise(res=>{const d=document.createElement('dialog');d.className='mdl';
  d.appendChild(mk('p','',T('Posetioci i Google koji dođu na staru adresu stižu na stranicu koju izabereš (301, „preseljeno zauvek“).','Visitors and Google who come to the old address reach the page you choose (301, “moved permanently”).')));
  const l1=mk('label','rdf',T('Stara adresa','Old address'));const inp=document.createElement('input');inp.type='text';inp.value=from||'';inp.placeholder='/stara-strana.html';inp.spellcheck=false;
  const l2=mk('label','rdf',T('Vodi na stranicu','Leads to the page'));const sel=document.createElement('select');RDR.pages.forEach(p=>{const o=document.createElement('option');o.value=p;o.textContent=p==='/'?T('Početna strana (/)','Home page (/)'):p;sel.appendChild(o)});
  const out=mk('div','msg err');out.hidden=true;out.style.marginBottom='12px';
  const r=mk('div','mdl-row');const done=v=>{d.close();d.remove();res(v)};
  const c=mk('button','ghost',T('Odustani','Cancel'));c.onclick=()=>done(false);
  const ok=mk('button','',T('Preusmeri i objavi','Redirect and publish'));
  ok.onclick=async()=>{let f=inp.value.trim();try{if(/^https?:\/\//i.test(f)){const u=new URL(f);f=decodeURIComponent(u.pathname)}}catch(e){}if(f&&f[0]!=='/')f='/'+f;
   ok.disabled=true;out.hidden=true;txt(ok,T('Objavljujem…','Publishing…'));const err=await saveRedir({from:f,to:sel.value});
   if(err){out.hidden=false;txt(out,err);ok.disabled=false;txt(ok,T('Preusmeri i objavi','Redirect and publish'));return}done(true)};
  r.append(c,ok);d.append(l1,inp,l2,sel,out,r);d.addEventListener('cancel',e=>{e.preventDefault();done(false)});
  document.body.appendChild(d);d.showModal();(from?sel:inp).focus()})}
// next to an address that does not exist: "Redirect to…", or where it already leads
function redirBtns(ul,items,after){if(!ul||!items)return;[...ul.children].forEach((li,i)=>{const it=items[i];if(!it||it.k==='…'||li.classList.contains('muted'))return;const r=li.querySelector('.r');if(!r)return;const p=String(it.k).split('?')[0];
 const has=redirOf(p);if(has){r.insertBefore(mk('span','rdto','→ '+has.to),r.lastChild);return}
 const b=mk('button','ghost sm rdb',T('Preusmeri na…','Redirect to…'));b.onclick=async()=>{if(await redirDialog(p)&&after)after()};r.insertBefore(b,r.lastChild)})}
async function loadSEO(){const box=$('seoBox');await loadRedirs();let r;try{const x=await fetch('/api/seo');if(!x.ok)throw new Error((await x.text()).trim());r=await x.json()}catch(e){box.className='msg err';txt(box,e.message);return}
 box.className='';box.textContent='';const rep=r.report;if(rep){rep.pages=rep.pages||[];rep.top=rep.top||[];rep.site=rep.site||[];rep.pages.forEach(pg=>pg.issues=pg.issues||[])} // 0.39.1: an older Moba sent null for a page without findings
 if(!rep){box.appendChild(mk('div','muted',T('Prvo izaberi folder sajta (kartica Sajt), pa ovde vidiš šta Google nalazi na stranicama.','First choose the site’s folder (Site tab); then you see here what Google finds on the pages.')));seoBiz(box,r.biz||{});return}
 const sm=mk('div','seosum');const sc=mk('div','seosc '+(rep.score>=90?'ok':rep.score>=70?'mid':'bad'));sc.append(document.createTextNode(String(rep.score)),mk('small','','/100'));
 const st=mk('div','');st.appendChild(mk('b','',rep.score>=90?T('Tehnički je sve u redu.','Technically all is well.'):rep.score>=70?T('Ima par stvari koje vredi popraviti.','A few things are worth fixing.'):T('Google teško razume ove stranice.','Google has a hard time with these pages.')));
 st.appendChild(mk('div','muted',rep.score>=90?T('Sada najviše pomažu dobri tekstovi i linkovi sa drugih sajtova (Google profil firme, društvene mreže, imenici).','Now good texts and links from other sites help most (Google business profile, social media, directories).'):T('Popravi prvo ono označeno kao „važno“, pa objavi sajt.','Fix what is marked “important” first, then publish the site.')));
 const again=mk('button','ghost sm',T('Proveri ponovo','Check again'));again.onclick=loadSEO;const pdf=mk('button','sm',T('Izvezi PDF','Export PDF'));pdf.title=T('Izveštaj sa svim nalazima i stranicama na koje se odnose; u prozoru za štampu izaberi „Sačuvaj kao PDF“','A report with all findings and the pages they are about; in the print window choose “Save as PDF”');pdf.onclick=()=>{try{seoPrint(r,stt)}catch(e){document.documentElement.classList.remove('printing');modal(T('PDF nije napravljen: ','The PDF was not made: ')+e.message+T(' (pošalji ovu poruku podršci)',' (send this message to support)'),{cancel:false})}};const bx=mk('div','row');bx.style.cssText='margin-left:auto;gap:8px';bx.append(pdf,again);sm.append(sc,st,bx);box.appendChild(sm);
 let stt=null;try{const x=await fetch('/api/stats');if(x.ok)stt=await x.json()}catch(e){}
 const fromSearch={};if(stt&&stt.search)stt.search.forEach(x=>{const k=statPage(x.k);fromSearch[k]=(fromSearch[k]||0)+x.n});
 const top=rep.top.filter(is=>SEOSPEED.indexOf(is.code)<0);
 if(top.length){box.appendChild(mk('h3','',T('Najvažnije za ceo sajt','Most important for the whole site')));top.forEach(is=>box.appendChild(seoItem(is,is.code.endsWith('_dup')?'':pagesN(is.n)+': ',true)))}
 else box.appendChild(mk('div','msg ok',T('Nema ničeg važnog za popravku.','Nothing important to fix.')));
 rep.site.forEach(is=>box.appendChild(seoItem(is)));
 // speed: the same finding on several pages is one line
 {const sp={},ord={vazno:0,preporuka:1,info:2};rep.pages.forEach(pg=>pg.issues.forEach(is=>{if(SEOSPEED.indexOf(is.code)<0)return;const a=sp[is.code]||(sp[is.code]={code:is.code,level:is.level,n:0,sum:0});a.n++;a.sum+=is.n||0;if(ord[is.level]<ord[a.level])a.level=is.level}));
  const list=Object.values(sp).sort((a,b)=>ord[a.level]-ord[b.level]||b.n-a.n);box.appendChild(mk('h3','',T('Brzina stranica','Page speed')));
  if(!list.filter(a=>a.level!=='info').length)box.appendChild(mk('div','msg ok',T('Stranice su lake i ništa ne zadržava prikaz.','The pages are light and nothing holds up showing them.')));
  list.forEach(a=>box.appendChild(seoItem({code:a.code,level:a.level,n:a.code==='img_lazy'||a.code==='img_dims'?a.sum:a.n},a.code==='img_lazy'||a.code==='img_dims'?'':pagesN(a.n)+': ',a.code!=='img_lazy'&&a.code!=='img_dims')))}
 // from search engines (statistics of the last 30 days)
 {const h=mk('h3','',T('Iz pretrage (30 dana)','From search (30 days)'));box.appendChild(h);
  if(!stt){box.appendChild(mk('div','muted',T('Statistika sada nije dostupna (kapija ne odgovara).','The statistics are not available now (the gateway does not answer).')))}
  else if(stt.search===undefined){box.appendChild(mk('div','muted',T('Kapija još ne broji posete iz pretrage (stiže sa nadogradnjom kapije).','The gateway does not count visits from search yet (comes with the gateway upgrade).')))}
  else{const tv=stt.days.reduce((a,d)=>a+d.views,0),sn=stt.search_total||0;
   box.appendChild(mk('div','',sn?T(sn+' poseta je došlo iz pretrage (Google, Bing, DuckDuckGo…), '+(tv?Math.round(100*sn/tv):0)+'% svih poseta.',sn+' visits came from search (Google, Bing, DuckDuckGo…), '+(tv?Math.round(100*sn/tv):0)+'% of all visits.'):T('Još niko nije došao iz pretrage. Novom sajtu Google treba od nekoliko dana do nekoliko nedelja; pomaže prijava u Google Search Console i Google profil firme.','Nobody has come from search yet. Google needs from a few days to a few weeks for a new site; adding it to Google Search Console and a Google business profile helps.')));
   if(sn){const ul=mk('ul','kv');kvList(ul,stt.search.slice(0,10).map(x=>({k:x.k,n:x.n})),'');box.appendChild(ul)}
   const none=rep.pages.filter(pg=>!fromSearch[pg.path]&&!/^(hvala|thanks|thank-you|potvrda|uspesno|success)/.test(pg.path.split('/').pop()));
   if(sn&&none.length){const d=document.createElement('details');d.className='seoi';const s=document.createElement('summary');s.append(mk('span','lv info',T('info','info')),mk('span','',T(pagesN(none.length)+' bez ijedne posete iz pretrage',pagesN(none.length)+' without a single visit from search')));d.appendChild(s);const ex=mk('div','ex');
    ex.appendChild(mk('p','',T('Google ih možda još nije uvrstio, ili ih ne smatra dobrim odgovorom ni za jednu pretragu. Svakoj daj jasan naslov i opis o onome što ljudi traže (npr. „torte po porudžbini Požega“), i linkuj je sa početne.','Google may not have included them yet, or does not see them as a good answer to any search. Give each a clear title and description about what people search for, and link it from the home page.')));
    ex.appendChild(mk('p','muted',none.map(pg=>pg.path).join(', ')));d.appendChild(ex);box.appendChild(d)}
   (stt.search_miss||[]).forEach(x=>{const d=document.createElement('details');d.className='seoi';const s=document.createElement('summary');s.append(mk('span','lv vazno',T('važno','important')),mk('span','',T('Google šalje ljude na stranicu koje nema: ','Google sends people to a page that does not exist: ')+x.k+' ('+x.n+'×)'));d.appendChild(s);const ex=mk('div','ex');
    ex.appendChild(mk('p','',T('Verovatno je ta stranica postojala ranije (ili je preimenovana), a Google je još pamti. Posetilac vidi grešku 404 i odlazi.','The page probably existed before (or was renamed) and Google still remembers it. The visitor sees a 404 error and leaves.')));
    const p=mk('p','');p.appendChild(mk('b','',T('Kako: ','How: ')));p.appendChild(document.createTextNode(T('preusmeri tu adresu na stranicu koja je zamenila staru (Google prenosi i poziciju), ili vrati staru stranicu.','redirect that address to the page that replaced the old one (Google carries the position over too), or bring the old page back.')));ex.appendChild(p);{const xp=String(x.k).split('?')[0],has=redirOf(xp);if(has)ex.appendChild(mk('div','msg ok',T('Preusmereno na ','Redirected to ')+has.to));else{const rb=mk('button','sm',T('Preusmeri na…','Redirect to…'));rb.onclick=async()=>{if(await redirDialog(xp))loadSEO()};ex.appendChild(rb)}}d.appendChild(ex);box.appendChild(d)})}}
 const pd=document.createElement('details');pd.style.marginTop='12px';pd.appendChild(mk('summary','',T('Stranice ('+rep.pages.length+'): ocena i kako izgleda u Google rezultatu','Pages ('+rep.pages.length+'): score and how it looks in a Google result')));
 rep.pages.forEach(pg=>{const d=document.createElement('details');d.className='seoi seopg';const s=document.createElement('summary');s.append(mk('span','',pg.title||pg.path),mk('span','sc',(fromSearch[pg.path]?T('iz pretrage ','from search ')+fromSearch[pg.path]+' · ':'')+pg.score+' · '+pg.path));d.appendChild(s);const ex=mk('div','ex');ex.appendChild(serp(r.base,pg));
  const real=pg.issues.filter(x=>x.code!=='og_auto');if(!real.length)ex.appendChild(mk('div','muted',T('Ova stranica je u redu.','This page is fine.')));real.forEach(is=>ex.appendChild(seoItem(is)));d.appendChild(ex);pd.appendChild(d)});
 box.appendChild(pd);seoBiz(box,r.biz||{});
 const nt=mk('div','muted');nt.style.cssText='font-size:13.5px;margin-top:12px';nt.textContent=T('Moba sama daje sitemap.xml i robots.txt, a pri objavi dodaje Open Graph i podatke o firmi; fajlovi u folderu se ne menjaju. Pozicije u pretrazi i broj pretraga zna samo Google: sajt prijavi u Google Search Console (besplatno).','Moba provides sitemap.xml and robots.txt itself, and adds Open Graph and the business details when publishing; the files in the folder are not changed. Positions in search and how often people search only Google knows: add the site to Google Search Console (free).');box.appendChild(nt)}
const SEOTYPES=[['LocalBusiness','Lokalna firma (opšte)','Local business (general)'],['Bakery','Pekara','Bakery'],['Florist','Cvećara','Florist'],['Restaurant','Restoran','Restaurant'],['CafeOrCoffeeShop','Kafić','Café'],['Store','Prodavnica','Shop'],['HairSalon','Frizer','Hair salon'],['BeautySalon','Kozmetički salon','Beauty salon'],['AutoRepair','Auto servis','Car repair'],['Dentist','Stomatolog','Dentist'],['HomeAndConstructionBusiness','Građevina, kuća i bašta','Home, building and garden'],['RealEstateAgent','Agencija za nekretnine','Real estate agency'],['ProfessionalService','Usluge (opšte)','Services (general)'],['LodgingBusiness','Smeštaj','Lodging']];
// osmMap (0.16.1): a small OpenStreetMap through Moba (/api/maptile): drag to move,
// wheel or +/− to zoom, a click picks the place. No outside script or address.
function osmMap(el,la,ln,z,onPick){el.className='osm';el.textContent='';const vp=mk('div','vp');const layer=mk('div','tl');const pin=mk('div','pin'),gh=mk('div','pin gh');pin.hidden=gh.hidden=true;
 const zb=mk('div','zb'),zp=mk('button','','+'),zm=mk('button','','−');zp.type=zm.type='button';zb.append(zp,zm);const at=mk('div','attr','© OpenStreetMap');const no=mk('div','nomap',T('Podloga mape se ne učitava. Tačku i dalje možeš da izabereš klikom.','The map does not load. You can still pick the point with a click.'));no.hidden=true;
 vp.append(layer,gh,pin,zb,at);el.append(vp,no);
 const P=(a,o,zz)=>{const s=256*Math.pow(2,zz),r=a*Math.PI/180;return[(o+180)/360*s,(1-Math.log(Math.tan(r)+1/Math.cos(r))/Math.PI)/2*s]};
 const U=(x,y,zz)=>{const s=256*Math.pow(2,zz),n=Math.PI-2*Math.PI*y/s;return[180/Math.PI*Math.atan(Math.sinh(n)),x/s*360-180]};
 let c=P(la,ln,z),pk=null,gp=null;
 const place=(m,p)=>{if(!p){m.hidden=true;return}const q=P(p[0],p[1],z);m.hidden=false;m.style.left=(q[0]-c[0]+vp.clientWidth/2)+'px';m.style.top=(q[1]-c[1]+vp.clientHeight/2)+'px'};
 const draw=()=>{layer.textContent='';const w=vp.clientWidth||600,h=vp.clientHeight||320,x0=c[0]-w/2,y0=c[1]-h/2,n=1<<z;
  for(let tx=Math.floor(x0/256);tx<=Math.floor((x0+w)/256);tx++)for(let ty=Math.floor(y0/256);ty<=Math.floor((y0+h)/256);ty++){if(ty<0||ty>=n)continue;const im=document.createElement('img');im.alt='';im.draggable=false;im.style.left=(tx*256-x0)+'px';im.style.top=(ty*256-y0)+'px';im.onerror=()=>{im.remove();no.hidden=false};im.src='/api/maptile?z='+z+'&x='+(((tx%n)+n)%n)+'&y='+ty;layer.appendChild(im)}
  place(pin,pk);place(gh,gp)};
 const zoom=dz=>{const nz=Math.max(3,Math.min(19,z+dz));if(nz===z)return;const k=Math.pow(2,nz-z);c=[c[0]*k,c[1]*k];z=nz;draw()};
 zp.onclick=()=>zoom(1);zm.onclick=()=>zoom(-1);zb.addEventListener('pointerdown',e=>e.stopPropagation());
 let down=null,moved=false;
 vp.addEventListener('pointerdown',e=>{down=[e.clientX,e.clientY,c[0],c[1]];moved=false;vp.setPointerCapture(e.pointerId)});
 vp.addEventListener('pointermove',e=>{if(!down)return;const dx=e.clientX-down[0],dy=e.clientY-down[1];if(Math.abs(dx)+Math.abs(dy)>4)moved=true;if(moved){c=[down[2]-dx,down[3]-dy];draw()}});
 vp.addEventListener('pointerup',e=>{if(down&&!moved){const r=vp.getBoundingClientRect();const p=U(c[0]-vp.clientWidth/2+(e.clientX-r.left),c[1]-vp.clientHeight/2+(e.clientY-r.top),z);pk=[Math.round(p[0]*1e6)/1e6,Math.round(p[1]*1e6)/1e6];place(pin,pk);onPick(pk)}down=null});
 vp.addEventListener('wheel',e=>{e.preventDefault();zoom(e.deltaY<0?1:-1)},{passive:false});
 requestAnimationFrame(draw);
 return{pin:p=>{pk=p;place(pin,pk)},ghost:p=>{gp=p;place(gh,gp)},go:(a,o,zz)=>{z=zz;c=P(a,o,z);draw()}}}
// 0.32.0: opening hours by day (the text stays the one Google reads: Mo-Fr 09:00-20:00, Sa 09:00-15:00)
const HDAYS=['Mo','Tu','We','Th','Fr','Sa','Su'];
function hoursParse(h){const out=[[],[],[],[],[],[],[]];let pend=[],last=[];const idx=d=>HDAYS.findIndex(x=>x.toLowerCase()===String(d).toLowerCase());
 const days=sp=>{const l=[];sp.split(',').forEach(dr=>{const [a,b]=dr.split('-');let i=idx(a),j=b===undefined?i:idx(b);if(i<0||j<0)return;for(let k=i;;k=(k+1)%7){l.push(k);if(k===j)break}});return l};
 String(h||'').split(',').forEach(part=>{const f=part.trim().split(/\s+/).filter(Boolean);let ds,tm;if(f.length===1&&f[0].includes(':')){ds=last;tm=f[0]}else if(f.length===1){pend=pend.concat(days(f[0]));return}else if(f.length===2){ds=pend.concat(days(f[0]));tm=f[1]}else{pend=[];return}
  pend=[];const m=/^(\d\d:\d\d)-(\d\d:\d\d)$/.exec(tm);if(!m)return;ds.forEach(k=>out[k].push([m[1],m[2]]));last=ds});return out}
function hoursText(w){const key=d=>w[d].map(r=>r[0]+'-'+r[1]).join(', ');const parts=[];let i=0;
 while(i<7){const k=key(i);let j=i;while(j+1<7&&key(j+1)===k)j++;if(k){const d=i===j?HDAYS[i]:HDAYS[i]+'-'+HDAYS[j];w[i].forEach((r,x)=>parts.push((x?'':d+' ')+r[0]+'-'+r[1]))}i=j+1}
 return parts.join(', ').replace(/(\S+ \d\d:\d\d-\d\d:\d\d), (\d)/g,'$1, $2')}
function hoursDialog(cur,done){const old=document.querySelector('.hdlg');if(old)old.remove();let w=hoursParse(cur);
 if(!w.some(x=>x.length))w=[0,1,2,3,4].map(()=>[['09:00','17:00']]).concat([[],[]]);
 const box=mk('div','gbpick hdlg');const names=LANG==='en'?['Monday','Tuesday','Wednesday','Thursday','Friday','Saturday','Sunday']:['Ponedeljak','Utorak','Sreda','Četvrtak','Petak','Subota','Nedelja'];
 box.appendChild(mk('b','',T('Radno vreme','Opening hours')));
 const pre=mk('div','row');pre.style.cssText='gap:6px;flex-wrap:wrap;margin:10px 0';
 const presets=[[T('Radnim danima 9–17','Weekdays 9–17'),'Mo-Fr 09:00-17:00'],[T('Pon–Pet 9–20, Sub 9–15','Mon–Fri 9–20, Sat 9–15'),'Mo-Fr 09:00-20:00, Sa 09:00-15:00'],[T('Svaki dan 8–22','Every day 8–22'),'Mo-Su 08:00-22:00'],[T('Sa pauzom 9–13 i 16–20','With a break 9–13 and 16–20'),'Mo-Fr 09:00-13:00, 16:00-20:00, Sa 09:00-13:00'],[T('Non-stop (0–24, svaki dan)','Round the clock (0–24, every day)'),'Mo-Su 00:00-24:00']];
 presets.forEach(p=>{const b=mk('button','ghost sm',p[0]);b.type='button';b.onclick=()=>{w=hoursParse(p[1]);draw()};pre.appendChild(b)});box.appendChild(pre);
 const tb=mk('div','');tb.style.cssText='flex:1;overflow:auto;display:grid;gap:6px;align-content:start';box.appendChild(tb);
 const tm=(v,f)=>{const i=document.createElement('input');i.type='time';i.value=v==='24:00'?'23:59':v;i.style.width='auto';i.onchange=()=>f(i.value==='23:59'?'24:00':i.value);return i};
 function draw(){tb.textContent='';w.forEach((rs,d)=>{const r=mk('div','row');r.style.cssText='gap:8px;flex-wrap:wrap;align-items:center;padding:6px 0;border-top:1px solid var(--line)';
  const on=document.createElement('input');on.type='checkbox';on.checked=rs.length>0;on.onchange=()=>{w[d]=on.checked?[['09:00','17:00']]:[];draw()};
  const nm=mk('label','row',names[d]);nm.style.cssText='gap:6px;width:130px;font-weight:600';nm.prepend(on);r.appendChild(nm);
  if(!rs.length)r.appendChild(mk('span','muted',T('ne radi','closed')));
  rs.forEach((x,i)=>{const z=mk('span','row');z.style.gap='4px';z.append(tm(x[0],v=>{x[0]=v}),mk('span','','–'),tm(x[1],v=>{x[1]=v}));
   if(x[0]==='00:00'&&x[1]==='24:00')z.appendChild(mk('span','muted',T(' (0–24)',' (0–24)')));
   if(i>0){const rm=mk('button','ghost sm','×');rm.type='button';rm.title=T('Ukloni','Remove');rm.onclick=()=>{rs.splice(i,1);draw()};z.appendChild(rm)}r.appendChild(z)});
  if(rs.length===1){const a=mk('button','ghost sm',T('+ pauza','+ break'));a.type='button';a.onclick=()=>{rs.push(['16:00','20:00']);draw()};r.appendChild(a)}
  if(d===0&&rs.length){const c=mk('button','ghost sm',T('Isto za Uto–Pet','Same for Tue–Fri'));c.type='button';c.onclick=()=>{for(let k=1;k<5;k++)w[k]=rs.map(x=>x.slice());draw()};r.appendChild(c)}
  tb.appendChild(r)})}
 draw();const ft=mk('div','row');ft.style.cssText='gap:8px;justify-content:flex-end;margin-top:10px';
 const no=mk('button','ghost sm',T('Odustani','Cancel'));no.type='button';no.onclick=()=>box.remove();
 const ok=mk('button','sm',T('Sačuvaj radno vreme','Save the hours'));ok.type='button';ok.onclick=()=>{box.remove();done(hoursText(w))};ft.append(no,ok);box.appendChild(ft);document.body.appendChild(box)}
function seoBiz(box,b,onSaved){const d=document.createElement('details');d.style.marginTop='12px';d.appendChild(mk('summary','',T('Podaci o firmi za Google','Business details for Google')+(b.name?' ✓':'')));
 d.appendChild(mk('div','muted',T('Google iz njih zna ime, adresu, telefon i radno vreme (prikazuje ih u rezultatima i na mapi). Moba ih pri objavi dodaje na početnu stranicu kao schema.org podatke.','Google learns the name, address, phone and opening hours from them (it shows them in results and on the map). Moba adds them to the home page as schema.org data when publishing.')));
 const g=mk('div','seobiz'),f={};const fld=(k,l,ph)=>{const la=document.createElement('label');la.appendChild(document.createTextNode(l));const i=document.createElement('input');i.type='text';i.value=b[k]||'';i.placeholder=ph||'';i.autocomplete='off';la.appendChild(i);f[k]=i;g.appendChild(la)};
 fld('name',T('Naziv firme','Business name'));{const la=document.createElement('label');la.appendChild(document.createTextNode(T('Delatnost','Kind of business')));const s=document.createElement('select');SEOTYPES.forEach(x=>{const o=document.createElement('option');o.value=x[0];o.textContent=LANG==='en'?x[2]:x[1];if((b.type||'LocalBusiness')===x[0])o.selected=true;s.appendChild(o)});la.appendChild(s);f.type=s;g.appendChild(la)}
 fld('street',T('Ulica i broj','Street and number'));fld('city',T('Mesto','Town'));fld('postal',T('Poštanski broj','Postal code'));fld('phone',T('Telefon','Phone'),'+381 …');fld('email',T('Mejl','E-mail'));fld('hours',T('Radno vreme','Opening hours'),'Mo-Fr 08:00-16:00, Sa 09:00-13:00');
 {const hb=mk('button','ghost sm',T('Izaberi dane i sate…','Choose days and hours…'));hb.type='button';hb.style.justifySelf='start';hb.onclick=()=>hoursDialog(f.hours.value,v=>{f.hours.value=v;sv.onclick()});f.hours.parentNode.appendChild(hb);f.hours.parentNode.style.display='grid';f.hours.parentNode.style.gap='6px'}
 d.appendChild(g);
 // the place on the map (0.16.1): where the address points, and the owner's click
 let pt=b.lat||b.lng?[b.lat,b.lng]:null,map=null;const loc=mk('div','seoloc');loc.appendChild(mk('b','',T('Mesto na mapi','Place on the map')));
 const li=mk('div','muted');const fmt=p=>p[0].toFixed(5)+', '+p[1].toFixed(5);
 const say=(t,c)=>{li.className=c||'muted';li.textContent=t};
 const stateTxt=()=>say(pt?T('Izabrano: '+fmt(pt)+'. Google dobija tačno ovo mesto.','Chosen: '+fmt(pt)+'. Google gets exactly this place.'):T('Nije izabrano: Google mesto traži po adresi. Proveri da li adresa pokazuje pravo mesto.','Not chosen: Google finds the place by the address. Check that the address points to the right place.'));
 stateTxt();const bf=mk('button','ghost sm',T('Pronađi adresu na mapi','Find the address on the map')),bc=mk('button','ghost sm',T('Ukloni tačku','Remove the point'));bc.hidden=!pt;
 const mapBox=mk('div','');const open=(la,ln,z)=>{if(!map)map=osmMap(mapBox,la,ln,z,p=>{pt=p;map.pin(pt);bc.hidden=false;say(T('Izabrano: '+fmt(pt)+'. Sačuvano.','Chosen: '+fmt(pt)+'. Saved.'),'msg ok');sv.onclick()});else map.go(la,ln,z);map.pin(pt)};
 bf.onclick=async()=>{const q=[f.street.value,[f.postal.value,f.city.value].filter(Boolean).join(' '),'Srbija'].filter(x=>x.trim()).join(', ');if(!f.city.value.trim()&&!f.street.value.trim()){say(T('Upiši ulicu i mesto, pa probaj ponovo.','Enter the street and town, then try again.'),'msg err');return}
  bf.disabled=true;say(T('Tražim…','Searching…'));try{const x=await fetch('/api/geocode?q='+encodeURIComponent(q));if(!x.ok)throw new Error((await x.text()).trim());const g=await x.json();
   if(g.found){open(g.lat,g.lng,g.exact?18:15);map.ghost([g.lat,g.lng]);say(T('Siva oznaka: tu pokazuje adresa'+(g.exact?'':' (samo približno: ulica ili mesto)')+'. Ako nije tačno, klikni na pravo mesto na mapi.','Grey marker: where the address points'+(g.exact?'':' (only roughly: the street or the town)')+'. If it is wrong, click the right place on the map.'),g.exact?'muted':'msg warn')}
   else{open(pt?pt[0]:44.0,pt?pt[1]:20.9,pt?16:7);say(T('Adresa nije pronađena. Pomeri mapu do svog mesta i klikni na njega.','The address was not found. Move the map to your place and click it.'),'msg warn')}}
  catch(e){say(e.message,'msg err')}bf.disabled=false};
 bc.onclick=()=>{pt=null;if(map)map.pin(null);bc.hidden=true;say(T('Tačka je uklonjena.','The point is removed.'),'msg');sv.onclick()};
 const br=mk('div','row');br.append(bf,bc);loc.append(li,br,mapBox);d.appendChild(loc);if(pt)open(pt[0],pt[1],17);
 const sv=mk('button','sm',T('Sačuvaj','Save'));const ms=mk('div','msg');
 sv.onclick=async()=>{const o={};Object.keys(f).forEach(k=>o[k]=f[k].value);if(pt){o.lat=pt[0];o.lng=pt[1]}sv.disabled=true;try{await post('/api/seo',{biz:o});ms.className='msg ok';txt(ms,T('Sačuvano. Na sajt ide pri sledećoj objavi.','Saved. It goes to the site with the next publication.'));if(onSaved)onSaved()}catch(e){ms.className='msg err';txt(ms,e.message)}sv.disabled=false};
 d.append(sv,ms);box.appendChild(d)}
// ---- the owner's phone (0.18.0): messages on the phone, also when this computer is off ----
let PHPOLL=null;
async function loadPhones(fresh){const box=$('phoneBox');let r;try{const x=await fetch('/api/telefon');if(!x.ok)throw new Error((await x.text()).trim());r=await x.json()}catch(e){box.className='msg err';txt(box,e.message);return}
 const ph=r.phones||[];if(fresh&&ph.some(p=>!fresh.includes(p.id))){clearInterval(PHPOLL);PHPOLL=null}
 if(PHPOLL&&!fresh)return;
 box.className='';box.textContent='';
 box.appendChild(mk('div','muted',T('Poruke, porudžbine i rezervacije sa tvojih sajtova stižu na telefon čim ih sajt primi, i kad je ovaj računar ugašen. Sa telefona menjaš stanje porudžbine i odgovaraš posetiocu, i kad je računar ugašen.','Messages, orders and bookings from your sites reach the phone the moment the site gets them, also when this computer is off. From the phone you change an order\'s status and reply to a visitor, also when the computer is off.')));
 if(fresh&&ph.some(p=>!fresh.includes(p.id)))box.appendChild(mk('div','msg ok',T('Telefon je povezan. Pošalji probno obaveštenje da proveriš.','The phone is paired. Send a test notification to check.')));
 const fmtD=t=>t?new Date(t*1000).toLocaleDateString(LANG==='en'?'en-GB':'sr-Latn-RS'):'';
 ph.forEach(p=>{const row=mk('div','phrow');const l=mk('div','');l.appendChild(mk('b','',p.name));l.appendChild(mk('div','muted',T('povezan ','paired ')+fmtD(p.created)+(p.sent?T(' · poslato '+p.sent,' · sent '+p.sent):'')+(p.sites&&p.sites.length>1?T(' · sajtova: '+p.sites.length,' · sites: '+p.sites.length):'')));if(p.err)l.appendChild(mk('div','msg err',T('Poslednje slanje nije uspelo: ','The last send failed: ')+p.err));
  const rm=mk('button','ghost sm',T('Odveži','Unpair'));rm.onclick=async()=>{if(!confirm(T('Odvezati „'+p.name+'“? Na njega više neće stizati poruke.','Unpair “'+p.name+'”? Messages will no longer reach it.')))return;try{await post('/api/telefon',{action:'remove',id:p.id});loadPhones()}catch(e){alert(e.message)}};row.append(l,rm);box.appendChild(row)});
 const bar=mk('div','row');bar.style.marginTop='10px';const pair=mk('button','sm',ph.length?T('Poveži još jedan telefon','Pair another phone'):T('Poveži telefon','Pair a phone'));bar.appendChild(pair);
 if(ph.length){const tb=mk('button','ghost sm',T('Pošalji probno obaveštenje','Send a test notification'));const tm=mk('span','muted');tb.onclick=async()=>{tb.disabled=true;try{const x=await post('/api/telefon',{action:'test'});txt(tm,x.sent===x.phones?T('Poslato. Stiže za nekoliko sekundi.','Sent. It arrives in a few seconds.'):T('Poslato na '+x.sent+' od '+x.phones+'.','Sent to '+x.sent+' of '+x.phones+'.'))}catch(e){txt(tm,e.message)}tb.disabled=false};bar.append(tb,tm)}
 box.appendChild(bar);const out=mk('div','');box.appendChild(out);
 pair.onclick=async()=>{pair.disabled=true;let k;try{k=await post('/api/telefon',{action:'pair'})}catch(e){out.className='msg err';txt(out,e.message);pair.disabled=false;return}
  out.className='phpair';out.textContent='';const host=k.url.replace(/^https?:\/\//,'').replace(/\?.*$/,'').replace(/\/$/,'').replace(/\/telefon$/,LANG==='en'?'/phone':'/telefon');
  const st=mk('ol','');st.appendChild(mk('li','',T('Na telefonu otvori ','On the phone open ')));st.lastChild.appendChild(mk('b','',host));st.lastChild.appendChild(document.createTextNode(T(' i dodirni „Dodaj na početni ekran“.',' and tap “Add to home screen”.')));
  st.appendChild(mk('li','',T('Otvori Mobu sa početnog ekrana telefona, skeniraj ovaj kod ili upiši slova, i dozvoli obaveštenja.','Open Moba from the phone’s home screen, scan this code or type the letters, and allow notifications.')));
  const row=mk('div','row');row.style.cssText='align-items:center;gap:18px;flex-wrap:wrap;margin-top:8px';const q=mk('div','qr');q.innerHTML=k.qr;const c=mk('div','phcode',k.code.slice(0,4)+'-'+k.code.slice(4));row.append(q,c);
  out.append(st,row,mk('div','muted',T('Kod važi 10 minuta i samo za jedan telefon. Čekam telefon…','The code is valid for 10 minutes and for one phone only. Waiting for the phone…')));
  const before=ph.map(p=>p.id);clearInterval(PHPOLL);const until=Date.now()+600000;PHPOLL=setInterval(()=>{if(Date.now()>until||!$('phoneBox').isConnected){clearInterval(PHPOLL);PHPOLL=null;return}loadPhones(before)},3000);pair.disabled=false}}
async function loadMsgs(){
 {const ae=document.activeElement,mb=$('msgs');if(ae&&mb&&mb.contains(ae)&&/^(TEXTAREA|INPUT|SELECT)$/.test(ae.tagName))return} // do not redraw under a reply or a note being typed
 try{const r=await (await fetch('/api/messages')).json();txt($('unread'),r.unread?String(r.unread):'');txt($('navMsgs'),r.unread?String(r.unread):'');txt($('navBook'),r.unread_book?String(r.unread_book):'');
 if(!BIZ){try{BIZ=await (await fetch('/api/biz')).json()}catch(e){}}
 MAILREADY=!!r.mail_ready;
 const all=r.messages||[],books=all.filter(m=>m.booking),msgs=all.filter(m=>!m.booking),spam=msgs.filter(m=>m.spam),ok=msgs.filter(m=>!m.spam);
 // bookings: a note with a link, not the bookings themselves
 const bb=$('msgBook');bb.textContent='';const nb=r.unread_book||0;
 if(nb){const d=mk('div','bkban');const few=nb%10>=2&&nb%10<=4&&(nb%100<12||nb%100>14),one=nb%10===1&&nb%100!==11;d.appendChild(mk('span','',T(one?'Stigla je '+nb+' nova rezervacija termina.':few?'Stigle su '+nb+' nove rezervacije termina.':'Stiglo je '+nb+' novih rezervacija termina.',nb===1?'1 new booking has arrived.':nb+' new bookings have arrived.')));
  const g=mk('button','sm',T('Otvori Rezervacije','Open Bookings'));g.onclick=()=>showTab('book');d.appendChild(g);bb.appendChild(d)}
 const groups={todo:ok.filter(m=>mTodo(m)||OPENM.has(m.id)),orders:ok.filter(m=>m.order),plain:ok.filter(m=>!m.order),all:ok,spam:spam};
 {const no=ok.filter(m=>m.order&&mTodo(m)).length;txt($('navOrd'),no?String(no):'')}
 if(MSGF==='spam'&&!spam.length)MSGF=''; // 0.38.0: at first nothing is chosen: all the messages
 const ch=$('msgChips');ch.textContent='';
 [['todo',T('Za obradu','To do')],['orders',T('Porudžbine','Orders')],['plain',T('Poruke','Messages')],['spam',T('Neželjeno','Unwanted')]].forEach(([k,l])=>{
  if(k==='spam'&&!spam.length)return;if(k==='orders'&&!groups.orders.length)return;
  const b=mk('button',MSGF===k?'on':'');b.type='button';b.setAttribute('role','tab');b.setAttribute('aria-selected',String(MSGF===k));b.append(document.createTextNode(l),mk('b','',String(groups[k].length)));b.onclick=()=>{OPENM.clear();MSGF=MSGF===k?'':k;loadMsgs()};ch.appendChild(b)}); // the chosen one again: back to all // an opened message stays in its list until another filter is chosen
 $('spamSw').hidden=true;
 txt($('msgHint'),ok.length?(ok.length+T(' poruka',' messages')+(books.length?T(' (rezervacije su u kartici Rezervacije)',' (bookings are in the Bookings tab)'):'')):T('Još nema poruka.','No messages yet.'));
 const list=(MSGF==='todo'||MSGF==='orders')?sortDue(groups[MSGF]):(groups[MSGF]||ok),box=$('msgs');box.textContent='';
 if(!list.length)box.appendChild(mk('div','muted',MSGF==='todo'?T('Sve je obrađeno.','Nothing to do.'):T('Nema poruka ovde.','No messages here.')));
 list.slice(0,200).forEach(m=>{const d=mk('div','mrow'+(m.read?'':' unread'));
  const h=mk('button','mh');h.type='button';h.setAttribute('aria-expanded',String(OPENM.has(m.id)));
  const who=mk('div','');who.append(mk('span','who',mField(m,WHO)||T('Bez imena','No name')),mk('span','kind',formName(m.form)));
  {const du=dueOf(m),st=m.order&&(m.order.status||'primljeno');if(du){const open=OPEN_ST.includes(st);who.appendChild(mk('span','due'+(open&&du.late?' late':''),T('rok: ','due: ')+du.label+(open&&du.late?T(' (kasni)',' (late)'):'')))}}
  h.append(who,mk('span','when',mWhen(m.time)));
  const pv=mField(m,LONGF)||Object.keys(m.fields).filter(k=>!WHO.includes(k)).map(k=>m.fields[k].join(', ')).filter(Boolean).join(' · ');h.appendChild(mk('span','pv',pv));
  if(m.order&&BIZ){const st=m.order.status||'primljeno',sd=(BIZ.states||[]).find(x=>x.key===st);h.appendChild(mk('span','chip st-'+st,sd?(LANG==='en'?sd.en:sd.sr):st))}
  d.appendChild(h);
  const body=mk('div','mb');body.hidden=!OPENM.has(m.id);
  h.onclick=()=>{const o=body.hidden;body.hidden=!o;h.setAttribute('aria-expanded',String(o));if(o){OPENM.add(m.id);if(!m.read){m.read=true;d.classList.remove('unread');post('/api/messages',{action:'read',id:m.id}).then(()=>{loadMsgs();if(typeof refresh==='function')refresh()}).catch(()=>{})}}else OPENM.delete(m.id)};
  const dl=document.createElement('dl');const keys=Object.keys(m.fields).filter(k=>m.fields[k].join('').trim());
  keys.sort((a,b)=>{const ia=WHO.indexOf(a),ib=WHO.indexOf(b);return(ia<0?99:ia)-(ib<0?99:ib)||a.localeCompare(b)}).forEach(k=>dl.append(mk('dt','',fieldName(k)),mk('dd','',m.fields[k].join(', '))));
  body.appendChild(dl);
  if(m.e2e){const z=mk('div','muted',T('🔒 Šifrovano u pregledaču posetioca: ni kapija nije videla ovu poruku.','🔒 Encrypted in the visitor’s browser: not even the gateway saw this message.'));z.style.cssText='font-size:13px;margin:4px 0 8px';body.appendChild(z)}
  replyBox(m,body);
  if(m.order&&BIZ){const o=m.order,row=mk('div','autorow ord');const sel=document.createElement('select');sel.setAttribute('aria-label',T('Status porudžbine','Order status'));
   BIZ.states.forEach(s=>{const op=document.createElement('option');op.value=s.key;op.textContent=LANG==='en'?s.en:s.sr;if(s.key===(o.status||'primljeno'))op.selected=true;sel.appendChild(op)});
   const nt=document.createElement('input');nt.type='text';nt.maxLength=200;nt.placeholder=T('Napomena za kupca (nije obavezno)','Note for the customer (optional)');nt.value=o.note||'';nt.style.flex='1';
   const sv=mk('button','sm',T('Sačuvaj status','Save status'));const om=mk('span','muted');
   sv.onclick=async()=>{sv.disabled=true;try{await post('/api/messages',{action:'status',id:m.id,status:sel.value,note:nt.value});om.className='muted';txt(om,T('Sačuvano. Kupac to vidi sa svojim kodom.','Saved. The customer sees it with their code.'));setTimeout(loadMsgs,900)}catch(e){om.className='msg err';txt(om,e.message)}sv.disabled=false};
   row.append(mk('span','muted',T('Porudžbina:','Order:')),sel,nt,sv);body.append(row,om)}
  const meta=mk('div','meta');meta.appendChild(mk('span','',new Date(m.time*1000).toLocaleString(LANG==='en'?'en-GB':'sr-Latn-RS')+T(' · forma „',' · form “')+m.form+T('“','”')+(m.page?(' · '+m.page):'')));
  // 0.22.0: the actions are real buttons, easy to see (deleting asks first)
  const x=mk('button','danger sm',T('Obriši','Delete'));x.onclick=async()=>{if(!await mAsk(T('Obrisati ovu poruku iz Mobe? Ne može se vratiti.','Delete this message from Moba? It cannot be undone.'),T('Obriši','Delete')))return;await post('/api/messages',{action:'delete',id:m.id});OPENM.delete(m.id);loadMsgs()};
  const sp=mk('button','ghost sm',m.spam?T('Nije neželjeno','Not unwanted'):T('Označi kao neželjeno','Mark as unwanted'));sp.onclick=async()=>{await post('/api/messages',{action:m.spam?'not_spam':'spam',id:m.id});loadMsgs()};
  const bw=mk('span','row mact');bw.style.gap='8px';bw.append(sp,x);meta.appendChild(bw);body.appendChild(meta);
  d.appendChild(body);box.appendChild(d)});
 }catch(e){}
}
$('spamSw').onclick=()=>{showSpam=!showSpam;loadMsgs()};
// ---- form editor ----
const FE_TYPES=[['text','Kratak tekst','Short text'],['email','Mejl','Email'],['tel','Telefon','Phone'],['number','Broj','Number'],['date','Datum','Date'],['time','Vreme','Time'],['textarea','Duži tekst','Long text'],['select','Padajući izbor','Drop-down choice'],['radio','Jedan od ponuđenih','One of the choices'],['checkbox','Kvačica (da/ne)','Checkbox (yes/no)']];
const FE_TPL={
 kontakt:{name:'kontakt',title:'Kontakt',intro:'Pošaljite nam poruku, odgovaramo u toku dana.',button:'Pošalji',fields:[{label:'Ime',type:'text',required:true},{label:'Mejl',type:'email',required:true},{label:'Telefon',type:'tel'},{label:'Poruka',type:'textarea',required:true}]},
 porudzbina:{name:'porudzbina',title:'Porudžbina',intro:'Posle slanja dobijate kod kojim proveravate status porudžbine.',button:'Poruči',track:true,fields:[{label:'Ime i prezime',type:'text',required:true},{label:'Telefon',type:'tel',required:true},{label:'Mejl',type:'email'},{label:'Šta poručujete',type:'textarea',required:true},{label:'Preuzimanje',type:'radio',options:['Lično preuzimanje','Dostava'],required:true},{label:'Datum',type:'date'},{label:'Adresa za dostavu',type:'text'}]},
 prijava:{name:'prijava',title:'Prijava',intro:'',button:'Prijavi se',fields:[{label:'Ime i prezime',type:'text',required:true},{label:'Mejl',type:'email',required:true},{label:'Broj osoba',type:'number'},{label:'Slažem se sa pravilima',type:'checkbox',required:true}]},
 upit:{name:'upit',title:'Upit za ponudu',intro:'Opišite šta vam treba i javićemo se sa ponudom.',button:'Pošalji upit',fields:[{label:'Ime',type:'text',required:true},{label:'Firma',type:'text'},{label:'Mejl',type:'email',required:true},{label:'Telefon',type:'tel'},{label:'Usluga',type:'select',options:['Uređenje dvorišta','Održavanje','Drugo']},{label:'Opis',type:'textarea',required:true}]},
 prazna:{name:'forma',title:'',intro:'',button:'Pošalji',fields:[{label:'Ime',type:'text',required:true}]}};
let FE=null,FEsaved=[],feTimer=null;
async function drawFE(){const box=$('feBox');await gbMade();try{FEsaved=(await (await fetch('/api/forms')).json()).forms||[]}catch(e){}box.textContent='';
 box.appendChild(mk('h2','',T('Uređivač formi','Form editor')));
 box.appendChild(mk('div','muted',T('Složi formu od polja, vidi kako izgleda i dobij gotov HTML ili celu stranicu. Poruke sa nje stižu ovde, u „Poruke sa sajta“.','Put a form together from fields, see how it looks and get ready HTML or a whole page. Its messages arrive here, in “Messages from your site”.'))).style.fontSize='14px';
 const top=mk('div','autorow');top.style.marginTop='10px';
 FEsaved.forEach(f=>{const b=mk('button','ghost sm'+(FE&&FE.name===f.name?' on':''),f.title?f.title+' ('+f.name+')':f.name);if(GBMADE&&GBMADE.has('forma:'+f.name))b.appendChild(mk('small','gbmade',T('iz graditelja','from the builder')));b.onclick=()=>{FE=JSON.parse(JSON.stringify(f));FE._saved=true;drawFE()};top.appendChild(b)});
 const sel=document.createElement('select');sel.setAttribute('aria-label',T('Nova forma','New form'));[['',T('+ Nova forma…','+ New form…')],['kontakt',T('Kontakt','Contact')],['porudzbina',T('Porudžbina (sa kodom)','Order (with a code)')],['prijava',T('Prijava na događaj','Event sign-up')],['upit',T('Upit za ponudu','Request a quote')],['prazna',T('Prazna','Empty')]].forEach(([v,l])=>{const o=document.createElement('option');o.value=v;o.textContent=l;sel.appendChild(o)});
 sel.onchange=()=>{if(!sel.value)return;const t=JSON.parse(JSON.stringify(FE_TPL[sel.value]));let nm=t.name,i=2;while(FEsaved.some(f=>f.name===nm))nm=t.name+'-'+(i++);t.name=nm;FE=t;drawFE()};
 top.appendChild(sel);box.appendChild(top);
 if(!FE)return;
 const ed=mk('div','fe');box.appendChild(ed);
 const inp=(ph,val,set,w)=>{const i=document.createElement('input');i.type='text';i.placeholder=ph;i.value=val||'';i.oninput=()=>{set(i.value);fePreview()};if(w)i.style.width=w;return i};
 const lab=(t,el)=>{const l=mk('label','fe-l',t);l.appendChild(el);return l};
 const g=mk('div','fe-g');
 g.append(lab(T('Ime forme (u adresi _forms/…)','Form name (in the address _forms/…)'),inp('kontakt',FE.name,v=>FE.name=v)),lab(T('Naslov','Title'),inp(T('npr. Kontakt','e.g. Contact'),FE.title,v=>FE.title=v)),
  lab(T('Tekst dugmeta','Button text'),inp(T('Pošalji','Send'),FE.button,v=>FE.button=v)),lab(T('Stranica posle slanja (nije obavezno)','Page after sending (optional)'),inp('/hvala.html',FE.next,v=>FE.next=v)));
 const it=document.createElement('textarea');it.rows=2;it.value=FE.intro||'';it.placeholder=T('Uvodni tekst iznad forme (nije obavezno)','Intro text above the form (optional)');it.oninput=()=>{FE.intro=it.value;fePreview()};
 const il=lab(T('Uvod','Intro'),it);il.style.gridColumn='1/-1';g.appendChild(il);ed.appendChild(g);
 const trl=mk('label','row');trl.style.cssText='margin:8px 0;font-size:14px';const trc=document.createElement('input');trc.type='checkbox';trc.checked=!!FE.track;trc.onchange=()=>{FE.track=trc.checked;fePreview()};
 trl.append(trc,document.createTextNode(T(' Porudžbina sa kodom (kupac dobija kod i proverava status)',' Order with a code (the customer gets a code and checks the status)')));ed.appendChild(trl);
 ed.appendChild(mk('h3','',T('Polja','Fields')));
 const list=mk('div','fe-list');ed.appendChild(list);
 FE.fields.forEach((f,i)=>{const row=mk('div','fe-row');
  const l=inp(T('Naziv polja','Field label'),f.label,v=>f.label=v);l.setAttribute('aria-label',T('Naziv polja','Field label'));
  const ty=document.createElement('select');ty.setAttribute('aria-label',T('Vrsta polja','Field type'));FE_TYPES.forEach(([v,s,e])=>{const o=document.createElement('option');o.value=v;o.textContent=T(s,e);if(v===f.type)o.selected=true;ty.appendChild(o)});
  const op=inp(T('Izbori, odvojeni zarezom','Choices, separated by commas'),(f.options||[]).join(', '),v=>f.options=v.split(','));op.hidden=!(f.type==='select'||f.type==='radio');op.setAttribute('aria-label',T('Izbori','Choices'));
  ty.onchange=()=>{f.type=ty.value;op.hidden=!(f.type==='select'||f.type==='radio');fePreview()};
  const rq=mk('label','row fe-req');const rc=document.createElement('input');rc.type='checkbox';rc.checked=!!f.required;rc.onchange=()=>{f.required=rc.checked;fePreview()};rq.append(rc,document.createTextNode(T(' obavezno',' required')));
  const mv=(d)=>{const j=i+d;if(j<0||j>=FE.fields.length)return;const x=FE.fields[i];FE.fields[i]=FE.fields[j];FE.fields[j]=x;drawFE()};
  const up=mk('button','ghost sm','↑');up.title=T('Pomeri gore','Move up');up.setAttribute('aria-label',up.title);up.disabled=i===0;up.onclick=()=>mv(-1);
  const dn=mk('button','ghost sm','↓');dn.title=T('Pomeri dole','Move down');dn.setAttribute('aria-label',dn.title);dn.disabled=i===FE.fields.length-1;dn.onclick=()=>mv(1);
  const rm=mk('button','ghost sm','✕');rm.title=T('Ukloni polje','Remove the field');rm.setAttribute('aria-label',rm.title);rm.onclick=()=>{FE.fields.splice(i,1);drawFE()};
  row.append(l,ty,rq,up,dn,rm,op);list.appendChild(row)});
 const add=mk('button','ghost sm',T('+ Dodaj polje','+ Add a field'));add.onclick=()=>{FE.fields.push({label:'',type:'text'});drawFE();const ls=$('feBox').querySelectorAll('.fe-row input[type=text]');const last=[...ls].filter(x=>!x.hidden).pop();if(last)last.focus()};ed.appendChild(add);
 const pv=mk('div','fe-pv');pv.appendChild(mk('h3','',T('Pregled','Preview')));const fr=document.createElement('iframe');fr.id='fePrev';fr.setAttribute('sandbox','');fr.title=T('Pregled forme','Form preview');pv.appendChild(fr);
 const er=mk('div','msg err');er.id='feErr';pv.appendChild(er);ed.appendChild(pv);
 const ta=document.createElement('textarea');ta.id='feCode';ta.readOnly=true;ta.rows=8;ta.style.cssText='width:100%;font:12px ui-monospace,Menlo,monospace;margin-top:8px';
 const cd=document.createElement('details');cd.appendChild(mk('summary','muted',T('HTML forme (za tvoju stranicu)','The form HTML (for your own page)')));cd.appendChild(ta);ed.appendChild(cd);
 const act=mk('div','autorow');act.style.marginTop='12px';const msg=mk('div','msg');
 const sv=mk('button','',T('Sačuvaj formu','Save the form'));sv.onclick=async()=>{sv.disabled=true;try{const r=await post('/api/forms',{save:FE});FE=r.form;FE._saved=true;await drawFE();const m=$('feBox').querySelector('.fe-msg');m.className='msg fe-msg';txt(m,T('Forma je sačuvana.','The form is saved.')+(FE.track?T(' Porudžbine sa nje dobijaju kod.',' Orders from it get a code.'):''));drawBiz()}catch(e){msg.className='msg err fe-msg';txt(msg,e.message);sv.disabled=false}};
 const cp=mk('button','ghost',T('Kopiraj HTML','Copy the HTML'));cp.onclick=async()=>{try{await navigator.clipboard.writeText($('feCode').value);txt(cp,T('Kopirano','Copied'))}catch(e){cd.open=true;$('feCode').select()}};
 const pf=document.createElement('input');pf.type='text';pf.value=FE.name;pf.style.width='130px';pf.setAttribute('aria-label',T('Ime stranice','Page name'));
 const mp=mk('button','ghost',T('Napravi stranicu','Make the page'));mp.onclick=async()=>{try{const r=await post('/api/forms',{page:FE,file:pf.value});msg.className='msg fe-msg';txt(msg,T('Napravljena je stranica '+r.page+'. Dodaj link do nje u meni sajta i objavi sajt.','The page '+r.page+' is made. Add a link to it in the site menu and publish the site.'))}catch(e){msg.className='msg err fe-msg';txt(msg,e.message)}};
 act.append(sv,cp,mp,pf,mk('span','muted','.html'));
 {const cl=mk('button','ghost',T('Zatvori uređivač','Close the editor'));cl.onclick=async()=>{const c=JSON.parse(JSON.stringify(FE));delete c._saved;const sv=FEsaved.find(f=>f.name===FE.name);if(!(sv&&JSON.stringify(sv)===JSON.stringify(c))&&!await mAsk(T('Zatvoriti uređivač? Nesačuvane izmene ove forme se gube.','Close the editor? Unsaved changes to this form are lost.'),T('Zatvori','Close')))return;FE=null;clearTimeout(feTimer);drawFE()};act.appendChild(cl)}
 if(FE._saved){const dl=mk('button','ghost',T('Obriši formu','Delete the form'));dl.onclick=async()=>{if(!await mAsk(T('Obrisati formu „'+FE.name+'“ iz uređivača? Stranice na sajtu i poruke ostaju.','Delete the form “'+FE.name+'” from the editor? Pages on the site and messages stay.'),T('Obriši','Delete')))return;await post('/api/forms',{delete:FE.name});FE=null;drawFE()};act.appendChild(dl)}
 msg.classList.add('fe-msg');ed.append(act,msg);
 fePreview(true);
}
function fePreview(now){clearTimeout(feTimer);feTimer=setTimeout(async()=>{if(!FE)return;let r;try{r=await post('/api/forms',{render:FE})}catch(e){return}
 const er=$('feErr');if(!er)return;if(r.error){txt(er,r.error);return}txt(er,'');$('fePrev').srcdoc=r.page;$('feCode').value=r.html},now?0:300)}
async function drawBiz(note){const box=$('bizBox');let r;try{r=await (await fetch('/api/biz')).json()}catch(e){return}BIZ=r;const b=r.biz||{};box.textContent='';
 box.appendChild(mk('h2','',T('Pravila za poruke i porudžbine','Rules for messages and orders')));
 box.appendChild(mk('div','muted',T('Porudžbine sa kodom: kupac posle slanja forme dobija kod i njime proverava status, a ti status menjaš ovde, kod svake porudžbine. Neželjene poruke idu u fasciklu „Neželjeno“; ništa se ne briše samo.','Orders with a code: after sending the form the customer gets a code and checks the status with it, and you change the status here, next to each order. Unwanted messages go to the “Unwanted” folder; nothing is deleted by itself.'))).style.fontSize='14px';
 const lab=(t,el)=>{const l=mk('label','',t);l.style.cssText='display:block;margin-top:12px;font-size:14px';l.appendChild(el);el.style.cssText+=';display:block;width:100%;margin-top:4px';return l};
 const tr=document.createElement('input');tr.type='text';tr.value=(b.track||[]).join(', ');tr.placeholder=T('npr. porudzbina','e.g. order');
 const om=document.createElement('input');om.type='checkbox';om.checked=!!b.order_mail;const oml=mk('label','row');oml.style.cssText='margin-top:8px;font-size:14px';oml.append(om,document.createTextNode(T(' Pošalji kupcu kod mejlom, i mejl pri svakoj promeni statusa (ako je ostavio mejl; ide preko tvog mejl naloga iz kartice Ovaj računar)',' Email the customer the code, and an email on every status change (if they left an email; sent through your mail account from This computer)')));
 const wd=document.createElement('textarea');wd.rows=2;wd.value=(b.words||[]).join(', ');wd.placeholder=T('npr. kazino, kredit bez provere','e.g. casino, loan without checks');
 const ml=document.createElement('input');ml.type='number';ml.min=0;ml.max=50;ml.value=b.max_links||'';ml.placeholder=T('npr. 2 (prazno = bez pravila)','e.g. 2 (empty = no rule)');
 const pd=document.createElement('input');pd.type='number';pd.min=0;pd.max=1000;pd.value=b.per_day||'';pd.placeholder=T('npr. 5 (prazno = bez ograničenja)','e.g. 5 (empty = no limit)');
 box.append(lab(T('Forme sa praćenjem porudžbine (imena formi, odvojena zarezom)','Forms with order tracking (form names, separated by commas)'),tr),oml,
  lab(T('Reči i izrazi zbog kojih poruka ide u „Neželjeno“ (odvojeni zarezom)','Words and phrases that send a message to “Unwanted” (separated by commas)'),wd),
  lab(T('Poruka sa više linkova od ovoga ide u „Neželjeno“','A message with more links than this goes to “Unwanted”'),ml),
  lab(T('Najviše poruka dnevno sa iste adrese (kapija odbija ostale)','At most this many messages a day from one address (the gateway refuses the rest)'),pd));
 const sv=mk('button','',T('Sačuvaj pravila','Save the rules'));sv.style.marginTop='12px';const msg=mk('div','msg');
 sv.onclick=async()=>{sv.disabled=true;msg.className='msg';txt(msg,T('Čuvam…','Saving…'));
  try{const x=await post('/api/biz',{track:tr.value.split(','),order_mail:om.checked,words:wd.value.split(','),max_links:parseInt(ml.value,10)||0,per_day:parseInt(pd.value,10)||0});BIZ=x;await drawBiz(T('Sačuvano.','Saved.'));loadMsgs()}catch(e){msg.className='msg err';txt(msg,e.message)}sv.disabled=false};
 box.append(sv,msg);if(note)txt(msg,note);
 const hd=document.createElement('details');hd.style.marginTop='12px';hd.appendChild(mk('summary','muted',T('Kako da napravim formu za porudžbine sa kodom?','How do I make an order form with a code?')));
 const code='<form action="_forms/porudzbina" method="post">\n  <input name="ime" required>\n  <input name="email" type="email">\n  <input name="telefon">\n  <textarea name="porudzbina" required></textarea>\n  <input name="_gotcha" style="display:none" tabindex="-1" autocomplete="off">\n  <button>Poruči</button>\n</form>\n\n<a href="_status">Proveri porudžbinu</a>';
 const pre=mk('pre','log',code);pre.style.cssText='background:#faf7f2;padding:10px;border-radius:8px';
 hd.append(mk('p','',T('1. Ubaci formu na stranicu (ime forme je posle _forms/, ovde „porudzbina“). 2. Gore upiši to ime u „Forme sa praćenjem“ i sačuvaj. 3. Objavi sajt. Posle slanja kupac vidi svoj kod i link za proveru; stranicu za proveru statusa daje kapija na adresi ','1. Put the form on a page (the form name comes after _forms/, here “porudzbina”). 2. Enter that name under “Forms with order tracking” above and save. 3. Publish the site. After sending, the customer sees their code and a link to check it; the gateway gives the status page at ')+r.status_url+T('. Ako forma ima _next (svoja stranica „hvala“), kod joj stiže kao ?moba-kod=… u adresi.','. If the form has _next (your own “thank you” page), the code reaches it as ?moba-kod=… in the address.')),pre);
 hd.querySelectorAll('p').forEach(p=>p.style.fontSize='14px');box.appendChild(hd);
}

$('lanIp').onchange=()=>$('lanOn').onchange();
$('lanOn').onchange=async()=>{const i=$('lanInfo');i.className='muted';txt(i,'Prebacujem…');
 try{const r=await post('/api/lan',{on:$('lanOn').checked,ip:$('lanIp').value});txt(i,$('lanOn').checked?('Na telefonu otvori '+r.url+'/s/ime-sajta/ — ako Windows pita za dozvolu, izaberi „Private networks“.'):'Kapija je sada vidljiva samo na ovom računaru.')}catch(e){$('lanOn').checked=!$('lanOn').checked;i.className='msg err';txt(i,e.message)}refresh()};
$('gwReset').onclick=async()=>{const m=$('gwMsg');try{await post('/api/gateway',{gateway:''});m.className='msg';txt(m,'Vraćam podrazumevanu kapiju…');gwTouched=false}catch(e){m.className='msg err';txt(m,e.message)}refresh()};
$('gwSave').onclick=async()=>{const m=$('gwMsg');try{await post('/api/gateway',{gateway:$('gwIn').value});m.className='msg';txt(m,'Povezujem se na novu kapiju…');gwTouched=false}catch(e){m.className='msg err';txt(m,e.message)}refresh()};
function mailBody(test){return{enabled:$('mOn').checked,host:$('mHost').value,port:parseInt($('mPort').value,10)||0,user:$('mUser').value,pass:$('mPass').value,to:$('mTo').value,test}}
async function mailSend(test){const m=$('mMsg');m.className='msg muted';txt(m,test?'Šaljem probni mejl…':'Čuvam…');
 try{await post('/api/mail',mailBody(test));m.className='msg';txt(m,test?'Probni mejl je poslat. Proveri sanduče.':'Sačuvano.');$('mPass').value='';mailTouched=false}catch(e){m.className='msg err';txt(m,e.message)}refresh()}
// 0.30.0: the e-mail wizard
$('mWizGo').onclick=async()=>{const b=$('mWizGo'),o=$('mWizOut');b.disabled=true;o.className='msg';txt(o,T('Tražim podešavanja…','Looking up the settings…'));
 try{const g=await post('/api/mail/guess',{email:$('mWiz').value});o.textContent='';
  if(g.blocked){o.className='msg err';txt(o,g.provider+': '+g.help);if(!$('mTo').value)$('mTo').value=$('mWiz').value.trim();mailTouched=true;return}
  if(!g.found){o.className='msg err';txt(o,g.help||'');return}
  $('mHost').value=g.host;$('mPort').value=g.port;$('mUser').value=g.user;if(!$('mTo').value)$('mTo').value=g.user;$('mOn').checked=true;mailTouched=true;
  const h=document.createElement('div');h.textContent=(g.probed?'':T('Prepoznat: ','Recognised: ')+g.provider+'. ')+T('Server i port su popunjeni. ','The server and port are filled in. ')+(g.help||'');o.appendChild(h);
  if(g.link){const a=document.createElement('a');a.href=g.link;a.target='_blank';a.rel='noopener';a.textContent=T('Otvori stranicu za lozinku aplikacije','Open the app password page');o.appendChild(a)}
  const n=document.createElement('div');n.style.marginTop='6px';n.textContent=T('Sledeće: upiši lozinku ispod i klikni „Pošalji probni mejl“.','Next: type the password below and click “Send a test mail”.');o.appendChild(n);
  $('mPass').placeholder=g.app_pass?T('Lozinka aplikacije','App password'):T('Lozinka mejl naloga','Mailbox password');$('mPass').focus()}
 catch(e){o.className='msg err';txt(o,e.message)}finally{b.disabled=false}};
$('mWiz').addEventListener('keydown',e=>{if(e.key==='Enter'){e.preventDefault();$('mWizGo').click()}});
$('mSave').onclick=()=>mailSend(false);$('mTest').onclick=()=>mailSend(true);
let curColl=null,collMeta={},editId='';
const modeTxt={public:'Javno: uređuješ ti, a svi vide na adresi _data/',private:'Privatno: posetioci dodaju preko _data/',moderated:'Uz odobrenje: posetioci dodaju preko _data/'};
async function loadColls(){
 await gbMade();let r;try{r=await (await fetch('/api/data')).json()}catch(e){return}
 const box=$('colls');box.textContent='';collMeta={};let tot=0;
 r.collections.forEach(c=>{collMeta[c.name]=c;tot+=c.new+c.pending;const b=document.createElement('button');b.className='tab'+(c.name===curColl?' on':'');
  b.textContent=c.name+' ('+c.count+')';if(GBMADE&&GBMADE.has('kolekcija:'+c.name)){const g=mk('small','gbmade',T('iz graditelja','from the builder'));b.appendChild(g)}if(c.new||c.pending){const s=document.createElement('span');s.className='badge';s.textContent=String(c.new||c.pending);b.appendChild(s)}
  b.setAttribute('aria-expanded',String(c.name===curColl&&!$('collView').hidden));b.title=c.name===curColl?T('Klikni ponovo da zatvoriš','Click again to close'):'';
  b.onclick=()=>{if(c.name===curColl&&!$('collView').hidden){closeColl();return}openColl(c.name)};box.appendChild(b)});
 const add=document.createElement('button');add.className='tab';add.textContent='+ Nova kolekcija';add.onclick=()=>{$('newMenu').hidden=false;$('tplList').hidden=true;$('newColl').hidden=true;$('impBox').hidden=true};box.appendChild(add);
 txt($('dataBadge'),tot?String(tot):'');txt($('navData'),tot?String(tot):'');
 if(curColl&&!collMeta[curColl]){curColl=null;$('collView').hidden=true}
}
function showNewColl(c){$('newColl').hidden=false;$('cName').value=c?c.name:'';$('cName').disabled=!!c;$('cMode').value=c?c.mode:'public';$('cFields').value=c?(c.fields||[]).join(', '):'';txt($('cMsg'),'')}
$('cCancel').onclick=()=>{$('newColl').hidden=true};
$('cSave').onclick=async()=>{const m=$('cMsg');const nm0=$('cName').value.trim().toLowerCase();
 if(!$('cName').disabled&&lastScan&&lastScan.scanned&&!lastScan.collections.some(c=>c.name===nm0)&&!await mAsk('Kolekcija „'+nm0+'“ se ne koristi nigde na sajtu, pa je posetioci neće videti. Napraviti je svejedno?','Napravi svejedno'))return;
 try{await post('/api/data',{action:'save',name:$('cName').value,mode:$('cMode').value,fields:$('cFields').value.split(',')});
 $('newColl').hidden=true;const nm=$('cName').value.trim().toLowerCase();await loadColls();openColl(nm)}catch(e){m.className='msg err';txt(m,e.message)}};
function fieldsOf(c,recs){const f=(c.fields||[]).slice();recs.forEach(r=>Object.keys(r.data).forEach(k=>{if(!f.includes(k))f.push(k)}));return f}
// 0.15.0: a click on the open collection closes it (back to the list of collections)
function closeColl(){curColl='';editId='';$('collView').hidden=true;loadColls()}
async function openColl(name){curColl=name;editId='';const c=collMeta[name];if(!c)return;$('collView').hidden=false;$('newColl').hidden=true;
 txt($('cvInfo'),modeTxt[c.mode]+name+(c.mode==='private'?' (nikad se ne objavljuje)':''));$('cvCsv').href='/api/data/'+encodeURIComponent(name)+'.csv';
 const r=await (await fetch('/api/data/'+encodeURIComponent(name))).json();const recs=r.records||[];const fields=fieldsOf(c,recs);
 const ed=$('edFields');ed.textContent='';
 {fields.forEach(f=>{const i=document.createElement(/opis|poruk|tekst|napomen/i.test(f)?'textarea':'input');i.placeholder=f;i.dataset.f=f;if(i.tagName==='TEXTAREA')i.rows=/^tekst/.test(f)?10:2;
  // 0.22.0: a price is a number (the currency is chosen in "HTML for the site"); a picture is a file in the site folder, picked or added here
  if(isPrice(f))i.placeholder=f+T(' (samo broj, npr. 1200)',' (a number only, e.g. 1200)');
  if(isImg(f)){i.placeholder=f+T(' (slika iz foldera sajta)',' (a picture in the site folder)');const w=mk('div','imgf');const b=mk('button','ghost',T('Izaberi sliku…','Choose a picture…'));b.type='button';b.onclick=async()=>{if(await gbOwns(curColl))gbPick(false,i.value?[i.value]:[],l=>{i.value=l[0]||''});else photoPicker(i)};w.append(i,b);ed.appendChild(w)}else ed.appendChild(i)})}
 $('editor').hidden=fields.length===0;txt($('edSave'),'Dodaj stavku');$('edCancel').hidden=true;txt($('edMsg'),'');
 const t=$('recs');t.textContent='';const hr=document.createElement('tr');fields.concat(['']).forEach(f=>{const th=document.createElement('th');th.textContent=f;hr.appendChild(th)});t.appendChild(hr);
 if(!recs.length){const tr=document.createElement('tr');const td=document.createElement('td');td.colSpan=fields.length+1;td.className='muted';td.textContent='Još nema stavki.';tr.appendChild(td);t.appendChild(tr)}
 recs.forEach(rec=>{const tr=document.createElement('tr');if(rec.pending)tr.className='pend';else if(rec.new)tr.className='new';
  fields.forEach(f=>{const td=document.createElement('td');td.textContent=rec.data[f]||'';tr.appendChild(td)});
  const a=document.createElement('td');a.className='act';
  const btn=(label,fn)=>{const b=document.createElement('button');b.className='x';b.textContent=label;b.onclick=fn;a.appendChild(b)};
  if(rec.pending)btn('Odobri',async()=>{await post('/api/data/'+encodeURIComponent(name),{action:'approve',id:rec.id});refreshColl()});
  btn('Izmeni',()=>{editId=rec.id;ed.querySelectorAll('[data-f]').forEach(i=>i.value=rec.data[i.dataset.f]||'');txt($('edSave'),'Sačuvaj izmenu');$('edCancel').hidden=false;$('editor').scrollIntoView({behavior:'smooth',block:'center'})});
  btn('Obriši',async()=>{if(!await mAsk('Obrisati ovu stavku?','Obriši'))return;await post('/api/data/'+encodeURIComponent(name),{action:'delete',id:rec.id});refreshColl()});
  tr.appendChild(a);t.appendChild(tr)});
 if(c.new)post('/api/data/'+encodeURIComponent(name),{action:'seen_all'}).then(loadColls);
 loadColls();
}
// 0.36.0: a collection the builder's site shows: its pictures are the builder's
async function gbOwns(coll){try{const j=await (await fetch('/api/graditelj')).json();return !!(j.site&&(j.site.sections||[]).some(x=>(x.f||{}).kolekcija===coll))}catch(e){return false}}
async function refreshColl(){await loadColls();if(curColl)openColl(curColl)}
$('edCancel').onclick=()=>openColl(curColl);
$('edSave').onclick=async()=>{const m=$('edMsg');const data={};$('edFields').querySelectorAll('[data-f]').forEach(i=>{if(i.value.trim()!=='')data[i.dataset.f]=i.value});
 try{await post('/api/data/'+encodeURIComponent(curColl),{action:'save',id:editId,data});m.className='msg';txt(m,editId?'Izmena sačuvana, objavljujem…':'Stavka dodata, objavljujem…');const keep=m.textContent;await refreshColl();m.className='msg';txt(m,keep)}catch(e){m.className='msg err';txt(m,e.message)}};
$('cvEdit').onclick=()=>showNewColl(collMeta[curColl]);
$('cvDel').onclick=async()=>{if(!await mAsk('Obrisati kolekciju „'+curColl+'“ sa svim stavkama?','Obriši kolekciju'))return;await post('/api/data',{action:'delete',name:curColl});curColl=null;$('collView').hidden=true;loadColls()};
loadColls();setInterval(loadColls,5000);

// ---------- site scan / proposals ----------
let lastScan=null;
const modeName={public:'javno',private:'privatno',moderated:'uz odobrenje'};
function mk(tag,cls,text){const e=document.createElement(tag);if(cls)e.className=cls;if(text!=null)e.textContent=text;return e}
function smallBtn(label,fn,ghost){const b=mk('button',ghost?'ghost':'',label);b.style.padding='6px 12px';b.style.fontSize='14px';b.onclick=fn;return b}
async function loadScan(){
 let s;try{s=await (await fetch('/api/scan')).json()}catch(e){return}
 lastScan=s;const cols=Object.values(collMeta);
 const fbox=$('scanForms'),cbox=$('scanColls'),wbox=$('scanWarn');fbox.textContent='';cbox.textContent='';wbox.textContent='';
 if(!s.scanned){txt($('scanHint'),'Prvo izaberi folder sajta na početnoj strani.');return}
 txt($('scanHint'),'Moba je pročitala tvoj sajt, a fajlovi su ostali netaknuti.');
 if(s.forms.length){fbox.appendChild(mk('div','sec','Forme na sajtu'))}
 s.forms.forEach(f=>{const d=mk('div','prop');
  const head=mk('div','');head.appendChild(mk('b','',f.page+(f.id?(' · #'+f.id):(' · forma '+f.index))));
  head.appendChild(mk('span','muted',' — polja: '+(f.fields.length?f.fields.join(', '):'nema polja sa imenom')));d.appendChild(head);
  const st=mk('div','row');st.style.marginTop='8px';st.style.flexWrap='wrap';
  const t=f.native||f.target;
  if(t){const kind=t.startsWith('_data/')?('kolekciju „'+t.slice(6)+'“'):('poruke „'+t.slice(7)+'“ (tab Poruke)');
   st.appendChild(mk('span','ok','✓ Povezana: šalje u '+kind));
   if(!f.native)st.appendChild(smallBtn('Prekini vezu',async()=>{await post('/api/formlink',{key:f.key,target:''});loadScan();loadColls()},true));
   else st.appendChild(mk('span','muted',' (adresa je već u HTML-u)'));
  }else if(f.fields.length){
   const nm=mk('input');nm.type='text';nm.value=f.suggest;nm.style.maxWidth='170px';nm.title='ime';st.appendChild(nm);
   st.appendChild(smallBtn('Poveži kao poruke',async()=>{try{await post('/api/formlink',{key:f.key,target:'_forms/'+nm.value.trim().toLowerCase()});loadScan()}catch(e){mTell(e.message)}}));
   st.appendChild(smallBtn('Poveži kao kolekciju',async()=>{try{await post('/api/formlink',{key:f.key,target:'_data/'+nm.value.trim().toLowerCase(),fields:f.fields});await loadColls();loadScan()}catch(e){mTell(e.message)}},true));
   d.appendChild(st);d.appendChild(mk('div','muted hint','Poruke: stižu u tab Poruke (kontakt, pitanja). Kolekcija: privatna tabela sa CSV izvozom (porudžbine, rezervacije). Tvoj HTML se ne menja, a Moba preusmeri formu tek u objavljenoj kopiji.'));fbox.appendChild(d);return
  }
  d.appendChild(st);fbox.appendChild(d)});
 const used=s.collections;
 if(used.length)cbox.appendChild(mk('div','sec','Podaci koje sajt koristi'));
 used.forEach(c=>{const ex=collMeta[c.name];const d=mk('div','prop');
  const head=mk('div','');head.appendChild(mk('b','',c.name));head.appendChild(mk('span','muted',' — '+modeName[c.mode]+(c.fields.length?(' · polja: '+c.fields.join(', ')):' · polja nisu pronađena u kodu')+' · '+c.pages.join(', ')));d.appendChild(head);
  const st=mk('div','row');st.style.marginTop='8px';st.style.flexWrap='wrap';
  if(!ex){st.appendChild(smallBtn('Napravi kolekciju',async()=>{try{await post('/api/data',{action:'save',name:c.name,mode:c.mode,fields:c.fields});await loadColls();loadScan();openColl(c.name)}catch(e){mTell(e.message)}}))}
  else{const miss=c.fields.filter(x=>!(ex.fields||[]).includes(x));
   if(miss.length)st.appendChild(smallBtn('Dodaj polja: '+miss.join(', '),async()=>{await post('/api/data',{action:'save',name:c.name,mode:ex.mode,fields:(ex.fields||[]).concat(miss)});await loadColls();loadScan()}));
   else st.appendChild(mk('span','ok','✓ Kolekcija postoji'));
   if(ex.mode!==c.mode)st.appendChild(mk('span','muted','  (sajt je koristi kao „'+modeName[c.mode]+'“, a podešena je kao „'+modeName[ex.mode]+'“)'))}
  d.appendChild(st);cbox.appendChild(d)});
 const unused=cols.filter(c=>!used.some(u=>u.name===c.name));
 if(unused.length){const w=mk('div','warn','Ne koriste se nigde na sajtu: '+unused.map(c=>c.name).join(', ')+'. Posetioci ih ne vide dok ih sajt ne prikaže ili ne dobije formu za njih (dugme „HTML za sajt“ daje gotov kod).');wbox.appendChild(w)}
 if(!s.forms.length&&!used.length)fbox.appendChild(mk('div','muted','Na sajtu nema formi ni koda koji koristi podatke. Kolekciju napravi iz šablona ili uvozom, pa uzmi gotov HTML.'));
}
$('scanBtn').onclick=()=>loadScan();

// ---------- templates + HTML snippet ----------
const TPL=(typeof LANG!=='undefined'&&LANG==='en')?[
 {name:'products',label:'Products',mode:'public',fields:['name','price','description','image','in_stock']},
 {name:'gallery',label:'Gallery',mode:'public',fields:['title','image','description']},
 {name:'events',label:'Events',mode:'public',fields:['name','date','place','description']},
 {name:'pricelist',label:'Price list',mode:'public',fields:['service','price','note']},
 {name:'reviews',label:'Reviews',mode:'moderated',fields:['name','text','rating']},
 {name:'orders',label:'Orders',mode:'private',fields:['name','phone','email','message']},
 {name:'bookings',label:'Bookings',mode:'private',fields:['name','phone','date','time','guests','note']}]:[
 {name:'proizvodi',label:'Proizvodi',mode:'public',fields:['naziv','cena','opis','slika','na_stanju']},
 {name:'galerija',label:'Galerija',mode:'public',fields:['naslov','slika','opis']},
 {name:'dogadjaji',label:'Događaji',mode:'public',fields:['naziv','datum','mesto','opis']},
 {name:'cenovnik',label:'Cenovnik',mode:'public',fields:['usluga','cena','napomena']},
 {name:'recenzije',label:'Recenzije',mode:'moderated',fields:['ime','tekst','ocena']},
 {name:'porudzbine',label:'Porudžbine',mode:'private',fields:['ime','telefon','email','poruka']},
 {name:'rezervacije',label:'Rezervacije',mode:'private',fields:['ime','telefon','datum','vreme','broj_osoba','napomena']}];
$('nmClose').onclick=()=>{$('newMenu').hidden=true};
$('nmMan').onclick=()=>{$('newMenu').hidden=true;showNewColl(null)};
$('nmTpl').onclick=()=>{const l=$('tplList');l.hidden=false;l.textContent='';
 TPL.forEach(t=>{const b=mk('button','tab',t.label);b.title=modeName[t.mode]+': '+t.fields.join(', ');b.onclick=async()=>{
  let name=t.name;if(collMeta[name]){name=await mText('Kolekcija „'+name+'“ već postoji. Ime nove kolekcije:',name+'2');if(!name)return}
  try{await post('/api/data',{action:'save',name:name,mode:t.mode,fields:t.fields});$('newMenu').hidden=true;await loadColls();openColl(name.toLowerCase());showSnippet(name.toLowerCase());loadScan()}catch(e){mTell(e.message)}};l.appendChild(b)});
 l.appendChild(mk('div','muted hint','Posle pravljenja dobijaš gotov HTML koji nalepiš na sajt.'))};
function isImg(f){return /slika|foto|image|img/i.test(f)}
function isPrice(f){return /cena|cijena|price|iznos|amount/i.test(f)}
function isDate(f){return /datum|date|rok\b/i.test(f)}
function isLink(f){return /^(link|url|veza|adresa_sajta|website)$/i.test(f)}
// 0.22.0: pictures for the data: the ones in the site folder, or a new one from the computer (it goes into slike/)
async function photoPicker(inp){let box=$('phPick');if(box)box.remove();box=mk('div','sub');box.id='phPick';
 const hd=mk('div','row');hd.style.justifyContent='space-between';hd.append(mk('b','',T('Slike u folderu sajta','Pictures in the site folder')));
 const cl=mk('button','x',T('Zatvori','Close'));cl.onclick=()=>box.remove();hd.appendChild(cl);box.appendChild(hd);
 const up=mk('label','row');up.style.margin='8px 0';const fi=mk('input');fi.type='file';fi.accept='image/jpeg,image/png,image/webp,image/gif,image/avif';
 up.append(mk('span','muted',T('Nova slika sa računara (ide u folder slike/ i objavljuje se):','A new picture from the computer (goes into the folder slike/ and is published):')),fi);box.appendChild(up);
 const msg=mk('div','msg');box.appendChild(msg);const g=mk('div','phgrid');box.appendChild(g);
 inp.closest('#editor').appendChild(box);box.scrollIntoView({behavior:'smooth',block:'nearest'});
 const pick=p=>{inp.value=p;inp.dispatchEvent(new Event('input'));box.remove()};
 fi.onchange=()=>{const file=fi.files[0];if(!file)return;if(file.size>10*1024*1024){msg.className='msg err';txt(msg,T('Slika je veća od 10 MB.','The picture is larger than 10 MB.'));return}
  const fr=new FileReader();fr.onload=async()=>{msg.className='msg muted';txt(msg,T('Dodajem…','Adding…'));
   try{const r=await post('/api/slike',{name:file.name,content:String(fr.result).split(',')[1]||''});pick(r.path)}catch(e){msg.className='msg err';txt(msg,e.message)}};fr.readAsDataURL(file)};
 try{const r=await (await fetch('/api/slike')).json();const ph=r.photos||[];
  if(!ph.length)txt(msg,T('U folderu sajta još nema slika. Dodaj jednu sa računara.','There are no pictures in the site folder yet. Add one from the computer.'));
  ph.slice(0,300).forEach(p=>{const b=mk('button','ph');b.type='button';b.title=p.path;const im=mk('img');im.loading='lazy';im.alt='';im.src=window.mobaDemoPhoto?window.mobaDemoPhoto(p.path):'/api/slike?f='+encodeURIComponent(p.path);b.append(im,mk('span','',p.path));b.onclick=()=>pick(p.path);g.appendChild(b)})}
 catch(e){msg.className='msg err';txt(msg,T('Slike nisu učitane. Da li je izabran folder sajta?','The pictures did not load. Is the site folder chosen?'))}}
function isLong(f){return /opis|poruk|tekst|napomen|komentar|description|message|text|note|comment/i.test(f)}
// 0.22.0: the currency of prices in the snippet (the price in the data is just a number)
const CURS={rsd:['din','RSD',' din'],eur:['€','EUR',' €'],usd:['$','USD',' $'],bam:['KM','BAM',' KM'],none:['','','']};
let snipCur=(()=>{try{return localStorage.getItem('moba-valuta')||'rsd'}catch(e){return 'rsd'}})();
function snippetFor(c){const n=c.name,f=c.fields||[];let out='';const EN=typeof LANG!=='undefined'&&LANG==='en';
 if(c.mode!=='private'){
  const cur=CURS[snipCur]||CURS.rsd,loc=EN?'en-GB':'sr-RS';
  out+='<!-- '+n+': '+(EN?'display':'prikaz')+' -->\n<div id="'+n+'"></div>\n<script>\nfetch(\'_data/'+n+'\').then(r => r.json()).then(items => {\n  const box = document.getElementById(\''+n+'\');\n';
  if(f.some(isPrice))out+='  // '+(EN?'a price: the number from Moba, with the currency':'cena: broj iz Mobe, sa valutom')+'\n  const price = v => { const x = parseFloat(String(v).replace(/[^0-9.,]/g, \'\').replace(/[.,](?=\\d{3}(\\D|$))/g, \'\').replace(\',\', \'.\')); return isNaN(x) ? (v || \'\') : x.toLocaleString(\''+loc+'\') + \''+cur[2]+'\'; };\n';
  if(f.some(isDate))out+='  const date = v => { const x = new Date(v); return isNaN(x) ? (v || \'\') : x.toLocaleDateString(\''+loc+'\', { day: \'numeric\', month: \'long\', year: \'numeric\' }); };\n';
  out+='  items.forEach(it => {\n    const d = document.createElement(\'div\');\n    d.className = \''+n+(EN?'-item':'-stavka')+'\';\n';
  f.forEach((x,i)=>{const v='it[\''+x+'\']';
   if(isImg(x))out+='    if ('+v+') { const img = document.createElement(\'img\'); img.src = '+v+'; img.alt = it[\''+(f.find(y=>!isImg(y))||x)+'\'] || \'\'; img.loading = \'lazy\'; d.appendChild(img); }\n';
   else if(isLink(x))out+='    if ('+v+') { const a = document.createElement(\'a\'); a.href = '+v+'; a.textContent = '+v+'; a.rel = \'noopener\'; d.appendChild(a); }\n';
   else if(isPrice(x)||isDate(x))out+='\n    const e'+i+' = document.createElement(\'div\');\n    e'+i+'.className = \''+x.replace(/ /g,'-')+'\';\n    e'+i+'.textContent = '+(isPrice(x)?'price':'date')+'('+v+');\n    d.appendChild(e'+i+');\n';
   else out+='\n    const e'+i+' = document.createElement(\''+(i===0?'h3':'div')+'\');\n    e'+i+'.className = \''+x.replace(/ /g,'-')+'\';\n    e'+i+'.textContent = '+v+' || \'\';\n    d.appendChild(e'+i+');\n'});
  out+='    box.appendChild(d);\n  });\n});\n<'+'/script>\n';}
 if(c.mode!=='public'){if(out)out+='\n';
  out+='<!-- '+n+': '+(EN?'form for visitors'+(c.mode==='moderated'?' (shown after you approve)':''):'forma za posetioce'+(c.mode==='moderated'?' (prikazuje se tek kad odobriš)':''))+' -->\n<form action="_data/'+n+'" method="post">\n';
  f.forEach(x=>{out+=isLong(x)?'  <textarea name="'+x+'" placeholder="'+x+'"></textarea>\n':'  <input name="'+x+'" placeholder="'+x+'">\n'});
  out+='  <input name="_gotcha" style="display:none" tabindex="-1" autocomplete="off">\n  <button>'+(EN?'Send':'Pošalji')+'</button>\n</form>\n'}
 return out}
function showSnippet(name){const c=collMeta[name];if(!c)return;txt($('snipTitle'),T('HTML za sajt: ','HTML for the site: ')+name);$('snipCode').textContent=snippetFor(c);
 $('snipCurRow').hidden=!(c.mode!=='private'&&(c.fields||[]).some(isPrice));$('snipCur').value=snipCur;$('snipCur').onchange=()=>{snipCur=$('snipCur').value;try{localStorage.setItem('moba-valuta',snipCur)}catch(e){}$('snipCode').textContent=snippetFor(c)};$('snipBox').hidden=false;$('snipBox').scrollIntoView({behavior:'smooth',block:'nearest'})}
$('snipClose').onclick=()=>{$('snipBox').hidden=true};
$('snipCopy').onclick=async()=>{try{await navigator.clipboard.writeText($('snipCode').textContent);txt($('snipCopy'),'Kopirano ✓');setTimeout(()=>txt($('snipCopy'),'Kopiraj'),1500)}catch(e){const r=document.createRange();r.selectNodeContents($('snipCode'));const sel=getSelection();sel.removeAllRanges();sel.addRange(r)}};
$('cvSnip').onclick=()=>showSnippet(curColl);

// ---------- import ----------
let imp=null; // {filename, content, cols, create, collection}
function openImport(create){imp={create:create,collection:create?'':curColl};$('impBox').hidden=false;$('newMenu').hidden=true;$('impFile').value='';$('impPrev').textContent='';$('impGo').hidden=true;txt($('impMsg'),'');
 $('impNew').hidden=!create;$('impReplRow').hidden=create;$('impRepl').checked=false;txt($('impTitle'),create?'Nova kolekcija iz fajla':('Uvoz u „'+curColl+'“'));$('impBox').scrollIntoView({behavior:'smooth',block:'nearest'})}
$('nmImp').onclick=()=>openImport(true);$('cvImp').onclick=()=>openImport(false);$('impCancel').onclick=()=>{$('impBox').hidden=true;imp=null};
$('impFile').onchange=()=>{const file=$('impFile').files[0];if(!file)return;const m=$('impMsg');
 if(file.size>8*1024*1024){m.className='msg err';txt(m,'Fajl je veći od 8 MB.');return}
 const fr=new FileReader();fr.onload=async()=>{imp.filename=file.name;imp.content=String(fr.result).split(',')[1]||'';m.className='msg muted';txt(m,'Čitam fajl…');
  try{const r=await post('/api/import',{filename:imp.filename,content:imp.content,preview:true,collection:imp.create?'':imp.collection});
   imp.cols=r.columns;if(imp.create&&!$('impName').value)$('impName').value=r.suggest_name||'';txt(m,'');renderPreview(r)}catch(e){m.className='msg err';txt(m,e.message)}};fr.readAsDataURL(file)};
function renderPreview(r){const box=$('impPrev');box.textContent='';const ex=imp.create?null:collMeta[imp.collection];const fields=ex?(ex.fields||[]):[];
 box.appendChild(mk('div','muted','Pronađeno '+r.total+' redova. Izaberi u koje polje ide svaka kolona:'));
 const wrap=mk('div','');wrap.style.overflowX='auto';const t=mk('table','tbl');
 const h=mk('tr');const m=mk('tr');r.columns.forEach(c=>{h.appendChild(mk('th','',c));const td=mk('td');const sel=mk('select');sel.dataset.col=c;sel.style.minWidth='130px';
  const opt=(v,l)=>{const o=mk('option','',l);o.value=v;sel.appendChild(o)};opt('','— preskoči —');fields.forEach(f=>opt(f,f));
  const nf=(r.suggest[c]&&!fields.includes(r.suggest[c]))?r.suggest[c]:'';const cand=nf||(function(){const x=c.replace(/[^\p{L}0-9 _-]+/gu,' ').trim();return x.slice(0,40)})();
  if(cand&&!fields.includes(cand))opt(cand,'+ novo polje: '+cand);sel.value=r.suggest[c]||'';td.appendChild(sel);m.appendChild(td)});
 t.appendChild(h);t.appendChild(m);r.sample.forEach(row=>{const tr=mk('tr');row.forEach(v=>tr.appendChild(mk('td','',v.length>60?v.slice(0,60)+'…':v)));t.appendChild(tr)});
 wrap.appendChild(t);box.appendChild(wrap);txt($('impGo'),'Uvezi '+r.total+' stavki');$('impGo').hidden=false}
$('impGo').onclick=async()=>{const m=$('impMsg');const mapping={};$('impPrev').querySelectorAll('select[data-col]').forEach(s=>{mapping[s.dataset.col]=s.value});
 const name=imp.create?$('impName').value.trim().toLowerCase():imp.collection;
 if(imp.create&&lastScan&&lastScan.scanned&&!lastScan.collections.some(c=>c.name===name)&&!await mAsk('Kolekcija „'+name+'“ se ne koristi na sajtu. Posle uvoza uzmi „HTML za sajt“ da bi se videla. Nastavi?','Nastavi'))return;
 if(!imp.create&&$('impRepl').checked&&!await mAsk('Obrisati sve postojeće stavke u „'+name+'“ i zameniti ih fajlom?','Zameni stavke'))return;
 $('impGo').disabled=true;m.className='msg muted';txt(m,'Uvozim…');
 try{const r=await post('/api/import',{filename:imp.filename,content:imp.content,collection:name,create:imp.create,mode:$('impMode').value,mapping:mapping,replace:$('impRepl').checked});
  m.className='msg';txt(m,'Uvezeno '+r.imported+' stavki. Objavljujem…');$('impGo').hidden=true;await loadColls();openColl(name);loadScan();setTimeout(()=>{$('impBox').hidden=true},2500)}catch(e){m.className='msg err';txt(m,e.message)}$('impGo').disabled=false};
loadColls().then(loadScan);

$('bkMake').onclick=async()=>{const m=$('bkMsg'),p1=$('bkPass').value,p2=$('bkPass2').value;
 if(p1.length<8){m.className='msg err';txt(m,'Lozinka mora imati bar 8 znakova.');return}if(p1!==p2){m.className='msg err';txt(m,'Lozinke se ne poklapaju.');return}
 $('bkMake').disabled=true;m.className='msg muted';txt(m,'Pravim i šifrujem kopiju…');
 try{const r=await fetch('/api/backup',{method:'POST',headers:{'Content-Type':'application/json','X-Moba-Panel':'1'},body:JSON.stringify({password:p1})});
  if(!r.ok)throw new Error((await r.text()).trim());const blob=await r.blob();const cd=r.headers.get('Content-Disposition')||'';const fn=(cd.match(/filename="([^"]+)"/)||[])[1]||'moba.moba';
  const a=document.createElement('a');a.href=URL.createObjectURL(blob);a.download=fn;document.body.appendChild(a);a.click();a.remove();
  m.className='msg';txt(m,'Kopija je preuzeta: '+fn+'. Sačuvaj je van ovog računara (USB, oblak, mejl sebi).');$('bkPass').value='';$('bkPass2').value='';refresh()}
 catch(e){m.className='msg err';txt(m,e.message)}$('bkMake').disabled=false};
$('rsGo').onclick=async()=>{const m=$('rsMsg'),f=$('rsFile').files[0];if(!f){m.className='msg err';txt(m,'Izaberi .moba fajl.');return}
 if(!await mAsk('Vratiti sajt iz ove kopije? Trenutni podaci ostaju sačuvani sa strane, a Moba se ponovo pokreće.','Vrati iz kopije'))return;
 const fr=new FileReader();fr.onload=async()=>{m.className='msg muted';txt(m,'Proveravam kopiju…');$('rsGo').disabled=true;
  try{const r=await post('/api/restore',{content:String(fr.result).split(',')[1]||'',password:$('rsPass').value});
   m.className='msg';txt(m,'Kopija sajta '+(r.name||r.site)+' je vraćena. Moba se ponovo pokreće…');
   waitRestart(m,r.boot)}
  catch(e){m.className='msg err';txt(m,e.message);$('rsGo').disabled=false}};fr.readAsDataURL(f)};
$('readAll').onclick=async()=>{await post('/api/messages',{action:'read_all'});loadMsgs()};
let lastUnread=-1;
let recNew=null;
async function drawRec(){const b=$('recBox');if(!b)return;let s;try{s=await (await fetch('/api/recovery')).json()}catch(e){return}
 b.textContent='';
 if(recNew&&recNew.mode==='delovi'){const k=recNew;
  b.appendChild(mk('p','',T('Ovo su delovi 1 i 2 tvog ključa za oporavak. Prikazuju se samo sada: Moba ih ne čuva. Bilo koja dva dela vraćaju sajt, a nijedan sam ne otvara ništa.','These are parts 1 and 2 of your recovery key. They are shown only now: Moba does not keep them. Any two parts bring the site back, and none opens anything alone.')));
  const box=(h,txtk,qr,note)=>{const d=mk('div','sub');d.style.marginTop='12px';d.appendChild(mk('b','',h));const row=mk('div','row');row.style.cssText='align-items:center;gap:18px';if(txtk){const kb=mk('div','',txtk);kb.className='reckey';kb.style.cssText='font:600 19px/1.5 ui-monospace,Menlo,monospace;letter-spacing:.05em;background:#f4f7fc;border:1px dashed #9fb3d9;border-radius:10px;padding:10px 12px;margin:8px 0;user-select:all';row.appendChild(kb)}if(qr){const q=mk('div','rec-qr');q.innerHTML=qr;row.appendChild(q)}d.appendChild(row);d.appendChild(mk('div','muted hint',note));return d};
  b.appendChild(box(T('Deo 1: na papir','Part 1: on paper'),k.key,'',T('Odštampaj ga (ili prepiši) i drži van računara.','Print it (or write it down) and keep it away from the computer.')));
  const pr=mk('div','row');pr.appendChild(smallBtn(T('Odštampaj deo 1','Print part 1'),()=>{recSheet(k);window.print()}));b.appendChild(pr);
  b.appendChild(box(T('Deo 2: na telefon','Part 2: on the phone'),k.key2,k.qr2,T('Skeniraj kod telefonom i tekst sačuvaj u menadžer lozinki (ili u beleške zaključane lozinkom). Ne na isto mesto gde je papir.','Scan the code with the phone and save the text in a password manager (or in notes locked with a password). Not in the same place as the paper.')));
  b.appendChild(box(T('Deo 3: na tvom nalogu','Part 3: on your account'),'','',T('Ide na kapiju kad potvrdiš. Vidiš ga na mobaweb.net/nalog, posle prijave na nalog. Kad se prikaže, na mejl naloga stiže obaveštenje.','It goes to the gateway when you confirm. You see it on mobaweb.net/nalog after signing in to the account. When it is shown, a notice goes to the account e-mail.')));
  const c=mk('div','sub');c.style.marginTop='14px';const lb=mk('b','',T('Potvrdi da si ih sačuvao: upiši poslednja 4 znaka dela 1 i dela 2','Confirm you saved them: type the last 4 characters of part 1 and of part 2'));lb.style.display='block';c.appendChild(lb);
  const st='width:120px;margin:8px 10px 0 0;font-family:ui-monospace,Menlo,monospace;text-transform:uppercase';
  const i1=mk('input');i1.id='recLast';i1.maxLength=4;i1.autocomplete='off';i1.spellcheck=false;i1.placeholder=T('deo 1','part 1');i1.style.cssText=st;
  const i2=mk('input');i2.id='recLast2';i2.maxLength=4;i2.autocomplete='off';i2.spellcheck=false;i2.placeholder=T('deo 2','part 2');i2.style.cssText=st;c.append(i1,i2);
  const m=mk('div','msg');const go=smallBtn(T('Uključi ključ u tri dela','Turn on the key in three parts'),async()=>{go.disabled=true;m.className='msg muted';txt(m,T('Šaljem deo 3 i šifrovanu kopiju na kapiju…','Sending part 3 and the encrypted copy to the gateway…'));
   try{const r=await post('/api/recovery',{action:'confirm',last:i1.value,last2:i2.value});recNew=null;$('recSheet').textContent='';await drawRec();if(r.err){const e=$('recMsg');if(e){e.className='msg err';txt(e,T('Ključ je uključen, ali slanje kopije nije uspelo: ','The key is on, but sending the copy failed: ')+r.err)}}}
   catch(e){m.className='msg err';txt(m,e.message);go.disabled=false}});c.appendChild(go);
  const cn=smallBtn(T('Odustani','Cancel'),()=>{recNew=null;$('recSheet').textContent='';drawRec()},true);cn.style.marginLeft='8px';c.appendChild(cn);c.appendChild(m);b.appendChild(c);return}
 if(recNew){const k=recNew;
  b.appendChild(mk('p','',T('Ovo je tvoj ključ za oporavak. Prikazuje se samo sada: Moba ga ne čuva, a kapija ga nikad ne vidi. Odštampaj ga (ili prepiši) i drži na sigurnom mestu, van računara.','This is your recovery key. It is shown only now: Moba does not keep it and the gateway never sees it. Print it (or write it down) and keep it somewhere safe, away from the computer.')));
  const row=mk('div','row');row.style.alignItems='center';row.style.gap='18px';const kb=mk('div','',k.key);kb.id='recKey';const q=mk('div','rec-qr');q.innerHTML=k.qr;row.appendChild(kb);row.appendChild(q);b.appendChild(row);
  const pr=mk('div','row');pr.appendChild(smallBtn(T('Odštampaj ključ','Print the key'),()=>{recSheet(k);window.print()}));b.appendChild(pr);
  const c=mk('div','sub');c.style.marginTop='14px';const lb=mk('b','',T('Potvrdi da si ga sačuvao: upiši poslednja 4 znaka ključa','Confirm you saved it: type the last 4 characters of the key'));lb.style.display='block';c.appendChild(lb);
  const inp=mk('input');inp.id='recLast';inp.maxLength=4;inp.autocomplete='off';inp.spellcheck=false;inp.style.cssText='width:120px;margin:8px 10px 0 0;font-family:ui-monospace,Menlo,monospace;text-transform:uppercase';c.appendChild(inp);
  const m=mk('div','msg');const go=smallBtn(T('Uključi čuvanje na kapiji','Turn on keeping it on the gateway'),async()=>{go.disabled=true;m.className='msg muted';txt(m,T('Šaljem šifrovanu kopiju na kapiju…','Sending the encrypted copy to the gateway…'));
   try{const r=await post('/api/recovery',{action:'confirm',last:inp.value});recNew=null;$('recSheet').textContent='';await drawRec();if(r.err){const e=$('recMsg');if(e){e.className='msg err';txt(e,T('Ključ je uključen, ali slanje nije uspelo: ','The key is on, but sending failed: ')+r.err)}}}
   catch(e){m.className='msg err';txt(m,e.message);go.disabled=false}});c.appendChild(go);c.appendChild(m);
  const cn=smallBtn(T('Odustani','Cancel'),()=>{recNew=null;$('recSheet').textContent='';drawRec()},true);cn.style.marginLeft='8px';c.insertBefore(cn,m);b.appendChild(c);return}
 if(s.on){const p=mk('p','');p.appendChild(mk('b','',s.mode==='delovi'?T('Uključeno, ključ u tri dela. ','On, a key in three parts. '):T('Uključeno. ','On. ')));
  p.appendChild(document.createTextNode(s.sent?T('Šifrovana kopija je na kapiji, poslednji put poslata ','The encrypted copy is on the gateway, last sent ')+fmtWhen(s.sent)+' ('+fmtB(s.size)+'). '+T('Moba je šalje ponovo kad se nešto promeni.','Moba sends it again when something changes.'):T('Kopija još nije poslata na kapiju.','The copy has not been sent to the gateway yet.')));b.appendChild(p);
  if(s.sites>1)b.appendChild(mk('p','muted',T('Isti ključ važi za sve sajtove u ovoj Mobi ('+s.sites+') i na novom računaru vraća ih sve odjednom. Novi ključ i isključivanje takođe važe za sve.','The same key covers every site in this Moba ('+s.sites+') and restores them all at once on a new computer. A new key and turning it off also apply to all of them.')));
  const m=mk('div','msg');m.id='recMsg';if(s.err){m.className='msg err';txt(m,T('Poslednje slanje nije uspelo: ','The last sending failed: ')+s.err)}b.appendChild(m);
  const r=mk('div','row');r.style.gap='8px';
  r.appendChild(smallBtn(T('Pošalji sada','Send now'),async e=>{const bt=e.target;bt.disabled=true;m.className='msg muted';txt(m,T('Šaljem…','Sending…'));try{await post('/api/recovery',{action:'now'});await drawRec()}catch(x){m.className='msg err';txt(m,x.message);bt.disabled=false}},true));
  r.appendChild(smallBtn(T('Novi ključ','New key'),async()=>{if(!await mAsk(T('Napraviti novi ključ? Kad ga potvrdiš, stari odštampani ključ više ne otvara ništa.','Make a new key? Once you confirm it, the old printed key no longer opens anything.'),T('Novi ključ','New key')))return;try{recNew=await post('/api/recovery',{action:'new',mode:s.mode||''});drawRec()}catch(x){m.className='msg err';txt(m,x.message)}},true));
  r.appendChild(smallBtn(T('Isključi','Turn off'),async()=>{if(!await mAsk(s.mode==='delovi'?T('Isključiti? Kopija i deo 3 na kapiji se brišu, a delovi 1 i 2 više ništa ne otvaraju.','Turn it off? The copy and part 3 on the gateway are deleted, and parts 1 and 2 no longer open anything.'):T('Isključiti? Kopija na kapiji se briše, a odštampani ključ više ništa ne otvara.','Turn it off? The copy on the gateway is deleted and the printed key no longer opens anything.'),T('Isključi','Turn off')))return;try{await post('/api/recovery',{action:'off'});drawRec()}catch(x){m.className='msg err';txt(m,x.message)}},true));
  b.appendChild(r);b.appendChild(mk('div','muted hint',T('Ako ovaj računar propadne, a nemaš fajl rezervne kopije: na novom računaru instaliraj Mobu i u „Ovaj računar“ → „Vrati sajt sa drugog računara“ upiši ključ. Kapija ne može da otvori kopiju; ko ima odštampani ključ, može da preuzme sajt, zato ga čuvaj kao ključ od kuće.','If this computer fails and you have no backup file: install Moba on a new computer and enter the key under “This computer” → “Restore a site from another computer”. The gateway cannot open the copy; whoever has the printed key can take over the site, so keep it like a house key.')));return}
 b.appendChild(mk('p','',T('Šifrovana kopija ključa sajta, podataka, poruka i podešavanja može da se čuva i na kapiji. Otvara je samo ključ za oporavak koji odštampaš; kapija i ovaj računar ga ne čuvaju. Ako računar propadne, a nemaš fajl rezervne kopije, ključem vraćaš sajt na novom računaru, a objavljena verzija sajta stiže sa kapije.','An encrypted copy of the site key, data, messages and settings can also be kept on the gateway. Only the recovery key you print opens it; neither the gateway nor this computer keeps it. If the computer fails and you have no backup file, the key brings the site back on a new computer, and the published version comes from the gateway.')));
 const m=mk('div','msg');const rr=mk('div','row');rr.style.gap='8px';
 rr.appendChild(smallBtn(T('Napravi ključ za oporavak','Make a recovery key'),async()=>{try{recNew=await post('/api/recovery',{action:'new'});drawRec()}catch(x){m.className='msg err';txt(m,x.message)}}));
 rr.appendChild(smallBtn(T('Ključ u tri dela','A key in three parts'),async()=>{try{recNew=await post('/api/recovery',{action:'new',mode:'delovi'});drawRec()}catch(x){m.className='msg err';txt(m,x.message)}},true));
 b.appendChild(rr);b.appendChild(mk('div','muted hint',T('Ključ u tri dela: deo 1 na papiru, deo 2 na telefonu, deo 3 na tvom nalogu na mobaweb.net. Bilo koja dva vraćaju sajt, a nijedan sam ne vredi ništa. Dobro je ako se bojiš da ćeš izgubiti papir ili da će ga neko naći.','A key in three parts: part 1 on paper, part 2 on the phone, part 3 on your account on mobaweb.net. Any two bring the site back, and none is worth anything alone. Handy if you worry about losing the paper, or about someone finding it.')));b.appendChild(m)}
function recSheet(k){const d=$('recSheet'),dv=k.mode==='delovi';d.textContent='';d.appendChild(mk('h1','',dv?T('Moba: ključ za oporavak sajta, deo 1 od 3','Moba: site recovery key, part 1 of 3'):T('Moba: ključ za oporavak sajta','Moba: site recovery key')));
 d.appendChild(mk('p','',T('Sajt: ','Site: ')+(k.name||k.site)+(k.url?' ('+k.url+')':'')+' · '+T('napravljen ','made ')+k.date));
 d.appendChild(mk('div','k',k.key));const q=mk('div','');q.innerHTML=k.qr;d.appendChild(q);
 d.appendChild(mk('h2','',T('Kako se vraća sajt','How to bring the site back')));const ol=mk('ol');
 [T('Na novom računaru instaliraj Mobu (mobaweb.net → Preuzmi).','Install Moba on the new computer (mobaweb.net → Download).'),T('U Mobi klikni „Vrati sajt sa drugog računara“ (dugme je već na prvom ekranu nove Mobe, a uvek u „Ovaj računar“).','In Moba click “Restore a site from another computer” (the button is on the first screen of a new Moba, and always under “This computer”).'),dv?T('U polje „Vrati sa kapije ključem za oporavak“ upiši deo sa ovog lista, a ispod njega drugi deo: sa telefona (deo 2) ili sa mobaweb.net/nalog posle prijave (deo 3). Klikni „Vrati sa kapije“.','In “Restore from the gateway with the recovery key” enter the part from this sheet and below it a second part: from the phone (part 2) or from mobaweb.net/nalog after signing in (part 3). Click “Restore from the gateway”.'):T('U polje „Vrati sa kapije ključem za oporavak“ upiši ključ sa ovog lista i klikni „Vrati sa kapije“.','In “Restore from the gateway with the recovery key” enter the key from this sheet and click “Restore from the gateway”.'),T('Moba se ponovo pokreće sa tvojim sajtom, podacima i porukama; objavljeni sajt stiže sa kapije.','Moba restarts with your site, data and messages; the published site comes from the gateway.')].forEach(t=>ol.appendChild(mk('li','',t)));d.appendChild(ol);
 d.appendChild(mk('p','warn',dv?T('Ovaj list sam ne otvara ništa, ali zajedno sa delom 2 ili delom 3 vraća tvoj sajt. Ne drži ga uz telefon i ne šalji ga mejlom. Ako ga izgubiš, delovi 2 i 3 i dalje vraćaju sajt; u Mobi tada napravi novi ključ.','This sheet alone opens nothing, but together with part 2 or part 3 it brings your site back. Do not keep it with the phone and do not email it. If you lose it, parts 2 and 3 still bring the site back; then make a new key in Moba.'):T('Čuvaj ovaj list kao ključ od kuće: ko ga ima, može da preuzme tvoj sajt. Ne fotografiši ga i ne šalji mejlom. Ako ga izgubiš, u Mobi napravi novi ključ; stari tada prestaje da važi.','Keep this sheet like a house key: whoever has it can take over your site. Do not photograph it or email it. If you lose it, make a new key in Moba; the old one then stops working.')))}
$('rkKey').oninput=()=>{const d=/^\s*d[1-3]/i.test($('rkKey').value);$('rkKey2').hidden=!d;if(!d)$('rkKey2').value=''};
$('rkGo').onclick=async()=>{const m=$('rkMsg'),k=$('rkKey').value.trim(),k2=$('rkKey2').value.trim();if(!k){m.className='msg err';txt(m,T('Upiši ključ za oporavak.','Enter the recovery key.'));return}
 if(!$('rkKey2').hidden&&!k2){m.className='msg err';txt(m,T('Ovo je jedan deo ključa; upiši i drugi deo (npr. sa telefona ili sa mobaweb.net/nalog).','This is one part of the key; enter a second part too (e.g. from the phone or from mobaweb.net/nalog).'));return}
 if(!await mAsk(T('Vratiti sajt sa kapije ovim ključem? Trenutni podaci ostaju sačuvani sa strane, a Moba se ponovo pokreće.','Restore the site from the gateway with this key? The current data is kept aside and Moba restarts.'),T('Vrati sa kapije','Restore from the gateway')))return;
 $('rkGo').disabled=true;m.className='msg muted';txt(m,T('Preuzimam i otvaram kopiju…','Fetching and opening the copy…'));
 try{const r=await post('/api/recovery/restore',{key:k,key2:k2});m.className='msg';txt(m,T('Sajt ','The site ')+(r.name||r.site)+(r.sites>1?T(' i ostali sajtovi ('+r.sites+' ukupno) su vraćeni. Moba se ponovo pokreće…',' and the other sites ('+r.sites+' in all) are restored. Moba is restarting…'):T(' je vraćen. Moba se ponovo pokreće…',' is restored. Moba is restarting…')));$('rkKey').value='';$('rkKey2').value='';
  waitRestart(m,r.boot)}
 catch(e){m.className='msg err';txt(m,e.message);$('rkGo').disabled=false}};
decorate();drawAuth();drawNalog();drawRec();setInterval(()=>{if(AUTH.enabled&&Date.now()-lastAct<60000)post('/api/auth',{action:'ping'}).catch(()=>{})},60000);if(RECOVERED)setTimeout(()=>goCard('pc','authBox'),300);refresh();loadMsgs();drawBiz();drawFE();setInterval(async()=>{await refresh();try{const s=await (await fetch('/api/status')).json();if(s.unread!==lastUnread){lastUnread=s.unread;loadMsgs()}}catch(e){}},3000);
</script>` + pwToggleJS + `</body></html>`
