package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Responsive images (0.12.4): with image optimization on, every large JPEG/PNG
// also gets smaller copies (480, 960 and 1440 px wide), and every <img> on the
// site's pages that shows it gets srcset, so a phone downloads a picture of its
// own size instead of the full one. Only the published copy changes; the
// owner's files stay as they are. Copies are cached by content.
//
// (WebP/AVIF: Go's standard library has no encoder for them; a home-made lossy
// WebP encoder would not beat a good JPEG. The sizes are where the savings are.)

var respWidths = []int{480, 960, 1440}

const respVersion = "1"

var variantRe = regexp.MustCompile(`\.moba-\d+w\.(jpe?g|png)$`)

// variantName: img/foto.jpg → img/foto.moba-480w.jpg
func variantName(rel string, w int) string {
	ext := path.Ext(rel)
	return strings.TrimSuffix(rel, ext) + fmt.Sprintf(".moba-%dw", w) + ext
}

type respImage struct {
	width    int
	variants []int // widths made, smallest first
}

// responsiveImages adds the smaller copies to contents and srcset to the pages.
// budget: how many bytes the copies may add in all (the site's size limit).
func responsiveImages(contents map[string][]byte, cache string, budget int64) {
	// only pictures that some page shows in an <img> (not CSS backgrounds…)
	wanted := map[string]bool{}
	for rel, b := range contents {
		if isHTMLRel(rel) {
			eachImg(rel, b, func(_ []int, _, target string) { wanted[target] = true })
		}
	}
	var rels []string
	for rel := range wanted {
		ext := strings.ToLower(path.Ext(rel))
		if _, ok := contents[rel]; ok && (ext == ".jpg" || ext == ".jpeg" || ext == ".png") && !variantRe.MatchString(strings.ToLower(rel)) {
			rels = append(rels, rel)
		}
	}
	sort.Strings(rels)
	imgs := map[string]*respImage{}
	for _, rel := range rels {
		b := contents[rel]
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width < respWidths[0]*5/4 || cfg.Width*cfg.Height > 60_000_000 {
			continue
		}
		if o := jpegOrientation(b); o >= 5 { // shown turned: width is the stored height
			cfg.Width, cfg.Height = cfg.Height, cfg.Width
			if cfg.Width < respWidths[0]*5/4 {
				continue
			}
		}
		ri := &respImage{width: cfg.Width}
		for _, w := range respWidths {
			if w*5/4 > cfg.Width { // a copy must be clearly smaller to be worth a request
				break
			}
			name := variantName(rel, w)
			if _, taken := contents[name]; taken || len(contents) >= maxFilesPerSite {
				continue
			}
			v := variantCached(cache, rel, b, w)
			if v == nil || int64(len(v)) > budget {
				continue
			}
			budget -= int64(len(v))
			contents[name] = v
			ri.variants = append(ri.variants, w)
		}
		if len(ri.variants) > 0 {
			imgs[rel] = ri
		}
	}
	if len(imgs) == 0 {
		return
	}
	for rel, b := range contents {
		if isHTMLRel(rel) {
			if nb, changed := addSrcset(rel, b, imgs); changed {
				contents[rel] = nb
			}
		}
	}
}

// variantCached: the copy of width w (nil when it cannot be made or is not smaller).
func variantCached(cache, rel string, b []byte, w int) []byte {
	sum := sha256.Sum256(append([]byte(fmt.Sprintf("resp%s:%d:%s", respVersion, w, strings.ToLower(path.Ext(rel)))), b...))
	key := filepath.Join(cache, hex.EncodeToString(sum[:]))
	if c, err := os.ReadFile(key); err == nil { // #nosec G304 -- putanja je u folderu podataka ili sajta i proverena je (validPath, heš, ID sajta)
		if len(c) == 0 {
			return nil
		}
		return c
	}
	out := makeVariant(b, w)
	os.MkdirAll(cache, 0o700)
	os.WriteFile(key, out, 0o600) // empty: known not to help
	return out
}

