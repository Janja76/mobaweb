package main

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Gateway is a node with a public IP. It accepts tunnels from nodes, keeps a
// verified cache of every published site, and routes visitors:
//   owner online → owner;  else a neighbour holding a replica (checked against
//   the signed manifest);  else its own cache.

type Gateway struct {
	gsc           *gscStore // 0.27.0: Google Search Console (gsc.go)
	oauth         *oauthStore
	ledger        *Ledger     // deleted accounts and sites (obrisano.go)
	maint         *maintStore // server maintenance (maint.go)
	store         *Store
	names         *NameRegistry
	baseMu        sync.RWMutex
	block         *Blocklist
	formLimit     *rateLimiter
	phones        *phoneStore  // the owners' phones (phones.go, 0.18.0)
	sealedForms   *sealedSites // 0.30.0: sites whose Moba opens forms sealed in the browser
	statusLimit   *rateLimiter // visitors checking an order code
	dataDir       string
	trustProxy    bool
	minProto      int
	latest        string
	download      string
	accounts      *Accounts
	tombs         *Tombstones
	sec           *AdminSec
	started       time.Time
	stats         *Stats
	ownerStats    *OwnerStats
	previews      *Previews
	schedules     *Schedules
	domains       *Domains
	expiries      *Expiries
	copyGoals     *CopyGoals
	bookings      *Bookings
	lookupTXT     func(string) ([]string, error)
	httpCheck     func(host, path string) (string, error)
	lookupCNAME   func(string) (string, error)
	lookupIPs     func(string) ([]string, error)
	lookupNS      func(string) ([]string, error)
	certCheck     func(string) (int64, string, error)
	lookupMX      func(string) ([]string, error)
	private       *privateGate
	totals        *Totals
	contacts      *Contacts
	contactLimit  *rateLimiter
	notify        *notifier
	adminKey      string
	loginLimit    *rateLimiter
	limits        *loadLimits
	users         *Users
	recovery      *RecoveryVault
	visits        *visitLimits
	disk          *diskGuard
	recoveryLimit *rateLimiter
	recRecent     sync.Map // client address → recentRecovery (0.13.39)
	siteDir       string
	base          string // public base URL, e.g. https://gw.example.com
	domain        string // optional: sites served as <site>.<domain>

	mu       sync.RWMutex
	owners   map[string]*session   // site → owner's session
	sessions map[*session]struct{} // all connected nodes

	lastRedeliver time.Time // scheduled.go, under mu
}

type session struct {
	fc       *frameConn
	site     string
	remote   string
	city     string
	hasCity  bool
	install  string // 0.40.0: the Moba installation (one computer may run several sites)
	since    time.Time
	agent    string
	version  string // the node's Moba version
	mu       sync.Mutex
	replicas map[string]bool
	pending  map[uint32]chan []byte
	nextID   atomic.Uint32
	closed   chan struct{}
	// 0.19.0: until when this computer is skipped for files the gateway has a
	// verified copy of (it did not answer in time; its internet may be gone)
	slowUntil atomic.Int64
}

const (
	cachedWait = 5 * time.Second  // how long a file the gateway has a copy of waits for a computer
	slowPause  = 30 * time.Second // a computer that did not answer is skipped this long
)

// slow: the computer did not answer recently, so the gateway's copy goes first.
func (s *session) slow() bool { return time.Now().UnixNano() < s.slowUntil.Load() }

type gwConfig struct {
	listen, dataDir, base, domain string
	maxSiteMB                     int64
	trustProxy                    bool
	minProto                      int
	latest, download              string
	siteDir                       string // the website (mobaweb.net): /nalog takes its look from nalog/index.html
	// noUserGate: publishing never waits for an account on the gateway site (the
	// local test gateway has no mail, and most selftest steps are about other things)
	noUserGate bool
}

