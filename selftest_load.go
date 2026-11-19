package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
)

// visitsUnderLoad: limits per visitor address and per site, shedding when the
// gateway is overloaded (the owners' API keeps working), and a full disk:
// publications are refused, sites keep working.
func (t *selfTest) visitsUnderLoad() error {
	g := t.g
	saved := []float64{visitorRate, visitorBurst, siteRate, siteBurst}
	savedMax := visitsMax
	defer func() {
		visitorRate, visitorBurst, siteRate, siteBurst = saved[0], saved[1], saved[2], saved[3]
		visitsMax = savedMax
		g.visits = newVisitLimits()
	}()
	g.visits = newVisitLimits()
	visitorRate, visitorBurst, siteRate, siteBurst = 0.5, 5, 0.5, 1000
	tryPath := func(ip, site, p string) (*httptest.ResponseRecorder, bool) {
		r := httptest.NewRequest("GET", p, nil)
		r.RemoteAddr = ip + ":40000"
		w := httptest.NewRecorder()
		rel, ok := g.visit(w, r, site)
		if ok {
			rel()
		}
		return w, ok
	}
	try := func(ip, site string) (*httptest.ResponseRecorder, bool) {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = ip + ":40000"
		w := httptest.NewRecorder()
		rel, ok := g.visit(w, r, site)
		if ok {
			rel()
		}
		return w, ok
	}
	// one address: a burst passes, then 429 with Retry-After; another address is not affected
	for i := 0; i < 5; i++ {
		if _, ok := try("203.0.113.7", "a"); !ok {
			return fmt.Errorf("zahtev %d u okviru dozvoljenog naleta je odbijen", i+1)
		}
	}
	w, ok := try("203.0.113.7", "a")
	if ok || w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		return fmt.Errorf("adresa preko ograničenja: %d, Retry-After %q (treba 429 sa Retry-After)", w.Code, w.Header().Get("Retry-After"))
	}
	if _, ok := try("198.51.100.9", "a"); !ok {
		return errors.New("ograničenje jedne adrese je pogodilo i drugu")
	}
	if n := g.visits.now.Load(); n != 0 {
		return fmt.Errorf("odbijena poseta je ostala u brojaču poseta (%d), kapija bi se vremenom sama zatvorila", n)
	}
	for i := 0; i < 20; i++ { // the gateway's own proxy (no -trust-proxy) is not one visitor
		if _, ok := try("127.0.0.1", "a"); !ok {
			return errors.New("adresa 127.0.0.1 je ograničena kao jedan posetilac")
		}
	}
	// a class behind one address: 30 pages with 40 pictures each fit with the real limits
	g.visits = newVisitLimits()
	visitorRate, visitorBurst, siteRate, siteBurst = saved[0], saved[1], saved[2], saved[3]
	for i := 0; i < 30; i++ {
		if _, ok := tryPath("203.0.113.30", "skola", "/index.html"); !ok {
			return fmt.Errorf("razred iza jedne adrese: strana %d je odbijena", i+1)
		}
		for j := 0; j < 40; j++ {
			if _, ok := tryPath("203.0.113.30", "skola", fmt.Sprintf("/slike/%d.jpg", j)); !ok {
				return fmt.Errorf("razred iza jedne adrese: slika %d na strani %d je odbijena", j+1, i+1)
			}
		}
	}
	// … but a script that hammers pages from one address is stopped
	hit := false
	for i := 0; i < 400 && !hit; i++ {
		_, ok := tryPath("203.0.113.31", "skola", fmt.Sprintf("/strana-%d.html", i))
		hit = !ok
	}
	if !hit {
		return errors.New("400 strana odjednom sa jedne adrese nije zaustavljeno")
	}
	visitorRate, visitorBurst, siteRate, siteBurst = 0.5, 5, 0.5, 1000

	// one site: over its rate 503, other sites are not affected
	g.visits = newVisitLimits()
	visitorBurst, siteBurst = 1000, 3
	for i := 0; i < 3; i++ {
		if _, ok := try(fmt.Sprintf("192.0.2.%d", i+1), "preplavljen"); !ok {
			return errors.New("sajt je odbijen pre svog ograničenja")
		}
	}
	if w, ok := try("192.0.2.50", "preplavljen"); ok || w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" {
		return fmt.Errorf("sajt preko ograničenja: %d (treba 503 sa Retry-After)", w.Code)
	}
	if _, ok := try("192.0.2.51", "drugi"); !ok {
		return errors.New("preplavljen sajt je zaustavio i drugi sajt")
	}
	// over the real server: the site's visitors get 503, the owners' API still answers
	g.visits = newVisitLimits()
	siteBurst = 1
	if a, err := t.page(t.site(), "/"); err != nil || a.code != 200 {
		return fmt.Errorf("prva poseta: %v %d", err, a.code)
	}
	a, err := t.page(t.site(), "/")
	if err != nil || a.code != 503 || a.hdr.Get("Retry-After") == "" {
		return fmt.Errorf("sajt preko ograničenja preko pravog servera: %v %d", err, a.code)
	}
	if r, err := stClient.Get(t.gwURL + "/_moba/api/public"); err != nil || r.StatusCode != 200 {
		return errors.New("API kapije ne odgovara dok je sajt preopterećen")
	} else {
		r.Body.Close()
	}
	// the whole gateway: above visitsMax new visits 503 at once; the API keeps working
	g.visits = newVisitLimits()
	siteBurst, visitsMax = 1000, 1
	held := httptest.NewRecorder()
	rel, ok := g.visit(held, httptest.NewRequest("GET", "/", nil), "a")
	if !ok {
		return errors.New("prva poseta je odbijena")
	}
	if w, ok := try("192.0.2.60", "b"); ok || w.Code != 503 {
		return errors.New("kapija preko ukupnog ograničenja prima nove posete")
	}
	if r, err := stClient.Get(t.gwURL + "/_moba/api/public"); err != nil || r.StatusCode != 200 {
		return errors.New("API kapije ne odgovara dok su posete preko ograničenja")
	} else {
		r.Body.Close()
	}
	rel()
	if _, ok := try("192.0.2.61", "b"); !ok {
		return errors.New("posle oslobađanja mesta poseta je i dalje odbijena")
	}
	if g.visits.now.Load() != 0 {
		return fmt.Errorf("brojač poseta posle svih zahteva nije 0 nego %d", g.visits.now.Load())
	}
	shed := g.visits.shed.Load()
	visitsMax = savedMax

	// a full disk: publications are refused (507), the site still works
	space := g.disk.space
	defer func() { g.disk.space = space; g.disk.reset() }()
	g.disk.space = func(string) (int64, int64) { return 100 << 20, 100 << 30 }
	g.disk.reset()
	extra := filepath.Join(t.siteDir(), "disk-proba.html")
	os.WriteFile(extra, []byte("<!doctype html><title>Proba diska</title><p>nova strana"), 0o644) // #nosec G306 -- privremeni fajl selftesta
	defer func() { os.Remove(extra); t.owner.Publish(t.siteDir()) }()
	if _, err := t.owner.Publish(t.siteDir()); err != nil {
		return err
	}
	t.owner.mu.Lock()
	warn := t.owner.publishWarn
	t.owner.mu.Unlock()
	if !strings.Contains(warn, "nema mesta") {
		return fmt.Errorf("objava na pun disk: vlasnik ne vidi da kapija nema mesta (%q)", warn)
	}
	if a, _ := t.page(t.site(), "/disk-proba.html"); a.code == 200 {
		return errors.New("objava je prošla iako je disk pun")
	}
	if a, err := t.page(t.site(), "/"); err != nil || a.code != 200 {
		return errors.New("sajt ne radi dok je disk pun")
	}
	wr := httptest.NewRecorder()
	g.handleRecoveryPut(wr, httptest.NewRequest("POST", "/_moba/api/oporavak", strings.NewReader("{}")))
	if wr.Code != http.StatusInsufficientStorage {
		return fmt.Errorf("kopija za oporavak na pun disk: %d (treba 507)", wr.Code)
	}
	sec := httptest.NewRecorder()
	g.adminSecurity(sec, httptest.NewRequest("GET", "/", nil))
	var st struct {
		Crit bool  `json:"disk_critical"`
		Shed int64 `json:"visits_shed"`
	}
	json.Unmarshal(sec.Body.Bytes(), &st)
	if !st.Crit || st.Shed != shed || shed == 0 {
		return fmt.Errorf("upravljanje ne pokazuje pun disk ili odbijene posete: %s", sec.Body.String())
	}
	// enough space again (also by share of the disk: 1% of it is too little)
	g.disk.space = func(string) (int64, int64) { return 1 << 30, 100 << 30 }
	g.disk.reset()
	if !g.disk.critical() {
		return errors.New("1% slobodnog prostora nije prepoznat kao pun disk")
	}
	g.disk.space = func(string) (int64, int64) { return 20 << 30, 100 << 30 }
	g.disk.reset()
	if _, err := t.owner.Publish(t.siteDir()); err != nil {
		return fmt.Errorf("posle oslobađanja diska objava i dalje ne prolazi: %v", err)
	}
	if a, err := t.page(t.site(), "/disk-proba.html"); err != nil || a.code != 200 {
		return errors.New("posle oslobađanja diska nova strana nije objavljena")
	}
	t.owner.mu.Lock()
	warn = t.owner.publishWarn
	t.owner.mu.Unlock()
	if warn != "" {
		return fmt.Errorf("posle uspešne objave upozorenje je ostalo: %q", warn)
	}
	return nil
}
