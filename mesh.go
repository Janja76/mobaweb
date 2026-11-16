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
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Copy goal ("Mreža kopija", part two). An owner can ask that at least N
// neighbours keep a copy of the site. The gateway lists such sites first in
// the catalog while they are below the goal, and a neighbour whose space is
// full makes room for them by dropping a copy of a site that has more copies
// than it needs. Nobody keeps more than they agreed to keep.

const (
	copyGoalMin = 2
	copyGoalMax = 5
)

type CopyGoals struct {
	mu   sync.Mutex
	path string
	want map[string]int // site → wanted number of copies
}

func openCopyGoals(dataDir string) *CopyGoals {
	c := &CopyGoals{path: filepath.Join(dataDir, "copy-goals.json"), want: map[string]int{}}
	if b, err := os.ReadFile(c.path); err == nil {
		json.Unmarshal(b, &c.want)
	}
	return c
}

func (c *CopyGoals) Set(site string, n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n == 0 {
		if _, ok := c.want[site]; !ok {
			return
		}
		delete(c.want, site)
	} else {
		c.want[site] = n
	}
	b, _ := json.Marshal(c.want)
	if os.WriteFile(c.path+".tmp", b, 0o600) == nil {
		os.Rename(c.path+".tmp", c.path)
	}
}

func (c *CopyGoals) Get(site string) int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.want[site]
}

// sortCatalog: sites furthest below their goal first (a site without a goal
// counts as wanting one copy), then the fewest holders.
func sortCatalog(out []CatalogEntry) {
	short := func(e CatalogEntry) int {
		w := e.Want
		if w < 1 {
			w = 1
		}
		if d := w - e.Holders; d > 0 {
			return d
		}
		return 0
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := short(out[i]), short(out[j]); a != b {
			return a > b
		}
		return out[i].Holders < out[j].Holders
	})
}

// pickEviction chooses which copy a full neighbour drops to make room for
// site e, which is below its goal. Only a copy of a site that still has at
// least its own goal (and at least two copies) after the drop is taken, the
// one with the largest surplus. Returns "" when nothing can be dropped.
// freed must cover what is missing: need bytes (0 = only a free slot).
func pickEviction(e CatalogEntry, held map[string]int64, cat map[string]CatalogEntry, need int64) string {
	if e.Want < copyGoalMin || e.Holders >= e.Want {
		return ""
	}
	best, bestSurplus := "", 0
	for site, size := range held {
		c, ok := cat[site]
		if !ok || size < need {
			continue
		}
		w := c.Want
		if w < 1 {
			w = 1
		}
		surplus := c.Holders - w // copies above the goal, counting this one
		if c.Holders < 2 || surplus < 1 {
			continue
		}
		if surplus > bestSurplus || (surplus == bestSurplus && site < best) {
			best, bestSurplus = site, surplus
		}
	}
	return best
}

// POST /_moba/api/copies  body: owner request "copies|<n>" (0 = no goal)
func (g *Gateway) handleCopyGoal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OwnerReq
		Copies int `json:"copies"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	site, err := verifyOwnerReq(req.OwnerReq, "copies|"+strconv.Itoa(req.Copies))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if req.Copies != 0 && (req.Copies < copyGoalMin || req.Copies > copyGoalMax) {
		http.Error(w, fmt.Sprintf("broj kopija može biti od %d do %d", copyGoalMin, copyGoalMax), http.StatusBadRequest)
		return
	}
	st := g.store.Get(site)
	if req.Copies != 0 && st == nil {
		http.Error(w, "sajt nije objavljen", http.StatusBadRequest)
		return
	}
	if req.Copies != 0 && isPrivate(st.Manifest) {
		http.Error(w, "privatan sajt se ne kopira kod komšija", http.StatusBadRequest)
		return
	}
	g.copyGoals.Set(site, req.Copies)
	if req.Copies != 0 {
		log.Printf("sajt %s traži najmanje %d kopija kod komšija (cilj)", site, req.Copies)
	}
	writeJSON(w, map[string]any{"copies": req.Copies})
}

// ---------- Moba side ----------

func (n *Node) SetCopyGoal(copies int) error {
	t := time.Now().Unix()
	req := struct {
		OwnerReq
		Copies int `json:"copies"`
	}{Copies: copies}
	req.OwnerReq = signOwnerReqWhat(n.id, "copies|"+strconv.Itoa(copies), t)
	b, _ := json.Marshal(req)
	resp, err := n.client.Post(n.gw()+"/_moba/api/copies", "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return errors.New(tr("ova kapija još ne prima cilj za broj kopija (potrebna je novija verzija kapije)", "this gateway does not take a copy goal yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return errors.New(strings.TrimSpace(string(msg)))
	}
	n.mu.Lock()
	n.settings.CopyGoal = copies
	n.saveSettings()
	n.mu.Unlock()
	if copies == 0 {
		n.logf("cilj za broj kopija je isključen")
	} else {
		n.logf("cilj: najmanje %d %s kod komšija", copies, map[bool]string{true: "kopije", false: "kopija"}[copies < 5])
	}
	return nil
}

func (n *Node) apiCopyGoal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Copies int `json:"copies"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if err := n.SetCopyGoal(req.Copies); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"copies": req.Copies})
}