func newGateway(cfg gwConfig) (*Gateway, error) {
	st, err := openStore(cfg.dataDir+"/cache", cfg.maxSiteMB<<20)
	if err != nil {
		return nil, err
	}
	names, err := openNames(cfg.dataDir)
	setReservedFile(cfg.dataDir)
	if err != nil {
		return nil, err
	}
	g := &Gateway{
		store: st, names: names, block: newBlocklist(cfg.dataDir), formLimit: newRateLimiter(10, 10*time.Minute), statusLimit: newRateLimiter(30, 10*time.Minute),
		dataDir: cfg.dataDir, trustProxy: cfg.trustProxy, minProto: cfg.minProto, latest: cfg.latest, download: cfg.download, base: strings.TrimRight(cfg.base, "/"), domain: strings.ToLower(cfg.domain),
		owners: map[string]*session{}, sessions: map[*session]struct{}{},
	}
	var existing []string
	for _, s := range st.List() {
		existing = append(existing, s.Manifest.Site)
	}
	g.tombs = openTombstones(cfg.dataDir)
	g.sec = openAdminSec(cfg.dataDir)
	g.started = time.Now()
	g.stats = openStats(cfg.dataDir)
	g.ownerStats = openOwnerStats(cfg.dataDir)
	if g.previews, err = openPreviews(cfg.dataDir, cfg.maxSiteMB<<20); err != nil {
		return nil, err
	}
	g.schedules = openSchedules(cfg.dataDir)
	g.domains = openDomains(cfg.dataDir)
	g.expiries = openExpiries(cfg.dataDir)
	g.copyGoals = openCopyGoals(cfg.dataDir)
	g.bookings = openBookings(cfg.dataDir)
	g.phones = openPhones(cfg.dataDir)
	g.sealedForms = openSealedSites(cfg.dataDir)
	g.gsc = openGSC(cfg.dataDir) // 0.27.0: Google Search Console
	g.lookupTXT, g.httpCheck = defaultLookupTXT, defaultHTTPCheck
	g.lookupCNAME, g.lookupIPs, g.lookupNS, g.certCheck = defaultLookupCNAME, defaultLookupIPs, defaultLookupNS, defaultCertCheck
	g.lookupMX = defaultLookupMX
	go g.domainLoop()
	g.private = openPrivateGate(cfg.dataDir)
	go g.scheduleLoop()
	g.totals = openTotals(cfg.dataDir, g.stats)
	g.contacts = openContacts(cfg.dataDir)
	g.notify = openNotifier(cfg.dataDir)
	g.contactLimit = newRateLimiter(5, time.Hour)
	if g.accounts, err = openAccounts(cfg.dataDir, existing); err != nil {
		return nil, err
	}
	if cfg.noUserGate {
		g.accounts.mu.Lock()
		g.accounts.pol.RequireUser, g.accounts.pol.RequireUserSince = false, 0
		g.accounts.mu.Unlock()
	}
	for _, x := range g.accounts.List() { // computers that joined before the counter existed
		g.totals.Seen(x.Site, "")
	}
	// 0.40.0: a site with no account and no copy here (deleted, or never published)
	// leaves the count; one in use is counted again when it connects after this start
	g.totals.Prune(func(site string) bool { _, ok := g.accounts.Get(site); return ok || g.store.Get(site) != nil }, 0)
	if g.adminKey, err = loadAdminKey(cfg.dataDir); err != nil {
		return nil, err
	}
	g.loginLimit = newRateLimiter(8, 10*time.Minute)
	g.limits = newLoadLimits()
	g.users = openUsers(cfg.dataDir)
	g.users.maxSites = func() int { return g.accounts.Policy().sitesPerUser() }
	g.oauth = openOAuth(cfg.dataDir)
	g.recovery = openRecoveryVault(cfg.dataDir)
	g.visits = newVisitLimits()
	g.disk = &diskGuard{dir: cfg.dataDir, space: diskSpace}
	g.recoveryLimit = newRateLimiter(30, time.Hour)
	g.siteDir = cfg.siteDir
	if n := cleanInterruptedWrites(cfg.dataDir); n > 0 {
		log.Printf("kapija: obrisano %d nedovršenih upisa (prekid pre pokretanja)", n)
	}
	g.maint = openMaint(cfg.dataDir)
	g.ledger = openLedger(cfg.dataDir)
	g.applyLedger()
	return g, nil
}

func runGateway(cfg gwConfig) error {
	g, err := newGateway(cfg)
	if err != nil {
		return err
	}
	srv := gatewayServer(cfg.listen, g)
	log.Printf("Moba kapija sluša na %s (javna adresa %s)", cfg.listen, g.getBase())
	return srv.ListenAndServe()
}

func (g *Gateway) getBase() string {
	g.baseMu.RLock()
	defer g.baseMu.RUnlock()
	return g.base
}

func (g *Gateway) setBase(b string) {
	g.baseMu.Lock()
	g.base = strings.TrimRight(b, "/")
	g.baseMu.Unlock()
}

// resolve turns a label from the URL (a readable name or a raw site ID) into a site ID.
func (g *Gateway) resolve(label string) string {
	label = strings.ToLower(label)
	if site, ok := g.names.Lookup(label); ok {
		return site
	}
	return label
}

func (g *Gateway) siteURL(site string) string {
	label := site
	if n := g.names.NameOf(site); n != "" {
		label = n
	}
	if g.domain != "" {
		scheme := "https"
		if strings.HasPrefix(g.getBase(), "http://") {
			scheme = "http"
		}
		port := ""
		if u, err := url.Parse(g.getBase()); err == nil && u.Port() != "" {
			port = ":" + u.Port()
		}
		return fmt.Sprintf("%s://%s.%s%s/", scheme, label, g.domain, port)
	}
	return g.getBase() + "/s/" + label + "/"
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/_moba/tunnel": // a computer's long-lived connection: no deadline
	case "/_moba/api/publish", "/_moba/api/preview", "/_moba/api/schedule", "/_moba/api/oporavak":
		limitBody(w, r, time.Duration(publishReadLimit.Load()))
	default:
		limitBody(w, r, bodyReadLimit)
	}
	// the reachability check for custom domains is answered on any host
	if code, ok := strings.CutPrefix(r.URL.Path, "/_moba/domain-check/"); ok {
		g.handleDomainCode(w, code)
		return
	}
	// Subdomain mode: <site>.<domain>, and owners' own domains
	if g.domain != "" {
		host := strings.ToLower(r.Host)
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if g.splitDomains(w, r, host) {
			return
		}
		if g.isCustomHost(host) {
			g.serveCustomHost(w, r, host)
			return
		}
		if strings.HasSuffix(host, "."+g.domain) {
			site := strings.TrimSuffix(host, "."+g.domain)
			if token, ok := strings.CutPrefix(site, previewPrefix); ok && !strings.Contains(site, ".") {
				g.servePreview(w, r, token, r.URL.Path)
				return
			}
			if !strings.Contains(site, ".") {
				id := g.resolve(site)
				if g.canonicalRedirect(w, r, id) {
					return
				}
				g.serveSiteHost(w, r, id, "", r.URL.Path)
				return
			}
		}
	}
	g.serveMain(w, r)
}

