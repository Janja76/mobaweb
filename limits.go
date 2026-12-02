package main

import (
	"io"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Load limits of the gateway (0.10.37).
//
//   - Publishing holds a whole bundle in memory while it is checked, so only a few
//     run at once (and at most two from one address); the rest wait a little and
//     then get 503 + Retry-After, which Moba shows as "try again in a minute".
//   - Every site may use only so many requests at the same time; above that,
//     visitors of that site wait briefly and then get 503. So one site under a
//     flood (or one slow owner's computer) cannot use up the gateway for the others.
//   - Reading a request has a deadline: a client that sends a body very slowly
//     cannot hold a connection forever.

// The publishing limits are read by request handlers while the self-test may
// change them, so they are atomic (0.29.0: go test -race).
var (
	publishMax       = tunable(3)                       // publications checked at the same time
	publishPerIP     = tunable(2)                       // … of them from one address
	publishWait      = tunable(int64(10 * time.Second)) // how long a publication may wait for its turn
	publishReadLimit = tunable(int64(10 * time.Minute)) // a whole bundle must arrive within this time
	siteMax          = 48                               // requests of one site served at the same time
	siteWait         = 3 * time.Second                  // how long a visitor waits for a free place
	bodyReadLimit    = time.Minute                      // other requests: the body within a minute
)

type loadLimits struct {
	publish chan struct{}

	mu    sync.Mutex
	perIP map[string]int
	sites map[string]*siteGate
}

func newLoadLimits() *loadLimits {
	return &loadLimits{publish: make(chan struct{}, publishMax.Load()), perIP: map[string]int{}, sites: map[string]*siteGate{}}
}

func tryAcquire(c chan struct{}, d time.Duration) bool {
	select {
	case c <- struct{}{}:
		return true
	default:
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case c <- struct{}{}:
		return true
	case <-t.C:
		return false
	}
}

// publishSlot reserves a place for one publication; ok=false: answered with 503.
func (l *loadLimits) publishSlot(w http.ResponseWriter, ip string) (release func(), ok bool) {
	l.mu.Lock()
	if ip != "" && int64(l.perIP[ip]) >= publishPerIP.Load() {
		l.mu.Unlock()
		busy(w, 30, "S ove adrese se već objavljuje. Sačekaj da se završi, pa pokušaj ponovo.")
		return nil, false
	}
	l.perIP[ip]++
	l.mu.Unlock()
	undoIP := func() {
		l.mu.Lock()
		if l.perIP[ip]--; l.perIP[ip] <= 0 {
			delete(l.perIP, ip)
		}
		l.mu.Unlock()
	}
	if !tryAcquire(l.publish, time.Duration(publishWait.Load())) {
		undoIP()
		busy(w, 60, "Kapija upravo prima druge objave. Pokušaj ponovo za minut.")
		return nil, false
	}
	return func() { <-l.publish; undoIP() }, true
}

// siteSlot reserves a place for one request of a site; ok=false: answered with 503.
// A site's entry lives only while someone uses or waits for it, so requests for
// made-up names do not fill the memory.
func (l *loadLimits) siteSlot(w http.ResponseWriter, site string) (release func(), ok bool) {
	l.mu.Lock()
	e := l.sites[site]
	if e == nil {
		e = &siteGate{c: make(chan struct{}, siteMax)}
		l.sites[site] = e
	}
	e.users++
	l.mu.Unlock()
	leave := func() {
		l.mu.Lock()
		if e.users--; e.users == 0 {
			delete(l.sites, site)
		}
		l.mu.Unlock()
	}
	if !tryAcquire(e.c, siteWait) {
		leave()
		busy(w, 5, "Sajt je trenutno preopterećen. Pokušaj ponovo za nekoliko sekundi.")
		return nil, false
	}
	return func() { <-e.c; leave() }, true
}

type siteGate struct {
	c     chan struct{}
	users int // holding or waiting
}

func (l *loadLimits) siteInUse(site string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := l.sites[site]; e != nil {
		return len(e.c)
	}
	return 0
}

func (l *loadLimits) siteEntries() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.sites)
}

func busy(w http.ResponseWriter, retry int, msg string) {
	w.Header().Set("Retry-After", strconv.Itoa(retry))
	http.Error(w, msg, http.StatusServiceUnavailable)
}

// gatewayServer: the HTTP server of the gateway, with the limits that do not
// break the long-lived connections (no global ReadTimeout/WriteTimeout: the
// tunnels and large downloads would be cut off).
func gatewayServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}

// limitBody: a request with a body must deliver it within d. The deadline is
// lifted as soon as the body has been read, so a long answer (a large file to a
// slow visitor) is not cut off. Requests without a body are not touched.
func limitBody(w http.ResponseWriter, r *http.Request, d time.Duration) {
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
		return
	}
	rc := http.NewResponseController(w)
	if rc.SetReadDeadline(time.Now().Add(d)) != nil {
		return
	}
	r.Body = &deadlineBody{ReadCloser: r.Body, rc: rc}
}

type deadlineBody struct {
	io.ReadCloser
	rc   *http.ResponseController
	done bool
}

func (b *deadlineBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && !b.done {
		b.done = true
		b.rc.SetReadDeadline(time.Time{})
	}
	return n, err
}

func tunable(v int64) *atomic.Int64 {
	a := new(atomic.Int64)
	a.Store(v)
	return a
}
