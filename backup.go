package main

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Backup = one password-protected file with everything that makes "your site
// yours": the identity key (ownership of the site and its name), the inbox
// key, settings, data collections, messages and the last published version.
// Neighbours' copies are not included (they come back by themselves).
//
// File: "MOBA-BACKUP-1\n" | salt(16) | nonce(12) | AES-256-GCM(zip)
// Key:  PBKDF2-SHA256(password, salt, 600 000 rounds)

const (
	backupMagic  = "MOBA-BACKUP-1\n"
	backupRounds = 600_000
	ownSiteFile  = "own-site.tar.gz"
	restoreDir   = ".restore" // suffix of the staging folder
)

type BackupMeta struct {
	App     string `json:"app"`
	Version string `json:"version"`
	Site    string `json:"site"`
	Name    string `json:"name,omitempty"`
	Created int64  `json:"created"`
}

// backupStamp is the date and time in a backup's file name, so several
// backups made on the same day all stay (e.g. 2026-11-17_11-58-12).
const backupStamp = "2006-01-02_15-04-05"

func backupFileName(base, ext string, t time.Time) string {
	return base + "-" + t.Format(backupStamp) + ext
}

func backupKey(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, backupRounds, 32)
}

func encryptBackup(password string, plain []byte) ([]byte, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := backupKey(password, salt)
	if err != nil {
		return nil, err
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	out := append([]byte(backupMagic), salt...)
	out = append(out, nonce...)
	return gcm.Seal(out, nonce, plain, []byte(backupMagic)), nil
}

func decryptBackup(password string, blob []byte) ([]byte, error) {
	if !bytes.HasPrefix(blob, []byte(backupMagic)) {
		return nil, errors.New("ovo nije Moba rezervna kopija")
	}
	rest := blob[len(backupMagic):]
	if len(rest) < 16+12+16 {
		return nil, errors.New("fajl je oštećen")
	}
	key, err := backupKey(password, rest[:16])
	if err != nil {
		return nil, err
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, rest[16:28], rest[28:], []byte(backupMagic))
	if err != nil {
		return nil, errors.New("pogrešna lozinka ili oštećen fajl")
	}
	return plain, nil
}

// backupFiles: paths inside the data folder that go into a backup.
func (n *Node) backupFiles() []string {
	files := []string{"identity.key", "inbox.key", "settings.json", "messages.json", recoveryFile, "data/collections.json"}
	for _, c := range n.data.Collections() {
		files = append(files, "data/"+c.Name+".json")
	}
	return files
}

func (n *Node) MakeBackup(password string) ([]byte, BackupMeta, error) {
	plain, meta, _, err := n.backupZip(true)
	if err != nil {
		return nil, meta, err
	}
	out, err := encryptBackup(password, plain)
	return out, meta, err
}

// backupZip: the contents of a backup (withSite: also the last published
// version; the recovery copy on the gateway goes without it, the gateway has
// the site anyway). sum changes only when something in the copy changes.
func (n *Node) backupZip(withSite bool) (plain []byte, meta BackupMeta, sum string, err error) {
	n.mu.Lock()
	meta = BackupMeta{App: "moba", Version: version, Site: n.id.SiteID(), Name: n.settings.Name, Created: time.Now().Unix()}
	n.saveSettings() // make sure the file on disk is current
	n.mu.Unlock()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := sha256.New()
	add := func(name string, b []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		if name != "meta.json" {
			fmt.Fprintf(h, "%s\n%d\n", name, len(b))
			h.Write(b)
		}
		_, err = w.Write(b)
		return err
	}
	mb, _ := json.MarshalIndent(meta, "", "  ")
	add("meta.json", mb)
	for _, f := range n.backupFiles() {
		b, err := os.ReadFile(filepath.Join(n.dataDir, filepath.FromSlash(f)))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, meta, "", err
		}
		if err := add(f, b); err != nil {
			return nil, meta, "", err
		}
	}
	if withSite {
		if raw, err := n.store.Bundle(n.id.SiteID()); err == nil {
			add(ownSiteFile, raw)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, meta, "", err
	}
	return buf.Bytes(), meta, hex.EncodeToString(h.Sum(nil)), nil
}

var restoreNameRe = func(name string) bool {
	switch name {
	case "meta.json", "identity.key", "inbox.key", "settings.json", "messages.json", recoveryFile, ownSiteFile, "data/collections.json":
		return true
	}
	if rest, ok := strings.CutPrefix(name, "data/"); ok {
		c, ok := strings.CutSuffix(rest, ".json")
		return ok && collNameRe.MatchString(c)
	}
	return false
}

// StageRestore checks a backup and unpacks it next to the data folder; it is
// swapped in on the next start (nothing is overwritten while Moba runs).
func StageRestore(dataDir, password string, blob []byte) (BackupMeta, error) {
	plain, err := decryptBackup(password, blob)
	if err != nil {
		return BackupMeta{}, err
	}
	return stageRestorePlain(dataDir, plain)
}

// stageRestorePlain: the same for an already opened copy (also a recovery copy).
func stageRestorePlain(dataDir string, plain []byte) (BackupMeta, error) {
	var meta BackupMeta
	zr, err := zip.NewReader(bytes.NewReader(plain), int64(len(plain)))
	if err != nil {
		return meta, errors.New("sadržaj kopije je oštećen")
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		if !restoreNameRe(f.Name) || f.UncompressedSize64 > 256<<20 {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return meta, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 256<<20))
		rc.Close()
		if err != nil {
			return meta, err
		}
		files[f.Name] = b
	}
	if json.Unmarshal(files["meta.json"], &meta) != nil || meta.App != "moba" {
		return meta, errors.New("kopija nema ispravne podatke")
	}
	// the identity key must be valid and match the site in the backup
	tmpID := filepath.Join(os.TempDir(), fmt.Sprintf("moba-check-%d", time.Now().UnixNano()))
	os.MkdirAll(tmpID, 0o700)
	os.WriteFile(filepath.Join(tmpID, "identity.key"), files["identity.key"], 0o600)
	id, err := loadOrCreateIdentity(tmpID)
	os.RemoveAll(tmpID)
	if len(files["identity.key"]) == 0 || err != nil || id.SiteID() != meta.Site {
		return meta, errors.New("ključ u kopiji nije ispravan")
	}
	stage := dataDir + restoreDir
	os.RemoveAll(stage)
	for name, b := range files {
		if name == "meta.json" {
			continue
		}
		p := filepath.Join(stage, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return meta, err
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			return meta, err
		}
	}
	return meta, nil
}

