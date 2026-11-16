package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// The panel listens only on localhost. POSTs require a custom header, which a
// foreign web page cannot send without a CORS preflight we never answer, and the
// Host check blocks DNS-rebinding attacks.

func (n *Node) servePanel(addr string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; font-src 'self'; img-src 'self' data:")
		lang := "sr"
		n.mu.Lock()
		if n.settings.Lang != "" {
			lang = n.settings.Lang
		} else if brand.Lang == "en" {
			lang = "en"
		}
		n.mu.Unlock()
		page := strings.Replace(panelHTML, "<script>", "<script>"+strings.Replace(panelI18N, "__LANG__", lang, 1)+"</script><script>", 1)
		page = strings.ReplaceAll(page, "'X-Moba-Panel':'1'", "'X-Moba-Panel':'"+panelToken+"'")
		w.Write([]byte(page))
	})
	serveFonts(mux)
	mux.HandleFunc("/favicon.ico", serveFavicon)
	mux.HandleFunc("/api/cities", apiCities)
	mux.HandleFunc("/api/status", n.apiStatus)
	mux.HandleFunc("/api/publish", n.apiPublish)
	mux.HandleFunc("/api/check", n.apiCheck)
	mux.HandleFunc("/api/stats", n.apiStats)
	mux.HandleFunc("/api/preview", n.apiPreview)
	mux.HandleFunc("/api/previewlink", n.apiPreviewLink)
	mux.HandleFunc("/api/schedule", n.apiSchedule)
	mux.HandleFunc("/api/private", n.apiPrivate)
	mux.HandleFunc("/api/domain", n.apiDomain)
	mux.HandleFunc("/api/expire", n.apiExpire)
	mux.HandleFunc("/api/copies", n.apiCopyGoal)
	mux.HandleFunc("/api/accesslink", n.apiAccessLink)
	mux.HandleFunc("/api/history", n.apiHistory)
	mux.HandleFunc("/api/history/restore", n.apiHistoryRestore)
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
	mux.HandleFunc("/api/formlink", n.apiFormLink)
	mux.HandleFunc("/api/import", n.apiImport)
	mux.HandleFunc("/api/data", n.apiData)
	mux.HandleFunc("/api/data/", n.apiData)
	mux.HandleFunc("/api/mail", n.apiMail)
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
		if sf := r.Header.Get("Sec-Fetch-Site"); sf != "" && sf != "same-origin" && sf != "none" {
			http.Error(w, "zabranjeno", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Moba-Panel")), []byte(panelToken)) != 1 {
			http.Error(w, "zabranjeno (osveži stranicu panela)", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
	log.Printf("panel: http://%s/", addr)
	writePanelFile(n.dataDir, addr)
	waitForPort(addr)
	return http.ListenAndServe(addr, h)
}

func (n *Node) apiStatus(w http.ResponseWriter, r *http.Request) {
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
	_, unread := n.msgs.List()
	var local any
	if n.Local != nil {
		lan, u := n.Local.Status()
		local = map[string]any{"lan": lan, "url": u, "ips": lanCandidates()}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	writeJSON(w, map[string]any{
		"unread": unread,
		"latest": n.latest, "download": n.download, "refused": n.refused,
		"account": n.account, "publish_warn": n.publishWarn,
		"local_gw": local,
		"site":     own, "gateway": n.settings.Gateway, "connected": n.connected, "url": n.publicURL,
		"last_error": n.lastErr, "settings": n.publicSettings(), "own": ownInfo, "replicas": reps,
		"log": n.log, "version": version,
		"brand": map[string]any{"product": brand.Product, "support": brand.Support, "managed": brand.Gateway != "", "gateway": brand.Gateway},
	})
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
		list, unread := n.msgs.List()
		if list == nil {
			list = []Submission{}
		}
		writeJSON(w, map[string]any{"messages": list, "unread": unread})
	case http.MethodPost:
		var req struct {
			Action string `json:"action"`
			ID     string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		var err error
		switch req.Action {
		case "read_all":
			err = n.msgs.MarkAllRead()
		case "delete":
			err = n.msgs.Delete(req.ID)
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
			http.Error(w, "slanje nije uspelo: "+err.Error(), http.StatusBadGateway)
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
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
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
@font-face{font-family:"Bricolage Grotesque";src:url(/fonts/bricolage-grotesque-latin-wght-normal.woff2) format("woff2");font-weight:200 800;font-display:swap;unicode-range:U+0000-00FF,U+2000-206F,U+20AC,U+2122,U+2212}
@font-face{font-family:"Bricolage Grotesque";src:url(/fonts/bricolage-grotesque-latin-ext-wght-normal.woff2) format("woff2");font-weight:200 800;font-display:swap;unicode-range:U+0100-02FF,U+1E00-1EFF}
@font-face{font-family:"Instrument Sans";src:url(/fonts/instrument-sans-latin-wght-normal.woff2) format("woff2");font-weight:400 700;font-display:swap;unicode-range:U+0000-00FF,U+2000-206F,U+20AC,U+2122,U+2212}
@font-face{font-family:"Instrument Sans";src:url(/fonts/instrument-sans-latin-ext-wght-normal.woff2) format("woff2");font-weight:400 700;font-display:swap;unicode-range:U+0100-02FF,U+1E00-1EFF}
:root{--bg:#f4f7fc;--card:#fff;--ink:#141d38;--muted:#6b7693;--fire:#1f6fe5;--fire-d:#1657b8;--navy:#0f1a3c;--soft:#e8f0fd;--ok:#1c7a4c;--line:#dfe5f1;--head:"Bricolage Grotesque",system-ui,sans-serif}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:15.5px/1.55 "Instrument Sans",system-ui,-apple-system,"Segoe UI",sans-serif;-webkit-font-smoothing:antialiased}
main{max-width:900px;margin:0 auto;padding:0 20px 60px}
header{display:flex;align-items:center;gap:13px;margin:0 0 26px;padding:22px 0;background:var(--navy);box-shadow:0 0 0 100vmax var(--navy);clip-path:inset(0 -100vmax)}header{color:#fff}header .muted{color:#aebce0}header a{color:#cfe0ff}
.lg{width:42px;height:42px;border-radius:12px;background:var(--fire);display:grid;place-items:center;flex:none}.lg svg{width:24px;height:24px}
#lang{margin-left:auto;display:flex;border:1.5px solid rgba(255,255,255,.3);border-radius:10px;overflow:hidden}#lang button{background:none;color:#aebce0;padding:5px 10px;font-size:13px;border-radius:0}#lang button.on{background:#fff;color:var(--navy)}
header h1{font:800 27px/1.1 var(--head);letter-spacing:-.03em;margin:0}.dot{width:10px;height:10px;border-radius:50%;background:#bbb;display:inline-block;margin-right:6px}
.dot.on{background:var(--ok)}.card{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:22px;margin-bottom:16px;box-shadow:0 1px 2px rgba(15,26,60,.04)}
.card h2{font:650 18px/1.2 var(--head);letter-spacing:-.01em;color:var(--ink);margin:0 0 14px}
.url{font-size:18px;word-break:break-all}a{color:var(--fire)}
[hidden]{display:none!important}
input:not([type=checkbox]):not([type=radio]){width:100%;padding:10px 12px;border:1px solid var(--line);border-radius:10px;font:inherit;background:#fff;color:var(--ink)}
input:focus-visible,select:focus-visible,textarea:focus-visible,button:focus-visible{outline:3px solid #8fb8ff;outline-offset:1px}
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
.tab.on{border-color:var(--fire);color:var(--fire)}.tab .badge{margin-left:6px}.sub{background:#fafcff;border:1px solid var(--line);border-radius:10px;padding:12px;margin-bottom:12px}
select,textarea{width:100%;padding:10px 12px;border:1px solid var(--line);border-radius:10px;font:inherit;background:#fff;color:var(--ink)}
.tbl{border-collapse:collapse;width:100%;font-size:14px}.tbl th,.tbl td{text-align:left;padding:7px 8px;border-bottom:1px solid var(--line);vertical-align:top}
.tbl th{color:var(--muted);font-weight:500}.tbl tr.pend{background:#fff6e6}.tbl tr.new td:first-child{border-left:3px solid var(--fire)}
.tbl td.act{white-space:nowrap;text-align:right}.tbl td.act button{margin-left:8px}
.badge{background:var(--fire);color:#fff;border-radius:99px;padding:1px 9px;font-size:12px;letter-spacing:0;vertical-align:middle}
.badge:empty{display:none}.m{border-top:1px solid var(--line);padding:12px 0}.m.unread{border-left:3px solid var(--fire);padding-left:10px}
.m .meta{font-size:12px;color:var(--muted);display:flex;justify-content:space-between;gap:8px}.m dl{margin:6px 0 0;display:grid;grid-template-columns:max-content 1fr;gap:2px 12px}
.m dt{color:var(--muted)}.m dd{margin:0;white-space:pre-wrap;word-break:break-word}.x{background:none;color:var(--muted);padding:0;font-weight:400}.x:hover{background:none;color:var(--ink)}.err{color:#b3261e}ul{padding-left:18px;margin:6px 0}
.mark{width:44px;height:44px;flex:none}.mk-n{animation:mkn 2.5s ease-in-out infinite;transform-box:fill-box;transform-origin:center}.mk-run{animation:mkr 5s linear infinite}@keyframes mkn{0%,70%,100%{opacity:.75;transform:scale(1)}35%{opacity:1;transform:scale(1.25)}}@keyframes mkr{to{stroke-dashoffset:-60}}@media (prefers-reduced-motion:reduce){.mk-n,.mk-run{animation:none}}
dialog.mdl{border:0;border-radius:14px;padding:22px 24px 18px;max-width:min(440px,calc(100vw - 32px));color:var(--ink);background:#fff;box-shadow:0 20px 60px rgba(15,26,60,.3);font:inherit}
.tools{display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin-top:10px}.tools .muted{font-size:13px}
button.sm{padding:6px 12px;font-size:14px}
button.danger{background:#fff;color:#b3261e;border:1.5px solid #efb4ae;white-space:nowrap}button.danger:hover{background:#fde8e6;color:#8f1d16}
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
.hv:first-child{border-top:0;padding-top:0}.hv .when{font-weight:600;font-size:15px}.hv .on{color:var(--ok);font-weight:600;font-size:13px;margin-left:6px}
.hv .ch{color:var(--muted);margin-top:2px}.hv .act{margin-left:auto;display:flex;gap:6px;flex:none}
.pl{color:var(--ok)}.mn{color:#b3261e}.hv details{margin-top:4px}.hv summary{cursor:pointer;color:var(--fire);font-size:13px}
.hv .fl{font:12px/1.6 ui-monospace,Menlo,monospace;color:#46526f;margin-top:4px;word-break:break-all}
.tiles{display:grid;grid-template-columns:repeat(4,1fr);gap:12px;margin:14px 0 18px}.tile{border:1px solid var(--line);border-radius:12px;padding:12px 14px}
.tile .n{font:700 26px/1.1 var(--head);color:var(--ink);font-variant-numeric:tabular-nums}.tile .l{font-size:13px;color:var(--muted);margin-top:4px}
@media(max-width:700px){.tiles{grid-template-columns:repeat(2,1fr)}}
.chart{position:relative}.chart svg{width:100%;height:auto;display:block}.chart .bar{fill:var(--fire)}.chart .bar.z{fill:var(--line)}.chart .hit{fill:transparent;cursor:default}
.chart .hit:hover+.bar,.chart .bar.hl{fill:var(--fire-d)}.chart text{font:11px system-ui,sans-serif;fill:var(--muted)}.chart .gl{stroke:var(--line);stroke-width:1}
.chart .read{font-size:13px;color:var(--muted);min-height:20px;margin-top:6px}
.grid2{display:grid;grid-template-columns:1fr 1fr;gap:18px}@media(max-width:800px){.grid2{grid-template-columns:1fr}}.grid2 .card{margin:0}
.kv{list-style:none;margin:0;padding:0}.kv li{padding:7px 0;border-top:1px solid var(--line);font-size:14px}.kv li:first-child{border-top:0}
.kv .r{display:flex;gap:10px}.kv .k{flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-family:ui-monospace,Menlo,monospace;font-size:13px}.kv .v{font-variant-numeric:tabular-nums;font-weight:600}
.kv .b{height:3px;border-radius:2px;background:var(--fire);opacity:.35;margin-top:5px}
.cp{display:flex;gap:10px;align-items:center;padding:8px 0;border-top:1px solid var(--line);font-size:14px}.cp:first-child{border-top:0}.cp .c{flex:1}
.pill{font-size:12px;font-weight:600;border-radius:99px;padding:2px 9px;white-space:nowrap}.pill.ok{background:#e3f4ea;color:var(--ok)}.pill.old{background:var(--soft);color:var(--fire-d)}.pill.bad{background:#fde8e6;color:#b3261e}.pill.noanswer,.pill.offline{background:#eef1f6;color:var(--muted)}
.dns{width:100%;border-collapse:collapse;font-size:14px;margin:10px 0}.dns th,.dns td{text-align:left;padding:7px 8px;border-top:1px solid var(--line);vertical-align:top}.dns th{font-weight:600;color:var(--muted);font-size:12px;border-top:0}
.dns code{font:13px ui-monospace,Menlo,monospace;background:#f3f6fb;padding:2px 6px;border-radius:6px;word-break:break-all;cursor:copy}.dmok{display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-top:10px}
dialog.mdl::backdrop{background:rgba(15,26,60,.5)}
dialog.mdl p{margin:0 0 16px;white-space:pre-line;line-height:1.5}
dialog.mdl input{width:100%;box-sizing:border-box;margin-bottom:16px}
dialog.mdl .mdl-row{display:flex;gap:10px;justify-content:flex-end}
</style></head><body><main>
<header><svg class="mark" viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="15.6" fill="#1a2a5e"/><path d="M16,16L16.00,5.80M16,16L25.70,12.85M16,16L22.00,24.25M16,16L10.00,24.25M16,16L6.30,12.85M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z" fill="none" stroke="#6fa0f0" stroke-width="1.4" stroke-linejoin="round"/><path class="mk-run" d="M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z" fill="none" stroke="#fff" stroke-width="1.6" stroke-linecap="round" stroke-dasharray="7 53" pathLength="60"/><circle class="mk-n" style="animation-delay:0.0s" cx="16.00" cy="5.80" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:0.5s" cx="25.70" cy="12.85" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:1.0s" cx="22.00" cy="24.25" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:1.5s" cx="10.00" cy="24.25" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:2.0s" cx="6.30" cy="12.85" r="2.7" fill="#9fc6ff"/><circle cx="16" cy="16" r="4.6" fill="#fff"/><circle cx="16" cy="16" r="2.9" fill="#1f6fe5"/></svg><div><h1 id="prod">Moba</h1><div class="muted" id="sub">…</div></div><div id="lang" role="group" aria-label="Jezik / Language"><button data-l="sr">SR</button><button data-l="en">EN</button></div><a id="support" hidden target="_blank" rel="noopener" style="font-size:14px">Pomoć i podrška</a></header>
<div id="updBox" class="warn" hidden style="margin:-6px 0 18px"></div>
<nav class="nav" id="nav">
<button data-t="home" class="on">Početna</button>
<button data-t="stats">Statistika</button>
<button data-t="data">Podaci <span id="navData" class="badge"></span></button>
<button data-t="msgs">Poruke i mejl <span id="navMsgs" class="badge"></span></button>
</nav>

<section id="t-home">
<div class="card"><h2>Tvoj sajt</h2>
<div class="url" id="url">—</div>
<div class="muted" id="ownInfo" style="margin-top:6px"></div>
<div id="accInfo" hidden style="margin-top:10px;font-size:14px"></div>
<div class="row" style="margin-top:14px"><input type="text" id="dir" placeholder="Putanja do foldera sa sajtom, npr. C:\Sajtovi\latica"><button id="pick" class="ghost">Izaberi…</button><button id="pub">Objavi</button></div>
<div class="msg" id="pubMsg"></div>
<div class="tools"><button id="chk" class="ghost sm">Proveri sajt</button><button id="prev" class="ghost sm">Pregledaj pre objave</button><button id="plink" class="ghost sm">Link za pregled</button><button id="sched" class="ghost sm">Zakaži objavu</button><span class="muted">Linkovi, slike i ključevi u fajlovima se proveravaju na ovom računaru; ništa se ne šalje.</span></div>
<div class="autorow"><label for="autoSel">Automatski objavi</label><select id="autoSel"><option value="0">isključeno</option><option value="5">5 sekundi posle izmene</option><option value="15">15 sekundi posle izmene</option><option value="60">1 minut posle izmene</option></select><span id="autoInfo" class="muted"></span></div>
<label class="row" style="margin-top:8px;font-size:14px"><input type="checkbox" id="optImg"> Smanji velike slike pri objavi (do 2000 px; originali u folderu ostaju, a iz fotografija se brišu i GPS podaci)</label>
<div id="plInfo" class="autorow" hidden></div>
<div id="schInfo" class="autorow" hidden></div>
<div id="chkOut"></div>
<div id="activeInfo" class="warn" hidden></div>
<div id="unpubRow" hidden style="margin-top:12px;font-size:14px"><button id="unpub" class="danger">Ukloni sajt sa mreže</button> <button id="expBtn" class="ghost sm">Zakaži uklanjanje</button> <span class="muted">Briše kopije na kapiji i kod komšija. Fajlovi na tvom računaru ostaju.</span></div>
<div id="expInfo" class="autorow" hidden></div></div>

<div class="card"><h2>Ime sajta</h2>
<div class="row"><input type="text" id="name" placeholder="npr. latica" maxlength="32" autocomplete="off"><button id="claim">Zauzmi</button></div>
<div class="msg muted" id="nameMsg">Izaberi čitljivo ime umesto ID-ja. Ko prvi zauzme, njegovo je.</div></div>

<div class="card"><h2>Sopstveni domen</h2>
<div class="muted" style="font-size:14px;margin:-6px 0 10px">Sajt na tvom domenu (npr. www.mojafirma.rs), sa sertifikatom za https koji se pravi sam. Domen se kupuje kod registra; ovde ga samo povezuješ.</div>
<div id="dmForm"><div class="row" style="gap:10px"><input type="text" id="dmIn" placeholder="www.mojafirma.rs" autocomplete="off" spellcheck="false" style="flex:1"><button id="dmGo">Poveži</button></div></div>
<label class="row" style="margin-top:8px"><input type="checkbox" id="dmRedir"> Adresu na kapiji preusmeri na moj domen (posetioci i Google vide samo domen)</label>
<div id="dmState"></div>
<div class="msg" id="dmMsg"></div></div>

<div class="card"><h2>Pristup sajtu</h2>
<label class="row"><input type="checkbox" id="prOn"> Privatan sajt: posetioci upisuju lozinku</label>
<div id="prBox" hidden style="margin-top:10px"><div class="row" style="gap:10px"><input type="password" id="prPw" autocomplete="new-password" placeholder="Nova lozinka (bar 6 znakova)" style="flex:1"><button id="prSave">Sačuvaj i objavi</button></div></div>
<div id="alBox" hidden style="margin-top:12px"><div class="autorow"><span>Link za ulaz bez lozinke, važi</span><select id="alDays"><option value="1">1 dan</option><option value="7" selected>7 dana</option><option value="30">30 dana</option><option value="90">90 dana</option></select><button id="alMake" class="ghost sm">Napravi link</button><button id="alRevoke" class="danger sm">Poništi sve linkove</button></div><div id="alInfo" class="autorow" hidden></div></div>
<div class="muted" style="font-size:14px;margin-top:8px">Kapija pita za lozinku i pamti posetioca 30 dana. Lozinka ostaje samo kod tebe (na kapiju ide samo njen otisak), a privatan sajt se ne kopira kod komšija. Nova lozinka odjavljuje sve.</div>
<div class="msg" id="prMsg"></div></div>

<div class="card" id="histCard" hidden><h2>Istorija objava</h2>
<div class="muted" style="font-size:14px;margin:-6px 0 12px">Poslednjih 20 objava čuva se na ovom računaru. Staru verziju možeš da pogledaš ili da je ponovo objaviš.</div>
<div id="histList"></div></div>

<div class="grid">
<div class="card"><h2>Kapija</h2><div id="gw"></div><div class="muted" id="gwErr"></div>
<div id="lanBox" hidden style="margin-top:12px"><label class="row"><input type="checkbox" id="lanOn"> Dostupno u kućnoj mreži (telefon i drugi računari na istom WiFi-ju)</label>
<div class="row" id="lanIpRow" hidden style="margin-top:6px"><span class="muted" style="font-size:13px;white-space:nowrap">Adresa računara:</span><select id="lanIp" style="max-width:220px"></select></div>
<div class="muted" id="lanInfo" style="font-size:13px;margin-top:4px"></div></div>
<details id="gwAdv" style="margin-top:12px"><summary class="muted" id="gwAdvSum">Napredno: druga kapija</summary>
<div class="row" style="margin-top:10px"><input type="text" id="gwIn" placeholder="https://domen.rs ili http://192.168.1.10:8080"><button id="gwSave" class="ghost">Poveži</button></div>
<div class="row" style="margin-top:8px"><button id="gwReset" class="x" hidden>Vrati podrazumevanu kapiju</button></div>
<div class="muted hint" id="gwAdvHint" hidden>Ovo menjaj samo ako znaš šta radiš. Ime sajta važi na kapiji na kojoj je zauzeto.</div></details>
<div class="msg" id="gwMsg"></div></div>
<div class="card"><h2>Komšije</h2>
<label class="row"><input type="checkbox" id="rep"> Čuvaj kopije tuđih sajtova</label>
<div class="row" style="margin-top:10px"><span class="muted">Prostor (MB)</span><input type="number" id="mb" min="10" style="max-width:120px"><button id="save">Sačuvaj</button></div>
<div style="margin-top:14px;border-top:1px solid var(--line);padding-top:12px"><div class="muted" style="font-size:14px;margin-bottom:6px">Grad za mapu mreže (nije obavezno)</div>
<div class="row"><select id="city"><option value="">— ne prikazuj na mapi —</option></select><button id="cityGeo" class="ghost">Po lokaciji</button></div>
<div class="hint" id="cityMsg">Na mapi se vidi samo grad, bez imena i adrese.</div></div>
<div style="margin-top:12px"><span class="stat" id="repCount">0</span> <span class="muted">sajtova čuvaš za druge</span><ul id="repList"></ul></div></div>
</div>

<div class="card"><h2>Rezervna kopija</h2>
<div id="bkInfo" style="font-size:14px"></div>
<div class="grid" style="gap:10px;margin-top:10px"><input type="password" id="bkPass" placeholder="Lozinka za kopiju (bar 8 znakova)" autocomplete="new-password"><input type="password" id="bkPass2" placeholder="Ponovi lozinku" autocomplete="new-password"></div>
<div class="row" style="margin-top:10px"><button id="bkMake">Preuzmi rezervnu kopiju</button></div>
<div class="msg" id="bkMsg"></div>
<div class="muted hint">Kopija sadrži ključ tvog sajta (vlasništvo nad imenom), podatke, poruke, podešavanja i poslednju objavljenu verziju. Bez ključa niko, pa ni ti, ne može ponovo da objavi sajt pod ovim imenom. Čuvaj kopiju i lozinku van ovog računara, jer se zaboravljena lozinka ne može vratiti.</div>
<details style="margin-top:12px"><summary class="muted">Vrati iz rezervne kopije</summary>
<div class="sub" style="margin-top:10px"><input type="file" id="rsFile" accept=".moba">
<input type="password" id="rsPass" placeholder="Lozinka kopije" style="margin-top:10px" autocomplete="off">
<div class="row" style="margin-top:10px"><button id="rsGo" class="ghost">Vrati</button></div>
<div class="msg" id="rsMsg"></div>
<div class="muted hint">Trenutni podaci na ovom računaru se ne brišu: ostaju sačuvani u folderu „node-pre-restore-…“. Moba se posle vraćanja sama ponovo pokreće.</div></div></details></div>

<div class="card"><h2>Dnevnik</h2><div class="log" id="log"></div></div>
</section>
<section id="t-stats" hidden>
<div class="card"><div style="display:flex;gap:10px;align-items:center"><h2 style="margin:0">Posete u poslednjih 30 dana</h2><button id="stReload" class="ghost sm" style="margin-left:auto">Osveži</button></div>
<div class="muted" style="font-size:14px;margin-top:6px">Broje se prikazane stranice, bez robota pretraživača. Kapija ne pamti adrese, kolačiće ni bilo šta o posetiocu; od stranice sa koje je neko došao pamti se samo domen.</div>
<div class="msg" id="stMsg"></div>
<div class="tiles" id="stTiles"></div><div class="chart" id="stChart"></div></div>
<div class="grid2" style="margin-bottom:18px"><div class="card"><h2>Najčitanije stranice</h2><ul class="kv" id="stPages"></ul></div><div class="card"><h2>Odakle dolaze</h2><ul class="kv" id="stRefs"></ul></div></div>
<div class="card"><h2>Stranice koje ne postoje</h2><div class="muted" style="font-size:14px;margin:-6px 0 10px">Posetioci su tražili ove adrese i dobili grešku 404. Najčešće je to pokvaren link na tvom ili na tuđem sajtu.</div><ul class="kv" id="stMiss"></ul></div>
<div class="card"><h2>Kopije kod komšija</h2><div class="muted" style="font-size:14px;margin:-6px 0 10px" id="stCopySum"></div><div id="stCopies"></div>
<div class="autorow" style="margin-top:12px"><span>Najmanje kopija na mreži</span><select id="cpGoal"><option value="0">bez cilja</option><option value="2">2</option><option value="3">3</option><option value="4">4</option><option value="5">5</option></select></div>
<div class="muted" style="font-size:13px;margin-top:6px" id="cpGoalInfo">Dok sajt ima manje kopija od cilja, kapija ga nudi komšijama prvog, a komšija bez slobodnog mesta mu ustupa mesto kopije sajta koji ima više kopija nego što mu treba.</div><div id="cpMsg" class="msg"></div></div>
</section>

<section id="t-data" hidden>
<div class="card"><h2>Predlozi sa sajta</h2>
<div class="row" style="justify-content:space-between"><span class="muted" id="scanHint" style="font-size:14px"></span><button id="scanBtn" class="ghost">Pregledaj sajt ponovo</button></div>
<div id="scanForms"></div><div id="scanColls"></div><div id="scanWarn"></div></div>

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
 <div class="muted" style="font-size:13px;margin:4px 0 8px">Nalepi ovaj blok na stranu gde želiš podatke, pa ga oblikuj po želji. Moba ga posle sama prepozna.</div>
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
<div class="row" style="justify-content:space-between"><span class="muted" id="msgHint"></span><span class="row"><a href="/api/messages.csv" class="muted" style="font-size:14px">Izvoz u Excel (CSV)</a><button id="readAll" class="ghost">Označi sve kao pročitano</button></span></div>
<div id="msgs"></div>
<details style="margin-top:12px"><summary class="muted">Kako da dodam formu na sajt?</summary>
<pre class="log" id="helpForm" style="background:#faf7f2;padding:10px;border-radius:8px">&lt;form action="_forms/kontakt" method="post"&gt;
  &lt;input name="ime" required&gt;
  &lt;input name="email" type="email"&gt;
  &lt;textarea name="poruka"&gt;&lt;/textarea&gt;
  &lt;input name="_gotcha" style="display:none" tabindex="-1" autocomplete="off"&gt;
  &lt;input type="hidden" name="_next" value="/hvala.html"&gt;
  &lt;button&gt;Pošalji&lt;/button&gt;
&lt;/form&gt;</pre>
<div class="muted" style="font-size:13px">„kontakt“ je ime forme (može ih biti više). <code>_gotcha</code> hvata botove, <code>_next</code> je opciona strana posle slanja. Poruke se šifruju tvojim ključem: kapija ne može da ih pročita, a čuva ih dok ti ne budeš online.</div></details></div>

<div class="card"><h2>Obaveštenje mejlom</h2>
<label class="row"><input type="checkbox" id="mOn"> Pošalji mi mejl kad stigne nova poruka</label>
<div class="grid" style="margin-top:10px;gap:10px">
<input type="text" id="mHost" placeholder="SMTP server, npr. smtp.gmail.com"><input type="number" id="mPort" placeholder="Port (587)">
<input type="text" id="mUser" placeholder="Korisnik (tvoj mejl)"><input type="password" id="mPass" placeholder="Lozinka aplikacije" autocomplete="new-password">
<input type="text" id="mTo" placeholder="Šalji na adresu" style="grid-column:1/-1"></div>
<div class="row" style="margin-top:10px"><button id="mSave">Sačuvaj</button><button id="mTest" class="ghost">Pošalji probni mejl</button></div>
<div class="msg" id="mMsg"></div>
<div class="muted" style="font-size:13px;margin-top:6px">Za Gmail: smtp.gmail.com, port 587, a umesto obične lozinke napravi „App password“ u Google nalogu. Lozinka se čuva samo na ovom računaru.</div></div>

</section>
</main>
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
 const mx=items[0].n||1;items.forEach(i=>{const li=document.createElement('li');const r=document.createElement('div');r.className='r';const k=document.createElement('span');k.className='k';k.textContent=i.k==='…'?T('(ostalo)','(other)'):i.k;k.title=i.k;
 const v=document.createElement('span');v.className='v';v.textContent=i.n;r.append(k,v);const b=document.createElement('div');b.className='b';b.style.width=Math.max(2,i.n/mx*100)+'%';li.append(r,b);el.appendChild(li)})}
function drawChart(days){const el=$('stChart');el.textContent='';const W=600,H=150,P=22,n=days.length,bw=W/n,mx=Math.max(1,...days.map(d=>d.views));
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
  const tiles=$('stTiles');tiles.textContent='';[[sum,T('poseta za 30 dana','visits in 30 days')],[today,T('danas','today')],[fmtB(by),T('preneto za 30 dana','transferred in 30 days')],[nf,T('grešaka 404','404 errors')]].forEach(t=>{const d=document.createElement('div');d.className='tile';const a=document.createElement('div');a.className='n';a.textContent=t[0];const b=document.createElement('div');b.className='l';b.textContent=t[1];d.append(a,b);tiles.appendChild(d)});
  drawChart(days);
  kvList($('stPages'),r.pages,T('Još nema poseta.','No visits yet.'));kvList($('stRefs'),r.refs,T('Svi su došli direktno ili sa pretrage bez domena.','Everyone came directly or without a referring site.'));kvList($('stMiss'),r.missing,T('Nema. Svi linkovi koje su posetioci otvorili rade.','None. Every link visitors opened works.'));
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

function showTab(t){if(!['home','stats','data','msgs'].includes(t))t='home';if(t==='stats')loadStats();
 document.querySelectorAll('#nav button').forEach(b=>b.classList.toggle('on',b.dataset.t===t));
 ['home','stats','data','msgs'].forEach(x=>{$('t-'+x).hidden=x!==t});
 try{history.replaceState(null,'','#'+t)}catch(e){}}
document.querySelectorAll('#nav button').forEach(b=>b.onclick=()=>showTab(b.dataset.t));
showTab(location.hash.slice(1));
window.addEventListener('hashchange',()=>showTab(location.hash.slice(1)));

function post(u,b){return fetch(u,{method:'POST',headers:{'Content-Type':'application/json','X-Moba-Panel':'1'},body:JSON.stringify(b)}).then(async r=>{if(!r.ok)throw new Error((await r.text()).trim());return r.json()})}
let dirTouched=false,gwTouched=false,mailTouched=false;
document.addEventListener('input',e=>{if(e.target.id==='gwIn')gwTouched=true;if(['mOn','mHost','mPort','mUser','mPass','mTo'].includes(e.target.id))mailTouched=true});$('dir').addEventListener('input',()=>dirTouched=true);
let mbTouched=false;$('mb').addEventListener('input',()=>mbTouched=true);
function txt(el,s){el.textContent=s}
let CITIES=[],cityLoaded=false;
async function loadCities(){try{CITIES=await (await fetch('/api/cities')).json();const sel=$('city');const nm=c=>(LANG==='en'&&c.en)||c.name;CITIES.slice().sort((a,b)=>nm(a).localeCompare(nm(b),LANG==='en'?'en':'sr')).forEach(c=>{const o=document.createElement('option');o.value=c.id;o.textContent=nm(c);sel.appendChild(o)})}catch(e){}}
async function saveCity(v){const m=$('cityMsg');try{await post('/api/settings',{city:v});txt(m,v?'Sačuvano. Tvoj grad je na mapi mreže.':'Sačuvano. Nisi na mapi.')}catch(e){txt(m,e.message)}}
$('city').onchange=()=>saveCity($('city').value);
$('cityGeo').onclick=()=>{const m=$('cityMsg');if(!navigator.geolocation||!CITIES.length){txt(m,'Lokacija nije dostupna. Izaberi grad sa spiska.');return}txt(m,'Tražim lokaciju…');
 navigator.geolocation.getCurrentPosition(p=>{let best=null,bd=1e9;const k=Math.cos(p.coords.latitude*Math.PI/180);CITIES.forEach(c=>{const d=Math.hypot((c.lon-p.coords.longitude)*k,c.lat-p.coords.latitude);if(d<bd){bd=d;best=c}});
  if(best&&bd<1.2){$('city').value=best.id;saveCity(best.id)}else txt(m,'Nema grada sa spiska u tvojoj blizini. Izaberi najbliži ručno.')},()=>txt(m,'Lokacija nije dozvoljena ili nije dostupna. Izaberi grad sa spiska.'),{timeout:10000,maximumAge:600000})};
async function refresh(){
 try{const s=await (await fetch('/api/status')).json();
 txt($('sub'),'identitet '+s.site+' · v'+s.version);
 const u=$('url');u.textContent='';
 if(s.url){const a=document.createElement('a');a.href=s.url;a.target='_blank';a.textContent=s.url;u.appendChild(a)}else txt(u,'Adresa će se pojaviti kad se poveže sa kapijom');
 txt($('ownInfo'),s.own?('Objavljeno '+new Date(s.own.version/1e6).toLocaleString('sr-Latn-RS')+' · '+s.own.files+' fajlova · '+s.own.kb+' KB'):(s.settings.unpublished?'Sajt je uklonjen sa mreže. Objavi ga ponovo kad želiš da se vrati.':'Još nisi objavio sajt.'));$('unpubRow').hidden=!s.own;
 {const ai=$('activeInfo');ai.hidden=!s.settings.active_dir||!s.own;if(!ai.hidden)txt(ai,T('Na mreži je vraćena starija verzija iz istorije. Fajlovi u folderu nisu menjani; kad klikneš „Objavi“, ponovo se objavljuje folder.','An older version from the history is live. The files in your folder were not changed; when you click “Publish”, the folder is published again.'));
 {const a=s.settings.auto||{},sel=$('autoSel');if(document.activeElement!==sel)sel.value=String(s.settings.auto_publish||0);const ai2=$('autoInfo');ai2.className=(a.status==='skipped'||a.status==='error')?'err':'muted';
  txt(ai2,!s.settings.auto_publish?'':a.status==='waiting'?T('Izmena primećena, objavljujem uskoro…','Change noticed, publishing shortly…'):a.status==='skipped'?T('Nije objavljeno: provera je našla greške ('+a.errors+'). Popravi ih (Proveri sajt) ili objavi ručno.','Not published: the check found errors ('+a.errors+'). Fix them (Check site) or publish by hand.'):a.status==='error'?T('Nije objavljeno: ','Not published: ')+a.msg:a.last?T('Poslednja automatska objava: ','Last automatic publication: ')+new Date(a.last*1000).toLocaleTimeString(LANG==='en'?'en-GB':'sr-Latn-RS'):T('Moba prati folder i objavljuje posle izmene. Sa greškama u proveri ne objavljuje.','Moba watches the folder and publishes after a change. With check errors it does not publish.'))}
 {const d=s.settings.domain;const k=JSON.stringify(d||null);if(k!==window._dmk){window._dmk=k;window._dm=d;showDomain(d)}}
 showSch(s.settings.scheduled);showExp(s.settings.expire);if(document.activeElement!==$('optImg'))$('optImg').checked=!!s.settings.optimize_images;$('alBox').hidden=!s.settings.private;{const k=JSON.stringify(s.settings.access_link||null);if(k!==window._alk){window._alk=k;showAL(s.settings.access_link)}}
window._priv=!!s.settings.private;$('prOn').checked=window._priv||!!window._privOpen;$('prBox').hidden=!$('prOn').checked;$('prSave').textContent=window._priv?T('Promeni lozinku','Change password'):T('Sačuvaj i objavi','Save and publish');
 {const pl=s.settings.preview;showPL(pl&&pl.until*1000>Date.now()?pl:null)}
 const hv=s.own?s.own.version:0;if(hv!==window._histV){window._histV=hv;loadHist()}}
 if(!dirTouched&&s.settings.site_dir)$('dir').value=s.settings.site_dir;
 OWN=s.site||OWN;
 if(!nameTouched&&s.settings.name)$('name').value=s.settings.name;
 if(!gwTouched)$('gwIn').value=s.settings.gateway||'';
 {const a=s.account,box=$('accInfo');box.textContent='';box.className='';
  const d=u=>new Date(u*1000).toLocaleDateString('sr-Latn-RS'),left=u=>Math.max(0,Math.ceil((u-Date.now()/1000)/86400)),kon=a&&a.contact?(' Kontakt: '+a.contact):'';
  let t='',cls='muted';
  if(a){
   if(a.state==='blocked'){t='Sajt je uklonjen sa kapije.'+kon;cls='warn'}
   else if(a.state==='pending'){t='Nalog čeka odobrenje operatera kapije. Do tada sajt nije objavljen.'+kon;cls='warn'}
   else if(a.state==='suspended'){t='Period korišćenja je istekao i sajt je ugašen. Javi se operateru da ga produži.'+kon;cls='warn'}
   else if(a.state==='grace'){t='Period je istekao '+d(a.until)+'. Sajt radi još do '+d(a.off_at)+', a onda se gasi ako ga operater ne produži.'+kon;cls='warn'}
   else if(a.exists&&a.status==='trial'){const n=left(a.until);t='Probni period: još '+n+(n===1?' dan':' dana')+' (do '+d(a.until)+'), za sajt do '+a.max_mb+' MB.'+(n<=7?(' Za nastavak se javi operateru.'+kon):'');if(n<=7)cls='warn'}
   else if(a.exists&&a.until){const n=left(a.until);t='Nalog važi do '+d(a.until)+'.'+(n<=7?(' Još '+n+(n===1?' dan.':' dana.')+kon):'');if(n<=7)cls='warn'}
   else if(!a.exists&&a.trial)t='Prvom objavom počinje probni period od '+a.trial_days+' dana, za sajt do '+a.trial_mb+' MB.';
   else if(!a.exists)t='Na ovoj kapiji sajt mora da odobri operater.'+kon;
  }
  if(t){box.hidden=false;box.className=cls==='warn'?'warn':'muted';if(cls==='warn')box.style.marginTop='10px';txt(box,t)}else box.hidden=true}
 {const b=s.brand||{};if(b.product){txt($('prod'),b.product);document.title=b.product}
  if(!b.managed){$('gwAdv').open=true;$('gwAdvSum').hidden=true}
  $('gwAdvHint').hidden=!b.managed;$('gwReset').hidden=!(b.managed&&s.settings.gateway!==b.gateway);
  const sp=$('support');if(b.support){sp.hidden=false;sp.href=b.support}else sp.hidden=true}
 {const b=$('bkInfo');b.textContent='';if(s.settings.last_backup){b.className='ok';b.textContent='✓ Poslednja kopija: '+new Date(s.settings.last_backup*1000).toLocaleString('sr-Latn-RS')}else{b.className='warn';b.style.marginTop='0';b.textContent='Još nemaš rezervnu kopiju. Ako ovaj računar otkaže, gubiš ime sajta i podatke.'}}
 {const u=$('updBox');u.textContent='';if(s.refused||s.latest){u.hidden=false;u.appendChild(mk('b','',s.refused?'Ova verzija Mobe je zastarela. ':('Dostupna je Moba '+s.latest+'. ')));
  u.appendChild(document.createTextNode(s.refused?'Kapija je odbija dok je ne ažuriraš. ':'Tvoja je '+s.version+'. '));
  if(s.download&&/^https?:\/\//.test(s.download)){const a=mk('a','','Preuzmi novu verziju');a.href=s.download;a.target='_blank';u.appendChild(a)}}else u.hidden=true}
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
 }catch(e){txt($('sub'),'Moba ne odgovara')}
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
 const www=/^www\./.test(d.domain),host=d.domain.split('.').length>2?d.domain.split('.')[0]:'@';
 const rows=[];if(d.domain.split('.').length>2)rows.push(['CNAME',host,d.target]);else rows.push(['A','@',d.ips||T('(adresa servera)','(server address)')]);
 rows.push(['TXT','_moba'+(host==='@'?'':'.'+host),d.txt_value]);
 if(www)rows.push(['A','@',(d.ips||T('(adresa servera)','(server address)'))+T('  (nije obavezno: mojafirma.rs bez www preusmerava na www)','  (optional: the domain without www redirects to www)')]);
 rows.forEach(r=>{const tr=document.createElement('tr');r.forEach((c,i)=>{const td=document.createElement('td');if(i===0){td.textContent=c}else{const k=document.createElement('code');k.textContent=c.split('  (')[0];k.title=T('Klikni da kopiraš','Click to copy');k.onclick=()=>navigator.clipboard&&navigator.clipboard.writeText(k.textContent);td.appendChild(k);const rest=c.split('  (')[1];if(rest){const s=document.createElement('div');s.className='muted';s.style.fontSize='12px';s.textContent='('+rest;td.appendChild(s)}}tr.appendChild(td)});t.appendChild(tr)});return t}
function showDomain(d){const box=$('dmState');box.textContent='';const has=d&&d.domain;$('dmForm').hidden=!!has;
 if(!$('dmRedir').matches(':focus'))$('dmRedir').checked=!!(d&&d.redirect);if(!has)return;
 if(d.state==='ok'){const r=document.createElement('div');r.className='dmok';const ok=document.createElement('span');ok.className='pill ok';ok.textContent=T('Povezan','Connected');
  const a=document.createElement('a');a.href=d.url;a.target='_blank';a.rel='noopener';a.textContent=d.url;r.append(ok,a);
  if(d.alt){const s=document.createElement('span');s.className='muted';s.textContent=T('i '+d.alt+' (preusmerava)','and '+d.alt+' (redirects)');r.appendChild(s)}
  const x=document.createElement('button');x.className='danger sm';x.textContent=T('Odveži domen','Disconnect domain');x.onclick=dmRemove;r.appendChild(x);box.appendChild(r);return}
 const h=document.createElement('p');h.style.margin='10px 0 0';h.textContent=T('Domen '+d.domain+' još nije povezan. Kod registra domena (u podešavanjima DNS-a) dodaj ove zapise:','The domain '+d.domain+' is not connected yet. At your domain registrar (DNS settings) add these records:');box.appendChild(h);
 box.appendChild(dnsTable(d));
 const n=document.createElement('div');n.className='muted';n.style.fontSize='13px';n.textContent=T('Ako je domen na Cloudflare-u, zapisi neka budu „DNS only“ (sivi oblak). Promene u DNS-u mogu da traju do sat vremena; Moba proverava sama na 10 minuta.','If the domain is on Cloudflare, make the records “DNS only” (grey cloud). DNS changes can take up to an hour; Moba checks by itself every 10 minutes.');box.appendChild(n);
 if(d.error){const e=document.createElement('div');e.className='err';e.style.marginTop='8px';e.textContent=T('Sada: ','Now: ')+d.error;box.appendChild(e)}
 const r=document.createElement('div');r.className='dmok';const c=document.createElement('button');c.textContent=T('Proveri sada','Check now');
 c.onclick=async()=>{c.disabled=true;const m=$('dmMsg');m.className='msg';txt(m,T('Proveravam…','Checking…'));try{const x=await post('/api/domain',{});txt(m,x.state==='ok'?T('Domen je povezan.','The domain is connected.'):'');showDomain(x)}catch(e){m.className='msg err';txt(m,e.message)}c.disabled=false};
 const x=document.createElement('button');x.className='ghost sm';x.textContent=T('Odustani','Cancel');x.onclick=dmRemove;r.append(c,x);box.appendChild(r)}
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
async function loadHist(){try{const r=await (await fetch('/api/history')).json();const L=$('histList');L.textContent='';const vs=r.versions||[];$('histCard').hidden=!vs.length;
 vs.forEach((v,i)=>{const row=document.createElement('div');row.className='hv';const info=document.createElement('div');
  const w=document.createElement('div');w.className='when';w.textContent=fmtT(v.version);
  if(v.version===r.current){const on=document.createElement('span');on.className='on';on.textContent=T('na mreži','live');w.appendChild(on)}info.appendChild(w);
  const ch=document.createElement('div');ch.className='ch';const c=v.change;const parts=[];
  if(v.restored)parts.push(T('vraćena verzija od ','restored version from ')+fmtT(v.restored));
  if(v.first)parts.push(T('najstarija sačuvana','oldest kept'));else{if(c.added.length)parts.push('+'+c.added.length+T(' novih',' new'));if(c.changed.length)parts.push(c.changed.length+T(' izmenjenih',' changed'));if(c.removed.length)parts.push('−'+c.removed.length+T(' obrisanih',' deleted'));if(!c.added.length&&!c.changed.length&&!c.removed.length&&!v.restored)parts.push(T('bez izmena u fajlovima','no changes in files'))}
  parts.push(v.files+T(' fajlova, ',' files, ')+v.kb+' KB');ch.textContent=parts.join(' · ');info.appendChild(ch);
  const all=[].concat(c.added.map(f=>'+ '+f),c.changed.map(f=>'~ '+f),c.removed.map(f=>'− '+f));
  if(all.length){const d=document.createElement('details');const s=document.createElement('summary');s.textContent=T('Šta se promenilo','What changed');d.appendChild(s);
   const fl=document.createElement('div');fl.className='fl';fl.textContent=all.slice(0,200).join('\n');fl.style.whiteSpace='pre-wrap';d.appendChild(fl);info.appendChild(d)}
  row.appendChild(info);const act=document.createElement('div');act.className='act';
  const pv=document.createElement('button');pv.className='ghost sm';pv.textContent=T('Pogledaj','View');pv.onclick=async()=>{const wn=window.open('about:blank','_blank');try{const x=await post('/api/preview',{version:v.version});if(wn)wn.location=x.url}catch(e){if(wn)wn.close();await modal(e.message,{cancel:false})}};act.appendChild(pv);
  if(v.version!==r.current){const rb=document.createElement('button');rb.className='sm';rb.textContent=T('Vrati ovu','Restore');rb.onclick=async()=>{
   if(!await mAsk(T('Ponovo objaviti verziju od '+fmtT(v.version)+'?\n\nPosetioci će odmah videti tu verziju. Fajlovi u tvom folderu se ne menjaju; sledeći put kad klikneš „Objavi“, objavljuje se opet folder.','Publish the version from '+fmtT(v.version)+' again?\n\nVisitors will see that version right away. The files in your folder are not changed; the next time you click “Publish”, the folder is published again.'),T('Vrati ovu verziju','Restore this version')))return;
   rb.disabled=true;try{const x=await post('/api/history/restore',{version:v.version});const m=$('pubMsg');if(x.warning){m.className='msg err';txt(m,'Kapija nije prihvatila objavu: '+x.warning)}else{m.className='msg';txt(m,T('Vraćena verzija od ','Restored the version from ')+fmtT(v.version)+'.')}}catch(e){await modal(e.message,{cancel:false})}refresh()};act.appendChild(rb)}
  row.appendChild(act);L.appendChild(row)});trIf(L)}catch(e){}}
$('pub').onclick=async()=>{const b=$('pub'),m=$('pubMsg');b.disabled=true;m.className='msg';$('chkOut').textContent='';txt(m,T('Proveravam sajt…','Checking the site…'));
 try{const ck=await runCheck(false).catch(()=>null);if(ck&&(ck.errors||ck.warns)&&!await chkDialog(ck)){txt(m,T('Objava je otkazana. Popravi i klikni Objavi ponovo.','Publishing cancelled. Fix it and click Publish again.'));const o=$('chkOut');o.appendChild(chkBox(ck,true));b.disabled=false;return}
 txt(m,'Pakujem i potpisujem…');const r=await post('/api/publish',{dir:$('dir').value});if(r.warning){m.className='msg err';txt(m,'Kapija nije prihvatila objavu: '+r.warning)}else txt(m,T('Objavljeno: '+r.files+' fajlova.','Published: '+r.files+' files.')+(ck&&ck.tips?T(' Provera ima i preporuke ('+ck.tips+'): klikni „Proveri sajt“.',' The check also has tips ('+ck.tips+'): click “Check site”.'):''));dirTouched=false}catch(e){m.className='msg err';txt(m,e.message)}b.disabled=false;refresh();loadScan()};
$('unpub').onclick=async()=>{const m=$('pubMsg');if(!await mAsk('Ukloniti sajt sa mreže?\n\nSajt više neće moći da se otvori, a kopije na kapiji i kod komšija se brišu. Fajlovi, podaci i ime ostaju kod tebe, i sajt možeš ponovo da objaviš kad god želiš.','Ukloni sajt'))return;
 try{await post('/api/unpublish',{});m.className='msg';txt(m,'Sajt je uklonjen sa mreže.')}catch(e){m.className='msg err';txt(m,e.message)}refresh()};
$('pick').onclick=async()=>{const b=$('pick'),m=$('pubMsg');b.disabled=true;m.className='msg muted';txt(m,'Izaberi folder u prozoru koji se otvorio…');
 try{const r=await post('/api/pickdir',{});if(r.dir){$('dir').value=r.dir;dirTouched=true;m.className='msg'+(r.warning?' err':'');txt(m,r.warning?('Pažnja: '+r.warning):'Folder izabran. Klikni Objavi.')}else txt(m,'')}catch(e){m.className='msg err';txt(m,e.message==='Failed to fetch'?'Moba ne odgovara. Proveri crni prozor (da li je zatvoren ili ispisuje grešku).':e.message)}b.disabled=false};
$('save').onclick=async()=>{await post('/api/settings',{replicate:$('rep').checked,replica_mb:parseInt($('mb').value,10)});mbTouched=false;refresh()};
$('rep').onchange=()=>$('save').onclick();
let nameTouched=false,nameTimer=null;var OWN='';
$('name').addEventListener('input',()=>{nameTouched=true;const v=$('name').value.trim().toLowerCase();const m=$('nameMsg');clearTimeout(nameTimer);
 if(!v){m.className='msg muted';txt(m,'');return}
 nameTimer=setTimeout(async()=>{try{const r=await (await fetch('/api/name?name='+encodeURIComponent(v))).json();
  if(r.name!==$('name').value.trim().toLowerCase())return;
  if(r.site&&r.site===OWN){m.className='msg';txt(m,'✓ „'+r.name+'“ je tvoje trenutno ime');return}
  m.className='msg'+(r.available?'':' err');txt(m,r.available?'✓ „'+r.name+'“ je slobodno':'✗ '+r.reason)}catch(e){m.className='msg err';txt(m,'Kapija nije dostupna')}},350)});
$('claim').onclick=async()=>{const m=$('nameMsg'),b=$('claim');b.disabled=true;
 try{const r=await post('/api/name',{name:$('name').value});m.className='msg';txt(m,'Ime je tvoje: '+r.url);nameTouched=false}catch(e){m.className='msg err';txt(m,e.message)}b.disabled=false;refresh()};
async function loadMsgs(){
 try{const r=await (await fetch('/api/messages')).json();txt($('unread'),r.unread?String(r.unread):'');txt($('navMsgs'),r.unread?String(r.unread):'');
 const box=$('msgs');box.textContent='';txt($('msgHint'),r.messages.length?(r.messages.length+' poruka'):'Još nema poruka.');
 r.messages.slice(0,100).forEach(m=>{const d=document.createElement('div');d.className='m'+(m.read?'':' unread');
  const meta=document.createElement('div');meta.className='meta';const l=document.createElement('span');
  l.textContent=new Date(m.time*1000).toLocaleString('sr-Latn-RS')+' · forma „'+m.form+'“'+(m.page?(' · '+m.page):'');
  const x=document.createElement('button');x.className='x';x.textContent='Obriši';x.onclick=async()=>{await post('/api/messages',{action:'delete',id:m.id});loadMsgs()};
  meta.append(l,x);const dl=document.createElement('dl');
  Object.keys(m.fields).sort().forEach(k=>{const dt=document.createElement('dt');dt.textContent=k;const dd=document.createElement('dd');dd.textContent=m.fields[k].join(', ');dl.append(dt,dd)});
  d.append(meta,dl);box.appendChild(d)});
 }catch(e){}
}
$('lanIp').onchange=()=>$('lanOn').onchange();
$('lanOn').onchange=async()=>{const i=$('lanInfo');i.className='muted';txt(i,'Prebacujem…');
 try{const r=await post('/api/lan',{on:$('lanOn').checked,ip:$('lanIp').value});txt(i,$('lanOn').checked?('Na telefonu otvori '+r.url+'/s/ime-sajta/ — ako Windows pita za dozvolu, izaberi „Private networks“.'):'Kapija je sada vidljiva samo na ovom računaru.')}catch(e){$('lanOn').checked=!$('lanOn').checked;i.className='msg err';txt(i,e.message)}refresh()};
$('gwReset').onclick=async()=>{const m=$('gwMsg');try{await post('/api/gateway',{gateway:''});m.className='msg';txt(m,'Vraćam podrazumevanu kapiju…');gwTouched=false}catch(e){m.className='msg err';txt(m,e.message)}refresh()};
$('gwSave').onclick=async()=>{const m=$('gwMsg');try{await post('/api/gateway',{gateway:$('gwIn').value});m.className='msg';txt(m,'Povezujem se na novu kapiju…');gwTouched=false}catch(e){m.className='msg err';txt(m,e.message)}refresh()};
function mailBody(test){return{enabled:$('mOn').checked,host:$('mHost').value,port:parseInt($('mPort').value,10)||0,user:$('mUser').value,pass:$('mPass').value,to:$('mTo').value,test}}
async function mailSend(test){const m=$('mMsg');m.className='msg muted';txt(m,test?'Šaljem probni mejl…':'Čuvam…');
 try{await post('/api/mail',mailBody(test));m.className='msg';txt(m,test?'Probni mejl je poslat. Proveri sanduče.':'Sačuvano.');$('mPass').value='';mailTouched=false}catch(e){m.className='msg err';txt(m,e.message)}refresh()}
$('mSave').onclick=()=>mailSend(false);$('mTest').onclick=()=>mailSend(true);
let curColl=null,collMeta={},editId='';
const modeTxt={public:'Javno: uređuješ ti, a svi vide na adresi _data/',private:'Privatno: posetioci dodaju preko _data/',moderated:'Uz odobrenje: posetioci dodaju preko _data/'};
async function loadColls(){
 let r;try{r=await (await fetch('/api/data')).json()}catch(e){return}
 const box=$('colls');box.textContent='';collMeta={};let tot=0;
 r.collections.forEach(c=>{collMeta[c.name]=c;tot+=c.new+c.pending;const b=document.createElement('button');b.className='tab'+(c.name===curColl?' on':'');
  b.textContent=c.name+' ('+c.count+')';if(c.new||c.pending){const s=document.createElement('span');s.className='badge';s.textContent=String(c.new||c.pending);b.appendChild(s)}
  b.onclick=()=>openColl(c.name);box.appendChild(b)});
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
async function openColl(name){curColl=name;editId='';const c=collMeta[name];if(!c)return;$('collView').hidden=false;$('newColl').hidden=true;
 txt($('cvInfo'),modeTxt[c.mode]+name+(c.mode==='private'?' (nikad se ne objavljuje)':''));$('cvCsv').href='/api/data/'+encodeURIComponent(name)+'.csv';
 const r=await (await fetch('/api/data/'+encodeURIComponent(name))).json();const recs=r.records||[];const fields=fieldsOf(c,recs);
 const ed=$('edFields');ed.textContent='';
 {fields.forEach(f=>{const i=document.createElement(/opis|poruk|tekst|napomen/i.test(f)?'textarea':'input');i.placeholder=f;i.dataset.f=f;if(i.tagName==='TEXTAREA')i.rows=2;ed.appendChild(i)})}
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
function isLong(f){return /opis|poruk|tekst|napomen|komentar|description|message|text|note|comment/i.test(f)}
function snippetFor(c){const n=c.name,f=c.fields||[];let out='';const EN=typeof LANG!=='undefined'&&LANG==='en';
 if(c.mode!=='private'){
  out+='<!-- '+n+': '+(EN?'display':'prikaz')+' -->\n<div id="'+n+'"></div>\n<script>\nfetch(\'_data/'+n+'\').then(r => r.json()).then(items => {\n  const box = document.getElementById(\''+n+'\');\n  items.forEach(it => {\n    const d = document.createElement(\'div\');\n    d.className = \''+n+(EN?'-item':'-stavka')+'\';\n';
  f.forEach((x,i)=>{const v='it[\''+x+'\']';
   if(isImg(x))out+='    if ('+v+') { const img = document.createElement(\'img\'); img.src = '+v+'; img.alt = \'\'; d.appendChild(img); }\n';
   else out+='\n    const e'+i+' = document.createElement(\''+(i===0?'h3':'div')+'\');\n    e'+i+'.className = \''+x.replace(/ /g,'-')+'\';\n    e'+i+'.textContent = '+v+' || \'\';\n    d.appendChild(e'+i+');\n'});
  out+='    box.appendChild(d);\n  });\n});\n<'+'/script>\n';}
 if(c.mode!=='public'){if(out)out+='\n';
  out+='<!-- '+n+': '+(EN?'form for visitors'+(c.mode==='moderated'?' (shown after you approve)':''):'forma za posetioce'+(c.mode==='moderated'?' (prikazuje se tek kad odobriš)':''))+' -->\n<form action="_data/'+n+'" method="post">\n';
  f.forEach(x=>{out+=isLong(x)?'  <textarea name="'+x+'" placeholder="'+x+'"></textarea>\n':'  <input name="'+x+'" placeholder="'+x+'">\n'});
  out+='  <input name="_gotcha" style="display:none" tabindex="-1" autocomplete="off">\n  <button>'+(EN?'Send':'Pošalji')+'</button>\n</form>\n'}
 return out}
function showSnippet(name){const c=collMeta[name];if(!c)return;txt($('snipTitle'),'HTML za sajt: '+name);$('snipCode').textContent=snippetFor(c);$('snipBox').hidden=false;$('snipBox').scrollIntoView({behavior:'smooth',block:'nearest'})}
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
   let n=0,down=false;const t=setInterval(async()=>{n++;try{const x=await fetch('/api/status');if(x.ok&&(down||n>8)){clearInterval(t);location.reload()}}catch(e){down=true}if(n>60)clearInterval(t)},1000)}
  catch(e){m.className='msg err';txt(m,e.message);$('rsGo').disabled=false}};fr.readAsDataURL(f)};
$('readAll').onclick=async()=>{await post('/api/messages',{action:'read_all'});loadMsgs()};
let lastUnread=-1;
refresh();loadMsgs();setInterval(async()=>{await refresh();try{const s=await (await fetch('/api/status')).json();if(s.unread!==lastUnread){lastUnread=s.unread;loadMsgs()}}catch(e){}},3000);
</script>` + pwToggleJS + `</body></html>`
