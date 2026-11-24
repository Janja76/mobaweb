package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// deletionLedger (0.13.26): a restore from an older backup does not bring
// back deleted accounts and sites; what was opened again after the deletion stays.
func (t *selfTest) deletionLedger() error {
	g := t.g
	now := time.Now().Unix()
	// ---- merging ----
	m := mergeLedger([]ledgerEntry{{"sajt", "a", 10}, {"nalog", "mail:x", 5}}, []ledgerEntry{{"sajt", "a", 20}, {"sajt", "b", 1}, {"čudno", "c", 1}})
	if len(m) != 3 || m[len(m)-1].ID != "a" || m[len(m)-1].T != 20 {
		return fmt.Errorf("spajanje spiskova: %+v", m)
	}

	// ---- the gateway deletes again what came back ----
	if _, err := g.users.LinkVerified("led-stari-sajt-000000000000000000", "stari.nalog@primer.rs", "google", "s"); err != nil {
		return err
	}
	if _, err := g.users.LinkVerified("led-novi-sajt-0000000000000000000", "novi.nalog@primer.rs", "google", "n"); err != nil {
		return err
	}
	defer g.users.Unlink("led-novi-sajt-0000000000000000000")
	g.users.mu.Lock()
	g.users.Accounts["stari.nalog@primer.rs"].Created = now - 1000 // opened before the deletion
	g.users.mu.Unlock()
	// a published site that came back, and one published again after its deletion
	origPol := g.accounts.Policy()
	pol := origPol
	pol.RequireUser, pol.Trial = false, true
	pol.IPLimits = map[string]int{"127.0.0.1": 1000}
	if err := g.accounts.SetPolicy(pol); err != nil {
		return err
	}
	defer g.accounts.SetPolicy(origPol)
	mk := func(i int) (*Node, error) {
		n, err := newNode(nodeConfig{dataDir: filepath.Join(t.root, fmt.Sprintf("led-%d", i)), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
		if err != nil {
			return nil, err
		}
		dir := filepath.Join(t.root, fmt.Sprintf("led-sajt-%d", i))
		writeFiles(dir, map[string]string{"index.html": fmt.Sprintf("<title>l%d</title><p>sajt %d</p>", i, i)})
		if _, err := n.Publish(dir); err != nil {
			return nil, err
		}
		if n.publishWarn != "" {
			return nil, errors.New(n.publishWarn)
		}
		return n, nil
	}
	back, err := mk(1)
	if err != nil {
		return err
	}
	again, err := mk(2)
	if err != nil {
		return err
	}
	bs, as := back.id.SiteID(), again.id.SiteID()
	if g.store.Get(bs) == nil || g.store.Get(as) == nil {
		return errors.New("probni sajtovi nisu objavljeni")
	}
	g.ledger.mu.Lock()
	saved := g.ledger.e
	g.ledger.e = mergeLedger(g.ledger.e, []ledgerEntry{
		{"nalog", mailMarker("stari.nalog@primer.rs"), now - 500},
		{"nalog", mailMarker("novi.nalog@primer.rs"), now - 500}, // deleted once, opened again later
		{"sajt", bs, now + 5},
		{"sajt", as, now - 500}, // published again after the deletion
	})
	g.ledger.mu.Unlock()
	defer func() {
		g.ledger.mu.Lock()
		g.ledger.e = saved
		g.ledger.mu.Unlock()
	}()
	g.applyLedger()
	if g.users.hasAccount("stari.nalog@primer.rs") {
		return errors.New("nalog obrisan posle kopije se vratio")
	}
	if !g.users.hasAccount("novi.nalog@primer.rs") {
		return errors.New("nalog otvoren ponovo posle brisanja je obrisan")
	}
	if g.store.Get(bs) != nil {
		return errors.New("sajt obrisan posle kopije se vratio")
	}
	if _, ok := g.accounts.Get(bs); ok {
		return errors.New("sajt obrisan posle kopije: ostao je zapis o roku")
	}
	if g.store.Get(as) == nil {
		return errors.New("sajt objavljen ponovo posle brisanja je obrisan")
	}
	g.accounts.mu.Lock()
	marked := g.accounts.used[bs] != 0 && g.accounts.used[mailMarker("stari.nalog@primer.rs")] != 0
	g.accounts.mu.Unlock()
	if !marked {
		return errors.New("posle ponovnog brisanja nema oznake probnog perioda")
	}

	// ---- a restore keeps the newer list ----
	src, dst := filepath.Join(t.root, "led-kopija"), filepath.Join(t.root, "led-server")
	os.MkdirAll(src, 0o700)
	os.MkdirAll(dst, 0o700)
	writeLedger(filepath.Join(src, ledgerFile), []ledgerEntry{{"sajt", "iz-kopije", 1}})
	os.WriteFile(filepath.Join(src, "nalozi.json"), []byte(`{}`), 0o600)
	writeLedger(filepath.Join(dst, ledgerFile), []ledgerEntry{{"sajt", "na-serveru", 2}})
	pw := "lozinka-kopije-123"
	enc := func(dir string, mode int, out string) error {
		plain, err := archiveDataDirMode(dir, mode)
		if err != nil {
			return err
		}
		blob, err := encryptBackup(pw, plain)
		if err != nil {
			return err
		}
		return os.WriteFile(out, blob, 0o600)
	}
	if err := enc(src, archiveData, filepath.Join(t.root, "led.mobakapija")); err != nil {
		return err
	}
	cloud := filepath.Join(t.root, "led-oblak")
	os.MkdirAll(cloud, 0o700)
	writeLedger(filepath.Join(cloud, ledgerFile), []ledgerEntry{{"nalog", "mail:iz-oblaka", 3}})
	os.WriteFile(filepath.Join(cloud, "nalozi.json"), []byte(`{"tajna":1}`), 0o600)
	if err := enc(cloud, archiveLedger, filepath.Join(t.root, "obrisano.mobakapija")); err != nil {
		return err
	}
	if plain, _, err := openGatewayBackup(filepath.Join(t.root, "obrisano.mobakapija"), pw); err != nil || len(ledgerFromArchive(plain)) != 1 {
		return fmt.Errorf("kopija samo spiska obrisanih: %v", err)
	} else if n, _ := extractGatewayArchive(plain, filepath.Join(t.root, "led-provera")); n != 1 {
		return fmt.Errorf("kopija spiska obrisanih sadrži i druge fajlove (%d)", n)
	}
	if _, err := gatewayRestore(filepath.Join(t.root, "led.mobakapija"), dst, pw, filepath.Join(t.root, "obrisano.mobakapija"), false); err != nil {
		return err
	}
	got := map[string]bool{}
	for _, e := range readLedger(filepath.Join(dst, ledgerFile)) {
		got[e.ID] = true
	}
	if !got["iz-kopije"] || !got["na-serveru"] || !got["mail:iz-oblaka"] {
		return fmt.Errorf("posle obnove spisak obrisanih nije spojen: %v", got)
	}
	return nil
}
