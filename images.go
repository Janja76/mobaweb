package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Image optimization: when the owner turns it on, large JPEG and PNG images
// are made smaller in the copy that is published (at most 2000 px on the
// longer side, JPEG quality 82, PNG with the best compression). The files in
// the owner's folder are never changed. A result is kept only when it is at
// least 10 % smaller. Photos from phones are turned the right way first
// (EXIF orientation) and lose their EXIF data, including the GPS position.
// Results are cached by content, so publishing again costs nothing.

const (
	imgMaxSide  = 2000
	imgMinBytes = 150 << 10
	imgQuality  = 82
	imgVersion  = "1" // part of the cache key: change when the method changes
)

// pubTransform: what Moba changes in the published copy (never the owner's files).
// each runs per file; all runs once on the whole site and may add files
// (budget: bytes it may still add within the size limit).
type pubTransform struct {
	each func(rel string, b []byte) []byte
	all  func(contents map[string][]byte, budget int64)
}

// publishTransform: what Moba changes in the published copy of each file.
func (n *Node) publishTransform() *pubTransform {
	forms := n.formTransform()
	n.mu.Lock()
	opt := !n.settings.NoOptimizeImages
	biz := n.settings.SEOBiz
	n.mu.Unlock()
	base := n.seoBase()
	cache := filepath.Join(n.dataDir, "imgcache")
	t := &pubTransform{each: func(rel string, b []byte) []byte {
		if forms != nil {
			b = forms(rel, b)
		}
		b = seoInject(rel, b, biz, base) // 0.16.0: Open Graph, and the business on the home page
		if opt {
			b = optimizeImageCached(cache, rel, b)
		}
		return b
	}}
	if opt {
		t.all = func(c map[string][]byte, budget int64) { responsiveImages(c, cache, budget) }
	}
	return t
}

func optimizeImageCached(cache, rel string, b []byte) []byte {
	ext := strings.ToLower(path.Ext(rel))
	if (ext != ".jpg" && ext != ".jpeg" && ext != ".png") || len(b) < imgMinBytes {
		return b
	}
	sum := sha256.Sum256(append([]byte(imgVersion+ext), b...))
	key := filepath.Join(cache, hex.EncodeToString(sum[:]))
	if c, err := os.ReadFile(key); err == nil { // #nosec G703 -- putanju pravi Moba iz proverenog imena (validPath, heš ili ID sajta), ne iz zahteva
		if len(c) == 0 { // known: optimizing does not help
			return b
		}
		return c
	}
	out := optimizeImage(ext, b)
	os.MkdirAll(cache, 0o700)
	if out == nil {
		os.WriteFile(key, nil, 0o600) // #nosec G703 -- ime fajla u kešu je SHA-256 heš
		return b
	}
	os.WriteFile(key, out, 0o600) // #nosec G703 -- ime fajla u kešu je SHA-256 heš
	return out
}

// optimizeImage returns the smaller version, or nil when it is not worth it.
func optimizeImage(ext string, b []byte) []byte {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width*cfg.Height > 60_000_000 { // not an image we read, or absurdly large
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	if format == "jpeg" {
		img = applyOrientation(img, jpegOrientation(b))
	}
	if r := img.Bounds(); r.Dx() > imgMaxSide || r.Dy() > imgMaxSide {
		img = shrink(img, imgMaxSide)
	}
	var buf bytes.Buffer
	switch format {
	case "jpeg":
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: imgQuality})
	case "png":
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img)
	default:
		return nil
	}
	if err != nil || buf.Len() > len(b)*9/10 {
		return nil
	}
	return buf.Bytes()
}

// jpegOrientation reads the EXIF orientation (1–8) of a JPEG, 1 if none.
func jpegOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(b) {
		if b[i] != 0xFF {
			return 1
		}
		marker := b[i+1]
		if marker == 0xDA || marker == 0xD9 { // image data starts: no EXIF before it
			return 1
		}
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if size < 2 || i+2+size > len(b) {
			return 1
		}
		seg := b[i+4 : i+2+size]
		if marker == 0xE1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return exifOrientation(seg[6:])
		}
		i += 2 + size
	}
	return 1
}

func exifOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	off := int(bo.Uint32(t[4:]))
	if off+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[off:]))
	for k := 0; k < n; k++ {
		e := off + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			v := int(bo.Uint16(t[e+8:]))
			if v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// applyOrientation turns the picture the way the camera meant it.
func applyOrientation(img image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return img
	}
	src := toRGBA(img)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var nx, ny int
			switch o {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			}
			si := y*src.Stride + x*4
			di := ny*dst.Stride + nx*4
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}

func toRGBA(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok && r.Rect.Min == (image.Point{}) {
		return r
	}
	b := img.Bounds()
	r := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(r, r.Bounds(), img, b.Min, draw.Src)
	return r
}

// shrink scales down so the longer side is max, averaging the source pixels
// that fall into each new pixel (good quality for reducing photos).
func shrink(img image.Image, max int) image.Image {
	src := toRGBA(img)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if w >= h {
		dw, dh = max, h*max/w
	} else {
		dw, dh = w*max/h, max
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for dy := 0; dy < dh; dy++ {
		y0, y1 := dy*h/dh, (dy+1)*h/dh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for dx := 0; dx < dw; dx++ {
			x0, x1 := dx*w/dw, (dx+1)*w/dw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, b, a, n uint64
			for y := y0; y < y1; y++ {
				p := y*src.Stride + x0*4
				for x := x0; x < x1; x++ {
					r += uint64(src.Pix[p])
					g += uint64(src.Pix[p+1])
					b += uint64(src.Pix[p+2])
					a += uint64(src.Pix[p+3])
					p += 4
					n++
				}
			}
			d := dy*dst.Stride + dx*4
			dst.Pix[d], dst.Pix[d+1], dst.Pix[d+2], dst.Pix[d+3] = uint8(r/n), uint8(g/n), uint8(b/n), uint8(a/n) // #nosec G115 -- prosek piksela je uvek 0-255
		}
	}
	return dst
}
