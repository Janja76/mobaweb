package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (t *selfTest) recCall(n *Node, h http.HandlerFunc, method, body string) (int, map[string]any, string) {
	r := httptest.NewRequest(method, "/api/recovery", strings.NewReader(body))
	w := httptest.NewRecorder()
	h(w, r)
	var m map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	return w.Code, m, strings.TrimSpace(w.Body.String())
}

// recoveryKey: the printed key reads back (also sloppily typed), and a typo is caught.
func (t *selfTest) recoveryKey() error {
	secret := []byte("0123456789abcdefghij")
	key := formatRecoveryKey(secret)
	if len(key) != 44 || strings.Count(key, "-") != 8 {
		return fmt.Errorf("ključ nije 9 grupa po 4 znaka: %s", key)
	}
	for _, typed := range []string{key, strings.ToLower(key), strings.ReplaceAll(key, "-", " "), strings.ReplaceAll(key, "-", "")} {
		got, err := parseRecoveryKey(typed)
		if err != nil || !bytes.Equal(got, secret) {
			return fmt.Errorf("ključ %q se ne čita (%v)", typed, err)
		}
	}
	if strings.ContainsAny(key, "0") {
		if got, err := parseRecoveryKey(strings.ReplaceAll(key, "0", "O")); err != nil || !bytes.Equal(got, secret) {
			return errors.New("slovo O umesto nule se ne prihvata")
		}
	}
	// every single wrong character is noticed
	for i, c := range key {
		if c == '-' {
			continue
		}
		for _, d := range crockford {
			if d == c {
				continue
			}
			bad := key[:i] + string(d) + key[i+1:]
			if got, err := parseRecoveryKey(bad); err == nil && !bytes.Equal(got, secret) {
				return fmt.Errorf("pogrešno prepisan ključ (%d. znak) je prihvaćen", i+1)
			}
		}
	}
	if _, err := parseRecoveryKey(key[:len(key)-1]); err == nil {
		return errors.New("prekratak ključ je prihvaćen")
	}
	// the copy opens only with its own key
	priv, look, err := recoveryKeys(secret)
	if err != nil || !lookupRe(look) {
		return fmt.Errorf("izvođenje ključeva: %v", err)
	}
	blob, err := sealRecovery(priv.PublicKey(), []byte("tajna sadržina"))
	if err != nil {
		return err
	}
	if p, err := openRecovery(priv, blob); err != nil || string(p) != "tajna sadržina" {
		return fmt.Errorf("kopija se ne otvara svojim ključem: %v", err)
	}
	other, _, _ := recoveryKeys([]byte("drugi-kljuc-20-bajta"))
	if _, err := openRecovery(other, blob); err == nil {
		return errors.New("kopiju je otvorio pogrešan ključ")
	}
	blob[len(blob)-1] ^= 1
	if _, err := openRecovery(priv, blob); err == nil {
		return errors.New("izmenjena kopija je prihvaćena")
	}
	return nil
}

