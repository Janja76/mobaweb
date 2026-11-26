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
	"strings"
	"time"
)

// Removing another site from a Moba for good (0.13.40): the gateway forgets it
// (copy, name, its place on the user account, statistics, recovery copy,
// queued messages, own domain), and Moba moves its data aside and restarts
// without it. Its folder with pages on the computer is not touched. The first
// site of a Moba is not removed this way (it holds the computer's settings).

const siteRemoveWhat = "ukloni-sajt"

// POST /_moba/api/ukloni-sajt — signed by the site's own key.
func (g *Gateway) handleSiteRemove(w http.ResponseWriter, r *http.Request) {
	var req OwnerReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	site, err := verifyOwnerReq(req, siteRemoveWhat)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if g.users != nil {
		g.users.RemoveSite(site)
	}
	g.accounts.MarkTrialUsed(site)
	if err := g.purgeSite(site); err != nil {
		log.Printf("uklanjanje sajta %s: %v", site, err)
	}
	if g.ledger != nil {
		g.ledger.add("sajt", site)
	}
	log.Printf("sajt %s je uklonjen na zahtev vlasnika (iz njegove Mobe)", site)
	writeJSON(w, map[string]any{"ok": true})
}

// removeFromGateway: the gateway forgets this site.
func (n *Node) removeFromGateway() error {
	b, _ := json.Marshal(signOwnerReq(n.id, siteRemoveWhat))
	resp, err := n.client.Post(n.gw()+"/_moba/api/ukloni-sajt", "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return errors.New(tr("kapija još ne zna za uklanjanje sajta (starija verzija kapije)", "the gateway does not know about removing a site yet (an older gateway)"))
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return errors.New(strings.TrimSpace(string(body)))
	}
	return nil
}

// removedDir: where the data of a removed site is kept on this computer.
func removedDir(root, dir string) string {
	return filepath.Join(root, "uklonjeni", filepath.Base(dir)+"-"+time.Now().Format("2006-01-02_15-04-05"))
}

// remove: the site x leaves this Moba. The gateway first; then its data goes
// aside (kept, not deleted) and the site is gone from the list.
func (s *siteSet) remove(x *Node) (string, error) {
	if x == s.first {
		return "", errors.New(tr("prvi sajt ne može da se ukloni iz Mobe (on čuva podešavanja ovog računara); možeš ga ukloniti sa mreže ili obrisati nalog", "the first site cannot be removed from Moba (it holds this computer's settings); you can take it off the network or delete the account"))
	}
	if err := x.removeFromGateway(); err != nil {
		return "", err
	}
	s.mu.Lock()
	for i, y := range s.more {
		if y == x {
			s.more = append(s.more[:i], s.more[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
	// the data moves aside when Moba starts again (files of a running site
	// may be open, on Windows they cannot be moved now)
	if err := os.WriteFile(filepath.Join(x.dataDir, removeMark), []byte(time.Now().Format(time.RFC3339)+"\n"), 0o600); err != nil {
		return "", fmt.Errorf(tr("sajt je uklonjen sa kapije, ali oznaka za uklanjanje nije upisana (%v); zatvori Mobu i obriši folder %s", "the site is removed from the gateway, but the mark for removal was not written (%v); close Moba and delete the folder %s"), err, x.dataDir)
	}
	s.first.logf("sajt %s je uklonjen iz ove Mobe; njegovi podaci se pri sledećem pokretanju premeštaju u %s", x.id.SiteID(), filepath.Join(s.root, "uklonjeni"))
	return x.id.SiteID(), nil
}

// removeMark: a site folder with this file is moved aside at start.
const removeMark = "UKLONJEN"

// moveRemoved: at start, sites marked as removed go to sajtovi/uklonjeni.
func moveRemoved(root string) {
	ents, _ := os.ReadDir(root)
	for _, e := range ents {
		dir := filepath.Join(root, e.Name())
		if _, err := os.Stat(filepath.Join(dir, removeMark)); err != nil || !e.IsDir() {
			continue
		}
		to := removedDir(root, dir)
		if os.MkdirAll(filepath.Dir(to), 0o700) == nil {
			if err := renameDir(dir, to); err != nil {
				log.Printf("uklonjen sajt %s nije premešten: %v", dir, err)
			}
		}
	}
}
