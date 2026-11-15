package main

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Backup of the gateway's own data, downloaded by the operator from the admin
// page: accounts, names, removed sites, counters, messages from the website,
// rules, the admin key and the queued (encrypted) form messages. With ?full=1
// it also holds the copies of all published sites.
//
// Restore on the server:  systemctl stop moba-gateway
//
//	tar -xzf moba-kapija-….tar.gz -C /var/lib/moba
//	chown -R moba:moba /var/lib/moba && systemctl start moba-gateway
func (g *Gateway) adminBackup(w http.ResponseWriter, r *http.Request) {
	full := r.URL.Query().Get("full") == "1"
	g.stats.save()
	g.totals.save()
	name := "moba-kapija-" + time.Now().Format("2006-01-02")
	if full {
		name += "-sa-sajtovima"
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.tar.gz"`)
	w.Header().Set("Cache-Control", "no-store")
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	root := g.dataDir
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if !full && rel == "cache" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".tmp") || !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		hdr := &tar.Header{Name: filepath.ToSlash(rel), Mode: 0o600, Size: info.Size(), ModTime: info.ModTime()}
		if tw.WriteHeader(hdr) != nil {
			return io.ErrClosedPipe
		}
		// a file that grows while we read it would break the archive: copy exactly Size bytes
		if _, err := io.CopyN(tw, f, info.Size()); err != nil {
			return io.ErrClosedPipe
		}
		return nil
	})
	tw.Close()
	gz.Close()
}
