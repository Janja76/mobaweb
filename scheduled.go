package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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

// Scheduled publishing: the owner prepares a version and sends it to the
// gateway with a time. The version is signed now, with the scheduled time as
// its version number, and waits on the gateway; at that time the gateway
// publishes it by itself, also when the owner's computer is switched off.
// One scheduled version per site; a new one replaces it.

const scheduleMaxDays = 60

// how far ahead a publication must be scheduled, and how often the gateway looks (the self-test shortens both)
var (
	scheduleMinAhead int64 = 60
	scheduleTick           = 5 * time.Second
)

type schedEntry struct {
	At    int64  `json:"at"`              // unix seconds
	Error string `json:"error,omitempty"` // why publishing at that time failed
}

type Schedules struct {
	mu   sync.Mutex
	dir  string
	list map[string]*schedEntry // site → entry
}

func openSchedules(dataDir string) *Schedules {
	s := &Schedules{dir: filepath.Join(dataDir, "scheduled"), list: map[string]*schedEntry{}}
	os.MkdirAll(s.dir, 0o700)
	if b, err := os.ReadFile(filepath.Join(s.dir, "list.json")); err == nil {
		json.Unmarshal(b, &s.list)
	}
	return s
}

func (s *Schedules) saveLocked() {
	b, _ := json.Marshal(s.list)
	p := filepath.Join(s.dir, "list.json")
	if os.WriteFile(p+".tmp", b, 0o600) == nil {
		os.Rename(p+".tmp", p)
	}
}

func (s *Schedules) bundlePath(site string) string { return filepath.Join(s.dir, site+".bundle") }

func (s *Schedules) Set(site string, at int64, raw []byte) error {
	if err := os.WriteFile(s.bundlePath(site), raw, 0o600); err != nil {
		return err
	}
	s.mu.Lock()
	s.list[site] = &schedEntry{At: at}
	s.saveLocked()
	s.mu.Unlock()
	return nil
}

func (s *Schedules) Cancel(site string) {
	s.mu.Lock()
	delete(s.list, site)
	s.saveLocked()
	s.mu.Unlock()
	os.Remove(s.bundlePath(site))
}

func (s *Schedules) Get(site string) (schedEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.list[site]
	if !ok {
		return schedEntry{}, false
	}
	return *e, true
}

// due: sites whose time has come (and that have not failed yet).
func (s *Schedules) due() []string {
	now := time.Now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for site, e := range s.list {
		if e.At <= now && e.Error == "" {
			out = append(out, site)
		}
	}
	return out
}

func (s *Schedules) fail(site, msg string) {
	s.mu.Lock()
	if e, ok := s.list[site]; ok {
		e.Error = msg
		s.saveLocked()
	}
	s.mu.Unlock()
}

func (g *Gateway) scheduleLoop() {
	for {
		g.runSchedules()
		time.Sleep(scheduleTick)
	}
}

func (g *Gateway) runSchedules() {
	g.runExpiries()
	g.bookings.prune()
	g.redeliver()
	g.gscDaily() // 0.27.0: Search Console, once a day
	for _, site := range g.schedules.due() {
		raw, err := os.ReadFile(g.schedules.bundlePath(site))
		if err != nil {
			g.schedules.fail(site, "zakazana verzija nije pronađena")
			continue
		}
		if _, _, err := g.acceptBundle(raw, "", false); err != nil {
			if errors.Is(err, errStale) {
				err = errors.New("u međuvremenu je objavljena novija verzija")
			}
			log.Printf("zakazana objava za %s nije uspela: %v", site, err)
			g.schedules.fail(site, err.Error())
			continue
		}
		log.Printf("zakazana objava za %s je objavljena", site)
		g.schedules.Cancel(site)
	}
}