// serveMain: the gateway's own addresses (status, API, management, tunnel, /s/…).
func (g *Gateway) serveMain(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case p == "/_moba/zdravlje": // 0.28.0: ok / problem for the uptime monitor
		g.handleHealth(w, r)
	case p == "/_moba/tunnel":
		g.handleTunnel(w, r)
	case p == "/_moba/api/publish" && r.Method == http.MethodPost:
		g.handlePublish(w, r)
	case p == "/_moba/api/nalog" && r.Method == http.MethodPost:
		g.handleNalogAPI(w, r)
	case p == "/nalog" || strings.HasPrefix(p, "/nalog/"):
		g.handleNalog(w, r)
	case p == "/_moba/nalog" || strings.HasPrefix(p, "/_moba/nalog/"): // 0.12.0 addresses
		to := strings.TrimPrefix(p, "/_moba")
		if r.URL.RawQuery != "" {
			to += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, to, http.StatusMovedPermanently) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
	case p == "/_moba/api/booking" && r.Method == http.MethodPost:
		g.handleBookingAdmin(w, r)
	case p == "/_moba/api/business" && r.Method == http.MethodPost:
		g.handleBizAdmin(w, r)
	case p == "/_moba/api/copies" && r.Method == http.MethodPost:
		g.handleCopyGoal(w, r)
	case p == "/_moba/api/expire" && r.Method == http.MethodPost:
		g.handleExpire(w, r)
	case p == "/_moba/api/access-link" && r.Method == http.MethodPost:
		g.handleAccessLink(w, r)
	case p == "/_moba/api/domain" && r.Method == http.MethodPost:
		g.handleDomain(w, r)
	case p == "/_moba/api/domain-ok":
		g.handleDomainOK(w, r)
	case p == "/_moba/api/schedule" && r.Method == http.MethodPost:
		g.handleSchedule(w, r)
	case p == "/_moba/api/schedule/cancel" && r.Method == http.MethodPost:
		g.handleScheduleCancel(w, r)
	case p == "/_moba/api/schedule/status" && r.Method == http.MethodPost:
		g.handleScheduleStatus(w, r)
	case p == "/_moba/api/preview" && r.Method == http.MethodPost:
		g.handlePreview(w, r)
	case p == "/_moba/api/preview/stop" && r.Method == http.MethodPost:
		g.handlePreviewStop(w, r)
	case p == "/_moba/api/oporavak" && r.Method == http.MethodPost:
		g.handleRecoveryPut(w, r)
	case p == "/_moba/api/oporavak/deo" && r.Method == http.MethodPost:
		g.handleRecoveryShare(w, r)
	case p == "/_moba/api/oporavak/off" && r.Method == http.MethodPost:
		g.handleRecoveryOff(w, r)
	case p == "/_moba/api/oporavak/sajt" && r.Method == http.MethodPost:
		g.handleRecoverySite(w, r)
	case strings.HasPrefix(p, "/_moba/api/oporavak/") && r.Method == http.MethodGet:
		g.handleRecoveryGet(w, r, strings.TrimPrefix(p, "/_moba/api/oporavak/"))
	case p == "/_moba/api/owner/stats" && r.Method == http.MethodPost:
		g.handleOwnerStats(w, r)
	case p == "/_moba/api/owner/gsc" && r.Method == http.MethodPost: // 0.27.0
		g.handleOwnerGSC(w, r)
	case p == "/_moba/api/owner/phone" && r.Method == http.MethodPost:
		g.handleOwnerPhone(w, r)
	case strings.HasPrefix(p, "/_moba/telefon/"):
		g.handlePhoneApp(w, r, strings.TrimPrefix(p, "/_moba/telefon/"))
	case p == "/_moba/demo" || strings.HasPrefix(p, demoBase):
		g.handleDemo(w, r)
	case p == "/_moba/api/ukloni-sajt" && r.Method == http.MethodPost:
		g.handleSiteRemove(w, r)
	case p == "/_moba/api/unpublish" && r.Method == http.MethodPost:
		g.handleUnpublish(w, r)
	case p == "/_moba/api/removed":
		writeJSON(w, map[string]any{"sites": g.removedList()})
	case p == "/_moba/admin" || strings.HasPrefix(p, "/_moba/admin/"):
		g.handleAdmin(w, r)
	case strings.HasPrefix(p, "/_moba/api/account/"):
		writeJSON(w, g.accountInfo(strings.TrimPrefix(p, "/_moba/api/account/")))
	case p == "/_moba/api/names":
		writeJSON(w, g.names.Export())
	case p == "/_moba/api/catalog":
		g.handleCatalog(w, r)
	case p == "/_moba/api/name" && r.Method == http.MethodPost:
		g.handleClaimName(w, r)
	case strings.HasPrefix(p, "/_moba/api/name/"):
		g.handleCheckName(w, r, strings.TrimPrefix(p, "/_moba/api/name/"))
	case strings.HasPrefix(p, "/_moba/api/have/"):
		g.handleHave(w, strings.TrimPrefix(p, "/_moba/api/have/"))
	case strings.HasPrefix(p, "/_moba/api/bundle/"):
		g.handleBundle(w, r, strings.TrimPrefix(p, "/_moba/api/bundle/"))
	case strings.HasPrefix(p, "/_data/"):
		// path mode, absolute "/_data/x" from a page: find the site from the Referer
		if site := g.siteFromReferer(r); site != "" {
			g.handleData(w, r, site, strings.TrimPrefix(p, "/_data/"))
			return
		}
		http.NotFound(w, r)
	case strings.HasPrefix(p, "/_forms/"):
		// path mode, form on a page with an absolute action: find the site from the Referer
		if site := g.siteFromReferer(r); site != "" {
			g.handleForm(w, r, site, strings.TrimPrefix(p, "/_forms/"))
			return
		}
		http.NotFound(w, r)
	case p == "/_moba/favicon.ico":
		serveFavicon(w, r)
	case strings.HasPrefix(p, "/_moba/fonts/") && r.Method == http.MethodGet: // Inter for the management page
		r2 := r.Clone(r.Context())
		r2.URL.Path = strings.TrimPrefix(p, "/_moba")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.FileServer(http.FS(fontFS)).ServeHTTP(w, r2)
	case p == "/_moba/api/map":
		g.handleMap(w)
	case p == "/_moba/api/public":
		g.handlePublic(w)
	case p == "/_moba/api/contact" && r.Method == http.MethodPost:
		g.handleContact(w, r)
	case p == "/" || ((p == "/_moba/" || p == "/_moba") && g.domain == ""):
		// The status page is for a gateway run by hand (testing at home). On a real
		// domain the public website lives at "/" and shows its own counters.
		g.handleStatus(w, r)
	case strings.HasPrefix(p, "/s/"):
		rest := strings.TrimPrefix(p, "/s/")
		site, sub, found := strings.Cut(rest, "/")
		if !found {
			http.Redirect(w, r, "/s/"+site+"/", http.StatusMovedPermanently) // #nosec G710 -- odredište je fiksan host ili putanja koju pravi kapija; spoljni _next prolazi localPath
			return
		}
		if token, ok := strings.CutPrefix(site, previewPrefix); ok {
			g.servePreview(w, r, token, "/"+sub)
			return
		}
		g.serveSiteHost(w, r, g.resolve(site), "/s/"+site, "/"+sub)
	default:
		http.NotFound(w, r)
	}
}

