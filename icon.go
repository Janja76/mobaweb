package main

import "math"

// The Moba mark: a small network — a hub in the middle, five computers around
// it, joined like a web. The same drawing is used for the tray icon (here, as
// pixels) and for the logo on the website and in the panel (as SVG).

var markNodes = func() [5][2]float64 {
	var p [5][2]float64
	for i := range p {
		a := (-90 + 72*float64(i)) * math.Pi / 180
		p[i] = [2]float64{16 + 10.2*math.Cos(a), 16 + 10.2*math.Sin(a)}
	}
	return p
}()

func segDist(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

// iconPixels draws the mark as sz×sz ARGB pixels (premultiplied), anti-aliased.
func iconPixels(sz int) []uint32 { return iconPixelsSS(sz, 4) }

// iconPixelsSS: the same with ss×ss samples per pixel (fewer is faster; large
// sizes need fewer for the same smoothness).
func iconPixelsSS(sz, ss int) []uint32 {
	px := make([]uint32, sz*sz)
	k := 32 / float64(sz)
	type rgb struct{ r, g, b float64 }
	bg, line, node, hub := rgb{15, 26, 60}, rgb{111, 160, 240}, rgb{159, 198, 255}, rgb{255, 255, 255}
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx, fy := (float64(x)+(float64(sx)+.5)/float64(ss))*k, (float64(y)+(float64(sy)+.5)/float64(ss))*k
					if math.Hypot(fx-16, fy-16) > 15.6 {
						continue // outside the round badge: transparent
					}
					c := bg
					for i := range markNodes {
						n, m := markNodes[i], markNodes[(i+1)%5]
						if segDist(fx, fy, 16, 16, n[0], n[1]) < 0.85 || segDist(fx, fy, n[0], n[1], m[0], m[1]) < 0.6 {
							c = line
						}
					}
					for _, n := range markNodes {
						if math.Hypot(fx-n[0], fy-n[1]) < 2.7 {
							c = node
						}
					}
					if d := math.Hypot(fx-16, fy-16); d < 4.6 {
						c = hub
						if d < 2.9 {
							c = rgb{31, 111, 229}
						}
					}
					r, g, b, a = r+c.r, g+c.g, b+c.b, a+1
				}
			}
			n := float64(ss * ss)
			px[y*sz+x] = uint32(a/n*255+.5)<<24 | uint32(r/n+.5)<<16 | uint32(g/n+.5)<<8 | uint32(b/n+.5)
		}
	}
	return px
}
