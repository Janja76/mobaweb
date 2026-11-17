package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Removal of sites from the network.
//
// When a site is taken down (the owner unpublishes it, or the operator deletes
// it) the gateway remembers a "tombstone": the moment of removal. Site versions
// are timestamps, so any bundle made before that moment is refused from then
// on — a neighbour (or anyone else holding an old copy) cannot bring the site
// back. Only the owner can, by publishing a new version.
//
// Neighbours ask the gateway which sites they must drop (/_moba/api/removed)
// and delete those copies from their disks.

type Tombstones struct {
	mu   sync.Mutex
	path string
	m    map[string]int64 // site → every version <= this is refused
}

func openTombstones(dataDir string) *Tombstones {
	t := &Tombstones{path: filepath.Join(dataDir, "removed.json"), m: map[string]int64{}}
	if b, err := os.ReadFile(t.path); err == nil {
		json.Unmarshal(b, &t.m)
	}
	return t
}

func (t *Tombstones) Set(site string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.m[site] = time.Now().UnixNano()
	b, _ := json.MarshalIndent(t.m, "", " ")
	tmp := t.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, t.path)
	}
}

func (t *Tombstones) Floor(site string) int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[site]
}

func (t *Tombstones) Sites() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]string, 0, len(t.m))
	for s := range t.m {
		out = append(out, s)
	}
	return out
}

// removedNow: the site was taken down and has not been published again since.
func (g *Gateway) removedNow(site string) bool {
	return g.tombs.Floor(site) != 0 && g.store.Get(site) == nil
}

// takeDown removes the gateway's copy and everything queued for the site.
func (g *Gateway) takeDown(site string) {
	g.tombs.Set(site)
	g.store.Remove(site)
	g.previews.Stop(site)
	g.schedules.Cancel(site)
	g.domains.Remove(site)
	g.expiries.Set(site, 0)
	g.copyGoals.Set(site, 0)
	// bookings stay: the visitors still have their appointments when the site comes back
	g.private.revoke(site)
	os.RemoveAll(g.inboxDir(site))
	g.notifyHolders(site)
}

// notifyHolders tells neighbours holding a copy of the site to sync right away
// (they fetch a new version, or drop the copy if the site is gone).
func (g *Gateway) notifyHolders(site string) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	for s := range g.sessions {
		if s.site != site && s.hasReplica(site) {
			go s.fc.write(fUpdated, 0, []byte(site))
		}
	}
}

// removedList: sites whose copies neighbours must delete — taken down, blocked,
// or switched off because the account expired or is waiting for approval.
func (g *Gateway) removedList() []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range g.tombs.Sites() {
		if g.store.Get(s) == nil {
			add(s)
		}
	}
	for _, a := range g.accounts.List() {
		if g.offline(a.Site) {
			add(a.Site)
		}
	}
	for _, s := range g.block.List() {
		add(s)
	}
	return out
}

func writeUnpublished(w http.ResponseWriter) {
	noticePage(w, http.StatusNotFound, "Sajt nije objavljen", "Vlasnik je uklonio ovaj sajt sa mreže.",
		"This site is not published", "The owner has taken this site off the network.")
}

// ---------- owner's request ----------

type UnpublishReq struct {
	PubKey string `json:"pubkey"`
	Time   int64  `json:"time"`
	Sig    string `json:"sig"`
}

func unpublishSigningBytes(site string, t int64) []byte {
	return []byte(fmt.Sprintf("moba-unpublish-v1\n%s\n%d", site, t))
}

func signUnpublish(id *Identity) UnpublishReq {
	t := time.Now().Unix()
	return UnpublishReq{PubKey: id.PubB64(), Time: t,
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(id.Priv, unpublishSigningBytes(id.SiteID(), t)))}
}

func (g *Gateway) handleUnpublish(w http.ResponseWriter, r *http.Request) {
	var req UnpublishReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	pub, err := decodePub(req.PubKey)
	if err != nil {
		http.Error(w, "loš ključ", http.StatusBadRequest)
		return
	}
	sig, err := base64.StdEncoding.DecodeString(req.Sig)
	site := siteIDFromPub(pub)
	if err != nil || !ed25519.Verify(pub, unpublishSigningBytes(site, req.Time), sig) {
		http.Error(w, "potpis nije ispravan", http.StatusForbidden)
		return
	}
	if d := time.Now().Unix() - req.Time; d > 600 || d < -600 {
		http.Error(w, "zahtev je zastareo (proveri sat na računaru)", http.StatusBadRequest)
		return
	}
	g.takeDown(site)
	log.Printf("vlasnik je uklonio sajt %s sa mreže", site)
	writeJSON(w, map[string]any{"ok": true})
}

// ---------- node side ----------

// Unpublish takes our site off the network: the gateway and the neighbours
// delete their copies. Our files, data, name and account stay.
func (n *Node) Unpublish() error {
	b, _ := json.Marshal(signUnpublish(n.id))
	resp, err := n.client.Post(n.gw()+"/_moba/api/unpublish", "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("kapija nije dostupna, pokušaj ponovo kad se veza vrati: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
			return errors.New("ova kapija još ne podržava uklanjanje sajta (potrebna je novija verzija kapije)")
		}
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("kapija: %s", bytes.TrimSpace(msg))
	}
	n.store.Remove(n.id.SiteID())
	n.mu.Lock()
	n.settings.Unpublished = true
	n.publishWarn = ""
	n.saveSettings()
	n.mu.Unlock()
	n.logf("sajt je uklonjen sa mreže; fajlovi i podaci na ovom računaru su ostali")
	return nil
}

func (n *Node) apiUnpublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	if err := n.Unpublish(); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// dropRemoved deletes local copies of sites the gateway says are gone.
// Returns true if anything was deleted. Caller holds replMu.
func (n *Node) dropRemoved() bool {
	resp, err := n.client.Get(n.gw() + "/_moba/api/removed")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false // an older gateway
	}
	var out struct {
		Sites []string `json:"sites"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out) != nil {
		return false
	}
	own := n.id.SiteID()
	changed := false
	for _, s := range out.Sites {
		if s == own || n.store.Get(s) == nil {
			continue
		}
		n.store.Remove(s)
		n.logf("sajt %s je uklonjen sa mreže, kopija obrisana", s)
		changed = true
	}
	return changed
}