// ---------- tunnel ----------

func (g *Gateway) handleTunnel(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), tunnelProto) {
		http.Error(w, "očekujem Upgrade: "+tunnelProto, http.StatusBadRequest)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijack nije podržan", http.StatusInternalServerError)
		return
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		return
	}
	brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: " + tunnelProto + "\r\nConnection: Upgrade\r\n\r\n")
	if err := brw.Flush(); err != nil {
		conn.Close()
		return
	}
	fc := newFrameConn(conn, brw.Reader)
	s, err := g.handshake(fc, g.clientIP(r)) // 0.21.2: the computer's address (behind Caddy from X-Forwarded-For), shown only in management while it is connected
	if err != nil {
		log.Printf("tunel %s odbijen: %v", r.RemoteAddr, err)
		fc.Close()
		return
	}
	g.register(s)
	go g.deliver(s.site)
	log.Printf("čvor %s povezan, kopije: %d", s.site, len(s.replicas)) // no address in the log: the gateway does not keep it (privatnost.html)
	g.readLoop(s)
	g.unregister(s)
	log.Printf("čvor %s otišao", s.site)
}

func (g *Gateway) handshake(fc *frameConn, remote string) (*session, error) {
	nonce := make([]byte, 32)
	rand.Read(nonce)
	ch, _ := json.Marshal(Challenge{Nonce: nonce, Base: g.getBase(), Domain: g.domain,
		Proto: protocolVersion, Latest: g.latest, Download: g.download})
	if err := fc.write(fChallenge, 0, ch); err != nil {
		return nil, err
	}
	t, _, p, err := fc.read()
	if err != nil {
		return nil, err
	}
	if t != fHello {
		return nil, errors.New("očekivan hello")
	}
	var h Hello
	if err := json.Unmarshal(p, &h); err != nil {
		return nil, err
	}
	pub, err := decodePub(h.PubKey)
	if err != nil {
		return nil, err
	}
	sig, _ := base64.StdEncoding.DecodeString(h.Sig)
	if !ed25519.Verify(pub, append([]byte(tunnelProto+"\n"), nonce...), sig) {
		return nil, errors.New("potpis za tunel nije ispravan")
	}
	if h.Proto < g.minProto || h.Proto > protocolVersion {
		msg := "Ova verzija Mobe više ne radi sa kapijom. Preuzmi novu verziju."
		if h.Proto > protocolVersion {
			msg = "Kapija je starija od tvoje Mobe. Javi operateru kapije da je ažurira."
		}
		rb, _ := json.Marshal(Refusal{Message: msg, Download: g.download})
		fc.write(fRefused, 0, rb)
		return nil, fmt.Errorf("odbijen protokol %d (%s)", h.Proto, h.Version)
	}
	s := &session{
		fc: fc, site: siteIDFromPub(pub), remote: remote, since: time.Now(), agent: h.Agent, version: h.Version, city: h.City, hasCity: h.HasCity, install: cleanInstall(h.Install),
		replicas: map[string]bool{}, pending: map[uint32]chan []byte{}, closed: make(chan struct{}),
	}
	for _, r := range h.Replicas {
		if len(s.replicas) < 1000 {
			s.replicas[r] = true
		}
	}
	g.ownerStats.Seen(s.site, h.Replicas)
	g.sealedForms.note(s.site, h.Version)
	wb, _ := json.Marshal(Welcome{Site: s.site, URL: g.siteURL(s.site)})
	return s, fc.write(fWelcome, 0, wb)
}

