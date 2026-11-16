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
