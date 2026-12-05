package main

import (
	"bufio"
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Node runs on your own computer: it serves your site through the tunnel,
// keeps replicas of neighbours' sites, and offers a local control panel.

type Settings struct {
	// Redirects (0.25.0): old address → page of the site, published in the signed manifest
	Redirects        map[string]string `json:"redirects,omitempty"`
	SiteDir          string            `json:"site_dir"`
	GBuilderPrevDir  string            `json:"graditelj_prethodni,omitempty"` // 0.31.0: the site folder before the builder's
	Name             string            `json:"name"`
	Replicate        bool              `json:"replicate"`
	ReplicaMB        int64             `json:"replica_mb"`
	ReplicaMax       int               `json:"replica_max"`
	LastPublished    int64             `json:"last_published"`
	LastBackup       int64             `json:"last_backup,omitempty"`
	Gateway          string            `json:"gateway"`
	GatewayCustom    bool              `json:"gateway_custom,omitempty"`     // the user chose another gateway under "Napredno"
	Unpublished      bool              `json:"unpublished,omitempty"`        // the owner took the site off the network
	City             string            `json:"city,omitempty"`               // shown on the public map of the network; "" = not shown
	NoAutoUpdate     bool              `json:"no_auto_update,omitempty"`     // 0.26.0: the computer's Moba updates itself unless turned off (first site)
	NoOptimizeImages bool              `json:"no_optimize_images,omitempty"` // image optimization is on unless the owner turns it off
	DomainAlert      string            `json:"domain_alert,omitempty"`       // the domain problem already reported
	BookingCals      []BookingCal      `json:"booking_cals,omitempty"`
	Biz              *BizSettings      `json:"biz,omitempty"`          // Business Studio: rules for messages and orders
	Forms            []FormDef         `json:"forms,omitempty"`        // made in the form editor
	Auth             *PanelAuth        `json:"auth,omitempty"`         // the panel login (only the hash)
	TourDone         bool              `json:"tour_done,omitempty"`    // the first-run guide was finished or skipped
	CopyGoal         int               `json:"copy_goal,omitempty"`    // at least this many copies at neighbours
	Expire           int64             `json:"expire,omitempty"`       // the site goes off the network at this time
	AccessLink       *PreviewLink      `json:"access_link,omitempty"`  // last entry link of a private site
	Domain           *DomainInfo       `json:"domain,omitempty"`       // own domain (www.mojafirma.rs)
	SEOBiz           SEOBiz            `json:"seo_biz,omitempty"`      // 0.16.0: the business for Google (LocalBusiness on the home page)
	Private          *Access           `json:"private,omitempty"`      // the site needs a password (hash only)
	Scheduled        *SchedInfo        `json:"scheduled,omitempty"`    // a version waiting on the gateway
	Preview          *PreviewLink      `json:"preview,omitempty"`      // the current preview link, if any
	AutoPublish      int               `json:"auto_publish,omitempty"` // seconds after the last change in the folder; 0 = off
	ActiveDir        string            `json:"active_dir,omitempty"`   // an older version restored from the history (until the next publish from the folder)
	Lang             string            `json:"lang,omitempty"`         // jezik panela: "sr" ili "en"
	LanGateway       bool              `json:"lan_gateway"`
	LanIP            string            `json:"lan_ip,omitempty"`
	FormLinks        map[string]string `json:"form_links,omitempty"` // "page.html#2" → "_forms/kontakt" | "_data/porudzbine"
	Mail             MailSettings      `json:"mail"`
}

type Node struct {
	// inboxBusy (0.23.0): IDs of messages being handled right now. The gateway
	// may send a message again while the first copy is still being saved; the
	// second copy is dropped unconfirmed (the first one confirms it).
	inboxBusy sync.Map
	primary   *Node    // another site of this Moba (0.13.33): the first site, which holds the panel; nil for the first
	sites     *siteSet // the first site only: every site of this Moba
	muxOnce   sync.Once
	muxH      *http.ServeMux
	id        *Identity
	inbox     *ecdh.PrivateKey
	msgs      *MessageStore
	auth      *authState
	bookings  *BookingStore
	data      *DataStore
	dataDir   string
	store     *Store
	hist      *History
	preview   *previewServer
	// recovery copy on the gateway (recovery_node.go)
	recMu        sync.Mutex
	recPending   []byte
	recPendingAt time.Time
	recPendMode  string    // "" = one key, "delovi" = three parts (0.13.24)
	recPendParts [3][]byte // the parts of recPending, for "delovi"
	noRestart    bool      // selftest: a restore does not restart the program
	restartErr   string    // the restart after a restore failed
	// OnMessage is called for every new form submission (tray notification).
	OnMessage func(Submission)
	// OnAlert is called for problems the owner should know about (tray notification).
	OnAlert func(title, msg string)
	// Local is the test gateway started by a double-click (nil otherwise).
	Local  *LocalGateway
	client *http.Client

	mu             sync.Mutex
	settings       Settings
	republishTimer *time.Timer
	latest         string // newer Moba release announced by the gateway
	download       string
	refused        bool         // the gateway refused this (outdated) version
	account        *AccountInfo // what the gateway says about our account
	auto           autoState
	lastUpload     int64     // bytes sent in the last publication
	publishWarn    string    // why the gateway refused the last publish ("" = accepted)
	siblingAt      time.Time // last try to join the first site's account (0.13.38)
	siblingErr     string    // its last error, logged once
	replMu         sync.Mutex
	fc             *frameConn
	connected      bool
	publicURL      string
	lastErr        string
	log            []string
}

type nodeConfig struct {
	dataDir, gateway, panel string
	gatewayExplicit         bool // -gateway was given on the command line
	replicate               bool
	maxSiteMB               int64
	primary                 *Node // another site of the same Moba
}

func newNode(cfg nodeConfig) (*Node, error) {
	restored, err := applyPendingRestore(cfg.dataDir)
	if err != nil {
		return nil, err
	}
	id, err := loadOrCreateIdentity(cfg.dataDir)
	if err != nil {
		return nil, err
	}
	st, err := openStore(filepath.Join(cfg.dataDir, "store"), cfg.maxSiteMB<<20)
	if err != nil {
		return nil, err
	}
	ik, err := loadOrCreateInboxKey(cfg.dataDir)
	if err != nil {
		return nil, err
	}
	// a restored backup carries the last published version of the site
	ownFile := filepath.Join(cfg.dataDir, ownSiteFile)
	if raw, err := os.ReadFile(ownFile); err == nil {
		if _, err := st.Put(raw); err == nil || errors.Is(err, errStale) {
			os.Remove(ownFile)
		}
	}
	n := &Node{id: id, inbox: ik, msgs: openMessages(cfg.dataDir), auth: openAuthState(cfg.dataDir), bookings: openBookingStore(cfg.dataDir), data: openData(cfg.dataDir), dataDir: cfg.dataDir, store: st, hist: openHistory(cfg.dataDir),
		client: &http.Client{Timeout: 5 * time.Minute}}
	n.settings = Settings{Replicate: cfg.replicate, ReplicaMB: 500, ReplicaMax: 20}
	if !loadJSON(filepath.Join(cfg.dataDir, "settings.json"), &n.settings) { // damaged: kept, not written over
		n.settings = Settings{Replicate: cfg.replicate, ReplicaMB: 500, ReplicaMax: 20}
	}
	switch {
	case cfg.gatewayExplicit:
		n.settings.Gateway = trimSlash(cfg.gateway)
		n.saveSettings()
	case brand.Gateway != "" && !n.settings.GatewayCustom:
		// managed copy: always follow the built-in gateway (also after it changes)
		if n.settings.Gateway != brand.Gateway {
			n.settings.Gateway = brand.Gateway
			n.saveSettings()
		}
	case n.settings.Gateway == "":
		n.settings.Gateway = trimSlash(cfg.gateway)
		n.saveSettings()
	}
	if cfg.primary != nil {
		// another site of this Moba: the computer offers space to neighbours once,
		// through the first site; the panel language is the computer's
		n.primary = cfg.primary
		n.settings.Replicate = false
		cfg.primary.mu.Lock()
		n.settings.Lang = cfg.primary.settings.Lang
		cfg.primary.mu.Unlock()
	}
	if restored {
		n.logf("vraćeno iz rezervne kopije: %s", id.SiteID())
	}
	return n, nil
}

// mux: the panel routes of this site, made once.
func (n *Node) mux() *http.ServeMux {
	n.muxOnce.Do(func() { n.muxH = n.panelMux() })
	return n.muxH
}

func trimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func (n *Node) saveSettings() {
	if err := n.saveSettingsErr(); err != nil {
		log.Printf("podešavanja nisu sačuvana: %v", err)
	}
}

// saveSettingsErr: the same, for a change that must fail whole when it is not saved.
func (n *Node) saveSettingsErr() error {
	return writeJSONFile(filepath.Join(n.dataDir, "settings.json"), n.settings)
}

func (n *Node) logf(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	log.Print(msg)
	n.mu.Lock()
	n.log = append(n.log, time.Now().Format("15:04:05")+"  "+msg)
	if len(n.log) > 50 {
		n.log = n.log[len(n.log)-50:]
	}
	n.mu.Unlock()
}

func runNode(cfg nodeConfig) error {
	n, err := newNode(cfg)
	if err != nil {
		return err
	}
	return n.Run(cfg.panel)
}

func (n *Node) Run(panel string) error {
	if n.settings.Lang != "" {
		setUILang(n.settings.Lang)
	} else if brand.Lang == "en" {
		setUILang("en")
	}
	n.start()
	if n.sites != nil {
		n.sites.mu.Lock()
		n.sites.started = true
		n.sites.mu.Unlock()
	}
	for _, x := range n.sites.others() {
		x.start()
	}
	return n.servePanel(panel)
}

// start: the work of one site in the background (connection, copies,
// automatic publishing, scheduled publishing, recovery key).
func (n *Node) start() {
	n.logf("identitet: %s, kapija: %s", n.id.SiteID(), n.gw())
	go n.tunnelLoop()
	go n.replicationLoop()
	go n.autoPublishLoop()
	go n.scheduleLoop()
	go n.recoveryLoop()
}

// gw is the current gateway address (it can be changed from the panel).
func (n *Node) gw() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.settings.Gateway
}

