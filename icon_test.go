package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestIconPixels(t *testing.T) {
	const sz = 32
	px := iconPixels(sz)
	if px[0]>>24 != 0 {
		t.Error("corner should be transparent")
	}
	if c := px[16*sz+16]; c>>24 != 255 {
		t.Errorf("centre should be opaque, got %08x", c)
	}
	if out := os.Getenv("MOBA_ICON_PNG"); out != "" {
		const s2 = 128
		p := iconPixels(s2)
		im := image.NewNRGBA(image.Rect(0, 0, s2+40, s2))
		for y := 0; y < s2; y++ {
			for x := 0; x < s2; x++ {
				c := p[y*s2+x]
				a := uint8(c >> 24)
				if a == 0 {
					continue
				}
				f := 255 / float64(a)
				im.Set(x, y, color.NRGBA{uint8(float64(uint8(c>>16)) * f), uint8(float64(uint8(c>>8)) * f), uint8(float64(uint8(c)) * f), a})
			}
		}
		for y := 0; y < sz; y++ {
			for x := 0; x < sz; x++ {
				c := px[y*sz+x]
				if a := uint8(c >> 24); a > 0 {
					f := 255 / float64(a)
					im.Set(s2+4+x, y, color.NRGBA{uint8(float64(uint8(c>>16)) * f), uint8(float64(uint8(c>>8)) * f), uint8(float64(uint8(c)) * f), a})
				}
			}
		}
		f, _ := os.Create(out)
		png.Encode(f, im)
		f.Close()
	}
}
