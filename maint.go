package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Server maintenance (0.13.27). The operator turns it on in the management,
// with how long it should take and, if he likes, a short note. Until he turns
// it off, every site on the gateway (subdomains, own domains, /s/…, preview
// links) answers 503 with a page "Održavanje servera u toku" and the expected
// time of return; forms and bookings on the sites answer 503 too. The
// gateway's own addresses (management, accounts, the Mobe's connections) keep
// working, so the owners' Mobe stay connected and learn about it. It is not
// turned off by itself when the time passes: the page then says it is taking
// longer than expected.

const maintFile = "odrzavanje.json"

type Maintenance struct {
	On    bool   `json:"on"`
	Since int64  `json:"since,omitempty"`
	Until int64  `json:"until,omitempty"` // expected end
	Note  string `json:"note,omitempty"`
}

type maintStore struct {
	mu   sync.RWMutex
	path string
	m    Maintenance
}

func openMaint(dataDir string) *maintStore {
	s := &maintStore{path: filepath.Join(dataDir, maintFile)}
	if b, err := os.ReadFile(s.path); err == nil {
		json.Unmarshal(b, &s.m)
	}
	return s
}

func (s *maintStore) get() Maintenance {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.m
}

func (s *maintStore) set(m Maintenance) error {
	b, _ := json.Marshal(m)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeDurable(s.path, b); err != nil {
		return err
	}
	s.m = m
	return nil
}

var belgrade = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Belgrade"); err == nil {
		return l
	}
	return time.FixedZone("CET", 3600)
}()

// whenSR: "danas u 14:30", "sutra u 9:00" or "27. 11. u 14:30".
func whenSR(unix int64, now time.Time) string {
	t := time.Unix(unix, 0).In(belgrade)
	n := now.In(belgrade)
	day := func(x time.Time) string { return x.Format("2006-01-02") }
	switch day(t) {
	case day(n):
		return "danas u " + t.Format("15:04")
	case day(n.AddDate(0, 0, 1)):
		return "sutra u " + t.Format("15:04")
	}
	return t.Format("2. 1.") + " u " + t.Format("15:04")
}

func whenEN(unix int64, now time.Time) string {
	t := time.Unix(unix, 0).In(belgrade)
	n := now.In(belgrade)
	switch t.Format("2006-01-02") {
	case n.Format("2006-01-02"):
		return "today at " + t.Format("15:04")
	case n.AddDate(0, 0, 1).Format("2006-01-02"):
		return "tomorrow at " + t.Format("15:04")
	}
	return t.Format("2 Jan") + " at " + t.Format("15:04")
}

// maintenanceServe answers instead of the site while maintenance is on.
func (g *Gateway) maintenanceServe(w http.ResponseWriter, r *http.Request, p string) bool {
	m := g.maint.get()
	if !m.On {
		return false
	}
	now := time.Now()
	retry := 300
	if m.Until > now.Unix() {
		retry = int(m.Until - now.Unix())
	}
	w.Header().Set("Retry-After", strconv.Itoa(retry))
	w.Header().Set("Cache-Control", "no-store")
	if strings.HasPrefix(p, "/_moba/") || strings.HasPrefix(p, "/_forms/") || r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, `{"error":"server je na održavanju; pokušaj ponovo kasnije","maintenance":true}`)
		return true
	}
	var whenS, whenE string
	if m.Until > now.Unix() {
		whenS = "Očekujemo da sajt ponovo radi <b>" + whenSR(m.Until, now) + "</b>."
		whenE = "We expect the site back <b>" + whenEN(m.Until, now) + "</b> (Belgrade time)."
	} else {
		whenS = "Održavanje traje malo duže nego što smo očekivali. Sajt će ponovo raditi uskoro."
		whenE = "The maintenance is taking a little longer than expected. The site will be back soon."
	}
	note := ""
	if m.Note != "" {
		note = `<p class="note">` + html.EscapeString(m.Note) + `</p>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.WriteHeader(http.StatusServiceUnavailable)
	if r.Method == http.MethodHead {
		return true
	}
	fmt.Fprintf(w, `<!doctype html><html lang="sr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="refresh" content="120"><title>Održavanje servera u toku</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f4f7fc;color:#141d38;font:17px/1.55 system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:560px;margin:24px;padding:36px 32px;background:#fff;border:1px solid #dfe5f1;border-radius:20px}
.ic{width:52px;height:52px;border-radius:14px;background:#e8effd;display:grid;place-items:center;margin-bottom:16px}
h1{font-size:26px;line-height:1.2;margin:0 0 10px}p{color:#46526f;margin:0 0 8px}.note{background:#f4f7fc;border-radius:10px;padding:10px 12px;color:#2b3656}
.en{margin-top:22px;padding-top:18px;border-top:1px solid #dfe5f1}.en h2{font-size:17px;margin:0 0 4px}.en p{font-size:15px}</style></head><body><main>
<div class="ic"><svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="#1f6fe5" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-2.5 2.5-2.4-.6-.6-2.4z"/></svg></div>
<h1>Održavanje servera u toku</h1><p>Server na kome je ovaj sajt trenutno se održava, pa sajt privremeno nije dostupan. Ništa nije izgubljeno.</p><p>%s</p>%s
<div class="en" lang="en"><h2>Server maintenance in progress</h2><p>The server hosting this site is being maintained, so the site is temporarily unavailable. Nothing is lost. %s</p></div></main></body></html>`, whenS, note, whenE)
	return true
}

// ---------- management: GET / POST /_moba/admin/odrzavanje ----------

func (g *Gateway) adminMaint(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, g.maint.get())
		return
	}
	var req struct {
		On      bool   `json:"on"`
		Minutes int    `json:"minutes"` // expected length, from now
		Note    string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	cur := g.maint.get()
	var m Maintenance
	if req.On {
		if req.Minutes < 5 || req.Minutes > 14*24*60 {
			http.Error(w, "procena trajanja: od 5 minuta do 14 dana", http.StatusBadRequest)
			return
		}
		note := strings.TrimSpace(req.Note)
		if len([]rune(note)) > 300 {
			http.Error(w, "napomena je preduga (najviše 300 znakova)", http.StatusBadRequest)
			return
		}
		now := time.Now().Unix()
		m = Maintenance{On: true, Since: now, Until: now + int64(req.Minutes)*60, Note: note}
		if cur.On { // a new estimate: the start stays
			m.Since = cur.Since
		}
	}
	if err := g.maint.set(m); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	what := "održavanje isključeno"
	if m.On {
		what = fmt.Sprintf("održavanje uključeno, očekivani kraj %s", time.Unix(m.Until, 0).In(belgrade).Format("02.01.2006. 15:04"))
	}
	log.Printf("upravljanje: %s", what)
	g.sec.audit(g.clientIP(r), what, m.Note)
	writeJSON(w, m)
}
