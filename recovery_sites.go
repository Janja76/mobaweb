package main

import (
	"archive/zip"
	"bytes"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// One recovery key for the whole Moba (0.13.39). The key is made on one site;
// the other sites of the same Moba take the same public key, each with its
// own address on the gateway, derived from the first address and the site's
// place in the Moba ("1" for the first site, "2" … "5" for the others). On a
// new computer the one key finds and restores all of them.

// recoverySlot: the site's place in its Moba.
func (n *Node) recoverySlot() string {
	if n.primary == nil {
		return "1"
	}
	return filepath.Base(n.dataDir)
}

// siblingLookup: the address of another site's copy, from the key's own address.
func siblingLookup(base, slot string) string {
	h := sha256.Sum256([]byte("moba-oporavak-1 sestra\n" + base + "\n" + slot))
	return hex.EncodeToString(h[:16])
}

// recoverySlots: every place a site can have in a Moba.
func recoverySlots() []string {
	out := []string{"1"}
	for k := 2; k <= maxSitesPerMoba; k++ {
		out = append(out, strconv.Itoa(k))
	}
	return out
}

// mobaSites: all sites of this Moba (this one alone when it has no others).
func (n *Node) mobaSites() []*Node {
	first := n
	if n.primary != nil {
		first = n.primary
	}
	if first.sites == nil {
		if first == n {
			return []*Node{n}
		}
		return []*Node{first, n}
	}
	return first.sites.all()
}

// confFor: the key's settings for site x, from the settings of the site that has it.
func confFor(c RecoveryConf, x *Node) RecoveryConf {
	base := c.Base
	if base == "" {
		base = c.Lookup
	}
	out := RecoveryConf{Pub: c.Pub, Base: base, Lookup: siblingLookup(base, x.recoverySlot()), Slot: x.recoverySlot(), Created: c.Created, Mode: c.Mode}
	return out
}

// setRecoveryConf writes the key's settings of this site; the copy goes out
// with the next sync (the status is dropped, so it goes at once).
func (n *Node) setRecoveryConf(c RecoveryConf) error {
	n.recMu.Lock()
	defer n.recMu.Unlock()
	if err := writeJSONFile(filepath.Join(n.dataDir, recoveryFile), c); err != nil {
		return err
	}
	os.Remove(filepath.Join(n.dataDir, recoveryStatusFile))
	return nil
}

// recoveryAdopt: a site without the key takes the key of another site in this
// Moba. A key made before 0.13.39 also learns its place here, so the copy says
// where it belongs. Returns true when this site took the key.
func (n *Node) recoveryAdopt() bool {
	if _, on := n.recoveryConf(); on {
		return false
	}
	for _, x := range n.mobaSites() {
		if x == n {
			continue
		}
		c, ok := x.recoveryConf()
		if !ok {
			continue
		}
		if c.Slot == "" {
			c.Base, c.Slot = c.Lookup, x.recoverySlot()
			x.setRecoveryConf(c)
		}
		if err := n.setRecoveryConf(confFor(c, n)); err != nil {
			n.logf("ključ za oporavak drugog sajta u ovoj Mobi nije preuzet: %v", err)
			return false
		}
		n.logf("ključ za oporavak važi i za ovaj sajt (isti ključ kao za ostale sajtove u ovoj Mobi)")
		return true
	}
	return false
}

// recoveryForAll: a new key (made on n) replaces the key of every other site.
func (n *Node) recoveryForAll(c RecoveryConf, share string) {
	for _, x := range n.mobaSites() {
		if x == n {
			continue
		}
		if share != "" {
			if err := x.postRecoveryShare(share); err != nil {
				x.logf("deo 3 ključa za oporavak: %v", err)
			}
		}
		if err := x.setRecoveryConf(confFor(c, x)); err != nil {
			x.logf("ključ za oporavak: %v", err)
			continue
		}
		go x.recoverySync(true)
	}
}

// recoveryOffAll: turning the key off turns it off for every site of the Moba.
func (n *Node) recoveryOffAll() error {
	if err := n.recoveryOff(); err != nil {
		return err
	}
	for _, x := range n.mobaSites() {
		if x == n {
			continue
		}
		if _, on := x.recoveryConf(); !on {
			continue
		}
		if err := x.recoveryOff(); err != nil {
			x.logf("isključivanje ključa za oporavak: %v", err)
		}
	}
	return nil
}

// recoveryCopy: one opened copy and where it belongs.
type recoveryCopy struct {
	plain []byte
	slot  string
}

// fetchRecoveryAll: on a new computer, every copy made with this key.
func fetchRecoveryAll(client *http.Client, gw, key, key2 string) ([]recoveryCopy, error) {
	secret, err := recoverySecretFrom(key, key2)
	if err != nil {
		return nil, err
	}
	priv, base, err := recoveryKeys(secret)
	if err != nil {
		return nil, err
	}
	var out []recoveryCopy
	seen := map[string]bool{}
	add := func(lookup string) error {
		plain, err := fetchRecoveryAt(client, gw, priv, lookup)
		if err != nil {
			return err
		}
		if plain == nil {
			return nil
		}
		slot := slotOf(plain)
		if slot == "" {
			slot = "1" // a copy from before 0.13.39 belongs to the first site
		}
		if seen[slot] {
			return nil
		}
		seen[slot] = true
		out = append(out, recoveryCopy{plain: plain, slot: slot})
		return nil
	}
	if err := add(base); err != nil {
		return nil, err
	}
	for _, s := range recoverySlots() {
		if err := add(siblingLookup(base, s)); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, errors.New(tr("na kapiji nema kopije za ovaj ključ (možda je čuvanje isključeno ili je napravljen novi ključ)", "the gateway has no copy for this key (maybe it was turned off or a new key was made)"))
	}
	return out, nil
}

// fetchRecoveryAt: the copy at one address, opened; nil when there is none.
func fetchRecoveryAt(client *http.Client, gw string, priv *ecdh.PrivateKey, lookup string) ([]byte, error) {
	resp, err := client.Get(gw + "/_moba/api/oporavak/" + lookup) // #nosec G704 -- adresa je kapija koju je vlasnik izabrao, lookup je heks izveden iz ključa
	if err != nil {
		return nil, fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusNotFound && strings.Contains(string(body), "nema kopije") {
			return nil, nil
		}
		return nil, gwError(resp, oldGatewayRecovery)
	}
	blob, err := io.ReadAll(io.LimitReader(resp.Body, recoveryMaxBlob+1))
	if err != nil {
		return nil, err
	}
	return openRecovery(priv, blob)
}

// slotOf: the site's place written in the copy's recovery.json ("" when none).
func slotOf(plain []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(plain), int64(len(plain)))
	if err != nil {
		return ""
	}
	for _, f := range zr.File {
		if f.Name != recoveryFile {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return ""
		}
		var c RecoveryConf
		err = json.NewDecoder(io.LimitReader(rc, 8192)).Decode(&c)
		rc.Close()
		if err != nil {
			return ""
		}
		for _, s := range recoverySlots() {
			if c.Slot == s {
				return s
			}
		}
	}
	return ""
}

// recoveryTarget: the data folder a copy goes to in this Moba.
func (n *Node) recoveryTarget(slot string) string {
	first := n
	if n.primary != nil {
		first = n.primary
	}
	if slot == "1" {
		return first.dataDir
	}
	if first.sites == nil || first.sites.root == "" {
		return ""
	}
	return filepath.Join(first.sites.root, slot)
}
