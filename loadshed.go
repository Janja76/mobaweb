package main

import (
	"math"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Visits under load (0.13.8). Only visitors' requests to sites are limited here;
// tunnels, the owners' Moba (API, publishing), forms and management take other
// paths, so they keep working when the sites are flooded (they have priority).
//
//   - Rate per visitor address (all sites together): a page counts 1, a picture,
//     style, script or font 0.1, so a whole class or office behind one address
//     (30 people opening a page with its pictures at once) fits, while a script
//     that hammers pages from one address gets 429.
//   - Rate per site: one site's flood (or a popular moment) does not use up the
//     gateway for the others: 503 + Retry-After for that site only.
//   - Visits at the same time on the whole gateway: above the limit new visits
//     get 503 at once instead of slowing everything down.
//   - Disk: when it is almost full, publications are refused (507) so the disk
//     does not fill up completely; sites, messages and the gateway keep working.

var (
	visitorRate  = 20.0  // pages per second, per visitor address (a picture counts 0.1)
	visitorBurst = 200.0 // … this many at once (a class of 30 opening a page with 40 pictures: 150)
	assetCost    = 0.1
	siteRate     = 300.0 // requests per second, per site
	siteBurst    = 3000.0
	visitsMax    = int64(600) // visits served at the same time, whole gateway

	diskCriticalBytes = int64(512 << 20) // below this much free space…
	diskCriticalPct   = 2.0              // … or this share of the disk: no new publications
)

// tokenBuckets: a token bucket per key; idle full buckets are dropped.
type tokenBuckets struct {
	mu sync.Mutex
	m  map[string]*tokenBucket
}

type tokenBucket struct {
	tokens float64
	last   time.Time
}

func newTokenBuckets() *tokenBuckets { return &tokenBuckets{m: map[string]*tokenBucket{}} }

// take: one request for key; ok=false with how long until the next one may pass.
func (b *tokenBuckets) take(key string, cost, rate, burst float64, now time.Time) (bool, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := b.m[key]
	if t == nil {
		if len(b.m) >= 20000 {
			b.sweep(rate, burst, now)
		}
		t = &tokenBucket{tokens: burst, last: now}
		b.m[key] = t
	}
	t.tokens = math.Min(burst, t.tokens+now.Sub(t.last).Seconds()*rate)
	t.last = now
	if t.tokens >= cost {
		t.tokens -= cost
		return true, 0
	}
	return false, time.Duration((cost - t.tokens) / rate * float64(time.Second))
}

// sweep drops the buckets that would be full again (nobody used them for a while).
func (b *tokenBuckets) sweep(rate, burst float64, now time.Time) {
	full := time.Duration(burst / rate * float64(time.Second))
	for k, t := range b.m {
		if now.Sub(t.last) > full {
			delete(b.m, k)
		}
	}
}

func (b *tokenBuckets) size() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.m)
}

type visitLimits struct {
	byIP   *tokenBuckets
	bySite *tokenBuckets
	now    atomic.Int64 // visits being served
	shed   atomic.Int64 // refused since start (for the management page)
}

func newVisitLimits() *visitLimits {
	return &visitLimits{byIP: newTokenBuckets(), bySite: newTokenBuckets()}
}

func retrySeconds(d time.Duration) string {
	s := int(math.Ceil(d.Seconds()))
	if s < 1 {
		s = 1
	}
	return strconv.Itoa(s)
}

