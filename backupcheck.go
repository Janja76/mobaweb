package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Checking a gateway backup: it is opened with its password, restored into a
// temporary folder and a temporary gateway is started from it on 127.0.0.1;
// every site in it is opened. Nothing leaves this computer and the real
// gateway is not touched. Used by "moba gateway-check-backup", by the monthly
// check on the server and for a restore drill on another machine.

// openGatewayBackup decrypts a backup file: the Moba format (AES-256-GCM, the
// file's integrity is checked) or the older local copies made with openssl
// (AES-256-CBC, readable, but without an integrity check).
func openGatewayBackup(file, password string) (plain []byte, format string, err error) {
	blob, err := os.ReadFile(file)
	if err != nil {
		return nil, "", err
	}
	switch {
	case bytes.HasPrefix(blob, []byte(backupMagic)):
		plain, err = decryptBackup(password, blob)
		return plain, "Moba (AES-256-GCM, sa proverom izmena)", err
	case bytes.HasPrefix(blob, []byte("Salted__")):
		plain, err = decryptOpenSSL(password, blob)
		return plain, "stari openssl (AES-256-CBC, bez provere izmena)", err
	}
	return nil, "", errors.New("ovo nije rezervna kopija Moba kapije")
}

// decryptOpenSSL reads "openssl enc -aes-256-cbc -pbkdf2 -iter 600000 -md sha256" files.
func decryptOpenSSL(password string, blob []byte) ([]byte, error) {
	if len(blob) < 16+aes.BlockSize || (len(blob)-16)%aes.BlockSize != 0 {
		return nil, errors.New("fajl je oštećen")
	}
	kiv, err := pbkdf2.Key(sha256.New, password, blob[8:16], 600000, 48)
	if err != nil {
		return nil, err
	}
	block, _ := aes.NewCipher(kiv[:32])
	out := make([]byte, len(blob)-16)
	cipher.NewCBCDecrypter(block, kiv[32:]).CryptBlocks(out, blob[16:])
	p := int(out[len(out)-1])
	if p < 1 || p > aes.BlockSize || p > len(out) || !bytes.Equal(out[len(out)-p:], bytes.Repeat([]byte{byte(p)}, p)) {
		return nil, errors.New("pogrešna lozinka ili oštećen fajl")
	}
	return out[:len(out)-p], nil
}

type backupReport struct {
	File     string         `json:"file"`
	Checked  int64          `json:"checked"`
	Format   string         `json:"format"`
	Files    int            `json:"files"`
	KB       int64          `json:"kb"`
	Parts    map[string]int `json:"parts"` // files per top folder
	Sites    int            `json:"sites"`
	SitesOK  int            `json:"sites_ok"`
	Names    int            `json:"names"`
	Secrets  bool           `json:"secrets"` // the operator's key is in it (the local copy)
	Problems []string       `json:"problems,omitempty"`
	OK       bool           `json:"ok"`
}

