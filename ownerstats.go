package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Statistics for the site owner, and the state of the copies kept by
// neighbours. Only counts: no IP addresses, no cookies, nothing about a
// visitor. Of the page a visitor came from only the domain is kept
// (google.com), never the full address. Kept 90 days; only the owner can
// read them (a request signed with the site key).

const (
	ownerStatsDays = 90
	ownerStatsKeys = 300 // distinct pages / referrers / missing pages per site per day
	otherKey       = "…"
)

type siteDay struct {
	Views int            `json:"v,omitempty"`
	NF    int            `json:"nf,omitempty"` // page requests answered 404
	Bytes int64          `json:"b,omitempty"`
	Pages map[string]int `json:"p,omitempty"`
	Miss  map[string]int `json:"m,omitempty"`
	Refs  map[string]int `json:"r,omitempty"`
	// 0.17.0: pages visitors reached from a search engine, and addresses that do not exist
	Search map[string]int `json:"s,omitempty"`
	SMiss  map[string]int `json:"sm,omitempty"`
	On     int64          `json:"on,omitempty"` // seconds the owner's Moba was connected
}

type OwnerStats struct {
	mu     sync.Mutex
	path   string
	data   map[string]map[string]*siteDay // site → day → counts
	seen   map[string]map[string]int64    // site → neighbour holding a copy → last seen (unix)
	live   map[string]int64               // site → owner connected, counted up to (unix)
	onFrom int64                          // since when connections are counted (0.13.31)
	dirty  bool
}

type ownerStatsFile struct {
	Data   map[string]map[string]*siteDay `json:"data"`
	Seen   map[string]map[string]int64    `json:"seen"`
	OnFrom int64                          `json:"on_from,omitempty"`
}

func openOwnerStats(dataDir string) *OwnerStats {
	s := &OwnerStats{path: filepath.Join(dataDir, "owner-stats.json"),
		data: map[string]map[string]*siteDay{}, seen: map[string]map[string]int64{}, live: map[string]int64{}}
	if b, err := os.ReadFile(s.path); err == nil {
		var f ownerStatsFile
		if json.Unmarshal(b, &f) == nil {
			if f.Data != nil {
				s.data = f.Data
			}
			if f.Seen != nil {
				s.seen = f.Seen
			}
			s.onFrom = f.OnFrom
		}
	}
	if s.onFrom == 0 {
		s.onFrom = time.Now().Unix()
		s.dirty = true
	}
	go func() {
		for range time.Tick(time.Minute) {
			s.tickOnline(time.Now())
			s.save()
		}
	}()
	return s
}

// Online: the owner's Moba connected (true) or went away (false).
func (s *OwnerStats) Online(site string, on bool, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := now.Unix()
	if from, ok := s.live[site]; ok {
		s.addOnline(site, from, t)
	}
	if on {
		s.live[site] = t
	} else {
		delete(s.live, site)
	}
	s.dirty = true
}

// tickOnline counts the time of connected owners up to now, so that a
// restart of the gateway loses at most a minute.
func (s *OwnerStats) tickOnline(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := now.Unix()
	for site, from := range s.live {
		s.addOnline(site, from, t)
		s.live[site] = t
		s.dirty = true
	}
}

// addOnline adds [from, to) to the days it falls on (local days, like the visits).
func (s *OwnerStats) addOnline(site string, from, to int64) {
	for from < to {
		f := time.Unix(from, 0)
		next := time.Date(f.Year(), f.Month(), f.Day()+1, 0, 0, 0, 0, f.Location()).Unix()
		end := min(next, to)
		day := f.Format("2006-01-02")
		days := s.data[site]
		if days == nil {
			days = map[string]*siteDay{}
			s.data[site] = days
		}
		d := days[day]
		if d == nil {
			d = &siteDay{}
			days[day] = d
		}
		d.On += end - from
		from = end
	}
}

func (s *OwnerStats) save() {
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return
	}
	cut := time.Now().AddDate(0, 0, -ownerStatsDays).Format("2006-01-02")
	old := time.Now().AddDate(0, 0, -30).Unix()
	for site, days := range s.data {
		for d := range days {
			if d < cut {
				delete(days, d)
			}
		}
		if len(days) == 0 {
			delete(s.data, site)
		}
	}
	for site, m := range s.seen {
		for h, t := range m {
			if t < old {
				delete(m, h)
			}
		}
		if len(m) == 0 {
			delete(s.seen, site)
		}
	}
	b, _ := json.Marshal(ownerStatsFile{s.data, s.seen, s.onFrom})
	s.dirty = false
	s.mu.Unlock()
	tmp := s.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, s.path)
	}
}