// visit: may this visit be served now? ok=false: already answered (429 or 503).
func (g *Gateway) visit(w http.ResponseWriter, r *http.Request, site string) (release func(), ok bool) {
	v := g.visits
	if v.now.Add(1) > visitsMax {
		v.now.Add(-1)
		v.shed.Add(1)
		w.Header().Set("Retry-After", "10")
		http.Error(w, "Kapija je trenutno preopterećena. Pokušaj ponovo za nekoliko sekundi.", http.StatusServiceUnavailable)
		return nil, false
	}
	refuse := func(code int, wait time.Duration, msg string) (func(), bool) {
		v.now.Add(-1)
		v.shed.Add(1)
		w.Header().Set("Retry-After", retrySeconds(wait))
		http.Error(w, msg, code)
		return nil, false
	}
	now := time.Now()
	// one address behind the gateway's own proxy (no -trust-proxy) would be everybody: not limited per address then
	if ip := g.clientIP(r); ip != "" && !isLoopbackIP(ip) {
		cost := 1.0
		if isAsset(r.URL.Path) {
			cost = assetCost
		}
		if ok, wait := v.byIP.take(ip, cost, visitorRate, visitorBurst, now); !ok {
			return refuse(http.StatusTooManyRequests, wait, "Previše zahteva sa tvoje adrese. Sačekaj par sekundi.")
		}
	}
	if ok, wait := v.bySite.take(site, 1, siteRate, siteBurst, now); !ok {
		return refuse(http.StatusServiceUnavailable, wait, "Sajt trenutno ima previše poseta. Pokušaj ponovo za nekoliko sekundi.")
	}
	return func() { v.now.Add(-1) }, true
}

func isLoopbackIP(s string) bool {
	ip := net.ParseIP(s)
	return ip != nil && ip.IsLoopback()
}

// diskGuard: is the data disk almost full? Checked at most every 10 seconds.
type diskGuard struct {
	dir   string
	mu    sync.Mutex
	at    time.Time
	crit  bool
	free  int64
	total int64
	space func(string) (int64, int64) // diskSpace; the selftest replaces it
	told  time.Time                   // when the operator was last told
}

func (d *diskGuard) critical() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if time.Since(d.at) > 10*time.Second {
		d.free, d.total = d.space(d.dir)
		d.at = time.Now()
		d.crit = d.total > 0 && (d.free < diskCriticalBytes || float64(d.free)*100/float64(d.total) < diskCriticalPct)
	}
	return d.crit
}

func (d *diskGuard) reset() {
	d.mu.Lock()
	d.at = time.Time{}
	d.mu.Unlock()
}

func diskFullError(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "3600")
	http.Error(w, "Kapija trenutno nema mesta na disku za nove objave. Sajtovi i dalje rade; operater je obavešten.", http.StatusInsufficientStorage)
}

// diskFullNow: the disk is almost full; the operator gets a mail about it (at most once a day).
func (g *Gateway) diskFullNow() bool {
	if !g.disk.critical() {
		return false
	}
	g.disk.mu.Lock()
	tell := time.Since(g.disk.told) > 24*time.Hour
	if tell {
		g.disk.told = time.Now()
	}
	free := g.disk.free
	g.disk.mu.Unlock()
	if tell {
		go func() {
			body := "Na disku kapije je ostalo " + strconv.FormatInt(free>>20, 10) + " MB. Nove objave se odbijaju dok se ne oslobodi mesto; sajtovi, poruke i upravljanje i dalje rade.\n\nNa serveru: sudo du -sh /var/lib/moba/* /var/backups/moba | sort -h  (STA-KAD.md, „Pun disk“)."
			notifyOperatorDirect(g.dataDir, "Moba: disk kapije je skoro pun", body)
		}()
	}
	return true
}

// publishSlot: a place for a publication (publish, preview link, scheduled
// version), but none while the disk is almost full.
func (g *Gateway) publishSlot(w http.ResponseWriter, r *http.Request) (release func(), ok bool) {
	if g.diskFullNow() {
		diskFullError(w)
		return nil, false
	}
	return g.limits.publishSlot(w, g.clientIP(r))
}

// isAsset: a picture, style, script, font or video: part of a page, cheap from the cache.
func isAsset(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".svg", ".ico", ".css", ".js", ".mjs", ".woff", ".woff2", ".ttf", ".otf", ".mp4", ".webm", ".mp3", ".map":
		return true
	}
	return false
}
