package main

// Automatic update (0.26.0). The publisher signs the list of programs of a
// release (preuzimanje/izdanje.json) on his own computer with the release key
// (Ed25519, kept in a file locked with his password: kljuc-izdanja,
// potpisi-izdanje). The server only serves the signed list and the programs;
// it cannot sign, so a server that is broken into cannot send a program.
//
// Moba checks the list every hour; a newer version, signed by a key built into
// Moba, is downloaded, checked (size, SHA-256, it starts and says its version)
// and put in place of the program at night, or when the computer is turned on
// (if it was off at night). The previous program stays next to it (.stara);
// if the new one does not start or does not connect to the gateway, the
// previous one comes back and that version is skipped for a day.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// releaseKeys: the public release keys (base64, raw Ed25519) Moba trusts. Empty:
// no automatic updates (the panel says where to download a new version).
var releaseKeys = []string{
	"UPcLSw8Gm53xvep3mjQ633ddqIl7I4FYMWhxz2HoqQo=", // MJ, 1. 12. 2026 (0.26.1)
}

const (
	releaseCtx     = "moba-izdanje-v1\n"
	releaseList    = "izdanje.json"
	releaseSig     = "izdanje.json.sig"
	releaseKeyIter = 600000
	maxReleaseFile = 200 << 20
)

type releaseFile struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type releaseInfo struct {
	Product string                 `json:"product"`
	Version string                 `json:"version"`
	Files   map[string]releaseFile `json:"files"` // "windows-amd64" → Moba.exe …
}

func releasePlatform() string { return runtime.GOOS + "-" + runtime.GOARCH }