func bump(m map[string]int, k string) map[string]int {
	if m == nil {
		m = map[string]int{}
	}
	if _, ok := m[k]; !ok && len(m) >= ownerStatsKeys {
		k = otherKey
	}
	m[k]++
	return m
}

// Record one answered request of a site.
func (s *OwnerStats) Record(site, urlPath string, status int, n int64, page, bot bool, ref string) {
	day := time.Now().Format("2006-01-02")
	p := pageKey("/" + strings.TrimPrefix(urlPath, "/"))
	if len(p) > 200 {
		p = p[:200]
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	days := s.data[site]
	if days == nil {
		days = map[string]*siteDay{}
		s.data[site] = days
	}
	d := days[day]
	if d == nil {
		d = &siteDay{}
		days[day] = d
	}
	d.Bytes += n
	if page && !bot {
		switch {
		case status == http.StatusOK || status == http.StatusNotModified:
			d.Views++
			d.Pages = bump(d.Pages, p)
			if ref != "" {
				d.Refs = bump(d.Refs, ref)
			}
			if searchEngine(ref) {
				d.Search = bump(d.Search, p)
			}
		case status == http.StatusNotFound:
			d.NF++
			d.Miss = bump(d.Miss, p)
			if searchEngine(ref) {
				d.SMiss = bump(d.SMiss, p)
			}
		}
	}
	s.dirty = true
}

func (s *OwnerStats) Forget(site string) {
	s.mu.Lock()
	delete(s.data, site)
	delete(s.seen, site)
	delete(s.live, site)
	s.dirty = true
	s.mu.Unlock()
}

// Seen: a neighbour announced it keeps a copy of these sites.
func (s *OwnerStats) Seen(holder string, sites []string) {
	now := time.Now().Unix()
	s.mu.Lock()
	for _, site := range sites {
		m := s.seen[site]
		if m == nil {
			m = map[string]int64{}
			s.seen[site] = m
		}
		if len(m) < 200 || m[holder] != 0 {
			m[holder] = now
		}
	}
	s.dirty = true
	s.mu.Unlock()
}

// refHost: the domain of the page the visitor came from; "" for the site
// itself, for direct visits and for anything that is not a web address.
func refHost(referer, ownHost string) string {
	if referer == "" {
		return ""
	}
	// the Google app on Android sends android-app://com.google.android.googlequicksearchbox/
	if strings.HasPrefix(referer, "android-app://com.google.android.googlequicksearchbox") {
		return "google.com"
	}
	u, err := url.Parse(referer)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return ""
	}
	h := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	own := strings.TrimPrefix(strings.ToLower(hostOnly(ownHost)), "www.")
	if h == own || localHost(h) {
		return ""
	}
	if len(h) > 80 {
		h = h[:80]
	}
	return h
}

// searchEngine (0.17.0): the visitor came from a search (domain from refHost).
func searchEngine(h string) bool {
	if h == "" {
		return false
	}
	for _, p := range []string{"google.", "yandex.", "search.yahoo.", "yahoo."} {
		if strings.HasPrefix(h, p) {
			return true
		}
	}
	switch h {
	case "bing.com", "duckduckgo.com", "ecosia.org", "search.brave.com", "startpage.com", "qwant.com", "baidu.com", "yandex.com", "kagi.com", "search.seznam.cz":
		return true
	}
	return false
}

// pageKey (0.16.0): a folder's index.html is the same page as the folder.
func pageKey(p string) string {
	if p == "/index.html" || strings.HasSuffix(p, "/index.html") {
		return strings.TrimSuffix(p, "index.html")
	}
	return p
}

// localHost (0.16.0): the owner's own computer or home network (Moba's panel,
// the preview, a phone on the same WiFi): not where visitors come from.
func localHost(h string) bool {
	h = strings.Trim(strings.ToLower(h), "[]")
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") || h == "0.0.0.0" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified())
}

func hostOnly(h string) string {
	if i := strings.LastIndexByte(h, ':'); i > 0 && !strings.Contains(h[i:], "]") {
		return h[:i]
	}
	return h
}

// countingWriter remembers the status and how many bytes went out.
type countingWriter struct {
	http.ResponseWriter
	status int
	n      int64
}

func (c *countingWriter) WriteHeader(code int) {
	if c.status == 0 {
		c.status = code
	}
	c.ResponseWriter.WriteHeader(code)
}

func (c *countingWriter) Write(b []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	k, err := c.ResponseWriter.Write(b)
	c.n += int64(k)
	return k, err
}

