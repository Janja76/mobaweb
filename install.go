package main

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

// 0.40.0: a random mark of the Moba installation, the same for all its sites,
// so the gateway can count computers and not only sites. It says nothing about
// the computer: 16 random bytes made once, in the first site's folder.

const installFile = "instalacija.id"

var (
	installMu    sync.Mutex
	installCache = map[string]string{}
	installRe    = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// installID of a site: the first site's (the others of this Moba have it as primary)
func (n *Node) installID() string {
	if n.primary != nil {
		return installID(n.primary.dataDir)
	}
	return installID(n.dataDir)
}

func installID(root string) string {
	installMu.Lock()
	defer installMu.Unlock()
	if id := installCache[root]; id != "" {
		return id
	}
	p := filepath.Join(root, installFile)
	if b, err := os.ReadFile(p); err == nil && installRe.Match(b) { // #nosec G304 -- fajl u folderu Mobe
		installCache[root] = string(b)
		return string(b)
	}
	var r [16]byte
	if _, err := rand.Read(r[:]); err != nil {
		return ""
	}
	id := hex.EncodeToString(r[:])
	if err := os.WriteFile(p, []byte(id), 0o600); err != nil {
		return ""
	}
	installCache[root] = id
	return id
}

// cleanInstall: on the gateway, only the expected shape
func cleanInstall(s string) string {
	if installRe.MatchString(s) {
		return s
	}
	return ""
}

// onlineComputersLocked (g.mu held): the connected sites, those of one installation counted once
func (g *Gateway) onlineComputersLocked() int {
	seen := map[string]bool{}
	for s := range g.sessions {
		k := "s:" + s.site
		if s.install != "" {
			k = "i:" + s.install
		}
		seen[k] = true
	}
	return len(seen)
}
