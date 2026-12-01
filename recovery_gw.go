package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RecoveryVault: the gateway's shelf for recovery copies. It keeps one copy
// per site (the newest), under oporavak/<site>.moba, and an index from the
// copy's address (which only the recovery key gives) to the site. The gateway
// cannot open the copies: they are encrypted to a key it never sees.
type RecoveryVault struct {
	mu    sync.Mutex
	dir   string
	bySit map[string]RecoveryEntry
}

type RecoveryEntry struct {
	Lookup string `json:"lookup"`
	Size   int64  `json:"size"`
	Time   int64  `json:"time"`
	// part 3 of a key in three parts (0.13.24), shown only to the signed-in
	// account; alone it opens nothing
	Share     string `json:"share,omitempty"`
	ShareTime int64  `json:"share_time,omitempty"`
	// 0.23.0: the copy's own file, a new name for every copy ("<site>.<version>.moba");
	// empty for a copy from before, which is "<site>.moba"
	File string `json:"file,omitempty"`
}

const recoveryDirName = "oporavak"

func openRecoveryVault(dataDir string) *RecoveryVault {
	v := &RecoveryVault{dir: filepath.Join(dataDir, recoveryDirName), bySit: map[string]RecoveryEntry{}}
	if !loadJSON(filepath.Join(v.dir, "index.json"), &v.bySit) || v.bySit == nil {
		v.bySit = map[string]RecoveryEntry{}
	}
	// a copy written but never put in the index (a crash in between): it goes
	if es, err := os.ReadDir(v.dir); err == nil {
		for _, de := range es {
			n := de.Name()
			// only next to a current copy of the same site (never when the index is missing or damaged)
			if e, ok := v.bySit[recoverySiteOf(n)]; ok && e.File != "" && e.File != n && strings.HasSuffix(n, ".moba") && strings.Count(n, ".") == 2 {
				os.Remove(filepath.Join(v.dir, n))
			}
		}
	}
	for site, e := range v.bySit { // e.g. after the gateway came back from a backup without this copy
		if _, err := os.Stat(v.file(site)); err != nil && e.Lookup != "" {
			if e.Share == "" {
				delete(v.bySit, site)
			} else {
				e.Lookup, e.Size = "", 0
				v.bySit[site] = e
			}
		}
	}
	return v
}

// file: the site's current copy (v.mu held, or a moment when nothing changes).
func (v *RecoveryVault) file(site string) string {
	if e, ok := v.bySit[site]; ok && e.File != "" {
		return filepath.Join(v.dir, e.File)
	}
	return filepath.Join(v.dir, site+".moba")
}

// recoverySiteOf: the site a copy's file name belongs to ("<site>.moba" or "<site>.<version>.moba").
func recoverySiteOf(name string) string {
	s := strings.TrimSuffix(name, ".moba")
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	return s
}

// writeRecoveryIndex: a variable so the self-test can make the index write fail.
var writeRecoveryIndex = writeDurable

func (v *RecoveryVault) saveIndex() error {
	b, _ := json.MarshalIndent(v.bySit, "", "  ")
	return writeRecoveryIndex(filepath.Join(v.dir, "index.json"), b)
}

func (v *RecoveryVault) Put(site, lookup string, blob []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := os.MkdirAll(v.dir, 0o700); err != nil {
		return err
	}
	// 0.23.0 (revision 1. 12., 2.5): every copy has its own file name. The new
	// copy is written whole first, then the index points to it, and only then
	// the old copy goes. A failure or a crash at any step leaves an index that
	// points to a copy that is really there (at worst an extra new file).
	name := site + "." + strconv.FormatInt(time.Now().UnixNano(), 36) + ".moba"
	path := filepath.Join(v.dir, name)
	if err := writeDurable(path, blob); err != nil {
		os.Remove(path)
		return err
	}
	oldFile := v.file(site)
	old, had := v.bySit[site]
	v.bySit[site] = RecoveryEntry{Lookup: lookup, Size: int64(len(blob)), Time: time.Now().Unix(), Share: old.Share, ShareTime: old.ShareTime, File: name}
	if err := v.saveIndex(); err != nil {
		if had {
			v.bySit[site] = old
		} else {
			delete(v.bySit, site)
		}
		os.Remove(path)
		return err
	}
	if oldFile != path {
		os.Remove(oldFile)
	}
	return nil
}