// verifyRelease: the list, if one of the keys signed exactly these bytes.
func verifyRelease(raw []byte, sigB64 string, keys []string) (*releaseInfo, error) {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, errors.New(tr("potpis izdanja nije ispravan", "the release signature is not valid"))
	}
	ok := false
	for _, k := range keys {
		pub, err := base64.StdEncoding.DecodeString(k)
		if err == nil && len(pub) == ed25519.PublicKeySize && ed25519.Verify(ed25519.PublicKey(pub), append([]byte(releaseCtx), raw...), sig) {
			ok = true
			break
		}
	}
	if !ok {
		return nil, errors.New(tr("izdanje nije potpisao ključ kome Moba veruje", "the release was not signed by a key Moba trusts"))
	}
	var info releaseInfo
	if json.Unmarshal(raw, &info) != nil || info.Product != "moba" || info.Version == "" {
		return nil, errors.New(tr("spisak izdanja nije ispravan", "the release list is not valid"))
	}
	for _, f := range info.Files {
		if f.Name == "" || strings.ContainsAny(f.Name, `/\`) || f.Size <= 0 || f.Size > maxReleaseFile || len(f.SHA256) != 64 {
			return nil, errors.New(tr("spisak izdanja nije ispravan", "the release list is not valid"))
		}
	}
	return &info, nil
}

// ---------------------------------------------------------------- the release key

type releaseKeyFile struct {
	V     int    `json:"v"`
	Pub   string `json:"pub"`
	Salt  string `json:"salt"`
	Iter  int    `json:"iter"`
	Nonce string `json:"nonce"`
	CT    string `json:"ct"`
}

func keyAEAD(pass string, salt []byte, iter int) (cipher.AEAD, error) {
	k, err := pbkdf2.Key(sha256.New, pass, salt, iter, 32)
	if err != nil {
		return nil, err
	}
	b, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// newReleaseKey: a new key pair; the private half locked with the password.
func newReleaseKey(pass string) ([]byte, string, error) {
	if len([]rune(pass)) < 12 {
		return nil, "", errors.New(tr("lozinka mora imati bar 12 znakova", "the password must have at least 12 characters"))
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	salt, nonce := make([]byte, 16), make([]byte, 12)
	rand.Read(salt)
	rand.Read(nonce)
	a, err := keyAEAD(pass, salt, releaseKeyIter)
	if err != nil {
		return nil, "", err
	}
	pb := base64.StdEncoding.EncodeToString(pub)
	f := releaseKeyFile{V: 1, Pub: pb, Salt: base64.StdEncoding.EncodeToString(salt), Iter: releaseKeyIter,
		Nonce: base64.StdEncoding.EncodeToString(nonce), CT: base64.StdEncoding.EncodeToString(a.Seal(nil, nonce, priv.Seed(), []byte(pb)))}
	b, _ := json.MarshalIndent(f, "", "  ")
	return b, pb, nil
}

func releaseKeyPub(file []byte) (string, error) {
	var f releaseKeyFile
	if json.Unmarshal(file, &f) != nil || f.V != 1 || f.Pub == "" {
		return "", errors.New(tr("ovo nije fajl sa ključem izdanja", "this is not a release key file"))
	}
	return f.Pub, nil
}

func openReleaseKey(file []byte, pass string) (ed25519.PrivateKey, error) {
	var f releaseKeyFile
	if json.Unmarshal(file, &f) != nil || f.V != 1 || f.Iter < 100000 {
		return nil, errors.New(tr("ovo nije fajl sa ključem izdanja", "this is not a release key file"))
	}
	salt, _ := base64.StdEncoding.DecodeString(f.Salt)
	nonce, _ := base64.StdEncoding.DecodeString(f.Nonce)
	ct, _ := base64.StdEncoding.DecodeString(f.CT)
	a, err := keyAEAD(pass, salt, f.Iter)
	if err != nil || len(nonce) != a.NonceSize() {
		return nil, errors.New(tr("ovo nije fajl sa ključem izdanja", "this is not a release key file"))
	}
	seed, err := a.Open(nil, nonce, ct, []byte(f.Pub))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New(tr("pogrešna lozinka", "wrong password"))
	}
	priv := ed25519.NewKeyFromSeed(seed)
	if base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey)) != f.Pub {
		return nil, errors.New(tr("ključ u fajlu nije ispravan", "the key in the file is not valid"))
	}
	return priv, nil
}

// signReleaseZip adds the signature of preuzimanje/izdanje.json to the server
// package, after checking that every program in the list is in the package
// with the same size and SHA-256.
func signReleaseZip(zipPath string, priv ed25519.PrivateKey) (*releaseInfo, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var list *zip.File
	byName := map[string]*zip.File{}
	for _, f := range zr.File {
		byName[f.Name] = f
		if path.Base(f.Name) == releaseList && path.Base(path.Dir(f.Name)) == "preuzimanje" {
			list = f
		}
	}
	if list == nil {
		return nil, errors.New(tr("u paketu nema preuzimanje/izdanje.json (stariji paket?)", "the package has no preuzimanje/izdanje.json (an older package?)"))
	}
	dir := path.Dir(list.Name) + "/"
	raw, err := readZipFile(list, 1<<20)
	if err != nil {
		return nil, err
	}
	var info releaseInfo
	if json.Unmarshal(raw, &info) != nil || info.Product != "moba" || info.Version == "" || len(info.Files) == 0 {
		return nil, errors.New(tr("spisak izdanja nije ispravan", "the release list is not valid"))
	}
	for _, rf := range info.Files {
		f := byName[dir+rf.Name]
		if f == nil {
			return nil, fmt.Errorf(tr("u paketu nema %s", "the package has no %s"), rf.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		n, err := io.Copy(h, io.LimitReader(rc, maxReleaseFile+1))
		rc.Close()
		if err != nil || n != rf.Size || hex.EncodeToString(h.Sum(nil)) != rf.SHA256 {
			return nil, fmt.Errorf(tr("%s u paketu nije isti kao u spisku izdanja; ne potpisuj i javi", "%s in the package differs from the release list; do not sign, and report it"), rf.Name)
		}
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, append([]byte(releaseCtx), raw...)))
	if _, err := verifyRelease(raw, sig, []string{base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))}); err != nil {
		return nil, err
	}
	tmp := zipPath + ".potpis"
	out, err := os.Create(tmp) // #nosec G304 -- fajl pored paketa koji je vlasnik naveo
	if err != nil {
		return nil, err
	}
	zw := zip.NewWriter(out)
	for _, f := range zr.File {
		if f.Name == dir+releaseSig {
			continue // signed again
		}
		if err := zw.Copy(f); err != nil {
			out.Close()
			os.Remove(tmp)
			return nil, err
		}
	}
	w, err := zw.Create(dir + releaseSig)
	if err == nil {
		_, err = w.Write([]byte(sig + "\n"))
	}
	if err == nil {
		err = zw.Close()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return nil, err
	}
	zr.Close()
	if err := os.Rename(tmp, zipPath); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	return &info, nil
}

func readZipFile(f *zip.File, max int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, max+1))
	if err == nil && int64(len(b)) > max {
		err = errors.New("fajl je prevelik")
	}
	return b, err
}

// ---------------------------------------------------------------- putting the new program in place

// exePath: this program, as it was started (after a rename /proc/self/exe
// would point at the old file).
var exePath = func() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}()

// swapBinary: the new program goes in place of exe; the previous one stays as exe.stara.
func swapBinary(exe string, newBytes []byte) error {
	novo, old := exe+".novo", exe+".stara"
	if err := os.WriteFile(novo, newBytes, 0o755); err != nil { // #nosec G306 -- program mora da bude izvršan
		return err
	}
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(novo)
		return err
	}
	if err := os.Rename(novo, exe); err != nil {
		os.Rename(old, exe)
		os.Remove(novo)
		return err
	}
	return nil
}

// rollbackBinary: the previous program back in place.
func rollbackBinary(exe string) error {
	old := exe + ".stara"
	if _, err := os.Stat(old); err != nil {
		return errors.New(tr("prethodni program nije sačuvan", "the previous program was not kept"))
	}
	bad := exe + ".nije"
	os.Remove(bad)
	if err := os.Rename(exe, bad); err != nil {
		return err
	}
	if err := os.Rename(old, exe); err != nil {
		os.Rename(bad, exe)
		return err
	}
	return nil
}

// probeVersion: the program starts on this computer and says its version.
func probeVersion(p string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, p, "verzija") // #nosec G204 -- proverava se preuzeti program Mobe (potpis i SHA-256 su provereni)
	hideChildWindow(c)
	out, err := c.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// ---------------------------------------------------------------- the marker across the restart

type updMarker struct {
	From  string `json:"from"`
	To    string `json:"to"`
	At    int64  `json:"at"`
	Tries int    `json:"tries"`
	Skip  string `json:"skip,omitempty"` // a version that came back: not again until SkipUntil
	Until int64  `json:"until,omitempty"`
}

var updMarkerPath = func() string { return filepath.Join(defaultDataDir("node"), "nadogradnja.json") }

func readMarker() updMarker {
	var m updMarker
	if b, err := os.ReadFile(updMarkerPath()); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func writeMarker(m updMarker) error { return writeJSONFile(updMarkerPath(), m) }

// markerStep at start: "" nothing to do, "wait" the new version waits for the
// gateway, "back" it failed to start too often: the previous one comes back.
func markerStep(v string) string {
	m := readMarker()
	if m.To == "" || m.To != v {
		return ""
	}
	m.Tries++
	writeMarker(m)
	if m.Tries > 3 {
		return "back"
	}
	return "wait"
}

// rollBack: the previous program back, this version skipped for a day, and the
// previous program started in place of this one.
func rollBack(why string) {
	m := readMarker()
	if err := rollbackBinary(exePath); err != nil {
		writeMarker(updMarker{Skip: m.To, Until: time.Now().Add(24 * time.Hour).Unix()})
		return
	}
	writeMarker(updMarker{Skip: m.To, Until: time.Now().Add(24 * time.Hour).Unix()})
	startProgram(exePath, "nadogradnja vraćena: "+why)
}

// startProgram starts exe quietly (as when started with the computer) and ends this one.
var startProgram = func(exe, why string) {
	cmd := exec.Command(exe, "--tray") // #nosec G204 -- pokreće se sama Moba
	cmd.Env = append(os.Environ(), "MOBA_RESTART=1")
	hideChildWindow(cmd)
	if err := cmd.Start(); err != nil {
		return
	}
	go func() { trayCleanup() }()
	time.Sleep(300 * time.Millisecond)
	os.Exit(0)
}

// ---------------------------------------------------------------- the updater

type updState struct {
	State   string `json:"state"` // "", najnovija, dostupna, preuzimam, spremna, greska, bez-kljuca, vracena, sistem
	Latest  string `json:"latest,omitempty"`
	Err     string `json:"err,omitempty"`
	Checked int64  `json:"checked,omitempty"`
	Auto    bool   `json:"auto"`
	Done    string `json:"done,omitempty"` // just updated from this version
}

type updater struct {
	n       *Node
	base    func() string
	client  *http.Client
	started time.Time
	mu      sync.Mutex
	st      updState
	info    *releaseInfo
	running atomic.Bool
	now     chan struct{}
}

var upd *updater // the running Moba's updater (nil in the self-test and for other sites)

// publishing: a publish in progress (the update waits for it).
var publishing atomic.Int32

func newUpdater(n *Node) *updater {
	return &updater{n: n, base: n.gw, client: &http.Client{Timeout: 10 * time.Minute}, started: time.Now(), now: make(chan struct{}, 1)}
}

func (u *updater) auto() bool {
	u.n.mu.Lock()
	defer u.n.mu.Unlock()
	return !u.n.settings.NoAutoUpdate
}

func (u *updater) state() updState {
	u.mu.Lock()
	s := u.st
	u.mu.Unlock()
	s.Auto = u.auto()
	return s
}

func (u *updater) set(f func(*updState)) {
	u.mu.Lock()
	f(&u.st)
	u.mu.Unlock()
}

// window: at night, or soon after the computer (Moba) was started.
func updateWindow(now, started time.Time) bool {
	h := now.Hour()
	return (h >= 2 && h < 5) || now.Sub(started) < 20*time.Minute
}

func (u *updater) get(name string, max int64) ([]byte, error) {
	resp, err := u.client.Get(strings.TrimRight(u.base(), "/") + "/preuzmi/" + name) // #nosec G107 G704 -- adresa je kapija koju je vlasnik podesio, ime je iz potpisanog spiska
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, os.ErrNotExist
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err == nil && int64(len(b)) > max {
		err = errors.New(tr("fajl je veći nego što piše u spisku", "the file is larger than the list says"))
	}
	return b, err
}

// check: is there a newer signed version for this computer.
func (u *updater) check() (*releaseInfo, error) {
	u.set(func(s *updState) { s.Checked = time.Now().Unix() })
	if len(releaseKeys) == 0 {
		u.set(func(s *updState) { s.State = "bez-kljuca" })
		return nil, nil
	}
	raw, err := u.get(releaseList, 64<<10)
	if errors.Is(err, os.ErrNotExist) {
		u.set(func(s *updState) { s.State, s.Err = "najnovija", "" })
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sig, err := u.get(releaseSig, 4<<10)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil // the publisher has not signed this release yet
	}
	if err != nil {
		return nil, err
	}
	info, err := verifyRelease(raw, string(sig), releaseKeys)
	if err != nil {
		return nil, err
	}
	if !newerVersion(info.Version, version) {
		u.set(func(s *updState) { s.State, s.Latest, s.Err = "najnovija", version, "" })
		return nil, nil
	}
	if m := readMarker(); m.Skip == info.Version && time.Now().Unix() < m.Until {
		u.set(func(s *updState) { s.State, s.Latest = "vracena", info.Version })
		return nil, nil
	}
	if _, ok := info.Files[releasePlatform()]; !ok {
		u.set(func(s *updState) { s.State, s.Latest = "sistem", info.Version })
		return nil, nil
	}
	u.set(func(s *updState) { s.State, s.Latest, s.Err = "dostupna", info.Version, "" })
	u.mu.Lock()
	u.info = info
	u.mu.Unlock()
	return info, nil
}

// fetch: the program for this computer, checked; nothing on disk is changed.
func (u *updater) fetch(info *releaseInfo) ([]byte, error) {
	f := info.Files[releasePlatform()]
	b, err := u.get(f.Name, f.Size)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if int64(len(b)) != f.Size || hex.EncodeToString(sum[:]) != f.SHA256 {
		return nil, errors.New(tr("preuzeti program nije isti kao u potpisanom spisku", "the downloaded program differs from the signed list"))
	}
	return b, nil
}

// apply: download, check, swap and start the new program (this one ends).
func (u *updater) apply(info *releaseInfo) error {
	if !u.running.CompareAndSwap(false, true) {
		return nil
	}
	defer u.running.Store(false)
	for publishing.Load() > 0 {
		time.Sleep(5 * time.Second)
	}
	u.set(func(s *updState) { s.State = "preuzimam" })
	b, err := u.fetch(info)
	if err != nil {
		return err
	}
	exe := exePath
	if exe == "" {
		return errors.New(tr("ne znam gde je program", "the program's location is not known"))
	}
	if translocated(exe) { // 0.29.0: macOS runs it from a read-only copy of Downloads
		return errors.New(tr("premesti Moba.app u folder Aplikacije (Applications) i otvori je odande; iz Preuzimanja macOS ne dozvoljava nadogradnju", "move Moba.app to the Applications folder and open it from there; from Downloads macOS does not allow updating"))
	}
	// the new program must start on this computer and say its version
	probe := exe + ".proba"
	if err := os.WriteFile(probe, b, 0o755); err != nil { // #nosec G306 -- program mora da bude izvršan
		return fmt.Errorf(tr("ne mogu da pišem pored programa (%v); nadogradi ručno", "cannot write next to the program (%v); update by hand"), err)
	}
	v, err := probeVersion(probe)
	os.Remove(probe)
	if err != nil || v != info.Version {
		return fmt.Errorf(tr("novi program se ne pokreće na ovom računaru (%v %q)", "the new program does not start on this computer (%v %q)"), err, v)
	}
	if err := swapBinary(exe, b); err != nil {
		return err
	}
	if err := writeMarker(updMarker{From: version, To: info.Version, At: time.Now().Unix()}); err != nil {
		rollbackBinary(exe)
		return err
	}
	u.set(func(s *updState) { s.State = "spremna" })
	u.n.logf("Moba %s je preuzeta i proverena; pokreće se umesto %s", info.Version, version)
	startProgram(exe, "nadogradnja")
	// still here: the new program did not start
	rollbackBinary(exe)
	writeMarker(updMarker{})
	return errors.New(tr("nova verzija nije mogla da se pokrene; ostaje ova", "the new version could not start; this one stays"))
}

func (u *updater) round(force bool) {
	info, err := u.check()
	if err != nil {
		u.set(func(s *updState) { s.State, s.Err = "greska", err.Error() })
		return
	}
	if info == nil || !(force || (u.auto() && updateWindow(time.Now(), u.started))) {
		return
	}
	if err := u.apply(info); err != nil {
		u.set(func(s *updState) { s.State, s.Err = "greska", err.Error() })
		u.n.logf("nadogradnja na %s nije uspela: %v", info.Version, err)
	}
}

func (u *updater) loop() {
	defer guard("nadogradnja")
	select {
	case <-time.After(3 * time.Minute):
	case <-u.now:
	}
	last := time.Time{}
	for {
		force := false
		select {
		case <-u.now:
			force = true
		default:
		}
		if force || time.Since(last) > time.Hour || (updateWindow(time.Now(), u.started) && u.state().State == "dostupna") {
			last = time.Now()
			u.round(force)
		}
		select {
		case <-time.After(10 * time.Minute):
		case <-u.now:
			u.now <- struct{}{}
		}
	}
}

// startUpdater: the running Moba (not the self-test). After an update it
// waits for the gateway; if the new version does not connect in 10 minutes,
// the previous one comes back.
func startUpdater(n *Node) {
	upd = newUpdater(n)
	m := readMarker()
	switch markerStep(version) {
	case "back":
		rollBack(tr("nova verzija se više puta nije pokrenula", "the new version failed to start several times"))
	case "wait":
		upd.set(func(s *updState) { s.Done = m.From })
		go func() {
			defer guard("posle nadogradnje")
			for i := 0; i < 120; i++ {
				if n.isConnected() {
					writeMarker(updMarker{})
					n.logf("Moba je nadograđena: %s → %s", m.From, version)
					os.Remove(exePath + ".nije")
					return
				}
				time.Sleep(5 * time.Second)
			}
			n.logf("nova verzija %s se ne povezuje sa kapijom; vraća se %s", version, m.From)
			rollBack(tr("nova verzija se nije povezala sa kapijom", "the new version did not connect to the gateway"))
		}()
	}
	go upd.loop()
}

// POST /api/nadogradnja: {"now":true} looks for a new version and puts it in place at once.
func (n *Node) apiUpdate(w http.ResponseWriter, r *http.Request) {
	if upd == nil {
		writeJSON(w, updState{State: "bez-kljuca"})
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			Now bool `json:"now"`
		}
		json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req)
		if req.Now {
			select {
			case upd.now <- struct{}{}:
			default:
			}
		}
	}
	writeJSON(w, upd.state())
}

// ---------------------------------------------------------------- news for Moba

// apiNews: the news list of mobaweb.net (novosti.json), kept for an hour.
var newsCache struct {
	sync.Mutex
	at  time.Time
	raw []byte
}

func (n *Node) apiNews(w http.ResponseWriter, r *http.Request) {
	newsCache.Lock()
	defer newsCache.Unlock()
	if newsCache.raw == nil || time.Since(newsCache.at) > time.Hour {
		c := &http.Client{Timeout: 10 * time.Second}
		resp, err := c.Get(strings.TrimRight(n.gw(), "/") + "/novosti.json") // #nosec G107 G704 -- adresa je kapija koju je vlasnik podesio
		if err == nil {
			b, rerr := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
			resp.Body.Close()
			if rerr == nil && resp.StatusCode == http.StatusOK && json.Valid(b) {
				newsCache.raw, newsCache.at = b, time.Now()
			}
		}
	}
	if newsCache.raw == nil {
		http.Error(w, tr("novosti nisu dostupne", "the news is not available"), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(bytes.TrimSpace(newsCache.raw))
}