// SetGateway switches to another gateway without a restart.
func (n *Node) SetGateway(addr string) error {
	addr = trimSlash(strings.TrimSpace(addr))
	if addr == "" && brand.Gateway != "" {
		addr = brand.Gateway // empty = back to the built-in gateway
	}
	u, err := url.Parse(addr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
		return errors.New("adresa kapije mora biti oblika https://domen.rs ili http://192.168.1.10:8080")
	}
	n.mu.Lock()
	custom := brand.Gateway != "" && addr != brand.Gateway
	if n.settings.Gateway == addr && n.settings.GatewayCustom == custom {
		n.mu.Unlock()
		return nil
	}
	n.settings.Gateway = addr
	n.settings.GatewayCustom = custom
	n.saveSettings()
	fc := n.fc
	n.publicURL = ""
	n.mu.Unlock()
	n.logf("nova kapija: %s", addr)
	if fc != nil {
		fc.Close() // tunnelLoop reconnects to the new address
	}
	return nil
}

// ---------- publishing ----------

// sourceDir: the site folder, or — if it no longer exists (e.g. a backup was
// restored on another computer) — the files of the last published version.
func (n *Node) sourceDir() (string, bool) {
	n.mu.Lock()
	dir := n.settings.SiteDir
	if n.settings.ActiveDir != "" {
		dir = n.settings.ActiveDir
	}
	n.mu.Unlock()
	if dir != "" {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir, true
		}
	}
	if st := n.store.Get(n.id.SiteID()); st != nil {
		return filepath.Join(st.Dir, "files"), false
	}
	return "", false
}

