package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// The list of deletions (0.13.26). When an account or a site is deleted, the
// gateway writes a short note here: the site's ID, or for an account only the
// one-way marker of its e-mail (the address cannot be read from it), and when.
//
// Why: if the gateway is ever restored from a backup made before a deletion,
// the deleted account and its sites would come back. The list is newer than
// the backup: on a restore it is merged (the list on the server before the
// restore, the one in the backup, and the newest one from the cloud, which the
// server uploads, encrypted, right after every deletion), and at start the
// gateway deletes again whatever the list says is deleted.
//
// A deletion applies only to what existed at that time: an account opened or a
// site published again after the deletion (by the same owner) stays.

const ledgerFile = "obrisano.json"

type ledgerEntry struct {
	Kind string `json:"k"`  // "sajt" or "nalog"
	ID   string `json:"id"` // site ID, or the mail marker ("mail:…")
	T    int64  `json:"t"`  // when it was deleted
}

type Ledger struct {
	mu   sync.Mutex
	path string
	e    []ledgerEntry
}

func openLedger(dataDir string) *Ledger {
	p := filepath.Join(dataDir, ledgerFile)
	return &Ledger{path: p, e: readLedger(p)}
}

func readLedger(path string) []ledgerEntry {
	var f struct {
		E []ledgerEntry `json:"e"`
	}
	if b, err := os.ReadFile(path); err == nil { // #nosec G304 -- putanja je u folderu kapije ili je daje operater
		json.Unmarshal(b, &f)
	}
	return f.E
}

// mergeLedger: all entries, one per kind+ID, the newest time kept.
func mergeLedger(lists ...[]ledgerEntry) []ledgerEntry {
	m := map[string]ledgerEntry{}
	for _, l := range lists {
		for _, e := range l {
			if e.ID == "" || (e.Kind != "sajt" && e.Kind != "nalog") {
				continue
			}
			k := e.Kind + "|" + e.ID
			if old, ok := m[k]; !ok || e.T > old.T {
				m[k] = e
			}
		}
	}
	out := make([]ledgerEntry, 0, len(m))
	for _, e := range m {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].T != out[j].T {
			return out[i].T < out[j].T
		}
		return out[i].Kind+out[i].ID < out[j].Kind+out[j].ID
	})
	return out
}

func writeLedger(path string, e []ledgerEntry) error {
	b, _ := json.Marshal(map[string]any{"e": e})
	return writeDurable(path, b)
}

// add notes deletions now. A failed write is logged; the deletion itself stands.
func (l *Ledger) add(kind string, ids ...string) {
	if l == nil || len(ids) == 0 {
		return
	}
	now := time.Now().Unix()
	var add []ledgerEntry
	for _, id := range ids {
		add = append(add, ledgerEntry{Kind: kind, ID: id, T: now})
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.e = mergeLedger(l.e, add)
	if err := writeLedger(l.path, l.e); err != nil {
		log.Printf("spisak obrisanih: upis nije uspeo: %v", err)
	}
}

func (l *Ledger) entries() []ledgerEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]ledgerEntry(nil), l.e...)
}

// applyLedger deletes again what the list says was deleted, if it came back
// (a restore from an older backup). Returns how many accounts and sites.
func (g *Gateway) applyLedger() (accounts, sites int) {
	for _, e := range g.ledger.entries() {
		switch e.Kind {
		case "nalog":
			g.accounts.MarkTrialUsed(e.ID)
			accounts += g.users.deleteByMarker(e.ID, e.T) // its sites have their own entries
		case "sajt":
			g.accounts.MarkTrialUsed(e.ID)
			if g.users.siteCreatedBefore(e.ID, e.T) {
				g.users.RemoveSite(e.ID)
			}
			acc, ok := g.accounts.Get(e.ID)
			back := (ok && acc.Created <= e.T) || (!ok && (g.store.Get(e.ID) != nil || g.names.NameOf(e.ID) != ""))
			if back {
				if err := g.purgeSite(e.ID); err != nil {
					log.Printf("spisak obrisanih: %s: %v", e.ID, err)
				}
				sites++
			}
		}
	}
	if accounts+sites > 0 {
		log.Printf("spisak obrisanih: ponovo obrisano naloga %d, sajtova %d (vraćeni iz starije kopije)", accounts, sites)
	}
	return accounts, sites
}
