package main

import (
	"math"
	"sync"
)

// Splash: while Moba starts (double-click), a large animated Moba mark sits
// in the middle of the screen instead of the busy mouse pointer. The drawing
// is plain Go; the window is Windows-only (splash_windows.go).
//
// Animation: a light ring turns around the badge, and from the hub small
// lights run out to the five computers, which glow when a light arrives —
// the gateway handing the site to the neighbours.

const splashUnits = 40.0 // drawing space: the 32-unit badge in the middle, ring around it

var (
	splashBaseMu sync.Mutex
	splashBase   = map[int][]uint32{}
)

// splashBadge is the static mark, sz×sz, cached per size.
func splashBadge(sz int) []uint32 {
	splashBaseMu.Lock()
	defer splashBaseMu.Unlock()
	if b, ok := splashBase[sz]; ok {
		return b
	}
	inner := int(math.Round(float64(sz) * 32 / splashUnits))
	ss := 4
	if inner >= 96 {
		ss = 2 // big enough to be smooth with fewer samples, and four times faster
	}
	px := iconPixelsSS(inner, ss)
	out := make([]uint32, sz*sz)
	// a dark round plate under everything, so the ring shows on any desktop
	k := float64(sz) / splashUnits
	drawDisc(out, sz, k, splashUnits/2, splashUnits/2, 19.4, 10, 18, 44, 0.97)
	off := (sz - inner) / 2
	for y := 0; y < inner; y++ {
		for x := 0; x < inner; x++ {
			p := px[y*inner+x]
			a := float64(p>>24) / 255
			if a == 0 {
				continue
			}
			blend(&out[(y+off)*sz+x+off], float64(p>>16&255)/a, float64(p>>8&255)/a, float64(p&255)/a, a)
		}
	}
	splashBase[sz] = out
	return out
}

// blend paints colour (r,g,b) with coverage a (0..1) over a premultiplied pixel.
func blend(p *uint32, r, g, b, a float64) {
	if a <= 0 {
		return
	}
	if a > 1 {
		a = 1
	}
	da := float64(*p>>24) / 255
	dr, dg, db := float64(*p>>16&255), float64(*p>>8&255), float64(*p&255)
	na := a + da*(1-a)
	nr, ng, nb := r*a+dr*(1-a), g*a+dg*(1-a), b*a+db*(1-a)
	*p = uint32(na*255+.5)<<24 | uint32(nr+.5)<<16 | uint32(ng+.5)<<8 | uint32(nb+.5)
}

func clamp01(x float64) float64 { return math.Max(0, math.Min(1, x)) }

// splashFrame draws the frame at time t (seconds) as sz×sz premultiplied ARGB,
// with every pixel multiplied by fade (0..1).
func splashFrame(sz int, t, fade float64) []uint32 {
	base := splashBadge(sz)
	px := make([]uint32, len(base))
	copy(px, base)
	k := float64(sz) / splashUnits // pixels per unit
	c := splashUnits / 2           // centre in units
	unit := func(x, y int) (float64, float64) { return (float64(x) + .5) / k, (float64(y) + .5) / k }
	// map a point of the 32-unit mark to this drawing space
	mark := func(p [2]float64) (float64, float64) { return p[0] - 16 + c, p[1] - 16 + c }

	// 1. the turning ring
	const ringR, ringW = 17.75, 0.6
	head := math.Mod(t*300, 360) // degrees per second
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			ux, uy := unit(x, y)
			d := math.Hypot(ux-c, uy-c)
			cov := clamp01(0.5 - (math.Abs(d-ringR)-ringW)*k)
			if cov == 0 {
				continue
			}
			ang := math.Atan2(uy-c, ux-c) * 180 / math.Pi
			behind := math.Mod(head-ang+720, 360) // 0 at the head, growing along the tail
			const tail = 140.0
			if behind > tail {
				blend(&px[y*sz+x], 111, 160, 240, cov*0.18) // faint full track
				continue
			}
			a := 1 - behind/tail
			blend(&px[y*sz+x], 111+144*a, 160+95*a, 240+15*a, cov*(0.25+0.75*a))
		}
	}

	// 2. lights running from the hub to the five computers, one after another
	const period = 1.8
	for i, n := range markNodes {
		ph := math.Mod(t/period-float64(i)*0.2+10, 1) // 0..1
		nx, ny := mark(n)
		hx, hy := c, c
		// glow of the computer, strongest just after the light arrives
		g := 0.0
		if ph > 0.55 {
			g = math.Sin((ph - 0.55) / 0.45 * math.Pi)
		}
		if g > 0 {
			drawDisc(px, sz, k, nx, ny, 2.7+1.6*g, 255, 255, 255, 0.35*g)
			drawDisc(px, sz, k, nx, ny, 2.7, 255, 255, 255, 0.55*g)
		}
		if ph < 0.6 {
			s := ph / 0.6
			s = s * s * (3 - 2*s) // ease
			lx, ly := hx+(nx-hx)*s, hy+(ny-hy)*s
			alpha := math.Sin(s * math.Pi)
			if s > 0.15 {
				drawDisc(px, sz, k, lx, ly, 1.25, 255, 255, 255, alpha)
			}
		}
	}

	// 3. the hub breathes
	b := 0.5 + 0.5*math.Sin(t*2*math.Pi/period)
	drawDisc(px, sz, k, c, c, 2.9, 31+40*b, 111+50*b, 229+20*b, 1)

	if fade < 1 {
		for i, p := range px {
			a := float64(p>>24) * fade
			r := float64(p>>16&255) * fade
			g := float64(p>>8&255) * fade
			bb := float64(p&255) * fade
			px[i] = uint32(a+.5)<<24 | uint32(r+.5)<<16 | uint32(g+.5)<<8 | uint32(bb+.5)
		}
	}
	return px
}

// drawDisc paints an anti-aliased disc (centre and radius in units).
func drawDisc(px []uint32, sz int, k, cx, cy, r, cr, cg, cb, a float64) {
	x0, x1 := int((cx-r-1)*k), int((cx+r+1)*k)+1
	y0, y1 := int((cy-r-1)*k), int((cy+r+1)*k)+1
	for y := max(y0, 0); y < min(y1, sz); y++ {
		for x := max(x0, 0); x < min(x1, sz); x++ {
			d := math.Hypot((float64(x)+.5)/k-cx, (float64(y)+.5)/k-cy)
			blend(&px[y*sz+x], cr, cg, cb, a*clamp01(0.5-(d-r)*k))
		}
	}
}

// splashClose is set while a splash is shown; the panel calls it when the
// browser has opened it.
var (
	splashMu    sync.Mutex
	splashClose func()
)

func splashDone() {
	splashMu.Lock()
	f := splashClose
	splashClose = nil
	splashMu.Unlock()
	if f != nil {
		f()
	}
}