func (g *Gateway) register(s *session) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if old := g.owners[s.site]; old != nil {
		old.fc.Close() // newest connection of the same identity wins
	} else if g.ownerStats != nil {
		g.ownerStats.Online(s.site, true, time.Now())
	}
	g.owners[s.site] = s
	g.sessions[s] = struct{}{}
	g.totals.Seen(s.site, s.install)
	if s.hasCity {
		g.totals.SetCity(s.site, s.city)
	}
}

func (g *Gateway) unregister(s *session) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.owners[s.site] == s {
		delete(g.owners, s.site)
		if g.ownerStats != nil {
			g.ownerStats.Online(s.site, false, time.Now())
		}
	}
	delete(g.sessions, s)
}

func (g *Gateway) readLoop(s *session) {
	defer close(s.closed)
	defer s.fc.Close()
	for {
		t, id, p, err := s.fc.read()
		if err != nil {
			return
		}
		switch t {
		case fResponse:
			s.mu.Lock()
			ch := s.pending[id]
			delete(s.pending, id)
			s.mu.Unlock()
			if ch != nil {
				ch <- p
			}
		case fAnnounce:
			var a Announce
			if json.Unmarshal(p, &a) == nil {
				if a.HasCity {
					g.totals.SetCity(s.site, a.City)
				}
				g.ownerStats.Seen(s.site, a.Replicas)
				s.mu.Lock()
				s.replicas = map[string]bool{}
				for _, r := range a.Replicas {
					if len(s.replicas) < 1000 {
						s.replicas[r] = true
					}
				}
				s.mu.Unlock()
			}
		case fPing:
			s.fc.write(fPong, id, nil)
		case fInboxAck:
			g.ack(s, string(p))
		}
	}
}

func (s *session) hasReplica(site string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.replicas[site]
}

// roundTrip forwards one HTTP request over the tunnel.
func (s *session) roundTrip(r *http.Request, body []byte, site, urlPath string, stripConditional bool) (*http.Response, error) {
	return s.roundTripWait(r, body, site, urlPath, stripConditional, 20*time.Second)
}

// roundTripWait: roundTrip that waits at most wait; a computer that does not
// answer in time is marked slow for slowPause.
func (s *session) roundTripWait(r *http.Request, body []byte, site, urlPath string, stripConditional bool, wait time.Duration) (*http.Response, error) {
	u := urlPath
	if r.URL.RawQuery != "" {
		u += "?" + r.URL.RawQuery
	}
	out, err := http.NewRequest(r.Method, u, bytes.NewReader(body)) // #nosec G704 -- zahtev ide kroz tunel do vlasnikovog računara, ne na mrežu
	if err != nil {
		return nil, err
	}
	for k, v := range r.Header {
		if hopHeader(k) {
			continue
		}
		out.Header[k] = v
	}
	if stripConditional {
		out.Header.Del("If-None-Match")
		out.Header.Del("If-Modified-Since")
		out.Header.Del("Range")
	}
	out.Header.Set("X-Moba-Site", site)
	out.Host = "moba"
	var buf bytes.Buffer
	if err := out.Write(&buf); err != nil {
		return nil, err
	}
	id := s.nextID.Add(1)
	ch := make(chan []byte, 1)
	s.mu.Lock()
	s.pending[id] = ch
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.pending, id); s.mu.Unlock() }()
	if err := s.fc.write(fRequest, id, buf.Bytes()); err != nil {
		return nil, err
	}
	select {
	case p := <-ch:
		s.slowUntil.Store(0)
		return http.ReadResponse(bufio.NewReader(bytes.NewReader(p)), out)
	case <-s.closed:
		return nil, errors.New("čvor se odvezao")
	case <-time.After(wait):
		s.slowUntil.Store(time.Now().Add(slowPause).UnixNano())
		return nil, errors.New("čvor ne odgovara")
	}
}