func (n *Node) Publish(dir string) (*Manifest, error) {
	return n.publish(dir, true)
}

func (n *Node) publish(dir string, remember bool) (*Manifest, error) {
	return n.publishFrom(dir, remember, 0)
}

// publishFrom: restoredFrom ≠ 0 when an older version from the history is
// published again (shown as such in the history list).
func (n *Node) publishFrom(dir string, remember bool, restoredFrom int64) (*Manifest, error) {
	publishing.Add(1) // an update waits until the publish is done
	defer publishing.Add(-1)
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	// 0.31.0: the builder's site: the pages are made again (prices from the Data, the hours…)
	if restoredFrom == 0 && filepath.Clean(abs) == filepath.Clean(n.gDir()) {
		if err := n.renderBuilder(); err != nil {
			return nil, err
		}
	} else if restoredFrom == 0 && n.gLinked(abs) { // 0.34.0: the folder the builder's site was exported to
		if _, err := n.exportGSite(abs); err != nil {
			return nil, err
		}
	}
	raw, m, err := buildBundle(n.id, n.inboxPubB64(), abs, n.store.maxBytes, n.data.PublicFiles(), n.data.SubmitModes(), n.publishTransform(), n.accessOpt(), n.redirectOpt())
	if err != nil {
		return nil, err
	}
	if _, err := n.store.Put(raw); err != nil {
		return nil, err
	}
	if n.hist != nil {
		if err := n.hist.Record(abs, m.Version, restoredFrom); err != nil {
			n.logf("istorija verzija: %v", err)
		}
	}
	n.mu.Lock()
	if remember && abs != n.settings.ActiveDir {
		n.settings.SiteDir = abs
		if n.settings.ActiveDir != "" {
			os.RemoveAll(n.settings.ActiveDir)
			n.settings.ActiveDir = ""
		}
	}
	n.settings.LastPublished = m.Version
	n.settings.Unpublished = false
	n.saveSettings()
	n.mu.Unlock()
	n.logf("objavljena nova verzija: %d fajlova, %d KB", len(m.Files), (m.TotalSize()+1023)/1024)
	err = n.uploadOwn()
	n.mu.Lock()
	n.publishWarn = ""
	var ref *refusedError
	if errors.As(err, &ref) {
		n.publishWarn = ref.msg
	}
	n.mu.Unlock()
	if err != nil {
		n.logf("kapija nije primila verziju: %v", err)
	} else {
		go n.recoverySync(false) // the first publish makes the account; settings may have changed
	}
	go n.refreshAccount()
	return m, nil
}

