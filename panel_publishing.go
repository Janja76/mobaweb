package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Check, preview and history of published versions (panel API).

func (n *Node) dirFrom(r *http.Request) (string, int64, error) {
	var req struct {
		Dir     string `json:"dir"`
		Version int64  `json:"version,string"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8192)).Decode(&req) != nil {
		return "", 0, errBadRequest
	}
	dir := strings.TrimSpace(req.Dir)
	if dir == "" {
		dir, _ = n.sourceDir()
	}
	return dir, req.Version, nil
}

func (n *Node) apiCheck(w http.ResponseWriter, r *http.Request) {
	dir, _, err := n.dirFrom(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if dir == "" {
		http.Error(w, errNoDir.Error(), http.StatusBadRequest)
		return
	}
	rep, err := checkSite(dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, rep)
}

func (n *Node) apiPreview(w http.ResponseWriter, r *http.Request) {
	dir, ver, err := n.dirFrom(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	base, err := n.previewBase()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if ver != 0 {
		if !n.hist.Has(ver) {
			http.Error(w, "ta verzija više nije sačuvana", http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]string{"url": base + "/_v/" + strconv.FormatInt(ver, 10) + "/"})
		return
	}
	if dir == "" {
		http.Error(w, errNoDir.Error(), http.StatusBadRequest)
		return
	}
	abs, _ := filepath.Abs(dir)
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		http.Error(w, "folder ne postoji: "+dir, http.StatusBadRequest)
		return
	}
	n.preview.mu.Lock()
	n.preview.dir = abs
	n.preview.mu.Unlock()
	writeJSON(w, map[string]string{"url": base + "/"})
}

func (n *Node) apiHistory(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	cur := n.settings.LastPublished
	unpub := n.settings.Unpublished
	n.mu.Unlock()
	if unpub {
		cur = 0
	}
	writeJSON(w, map[string]any{"versions": n.hist.List(), "current": strconv.FormatInt(cur, 10)})
}

// apiHistoryDiff (0.30.0): GET ?a=&b= what changed between two kept versions
// (a=0: from nothing); with &file= the changed lines of one file.
func (n *Node) apiHistoryDiff(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	a, errA := strconv.ParseInt(q.Get("a"), 10, 64)
	b, errB := strconv.ParseInt(q.Get("b"), 10, 64)
	if errA != nil || errB != nil || b == 0 {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	if f := q.Get("file"); f != "" {
		d, err := n.hist.DiffFile(a, b, f)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, d)
		return
	}
	c, err := n.hist.Compare(a, b)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]any{"change": c})
}

func (n *Node) apiHistoryRestore(w http.ResponseWriter, r *http.Request) {
	_, ver, err := n.dirFrom(r)
	if err != nil || ver == 0 {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	m, err := n.restoreVersion(ver)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	n.mu.Lock()
	warn := n.publishWarn
	n.mu.Unlock()
	writeJSON(w, map[string]any{"version": m.Version, "files": len(m.Files), "warning": warn})
}

var errBadRequest = errors.New("loš zahtev")

func fmtVersionTime(v int64) string { return time.Unix(0, v).Format("02.01.2006. 15:04") }

// restoreVersion publishes an older version from the history again.
func (n *Node) restoreVersion(ver int64) (*Manifest, error) {
	// the restored files stay in history/vraceno: when data changes, Moba
	// republishes from there (not from the folder) until the owner publishes again
	dst := filepath.Join(n.dataDir, "history", "vraceno")
	tmp := dst + ".novo"
	os.RemoveAll(tmp)
	if err := n.hist.Extract(ver, tmp); err != nil {
		os.RemoveAll(tmp)
		return nil, err
	}
	n.mu.Lock()
	os.RemoveAll(dst)
	err := os.Rename(tmp, dst)
	if err == nil {
		n.settings.ActiveDir = dst
		n.saveSettings()
	}
	n.mu.Unlock()
	if err != nil {
		return nil, err
	}
	m, err := n.publishFrom(dst, false, ver)
	if err != nil {
		return nil, err
	}
	n.logf("vraćena starija verzija sajta (od %s)", fmtVersionTime(ver))
	return m, nil
}

// ---------- statistics and copies (from the gateway) ----------

func (n *Node) fetchOwnerStats() (json.RawMessage, error) {
	b, _ := json.Marshal(signOwnerReq(n.id, "stats"))
	resp, err := n.client.Post(n.gw()+"/_moba/api/owner/stats", "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil, errors.New(tr("ova kapija još ne daje statistiku (potrebna je novija verzija kapije)", "this gateway does not give statistics yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kapija: %s", bytes.TrimSpace(body))
	}
	return json.RawMessage(body), nil
}

func (n *Node) apiStats(w http.ResponseWriter, r *http.Request) {
	raw, err := n.fetchOwnerStats()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(n.withPageTitles(raw))
}

// withPageTitles adds to each of the most visited pages its title ("t"), read
// from the site folder, so the panel shows "Cene" and not "/cene.html".
func (n *Node) withPageTitles(raw []byte) []byte {
	dir, ok := n.sourceDir()
	if !ok {
		return raw
	}
	var r map[string]json.RawMessage
	var pages []map[string]any
	if json.Unmarshal(raw, &r) != nil || json.Unmarshal(r["pages"], &pages) != nil || len(pages) == 0 {
		return raw
	}
	for _, pg := range pages {
		k, _ := pg["k"].(string)
		if k == "" || k == "…" {
			continue
		}
		t := titleOfPage(k, func(rel string) (io.ReadCloser, bool) {
			f, err := os.Open(filepath.Join(dir, filepath.FromSlash(rel)))
			if err != nil {
				return nil, false
			}
			if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
				f.Close()
				return nil, false
			}
			return f, true
		})
		if t != "" {
			pg["t"] = t
		}
	}
	b, err := json.Marshal(pages)
	if err != nil {
		return raw
	}
	r["pages"] = b
	out, err := json.Marshal(r)
	if err != nil {
		return raw
	}
	return out
}