func hopHeader(k string) bool {
	switch http.CanonicalHeaderKey(k) {
	case "Connection", "Keep-Alive", "Proxy-Connection", "Transfer-Encoding", "Upgrade", "Te", "Trailer", "X-Moba-Site", "X-Moba-Version":
		return true
	}
	return false
}

// ---------- routing ----------

func (g *Gateway) serveSite(w http.ResponseWriter, r *http.Request, site, urlPath string) {
	if g.blocked(site) {
		writeGone(w)
		return
	}
	if g.offline(site) {
		writeSuspended(w)
		return
	}
	if g.removedNow(site) {
		writeUnpublished(w)
		return
	}
	vrelease, ok := g.visit(w, r, site)
	if !ok {
		return
	}
	defer vrelease()
	release, ok := g.limits.siteSlot(w, site)
	if !ok {
		return
	}
	defer release()
	bot := isBot(r.UserAgent())
	if r.Method == http.MethodGet && isPage(urlPath) && !bot && g.store.Get(site) != nil {
		g.stats.Hit(site)
		g.totals.View()
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		cw := &countingWriter{ResponseWriter: w}
		w = cw
		defer func() {
			if g.store.Get(site) != nil {
				g.ownerStats.Record(site, urlPath, cw.status, cw.n, isPage(urlPath), bot, refHost(r.Referer(), r.Host))
			}
		}()
	}
	if g.serveRedirect(w, r, site, urlPath) { // 0.25.0: an old address → a page of the site (301)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	g.mu.RLock()
	owner := g.owners[site]
	var holders []*session
	for s := range g.sessions {
		if s != owner && s.hasReplica(site) {
			holders = append(holders, s)
		}
	}
	g.mu.RUnlock()

	// Nothing is served unless the gateway itself accepted a version of the site.
	// The owner's computer and the neighbours are then only trusted for bytes that
	// match that signed version — so an owner cannot show a version the gateway
	// refused (too large, account expired…), and a neighbour cannot alter a page.
	cached := g.store.Get(site)
	if cached != nil && r.Method == http.MethodGet {
		type source struct {
			s       *session
			by      string
			replica bool
		}
		var from []source
		if owner != nil {
			from = append(from, source{owner, "owner", false}) // 1) the owner's own computer
		}
		for _, h := range shuffle(holders) { // 2) a neighbour's replica
			if isPrivate(cached.Manifest) {
				break // private sites are not served from neighbours
			}
			from = append(from, source{h, "neighbour:" + h.site, true})
		}
		rel, ok := resolvePath(cached.Manifest, urlPath)
		if ok && g.pageExpired(cached.Manifest, rel) {
			writePageExpired(w)
			return
		}
		if ok && cached.Manifest.Files[rel].Size > bigFile {
			// large files come straight from the gateway's verified copy on disk:
			// checking them through the owner would hold the whole file in memory
			from = nil
		}
		// ask for the whole file (it has to be checked whole); ranges and
		// conditional requests are answered here, from the verified bytes
		up := r.Clone(r.Context())
		for _, h := range []string{"Range", "If-Range", "If-None-Match", "If-Modified-Since"} {
			up.Header.Del(h)
		}
		for _, src := range from {
			if !ok {
				break
			}
			if src.s.slow() {
				continue // did not answer a moment ago: the verified copy goes at once
			}
			resp, err := src.s.roundTripWait(up, body, site, urlPath, src.replica, cachedWait)
			if err != nil {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(resp.Body, cached.Manifest.Files[rel].Size+1))
			resp.Body.Close()
			if err != nil || resp.StatusCode != http.StatusOK {
				continue
			}
			sum := sha256.Sum256(b)
			if hex.EncodeToString(sum[:]) != cached.Manifest.Files[rel].SHA256 {
				if src.replica {
					log.Printf("UPOZORENJE: čvor %s je vratio izmenjen sadržaj za %s/%s", src.s.site, site, rel)
				}
				continue // the owner has a version the gateway has not accepted: serve the accepted one
			}
			copyHeaders(w.Header(), resp.Header)
			if w.Header().Get("Cache-Control") == "" { // Moba before 0.10.9 does not set it
				w.Header().Set("Cache-Control", "no-cache")
			}
			w.Header().Set("X-Moba-Served-By", src.by)
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
			return
		}
	}
	// 3) the gateway's own verified cache
	if cached != nil {
		w.Header().Set("X-Moba-Served-By", "gateway-cache")
		g.store.ServeSite(w, r, site, urlPath)
		return
	}
	if _, known := g.accounts.Get(site); !siteIDRe.MatchString(site) || !known {
		// Not a registered name, or an ID this gateway has never seen.
		g.writeNoSuchSite(w, site)
		return
	}
	// The site exists but nobody can serve it right now. 503 + Retry-After tells
	// search engines "temporary, come back later" instead of "deleted".
	w.Header().Set("Retry-After", "600")
	noticePage(w, http.StatusServiceUnavailable, "Sajt je privremeno nedostupan", "Vlasnik je trenutno offline, a nijedan računar nema kopiju. Pokušaj ponovo malo kasnije.",
		"This site is temporarily unavailable", "The owner is offline and no computer has a copy right now. Please try again a little later.")
}

func (g *Gateway) handleClaimName(w http.ResponseWriter, r *http.Request) {
	var c NameClaim
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&c); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if pub, err := decodePub(c.PubKey); err == nil && (g.blocked(siteIDFromPub(pub)) || g.block.Has(c.Name)) {
		http.Error(w, "zabranjeno", http.StatusForbidden)
		return
	}
	// with "Nalog obavezan" a name is reserved only for a site with a confirmed account
	// (the signature first: the message names the e-mail waiting for confirmation)
	if site, err := verifyNameClaim(c); err == nil {
		if need, _ := g.userGate(site); need {
			http.Error(w, g.errNeedUser(site).Error(), http.StatusForbidden)
			return
		}
	}
	name, err := g.names.Claim(c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	pub, _ := decodePub(c.PubKey)
	site := siteIDFromPub(pub)
	log.Printf("ime %q → %s", name, site)
	g.tellOwner(site)
	writeJSON(w, map[string]any{"name": name, "site": site, "url": g.siteURL(site)})
}

func (g *Gateway) handleCheckName(w http.ResponseWriter, r *http.Request, name string) {
	name = strings.ToLower(name)
	res := map[string]any{"name": name}
	if err := checkName(name); err != nil {
		res["available"], res["reason"] = false, err.Error()
	} else if site, ok := g.names.Lookup(name); ok {
		res["available"], res["site"], res["reason"] = false, site, "ime je već zauzeto"
	} else {
		res["available"] = true
	}
	writeJSON(w, res)
}

func copyHeaders(dst, src http.Header) {
	for k, v := range src {
		if hopHeader(k) || http.CanonicalHeaderKey(k) == "Content-Length" {
			continue
		}
		dst[k] = v
	}
}

func shuffle(in []*session) []*session {
	out := append([]*session(nil), in...)
	for i := len(out) - 1; i > 0; i-- {
		var b [1]byte
		rand.Read(b[:])
		j := int(b[0]) % (i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// ---------- API ----------

func (g *Gateway) handlePublish(w http.ResponseWriter, r *http.Request) {
	release, ok := g.publishSlot(w, r)
	if !ok {
		return
	}
	defer release()
	raw, err := io.ReadAll(io.LimitReader(r.Body, g.store.maxBytes+(2<<20)))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m, code, err := g.acceptBundle(raw, g.clientIP(r), r.URL.Query().Get("delta") == "1")
	if err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	writeJSON(w, map[string]any{"site": m.Site, "version": m.Version, "url": g.siteURL(m.Site)})
}

// acceptBundle verifies a version, asks whether the account may publish, and
// only then stores it and tells the neighbours. Used for publishing and for
// scheduled publications (ip "" then: the account already exists).
func (g *Gateway) acceptBundle(raw []byte, ip string, delta bool) (*Manifest, int, error) {
	// Moba may send only the changed files: the rest must be exactly the files of
	// the version the gateway already holds (checked against the signed hashes).
	var have func(string, string) ([]byte, bool)
	if delta {
		have = g.store.fileOf
	}
	pm, files, filled, err := readBundleFill(bytes.NewReader(raw), g.store.maxBytes, have)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	if filled > 0 { // keep a full bundle, so neighbours can download the whole site
		if raw, err = packBundle(pm, files); err != nil {
			return nil, http.StatusInternalServerError, err
		}
	}
	if pm.Version <= g.tombs.Floor(pm.Site) {
		// a copy made before the site was taken down: only a new version brings it back
		return nil, http.StatusGone, errors.New("sajt je uklonjen sa mreže. Objavi ga ponovo ako želiš da se vrati.")
	}
	if code, err := g.checkPublish(pm, ip); err != nil {
		log.Printf("objava odbijena za %s: %v", pm.Site, err)
		return nil, code, err
	}
	m, err := g.store.Put(raw)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, errStale) {
			code = http.StatusConflict
		}
		return nil, code, err
	}
	log.Printf("objavljen %s (verzija %d, %d fajlova)", m.Site, m.Version, len(m.Files))
	// tell neighbours holding a copy to fetch the new version right away
	g.notifyHolders(m.Site)
	return m, 0, nil
}

type CatalogEntry struct {
	Site    string `json:"site"`
	Version int64  `json:"version"`
	Size    int64  `json:"size"`
	Holders int    `json:"holders"`
	Online  bool   `json:"owner_online"`
	Want    int    `json:"want,omitempty"` // the owner asks for at least this many copies
}

func (g *Gateway) catalog() []CatalogEntry {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := []CatalogEntry{}
	for _, st := range g.store.List() {
		if g.offline(st.Manifest.Site) || isPrivate(st.Manifest) {
			continue // private sites are not copied to neighbours
		}
		e := CatalogEntry{Site: st.Manifest.Site, Version: st.Manifest.Version, Size: st.BundleSize, Want: g.copyGoals.Get(st.Manifest.Site)}
		_, e.Online = g.owners[e.Site]
		for s := range g.sessions {
			if s.hasReplica(e.Site) {
				e.Holders++
			}
		}
		out = append(out, e)
	}
	sortCatalog(out)
	return out
}

func (g *Gateway) handleCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, g.catalog())
}

