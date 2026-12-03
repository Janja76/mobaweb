package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Pictures for the data (0.22.0). A field such as "slika" holds the path of a
// picture in the site folder (or a full address). So the owner does not have
// to type it, the panel shows the pictures already in the site folder to pick
// from, and adds a new one from the computer into the folder "slike" (then the
// site is published, as after any change).

var photoExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".avif": true}

const photoMax = 10 << 20

// photoName: a safe file name (Serbian letters to ASCII, the rest to "-").
func photoName(s string) string {
	s = strings.ToLower(filepath.Base(strings.ReplaceAll(s, "\\", "/")))
	r := strings.NewReplacer("š", "s", "đ", "dj", "č", "c", "ć", "c", "ž", "z")
	s = r.Replace(s)
	ext := strings.ToLower(filepath.Ext(s))
	base := strings.TrimSuffix(s, filepath.Ext(s))
	var b strings.Builder
	dash := false
	for _, c := range base {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteRune(c)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 60 {
		out = out[:60]
	}
	if out == "" {
		out = "slika"
	}
	return out + ext
}

// isPhoto: the bytes are a picture of the kind the name says.
func isPhoto(b []byte, ext string) bool {
	if ext == ".avif" {
		return len(b) > 12 && string(b[4:8]) == "ftyp" && strings.HasPrefix(string(b[8:12]), "avi")
	}
	ct := http.DetectContentType(b)
	switch ext {
	case ".jpg", ".jpeg":
		return ct == "image/jpeg"
	case ".png":
		return ct == "image/png"
	case ".webp":
		return ct == "image/webp"
	case ".gif":
		return ct == "image/gif"
	}
	return false
}

func (n *Node) apiPhotos(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	dir := n.settings.SiteDir
	n.mu.Unlock()
	builder := r.URL.Query().Get("g") == "1" // 0.31.0: the pictures of the builder's site (its own folder)
	if builder {
		dir = n.gDir()
		os.MkdirAll(dir, 0o700)
	}
	if dir == "" {
		http.Error(w, tr("prvo izaberi folder sa sajtom (Objava)", "first choose the site folder (Publish)"), http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		if f := r.URL.Query().Get("f"); f != "" { // one picture, for the preview in the panel
			clean := filepath.Clean(filepath.FromSlash(f))
			if !filepath.IsLocal(clean) || !photoExt[strings.ToLower(filepath.Ext(clean))] {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, filepath.Join(dir, clean)) // #nosec G703 -- a local path inside the site folder (filepath.IsLocal), pictures only
			return
		}
		type photo struct {
			Path string `json:"path"`
			KB   int64  `json:"kb"`
		}
		var out []photo
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || len(out) >= 1000 {
				return filepath.SkipDir
			}
			if d.IsDir() {
				if p != dir && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !photoExt[strings.ToLower(filepath.Ext(p))] || strings.Contains(p, ".moba-sm") {
				return nil
			}
			rel, _ := filepath.Rel(dir, p)
			info, _ := d.Info()
			kb := int64(0)
			if info != nil {
				kb = (info.Size() + 1023) / 1024
			}
			out = append(out, photo{Path: filepath.ToSlash(rel), KB: kb})
			return nil
		})
		sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
		writeJSON(w, map[string]any{"photos": out})
	case http.MethodPost:
		var req struct {
			Name    string `json:"name"`
			Content string `json:"content"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, photoMax*4/3+4096)).Decode(&req); err != nil {
			http.Error(w, tr("slika je prevelika (najviše 10 MB) ili oštećena", "the picture is too large (10 MB at most) or damaged"), http.StatusBadRequest)
			return
		}
		b, err := base64.StdEncoding.DecodeString(req.Content)
		name := photoName(req.Name)
		ext := strings.ToLower(filepath.Ext(name))
		if err != nil || len(b) == 0 || len(b) > photoMax || !photoExt[ext] || !isPhoto(b, ext) {
			http.Error(w, tr("to nije slika (JPG, PNG, WebP, GIF ili AVIF, najviše 10 MB)", "that is not a picture (JPG, PNG, WebP, GIF or AVIF, 10 MB at most)"), http.StatusBadRequest)
			return
		}
		rel, err := savePhoto(dir, name, b)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		n.logf("slika za podatke dodata u folder sajta: %s", rel)
		if !builder || n.builderActive() {
			go n.Publish(dir) // the picture must be on the site before an item shows it
		}
		writeJSON(w, map[string]any{"ok": true, "path": rel})
	default:
		http.Error(w, "GET ili POST", http.StatusMethodNotAllowed)
	}
}

// savePhoto: into "slike" in the site folder, under a name not yet taken.
func savePhoto(dir, name string, b []byte) (string, error) {
	sub := filepath.Join(dir, "slike")
	if err := os.MkdirAll(sub, 0o755); err != nil { // #nosec G301 -- a folder of the public site
		return "", errors.New(tr("folder slike ne može da se napravi u folderu sajta", "the folder slike cannot be made in the site folder"))
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		fn := name
		if i > 1 {
			fn = base + "-" + itoa(i) + ext
		}
		p := filepath.Join(sub, fn)
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // #nosec G302 G304 G703 -- a picture of the public site, the name made safe by photoName
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(b)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(p)
			return "", err
		}
		return "slike/" + fn, nil
	}
	return "", errors.New(tr("previše slika sa istim imenom", "too many pictures with the same name"))
}