func (c *countingWriter) Flush() {
	if f, ok := c.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// ---------- the owner's request ----------

type OwnerReq struct {
	PubKey string `json:"pubkey"`
	Time   int64  `json:"time"`
	Sig    string `json:"sig"`
}

func ownerSigningBytes(what, site string, t int64) []byte {
	return []byte(fmt.Sprintf("moba-owner-%s-v1\n%s\n%d", what, site, t))
}

func signOwnerReq(id *Identity, what string) OwnerReq {
	return signOwnerReqWhat(id, what, time.Now().Unix())
}

func signOwnerReqWhat(id *Identity, what string, t int64) OwnerReq {
	return OwnerReq{PubKey: id.PubB64(), Time: t,
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(id.Priv, ownerSigningBytes(what, id.SiteID(), t)))}
}

// verifyOwner returns the site of a valid owner request, or writes the error.
func verifyOwner(w http.ResponseWriter, r *http.Request, what string) (string, bool) {
	var req OwnerReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return "", false
	}
	pub, err := decodePub(req.PubKey)
	if err != nil {
		http.Error(w, "loš ključ", http.StatusBadRequest)
		return "", false
	}
	site := siteIDFromPub(pub)
	sig, err := base64.StdEncoding.DecodeString(req.Sig)
	if err != nil || !ed25519.Verify(pub, ownerSigningBytes(what, site, req.Time), sig) {
		http.Error(w, "potpis nije ispravan", http.StatusForbidden)
		return "", false
	}
	if d := time.Now().Unix() - req.Time; d > 600 || d < -600 {
		http.Error(w, "zahtev je zastareo (proveri sat na računaru)", http.StatusBadRequest)
		return "", false
	}
	return site, true
}

type kv struct {
	K string `json:"k"`
	N int    `json:"n"`
}

type StatDay struct {
	Day   string `json:"day"`
	Views int    `json:"views"`
	NF    int    `json:"nf"`
	Bytes int64  `json:"bytes"`
	On    int64  `json:"on"` // seconds the owner's Moba was connected
}

type CopyState struct {
	City   string `json:"city,omitempty"`
	Online bool   `json:"online"`
	State  string `json:"state"` // ok / old / bad / noanswer / offline
	Seen   int64  `json:"seen"`  // last time the neighbour was connected (unix)
}

type OwnerReport struct {
	Days   []StatDay `json:"days"`
	Pages  []kv      `json:"pages"`
	Refs   []kv      `json:"refs"`
	Direct int       `json:"direct"` // 0.16.0: views without another site before them (typed, apps, bookmarks)
	// 0.17.0: from search engines: pages, how many in all, addresses that do not exist
	Search      []kv        `json:"search"`
	SearchTotal int         `json:"search_total"`
	SearchMiss  []kv        `json:"search_miss"`
	Missing     []kv        `json:"missing"`
	Copies      []CopyState `json:"copies"`
	Want        int         `json:"want"`             // copy goal (0 = none)
	Version     int64       `json:"version"`          // the version the gateway accepted
	Since       string      `json:"since"`            // first day with data
	Google      *GSCReport  `json:"google,omitempty"` // 0.27.0: Search Console (gsc.go)
	// the owner's Moba connected in the last 30 days: seconds online of the
	// seconds counted (from when the gateway started counting, or the site's first day)
	OnlineSec int64 `json:"online_sec"`
	WindowSec int64 `json:"window_sec"`
}

