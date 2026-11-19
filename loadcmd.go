package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// moba loadtest (0.11.1): a short load test against a real gateway over the
// internet. Visitors (10, 50, 100 at the same time) open pages of ONE site, and
// meanwhile the gateway's own address is measured: one busy site must not slow
// down the gateway (and so the other sites). Only for your own site.

const loadUA = "Moba-proba-opterecenja/1 (bot)" // "bot": not counted in the site's statistics

type loadLevel struct {
	Clients            int
	Requests, OK, Busy int // Busy = 503 or 429 (the gateway's limits for visits)
	Errors             int
	FirstError         string
	Bytes              int64
	P50, P95, Max      time.Duration
	GwProbes, GwFail   int
	GwP95, GwMax       time.Duration
	Elapsed            time.Duration
}

type loadOptions struct {
	site     string // https://ime.mobaweb.rs
	gateway  string // https://mobaweb.net
	paths    []string
	levels   []int
	duration time.Duration
	dialTo   string // selftest: every connection goes to this address
}

func (o loadOptions) client(n int) *http.Client {
	tr := &http.Transport{MaxIdleConns: n * 2, MaxIdleConnsPerHost: n * 2, IdleConnTimeout: 30 * time.Second, ForceAttemptHTTP2: true}
	if o.dialTo != "" {
		d := &net.Dialer{}
		tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return d.DialContext(ctx, network, o.dialTo)
		}
	}
	return &http.Client{Transport: tr, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func pct(ds []time.Duration, p float64) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	i := int(float64(len(ds)-1) * p)
	return ds[i]
}

func runLoadLevel(o loadOptions, n int) loadLevel {
	lv := loadLevel{Clients: n}
	c := o.client(n)
	defer c.CloseIdleConnections()
	stop := time.Now().Add(o.duration)
	var mu sync.Mutex
	var lat []time.Duration
	var reqs, ok, busy, errs atomic.Int64
	var bytes atomic.Int64
	var wg sync.WaitGroup
	start := time.Now()
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for k := w; time.Now().Before(stop); k++ {
				p := o.paths[k%len(o.paths)]
				req, _ := http.NewRequest("GET", strings.TrimSuffix(o.site, "/")+p, nil)
				req.Header.Set("User-Agent", loadUA)
				t0 := time.Now()
				resp, err := c.Do(req)
				reqs.Add(1)
				if err != nil {
					errs.Add(1)
					mu.Lock()
					if lv.FirstError == "" {
						lv.FirstError = err.Error()
					}
					mu.Unlock()
					time.Sleep(100 * time.Millisecond)
					continue
				}
				nb, _ := io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				d := time.Since(t0)
				bytes.Add(nb)
				switch {
				case resp.StatusCode == 200 || resp.StatusCode == 304:
					ok.Add(1)
					mu.Lock()
					lat = append(lat, d)
					mu.Unlock()
				case resp.StatusCode == 503 || resp.StatusCode == 429:
					busy.Add(1)
					time.Sleep(200 * time.Millisecond)
				default:
					errs.Add(1)
					mu.Lock()
					if lv.FirstError == "" {
						lv.FirstError = fmt.Sprintf("%s: status %d", p, resp.StatusCode)
					}
					mu.Unlock()
				}
			}
		}(w)
	}
	// meanwhile: the gateway itself, five times a second
	var gl []time.Duration
	gc := o.client(1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for time.Now().Before(stop) {
			req, _ := http.NewRequest("GET", strings.TrimSuffix(o.gateway, "/")+"/_moba/api/public", nil)
			req.Header.Set("User-Agent", loadUA)
			t0 := time.Now()
			resp, err := gc.Do(req)
			lv.GwProbes++
			if err != nil || resp.StatusCode != 200 {
				lv.GwFail++
			} else {
				io.Copy(io.Discard, resp.Body)
				gl = append(gl, time.Since(t0))
			}
			if resp != nil {
				resp.Body.Close()
			}
			time.Sleep(200 * time.Millisecond)
		}
	}()
	wg.Wait()
	<-done
	lv.Elapsed = time.Since(start)
	lv.Requests, lv.OK, lv.Busy, lv.Errors, lv.Bytes = int(reqs.Load()), int(ok.Load()), int(busy.Load()), int(errs.Load()), bytes.Load()
	lv.P50, lv.P95, lv.Max = pct(lat, 0.5), pct(lat, 0.95), pct(lat, 1)
	lv.GwP95, lv.GwMax = pct(gl, 0.95), pct(gl, 1)
	return lv
}