// recoveryCopy: the owner turns it on, the gateway keeps a copy it cannot read,
// a new computer gets the site back with the key alone; turning it off deletes it.
func (t *selfTest) recoveryCopy() error {
	n := t.owner
	site := n.id.SiteID()
	code, _, _ := t.recCall(n, n.apiRecovery, "POST", `{"action":"confirm","last":"AAAA"}`)
	if code == 200 {
		return errors.New("potvrda bez napravljenog ključa je prihvaćena")
	}
	code, k, body := t.recCall(n, n.apiRecovery, "POST", `{"action":"new"}`)
	if code != 200 {
		return fmt.Errorf("novi ključ: %d %s", code, body)
	}
	key, _ := k["key"].(string)
	if _, err := parseRecoveryKey(key); err != nil || !strings.Contains(fmt.Sprint(k["qr"]), "<svg") {
		return fmt.Errorf("panel nije dobio ispravan ključ i QR kod: %v", k)
	}
	if _, ok := n.recoveryConf(); ok {
		return errors.New("ključ je uključen pre potvrde")
	}
	if code, _, _ = t.recCall(n, n.apiRecovery, "POST", `{"action":"confirm","last":"ZZZZ"}`); code == 200 {
		return errors.New("pogrešna poslednja 4 znaka su prihvaćena")
	}
	code, res, body := t.recCall(n, n.apiRecovery, "POST", `{"action":"confirm","last":"`+strings.ToLower(key[len(key)-4:])+`"}`)
	if code != 200 || res["err"] != nil {
		return fmt.Errorf("potvrda ključa: %d %s", code, body)
	}
	// Moba keeps only the public half: nothing on this computer opens the copy
	raw, _ := os.ReadFile(filepath.Join(n.dataDir, recoveryFile))
	secret, _ := parseRecoveryKey(key)
	if bytes.Contains(raw, secret) || strings.Contains(string(raw), key) || bytes.Contains(raw, []byte(base64.StdEncoding.EncodeToString(secret))) {
		return errors.New("ključ za oporavak je upisan na računar")
	}
	n.mu.Lock()
	pend := n.recPending
	n.mu.Unlock()
	if pend != nil {
		return errors.New("ključ je ostao u memoriji posle potvrde")
	}
	e, ok := t.g.recovery.Get(site)
	if !ok {
		return errors.New("kapija nema kopiju posle uključivanja")
	}
	stored, _ := os.ReadFile(t.g.recovery.file(site))
	idKey, _ := os.ReadFile(filepath.Join(n.dataDir, "identity.key"))
	if len(stored) == 0 || bytes.Contains(stored, idKey) || bytes.Contains(stored, []byte(`"site"`)) {
		return errors.New("kopija na kapiji nije šifrovana")
	}
	if e.Size != int64(len(stored)) {
		return errors.New("kapija ne zna veličinu kopije")
	}
	// GET status for the panel
	if code, st, _ := t.recCall(n, n.apiRecovery, "GET", ""); code != 200 || st["on"] != true || st["sent"] == float64(0) || st["err"] != "" {
		return fmt.Errorf("stanje u panelu: %v", st)
	}
	// unchanged → not sent again; a change → sent again
	sent := n.recoveryStatus().Sent
	time.Sleep(1100 * time.Millisecond)
	if err := n.recoverySync(false); err != nil {
		return err
	}
	if n.recoveryStatus().Sent != sent {
		return errors.New("kopija je poslata ponovo iako se ništa nije promenilo")
	}
	n.mu.Lock()
	n.settings.TourDone = !n.settings.TourDone
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		n.settings.TourDone = !n.settings.TourDone
		n.saveSettings()
		n.mu.Unlock()
	}()
	if err := n.recoverySync(false); err != nil {
		return err
	}
	if n.recoveryStatus().Sent == sent {
		return errors.New("posle promene kopija nije poslata ponovo")
	}

	// The gateway refuses what is not the owner's.
	other, err := loadOrCreateIdentity(filepath.Join(t.root, "rec-stranac"))
	if err != nil {
		return err
	}
	fake := []byte(recoveryMagic + strings.Repeat("x", 100))
	put := func(req RecoveryPut) int {
		b, _ := json.Marshal(req)
		r, err := stClient.Post(t.gwURL+"/_moba/api/oporavak", "application/json", bytes.NewReader(b))
		if err != nil {
			return 0
		}
		r.Body.Close()
		return r.StatusCode
	}
	look := e.Lookup
	if c := put(RecoveryPut{Owner: signOwnerReqWhat(other, recoveryWhat(look, fake), time.Now().Unix()), Lookup: look, Blob: base64.StdEncoding.EncodeToString(fake)}); c != 403 {
		return fmt.Errorf("sajt bez naloga je ostavio kopiju (%d)", c)
	}
	if c := put(RecoveryPut{Owner: signOwnerReqWhat(n.id, recoveryWhat(look, stored), time.Now().Unix()), Lookup: look, Blob: base64.StdEncoding.EncodeToString(fake)}); c != 403 {
		return fmt.Errorf("kopija sa potpisom za drugu sadržinu je prihvaćena (%d)", c)
	}
	if c := put(RecoveryPut{Owner: signOwnerReqWhat(n.id, recoveryWhat("nije-adresa", fake), time.Now().Unix()), Lookup: "nije-adresa", Blob: base64.StdEncoding.EncodeToString(fake)}); c != 400 {
		return fmt.Errorf("loša adresa kopije je prihvaćena (%d)", c)
	}
	if b, _ := os.ReadFile(t.g.recovery.file(site)); !bytes.Equal(b, stored) && n.recoveryStatus().Size != int64(len(b)) {
		return errors.New("odbijen zahtev je ipak promenio kopiju")
	}
	// someone else's address finds nothing
	if r, err := stClient.Get(t.gwURL + "/_moba/api/oporavak/" + strings.Repeat("ab", 16)); err != nil || r.StatusCode != 404 {
		return errors.New("kapija daje kopiju za nepostojeću adresu")
	}

	// A new computer: only the key.
	plain, err := fetchRecovery(stClient, t.gwURL, strings.ToLower(strings.ReplaceAll(key, "-", " ")), "")
	if err != nil {
		return fmt.Errorf("preuzimanje ključem: %v", err)
	}
	newDir := filepath.Join(t.root, "rec-novi", "node")
	os.MkdirAll(newDir, 0o700)
	fresh := &Node{client: stClient, dataDir: newDir, noRestart: true, settings: Settings{Gateway: t.gwURL}}
	code, res, body = t.recCall(fresh, fresh.apiRecoveryRestore, "POST", `{"key":"`+key+`"}`)
	if code != 200 || res["site"] != site {
		return fmt.Errorf("vraćanje na novom računaru: %d %s", code, body)
	}
	stage := newDir + restoreDir
	gotID, _ := os.ReadFile(filepath.Join(stage, "identity.key")) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
	gotConf, _ := os.ReadFile(filepath.Join(stage, recoveryFile)) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
	if !bytes.Equal(gotID, idKey) || !bytes.Equal(gotConf, raw) {
		return errors.New("vraćena kopija nema ključ sajta ili podešavanje oporavka")
	}
	if _, err := os.Stat(filepath.Join(stage, ownSiteFile)); err == nil || bytes.Contains(plain, []byte("files/index.html")) {
		return errors.New("kopija za oporavak nosi i fajlove sajta (oni stižu sa kapije)")
	}
	if code, _, _ = t.recCall(fresh, fresh.apiRecoveryRestore, "POST", `{"key":"`+formatRecoveryKey([]byte("neki-drugi-kljuc-20b"))+`"}`); code == 200 {
		return errors.New("tuđi ključ je vratio sajt")
	}

	// The published version comes back from the gateway, signed by the site's key.
	own := n.store.Get(site)
	if own == nil {
		return errors.New("probni sajt nije objavljen")
	}
	ownRaw, _ := n.store.Bundle(site)
	n.store.Remove(site)
	if err := n.fetchOwnSite(); err != nil {
		n.store.Put(ownRaw)
		return fmt.Errorf("vraćanje objavljenog sajta sa kapije: %v", err)
	}
	if st := n.store.Get(site); st == nil || st.Manifest.Version != own.Manifest.Version {
		n.store.Put(ownRaw)
		return errors.New("objavljeni sajt nije vraćen sa kapije")
	}
	for _, who := range []*Identity{other} {
		b, _ := json.Marshal(signOwnerReq(who, "oporavak-sajt"))
		if r, err := stClient.Post(t.gwURL+"/_moba/api/oporavak/sajt", "application/json", bytes.NewReader(b)); err != nil || r.StatusCode != 404 {
			return errors.New("kapija je dala sajt drugom ključu")
		}
	}
	bad := signOwnerReq(n.id, "oporavak-sajt")
	bad.Time++
	b, _ := json.Marshal(bad)
	if r, err := stClient.Post(t.gwURL+"/_moba/api/oporavak/sajt", "application/json", bytes.NewReader(b)); err != nil || r.StatusCode != 403 {
		return errors.New("kapija je dala sajt uz neispravan potpis")
	}

	// The gateway's cloud copy: recovery copies only for approved, working accounts.
	arch, err := archiveDataDirMode(t.g.dataDir, archiveData)
	if err != nil {
		return err
	}
	inArch := tarHasPath(arch, recoveryDirName+"/"+filepath.Base(t.g.recovery.file(site)))
	if keep := keptSites(t.g.dataDir); inArch != keep[site] {
		return fmt.Errorf("kopija za oporavak u kopiji kapije: %v, a nalog je odobren: %v", inArch, keep[site])
	}
	// both ways: approved → in the cloud copy, trial → not
	acc, _ := t.g.accounts.Get(site)
	for _, status := range []string{accActive, accTrial} {
		t.g.accounts.Update(site, func(x *Account) { x.Status = status })
		arch, err := archiveDataDirMode(t.g.dataDir, archiveData)
		if err != nil {
			return err
		}
		keep := keptSites(t.g.dataDir)[site]
		got := tarHasPath(arch, recoveryDirName+"/"+filepath.Base(t.g.recovery.file(site)))
		if got != keep || (status == accTrial && got) {
			t.g.accounts.Update(site, func(x *Account) { x.Status = acc.Status })
			return fmt.Errorf("nalog %s: kopija za oporavak u kopiji kapije u oblaku: %v", status, got)
		}
		if status == accActive && !got {
			t.g.accounts.Update(site, func(x *Account) { x.Status = acc.Status })
			return errors.New("odobren nalog: kopija za oporavak nije u kopiji kapije u oblaku")
		}
	}
	t.g.accounts.Update(site, func(x *Account) { x.Status = acc.Status })
	if all, _ := archiveDataDirMode(t.g.dataDir, archiveAll); !tarHasPath(all, recoveryDirName+"/"+filepath.Base(t.g.recovery.file(site))) {
		return errors.New("lokalna kopija kapije nema kopiju za oporavak")
	}

	// Turned off: deleted on the gateway, the key opens nothing.
	if code, _, body = t.recCall(n, n.apiRecovery, "POST", `{"action":"off"}`); code != 200 {
		return fmt.Errorf("isključivanje: %d %s", code, body)
	}
	if _, ok := t.g.recovery.Get(site); ok {
		return errors.New("kopija je ostala na kapiji posle isključivanja")
	}
	if _, err := os.Stat(t.g.recovery.file(site)); err == nil {
		return errors.New("fajl kopije je ostao na kapiji posle isključivanja")
	}
	if _, ok := n.recoveryConf(); ok {
		return errors.New("Moba i dalje šalje kopiju posle isključivanja")
	}
	if _, err := fetchRecovery(stClient, t.gwURL, key, ""); err == nil || !strings.Contains(err.Error(), "nema kopije") {
		return fmt.Errorf("posle isključivanja ključ i dalje nešto otvara (%v)", err)
	}
	return nil
}

