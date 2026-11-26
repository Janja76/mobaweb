package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

func testPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := (y*w + x) * 4
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(x/7), uint8(y/2), uint8(x^y), 255 // #nosec G115 -- probna slika, vrednosti su namerno odsečene na bajt
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func testJPEG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = uint8(i / 13)
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
	return buf.Bytes()
}

// smallTurned: a small (not otherwise optimized) 1000×600 JPEG with EXIF "turn
// 90°": shown 600×1000, red corner top-left in the file → top-right on screen.
func smallTurned() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 1000, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 1000; x++ {
			o := (y*1000 + x) * 4
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(60+x/10), uint8(60+y/6), 90, 255
			if x < 60 && y < 60 {
				img.Pix[o], img.Pix[o+1], img.Pix[o+2] = 255, 0, 0
			}
		}
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
	b := buf.Bytes()
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	seg := append([]byte("Exif\x00\x00"), tiff...)
	out := append([]byte{}, b[:2]...)
	out = append(out, 0xFF, 0xE1, byte((len(seg)+2)>>8), byte(len(seg)+2)) // #nosec G115 -- probna slika, vrednosti su namerno odsečene na bajt
	out = append(out, seg...)
	return append(out, b[2:]...)
}

// responsiveImg: big pictures shown in <img> get smaller copies and srcset in the
// published copy; the owner's folder stays untouched; nothing when turned off.
func (t *selfTest) responsiveImg() error {
	dir := t.siteDir()
	photo := testPhoto() // 3000×1500, EXIF "turn": published 1000×2000
	files := map[string][]byte{
		"slike/foto.jpg":  photo,
		"slike/sirok.png": testPNG(1600, 400),
		"pozadina.jpg":    testJPEG(1200, 300),
		"slike/mala.jpg":  smallTurned(),
		"galerija.html": []byte(`<!doctype html><title>Galerija</title><meta name="description" content="g">
<style>body{background:url(pozadina.jpg)}</style>
<p><img src="slike/foto.jpg" alt="a"></p>
<p><img src="slike/mala.jpg" alt="m"></p>
<p><img alt="b" src='/slike/sirok.png' /></p>
<p><img src="slike/foto.jpg" srcset="slike/foto.jpg 1x" alt="vec"></p>
<picture><img src="slike/foto.jpg" alt="pic"></picture>
<p><img src="slike/foto.jpg" data-moba="bez-srcset" alt="bez"></p>
<p><img src="https://primer.test/slike/foto.jpg" alt="spolja"></p>
<p><img src="//slike/foto.jpg" alt="spolja2"></p>
`),
		"podfolder/strana.html": []byte(`<!doctype html><title>Strana</title><meta name="description" content="s"><img src="../slike/foto.jpg"/>`),
	}
	for rel, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)               // #nosec G301 -- privremeni folder selftesta
		if err := os.WriteFile(p, b, 0o644); err != nil { // #nosec G306 -- privremeni fajl selftesta
			return err
		}
	}
	defer func() {
		for rel := range files {
			os.Remove(filepath.Join(dir, filepath.FromSlash(rel)))
		}
		os.Remove(filepath.Join(dir, "slike"))
		os.Remove(filepath.Join(dir, "podfolder"))
	}()
	if _, err := t.owner.Publish(dir); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/galerija.html")
	if err := expect(a, err, 200, ""); err != nil {
		return err
	}
	// 0.17.0: images after the first two also load lazily
	want := []string{
		`<img src="slike/foto.jpg" alt="a" srcset="slike/foto.moba-480w.jpg 480w, slike/foto.jpg 1000w">`,
		`<img src="slike/mala.jpg" alt="m" srcset="slike/mala.moba-480w.jpg 480w, slike/mala.jpg 600w">`,
		`<img loading="lazy" alt="b" src='/slike/sirok.png' srcset="/slike/sirok.moba-480w.png 480w, /slike/sirok.moba-960w.png 960w, /slike/sirok.png 1600w" />`,
		`<img loading="lazy" src="slike/foto.jpg" srcset="slike/foto.jpg 1x" alt="vec">`,
		`<picture><img loading="lazy" src="slike/foto.jpg" alt="pic"></picture>`,
		`<img loading="lazy" src="slike/foto.jpg" data-moba="bez-srcset" alt="bez">`,
		`<img loading="lazy" src="https://primer.test/slike/foto.jpg" alt="spolja">`,
		`<img loading="lazy" src="//slike/foto.jpg" alt="spolja2">`,
	}
	for _, w := range want {
		if !strings.Contains(a.body, w) {
			return fmt.Errorf("na objavljenoj strani nema %s\n%s", w, a.body)
		}
	}
	a, err = t.page(t.site(), "/podfolder/strana.html")
	if err := expect(a, err, 200, `<img src="../slike/foto.jpg" srcset="../slike/foto.moba-480w.jpg 480w, ../slike/foto.jpg 1000w"/>`); err != nil {
		return fmt.Errorf("strana u podfolderu: %v", err)
	}
	// The copies are served, of the right size and turned the right way.
	v, err := t.page(t.site(), "/slike/foto.moba-480w.jpg")
	if err := expect(v, err, 200, ""); err != nil {
		return err
	}
	img, err := jpeg.Decode(strings.NewReader(v.body))
	if err != nil {
		return fmt.Errorf("manja kopija nije ispravan JPEG: %v", err)
	}
	if r := img.Bounds(); r.Dx() != 480 || r.Dy() != 960 {
		return fmt.Errorf("manja kopija je %d×%d, a treba 480×960", r.Dx(), r.Dy())
	}
	if rr, gg, _, _ := img.At(img.Bounds().Dx()-5, 5).RGBA(); rr>>8 < 120 || gg>>8 > 120 {
		return errors.New("manja kopija nije okrenuta kako treba")
	}
	// A small photo with EXIF turn (not otherwise optimized): its copy is turned too.
	if len(files["slike/mala.jpg"]) >= imgMinBytes {
		return errors.New("probna mala slika nije mala")
	}
	v, err = t.page(t.site(), "/slike/mala.moba-480w.jpg")
	if err := expect(v, err, 200, ""); err != nil {
		return err
	}
	if img, err = jpeg.Decode(strings.NewReader(v.body)); err != nil {
		return err
	}
	if r := img.Bounds(); r.Dx() != 480 || r.Dy() != 800 {
		return fmt.Errorf("kopija okrenute male slike je %d×%d, a treba 480×800", r.Dx(), r.Dy())
	}
	if rr, gg, _, _ := img.At(img.Bounds().Dx()-5, 5).RGBA(); rr>>8 < 200 || gg>>8 > 80 {
		return errors.New("kopija male slike nije okrenuta kako treba")
	}
	v, err = t.page(t.site(), "/slike/sirok.moba-960w.png")
	if err := expect(v, err, 200, ""); err != nil {
		return err
	}
	if cfg, _, err := image.DecodeConfig(strings.NewReader(v.body)); err != nil || cfg.Width != 960 || cfg.Height != 240 {
		return fmt.Errorf("PNG kopija nije 960×240 (%v)", err)
	}
	for _, miss := range []string{"/slike/sirok.moba-1440w.png", "/slike/foto.moba-960w.jpg", "/pozadina.moba-480w.jpg"} {
		v, err = t.page(t.site(), miss)
		if err == nil && v.code == 200 {
			return fmt.Errorf("%s ne treba da postoji (manja kopija mora biti stvarno manja i samo za <img>)", miss)
		}
	}
	// The owner's folder: no copies, pages as written.
	if _, err := os.Stat(filepath.Join(dir, "slike", "foto.moba-480w.jpg")); err == nil {
		return errors.New("manja kopija je upisana u folder vlasnika")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "galerija.html")); !bytes.Equal(b, files["galerija.html"]) { // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
		return errors.New("strana u folderu vlasnika je izmenjena")
	}
	// Turned off: no srcset, no copies.
	t.owner.mu.Lock()
	t.owner.settings.NoOptimizeImages = true
	t.owner.mu.Unlock()
	defer func() {
		t.owner.mu.Lock()
		t.owner.settings.NoOptimizeImages = false
		t.owner.mu.Unlock()
	}()
	if _, err := t.owner.Publish(dir); err != nil {
		return err
	}
	a, err = t.page(t.site(), "/galerija.html")
	if err := expect(a, err, 200, ""); err != nil {
		return err
	}
	if a.body != string(lazyImages(files["galerija.html"])) { // 0.17.0: lazy loading stays
		return errors.New("optimizacija je isključena, a strana je ipak dobila srcset")
	}
	if v, err := t.page(t.site(), "/slike/foto.moba-480w.jpg"); err == nil && v.code == 200 {
		return errors.New("optimizacija je isključena, a manja kopija se i dalje objavljuje")
	}
	return nil
}