// applyPendingRestore runs before anything is opened: the current data folder
// is kept as "<data>-pre-restore-<time>" and the restored one takes its place.
func applyPendingRestore(dataDir string) (bool, error) {
	stage := dataDir + restoreDir
	if !restorePending(dataDir) {
		return false, nil
	}
	old := ""
	if _, err := os.Stat(dataDir); err == nil {
		old = dataDir + "-pre-restore-" + time.Now().Format("2006-01-02-150405")
		if err := renameRetry(dataDir, old); err != nil {
			return false, fmt.Errorf("vraćanje kopije: %v", err)
		}
	}
	if err := renameRetry(stage, dataDir); err != nil {
		if old != "" {
			renameRetry(old, dataDir) // the old data back in place; the restore waits for the next start
		}
		return false, fmt.Errorf("vraćanje kopije: %v", err)
	}
	return true, nil
}

// restorePending: a checked backup waits next to the data folder for a restart.
func restorePending(dataDir string) bool {
	_, err := os.Stat(filepath.Join(dataDir+restoreDir, "identity.key"))
	return err == nil
}

// renameDir is replaceable in the self-test (a folder held by another program).
var renameDir = os.Rename

// renameRetry: on Windows an antivirus or the indexer often holds a freshly
// written file for a moment, and the folder cannot be moved until it lets go.
func renameRetry(from, to string) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = renameDir(from, to); err == nil {
			return nil
		}
		time.Sleep(restoreRetryWait)
	}
	return err
}

