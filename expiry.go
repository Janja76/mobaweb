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

// Expiry. A page goes away at the time written in it
// (<meta name="moba-expires" content="2026-12-31 18:00">, carried in the
// signed manifest), and a whole site can be taken off the network at a chosen
// time. Both happen on the gateway, also when the owner's computer is off.

func (g *Gateway) pageExpired(m *Manifest, rel string) bool {
	if m == nil || m.Expires == nil {
		return false
	}
	t, ok := m.Expires[rel]
	return ok && time.Now().Unix() >= t
}

func writePageExpired(w http.ResponseWriter) {
	noticePage(w, http.StatusGone, "Stranica više nije dostupna", "Vlasnik sajta je odredio da ova stranica važi do određenog vremena, i to vreme je prošlo.",
		"This page is no longer available", "The site's owner set this page to be available until a certain time, and that time has passed.")
}

// ---------- taking the whole site down at a time ----------

type Expiries struct {
	mu   sync.Mutex
	path string
	at   map[string]int64 // site → unix time
}

func openExpiries(dataDir string) *Expiries {
	e := &Expiries{path: filepath.Join(dataDir, "scheduled", "expire.json"), at: map[string]int64{}}
	os.MkdirAll(filepath.Dir(e.path), 0o700)
	if b, err := os.ReadFile(e.path); err == nil {
		json.Unmarshal(b, &e.at)
	}
	return e
}

func (e *Expiries) saveLocked() {
	b, _ := json.Marshal(e.at)
	if os.WriteFile(e.path+".tmp", b, 0o600) == nil {
		os.Rename(e.path+".tmp", e.path)
	}
}

func (e *Expiries) Set(site string, at int64) {
	e.mu.Lock()
	if at == 0 {
		delete(e.at, site)
	} else {
		e.at[site] = at
	}
	e.saveLocked()
	e.mu.Unlock()
}

func (e *Expiries) Get(site string) int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.at[site]
}

func (e *Expiries) due() []string {
	now := time.Now().Unix()
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []string
	for s, t := range e.at {
		if t <= now {
			out = append(out, s)
		}
	}
	return out
}

func (g *Gateway) runExpiries() {
	for _, site := range g.expiries.due() {
		g.expiries.Set(site, 0)
		if g.store.Get(site) == nil {
			continue
		}
		g.takeDown(site)
		log.Printf("sajt %s je uklonjen sa mreže u vreme koje je vlasnik odredio", site)
	}
}

// POST /_moba/api/expire  body: owner request "expire|<unix>" (0 = cancel)
func (g *Gateway) handleExpire(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OwnerReq
		At int64 `json:"at"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	site, err := verifyOwnerReq(req.OwnerReq, "expire|"+strconv.FormatInt(req.At, 10))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	now := time.Now().Unix()
	if req.At != 0 && (req.At < now+scheduleMinAhead || req.At > now+366*86400) {
		http.Error(w, "vreme uklanjanja mora biti bar minut od sada, a najviše godinu dana unapred", http.StatusBadRequest)
		return
	}
	if req.At != 0 && g.store.Get(site) == nil {
		http.Error(w, "sajt nije objavljen", http.StatusBadRequest)
		return
	}
	g.expiries.Set(site, req.At)
	if req.At != 0 {
		log.Printf("sajt %s će biti uklonjen %s", site, time.Unix(req.At, 0).Format("02.01.2006. 15:04"))
	}
	writeJSON(w, map[string]any{"at": req.At})
}

// ---------- Moba side ----------

func (n *Node) SetExpire(at int64) error {
	t := time.Now().Unix()
	req := struct {
		OwnerReq
		At int64 `json:"at"`
	}{At: at}
	req.OwnerReq = signOwnerReqWhat(n.id, "expire|"+strconv.FormatInt(at, 10), t)
	b, _ := json.Marshal(req)
	resp, err := n.client.Post(n.gw()+"/_moba/api/expire", "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return errors.New(tr("ova kapija još ne uklanja sajtove u zadato vreme (potrebna je novija verzija kapije)", "this gateway cannot take sites down at a set time yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return errors.New(strings.TrimSpace(string(msg)))
	}
	n.mu.Lock()
	n.settings.Expire = at
	n.saveSettings()
	n.mu.Unlock()
	if at == 0 {
		n.logf("zakazano uklanjanje sajta je otkazano")
	} else {
		n.logf("sajt će biti uklonjen sa mreže: %s", time.Unix(at, 0).Format("02.01.2006. 15:04"))
	}
	return nil
}

// checkExpire: after the time, note here that the site is off the network.
func (n *Node) checkExpire() {
	n.mu.Lock()
	at := n.settings.Expire
	n.mu.Unlock()
	if at == 0 || time.Now().Unix() < at {
		return
	}
	resp, err := n.client.Get(n.gw() + "/_moba/api/have/" + n.id.SiteID())
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var have struct {
		Version string `json:"version"`
	}
	if json.NewDecoder(resp.Body).Decode(&have) != nil || have.Version != "0" {
		return
	}
	n.store.Remove(n.id.SiteID())
	n.mu.Lock()
	n.settings.Expire = 0
	n.settings.Unpublished = true
	n.saveSettings()
	n.mu.Unlock()
	n.logf("sajt je uklonjen sa mreže u zadato vreme; fajlovi i podaci na ovom računaru su ostali")
}

func (n *Node) apiExpire(w http.ResponseWriter, r *http.Request) {
	var req struct {
		At int64 `json:"at"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if err := n.SetExpire(req.At); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"at": req.At})
}
