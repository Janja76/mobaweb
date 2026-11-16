package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOwnerStats(t *testing.T) {
	s := openOwnerStats(t.TempDir())
	s.Record("abc", "/", 200, 1000, true, false, refHost("https://www.google.com/search?q=x", "abc.mobaweb.rs"))
	s.Record("abc", "/", 304, 0, true, false, refHost("https://abc.mobaweb.rs/onama", "abc.mobaweb.rs"))
	s.Record("abc", "/onama.html", 200, 500, true, false, "")
	s.Record("abc", "/img/a.jpg", 200, 9000, false, false, "")
	s.Record("abc", "/", 200, 1000, true, true, "") // robot: bytes only
	s.Record("abc", "/nema", 404, 100, true, false, "")
	s.Record("xyz", "/", 200, 1, true, false, "")
	r := s.Report("abc", 30)
	d := r.Days[len(r.Days)-1]
	if d.Views != 3 || d.NF != 1 || d.Bytes != 11600 {
		t.Fatalf("day %+v", d)
	}
	if len(r.Pages) != 2 || r.Pages[0].K != "/" || r.Pages[0].N != 2 {
		t.Errorf("pages %+v", r.Pages)
	}
	if len(r.Refs) != 1 || r.Refs[0].K != "google.com" {
		t.Errorf("refs %+v", r.Refs) // own site and direct visits are not referrers
	}
	if len(r.Missing) != 1 || r.Missing[0].K != "/nema" {
		t.Errorf("missing %+v", r.Missing)
	}
	for _, bad := range []string{"android-app://x", "javascript:alert(1)", "not a url"} {
		if refHost(bad, "a") != "" {
			t.Errorf("refHost(%q) should be empty", bad)
		}
	}
	// many distinct pages fold into one "other" entry
	for i := 0; i < ownerStatsKeys+50; i++ {
		s.Record("many", "/p"+string(rune('a'+i%26))+string(rune('a'+i/26)), 200, 1, true, false, "")
	}
	if n := len(s.data["many"][r.Days[len(r.Days)-1].Day].Pages); n > ownerStatsKeys+1 { // + the "other" entry
		t.Errorf("pages kept: %d", n)
	}
}

func TestOwnerRequest(t *testing.T) {
	id, _ := loadOrCreateIdentity(t.TempDir())
	other, _ := loadOrCreateIdentity(t.TempDir())
	check := func(req OwnerReq, what string) (string, int) {
		b, _ := json.Marshal(req)
		w := httptest.NewRecorder()
		site, _ := verifyOwner(w, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(b)), what)
		return site, w.Code
	}
	if site, code := check(signOwnerReq(id, "stats"), "stats"); site != id.SiteID() || code != 200 {
		t.Errorf("valid request refused: %q %d", site, code)
	}
	if _, code := check(signOwnerReq(id, "unpublish"), "stats"); code != http.StatusForbidden {
		t.Errorf("signature for another purpose accepted: %d", code)
	}
	forged := signOwnerReq(other, "stats")
	forged.PubKey = id.PubB64()
	if _, code := check(forged, "stats"); code != http.StatusForbidden {
		t.Errorf("someone else's signature accepted: %d", code)
	}
	old := signOwnerReq(id, "stats")
	old.Time -= 3600
	if _, code := check(old, "stats"); code == 200 {
		t.Error("old request accepted")
	}
}

func TestClientIPCloudflare(t *testing.T) {
	g := &Gateway{trustProxy: true}
	req := func(xff, cf string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "127.0.0.1:5000"
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		if cf != "" {
			r.Header.Set("CF-Connecting-IP", cf)
		}
		return r
	}
	cases := []struct{ xff, cf, want string }{
		{"162.158.10.20", "93.87.1.2", "93.87.1.2"},           // through Cloudflare: the visitor
		{"2a06:98c0:3600::103", "2a02:2f0::1", "2a02:2f0::1"}, // IPv6 Cloudflare
		{"93.87.9.9", "1.2.3.4", "93.87.9.9"},                 // direct to the server: header ignored
		{"162.158.10.20", "nije-adresa", "162.158.10.20"},     // broken header
		{"162.158.10.20", "", "162.158.10.20"},                // no header
		{"", "1.2.3.4", "127.0.0.1"},                          // no proxy header at all
	}
	for _, c := range cases {
		if got := g.clientIP(req(c.xff, c.cf)); got != c.want {
			t.Errorf("xff=%q cf=%q: %q, want %q", c.xff, c.cf, got, c.want)
		}
	}
	g.trustProxy = false
	if got := g.clientIP(req("162.158.10.20", "93.87.1.2")); got != "127.0.0.1" {
		t.Errorf("without -trust-proxy: %q", got)
	}
}