func (v *RecoveryVault) Remove(site string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.bySit[site]; !ok {
		return
	}
	f := v.file(site)
	delete(v.bySit, site)
	v.saveIndex()
	os.Remove(f)
}

// SetShare keeps (or, with "", forgets) part 3 of the site's key.
func (v *RecoveryVault) SetShare(site, share string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := os.MkdirAll(v.dir, 0o700); err != nil {
		return err
	}
	old, had := v.bySit[site]
	e := old
	e.Share, e.ShareTime = share, time.Now().Unix()
	if share == "" {
		e.ShareTime = 0
	}
	if e.Share == "" && e.Lookup == "" {
		delete(v.bySit, site)
	} else {
		v.bySit[site] = e
	}
	if err := v.saveIndex(); err != nil {
		if had {
			v.bySit[site] = old
		} else {
			delete(v.bySit, site)
		}
		return err
	}
	return nil
}

// Share: part 3 of the site's key, "" if it has none.
func (v *RecoveryVault) Share(site string) (string, int64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	e := v.bySit[site]
	return e.Share, e.ShareTime
}

func (v *RecoveryVault) Get(site string) (RecoveryEntry, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	e, ok := v.bySit[site]
	return e, ok
}

// Find: the copy at an address (only the holder of the recovery key knows it).
func (v *RecoveryVault) Find(lookup string) ([]byte, bool) {
	v.mu.Lock()
	site := ""
	for s, e := range v.bySit {
		if e.Lookup != "" && e.Lookup == lookup {
			site = s
			break
		}
	}
	v.mu.Unlock()
	if site == "" {
		return nil, false
	}
	b, err := os.ReadFile(v.file(site))
	return b, err == nil
}

type RecoveryPut struct {
	Owner  OwnerReq `json:"owner"`
	Lookup string   `json:"lookup"`
	Blob   string   `json:"blob"`
}

func recoveryWhat(lookup string, blob []byte) string {
	h := sha256.Sum256(blob)
	return "oporavak:" + lookup + ":" + hex.EncodeToString(h[:])
}

// POST /_moba/api/oporavak — the owner's Moba leaves (or replaces) its copy.
func (g *Gateway) handleRecoveryPut(w http.ResponseWriter, r *http.Request) {
	if g.diskFullNow() {
		diskFullError(w)
		return
	}
	var req RecoveryPut
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, recoveryMaxBlob*4/3+64<<10)).Decode(&req); err != nil {
		http.Error(w, "kopija je prevelika ili neispravna", http.StatusBadRequest)
		return
	}
	blob, err := base64.StdEncoding.DecodeString(req.Blob)
	if err != nil || len(blob) > recoveryMaxBlob || len(blob) < len(recoveryMagic)+60 || string(blob[:len(recoveryMagic)]) != recoveryMagic || !lookupRe(req.Lookup) {
		http.Error(w, "kopija nije ispravna", http.StatusBadRequest)
		return
	}
	site, err := verifyOwnerReq(req.Owner, recoveryWhat(req.Lookup, blob))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if a, ok := g.accounts.Get(site); !ok || a.Status == accBlocked {
		http.Error(w, "sajt još nema nalog na ovoj kapiji (nalog nastaje prvom objavom); kopija se šalje posle objave", http.StatusForbidden)
		return
	}
	if err := g.recovery.Put(site, req.Lookup, blob); err != nil {
		log.Printf("oporavak %s: %v", site, err)
		http.Error(w, "kapija nije mogla da sačuva kopiju", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "size": len(blob)})
}

type RecoveryShareReq struct {
	Owner OwnerReq `json:"owner"`
	Share string   `json:"share"` // "D3-…", or "" to forget it
}