func checkGatewayBackup(file, password string) (backupReport, error) {
	rep := backupReport{File: filepath.Base(file), Checked: time.Now().Unix(), Parts: map[string]int{}}
	fail := func(err error) (backupReport, error) {
		rep.Problems = append(rep.Problems, err.Error())
		return rep, err
	}
	plain, format, err := openGatewayBackup(file, password)
	rep.Format = format
	if err != nil {
		return fail(err)
	}
	rep.KB = int64(len(plain)+1023) / 1024
	dir, err := os.MkdirTemp("", "moba-proba-kopije-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(dir)
	if rep.Files, err = extractGatewayArchive(plain, dir); err != nil {
		return fail(fmt.Errorf("kopija se ne raspakuje: %v", err))
	}
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			top, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
			if !strings.Contains(filepath.ToSlash(rel), "/") {
				top = "(osnovni fajlovi)"
			}
			rep.Parts[top]++
		}
		return nil
	})
	_, err = os.Stat(filepath.Join(dir, "admin.key"))
	rep.Secrets = err == nil
	// a temporary gateway from the restored data, only on this computer (its log stays quiet)
	lw := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(lw)
	g, err := newGateway(gwConfig{listen: "127.0.0.1:0", dataDir: dir, base: "http://127.0.0.1", maxSiteMB: defaultMaxSiteMB, minProto: 1, latest: version})
	if err != nil {
		return fail(fmt.Errorf("kapija ne može da se pokrene iz kopije: %v", err))
	}
	srv := httptest.NewServer(g)
	defer srv.Close()
	g.setBase(srv.URL)
	if raw, err := os.ReadFile(filepath.Join(dir, "names.json")); err == nil {
		rep.Names = strings.Count(string(raw), `"site"`)
	}
	c := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	sites := g.store.List()
	sort.Slice(sites, func(i, j int) bool { return sites[i].Manifest.Site < sites[j].Manifest.Site })
	for _, st := range sites {
		id := st.Manifest.Site
		rep.Sites++
		r, err := c.Get(srv.URL + "/s/" + id + "/")
		if err != nil {
			rep.Problems = append(rep.Problems, fmt.Sprintf("sajt %s: %v", id, err))
			continue
		}
		io.Copy(io.Discard, io.LimitReader(r.Body, 8<<20))
		r.Body.Close()
		switch {
		case r.StatusCode == 200 || r.StatusCode == 401 || r.StatusCode == 403 || r.StatusCode == 410 || r.StatusCode == 451 || (r.StatusCode >= 300 && r.StatusCode < 400):
			rep.SitesOK++ // shown, or deliberately not (private, blocked, expired)
		default:
			rep.Problems = append(rep.Problems, fmt.Sprintf("sajt %s se ne otvara (%d)", id, r.StatusCode))
		}
	}
	if r, err := c.Get(srv.URL + "/_moba/api/catalog"); err != nil || r.StatusCode != 200 {
		rep.Problems = append(rep.Problems, "kapija iz kopije ne odgovara na /_moba/api/catalog")
	} else {
		r.Body.Close()
	}
	rep.OK = len(rep.Problems) == 0
	return rep, nil
}

func (r backupReport) print(w io.Writer) {
	fmt.Fprintf(w, "Kopija:   %s\n", r.File)
	if r.Format != "" {
		fmt.Fprintf(w, "Format:   %s\n", r.Format)
	}
	if r.Files > 0 {
		fmt.Fprintf(w, "Sadržaj:  fajlova: %d, %d KB", r.Files, r.KB)
		if r.Secrets {
			fmt.Fprint(w, " (sa ključem za upravljanje: lokalna kopija)")
		}
		fmt.Fprintln(w)
		keys := make([]string, 0, len(r.Parts))
		for k := range r.Parts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(w, "          %-22s %d\n", k, r.Parts[k])
		}
		fmt.Fprintf(w, "Imena:    %d\n", r.Names)
		if r.Sites == 0 {
			fmt.Fprintln(w, "Sajtovi:  u kopiji nema fajlova sajtova. Dnevna kopija ih nikad nema, a nedeljna ima samo sajtove odobrenih naloga.")
			fmt.Fprintln(w, "          Sajtovi ostalih naloga vraćaju se kad se Moba vlasnika ponovo poveže na kapiju.")
		} else {
			fmt.Fprintf(w, "Sajtovi:  %d od %d se otvaraju na privremenoj kapiji\n", r.SitesOK, r.Sites)
		}
	}
	for _, p := range r.Problems {
		fmt.Fprintf(w, "PROBLEM:  %s\n", p)
	}
	if r.OK {
		fmt.Fprintln(w, "Rezultat: kopija je ispravna i kapija se iz nje pokreće.")
	} else {
		fmt.Fprintln(w, "Rezultat: KOPIJA NIJE ISPRAVNA (vidi iznad).")
	}
}
