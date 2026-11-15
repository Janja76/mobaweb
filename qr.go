package main

import (
	"errors"
	"strings"
)

// A small QR code writer, enough for the address an authenticator app scans
// when the second sign-in step is set up: byte mode, version 5 (37×37),
// error correction level L, mask 0. Up to 106 bytes of text.

const qrSize = 37

func qrMatrix(text string) ([][]bool, error) {
	const dataCW, ecCW = 108, 26
	if len(text) > 106 {
		return nil, errors.New("tekst je predugačak za QR kod")
	}
	// bit stream: mode 0100, 8-bit length, the bytes, terminator, padding
	var bits []bool
	put := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, v>>i&1 == 1)
		}
	}
	put(4, 4)
	put(len(text), 8)
	for i := 0; i < len(text); i++ {
		put(int(text[i]), 8)
	}
	for i := 0; i < 4 && len(bits) < dataCW*8; i++ {
		bits = append(bits, false)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	for pad := 0xEC; len(bits) < dataCW*8; pad ^= 0xEC ^ 0x11 {
		put(pad, 8)
	}
	data := make([]byte, dataCW)
	for i, b := range bits {
		if b {
			data[i>>3] |= 0x80 >> (i & 7)
		}
	}
	all := append(data, rsRemainder(data, ecCW)...)

	m := make([][]bool, qrSize)  // dark modules
	fn := make([][]bool, qrSize) // function patterns: never data, never masked
	for i := range m {
		m[i], fn[i] = make([]bool, qrSize), make([]bool, qrSize)
	}
	set := func(x, y int, dark bool) {
		if x >= 0 && x < qrSize && y >= 0 && y < qrSize {
			m[y][x], fn[y][x] = dark, true
		}
	}
	for i := 0; i < qrSize; i++ { // timing
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}
	finder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				d := max(abs(dx), abs(dy))
				set(cx+dx, cy+dy, d != 2 && d != 4)
			}
		}
	}
	finder(3, 3)
	finder(qrSize-4, 3)
	finder(3, qrSize-4)
	for dy := -2; dy <= 2; dy++ { // the one alignment pattern of version 5
		for dx := -2; dx <= 2; dx++ {
			set(30+dx, 30+dy, max(abs(dx), abs(dy)) != 1)
		}
	}
	// format information: level L (01), mask 0 (000)
	f := 1 << 3
	rem := f
	for i := 0; i < 10; i++ {
		rem = rem<<1 ^ (rem>>9)*0x537
	}
	fb := (f<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return fb>>i&1 == 1 }
	for i := 0; i <= 5; i++ {
		set(8, i, bit(i))
	}
	set(8, 7, bit(6))
	set(8, 8, bit(7))
	set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		set(14-i, 8, bit(i))
	}
	for i := 0; i < 8; i++ {
		set(qrSize-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		set(8, qrSize-15+i, bit(i))
	}
	set(8, qrSize-8, true)
	// data, in the zigzag order, then mask 0
	i := 0
	for right := qrSize - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < qrSize; vert++ {
			for j := 0; j < 2; j++ {
				x := right - j
				y := vert
				if (right+1)&2 == 0 {
					y = qrSize - 1 - vert
				}
				if !fn[y][x] && i < len(all)*8 {
					m[y][x] = all[i>>3]>>(7-i&7)&1 == 1
					i++
				}
			}
		}
	}
	for y := 0; y < qrSize; y++ {
		for x := 0; x < qrSize; x++ {
			if !fn[y][x] && (x+y)%2 == 0 {
				m[y][x] = !m[y][x]
			}
		}
	}
	return m, nil
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// Reed–Solomon over GF(2^8), polynomial 0x11D.
func gfMul(x, y byte) byte {
	var z int
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ (z>>7)*0x11D
		z ^= int(y>>i&1) * int(x)
	}
	return byte(z)
}

func rsRemainder(data []byte, degree int) []byte {
	div := make([]byte, degree)
	div[degree-1] = 1
	root := byte(1)
	for i := 0; i < degree; i++ {
		for j := 0; j < degree; j++ {
			div[j] = gfMul(div[j], root)
			if j+1 < degree {
				div[j] ^= div[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	res := make([]byte, degree)
	for _, b := range data {
		f := b ^ res[0]
		copy(res, res[1:])
		res[degree-1] = 0
		for i := range res {
			res[i] ^= gfMul(div[i], f)
		}
	}
	return res
}

// qrSVG draws the code as a picture, with the quiet border around it.
func qrSVG(text string) (string, error) {
	m, err := qrMatrix(text)
	if err != nil {
		return "", err
	}
	var d strings.Builder
	for y, row := range m {
		for x, dark := range row {
			if dark {
				d.WriteString("M")
				d.WriteString(itoa(x + 4))
				d.WriteString(",")
				d.WriteString(itoa(y + 4))
				d.WriteString("h1v1h-1z")
			}
		}
	}
	n := itoa(qrSize + 8)
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ` + n + ` ` + n + `" shape-rendering="crispEdges"><rect width="100%" height="100%" fill="#fff"/><path fill="#000" d="` + d.String() + `"/></svg>`, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}