var restoreRetryWait = 300 * time.Millisecond

// restartSelf starts a fresh Moba and ends this one (after a restore); it
// returns only when the new Moba could not be started.
func restartSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...) // #nosec G204 G702 -- pokreće se sama Moba ili pregledač/izbor foldera sa fiksnim argumentima; pokreće se sama Moba (os.Executable) radi ponovnog pokretanja
	cmd.Env = append(os.Environ(), "MOBA_RESTART=1")
	if !guiMode {
		// with the console freed (tray mode) these handles are dead and
		// Windows refuses to start the new Moba with them
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}
	hideChildWindow(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { trayCleanup() }() // the tray must not keep this Moba alive
	time.Sleep(300 * time.Millisecond)
	os.Exit(0)
	return errors.New("exit")
}

// restartAfterRestore: the panel waits for a new Moba (another boot id); when
// the restart fails it says so instead of reloading the same, empty Moba.
func (n *Node) restartAfterRestore() {
	if n.noRestart {
		return
	}
	go func() {
		time.Sleep(800 * time.Millisecond)
		err := restartSelf() // returns only when the restart failed
		n.logf("Moba nije mogla sama da se ponovo pokrene (%v): zatvori je i pokreni ponovo, sajt se vraća pri pokretanju", err)
		n.mu.Lock()
		n.restartErr = fmt.Sprint(err)
		n.mu.Unlock()
	}()
}

// waitForPort is used by a restarted Moba: the old one needs a moment to exit.
func waitForPort(addr string) {
	if os.Getenv("MOBA_RESTART") == "" {
		return
	}
	for i := 0; i < 75; i++ {
		if l, err := net.Listen("tcp", addr); err == nil {
			l.Close()
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// ---------- panel API ----------

func (n *Node) apiBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if len([]rune(req.Password)) < 8 {
		http.Error(w, "lozinka mora imati bar 8 znakova", http.StatusBadRequest)
		return
	}
	b, meta, err := n.MakeBackup(req.Password)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	label := meta.Name
	if label == "" {
		label = meta.Site
	}
	n.mu.Lock()
	n.settings.LastBackup = time.Now().Unix()
	n.saveSettings()
	n.mu.Unlock()
	n.logf("napravljena rezervna kopija")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+backupFileName("moba-"+label, ".moba", time.Now())+`"`)
	w.Write(b)
}

func (n *Node) apiRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Content  string `json:"content"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 400<<20)).Decode(&req); err != nil {
		http.Error(w, "fajl je prevelik ili neispravan", http.StatusBadRequest)
		return
	}
	blob, err := base64.StdEncoding.DecodeString(req.Content)
	if err != nil {
		http.Error(w, "fajl nije stigao", http.StatusBadRequest)
		return
	}
	meta, err := StageRestore(n.dataDir, req.Password, blob)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n.logf("rezervna kopija je spremna (%s), Moba se ponovo pokreće", meta.Site)
	writeJSON(w, map[string]any{"ok": true, "site": meta.Site, "name": meta.Name, "created": meta.Created, "boot": bootID})
	n.restartAfterRestore()
}

// apiRestart: "Pokreni ponovo" when a restored backup waits for a restart.
func (n *Node) apiRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	if !restorePending(n.dataDir) {
		http.Error(w, tr("nema vraćanja koje čeka", "no restore is waiting"), http.StatusBadRequest)
		return
	}
	n.mu.Lock()
	n.restartErr = ""
	n.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "boot": bootID})
	n.restartAfterRestore()
}

// bootID tells the panel whether the Moba answering is a new one (after a restart).
var bootID = randHex(8)
