package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// keptSites: whose site content goes into a backup "with sites".
//
// Only accounts the operator approved (status "active") that are working or in
// their grace period after a paid period. Left out: trials, accounts waiting for
// approval, switched off and blocked ones (also those blocked in blocklist.txt).
// Their names and account records are always in the backup; only the site
// content is not — the owner's Moba sends it again when it next connects.
func keptSites(dataDir string) map[string]bool {
	keep := map[string]bool{}
	pol := Policy{GraceDays: 5}
	if b, err := os.ReadFile(filepath.Join(dataDir, "policy.json")); err == nil {
		json.Unmarshal(b, &pol)
	}
	var accs []Account
	if b, err := os.ReadFile(filepath.Join(dataDir, "accounts.json")); err == nil {
		json.Unmarshal(b, &accs)
	}
	blocked := map[string]bool{}
	if f, err := os.Open(filepath.Join(dataDir, "blocklist.txt")); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			l := strings.ToLower(strings.TrimSpace(sc.Text()))
			if i := strings.IndexByte(l, '#'); i >= 0 {
				l = strings.TrimSpace(l[:i])
			}
			if l != "" {
				blocked[l] = true
			}
		}
		f.Close()
	}
	nameOf := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(dataDir, "names.json")); err == nil {
		var byName map[string]NameRecord
		if json.Unmarshal(b, &byName) == nil {
			for n, r := range byName {
				nameOf[r.Site] = n
			}
		}
	}
	now := time.Now().Unix()
	for _, a := range accs {
		if a.Status != accActive || blocked[a.Site] || (nameOf[a.Site] != "" && blocked[nameOf[a.Site]]) {
			continue
		}
		if st := stateOf(a, pol.GraceDays, now); st == stOK || st == stGrace {
			keep[a.Site] = true
		}
	}
	return keep
}
