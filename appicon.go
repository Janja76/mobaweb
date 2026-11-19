package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// The Moba mark as an application icon: the .ico file (favicon of the panel and
// the admin page) and the Windows resource that gives Moba.exe its icon.

var icoSizes = []int{16, 20, 24, 32, 40, 48, 64, 128, 256}

// iconPNG draws the mark at one size as a PNG.
func iconPNG(sz int) []byte {
	px := iconPixels(sz)
	im := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			c := px[y*sz+x]
			a := uint8(c >> 24)
			if a == 0 {
				continue
			}
			un := func(v uint8) uint8 { // stored premultiplied
				n := int(v) * 255 / int(a)
				if n > 255 {
					n = 255
				}
				return uint8(n)
			}
			im.SetNRGBA(x, y, color.NRGBA{un(uint8(c >> 16)), un(uint8(c >> 8)), un(uint8(c)), a}) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
		}
	}
	var b bytes.Buffer
	png.Encode(&b, im)
	return b.Bytes()
}

func icoImages() [][]byte {
	out := make([][]byte, len(icoSizes))
	for i, s := range icoSizes {
		out[i] = iconPNG(s)
	}
	return out
}

func icoDim(s int) byte {
	if s >= 256 {
		return 0
	}
	return byte(s) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
}

// buildICO: an .ico file with every size, each stored as PNG.
func buildICO(imgs [][]byte) []byte {
	var b bytes.Buffer
	w := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	w(uint16(0))
	w(uint16(1))
	w(uint16(len(imgs))) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
	off := 6 + 16*len(imgs)
	for i, im := range imgs {
		d := icoDim(icoSizes[i])
		b.Write([]byte{d, d, 0, 0})
		w(uint16(1))
		w(uint16(32))
		w(uint32(len(im))) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
		w(uint32(off))     // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
		off += len(im)
	}
	for _, im := range imgs {
		b.Write(im)
	}
	return b.Bytes()
}

var (
	favOnce sync.Once
	favICO  []byte
)

func serveFavicon(w http.ResponseWriter, r *http.Request) {
	favOnce.Do(func() {
		all := icoImages()
		favICO = buildICO([][]byte{all[0], all[3], all[5]}[:3]) // 16, 32, 48
	})
	w.Header().Set("Content-Type", "image/x-icon")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(favICO)
}

// buildSyso writes a COFF object with the icon as Windows resources (RT_ICON +
// RT_GROUP_ICON). Go links any *_windows_amd64.syso file in the package into
// the Windows program, which gives Moba.exe its icon in Explorer and the taskbar.
func buildSyso(imgs [][]byte) []byte {
	const (
		rtIcon      = 3
		rtGroupIcon = 14
		lang        = 0x0409
	)
	n := len(imgs)
	// group icon directory
	var grp bytes.Buffer
	gw := func(v any) { binary.Write(&grp, binary.LittleEndian, v) }
	gw(uint16(0))
	gw(uint16(1))
	gw(uint16(n)) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
	for i, im := range imgs {
		d := icoDim(icoSizes[i])
		grp.Write([]byte{d, d, 0, 0})
		gw(uint16(1))
		gw(uint16(32))
		gw(uint32(len(im))) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
		gw(uint16(i + 1))
	}
	blobs := append(append([][]byte{}, imgs...), grp.Bytes())

	// layout of the .rsrc section: directories, then data entries, then data
	dirSize := func(entries int) int { return 16 + 8*entries }
	root := 0
	iconNames := root + dirSize(2)
	groupNames := iconNames + dirSize(n)
	iconLangs := groupNames + dirSize(1) // n directories, one entry each
	groupLang := iconLangs + n*dirSize(1)
	dataEntries := groupLang + dirSize(1) // n+1 entries of 16 bytes
	dataStart := dataEntries + 16*(n+1)
	align := func(v int) int { return (v + 7) &^ 7 }
	offs := make([]int, len(blobs))
	p := align(dataStart)
	for i, bl := range blobs {
		offs[i] = p
		p = align(p + len(bl))
	}
	sec := make([]byte, p)
	le := binary.LittleEndian
	putDir := func(at, ids int) {
		le.PutUint16(sec[at+14:], uint16(ids)) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
	}
	putEntry := func(at, id, target int, sub bool) {
		le.PutUint32(sec[at:], uint32(id)) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
		v := uint32(target)                // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
		if sub {
			v |= 0x80000000
		}
		le.PutUint32(sec[at+4:], v)
	}
	putDir(root, 2)
	putEntry(root+16, rtIcon, iconNames, true)
	putEntry(root+24, rtGroupIcon, groupNames, true)
	putDir(iconNames, n)
	for i := 0; i < n; i++ {
		ld := iconLangs + i*dirSize(1)
		putEntry(iconNames+16+8*i, i+1, ld, true)
		putDir(ld, 1)
		putEntry(ld+16, lang, dataEntries+16*i, false)
	}
	putDir(groupNames, 1)
	putEntry(groupNames+16, 1, groupLang, true)
	putDir(groupLang, 1)
	putEntry(groupLang+16, lang, dataEntries+16*n, false)
	var relocs []int
	for i, bl := range blobs {
		de := dataEntries + 16*i
		le.PutUint32(sec[de:], uint32(offs[i]))   // #nosec G115 -- RVA (popravlja ga linker), pomeraj unutar male sekcije resursa
		le.PutUint32(sec[de+4:], uint32(len(bl))) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
		relocs = append(relocs, de)
		copy(sec[offs[i]:], bl)
	}

	// COFF file: header, one section header, section data, relocations, symbols
	var f bytes.Buffer
	fw := func(v any) { binary.Write(&f, binary.LittleEndian, v) }
	const hdr, shdr = 20, 40
	secOff := hdr + shdr
	relOff := secOff + len(sec)
	symOff := relOff + 10*len(relocs)
	fw(uint16(0x8664)) // AMD64
	fw(uint16(1))
	fw(uint32(0))
	fw(uint32(symOff)) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
	fw(uint32(1))
	fw(uint16(0))
	fw(uint16(0))
	f.Write([]byte(".rsrc\x00\x00\x00"))
	fw(uint32(0))
	fw(uint32(0))
	fw(uint32(len(sec))) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
	fw(uint32(secOff))
	fw(uint32(relOff)) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
	fw(uint32(0))
	fw(uint16(len(relocs))) // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
	fw(uint16(0))
	fw(uint32(0x40000040)) // initialized data, readable
	f.Write(sec)
	for _, r := range relocs {
		fw(uint32(r))      // #nosec G115 -- ICO/BMP zaglavlje: veličine ikonice su male i poznate (do 256 px)
		fw(uint32(0))      // symbol 0: the section
		fw(uint16(0x0003)) // IMAGE_REL_AMD64_ADDR32NB
	}
	f.Write([]byte(".rsrc\x00\x00\x00"))
	fw(uint32(0))
	fw(uint16(1))
	fw(uint16(0))
	f.Write([]byte{3, 0}) // static, no aux
	fw(uint32(4))         // empty string table
	return f.Bytes()
}

// makeIcons: `moba make-icon -out dir` (used when building a release).
func makeIcons(dir string) error {
	imgs := icoImages()
	if err := os.WriteFile(filepath.Join(dir, "moba.ico"), buildICO(imgs), 0o644); err != nil { // #nosec G306 -- ikonica programa pri pravljenju (go generate), nije tajna
		return err
	}
	return os.WriteFile(filepath.Join(dir, "rsrc_windows_amd64.syso"), buildSyso(imgs), 0o644) // #nosec G306 -- ikonica programa pri pravljenju (go generate), nije tajna
}
