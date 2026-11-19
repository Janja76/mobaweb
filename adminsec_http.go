package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (g *Gateway) adminSecurity(w http.ResponseWriter, r *http.Request) {
	free, total := diskSpace(g.dataDir)
	var bk any
	if b, err := os.ReadFile(filepath.Join(g.dataDir, "backup-status.json")); err == nil {
		json.Unmarshal(b, &bk)
	}
	writeJSON(w, map[string]any{
		"two_factor": g.sec.twoFactorOn(), "backup_codes": g.sec.backupLeft(),
		"sessions": g.sec.list(g.adminToken(r)), "log": g.sec.lastAudit(100),
		"session_hours": int(sessionMax / time.Hour), "idle_minutes": int(sessionIdle / time.Minute),
		"started": g.started.Unix(), "backup": bk, "disk_free": free, "disk_total": total, "go": goVersion(),
	})
}

func (g *Gateway) adminTwoFactor(w http.ResponseWriter, r *http.Request, what string) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Code, Key string }
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req)
	ip := g.clientIP(r)
	switch what {
	case "setup":
		host := r.Host
		secret, uri, err := g.sec.setup(host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		svg, _ := qrSVG(uri)
		writeJSON(w, map[string]any{"secret": secret, "uri": uri, "qr": svg})
	case "enable":
		codes, err := g.sec.enable(req.Code)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		g.sec.audit(ip, "drugi korak uključen", "")
		writeJSON(w, map[string]any{"backup": codes})
	case "disable":
		// turning it off needs a valid code — a stolen session alone is not enough
		if g.sec.twoFactorOn() && !g.sec.checkCode(req.Code) {
			g.sec.failed()
			http.Error(w, "kod nije ispravan", http.StatusForbidden)
			return
		}
		g.sec.disable()
		g.sec.audit(ip, "drugi korak isključen", "")
		writeJSON(w, map[string]any{"ok": true})
	}
}

// gatewayArchive packs the gateway's data. The key for the operator's page and
// the secret of the second sign-in step are left out: a backup file that leaks
// must not open the administration.
func (g *Gateway) gatewayArchive(full bool) ([]byte, error) {
	g.stats.save()
	g.totals.save()
	return archiveDataDir(g.dataDir, full)
}

// archiveDataDir packs a gateway data folder (used by the admin page and by the
// nightly backup on the server, `moba gateway-backup`).
// archiveReadFile reads a file for the backup (the selftest can make it fail).
var archiveReadFile = os.ReadFile

// What a gateway backup holds.
const (
	archiveData  = iota // data without the sites' files (daily copy in the cloud)
	archiveSites        // + files of the approved accounts' sites (weekly copy in the cloud)
	archiveAll          // everything, also the operator's key and 2FA secret (the local copy that stays on the server)
)

func archiveDataDir(root string, full bool) ([]byte, error) {
	mode := archiveData
	if full {
		mode = archiveSites
	}
	return archiveDataDirMode(root, mode)
}

func archiveDataDirMode(root string, mode int) ([]byte, error) {
	full := mode >= archiveSites
	var keep map[string]bool
	if mode != archiveAll {
		keep = keptSites(root) // site files (weekly) and recovery copies: approved accounts only
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil // removed while we walk: not part of the state any more
			}
			return fmt.Errorf("kopija nije potpuna, ne mogu da pročitam %s: %w", p, err) // never a backup with silent holes
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if !full && rel == "cache" {
				return filepath.SkipDir
			}
			// cache/<site>: only sites of approved, working accounts (see keptSites)
			if dir, site := filepath.Split(rel); mode == archiveSites && filepath.Clean(dir) == "cache" && !keep[site] {
				return filepath.SkipDir
			}
			return nil
		}
		// oporavak/<site>.moba: like the sites' files, only for approved, working accounts
		if dir, f := filepath.Split(rel); mode != archiveAll && filepath.Clean(dir) == recoveryDirName && filepath.Ext(f) == ".moba" && !keep[strings.TrimSuffix(f, ".moba")] {
			return nil
		}
		secret := rel == "admin.key" || rel == "admin-2fa.json" || rel == "notify.json"
		if (secret && mode != archiveAll) || rel == "backup-status.json" || strings.HasSuffix(rel, ".tmp") || !d.Type().IsRegular() {
			return nil
		}
		b, err := archiveReadFile(p)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("kopija nije potpuna, ne mogu da pročitam %s: %w", p, err)
		}
		info, _ := d.Info()
		if err := tw.WriteHeader(&tar.Header{Name: filepath.ToSlash(rel), Mode: 0o600, Size: int64(len(b)), ModTime: info.ModTime()}); err != nil {
			return err
		}
		_, err = tw.Write(b)
		return err
	})
	if err != nil {
		return nil, err
	}
	tw.Close()
	gz.Close()
	return buf.Bytes(), nil
}

// adminBackup: POST {password, full} → an encrypted file (same protection as
// the backups Moba makes for a site owner).
func (g *Gateway) adminBackup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
		Full     bool   `json:"full"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if len([]rune(req.Password)) < 10 {
		http.Error(w, "lozinka mora imati bar 10 znakova", http.StatusBadRequest)
		return
	}
	plain, err := g.gatewayArchive(req.Full)
	if err != nil {
		http.Error(w, "kopija nije napravljena: "+err.Error(), http.StatusInternalServerError)
		return
	}
	blob, err := encryptBackup(req.Password, plain)
	if err != nil {
		http.Error(w, "šifrovanje nije uspelo", http.StatusInternalServerError)
		return
	}
	name := backupFileName("moba-kapija", "", time.Now())
	if req.Full {
		name += "-sa-sajtovima"
	}
	g.sec.audit(g.clientIP(r), "rezervna kopija preuzeta", name)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.mobakapija"`)
	w.Write(blob)
}

// restoreGatewayBackup: `moba gateway-restore -in file -data dir`. Unpacks an
// encrypted backup into the data folder (files in the backup replace the ones
// there; the admin key on the server is kept).
func restoreGatewayBackup(file, dataDir, password string) (int, error) {
	plain, _, err := openGatewayBackup(file, password)
	if err != nil {
		return 0, err
	}
	return extractGatewayArchive(plain, dataDir)
}

// extractGatewayArchive unpacks a gateway archive (tar.gz) into dataDir.
func extractGatewayArchive(plain []byte, dataDir string) (int, error) {
	gz, err := gzip.NewReader(bytes.NewReader(plain))
	if err != nil {
		return 0, errors.New("kopija je oštećena")
	}
	tr := tar.NewReader(gz)
	n := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return n, errors.New("kopija je oštećena")
		}
		name := strings.TrimPrefix(h.Name, "./") // copies made with tar -C DATA . (up to 0.10.35)
		if h.Typeflag == tar.TypeDir {
			continue // folders are made as needed
		}
		rel := filepath.FromSlash(name)
		if h.Typeflag != tar.TypeReg || name == "" || !filepath.IsLocal(rel) {
			return n, fmt.Errorf("neispravna putanja u kopiji: %s", h.Name)
		}
		dst := filepath.Join(dataDir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil { // #nosec G703 -- putanju pravi Moba iz proverenog imena (validPath, heš ili ID sajta), ne iz zahteva
			return n, err
		}
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) // #nosec G703 -- putanju pravi Moba iz proverenog imena (validPath, heš ili ID sajta), ne iz zahteva
		if err != nil {
			return n, err
		}
		_, err = io.Copy(f, tr) // #nosec G110 -- arhivu vraća operater iz svoje kopije kapije, komandom na serveru
		f.Close()
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
