package main

import (
	"crypto/sha256"
	"encoding/binary"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

// Automatic publishing: Moba watches the site folder and publishes by itself
// a few seconds after the last change (so a save of ten files is one
// publication). Before publishing it runs the site check; with errors it does
// not publish and says why. Standard library only, so the folder is compared
// by name, size and time of change every two seconds.

var autoDelays = map[int]bool{0: true, 5: true, 15: true, 60: true}

// folderSig: a fingerprint of the folder (names, sizes, change times).
func folderSig(dir string) ([32]byte, bool) {
	h := sha256.New()
	n := 0
	var buf [16]byte
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != dir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		h.Write([]byte(filepath.ToSlash(rel)))
		binary.LittleEndian.PutUint64(buf[:8], uint64(info.Size())) // #nosec G115 -- samo za otisak promena (heš), ne za računanje
		binary.LittleEndian.PutUint64(buf[8:], uint64(info.ModTime().UnixNano()))
		h.Write(buf[:])
		n++
		if n > maxFilesPerSite {
			return fs.SkipAll
		}
		return nil
	})
	var out [32]byte
	if err != nil {
		return out, false
	}
	copy(out[:], h.Sum(nil))
	return out, true
}

type autoState struct {
	Last   int64  `json:"last,omitempty"`   // unix seconds of the last automatic publication
	Status string `json:"status,omitempty"` // "" | "waiting" | "skipped" | "error"
	Msg    string `json:"msg,omitempty"`
	Errors int    `json:"errors,omitempty"` // "skipped": how many errors the check found
}

func (n *Node) autoPublishLoop() {
	var (
		dir     string
		lastSig [32]byte
		haveSig bool
		changed time.Time
		pending bool
		handled [32]byte // the folder state the last attempt was made for
	)
	for {
		time.Sleep(2 * time.Second)
		n.mu.Lock()
		delay := n.settings.AutoPublish
		cur := n.settings.SiteDir
		off := n.settings.Unpublished || n.settings.LastPublished == 0
		n.mu.Unlock()
		if delay <= 0 || cur == "" || off {
			haveSig, pending = false, false
			n.setAuto(autoState{})
			continue
		}
		if cur != dir { // another folder: start watching it from its present state
			dir, haveSig, pending = cur, false, false
		}
		sig, ok := folderSig(dir)
		if !ok {
			continue
		}
		if !haveSig {
			lastSig, handled, haveSig = sig, sig, true
			continue
		}
		if sig != lastSig {
			lastSig, changed, pending = sig, time.Now(), true
			n.setAutoStatus("waiting", "")
			continue
		}
		if !pending || time.Since(changed) < time.Duration(delay)*time.Second || sig == handled {
			if pending && sig == handled {
				pending = false
			}
			continue
		}
		pending, handled = false, sig
		rep, err := checkSite(dir)
		if err == nil && rep.Errors > 0 {
			n.mu.Lock()
			n.auto.Status, n.auto.Msg, n.auto.Errors = "skipped", "", rep.Errors
			n.mu.Unlock()
			n.logf("automatska objava preskočena: provera je našla greške (%d)", rep.Errors)
			continue
		}
		if _, err := n.publish(dir, true); err != nil {
			n.setAutoStatus("error", err.Error())
			n.logf("automatska objava nije uspela: %v", err)
			continue
		}
		n.mu.Lock()
		warn := n.publishWarn
		n.auto = autoState{Last: time.Now().Unix()}
		if warn != "" {
			n.auto.Status, n.auto.Msg = "error", warn
		}
		n.mu.Unlock()
		n.logf("automatski objavljeno posle izmene u folderu")
	}
}

func (n *Node) setAuto(s autoState) {
	n.mu.Lock()
	n.auto = s
	n.mu.Unlock()
}

func (n *Node) setAutoStatus(status, msg string) {
	n.mu.Lock()
	n.auto.Status, n.auto.Msg = status, msg
	n.mu.Unlock()
}