// uploadOwn sends our current bundle to the gateway (it caches and lists it).
func (n *Node) uploadOwn() error {
	raw, err := n.store.Bundle(n.id.SiteID())
	if err != nil {
		return nil // nothing published yet
	}
	body, delta, done := n.partialBundle(raw)
	if done {
		return nil // the gateway already has exactly this version
	}
	u := n.gw() + "/_moba/api/publish"
	if delta {
		u += "?delta=1"
	}
	resp, err := n.client.Post(u, "application/gzip", bytes.NewReader(body))
	if err != nil {
		return err
	}
	if delta && resp.StatusCode == http.StatusBadRequest {
		// the gateway's copy changed meanwhile (or it is older): send everything
		resp.Body.Close()
		if resp, err = n.client.Post(n.gw()+"/_moba/api/publish", "application/gzip", bytes.NewReader(raw)); err != nil {
			return err
		}
		delta = false
	}
	defer resp.Body.Close()
	n.mu.Lock()
	n.lastUpload = int64(len(body))
	if !delta {
		n.lastUpload = int64(len(raw))
	}
	n.mu.Unlock()
	if resp.StatusCode == http.StatusConflict || resp.StatusCode == http.StatusOK {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
	msg := string(bytes.TrimSpace(b))
	switch resp.StatusCode {
	case http.StatusForbidden, http.StatusPaymentRequired, http.StatusRequestEntityTooLarge, http.StatusGone,
		http.StatusInsufficientStorage, http.StatusServiceUnavailable: // pun disk ili zauzeta kapija: vlasnik to vidi i objavi ponovo kasnije
		n.mu.Lock()
		n.publishWarn = msg
		n.mu.Unlock()
		return &refusedError{msg: msg}
	}
	return fmt.Errorf("kapija: %s", msg)
}

// refusedError: the gateway understood the publish and said no (account rules).
type refusedError struct{ msg string }

func (e *refusedError) Error() string { return e.msg }

// refreshAccount asks the gateway about our account (trial, expiry, limits).
func (n *Node) refreshAccount() {
	defer guard("stanje naloga")
	resp, err := n.client.Get(n.gw() + "/_moba/api/account/" + n.id.SiteID())
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var info AccountInfo
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&info) != nil {
		n.mu.Lock()
		n.account = nil // an older gateway without accounts
		n.mu.Unlock()
		return
	}
	// another site of this Moba without an account: join the first site's
	// account at once, then ask again (0.13.38)
	if info.NeedUser && n.primary != nil {
		if _, ok := n.siblingLink(); ok {
			n.refreshAccountOnce()
			return
		}
	}
	n.mu.Lock()
	n.account = &info
	n.mu.Unlock()
}

// refreshAccountOnce: the state again, without another sibling try.
func (n *Node) refreshAccountOnce() {
	resp, err := n.client.Get(n.gw() + "/_moba/api/account/" + n.id.SiteID())
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var info AccountInfo
	if resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&info) == nil {
		n.mu.Lock()
		n.account = &info
		n.mu.Unlock()
	}
}

// ---------- names ----------

// ClaimName asks the gateway to bind a readable name to our key.
func (n *Node) ClaimName(name string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if err := checkName(name); err != nil {
		return "", err
	}
	b, _ := json.Marshal(signNameClaim(n.id, name))
	resp, err := n.client.Post(n.gw()+"/_moba/api/name", "application/json", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return "", errors.New(string(bytes.TrimSpace(body)))
	}
	var res struct {
		URL string `json:"url"`
	}
	json.Unmarshal(body, &res)
	n.mu.Lock()
	n.settings.Name = name
	n.saveSettings()
	if res.URL != "" {
		n.publicURL = res.URL
	}
	n.mu.Unlock()
	return res.URL, nil
}