// POST /_moba/api/schedule?at=<unix>  body: a signed bundle whose version is that time
func (g *Gateway) handleSchedule(w http.ResponseWriter, r *http.Request) {
	at, _ := strconv.ParseInt(r.URL.Query().Get("at"), 10, 64)
	now := time.Now().Unix()
	if at < now+scheduleMinAhead || at > now+scheduleMaxDays*86400 {
		http.Error(w, fmt.Sprintf("vreme objave mora biti bar minut od sada, a najviše %d dana unapred", scheduleMaxDays), http.StatusBadRequest)
		return
	}
	release, ok := g.publishSlot(w, r)
	if !ok {
		return
	}
	defer release()
	raw, err := io.ReadAll(io.LimitReader(r.Body, g.store.maxBytes+(2<<20)))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pm, _, err := readBundle(bytes.NewReader(raw), g.store.maxBytes)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if pm.Version/1e9 != at {
		http.Error(w, "broj verzije mora biti vreme objave", http.StatusBadRequest)
		return
	}
	if code, err := g.checkPublish(pm, g.clientIP(r)); err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	if err := g.schedules.Set(pm.Site, at, raw); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	log.Printf("zakazana objava za %s: %s", pm.Site, time.Unix(at, 0).Format("02.01.2006. 15:04"))
	writeJSON(w, map[string]any{"at": at})
}

// POST /_moba/api/schedule/cancel  body: owner request "schedule-cancel"
func (g *Gateway) handleScheduleCancel(w http.ResponseWriter, r *http.Request) {
	site, ok := verifyOwner(w, r, "schedule-cancel")
	if !ok {
		return
	}
	g.schedules.Cancel(site)
	writeJSON(w, map[string]any{"ok": true})
}

// POST /_moba/api/schedule/status  body: owner request "schedule-status"
func (g *Gateway) handleScheduleStatus(w http.ResponseWriter, r *http.Request) {
	site, ok := verifyOwner(w, r, "schedule-status")
	if !ok {
		return
	}
	e, has := g.schedules.Get(site)
	var cur int64
	if st := g.store.Get(site); st != nil {
		cur = st.Manifest.Version
	}
	writeJSON(w, map[string]any{"scheduled": has, "at": e.At, "error": e.Error, "current": strconv.FormatInt(cur, 10)})
}

// ---------- Moba side ----------

type SchedInfo struct {
	At      int64  `json:"at"`
	Version int64  `json:"version,string"`
	Error   string `json:"error,omitempty"`
}

func (n *Node) schedFile() string { return filepath.Join(n.dataDir, "scheduled.bundle") }

