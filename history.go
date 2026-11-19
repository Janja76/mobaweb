package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// History keeps the last published versions of the owner's site on this
// computer, so an older one can be published again with one click. Files are
// stored once by content (history/blobs/<sha256>), so twenty versions of a site
// where only a page changed take little more space than one.

const historyKeep = 20

type HistVersion struct {
	Version  int64             `json:"version"`
	Time     int64             `json:"time"` // unix seconds
	Files    map[string]string `json:"files"`
	Size     int64             `json:"size"`
	Restored int64             `json:"restored,omitempty"` // published again from this older version
}

type History struct {
	mu   sync.Mutex
	dir  string
	list []HistVersion // oldest first
}

func openHistory(dataDir string) *History {
	h := &History{dir: filepath.Join(dataDir, "history")}
	if b, err := os.ReadFile(filepath.Join(h.dir, "versions.json")); err == nil {
		json.Unmarshal(b, &h.list)
	}
	return h
}

func (h *History) saveLocked() error {
	b, _ := json.MarshalIndent(h.list, "", " ")
	tmp := filepath.Join(h.dir, "versions.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(h.dir, "versions.json"))
}

// Record copies the site folder into the history (the files as they are in
// the folder, before Moba adds data and form links).
func (h *History) Record(src string, version int64, restoredFrom int64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	blobs := filepath.Join(h.dir, "blobs")
	if err := os.MkdirAll(blobs, 0o700); err != nil {
		return err
	}
	v := HistVersion{Version: version, Time: time.Now().Unix(), Files: map[string]string{}, Restored: restoredFrom}
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != src && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		rel = filepath.ToSlash(rel)
		if !validPath(rel) || strings.HasPrefix(rel, "_data/") {
			return nil
		}
		b, err := os.ReadFile(p) // #nosec G122 -- lokalni folder vlasnika na njegovom računaru; nema drugog korisnika koji bi menjao fajlove
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		hs := hex.EncodeToString(sum[:])
		bp := filepath.Join(blobs, hs)
		if _, err := os.Stat(bp); err != nil { // #nosec G703 -- rel je proveren sa validPath, ime fajla je SHA-256 heš
			if err := os.WriteFile(bp+".tmp", b, 0o600); err != nil { // #nosec G703 -- rel je proveren sa validPath, ime fajla je SHA-256 heš
				return err
			}
			if err := os.Rename(bp+".tmp", bp); err != nil { // #nosec G703 -- rel je proveren sa validPath, ime fajla je SHA-256 heš
				return err
			}
		}
		v.Files[rel] = hs
		v.Size += int64(len(b))
		return nil
	})
	if err != nil {
		return err
	}
	if n := len(h.list); n > 0 && restoredFrom == 0 && sameFiles(h.list[n-1].Files, v.Files) {
		return nil // only the data changed (e.g. a new product), not the site's files
	}
	h.list = append(h.list, v)
	if len(h.list) > historyKeep {
		h.list = h.list[len(h.list)-historyKeep:]
	}
	if err := h.saveLocked(); err != nil {
		return err
	}
	h.pruneLocked()
	return nil
}

// pruneLocked deletes stored files no version refers to any more.
func (h *History) pruneLocked() {
	used := map[string]bool{}
	for _, v := range h.list {
		for _, hs := range v.Files {
			used[hs] = true
		}
	}
	ents, _ := os.ReadDir(filepath.Join(h.dir, "blobs"))
	for _, e := range ents {
		if !used[e.Name()] {
			os.Remove(filepath.Join(h.dir, "blobs", e.Name()))
		}
	}
}

type HistChange struct {
	Added   []string `json:"added"`
	Changed []string `json:"changed"`
	Removed []string `json:"removed"`
}

func diffVersions(prev, cur map[string]string) HistChange {
	c := HistChange{Added: []string{}, Changed: []string{}, Removed: []string{}}
	for p, hs := range cur {
		if old, ok := prev[p]; !ok {
			c.Added = append(c.Added, p)
		} else if old != hs {
			c.Changed = append(c.Changed, p)
		}
	}
	for p := range prev {
		if _, ok := cur[p]; !ok {
			c.Removed = append(c.Removed, p)
		}
	}
	sort.Strings(c.Added)
	sort.Strings(c.Changed)
	sort.Strings(c.Removed)
	return c
}

type HistRow struct {
	Version  int64      `json:"version,string"` // nanoseconds: too big for a JavaScript number
	Time     int64      `json:"time"`
	Files    int        `json:"files"`
	KB       int64      `json:"kb"`
	Restored int64      `json:"restored,omitempty,string"`
	First    bool       `json:"first,omitempty"` // oldest kept version: no earlier one to compare with
	Change   HistChange `json:"change"`
}

// List: newest first, each with what changed compared to the version before it.
func (h *History) List() []HistRow {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]HistRow, 0, len(h.list))
	for i := len(h.list) - 1; i >= 0; i-- {
		v := h.list[i]
		r := HistRow{Version: v.Version, Time: v.Time, Files: len(v.Files), KB: (v.Size + 1023) / 1024, Restored: v.Restored}
		if i > 0 {
			r.Change = diffVersions(h.list[i-1].Files, v.Files)
		} else {
			r.First = true
			r.Change = HistChange{Added: []string{}, Changed: []string{}, Removed: []string{}}
		}
		out = append(out, r)
	}
	return out
}

// Extract writes the files of one version into an empty folder.
func (h *History) Extract(version int64, dst string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	var v *HistVersion
	for i := range h.list {
		if h.list[i].Version == version {
			v = &h.list[i]
		}
	}
	if v == nil {
		return errors.New("ta verzija više nije sačuvana")
	}
	for rel, hs := range v.Files {
		if _, err := hex.DecodeString(hs); !validPath(rel) || len(hs) != 64 || err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join(h.dir, "blobs", hs))
		if err != nil {
			return errors.New("sačuvana verzija je oštećena (nedostaje fajl " + rel + ")")
		}
		p := filepath.Join(dst, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o600); err != nil { // #nosec G703 -- rel je proveren sa validPath, ime fajla je SHA-256 heš
			return err
		}
	}
	return nil
}

// Has reports whether a version is still kept.
func (h *History) Has(version int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, v := range h.list {
		if v.Version == version {
			return true
		}
	}
	return false
}

func sameFiles(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// RecordFiles: a version that did not come from the folder (a scheduled one
// published by the gateway), from the files of its bundle.
func (h *History) RecordFiles(files map[string][]byte, version int64) error {
	os.MkdirAll(h.dir, 0o700)
	dir, err := os.MkdirTemp(h.dir, "zakazano-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for rel, b := range files {
		if strings.HasPrefix(rel, "_data/") || !validPath(rel) {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			return err
		}
	}
	return h.Record(dir, version, 0)
}