// CheckName asks the gateway whether a name is free.
func (n *Node) CheckName(name string) (map[string]any, error) {
	resp, err := n.client.Get(n.gw() + "/_moba/api/name/" + url.PathEscape(strings.ToLower(strings.TrimSpace(name)))) // #nosec G704 -- adresa je kapija koju je vlasnik podesio
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var res map[string]any
	return res, json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&res)
}

// ---------- tunnel ----------

func (n *Node) tunnelLoop() {
	backoff := time.Second
	for {
		start := time.Now()
		err := n.runTunnelSafe()
		n.mu.Lock()
		n.connected, n.fc = false, nil
		if err != nil {
			n.lastErr = err.Error()
		}
		n.mu.Unlock()
		if err != nil {
			n.logf("tunel prekinut: %v", err)
		}
		if time.Since(start) > time.Minute {
			backoff = time.Second
		}
		n.mu.Lock()
		refused := n.refused
		n.mu.Unlock()
		if refused { // outdated: retrying quickly would not help
			backoff = 10 * time.Minute
		}
		time.Sleep(backoff)
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func dialGateway(raw string) (net.Conn, *bufio.Reader, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	host := u.Host
	var c net.Conn
	d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	switch u.Scheme {
	case "https":
		if u.Port() == "" {
			host += ":443"
		}
		c, err = tls.DialWithDialer(d, "tcp", host, &tls.Config{ServerName: u.Hostname()})
	case "http":
		if u.Port() == "" {
			host += ":80"
		}
		c, err = d.Dial("tcp", host)
	default:
		return nil, nil, errors.New("adresa kapije mora početi sa http:// ili https://")
	}
	if err != nil {
		return nil, nil, err
	}
	req := fmt.Sprintf("GET %s/_moba/tunnel HTTP/1.1\r\nHost: %s\r\nUpgrade: %s\r\nConnection: Upgrade\r\n\r\n", u.Path, u.Host, tunnelProto)
	if _, err := c.Write([]byte(req)); err != nil {
		c.Close()
		return nil, nil, err
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		c.Close()
		return nil, nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		c.Close()
		return nil, nil, fmt.Errorf("kapija je odgovorila %s", resp.Status)
	}
	return c, br, nil
}

func (n *Node) runTunnel() error {
	c, br, err := dialGateway(n.gw())
	if err != nil {
		return err
	}
	fc := newFrameConn(c, br)
	defer fc.Close()

	t, _, p, err := fc.read()
	if err != nil || t != fChallenge {
		return errors.New("kapija nije poslala izazov")
	}
	var ch Challenge
	if err := json.Unmarshal(p, &ch); err != nil {
		return err
	}
	sig := ed25519.Sign(n.id.Priv, append([]byte(tunnelProto+"\n"), ch.Nonce...))
	hb, _ := json.Marshal(Hello{PubKey: n.id.PubB64(), Sig: base64.StdEncoding.EncodeToString(sig),
		Replicas: n.replicaList(), Agent: "moba/" + version, Proto: protocolVersion, Version: version, City: n.city(), HasCity: true, Install: n.installID()})
	if err := fc.write(fHello, 0, hb); err != nil {
		return err
	}
	n.mu.Lock()
	n.latest, n.download = "", ""
	if newerVersion(ch.Latest, version) {
		n.latest, n.download = ch.Latest, ch.Download
	}
	n.mu.Unlock()
	t, _, p, err = fc.read()
	if err == nil && t == fRefused {
		var rf Refusal
		json.Unmarshal(p, &rf)
		n.mu.Lock()
		n.refused = true
		if rf.Download != "" {
			n.download = rf.Download
		}
		n.mu.Unlock()
		return errors.New(rf.Message)
	}
	if err != nil || t != fWelcome {
		return errors.New("kapija nije prihvatila čvor")
	}
	n.mu.Lock()
	n.refused = false
	n.mu.Unlock()
	var wl Welcome
	json.Unmarshal(p, &wl)
	n.mu.Lock()
	n.fc, n.connected, n.publicURL, n.lastErr = fc, true, wl.URL, ""
	n.mu.Unlock()
	n.logf("povezan sa kapijom, javna adresa: %s", wl.URL)
	go func() {
		if err := n.uploadOwn(); err != nil {
			n.logf("slanje sajta kapiji: %v", err)
		}
		n.refreshAccount()
		go n.replicateOnce()
		n.mu.Lock()
		name := n.settings.Name
		n.mu.Unlock()
		// The gateway's answer decides: a name given by the operator (or changed on
		// another computer) is taken over; only a site that has no name there claims
		// the saved one again (e.g. after the gateway was restored from a backup).
		if gn := nameInURL(wl.URL, n.id.SiteID()); gn != "" {
			n.adoptName(gn)
		} else if name != "" {
			if _, err := n.ClaimName(name); err != nil {
				n.logf("ime %q: %v", name, err)
			}
		}
	}()

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		tk := time.NewTicker(pingInterval)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
				if fc.write(fPing, 0, nil) != nil {
					return
				}
			}
		}
	}()
	for {
		t, id, p, err := fc.read()
		if err != nil {
			return err
		}
		switch t {
		case fRequest:
			go n.handleTunnelRequest(fc, id, p)
		case fInbox:
			go n.handleInbox(fc, p)
		case fUpdated:
			go n.replicateOnce()
		case fWelcome: // e.g. after a name was claimed
			var w Welcome
			if json.Unmarshal(p, &w) == nil && w.URL != "" {
				n.mu.Lock()
				n.publicURL = w.URL
				n.mu.Unlock()
				n.adoptName(nameInURL(w.URL, n.id.SiteID()))
			}
		}
	}
}

