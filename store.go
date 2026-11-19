package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store keeps verified site bundles on disk: <dir>/<site>/{manifest.json,bundle.tar.gz,files/...}.
// The same store is used for your own site, for neighbours' replicas and for the gateway cache.
type Store struct {
	dir      string
	maxBytes int64
	mu       sync.RWMutex
	sites    map[string]*StoredSite
}

type StoredSite struct {
	Manifest   *Manifest
	Dir        string
	BundleSize int64
}

var errStale = errors.New("već postoji novija ili ista verzija")

func openStore(dir string, maxSiteBytes int64) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, maxBytes: maxSiteBytes, sites: map[string]*StoredSite{}}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		sd := filepath.Join(dir, e.Name())
		b, err := os.ReadFile(filepath.Join(sd, "manifest.json")) // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
		if err != nil {
			continue
		}
		m := &Manifest{}
		if json.Unmarshal(b, m) != nil || m.Verify() != nil || m.Site != e.Name() {
			continue
		}
		fi, _ := os.Stat(filepath.Join(sd, "bundle.tar.gz"))
		var size int64
		if fi != nil {
			size = fi.Size()
		}
		s.sites[m.Site] = &StoredSite{Manifest: m, Dir: sd, BundleSize: size}
	}
	return s, nil
}

// Put verifies a raw bundle and stores it if it is newer than what we have.
func (s *Store) Put(raw []byte) (*Manifest, error) {
	m, files, err := readBundle(bytes.NewReader(raw), s.maxBytes)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.sites[m.Site]; ok && old.Manifest.Version >= m.Version {
		if old.Manifest.Version == m.Version {
			return m, nil
		}
		return nil, errStale
	}
	rnd := make([]byte, 6)
	rand.Read(rnd)
	tmp := filepath.Join(s.dir, ".tmp-"+m.Site+"-"+hex.EncodeToString(rnd))
	if err := os.MkdirAll(filepath.Join(tmp, "files"), 0o700); err != nil {
		return nil, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	for rel, b := range files {
		dst := filepath.Join(tmp, "files", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			cleanup()
			return nil, err
		}
		if err := os.WriteFile(dst, b, 0o600); err != nil {
			cleanup()
			return nil, err
		}
	}
	mb, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, "manifest.json"), mb, 0o600); err != nil { // #nosec G703 -- rel je proveren sa validPath pri čitanju paketa
		cleanup()
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(tmp, "bundle.tar.gz"), raw, 0o600); err != nil { // #nosec G703 -- rel je proveren sa validPath pri čitanju paketa
		cleanup()
		return nil, err
	}
	final := filepath.Join(s.dir, m.Site)
	old := final + ".old-" + hex.EncodeToString(rnd)
	if _, err := os.Stat(final); err == nil {
		if err := os.Rename(final, old); err != nil {
			cleanup()
			return nil, err
		}
	}
	if err := os.Rename(tmp, final); err != nil {
		os.Rename(old, final)
		cleanup()
		return nil, err
	}
	os.RemoveAll(old)
	s.sites[m.Site] = &StoredSite{Manifest: m, Dir: final, BundleSize: int64(len(raw))}
	return m, nil
}

func (s *Store) Get(site string) *StoredSite {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sites[site]
}

func (s *Store) List() []*StoredSite {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*StoredSite, 0, len(s.sites))
	for _, v := range s.sites {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Manifest.Site < out[j].Manifest.Site })
	return out
}

func (s *Store) Remove(site string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.sites[site]; ok {
		os.RemoveAll(st.Dir)
		delete(s.sites, site)
	}
}

func (s *Store) Bundle(site string) ([]byte, error) {
	st := s.Get(site)
	if st == nil {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(st.Dir, "bundle.tar.gz"))
}

// ServeSite serves one file of a stored site, checked against the signed manifest.
func (s *Store) ServeSite(w http.ResponseWriter, r *http.Request, site, urlPath string) {
	st := s.Get(site)
	if st == nil {
		http.Error(w, "sajt nije ovde", http.StatusNotFound)
		return
	}
	rel, ok := resolvePath(st.Manifest, urlPath)
	status := http.StatusOK
	if !ok {
		if _, has := st.Manifest.Files["404.html"]; has {
			rel, status = "404.html", http.StatusNotFound
		} else {
			http.Error(w, "stranica ne postoji", http.StatusNotFound)
			return
		}
	}
	// streamed from disk: memory use does not grow with the file size or the
	// number of visitors (http.ServeContent reads in small chunks)
	f, err := os.Open(filepath.Join(st.Dir, "files", filepath.FromSlash(rel)))
	if err != nil {
		http.Error(w, "greška pri čitanju", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	ct := mime.TypeByExtension(path.Ext(rel))
	if ct == "" {
		head := make([]byte, 512)
		n, _ := io.ReadFull(f, head)
		ct = http.DetectContentType(head[:n])
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			http.Error(w, "greška pri čitanju", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// browsers and Cloudflare may keep a copy, but must ask again each time
	// (a quick 304 thanks to the ETag), so a new version shows at once
	w.Header().Set("Cache-Control", "no-cache")
	if status != http.StatusOK {
		w.WriteHeader(status)
		if r.Method != http.MethodHead {
			io.Copy(w, f)
		}
		return
	}
	w.Header().Set("ETag", fmt.Sprintf(`"%s"`, st.Manifest.Files[rel].SHA256[:32]))
	http.ServeContent(w, r, rel, time.Unix(0, st.Manifest.Version), f)
}

// fileOf: the bytes of one file of the site version held now (for partial bundles).
func (s *Store) fileOf(site, rel string) ([]byte, bool) {
	st := s.Get(site)
	if st == nil || !validPath(rel) {
		return nil, false
	}
	if _, ok := st.Manifest.Files[rel]; !ok {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join(st.Dir, "files", filepath.FromSlash(rel)))
	return b, err == nil
}