func tarHasPath(tgz []byte, name string) bool {
	zr, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		return false
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err != nil {
			return false
		}
		if h.Name == name {
			return true
		}
	}
}

// serverMove: a new server from the cloud copies. The daily copy (data) goes in
// first, then from the weekly one only the sites' files of approved accounts,
// without sites taken down after the weekly copy was made.
func (t *selfTest) serverMove() error {
	site := t.site()
	acc, _ := t.g.accounts.Get(site)
	defer t.g.accounts.Update(site, func(x *Account) { x.Status = acc.Status })
	t.g.accounts.Update(site, func(x *Account) { x.Status = accActive })
	if !keptSites(t.g.dataDir)[site] {
		return errors.New("odobren nalog nije među sajtovima koji se čuvaju")
	}
	weekly, err := archiveDataDirMode(t.g.dataDir, archiveSites)
	if err != nil {
		return err
	}
	daily, err := archiveDataDirMode(t.g.dataDir, archiveData)
	if err != nil {
		return err
	}
	if tarHasPath(daily, "cache/"+site+"/manifest.json") || !tarHasPath(weekly, "cache/"+site+"/manifest.json") {
		return errors.New("dnevna kopija ne sme, a nedeljna mora da ima fajlove sajta")
	}
	want := t.g.store.Get(site)
	if want == nil {
		return errors.New("probni sajt nije na kapiji")
	}
	// the whole path, encrypted, as on the server
	root := filepath.Join(t.root, "prelazak")
	os.MkdirAll(root, 0o700)
	pw := "lozinka-kopija-prelazak"
	for name, plain := range map[string][]byte{"d.mobakapija": daily, "w.mobakapija": weekly} {
		blob, err := encryptBackup(pw, plain)
		if err != nil {
			return err
		}
		os.WriteFile(filepath.Join(root, name), blob, 0o600)
	}
	nd := filepath.Join(root, "novi")
	if _, err := restoreGatewayBackup(filepath.Join(root, "d.mobakapija"), nd, pw); err != nil {
		return fmt.Errorf("dnevna kopija: %v", err)
	}
	if _, err := os.Stat(filepath.Join(nd, "cache")); err == nil {
		return errors.New("posle dnevne kopije već postoje fajlovi sajtova")
	}
	n, skipped, err := restoreGatewaySites(filepath.Join(root, "w.mobakapija"), nd, pw)
	if err != nil || n < 1 {
		return fmt.Errorf("sajtovi iz nedeljne kopije: %d, %v", n, err)
	}
	for _, s := range skipped {
		if s == site {
			return errors.New("odobren sajt je preskočen")
		}
	}
	st, err := openStore(filepath.Join(nd, "cache"), 50<<20)
	if err != nil {
		return err
	}
	if got := st.Get(site); got == nil || got.Manifest.Version != want.Manifest.Version {
		return errors.New("vraćeni sajt nije ispravan (potpis ili verzija)")
	}
	if _, _, err := restoreGatewaySites(filepath.Join(root, "w.mobakapija"), nd, "pogresna-lozinka"); err == nil {
		return errors.New("pogrešna lozinka je otvorila kopiju")
	}
	// taken down after the weekly copy: not brought back
	nd2 := filepath.Join(root, "novi2")
	if _, err := extractGatewayArchive(daily, nd2); err != nil {
		return err
	}
	os.WriteFile(filepath.Join(nd2, "removed.json"), []byte(fmt.Sprintf(`{%q: %d}`, site, want.Manifest.Version+1)), 0o600)
	if n, skipped, err := extractGatewaySites(weekly, nd2); err != nil || n != 0 || len(skipped) == 0 {
		return fmt.Errorf("sajt uklonjen posle nedeljne kopije je vraćen (%d, %v)", n, err)
	}
	// no longer approved in the newer data: not brought back
	nd3 := filepath.Join(root, "novi3")
	t.g.accounts.Update(site, func(x *Account) { x.Status = accTrial })
	daily2, _ := archiveDataDirMode(t.g.dataDir, archiveData)
	extractGatewayArchive(daily2, nd3)
	if n, _, err := extractGatewaySites(weekly, nd3); err != nil || n != 0 {
		return fmt.Errorf("sajt naloga koji više nije odobren je vraćen (%d, %v)", n, err)
	}
	// a path that leaves the data folder is refused
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "cache/../../izvan.txt", Mode: 0o600, Size: 1, Typeflag: tar.TypeReg})
	tw.Write([]byte("x"))
	tw.Close()
	gz.Close()
	if _, _, err := extractGatewaySites(buf.Bytes(), nd3); err == nil {
		return errors.New("putanja van foldera podataka je prihvaćena")
	}
	return nil
}