// handleInbox decrypts a form submission, stores it, then acknowledges it so
// the gateway can delete its sealed copy.
func (n *Node) handleInbox(fc *frameConn, p []byte) {
	defer guard("prijem poruke")
	var f InboxFrame
	if json.Unmarshal(p, &f) != nil {
		return
	}
	plain, err := openFromInbox(n.inbox, f.Blob)
	if err != nil {
		n.logf("poruka %s se ne može dešifrovati: %v", f.ID, err)
		return
	}
	var s Submission
	if json.Unmarshal(plain, &s) != nil || s.Site != n.id.SiteID() {
		return
	}
	s.ID, s.Read = f.ID, false
	openSealedFields(n.inbox, &s) // 0.30.0: sealed in the visitor's browser
	if _, busy := n.inboxBusy.LoadOrStore(f.ID, true); busy {
		return
	}
	defer n.inboxBusy.Delete(f.ID)
	if s.Collection != "" {
		n.handleDataSubmission(fc, f.ID, s)
		return
	}
	if s.Booking != nil {
		n.bookings.apply(s)
	}
	if s.Booking != nil && s.Booking.Key != "" {
		if _, done := n.bookings.get(s.ID); done && !n.msgs.Has(s.ID) {
			c, ref := s, *s.Booking // a copy: the code is cleared below
			c.Booking = &ref
			go n.confirmBooking(c) // once: not again when the gateway re-delivers
		}
		clean := *s.Booking
		clean.Key = "" // the messages list keeps no code
		s.Booking = &clean
	}
	why := ""
	if s.Booking == nil {
		if why = spamReason(n.bizSettings(), s); why != "" {
			s.Spam, s.Read = true, true
		}
	}
	if s.Order != nil {
		if s.Order.Key != "" && !s.Spam && !n.msgs.Has(s.ID) {
			c, ref := s, *s.Order // a copy: the code is cleared below
			c.Order = &ref
			go n.mailOrder(c, "primljeno", "")
		}
		clean := *s.Order
		clean.Key, clean.Status, clean.Updated = "", "primljeno", s.Time
		s.Order = &clean
	}
	added, err := n.msgs.Add(s)
	if err != nil {
		n.logf("poruka nije sačuvana (%v); kapija je čuva i šalje ponovo", err)
		return // not confirmed: the gateway delivers it again
	}
	if added && s.Booking != nil {
		if s.Booking.Cancelled != "" {
			n.logf("kupac je otkazao termin %s", s.Booking.Label)
		} else {
			n.logf("nova rezervacija: %s", s.Booking.Label)
		}
	}
	if added && s.Spam {
		n.logf("poruka sa forme „%s“ je u fascikli Neželjeno (%s)", s.Form, why)
	} else if added && s.Booking == nil {
		n.logf("nova poruka sa forme „%s“", s.Form)
	}
	if added && !s.Spam {
		go n.notifyMail(s)
		if n.OnMessage != nil {
			go func() { defer guard("obaveštenje"); n.OnMessage(s) }()
		}
	}
	fc.write(fInboxAck, 0, []byte(f.ID))
}

func (n *Node) handleDataSubmission(fc *frameConn, msgID string, s Submission) {
	defer guard("prijem stavke")
	data := map[string]string{}
	for k, v := range s.Fields {
		data[k] = strings.Join(v, ", ")
	}
	added, mode, err := n.data.AddFromVisitor(s.Collection, msgID, s.Time, data)
	if errors.Is(err, errDataSave) {
		// 0.23.0: not saved (disk, a damaged file): not confirmed, so the gateway
		// keeps it and delivers it again (revision 1. 12., 2.1)
		n.logf("stavka za „%s“ nije sačuvana (%v); kapija je čuva i šalje ponovo", s.Collection, err)
		return
	}
	if err != nil {
		n.logf("stavka za „%s“ odbijena: %v", s.Collection, err)
	} else if added {
		what := "nova stavka"
		if mode == modeModerated {
			what = "nova stavka čeka odobrenje"
		}
		n.logf("%s u „%s“", what, s.Collection)
		go n.notifyMail(s)
		if n.OnMessage != nil {
			go func() { defer guard("obaveštenje"); n.OnMessage(s) }()
		}
	}
	// ack also when rejected as wrong: delivering a bad record again would never succeed
	fc.write(fInboxAck, 0, []byte(msgID))
}