func ms(d time.Duration) string { return fmt.Sprintf("%d ms", d.Milliseconds()) }

// loadVerdict: problems that mean the gateway did not hold up (busy answers are not one of them)
func loadVerdict(lv loadLevel) []string {
	var p []string
	if lv.Errors > 0 {
		p = append(p, fmt.Sprintf("%d grešaka (%s)", lv.Errors, lv.FirstError))
	}
	if lv.OK == 0 {
		p = append(p, "nijedan uspešan odgovor")
	}
	if lv.GwFail > 0 {
		p = append(p, fmt.Sprintf("kapija nije odgovorila %d od %d puta", lv.GwFail, lv.GwProbes))
	}
	if lv.GwP95 > 2*time.Second {
		p = append(p, "kapija je usporila ("+ms(lv.GwP95)+" za 95% provera)")
	}
	return p
}

func runLoadTest(o loadOptions, out io.Writer) ([]loadLevel, bool) {
	if len(o.paths) == 0 {
		o.paths = []string{"/"}
	}
	fmt.Fprintf(out, "Proba opterećenja: sajt %s, kapija %s, po %s za svaki nivo\n", o.site, o.gateway, o.duration)
	var res []loadLevel
	good := true
	for _, n := range o.levels {
		lv := runLoadLevel(o, n)
		res = append(res, lv)
		mb := float64(lv.Bytes) / (1 << 20) / lv.Elapsed.Seconds()
		fmt.Fprintf(out, "\n%d posetilaca odjednom: %d zahteva, uspešno %d, ograničeno (503/429) %d, greške %d, %.1f MB/s\n", n, lv.Requests, lv.OK, lv.Busy, lv.Errors, mb)
		fmt.Fprintf(out, "  odgovor sajta: polovina za %s, 95%% za %s, najduže %s\n", ms(lv.P50), ms(lv.P95), ms(lv.Max))
		fmt.Fprintf(out, "  kapija u isto vreme: 95%% za %s, najduže %s (%d provera, neuspelih %d)\n", ms(lv.GwP95), ms(lv.GwMax), lv.GwProbes, lv.GwFail)
		if p := loadVerdict(lv); len(p) > 0 {
			good = false
			fmt.Fprintf(out, "  ✗ %s\n", strings.Join(p, "; "))
		} else {
			fmt.Fprintln(out, "  ✓ sajt odgovara, kapija nije zagušena")
		}
		time.Sleep(time.Second)
	}
	if good {
		fmt.Fprintln(out, "\nRezultat: kapija je izdržala sve nivoe.")
	} else {
		fmt.Fprintln(out, "\nRezultat: ima problema (vidi ✗ iznad).")
	}
	fmt.Fprintln(out, "„Ograničeno (503/429)“ nije greška: kapija ograničava posete (sa jedne adrese do 25 zahteva u sekundi, po sajtu 150 u sekundi i 48 odjednom), a višak dobija „pokušaj ponovo“. Proba sa jednog računara zato brzo stigne do ograničenja po adresi; važno je da adresa kapije i dalje brzo odgovara.")
	return res, good
}

func loadOptionsFromArgs(site, gateway, paths, levels string, dur time.Duration) (loadOptions, error) {
	o := loadOptions{site: site, gateway: gateway, duration: dur}
	u, err := url.Parse(site)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return o, fmt.Errorf("adresa sajta nije ispravna: %q (npr. https://ime.mobaweb.rs)", site)
	}
	if g, err := url.Parse(gateway); err != nil || g.Host == "" {
		return o, fmt.Errorf("adresa kapije nije ispravna: %q", gateway)
	}
	for _, p := range strings.Split(paths, ",") {
		if p = strings.TrimSpace(p); p != "" {
			if !strings.HasPrefix(p, "/") {
				p = "/" + p
			}
			o.paths = append(o.paths, p)
		}
	}
	for _, s := range strings.Split(levels, ",") {
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(s), "%d", &n); err != nil || n < 1 || n > 200 {
			return o, fmt.Errorf("broj posetilaca mora biti 1–200: %q", s)
		}
		o.levels = append(o.levels, n)
	}
	if dur < time.Second || dur > 30*time.Second {
		return o, fmt.Errorf("trajanje po nivou: od 1 do 30 sekundi")
	}
	return o, nil
}

func defaultGatewayOr(def string) string {
	if defaultGateway != "" {
		return defaultGateway
	}
	return def
}
