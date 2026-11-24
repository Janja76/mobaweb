package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Preview links: the owner sends a version of the site that is not published,
// and the gateway shows it on a temporary address (pregled-<random>.domain)
// for a chosen number of days, e.g. to show a client before publishing. The
// version is signed like any other; only the gateway keeps it (neighbours
// never get it), search engines are asked not to index it, and forms do not
// send anything. One link per site: a new one replaces the old.

const (
	previewPrefix  = "pregled-"
	previewMaxDays = 14
)

type previewEntry struct {
	Site  string `json:"site"`
	Until int64  `json:"until"`
}

type Previews struct {
	mu     sync.Mutex
	path   string
	tokens map[string]previewEntry // token → site, expiry
	store  *Store
}

func openPreviews(dataDir string, maxBytes int64) (*Previews, error) {
	st, err := openStore(filepath.Join(dataDir, "previews"), maxBytes)
	if err != nil {
		return nil, err
	}
	p := &Previews{path: filepath.Join(dataDir, "previews.json"), tokens: map[string]previewEntry{}, store: st}
	if b, err := os.ReadFile(p.path); err == nil {
		json.Unmarshal(b, &p.tokens)
	}
	p.expire()
	go func() {
		for range time.Tick(time.Hour) {
			p.expire()
		}
	}()
	return p, nil
}

func (p *Previews) saveLocked() {
	b, _ := json.Marshal(p.tokens)
	if os.WriteFile(p.path+".tmp", b, 0o600) == nil {
		os.Rename(p.path+".tmp", p.path)
	}
}

func (p *Previews) expire() {
	now := time.Now().Unix()
	p.mu.Lock()
	defer p.mu.Unlock()
	live := map[string]bool{}
	for t, e := range p.tokens {
		if e.Until < now {
			delete(p.tokens, t)
		} else {
			live[e.Site] = true
		}
	}
	for _, st := range p.store.List() {
		if !live[st.Manifest.Site] {
			p.store.Remove(st.Manifest.Site)
		}
	}
	p.saveLocked()
}

// Set stores the version and gives the site a new token (the old one stops working).
func (p *Previews) Set(raw []byte, site string, days int) (string, int64, error) {
	p.store.Remove(site) // a preview may be an older version than the last one
	if _, err := p.store.Put(raw); err != nil {
		return "", 0, err
	}
	b := make([]byte, 10)
	rand.Read(b)
	token := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
	until := time.Now().Add(time.Duration(days) * 24 * time.Hour).Unix()
	p.mu.Lock()
	for t, e := range p.tokens {
		if e.Site == site {
			delete(p.tokens, t)
		}
	}
	p.tokens[token] = previewEntry{site, until}
	p.saveLocked()
	p.mu.Unlock()
	return token, until, nil
}

func (p *Previews) Stop(site string) {
	p.mu.Lock()
	for t, e := range p.tokens {
		if e.Site == site {
			delete(p.tokens, t)
		}
	}
	p.saveLocked()
	p.mu.Unlock()
	p.store.Remove(site)
}

// Site: the site of a valid token.
func (p *Previews) Site(token string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.tokens[token]
	if !ok || e.Until < time.Now().Unix() {
		return "", false
	}
	return e.Site, true
}

func (g *Gateway) previewURL(token string) string {
	label := previewPrefix + token
	if g.domain != "" {
		scheme := "https"
		if strings.HasPrefix(g.getBase(), "http://") {
			scheme = "http"
		}
		port := ""
		if u, err := url.Parse(g.getBase()); err == nil && u.Port() != "" {
			port = ":" + u.Port()
		}
		return scheme + "://" + label + "." + g.domain + port + "/"
	}
	return g.getBase() + "/s/" + label + "/"
}

// POST /_moba/api/preview?days=7  body: a signed bundle
func (g *Gateway) handlePreview(w http.ResponseWriter, r *http.Request) {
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
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days < 1 || days > previewMaxDays {
		days = 7
	}
	// the same rules as publishing: account state, size limit, blocked sites
	if code, err := g.checkPublish(pm, g.clientIP(r)); err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	token, until, err := g.previews.Set(raw, pm.Site, days)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	log.Printf("link za pregled za %s (%d dana)", pm.Site, days)
	writeJSON(w, map[string]any{"url": g.previewURL(token), "until": until})
}

// POST /_moba/api/preview/stop  body: owner request "preview-stop"
func (g *Gateway) handlePreviewStop(w http.ResponseWriter, r *http.Request) {
	site, ok := verifyOwner(w, r, "preview-stop")
	if !ok {
		return
	}
	g.previews.Stop(site)
	writeJSON(w, map[string]any{"ok": true})
}

func (g *Gateway) servePreview(w http.ResponseWriter, r *http.Request, token, urlPath string) {
	if g.maintenanceServe(w, r, urlPath) {
		return
	}
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	site, ok := g.previews.Site(token)
	if !ok || g.blocked(site) || g.offline(site) {
		noticePage(w, http.StatusNotFound, "Link za pregled više ne važi", "Ovaj link je istekao ili ga je vlasnik sajta uklonio.",
			"This preview link has expired", "The link has expired or the site's owner removed it.")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead || strings.HasPrefix(urlPath, "/_forms/") || strings.HasPrefix(urlPath, "/_data/") && r.Method != http.MethodGet {
		noticePage(w, http.StatusOK, "Ovo je pregled", "U pregledu se forme ne šalju i ništa se ne upisuje. Posle objave sajta forma radi normalno.",
			"This is a preview", "Forms are not sent in a preview. After the site is published the form works normally.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	g.previews.store.ServeSite(w, r, site, urlPath)
}

// ---------- Moba side ----------

type PreviewLink struct {
	URL   string `json:"url"`
	Until int64  `json:"until"`
}

func (n *Node) MakePreview(dir string, days int) (*PreviewLink, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	raw, _, err := buildBundle(n.id, n.inboxPubB64(), abs, n.store.maxBytes, n.data.PublicFiles(), n.data.SubmitModes(), n.publishTransform())
	if err != nil {
		return nil, err
	}
	resp, err := n.client.Post(n.gw()+"/_moba/api/preview?days="+strconv.Itoa(days), "application/gzip", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil, errors.New(tr("ova kapija još ne pravi linkove za pregled (potrebna je novija verzija kapije)", "this gateway does not make preview links yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(strings.TrimSpace(string(body)))
	}
	var pl PreviewLink
	if err := json.Unmarshal(body, &pl); err != nil {
		return nil, err
	}
	n.mu.Lock()
	n.settings.Preview = &pl
	n.saveSettings()
	n.mu.Unlock()
	n.logf("napravljen link za pregled: %s", pl.URL)
	return &pl, nil
}

func (n *Node) StopPreview() error {
	b, _ := json.Marshal(signOwnerReq(n.id, "preview-stop"))
	resp, err := n.client.Post(n.gw()+"/_moba/api/preview/stop", "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return errors.New(strings.TrimSpace(string(msg)))
	}
	n.mu.Lock()
	n.settings.Preview = nil
	n.saveSettings()
	n.mu.Unlock()
	n.logf("link za pregled je uklonjen")
	return nil
}

func (n *Node) apiPreviewLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir  string `json:"dir"`
		Days int    `json:"days"`
		Stop bool   `json:"stop"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if req.Stop {
		if err := n.StopPreview(); err != nil {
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
	pl, err := n.MakePreview(dir, req.Days)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, pl)
}
