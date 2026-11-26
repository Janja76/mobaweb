package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// recoveryWholeMoba (0.13.39): one recovery key for every site of a Moba. The
// key made on one site is taken by the others (each with its own address on
// the gateway); a new key and turning it off apply to all; on a new computer
// the one key restores every site to its place; a copy from before (no place
// written in it) goes to the first site.
func (t *selfTest) recoveryWholeMoba() error {
	g := t.g
	root := filepath.Join(t.root, "kljuc-moba")
	mkSet := func(dir string) (*Node, *siteSet, error) {
		first, err := newNode(nodeConfig{dataDir: filepath.Join(dir, "node"), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
		if err != nil {
			return nil, nil, err
		}
		set, err := openSites(first, filepath.Join(dir, "sajtovi"), func(d string, p *Node) (*Node, error) {
			return newNode(nodeConfig{dataDir: d, gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50, primary: p})
		})
		return first, set, err
	}
	first, set, err := mkSet(filepath.Join(root, "stari"))
	if err != nil {
		return err
	}
	two, err := set.add()
	if err != nil {
		return err
	}
	three, err := set.add()
	if err != nil {
		return err
	}
	all := []*Node{first, two, three}
	for i, x := range all {
		if _, _, err := g.accounts.Open(x.id.SiteID(), fmt.Sprintf("10.9.0.%d", i+1), "", nil); err != nil {
			return err
		}
	}
	if first.recoverySlot() != "1" || two.recoverySlot() != "2" || three.recoverySlot() != "3" {
		return errors.New("mesta sajtova u Mobi nisu 1, 2, 3")
	}

	// the key is made on the second site
	code, m, body := t.recCall(two, two.apiRecovery, "POST", `{"action":"new"}`)
	if code != 200 {
		return fmt.Errorf("nov ključ: %d %s", code, body)
	}
	key, _ := m["key"].(string)
	if code, _, body := t.recCall(two, two.apiRecovery, "POST", `{"action":"confirm","last":"`+key[len(key)-4:]+`"}`); code != 200 {
		return fmt.Errorf("potvrda ključa: %d %s", code, body)
	}
	c2, _ := two.recoveryConf()
	if c2.Slot != "2" || c2.Base != c2.Lookup {
		return fmt.Errorf("ključ drugog sajta ne zna svoje mesto: %+v", c2)
	}
	for _, x := range []*Node{first, three} {
		c, on := x.recoveryConf()
		if !on || c.Pub != c2.Pub || c.Base != c2.Lookup || c.Lookup != siblingLookup(c2.Lookup, x.recoverySlot()) || c.Lookup == c2.Lookup {
			return fmt.Errorf("sajt %s nije dobio isti ključ sa svojom adresom: %+v", x.recoverySlot(), c)
		}
	}
	// the panel of each site says it is on, and how many sites the key covers
	if _, m, _ := t.recCall(three, three.apiRecovery, "GET", ""); m["on"] != true || m["sites"] != float64(3) {
		return fmt.Errorf("panel trećeg sajta: %v", m)
	}

	// a key made before 0.13.39 on one site only: the others take it, and it learns its place
	for _, x := range []*Node{first, three} {
		os.Remove(filepath.Join(x.dataDir, recoveryFile))
	}
	c2.Base, c2.Slot = "", ""
	two.setRecoveryConf(c2)
	if !three.recoveryAdopt() || three.recoveryAdopt() {
		return errors.New("treći sajt ne preuzima ključ (ili ga preuzima dvaput)")
	}
	if c, _ := two.recoveryConf(); c.Slot != "2" || c.Base != c.Lookup {
		return fmt.Errorf("stari ključ nije naučio svoje mesto: %+v", c)
	}
	if _, m, _ := t.recCall(first, first.apiRecovery, "GET", ""); m["on"] != true {
		return errors.New("prvi sajt ne prikazuje da je ključ uključen")
	}
	for _, x := range all {
		if err := x.recoverySync(true); err != nil {
			return fmt.Errorf("slanje kopije (%s): %v", x.recoverySlot(), err)
		}
	}

	// a new computer: the one key brings back all three, each to its place
	nf, nset, err := mkSet(filepath.Join(root, "novi"))
	if err != nil {
		return err
	}
	nf.noRestart = true
	code, m, body = t.recCall(nf, nf.apiRecoveryRestore, "POST", `{"key":"`+key+`"}`)
	if code != 200 || m["sites"] != float64(3) || m["site"] != first.id.SiteID() {
		return fmt.Errorf("oporavak cele Mobe: %d %s", code, body)
	}
	want := map[string]string{nf.dataDir: first.id.SiteID(), filepath.Join(nset.root, "2"): two.id.SiteID(), filepath.Join(nset.root, "3"): three.id.SiteID()}
	for dir, site := range want {
		if !restorePending(dir) {
			return fmt.Errorf("u %s ne čeka vraćen sajt", dir)
		}
		id, err := loadOrCreateIdentity(dir + restoreDir)
		if err != nil || id.SiteID() != site {
			return fmt.Errorf("u %s je pogrešan sajt", dir)
		}
	}
	if d := extraSiteDirs(nset.root); len(d) != 2 {
		return fmt.Errorf("posle ponovnog pokretanja Moba ne bi našla vraćene sajtove: %v", d)
	}
	if ok, err := applyPendingRestore(filepath.Join(nset.root, "2")); !ok || err != nil {
		return fmt.Errorf("vraćen drugi sajt se ne primenjuje: %v", err)
	}

	// a copy from before 0.13.39 (no place written in it) belongs to the first
	// site; the first site's own copy at its address is then the same place
	cOld, _ := two.recoveryConf()
	cOld.Base, cOld.Slot = "", ""
	two.setRecoveryConf(cOld)
	if err := two.recoverySync(true); err != nil {
		return err
	}
	nf2, nset2, err := mkSet(filepath.Join(root, "novi2"))
	if err != nil {
		return err
	}
	nf2.noRestart = true
	code, m, body = t.recCall(nf2, nf2.apiRecoveryRestore, "POST", `{"key":"`+key+`"}`)
	if code != 200 || m["sites"] != float64(2) {
		return fmt.Errorf("oporavak sa starom kopijom: %d %s", code, body)
	}
	if id, err := loadOrCreateIdentity(nf2.dataDir + restoreDir); err != nil || id.SiteID() != two.id.SiteID() {
		return errors.New("stara kopija (bez mesta) nije otišla na prvo mesto")
	}
	if restorePending(filepath.Join(nset2.root, "2")) || !restorePending(filepath.Join(nset2.root, "3")) {
		return errors.New("posle stare kopije ostali sajtovi nisu na svojim mestima")
	}
	// the gateway lets the other sites of the key through its limit, nothing else
	g.recRecent.Store("10.77.0.1", recentRecovery{base: cOld.Lookup, at: time.Now()})
	if !g.recoverySibling("10.77.0.1", siblingLookup(cOld.Lookup, "3")) || g.recoverySibling("10.77.0.1", siblingLookup(cOld.Lookup, "x")) || g.recoverySibling("10.77.0.1", strings.Repeat("ab", 16)) || g.recoverySibling("10.77.0.2", siblingLookup(cOld.Lookup, "3")) {
		return errors.New("kapija izuzima iz ograničenja pogrešne upite")
	}
	g.recRecent.Store("10.77.0.1", recentRecovery{base: cOld.Lookup, at: time.Now().Add(-3 * time.Minute)})
	if g.recoverySibling("10.77.0.1", siblingLookup(cOld.Lookup, "3")) {
		return errors.New("izuzetak od ograničenja traje duže od 2 minuta")
	}

	// a new key on the first site replaces the key of all; turning off is for all
	code, m, body = t.recCall(first, first.apiRecovery, "POST", `{"action":"new"}`)
	if code != 200 {
		return fmt.Errorf("novi ključ: %d %s", code, body)
	}
	k2, _ := m["key"].(string)
	if code, _, body := t.recCall(first, first.apiRecovery, "POST", `{"action":"confirm","last":"`+k2[len(k2)-4:]+`"}`); code != 200 {
		return fmt.Errorf("potvrda novog ključa: %d %s", code, body)
	}
	c1, _ := first.recoveryConf()
	for _, x := range []*Node{two, three} {
		if c, _ := x.recoveryConf(); c.Pub != c1.Pub || c.Lookup != siblingLookup(c1.Lookup, x.recoverySlot()) {
			return fmt.Errorf("novi ključ nije stigao do sajta %s", x.recoverySlot())
		}
	}
	if code, _, body := t.recCall(three, three.apiRecovery, "POST", `{"action":"off"}`); code != 200 {
		return fmt.Errorf("isključivanje: %d %s", code, body)
	}
	for _, x := range all {
		if _, on := x.recoveryConf(); on {
			return fmt.Errorf("ključ je ostao uključen na sajtu %s", x.recoverySlot())
		}
	}
	if x := first.recoveryAdopt(); x {
		return errors.New("posle isključivanja sajt je ponovo preuzeo ključ")
	}

	// a copy without a place (from before) belongs to the first site
	if slotOf([]byte("nije zip")) != "" {
		return errors.New("mesto iz oštećene kopije")
	}
	if !strings.HasPrefix(siblingLookup(c1.Lookup, "2"), "") || siblingLookup(c1.Lookup, "2") == siblingLookup(c1.Lookup, "3") || !lookupRe(siblingLookup(c1.Lookup, "2")) {
		return errors.New("adrese sajtova se ne razlikuju ili nisu ispravne")
	}
	return nil
}
