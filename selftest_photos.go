package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
)

// dataPhotos (0.22.0): a picture for the data is picked from the site folder or
// added from the computer into slike/ under a safe name; what is not a picture,
// or a path outside the site folder, is refused.
func (t *selfTest) dataPhotos() error {
	call := func(method, target string, body any) *httptest.ResponseRecorder {
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		w := httptest.NewRecorder()
		t.owner.apiPhotos(w, httptest.NewRequest(method, target, bytes.NewReader(b)))
		return w
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{200, 30, 30, 255})
	var pb bytes.Buffer
	png.Encode(&pb, img)
	w := call("POST", "/api/slike", map[string]string{"name": "Torta Čokoladna Ž.PNG", "content": base64.StdEncoding.EncodeToString(pb.Bytes())})
	if w.Code != 200 {
		return fmt.Errorf("dodavanje slike: %d %s", w.Code, w.Body.String())
	}
	var r struct{ Path string }
	json.Unmarshal(w.Body.Bytes(), &r)
	if r.Path != "slike/torta-cokoladna-z.png" {
		return fmt.Errorf("ime slike: %q", r.Path)
	}
	defer os.Remove(filepath.Join(t.siteDir(), "slike", "torta-cokoladna-z.png"))
	defer os.Remove(filepath.Join(t.siteDir(), "slike", "torta-cokoladna-z-2.png"))
	if b, err := os.ReadFile(filepath.Join(t.siteDir(), filepath.FromSlash(r.Path))); err != nil || !bytes.Equal(b, pb.Bytes()) {
		return errors.New("slika nije sačuvana u folderu sajta")
	}
	// the same name again: a new name, the first picture stays
	if w := call("POST", "/api/slike", map[string]string{"name": "torta čokoladna ž.png", "content": base64.StdEncoding.EncodeToString(pb.Bytes())}); !strings.Contains(w.Body.String(), "slike/torta-cokoladna-z-2.png") {
		return fmt.Errorf("isto ime: %s", w.Body.String())
	}
	// not a picture, or a picture under another kind's name
	if w := call("POST", "/api/slike", map[string]string{"name": "x.png", "content": base64.StdEncoding.EncodeToString([]byte("<script>alert(1)</script>"))}); w.Code != http.StatusBadRequest {
		return fmt.Errorf("tekst kao slika: %d", w.Code)
	}
	if w := call("POST", "/api/slike", map[string]string{"name": "x.html", "content": base64.StdEncoding.EncodeToString(pb.Bytes())}); w.Code != http.StatusBadRequest {
		return fmt.Errorf("slika sa imenom .html: %d", w.Code)
	}
	// the list has it; the preview serves it, but nothing outside the site folder
	w = call("GET", "/api/slike", nil)
	if !strings.Contains(w.Body.String(), `"slike/torta-cokoladna-z.png"`) {
		return fmt.Errorf("spisak slika: %s", w.Body.String())
	}
	if w := call("GET", "/api/slike?f=slike/torta-cokoladna-z.png", nil); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), pb.Bytes()) {
		return fmt.Errorf("pregled slike: %d", w.Code)
	}
	outside := filepath.Join(filepath.Dir(t.siteDir()), "van-sajta.png") // a real picture next to the site folder
	os.WriteFile(outside, pb.Bytes(), 0o600)
	defer os.Remove(outside)
	for _, bad := range []string{"../van-sajta.png", "slike/../../van-sajta.png", "../moba.json", "../../etc/passwd.png", "/etc/hosts.png", "index.html"} {
		if w := call("GET", "/api/slike?f="+bad, nil); w.Code == 200 {
			return fmt.Errorf("pregled je dao fajl van slika sajta: %s", bad)
		}
	}
	return nil
}