// Schedule sends the folder to be published at the given time.
func (n *Node) Schedule(dir string, at time.Time) (*SchedInfo, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	sec := at.Unix()
	if sec < time.Now().Unix()+scheduleMinAhead {
		return nil, errors.New(tr("vreme objave mora biti bar minut od sada", "the publishing time must be at least a minute from now"))
	}
	n.mu.Lock()
	last := n.settings.LastPublished
	n.mu.Unlock()
	if sec*1e9 <= last {
		return nil, errors.New(tr("već je objavljena novija verzija od tog vremena", "a version newer than that time is already published"))
	}
	raw, m, err := buildBundle(n.id, n.inboxPubB64(), abs, n.store.maxBytes, n.data.PublicFiles(), n.data.SubmitModes(), n.publishTransform(),
		func(m *Manifest) { m.Version = sec * 1e9 }, n.accessOpt(), n.redirectOpt())
	if err != nil {
		return nil, err
	}
	resp, err := n.client.Post(n.gw()+"/_moba/api/schedule?at="+strconv.FormatInt(sec, 10), "application/gzip", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil, errors.New(tr("ova kapija još ne zakazuje objave (potrebna je novija verzija kapije)", "this gateway does not schedule publications yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(strings.TrimSpace(string(body)))
	}
	if err := os.WriteFile(n.schedFile(), raw, 0o600); err != nil {
		return nil, err
	}
	si := &SchedInfo{At: sec, Version: m.Version}
	n.mu.Lock()
	n.settings.Scheduled = si
	n.saveSettings()
	n.mu.Unlock()
	n.logf("zakazana objava: %s", at.Format("02.01.2006. 15:04"))
	return si, nil
}

func (n *Node) CancelSchedule() error {
	b, _ := json.Marshal(signOwnerReq(n.id, "schedule-cancel"))
	resp, err := n.client.Post(n.gw()+"/_moba/api/schedule/cancel", "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return errors.New(strings.TrimSpace(string(msg)))
	}
	n.mu.Lock()
	n.settings.Scheduled = nil
	n.saveSettings()
	n.mu.Unlock()
	os.Remove(n.schedFile())
	n.logf("zakazana objava je otkazana")
	return nil
}

// checkSchedule: after the scheduled time, take the version the gateway
// published into this computer's copy as well (so the owner serves it too).
func (n *Node) checkSchedule() {
	n.mu.Lock()
	si := n.settings.Scheduled
	n.mu.Unlock()
	if si == nil || time.Now().Unix() < si.At {
		return
	}
	b, _ := json.Marshal(signOwnerReq(n.id, "schedule-status"))
	resp, err := n.client.Post(n.gw()+"/_moba/api/schedule/status", "application/json", bytes.NewReader(b))
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var st struct {
		Scheduled bool   `json:"scheduled"`
		Error     string `json:"error"`
		Current   string `json:"current"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&st) != nil {
		return
	}
	if st.Current == strconv.FormatInt(si.Version, 10) {
		raw, err := os.ReadFile(n.schedFile())
		if err == nil {
			if _, err = n.store.Put(raw); err == nil {
				if _, files, err := readBundle(bytes.NewReader(raw), n.store.maxBytes); err == nil && n.hist != nil {
					n.hist.RecordFiles(files, si.Version)
				}
			}
		}
		n.mu.Lock()
		n.settings.Scheduled = nil
		n.settings.LastPublished = si.Version
		n.settings.Unpublished = false
		n.saveSettings()
		n.mu.Unlock()
		os.Remove(n.schedFile())
		n.logf("zakazana objava je objavljena")
		return
	}
	if st.Scheduled && st.Error != "" && si.Error != st.Error {
		n.mu.Lock()
		n.settings.Scheduled.Error = st.Error
		n.saveSettings()
		n.mu.Unlock()
		n.logf("zakazana objava nije uspela: %s", st.Error)
	}
}

func (n *Node) scheduleLoop() {
	for i := 0; ; i++ {
		time.Sleep(15 * time.Second)
		n.checkSchedule()
		n.checkExpire()
		if i%4 == 0 { // every minute
			n.remindBookings(time.Now())
			n.phoneSync() // 0.21.0: orders signed on the owner's phone
		}
		if i%40 == 0 { // every 10 minutes: is the own domain connected yet (or still)?
			n.mu.Lock()
			d := n.settings.Domain
			n.mu.Unlock()
			if d != nil {
				n.domainCall(signDomainReq(n.id, "", false, false))
			}
		}
	}
}

func (n *Node) apiSchedule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir    string `json:"dir"`
		At     int64  `json:"at"`
		Cancel bool   `json:"cancel"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if req.Cancel {
		if err := n.CancelSchedule(); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	dir := strings.TrimSpace(req.Dir)
	if dir == "" {
		dir, _ = n.sourceDir()
	}
	if dir == "" {
		http.Error(w, errNoDir.Error(), http.StatusBadRequest)
		return
	}
	si, err := n.Schedule(dir, time.Unix(req.At, 0))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, si)
}

// redeliver (0.23.0): messages a connected Moba has not confirmed (it could not
// save them: a full disk, a damaged file) go to it again every few minutes, not
// only at the next new message or connection. Moba stores each message once.
var redeliverEvery = 5 * time.Minute

// redeliverAge: only messages that have waited this long are sent again; a
// message Moba is still saving is confirmed within seconds.
var redeliverAge = time.Minute

func (g *Gateway) redeliver() {
	g.mu.Lock()
	if time.Since(g.lastRedeliver) < redeliverEvery {
		g.mu.Unlock()
		return
	}
	g.lastRedeliver = time.Now()
	var sites []string
	for site := range g.owners {
		sites = append(sites, site)
	}
	g.mu.Unlock()
	for _, site := range sites {
		if g.queuedCount(site) > 0 {
			go g.deliverOlder(site, redeliverAge)
		}
	}
}
