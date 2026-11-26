package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// More sites in one Moba (0.13.33): the first site stays in its folder
// ("node"), the others are in "sajtovi/2" … "sajtovi/5", each with its own key,
// files, history, messages and bookings. All of them are online at the same
// time (each has its own connection to the gateway); the panel shows the one
// chosen with "Promeni sajt" (a cookie of this browser). The panel login,
// quitting and the space for neighbours belong to the computer, so they stay
// with the first site. On the gateway each site is approved (and paid) on its
// own, and one account (e-mail) holds up to 5 of them.

const maxSitesPerMoba = 5

const siteCookie = "moba_sajt"

type siteSet struct {
	mu      sync.Mutex
	first   *Node
	more    []*Node
	root    string                                       // the folder of the other sites
	newNode func(dir string, first *Node) (*Node, error) // replaceable in the self-test
	started bool
}

// extraSiteDirs: the folders of the other sites, in order (2, 3, …).
func extraSiteDirs(root string) []string {
	ents, _ := os.ReadDir(root)
	var nums []int
	seen := map[int]bool{}
	for _, e := range ents {
		name := strings.TrimSuffix(e.Name(), restoreDir) // "2.restore": a site restored before the restart
		if k, err := strconv.Atoi(name); err == nil && e.IsDir() && k >= 2 && k <= maxSitesPerMoba && !seen[k] {
			// a site, or one restored from the recovery key waiting for the restart
			if _, gone := os.Stat(filepath.Join(root, name, removeMark)); gone == nil {
				continue // removed, its move waits for the next start
			}
			if _, err := os.Stat(filepath.Join(root, name, "identity.key")); err == nil || restorePending(filepath.Join(root, name)) {
				nums, seen[k] = append(nums, k), true
			}
		}
	}
	sort.Ints(nums)
	out := make([]string, len(nums))
	for i, k := range nums {
		out[i] = filepath.Join(root, strconv.Itoa(k))
	}
	return out
}

// openSites: the other sites of this Moba, next to the first one.
func openSites(first *Node, root string, mk func(dir string, first *Node) (*Node, error)) (*siteSet, error) {
	s := &siteSet{first: first, root: root, newNode: mk}
	moveRemoved(root)
	for _, dir := range extraSiteDirs(root) {
		x, err := mk(dir, first)
		if err != nil {
			return nil, fmt.Errorf("sajt u %s: %v", dir, err)
		}
		s.more = append(s.more, x)
	}
	first.sites = s
	return s, nil
}

func (s *siteSet) others() []*Node {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*Node(nil), s.more...)
}

func (s *siteSet) all() []*Node {
	return append([]*Node{s.first}, s.others()...)
}

// pick: the site this browser chose (the first one when it chose none or one that is gone).
func (s *siteSet) pick(r *http.Request) *Node {
	c, err := r.Cookie(siteCookie)
	if err != nil {
		return s.first
	}
	for _, x := range s.all() {
		if x.id.SiteID() == c.Value {
			return x
		}
	}
	return s.first
}

type siteInfo struct {
	Site    string `json:"site"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Online  bool   `json:"online"`
	Current bool   `json:"current"`
	First   bool   `json:"first"`
	Dir     string `json:"dir"`
}

func (s *siteSet) list(cur *Node) []siteInfo {
	var out []siteInfo
	for _, x := range s.all() {
		x.mu.Lock()
		i := siteInfo{Site: x.id.SiteID(), Name: x.settings.Name, URL: x.publicURL, Online: x.fc != nil,
			Current: x == cur, First: x == s.first, Dir: x.settings.SiteDir}
		x.mu.Unlock()
		out = append(out, i)
	}
	return out
}

// add makes a new site (a new key) in the next free folder and starts it.
func (s *siteSet) add() (*Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if 1+len(s.more) >= maxSitesPerMoba {
		return nil, fmt.Errorf("u jednoj Mobi može najviše %d sajtova", maxSitesPerMoba)
	}
	used := map[string]bool{}
	for _, x := range s.more {
		used[filepath.Base(x.dataDir)] = true
	}
	dir := ""
	for k := 2; k <= maxSitesPerMoba; k++ {
		if !used[strconv.Itoa(k)] {
			dir = filepath.Join(s.root, strconv.Itoa(k))
			break
		}
	}
	if dir == "" {
		return nil, errors.New("nema slobodnog mesta za nov sajt")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	x, err := s.newNode(dir, s.first)
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	s.more = append(s.more, x)
	if s.started {
		x.start()
	}
	s.first.logf("nov sajt u ovoj Mobi: %s (%s)", x.id.SiteID(), dir)
	return x, nil
}

func choose(w http.ResponseWriter, site string) {
	http.SetCookie(w, &http.Cookie{Name: siteCookie, Value: site, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 10 * 365 * 86400}) // #nosec G124 -- izbor sajta u panelu na 127.0.0.1 (http, bez Secure), HttpOnly i SameSite su postavljeni
}

// serve: /api/sajtovi (the list), /api/sajtovi/izaberi and /api/sajtovi/novi.
func (s *siteSet) serve(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/api/sajtovi":
		writeJSON(w, map[string]any{"sites": s.list(s.pick(r)), "max": maxSitesPerMoba})
	case "/api/sajtovi/izaberi":
		if r.Method != http.MethodPost {
			http.Error(w, "POST", http.StatusMethodNotAllowed)
			return true
		}
		var req struct {
			Site string `json:"site"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		for _, x := range s.all() {
			if x.id.SiteID() == req.Site {
				choose(w, req.Site)
				writeJSON(w, map[string]any{"ok": true})
				return true
			}
		}
		http.Error(w, tr("nema takvog sajta u ovoj Mobi", "no such site in this Moba"), http.StatusNotFound)
	case "/api/sajtovi/ukloni":
		// the site shown in this browser leaves the Moba; the panel goes back to
		// the first site and Moba restarts without it
		if r.Method != http.MethodPost {
			http.Error(w, "POST", http.StatusMethodNotAllowed)
			return true
		}
		var req struct {
			Site string `json:"site"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		x := s.pick(r)
		if req.Site != x.id.SiteID() {
			http.Error(w, tr("u panelu je u međuvremenu izabran drugi sajt; osveži stranicu", "another site was chosen in the panel meanwhile; reload the page"), http.StatusConflict)
			return true
		}
		if _, err := s.remove(x); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return true
		}
		choose(w, s.first.id.SiteID())
		writeJSON(w, map[string]any{"ok": true, "boot": bootID})
		s.first.restartAfterRestore()
	case "/api/sajtovi/novi":
		if r.Method != http.MethodPost {
			http.Error(w, "POST", http.StatusMethodNotAllowed)
			return true
		}
		x, err := s.add()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return true
		}
		choose(w, x.id.SiteID())
		writeJSON(w, map[string]any{"ok": true, "site": x.id.SiteID()})
	default:
		return false
	}
	return true
}
