package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// osmMapCheck (0.16.1): the map for the business details goes through Moba:
// tiles with Moba's name, kept on disk, only valid numbers, only a real PNG;
// the address search at most once a second, house or only roughly; the chosen
// place goes to Google as coordinates and is checked.
func (t *selfTest) osmMapCheck() error {
	var tiles, searches atomic.Int32
	var agentOK atomic.Bool
	agentOK.Store(true)
	png := "\x89PNG\r\n\x1a\nslika"
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "Moba/") {
			agentOK.Store(false)
		}
		switch {
		case r.URL.Path == "/7/71/46.png":
			tiles.Add(1)
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte(png))
		case r.URL.Path == "/7/2/2.png": // says PNG, is not
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("<html>nije slika</html>"))
		case strings.HasSuffix(r.URL.Path, ".png"):
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html>greška</html>"))
		case r.URL.Path == "/search":
			searches.Add(1)
			q := r.URL.Query().Get("q")
			switch {
			case strings.Contains(q, "Svetog Save 12"):
				w.Write([]byte(`[{"lat":"43.8441","lon":"20.0362","display_name":"12, Svetog Save, Požega","addresstype":"building"}]`))
			case strings.Contains(q, "Selo"):
				w.Write([]byte(`[{"lat":"43.9","lon":"20.1","display_name":"Selo","addresstype":"village"}]`))
			default:
				w.Write([]byte(`[]`))
			}
		}
	}))
	defer fake.Close()
	oldT, oldS := osmTileURL, osmSearchURL
	osmTileURL, osmSearchURL = fake.URL+"/%d/%d/%d.png", fake.URL+"/search"
	defer func() { osmTileURL, osmSearchURL = oldT, oldS }()
	n, err := newNode(nodeConfig{dataDir: filepath.Join(t.root, "mapa-cvor"), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
	if err != nil {
		return err
	}
	get := func(h http.HandlerFunc, u string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest(http.MethodGet, u, nil))
		return w
	}
	for i := 0; i < 2; i++ {
		w := get(n.apiMapTile, "/api/maptile?z=7&x=71&y=46")
		if w.Code != 200 || w.Body.String() != png || w.Header().Get("Content-Type") != "image/png" {
			return fmt.Errorf("pločica: %d %q", w.Code, w.Body.String())
		}
	}
	if tiles.Load() != 1 {
		return fmt.Errorf("pločica nije sačuvana: %d preuzimanja", tiles.Load())
	}
	for _, bad := range []string{"z=7&x=128&y=0", "z=20&x=0&y=0", "z=-1&x=0&y=0", "z=7&x=-1&y=0", "z=7&x=1", "z=a&x=0&y=0", "z=1&x=0&y=2"} {
		if w := get(n.apiMapTile, "/api/maptile?"+bad); w.Code != 400 {
			return fmt.Errorf("pločica %s: %d", bad, w.Code)
		}
	}
	if w := get(n.apiMapTile, "/api/maptile?z=7&x=1&y=1"); w.Code != http.StatusBadGateway {
		return fmt.Errorf("nije PNG: %d", w.Code)
	}
	if w := get(n.apiMapTile, "/api/maptile?z=7&x=2&y=2"); w.Code != http.StatusBadGateway {
		return fmt.Errorf("lažan PNG: %d", w.Code)
	}
	geo := func(q string) (int, map[string]any) {
		w := get(n.apiGeocode, "/api/geocode?q="+strings.ReplaceAll(q, " ", "+"))
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		return w.Code, m
	}
	start := time.Now()
	if c, m := geo("Svetog Save 12, 31210 Požega, Srbija"); c != 200 || m["found"] != true || m["exact"] != true || m["lat"] != 43.8441 {
		return fmt.Errorf("adresa: %d %v", c, m)
	}
	if c, m := geo("Selo, Srbija"); c != 200 || m["found"] != true || m["exact"] != false {
		return fmt.Errorf("približno: %d %v", c, m)
	}
	if c, m := geo("Nepostojeca 99"); c != 200 || m["found"] != false {
		return fmt.Errorf("nije nađeno: %d %v", c, m)
	}
	if time.Since(start) < 2*time.Second || searches.Load() != 3 {
		return fmt.Errorf("pretraga češće od jednom u sekundi (%v, %d)", time.Since(start), searches.Load())
	}
	if w := get(n.apiGeocode, "/api/geocode?q="); w.Code != 400 {
		return errors.New("prazna pretraga")
	}
	if !agentOK.Load() {
		return errors.New("zahtev bez imena Mobe")
	}

	// the chosen place: checked, kept, and given to Google as coordinates
	post := func(body string) int {
		w := httptest.NewRecorder()
		n.apiSEO(w, httptest.NewRequest(http.MethodPost, "/api/seo", strings.NewReader(body)))
		return w.Code
	}
	for _, bad := range []string{`{"biz":{"name":"X","lat":43.8}}`, `{"biz":{"name":"X","lng":20}}`, `{"biz":{"name":"X","lat":91,"lng":20}}`, `{"biz":{"name":"X","lat":43,"lng":-181}}`} {
		if post(bad) != 400 {
			return fmt.Errorf("prošla tačka: %s", bad)
		}
	}
	if c := post(`{"biz":{"name":"Pekara","lat":43.8441234567,"lng":20.0362}}`); c != 200 {
		return fmt.Errorf("čuvanje tačke: %d", c)
	}
	n.mu.Lock()
	biz := n.settings.SEOBiz
	n.mu.Unlock()
	ld := jsonLDBusiness(biz, "")
	if !strings.Contains(ld, `"geo":{"@type":"GeoCoordinates","latitude":43.844123,"longitude":20.0362}`) {
		return fmt.Errorf("koordinate za Google: %s", ld)
	}
	if strings.Contains(jsonLDBusiness(SEOBiz{Name: "X"}, ""), "geo") {
		return errors.New("koordinate bez izabrane tačke")
	}
	return nil
}