func (g *Gateway) handleBundle(w http.ResponseWriter, r *http.Request, site string) {
	b, err := g.store.Bundle(site)
	if st := g.store.Get(site); err != nil || g.offline(site) || st == nil || isPrivate(st.Manifest) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Write(b)
}

var statusTpl = template.Must(template.New("s").Parse(`<!doctype html><html lang="sr"><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>Moba kapija</title>
<style>body{font-family:system-ui,sans-serif;max-width:860px;margin:40px auto;padding:0 16px;color:#222}
h1{margin-bottom:4px}.muted{color:#777}table{border-collapse:collapse;width:100%;margin-top:12px}
td,th{text-align:left;padding:8px;border-bottom:1px solid #eee;font-size:14px}.on{color:#1a7f37}.off{color:#b35900}</style>
<h1>🤝 Moba kapija</h1><p class="muted">{{.Base}} · povezanih čvorova: {{.Nodes}}</p>
<table><tr><th>Sajt</th><th>Vlasnik</th><th>Kopije kod komšija</th><th>Poruke čekaju</th><th>Veličina</th></tr>
{{range .Sites}}<tr><td><a href="{{.URL}}">{{if .Name}}{{.Name}}{{else}}{{.Site}}{{end}}</a></td>
<td>{{if .Online}}<span class="on">online</span>{{else}}<span class="off">offline</span>{{end}}</td>
 <td>{{.Holders}}</td><td>{{.Queued}}</td><td>{{.KB}} KB</td></tr>{{else}}<tr><td colspan="5" class="muted">Još nema objavljenih sajtova.</td></tr>{{end}}
</table>`))

