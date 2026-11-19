package main

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Moba's side of the recovery copy (see recovery.go). recovery.json holds only
// the public key and the copy's address (it goes into backups too, so a
// restored Moba keeps sending); how the sending went is in recovery-status.json.

const (
	recoveryFile       = "recovery.json"
	recoveryStatusFile = "recovery-status.json"
	recoveryEvery      = 10 * time.Minute   // how often Moba looks for changes
	recoveryRefresh    = 7 * 24 * time.Hour // sent again even without changes
	recoveryPendingFor = 30 * time.Minute   // a new key waits this long to be confirmed
)

type RecoveryConf struct {
	Pub     string `json:"pub"` // X25519, base64
	Lookup  string `json:"lookup"`
	Created int64  `json:"created"`
}

type RecoveryStatus struct {
	Sent    int64  `json:"sent,omitempty"`
	Sum     string `json:"sum,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Err     string `json:"err,omitempty"`
	ErrTime int64  `json:"err_time,omitempty"`
}

func (n *Node) recoveryConf() (RecoveryConf, bool) {
	var c RecoveryConf
	b, err := os.ReadFile(filepath.Join(n.dataDir, recoveryFile))
	if err != nil || json.Unmarshal(b, &c) != nil || c.Pub == "" || !lookupRe(c.Lookup) {
		return c, false
	}
	return c, true
}

func (n *Node) recoveryStatus() RecoveryStatus {
	var st RecoveryStatus
	if b, err := os.ReadFile(filepath.Join(n.dataDir, recoveryStatusFile)); err == nil {
		json.Unmarshal(b, &st)
	}
	return st
}

func (n *Node) saveRecoveryStatus(st RecoveryStatus) {
	writeJSONFile(filepath.Join(n.dataDir, recoveryStatusFile), st)
}

// recoverySync sends the copy to the gateway when something changed (or
// when force, or once a week anyway).
func (n *Node) recoverySync(force bool) error {
	n.recMu.Lock()
	defer n.recMu.Unlock()
	conf, ok := n.recoveryConf()
	if !ok {
		return nil
	}
	pubRaw, err := base64.StdEncoding.DecodeString(conf.Pub)
	if err != nil {
		return err
	}
	pub, err := ecdh.X25519().NewPublicKey(pubRaw)
	if err != nil {
		return err
	}
	plain, _, sum, err := n.backupZip(false)
	if err != nil {
		return err
	}
	st := n.recoveryStatus()
	if !force && st.Err == "" && st.Sum == sum && time.Since(time.Unix(st.Sent, 0)) < recoveryRefresh {
		return nil
	}
	blob, err := sealRecovery(pub, plain)
	if err == nil && len(blob) > recoveryMaxBlob {
		err = fmt.Errorf(tr("kopija je veća od %d MB (podaci i poruke); obriši stare poruke ili napravi rezervnu kopiju u fajl", "the copy is larger than %d MB (data and messages); delete old messages or make a backup file"), recoveryMaxBlob>>20)
	}
	if err == nil {
		err = n.postRecovery(conf.Lookup, blob)
	}
	if err != nil {
		st.Err, st.ErrTime = err.Error(), time.Now().Unix()
		n.saveRecoveryStatus(st)
		return err
	}
	if st.Err != "" || st.Sent == 0 {
		n.logf("kopija za oporavak je na kapiji")
	}
	n.saveRecoveryStatus(RecoveryStatus{Sent: time.Now().Unix(), Sum: sum, Size: int64(len(blob))})
	return nil
}

func gwError(resp *http.Response, old string) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return errors.New(old)
	}
	if msg := strings.TrimSpace(string(body)); msg != "" {
		return errors.New(msg)
	}
	return fmt.Errorf("kapija: %s", resp.Status)
}

const oldGatewayRecovery = "ova kapija još ne čuva kopije za oporavak (potrebna je novija verzija kapije)"

func (n *Node) postRecovery(lookup string, blob []byte) error {
	t := time.Now().Unix()
	req := RecoveryPut{Owner: signOwnerReqWhat(n.id, recoveryWhat(lookup, blob), t), Lookup: lookup, Blob: base64.StdEncoding.EncodeToString(blob)}
	b, _ := json.Marshal(req)
	resp, err := n.client.Post(n.gw()+"/_moba/api/oporavak", "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return gwError(resp, oldGatewayRecovery)
	}
	return nil
}

func (n *Node) recoveryOff() error {
	b, _ := json.Marshal(signOwnerReq(n.id, "oporavak-off"))
	resp, err := n.client.Post(n.gw()+"/_moba/api/oporavak/off", "application/json", bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		return gwError(resp, oldGatewayRecovery)
	}
	n.recMu.Lock()
	os.Remove(filepath.Join(n.dataDir, recoveryFile))
	os.Remove(filepath.Join(n.dataDir, recoveryStatusFile))
	n.recMu.Unlock()
	return nil
}

// fetchOwnSite: a Moba recovered without the site's files (from the gateway)
// takes the last published version back from the gateway.
func (n *Node) fetchOwnSite() error {
	b, _ := json.Marshal(signOwnerReq(n.id, "oporavak-sajt"))
	resp, err := n.client.Post(n.gw()+"/_moba/api/oporavak/sajt", "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return gwError(resp, oldGatewayRecovery)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, n.store.maxBytes+(2<<20)))
	if err != nil {
		return err
	}
	m, err := n.store.Put(raw) // verified: signed by this site's key, every hash
	if err != nil {
		return err
	}
	if m.Site != n.id.SiteID() {
		n.store.Remove(m.Site)
		return errors.New("kapija je poslala tuđi sajt")
	}
	n.logf("objavljena verzija sajta je vraćena sa kapije")
	return nil
}

func (n *Node) recoveryLoop() {
	time.Sleep(20 * time.Second)
	for {
		n.mu.Lock()
		published := n.settings.LastPublished != 0 && !n.settings.Unpublished
		n.mu.Unlock()
		if published && n.store.Get(n.id.SiteID()) == nil {
			if err := n.fetchOwnSite(); err != nil {
				n.logf("vraćanje sajta sa kapije: %v", err)
			}
		}
		n.recoverySync(false)
		time.Sleep(recoveryEvery)
	}
}

// fetchRecovery: on a new computer, the copy for a recovery key, opened.
func fetchRecovery(client *http.Client, gw, key string) ([]byte, error) {
	secret, err := parseRecoveryKey(key)
	if err != nil {
		return nil, err
	}
	priv, lookup, err := recoveryKeys(secret)
	if err != nil {
		return nil, err
	}
	resp, err := client.Get(gw + "/_moba/api/oporavak/" + lookup)
	if err != nil {
		return nil, fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusNotFound && strings.Contains(string(body), "nema kopije") {
			return nil, errors.New(tr("na kapiji nema kopije za ovaj ključ (možda je čuvanje isključeno ili je napravljen novi ključ)", "the gateway has no copy for this key (maybe it was turned off or a new key was made)"))
		}
		return nil, gwError(resp, oldGatewayRecovery)
	}
	blob, err := io.ReadAll(io.LimitReader(resp.Body, recoveryMaxBlob+1))
	if err != nil {
		return nil, err
	}
	return openRecovery(priv, blob)
}

// ---------- panel API ----------

func (n *Node) apiRecovery(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		conf, on := n.recoveryConf()
		st := n.recoveryStatus()
		n.mu.Lock()
		pending := n.recPending != nil && time.Since(n.recPendingAt) < recoveryPendingFor
		n.mu.Unlock()
		writeJSON(w, map[string]any{"on": on, "created": conf.Created, "sent": st.Sent, "size": st.Size, "err": st.Err, "err_time": st.ErrTime, "pending": pending})
		return
	}
	var req struct {
		Action string `json:"action"`
		Last   string `json:"last"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	switch req.Action {
	case "new": // a new key: shown once, to print; not used until confirmed
		secret := newRecoverySecret()
		key := formatRecoveryKey(secret)
		qr, _ := qrSVG(key)
		n.mu.Lock()
		n.recPending, n.recPendingAt = secret, time.Now()
		name, addr := n.settings.Name, n.publicURL
		n.mu.Unlock()
		writeJSON(w, map[string]any{"key": key, "qr": qr, "name": name, "site": n.id.SiteID(), "url": addr, "date": time.Now().Format("02.01.2006.")})
	case "confirm": // the owner typed the key's last group: it is printed or written down
		n.mu.Lock()
		secret := n.recPending
		if secret == nil || time.Since(n.recPendingAt) > recoveryPendingFor {
			n.mu.Unlock()
			http.Error(w, tr("ključ je istekao; napravi novi", "the key has expired; make a new one"), http.StatusBadRequest)
			return
		}
		key := formatRecoveryKey(secret)
		if strings.ToUpper(strings.TrimSpace(req.Last)) != key[len(key)-4:] {
			n.mu.Unlock()
			http.Error(w, tr("to nisu poslednja 4 znaka ključa; pogledaj odštampani ključ", "those are not the last 4 characters of the key; look at the printed key"), http.StatusBadRequest)
			return
		}
		n.recPending = nil
		n.mu.Unlock()
		priv, lookup, err := recoveryKeys(secret)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		conf := RecoveryConf{Pub: base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()), Lookup: lookup, Created: time.Now().Unix()}
		n.recMu.Lock()
		err = writeJSONFile(filepath.Join(n.dataDir, recoveryFile), conf)
		os.Remove(filepath.Join(n.dataDir, recoveryStatusFile))
		n.recMu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		n.logf("uključen ključ za oporavak")
		err = n.recoverySync(true) // the old key's copy is replaced at once
		res := map[string]any{"ok": true}
		if err != nil {
			res["err"] = err.Error()
		}
		writeJSON(w, res)
	case "now":
		if err := n.recoverySync(true); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	case "off":
		if err := n.recoveryOff(); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		n.logf("isključeno čuvanje kopije za oporavak (kopija na kapiji je obrisana)")
		writeJSON(w, map[string]any{"ok": true})
	default:
		http.Error(w, "nepoznata akcija", http.StatusBadRequest)
	}
}

// POST /api/recovery/restore {key} — on a new computer: the copy from the
// gateway, opened with the printed key, is made ready; Moba restarts.
func (n *Node) apiRecoveryRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	plain, err := fetchRecovery(n.client, n.gw(), req.Key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	meta, err := stageRestorePlain(n.dataDir, plain)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n.logf("kopija za oporavak sa kapije je spremna (%s), Moba se ponovo pokreće", meta.Site)
	writeJSON(w, map[string]any{"ok": true, "site": meta.Site, "name": meta.Name, "created": meta.Created})
	if n.noRestart {
		return
	}
	go func() {
		time.Sleep(800 * time.Millisecond)
		restartSelf()
	}()
}