func makeVariant(b []byte, w int) []byte {
	img, format, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	if format == "jpeg" {
		img = applyOrientation(img, jpegOrientation(b))
	}
	r := img.Bounds()
	if r.Dx() <= w {
		return nil
	}
	long := w
	if r.Dy() > r.Dx() {
		long = w * r.Dy() / r.Dx()
	}
	small := shrink(img, long)
	var buf bytes.Buffer
	switch format {
	case "jpeg":
		err = jpeg.Encode(&buf, small, &jpeg.Options{Quality: imgQuality})
	case "png":
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, small)
	default:
		return nil
	}
	if err != nil || buf.Len() >= len(b) {
		return nil
	}
	return buf.Bytes()
}

var (
	imgTagRe   = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	imgSrcRe   = regexp.MustCompile(`(?is)\ssrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	srcsetRe   = regexp.MustCompile(`(?is)\ssrcset\s*=`)
	pictureRe  = regexp.MustCompile(`(?is)<picture\b.*?</picture>`)
	noRespRe   = regexp.MustCompile(`(?is)\sdata-moba\s*=\s*["']?bez-srcset`)
	urlSchemes = []string{"http:", "https:", "//", "data:", "blob:"}
)

func isHTMLRel(rel string) bool {
	ext := strings.ToLower(path.Ext(rel))
	return ext == ".html" || ext == ".htm"
}

// eachImg calls f for every <img> of a page that may get srcset, with the tag's
// position, its src as written and the site file it points to.
// Left alone: tags that already have srcset, images inside <picture>, external
// addresses, addresses with ? or #, and <img … data-moba="bez-srcset">.
func eachImg(page string, b []byte, f func(loc []int, src, target string)) {
	pics := pictureRe.FindAllIndex(b, -1)
	inPicture := func(i int) bool {
		for _, p := range pics {
			if i >= p[0] && i < p[1] {
				return true
			}
		}
		return false
	}
	for _, loc := range imgTagRe.FindAllIndex(b, -1) {
		tag := b[loc[0]:loc[1]]
		if srcsetRe.Match(tag) || noRespRe.Match(tag) || inPicture(loc[0]) {
			continue
		}
		m := imgSrcRe.FindSubmatchIndex(tag)
		if m == nil {
			continue
		}
		var src string
		for g := 2; g <= 6; g += 2 {
			if m[g] >= 0 {
				src = string(tag[m[g]:m[g+1]])
				break
			}
		}
		src = strings.TrimSpace(src)
		if src == "" || strings.ContainsAny(src, "?#&, ") {
			continue
		}
		low := strings.ToLower(src)
		external := false
		for _, s := range urlSchemes {
			external = external || strings.HasPrefix(low, s)
		}
		if external {
			continue
		}
		target := path.Clean(path.Join(path.Dir(page), src))
		if strings.HasPrefix(src, "/") {
			target = path.Clean(strings.TrimPrefix(src, "/"))
		}
		f(loc, src, target)
	}
}

// addSrcset gives srcset to the <img> tags of a page that show an image with copies.
func addSrcset(page string, b []byte, imgs map[string]*respImage) ([]byte, bool) {
	changed := false
	var out bytes.Buffer
	last := 0
	eachImg(page, b, func(loc []int, src, target string) {
		ri := imgs[target]
		if ri == nil {
			return
		}
		tag := b[loc[0]:loc[1]]
		var parts []string
		for _, w := range ri.variants {
			parts = append(parts, fmt.Sprintf("%s %dw", variantName(src, w), w))
		}
		parts = append(parts, fmt.Sprintf("%s %dw", src, ri.width))
		ins := ` srcset="` + strings.Join(parts, ", ") + `"`
		end := len(tag) - 1 // before ">" (or "/>")
		for end > 0 && (tag[end-1] == '/' || tag[end-1] == ' ') {
			end--
		}
		out.Write(b[last:loc[0]])
		out.Write(tag[:end])
		out.WriteString(ins)
		out.Write(tag[end:])
		last = loc[1]
		changed = true
	})
	if !changed {
		return b, false
	}
	out.Write(b[last:])
	return out.Bytes(), true
}