func (g *Gateway) handleStatus(w http.ResponseWriter, r *http.Request) {
	type row struct {
		CatalogEntry
		URL    string
		Name   string
		KB     int64
		Queued int
	}
	var rows []row
	for _, e := range g.catalog() {
		rows = append(rows, row{e, g.siteURL(e.Site), g.names.NameOf(e.Site), (e.Size + 1023) / 1024, g.queuedCount(e.Site)})
	}
	g.mu.RLock()
	n := len(g.sessions)
	g.mu.RUnlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	statusTpl.Execute(w, map[string]any{"Base": g.getBase(), "Nodes": n, "Sites": rows})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// tellOwner sends a connected owner its current public address (after a name change).
func (g *Gateway) tellOwner(site string) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if s := g.owners[site]; s != nil {
		wb, _ := json.Marshal(Welcome{Site: site, URL: g.siteURL(site)})
		s.fc.write(fWelcome, 0, wb)
	}
}

// handleHave: which version of a site the gateway holds and the hashes of its
// files, so Moba can send only what changed. The files are public anyway.
func (g *Gateway) handleHave(w http.ResponseWriter, site string) {
	st := g.store.Get(site)
	if st == nil {
		writeJSON(w, map[string]any{"version": "0", "files": map[string]string{}})
		return
	}
	files := make(map[string]string, len(st.Manifest.Files))
	for p, f := range st.Manifest.Files {
		if !isPrivate(st.Manifest) { // a private site: Moba then sends the whole bundle
			files[p] = f.SHA256
		}
	}
	writeJSON(w, map[string]any{"version": strconv.FormatInt(st.Manifest.Version, 10), "files": files})
}

// serveSiteHost: one site's address (subdomain, own domain or /s/<site>/):
// password page of private sites, forms, data and the files.
func (g *Gateway) serveSiteHost(w http.ResponseWriter, r *http.Request, id, base, p string) {
	if g.maintenanceServe(w, r, p) {
		return
	}
	if p == "/_moba/pristup" {
		g.handlePrivateLogin(w, r, id, base)
		return
	}
	if !g.privateAccess(w, r, id, base) {
		return
	}
	if f, ok := strings.CutPrefix(p, "/_forms/"); ok {
		g.handleForm(w, r, id, f)
		return
	}
	if c, ok := strings.CutPrefix(p, "/_data/"); ok {
		g.handleData(w, r, id, c)
		return
	}
	if p == "/_book.js" {
		serveBookWidget(w, r)
		return
	}
	if p == "/.well-known/traffic-advice" { // 0.38.0: Chrome's private prefetch (Google search) may load pages ahead
		w.Header().Set("Content-Type", "application/trafficadvice+json")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write([]byte(`[{"user_agent":"prefetch-proxy","fraction":1.0}]`))
		return
	}
	if p == "/_forma.js" {
		g.serveFormJS(w, r, id)
		return
	}
	if p == "/_status" {
		g.handleOrderStatus(w, r, id, strings.TrimSuffix(g.siteURL(id), "/"))
		return
	}
	if c, ok := strings.CutPrefix(p, "/_book/"); ok {
		g.handleBook(w, r, id, c)
		return
	}
	if g.autoSEO(w, r, id, base, p) {
		return
	}
	g.canonicalHeader(w, r, id, p)
	g.serveSite(w, r, id, p)
}