func (n *Node) handleTunnelRequest(fc *frameConn, id uint32, p []byte) {
	defer guard("zahtev posetioca")
	rec := httptest.NewRecorder()
	req, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(p)))
	if err != nil {
		http.Error(rec, "loš zahtev", http.StatusBadRequest)
	} else {
		site := req.Header.Get("X-Moba-Site")
		if site == "" {
			site = n.id.SiteID()
		}
		n.store.ServeSite(rec, req, site, req.URL.Path)
	}
	res := rec.Result()
	if req != nil {
		site := req.Header.Get("X-Moba-Site")
		if site == "" {
			site = n.id.SiteID()
		}
		if st := n.store.Get(site); st != nil {
			res.Header.Set("X-Moba-Version", strconv.FormatInt(st.Manifest.Version, 10)) // lets the gateway tell an old copy from a wrong one
		}
	}
	res.ContentLength = int64(rec.Body.Len())
	res.Header.Del("Transfer-Encoding")
	var buf bytes.Buffer
	res.Write(&buf)
	fc.write(fResponse, id, buf.Bytes())
}

// ---------- replication ("komšije") ----------

func (n *Node) replicaList() []string {
	var out []string
	for _, st := range n.store.List() {
		if st.Manifest.Site != n.id.SiteID() {
			out = append(out, st.Manifest.Site)
		}
	}
	return out
}

func (n *Node) city() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.settings.City
}

func (n *Node) announce() {
	n.mu.Lock()
	fc := n.fc
	n.mu.Unlock()
	if fc == nil {
		return
	}
	b, _ := json.Marshal(Announce{Replicas: n.replicaList(), City: n.city(), HasCity: true})
	fc.write(fAnnounce, 0, b)
}

func (n *Node) replicationLoop() {
	time.Sleep(3 * time.Second)
	for {
		if err := n.replicateOnce(); err != nil {
			n.logf("replikacija: %v", err)
		}
		n.refreshAccount()
		time.Sleep(60 * time.Second)
	}
}

func (n *Node) replicateOnce() error {
	defer guard("replikacija")
	n.replMu.Lock()
	defer n.replMu.Unlock()
	n.mu.Lock()
	s := n.settings
	n.mu.Unlock()
	own := n.id.SiteID()
	if !s.Replicate || n.primary != nil {
		changed := false
		for _, site := range n.replicaList() {
			n.store.Remove(site)
			changed = true
		}
		if changed {
			n.logf("čuvanje tuđih sajtova isključeno, kopije obrisane")
			n.announce()
		}
		return nil
	}
	dropped := n.dropRemoved()
	resp, err := n.client.Get(n.gw() + "/_moba/api/catalog")
	if err != nil {
		if dropped {
			n.announce()
		}
		return err
	}
	defer resp.Body.Close()
	var cat []CatalogEntry
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&cat); err != nil {
		return err
	}
	// A copy of a site this gateway does not list is of no use to anyone: visitors
	// only ever reach sites the gateway knows. Typical case: copies left over from
	// another gateway (a local test), or a site removed before the gateway kept
	// track of removals. Only after a proper answer — never on a network error.
	if resp.StatusCode == http.StatusOK {
		listed := map[string]bool{}
		for _, e := range cat {
			listed[e.Site] = true
		}
		for _, site := range n.replicaList() {
			if !listed[site] {
				n.store.Remove(site)
				n.logf("sajt %s više nije na ovoj kapiji, kopija obrisana", site)
				dropped = true
			}
		}
	}
	// The catalog is sorted by fewest holders first: help the least protected sites.
	var used int64
	count := 0
	for _, st := range n.store.List() {
		if st.Manifest.Site != own {
			used += st.BundleSize
			count++
		}
	}
	changed := dropped
	byCat := make(map[string]CatalogEntry, len(cat))
	for _, e := range cat {
		byCat[e.Site] = e
	}
	fresh := map[string]bool{} // copies taken in this round are never given away in it
	for _, e := range cat {
		if e.Site == own {
			continue
		}
		have := n.store.Get(e.Site)
		if have != nil && have.Manifest.Version >= e.Version {
			continue
		}
		victim := ""
		if have == nil && (count >= s.ReplicaMax || used+e.Size > s.ReplicaMB<<20) {
			// Full. A site below the copy goal its owner set gets room from a
			// site that has more copies than it needs.
			held := map[string]int64{}
			for _, st := range n.store.List() {
				if st.Manifest.Site != own && !fresh[st.Manifest.Site] {
					held[st.Manifest.Site] = st.BundleSize
				}
			}
			need := used + e.Size - s.ReplicaMB<<20
			if need < 0 {
				need = 0
			}
			victim = pickEviction(e, held, byCat, need)
			if victim == "" || e.Size > s.ReplicaMB<<20 {
				continue
			}
		}
		r, err := n.client.Get(n.gw() + "/_moba/api/bundle/" + url.PathEscape(e.Site))
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, n.store.maxBytes+(2<<20)))
		r.Body.Close()
		if err != nil {
			continue
		}
		m, err := n.store.Put(raw) // fully verified: signature + every hash
		if err != nil {
			n.logf("odbijena kopija %s: %v", e.Site, err)
			continue
		}
		if have == nil {
			used += int64(len(raw))
			count++
		}
		if victim != "" { // only now that the new copy is verified and stored
			vs := n.store.Get(victim)
			n.store.Remove(victim)
			if vs != nil {
				used -= vs.BundleSize
			}
			count--
			if v, ok := byCat[victim]; ok {
				v.Holders--
				byCat[victim] = v
			}
			n.logf("kopija sajta %s ustupa mesto sajtu %s, kome nedostaju kopije", victim, e.Site)
		}
		changed = true
		fresh[m.Site] = true
		n.logf("čuvam kopiju sajta %s (verzija %d)", m.Site, m.Version)
	}
	if changed {
		n.announce()
	}
	return nil
}

