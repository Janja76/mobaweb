package main

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Page-view counters for the operator's page: how many pages each site showed
// per day. Only counts — no addresses, no visitor data. Kept for 90 days.

type Stats struct {
	mu    sync.Mutex
	path  string
	days  map[string]map[string]int // "2026-11-14" → site → pages shown
	dirty bool
}

func openStats(dataDir string) *Stats {
	s := &Stats{path: filepath.Join(dataDir, "stats.json"), days: map[string]map[string]int{}}
	if b, err := os.ReadFile(s.path); err == nil {
		json.Unmarshal(b, &s.days)
	}
	go func() {
		for range time.Tick(time.Minute) {
			s.save()
		}
	}()
	return s
}

func (s *Stats) save() {
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return
	}
	cut := time.Now().AddDate(0, 0, -90).Format("2006-01-02")
	for d := range s.days {
		if d < cut {
			delete(s.days, d)
		}
	}
	b, _ := json.Marshal(s.days)
	s.dirty = false
	s.mu.Unlock()
	tmp := s.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, s.path)
	}
}

// isPage: a request for a page (not an image, script or style).
func isPage(urlPath string) bool {
	ext := strings.ToLower(path.Ext(urlPath))
	return ext == "" || ext == ".html" || ext == ".htm"
}

func (s *Stats) Hit(site string) {
	day := time.Now().Format("2006-01-02")
	s.mu.Lock()
	m := s.days[day]
	if m == nil {
		m = map[string]int{}
		s.days[day] = m
	}
	m[site]++
	s.dirty = true
	s.mu.Unlock()
}

func (s *Stats) Forget(site string) {
	s.mu.Lock()
	for _, m := range s.days {
		delete(m, site)
	}
	s.dirty = true
	s.mu.Unlock()
}

type dayCount struct {
	Day string `json:"day"`
	N   int    `json:"n"`
}

// Series returns the last n days (oldest first, days without visits included)
// and the per-site totals of the last 7 days.
func (s *Stats) Series(n int) ([]dayCount, map[string]int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	out := make([]dayCount, 0, n)
	week := map[string]int{}
	for i := n - 1; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		c := dayCount{Day: d}
		for site, k := range s.days[d] {
			c.N += k
			if i < 7 {
				week[site] += k
			}
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	return out, week
}

// bigFile: files larger than this are served from the gateway's own copy.
const bigFile = 1 << 20

// isBot: search engines, link previews and scripts are not counted as visits.
func isBot(ua string) bool {
	if ua == "" {
		return true
	}
	u := strings.ToLower(ua)
	for _, k := range []string{"bot", "crawl", "spider", "slurp", "preview", "facebookexternalhit", "embedly",
		"curl/", "wget/", "python-", "go-http-client", "java/", "okhttp", "headless", "lighthouse", "monitor", "uptime", "scrapy", "httpclient", "feedfetcher"} {
		if strings.Contains(u, k) {
			return true
		}
	}
	return false
}