func recoveryShareWhat(share string) string {
	h := sha256.Sum256([]byte(share))
	return "oporavak-deo:" + hex.EncodeToString(h[:])
}

// POST /_moba/api/oporavak/deo — the owner's Moba leaves part 3 of a key in
// three parts (or takes it away). It is shown only on the account's page, so
// the site must have an account.
func (g *Gateway) handleRecoveryShare(w http.ResponseWriter, r *http.Request) {
	var req RecoveryShareReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	site, err := verifyOwnerReq(req.Owner, recoveryShareWhat(req.Share))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if req.Share != "" {
		if x, _, ok := shareOf(req.Share); !ok || x != 3 {
			http.Error(w, "deo ključa nije ispravan", http.StatusBadRequest)
			return
		}
		if g.users.Status(site).Email == "" {
			http.Error(w, "za ključ u tri dela sajt mora imati nalog na sajtu kapije (treći deo se vidi samo posle prijave na nalog)", http.StatusForbidden)
			return
		}
	}
	if err := g.recovery.SetShare(site, req.Share); err != nil {
		log.Printf("oporavak %s: deo ključa: %v", site, err)
		http.Error(w, "kapija nije mogla da sačuva deo ključa", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// POST /_moba/api/oporavak/off — the owner turned it off: the copy is deleted.
func (g *Gateway) handleRecoveryOff(w http.ResponseWriter, r *http.Request) {
	site, ok := verifyOwner(w, r, "oporavak-off")
	if !ok {
		return
	}
	g.recovery.Remove(site)
	writeJSON(w, map[string]any{"ok": true})
}

// POST /_moba/api/oporavak/sajt — a recovered Moba takes back the published
// version of its site (also a private or switched-off one), signed by its key.
func (g *Gateway) handleRecoverySite(w http.ResponseWriter, r *http.Request) {
	site, ok := verifyOwner(w, r, "oporavak-sajt")
	if !ok {
		return
	}
	b, err := g.store.Bundle(site)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Write(b)
}

// GET /_moba/api/oporavak/<address> — a new computer fetches the copy. The
// address is 128 random bits that only the recovery key gives; the limit per
// address of the visitor is only there against noise.
func (g *Gateway) handleRecoveryGet(w http.ResponseWriter, r *http.Request, lookup string) {
	ip := g.clientIP(r)
	// one restore asks for the key's own address and then the addresses of the
	// other sites of the Moba (0.13.39): only the first one counts
	if !g.recoverySibling(ip, lookup) && !g.recoveryLimit.Allow(ip) {
		http.Error(w, "previše pokušaja, probaj za sat vremena", http.StatusTooManyRequests)
		return
	}
	if !lookupRe(lookup) {
		http.NotFound(w, r)
		return
	}
	if !g.recoverySibling(ip, lookup) {
		g.recRecent.Range(func(k, v any) bool { // old entries go (few: the limit above holds them back)
			if time.Since(v.(recentRecovery).at) > 2*time.Minute {
				g.recRecent.Delete(k)
			}
			return true
		})
		g.recRecent.Store(ip, recentRecovery{base: lookup, at: time.Now()})
	}
	b, ok := g.recovery.Find(lookup)
	if !ok {
		http.Error(w, "na kapiji nema kopije za ovaj ključ", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

// recentRecovery: the key address an address asked for last (0.13.39).
type recentRecovery struct {
	base string
	at   time.Time
}

// recoverySibling: lookup is the address of another site of the key this
// client just asked for (within two minutes).
func (g *Gateway) recoverySibling(ip, lookup string) bool {
	v, ok := g.recRecent.Load(ip)
	if !ok {
		return false
	}
	rr := v.(recentRecovery)
	if time.Since(rr.at) > 2*time.Minute {
		g.recRecent.Delete(ip)
		return false
	}
	for _, s := range recoverySlots() {
		if siblingLookup(rr.base, s) == lookup {
			return true
		}
	}
	return false
}