func topN(m map[string]int, n int) []kv {
	out := make([]kv, 0, len(m))
	for k, v := range m {
		out = append(out, kv{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].N != out[j].N {
			return out[i].N > out[j].N
		}
		return out[i].K < out[j].K
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func (s *OwnerStats) Report(site string, days int) *OwnerReport {
	return s.reportAt(site, days, time.Now())
}

func (s *OwnerStats) reportAt(site string, days int, now time.Time) *OwnerReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	rep := &OwnerReport{Days: []StatDay{}}
	pages, refs, miss := map[string]int{}, map[string]int{}, map[string]int{}
	search, smiss := map[string]int{}, map[string]int{}
	for i := days - 1; i >= 0; i-- {
		day := now.AddDate(0, 0, -i).Format("2006-01-02")
		sd := StatDay{Day: day}
		if d := s.data[site][day]; d != nil {
			sd.Views, sd.NF, sd.Bytes, sd.On = d.Views, d.NF, d.Bytes, d.On
			for k, v := range d.Pages {
				pages[pageKey(k)] += v
			}
			for k, v := range d.Refs {
				if !localHost(k) { // older days may still have the owner's own computer
					refs[k] += v
				}
			}
			for k, v := range d.Miss {
				miss[k] += v
			}
			for k, v := range d.Search {
				search[k] += v // Record keeps pages as pageKey
				rep.SearchTotal += v
			}
			for k, v := range d.SMiss {
				smiss[k] += v
			}
		}
		rep.Days = append(rep.Days, sd)
	}
	for d := range s.data[site] {
		if rep.Since == "" || d < rep.Since {
			rep.Since = d
		}
	}
	rep.Pages, rep.Refs, rep.Missing = topN(pages, 15), topN(refs, 10), topN(miss, 15)
	rep.Search, rep.SearchMiss = topN(search, 50), topN(smiss, 15)
	// direct visits: every page view that did not come from another site
	rep.Direct = 0
	for _, d := range rep.Days {
		rep.Direct += d.Views
	}
	for _, v := range refs {
		rep.Direct -= v
	}
	if rep.Direct < 0 {
		rep.Direct = 0
	}
	// online: the part of today still running is counted too
	if from, ok := s.live[site]; ok && now.Unix() > from && len(rep.Days) > 0 {
		rep.Days[len(rep.Days)-1].On += now.Unix() - from
	}
	first := time.Date(now.Year(), now.Month(), now.Day()-(days-1), 0, 0, 0, 0, now.Location()).Unix()
	start := max(first, s.onFrom)
	if rep.Since != "" {
		if t, err := time.ParseInLocation("2006-01-02", rep.Since, now.Location()); err == nil {
			start = max(start, t.Unix())
		}
	}
	for _, d := range rep.Days {
		rep.OnlineSec += d.On
	}
	if w := now.Unix() - start; w > 0 {
		rep.WindowSec = w
		rep.OnlineSec = min(rep.OnlineSec, w)
	}
	return rep
}

func (g *Gateway) handleOwnerStats(w http.ResponseWriter, r *http.Request) {
	site, ok := verifyOwner(w, r, "stats")
	if !ok {
		return
	}
	rep := g.ownerStats.Report(site, 30)
	if st := g.store.Get(site); st != nil {
		rep.Version = st.Manifest.Version
	}
	rep.Copies = g.checkCopies(site)
	rep.Want = g.copyGoals.Get(site)
	rep.Google = g.gscReport(site, time.Now())
	writeJSON(w, rep)
}

// checkCopies asks every connected neighbour that keeps the site for one file
// and compares it with the accepted version. Neighbours seen in the last 30
// days but not connected now are listed as offline. Neighbours are shown only
// by the city they chose to show on the map, never by their site.
func (g *Gateway) checkCopies(site string) []CopyState {
	cached := g.store.Get(site)
	if cached != nil && isPrivate(cached.Manifest) {
		return []CopyState{} // private sites have no copies at neighbours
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
	online := map[string]bool{}
	for _, h := range holders {
		online[h.site] = true
	}
	// the file to ask for: index.html, or the smallest file of the version
	rel := ""
	if cached != nil {
		if _, ok := cached.Manifest.Files["index.html"]; ok && cached.Manifest.Files["index.html"].Size <= bigFile {
			rel = "index.html"
		} else {
			var best int64 = -1
			for p, f := range cached.Manifest.Files {
				if f.Size <= bigFile && (best < 0 || f.Size < best) {
					rel, best = p, f.Size
				}
			}
		}
	}
	if len(holders) > 20 {
		holders = shuffle(holders)[:20]
	}
	out := make([]CopyState, len(holders))
	var wg sync.WaitGroup
	for i, h := range holders {
		out[i] = CopyState{City: g.totals.CityName(h.site), Online: true, State: "noanswer", Seen: time.Now().Unix()}
		if rel == "" {
			continue
		}
		wg.Add(1)
		go func(i int, h *session) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://moba/"+rel, nil)
			resp, err := h.roundTrip(req, nil, site, "/"+rel, true)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			ver, _ := strconv.ParseInt(resp.Header.Get("X-Moba-Version"), 10, 64)
			if resp.StatusCode != http.StatusOK || (ver != 0 && ver < cached.Manifest.Version) {
				out[i].State = "old" // will be refreshed: the neighbour downloads the new version by itself
				return
			}
			b, err := io.ReadAll(io.LimitReader(resp.Body, cached.Manifest.Files[rel].Size+1))
			if err != nil {
				return
			}
			sum := sha256.Sum256(b)
			if hex.EncodeToString(sum[:]) == cached.Manifest.Files[rel].SHA256 {
				out[i].State = "ok"
			} else if ver == 0 {
				out[i].State = "old" // an older Moba that does not say its version: most likely an old copy
			} else {
				out[i].State = "bad"
				log.Printf("UPOZORENJE: kopija sajta %s kod komšije %s se ne poklapa (%s)", site, h.site, rel)
			}
		}(i, h)
	}
	wg.Wait()
	g.ownerStats.mu.Lock()
	for holder, t := range g.ownerStats.seen[site] {
		if !online[holder] && holder != site {
			out = append(out, CopyState{City: g.totals.CityName(holder), State: "offline", Seen: t})
		}
	}
	g.ownerStats.mu.Unlock()
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Online != out[j].Online {
			return out[i].Online
		}
		return out[i].Seen > out[j].Seen
	})
	return out
}
