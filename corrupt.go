package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
)

// Damaged state files (0.23.0, revision 1. 12., 5.3). Before, a state file that
// could not be read was quietly taken as empty, and the next save wrote the
// empty state over it: messages, data or phones gone. Now a damaged file is
// left where it is, a copy of it is kept next to it ("….ostecen-<time>"),
// nothing writes over it, and the panel (or management) says so; the owner
// restores a backup, or lets Moba start that part again from empty.

type corruptFile struct {
	Path string `json:"path"`
	Copy string `json:"copy"`
	At   int64  `json:"at"`
}

var corrupt = struct {
	sync.Mutex
	files map[string]corruptFile
}{files: map[string]corruptFile{}}

// diskFail lets the self-test make a write fail (a full disk), by path.
var diskFail func(path string) error

// loadJSON reads a state file into v. A missing file is fine (nothing yet).
// A damaged one: v stays empty, the file is marked and kept, and false comes back.
func loadJSON(p string, v any) bool {
	b, err := os.ReadFile(p) // #nosec G304 -- a state file of Moba or the gateway, by a name Moba makes
	if err != nil {
		return true
	}
	if err := json.Unmarshal(b, v); err == nil && len(bytes.TrimSpace(b)) > 0 {
		return true
	}
	rv := reflect.ValueOf(v).Elem()
	rv.Set(reflect.Zero(rv.Type())) // nothing half-read
	cp := p + ".ostecen-" + time.Now().Format("20060102-150405")
	if werr := os.WriteFile(cp, b, 0o600); werr != nil { // #nosec G703 -- next to the state file
		cp = ""
	}
	corrupt.Lock()
	corrupt.files[p] = corruptFile{Path: p, Copy: cp, At: time.Now().Unix()}
	corrupt.Unlock()
	log.Printf("OŠTEĆEN FAJL: %s se ne može pročitati; ostaje kakav jeste, ništa ga ne prepisuje (kopija: %s)", p, cp)
	return false
}

// corruptGuard: an error for a write over a damaged file.
func corruptGuard(p string) error {
	corrupt.Lock()
	c, bad := corrupt.files[p]
	corrupt.Unlock()
	if !bad {
		return nil
	}
	return errors.New(fmt.Sprintf(tr("fajl %s je oštećen, pa ga Moba ne prepisuje; vrati rezervnu kopiju ili u panelu izaberi da taj deo počne ispočetka", "the file %s is damaged, so Moba does not write over it; restore a backup, or choose in the panel to start that part again"), filepath.Base(c.Path)))
}

// corruptUnder: the damaged files in a folder (a site's data, or the gateway's).
func corruptUnder(dir string) []corruptFile {
	corrupt.Lock()
	defer corrupt.Unlock()
	var out []corruptFile
	for p, c := range corrupt.files {
		// the site's own files, not those of the other sites in the same Moba (sajtovi/N)
		if rel, err := filepath.Rel(dir, p); err == nil && filepath.IsLocal(rel) && !strings.HasPrefix(filepath.ToSlash(rel), "sajtovi/") {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// corruptRelease: the owner chose to start that part again; the damaged copy stays.
func corruptRelease(dir, name string) bool {
	corrupt.Lock()
	defer corrupt.Unlock()
	for p := range corrupt.files {
		if filepath.Dir(p) == dir || strings.HasPrefix(p, dir+string(filepath.Separator)) {
			if filepath.Base(p) == name {
				delete(corrupt.files, p)
				log.Printf("oštećen fajl %s: vlasnik je izabrao da počne ispočetka (kopija ostaje)", p)
				return true
			}
		}
	}
	return false
}
