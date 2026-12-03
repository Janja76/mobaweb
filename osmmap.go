package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The map for "Business details for Google" (0.16.1): the panel shows
// OpenStreetMap so the owner can see where the address points and click the
// right place. The panel loads nothing from other sites (its CSP allows only
// itself), so Moba fetches the map tiles and the address search for it: with
// its own name (OpenStreetMap's rules), tiles kept for 30 days on disk, and
// at most one address search per second (Nominatim's rules).

var (
	osmTileURL   = "https://tile.openstreetmap.org/%d/%d/%d.png"
	osmSearchURL = "https://nominatim.openstreetmap.org/search"
	osmClient    = &http.Client{Timeout: 15 * time.Second}
	osmSearchMu  sync.Mutex
	osmLastSrch  time.Time
)

func osmAgent() string { return "Moba/" + version + " (+https://mobaweb.net)" }

// apiMapTile: /api/maptile?z=&x=&y= → one 256 px tile.
func (n *Node) apiMapTile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	z, e1 := strconv.Atoi(q.Get("z"))
	x, e2 := strconv.Atoi(q.Get("x"))
	y, e3 := strconv.Atoi(q.Get("y"))
	if e1 != nil || e2 != nil || e3 != nil || z < 0 || z > 19 || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z {
		http.Error(w, "loša pločica", http.StatusBadRequest)
		return
	}
	b, err := n.osmTile(z, x, y)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Write(b) // #nosec G705 -- proverena PNG slika, Content-Type image/png
}

// osmTile: one tile, kept 30 days on disk (also for the builder's map picture).
func (n *Node) osmTile(z, x, y int) ([]byte, error) {
	if z < 0 || z > 19 || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z {
		return nil, errors.New("loša pločica")
	}
	file := filepath.Join(n.dataDir, "mapa", strconv.Itoa(z), strconv.Itoa(x), strconv.Itoa(y)+".png")
	if st, err := os.Stat(file); err == nil && time.Since(st.ModTime()) < 30*24*time.Hour { // #nosec G703 -- putanja je od proverenih brojeva z/x/y
		if b, err := os.ReadFile(file); err == nil { // #nosec G304 G703 -- putanja je od proverenih brojeva z/x/y u folderu podataka
			return b, nil
		}
	}
	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf(osmTileURL, z, x, y), nil) // #nosec G704 -- stalna adresa OpenStreetMap pločica, z/x/y su provereni brojevi
	req.Header.Set("User-Agent", osmAgent())
	resp, err := osmClient.Do(req) // #nosec G704 -- stalna adresa OpenStreetMap pločica, brojevi su provereni
	if err != nil {
		return nil, errors.New(tr("mapa nije dostupna (nema interneta?)", "the map is not available (no internet?)"))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/png") || len(b) < 8 || string(b[1:4]) != "PNG" {
		return nil, errors.New(tr("mapa nije dostupna", "the map is not available"))
	}
	if os.MkdirAll(filepath.Dir(file), 0o700) == nil {
		os.WriteFile(file, b, 0o600) // #nosec G703 -- putanja je od proverenih brojeva z/x/y u folderu podataka
	}
	return b, nil
}

// apiGeocode: /api/geocode?q=address → where it points, or found:false.
func (n *Node) apiGeocode(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 300 {
		http.Error(w, tr("upiši adresu", "enter the address"), http.StatusBadRequest)
		return
	}
	osmSearchMu.Lock()
	if d := time.Second - time.Since(osmLastSrch); d > 0 {
		time.Sleep(d)
	}
	osmLastSrch = time.Now()
	osmSearchMu.Unlock()
	u := osmSearchURL + "?" + url.Values{"q": {q}, "format": {"jsonv2"}, "limit": {"1"}, "accept-language": {"sr-Latn,sr,en"}}.Encode()
	req, _ := http.NewRequest(http.MethodGet, u, nil) // #nosec G704 -- stalna adresa Nominatim pretrage, adresa je samo parametar upita
	req.Header.Set("User-Agent", osmAgent())
	resp, err := osmClient.Do(req) // #nosec G704 -- stalna adresa Nominatim pretrage, adresa je samo parametar
	if err != nil {
		http.Error(w, tr("pretraga adrese nije dostupna (nema interneta?)", "the address search is not available (no internet?)"), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	var res []struct {
		RLat  string `json:"lat"`
		RLon  string `json:"lon"`
		RName string `json:"display_name"`
		Type  string `json:"addresstype"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&res) != nil {
		http.Error(w, tr("pretraga adrese nije uspela", "the address search failed"), http.StatusBadGateway)
		return
	}
	if len(res) == 0 {
		writeJSON(w, map[string]any{"found": false})
		return
	}
	lat, e1 := strconv.ParseFloat(res[0].RLat, 64)
	lng, e2 := strconv.ParseFloat(res[0].RLon, 64)
	if e1 != nil || e2 != nil {
		writeJSON(w, map[string]any{"found": false})
		return
	}
	// "exact" only for a house or a building; a street, a village or a town is approximate
	exact := res[0].Type == "building" || res[0].Type == "house" || res[0].Type == "amenity" || res[0].Type == "shop"
	writeJSON(w, map[string]any{"found": true, "lat": lat, "lng": lng, "name": res[0].RName, "kind": res[0].Type, "exact": exact})
}