// newerVersion reports whether a ("0.8.1") is a newer release than b ("0.7.0").
func newerVersion(a, b string) bool {
	if a == "" {
		return false
	}
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func (n *Node) runTunnelSafe() (err error) {
	defer func() {
		if r := recover(); r != nil {
			guardLog("tunel", r)
			err = fmt.Errorf("interna greška u tunelu")
		}
	}()
	return n.runTunnel()
}

// nameInURL: the site name in a public address (https://ime.domen/ or …/s/ime/),
// or "" when the address uses the site ID.
func nameInURL(u, site string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	label := ""
	if rest, ok := strings.CutPrefix(p.Path, "/s/"); ok {
		label, _, _ = strings.Cut(rest, "/")
	} else {
		label, _, _ = strings.Cut(p.Hostname(), ".")
	}
	if label == "" || label == site || !nameRe.MatchString(label) {
		return ""
	}
	return label
}

func (n *Node) adoptName(name string) {
	if name == "" {
		return
	}
	n.mu.Lock()
	changed := n.settings.Name != name
	if changed {
		n.settings.Name = name
		n.saveSettings()
	}
	n.mu.Unlock()
	if changed {
		n.logf("ime sajta na kapiji: %s", name)
	}
}

// partialBundle: when the gateway already holds an earlier version, only the
// files it does not have are sent (with the full signed manifest). done: the
// gateway has this exact version. Older gateways get the whole bundle.
func (n *Node) partialBundle(raw []byte) (body []byte, delta, done bool) {
	resp, err := n.client.Get(n.gw() + "/_moba/api/have/" + n.id.SiteID())
	if err != nil {
		return raw, false, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return raw, false, false
	}
	var have struct {
		Version string            `json:"version"`
		Files   map[string]string `json:"files"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&have) != nil {
		return raw, false, false
	}
	m, files, err := readBundle(bytes.NewReader(raw), n.store.maxBytes)
	if err != nil {
		return raw, false, false
	}
	if have.Version == strconv.FormatInt(m.Version, 10) {
		return nil, false, true
	}
	if len(have.Files) == 0 {
		return raw, false, false
	}
	send := map[string][]byte{}
	for p, b := range files {
		if have.Files[p] != m.Files[p].SHA256 {
			send[p] = b
		}
	}
	if len(send) == len(files) {
		return raw, false, false
	}
	part, err := packBundle(m, send)
	if err != nil {
		return raw, false, false
	}
	n.logf("šaljem kapiji samo izmenjene fajlove: %d od %d (%d KB)", len(send), len(files), (len(part)+1023)/1024)
	return part, true, false
}

func (n *Node) inboxPubB64() string {
	return base64.StdEncoding.EncodeToString(n.inbox.PublicKey().Bytes())
}
