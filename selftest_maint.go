package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

// maintenanceMode (0.13.27): while the operator has maintenance on, every site
// answers 503 with the maintenance page and the expected return; the gateway's
// own addresses keep working; off, the sites are back.
func (t *selfTest) maintenanceMode() error {
	g := t.g
	admin := func(body string) (int, string) {
		rec := httptest.NewRecorder()
		m := http.MethodGet
		var rd io.Reader
		if body != "" {
			m, rd = http.MethodPost, strings.NewReader(body)
		}
		g.adminMaint(rec, httptest.NewRequest(m, "/_moba/admin/odrzavanje", rd))
		return rec.Code, rec.Body.String()
	}
	defer g.maint.set(Maintenance{})
	a, err := t.visit("GET", t.site(), "/", nil, nil)
	if err != nil || a.code != 200 {
		return fmt.Errorf("sajt pre održavanja: %d %v", a.code, err)
	}
	if code, _ := admin(`{"on":true,"minutes":2}`); code != http.StatusBadRequest {
		return errors.New("prihvaćena procena kraća od 5 minuta")
	}
	if code, body := admin(`{"on":true,"minutes":90,"note":"Nadogradnja servera"}`); code != 200 {
		return fmt.Errorf("uključivanje održavanja: %d %s", code, body)
	}
	m := g.maint.get()
	if !m.On || m.Until-m.Since != 90*60 {
		return fmt.Errorf("stanje održavanja: %+v", m)
	}
	a, _ = t.visit("GET", t.site(), "/", nil, nil)
	if a.code != http.StatusServiceUnavailable || !strings.Contains(a.body, "Održavanje servera u toku") || !strings.Contains(a.body, "Nadogradnja servera") || !strings.Contains(a.body, whenSR(m.Until, time.Now())) {
		return fmt.Errorf("sajt za vreme održavanja: %d", a.code)
	}
	if a.hdr.Get("Retry-After") == "" {
		return errors.New("odgovor za vreme održavanja nema Retry-After")
	}
	a, _ = t.visit("POST", t.site(), "/_forms/kontakt", strings.NewReader("ime=x"), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if a.code != http.StatusServiceUnavailable || !strings.Contains(a.body, "održavanju") {
		return fmt.Errorf("forma za vreme održavanja: %d", a.code)
	}
	if a, _ = t.visit("GET", "", "/_moba/api/public", nil, nil); a.code != 200 {
		return fmt.Errorf("kapija za vreme održavanja ne odgovara: %d", a.code)
	}
	if info := g.accountInfo(t.owner.id.SiteID()); !info.Maint || info.MaintUntil != m.Until || info.MaintNote != "Nadogradnja servera" {
		return fmt.Errorf("Moba ne saznaje za održavanje: %+v", info)
	}
	// a new estimate keeps the start; past the estimate the page says it takes longer
	since := m.Since
	g.maint.set(Maintenance{On: true, Since: since - 7200, Until: time.Now().Unix() - 60})
	a, _ = t.visit("GET", t.site(), "/", nil, nil)
	if !strings.Contains(a.body, "duže nego što smo očekivali") {
		return errors.New("posle procenjenog vremena stranica ne kaže da traje duže")
	}
	admin(`{"on":true,"minutes":30}`)
	if m2 := g.maint.get(); m2.Since != since-7200 {
		return errors.New("nova procena je pomerila početak održavanja")
	}
	// survives a restart of the gateway
	if openMaint(g.dataDir).get().On != true {
		return errors.New("održavanje nije sačuvano na disku")
	}
	if code, _ := admin(`{"on":false}`); code != 200 {
		return errors.New("isključivanje održavanja")
	}
	if a, _ = t.visit("GET", t.site(), "/", nil, nil); a.code != 200 {
		return fmt.Errorf("sajt posle održavanja: %d", a.code)
	}
	if info := g.accountInfo(t.owner.id.SiteID()); info.Maint {
		return errors.New("Moba i dalje misli da je održavanje")
	}
	return nil
}
