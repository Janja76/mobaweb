package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Differences between two published versions (0.30.0): which files were
// added, changed and deleted between any two kept versions, and for a text
// file the changed lines with a little context around them.

const (
	diffMaxBytes   = 1 << 20 // a bigger file is only compared as a whole
	diffMaxLines   = 20000
	diffMaxEdits   = 3000 // more changed lines than this: "too many changes to show"
	diffContext    = 3
	diffMaxOutRows = 4000
)

// DiffLine: one row of a file's differences. Op: " " the same, "+" added,
// "-" deleted, "…" lines without changes left out. A and B are line numbers
// (from 1) in the older and the newer version.
type DiffLine struct {
	Op string `json:"op"`
	A  int    `json:"a,omitempty"`
	B  int    `json:"b,omitempty"`
	T  string `json:"t,omitempty"`
}

type FileDiff struct {
	File    string     `json:"file"`
	Kind    string     `json:"kind"` // tekst, binarni, prevelik, isti
	SizeA   int64      `json:"size_a"`
	SizeB   int64      `json:"size_b"`
	InA     bool       `json:"in_a"`
	InB     bool       `json:"in_b"`
	Added   int        `json:"added"`
	Removed int        `json:"removed"`
	Lines   []DiffLine `json:"lines"`
}

func (h *History) findLocked(v int64) *HistVersion {
	for i := range h.list {
		if h.list[i].Version == v {
			return &h.list[i]
		}
	}
	return nil
}

// Compare: what changed from version a to version b (a = 0: from nothing).
func (h *History) Compare(a, b int64) (HistChange, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	va, vb := h.findLocked(a), h.findLocked(b)
	if vb == nil || (a != 0 && va == nil) {
		return HistChange{}, errors.New(tr("ta verzija više nije sačuvana", "that version is no longer kept"))
	}
	var fa map[string]string
	if va != nil {
		fa = va.Files
	}
	return diffVersions(fa, vb.Files), nil
}

func (h *History) blobLocked(hs string) ([]byte, error) {
	if len(hs) != 64 || strings.Trim(hs, "0123456789abcdef") != "" {
		return nil, errors.New("loš otisak")
	}
	return os.ReadFile(filepath.Join(h.dir, "blobs", hs))
}

// DiffFile: the differences of one file between versions a and b.
func (h *History) DiffFile(a, b int64, rel string) (FileDiff, error) {
	h.mu.Lock()
	va, vb := h.findLocked(a), h.findLocked(b)
	if vb == nil || (a != 0 && va == nil) || !validPath(rel) {
		h.mu.Unlock()
		return FileDiff{}, errors.New(tr("ta verzija više nije sačuvana", "that version is no longer kept"))
	}
	d := FileDiff{File: rel, Lines: []DiffLine{}}
	var ba, bb []byte
	var err error
	if va != nil {
		if hs, ok := va.Files[rel]; ok {
			d.InA = true
			if ba, err = h.blobLocked(hs); err != nil {
				h.mu.Unlock()
				return d, errors.New(tr("sačuvana verzija je oštećena", "the kept version is damaged"))
			}
		}
	}
	if hs, ok := vb.Files[rel]; ok {
		d.InB = true
		if bb, err = h.blobLocked(hs); err != nil {
			h.mu.Unlock()
			return d, errors.New(tr("sačuvana verzija je oštećena", "the kept version is damaged"))
		}
	}
	h.mu.Unlock()
	if !d.InA && !d.InB {
		return d, errors.New(tr("tog fajla nema ni u jednoj od ove dve verzije", "that file is in neither version"))
	}
	d.SizeA, d.SizeB = int64(len(ba)), int64(len(bb))
	switch {
	case d.InA && d.InB && bytes.Equal(ba, bb):
		d.Kind = "isti"
	case !isText(ba) || !isText(bb):
		d.Kind = "binarni"
	case len(ba) > diffMaxBytes || len(bb) > diffMaxBytes:
		d.Kind = "prevelik"
	default:
		d.Kind = "tekst"
		la, lb := splitLines(ba), splitLines(bb)
		if len(la) > diffMaxLines || len(lb) > diffMaxLines {
			d.Kind = "prevelik"
			break
		}
		ops, ok := lineDiff(la, lb, diffMaxEdits)
		if !ok {
			d.Kind = "prevelik"
			break
		}
		d.Lines, d.Added, d.Removed = diffRows(ops, la, lb)
	}
	return d, nil
}

// isText: UTF-8 without NUL bytes (an empty file is text).
func isText(b []byte) bool {
	return utf8.Valid(b) && bytes.IndexByte(b, 0) < 0
}

func splitLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}

// diffOp: a run of lines: kept ('='), deleted from a ('-') or added from b ('+').
type diffOp struct {
	kind byte
	a, b int // where the run starts in a and in b
	n    int
}

// lineDiff: the shortest edit script from a to b (Myers), as runs of lines.
// ok is false when more than maxEdits lines differ.
func lineDiff(a, b []string, maxEdits int) ([]diffOp, bool) {
	// the same lines at the start and the end are not searched
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	var ops []diffOp
	add := func(k byte, ia, ib, n int) {
		if n == 0 {
			return
		}
		if l := len(ops); l > 0 && ops[l-1].kind == k {
			ops[l-1].n += n
			return
		}
		ops = append(ops, diffOp{k, ia, ib, n})
	}
	add('=', 0, 0, pre)
	mid, ok := myers(ma, mb, maxEdits)
	if !ok {
		return nil, false
	}
	for _, o := range mid {
		add(o.kind, o.a+pre, o.b+pre, o.n)
	}
	add('=', len(a)-suf, len(b)-suf, suf)
	return ops, true
}

func myers(a, b []string, maxEdits int) ([]diffOp, bool) {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil, true
	}
	if n == 0 {
		return []diffOp{{'+', 0, 0, m}}, m <= maxEdits
	}
	if m == 0 {
		return []diffOp{{'-', 0, 0, n}}, n <= maxEdits
	}
	limit := min(n+m, maxEdits)
	off := limit + 1
	v := make([]int, 2*limit+3)
	var trace [][]int
	found := -1
	for d := 0; d <= limit; d++ {
		trace = append(trace, append([]int(nil), v...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				found = d
				break
			}
		}
		if found >= 0 {
			break
		}
	}
	if found < 0 {
		return nil, false
	}
	// walk back from the end
	type step struct {
		kind byte
		a, b int
	}
	var steps []step
	x, y := n, m
	for d := found; d > 0; d-- {
		vp := trace[d]
		k := x - y
		var pk int
		if k == -d || (k != d && vp[off+k-1] < vp[off+k+1]) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := vp[off+pk]
		py := px - pk
		for x > px && y > py {
			x--
			y--
			steps = append(steps, step{'=', x, y})
		}
		if x == px {
			y--
			steps = append(steps, step{'+', x, y})
		} else {
			x--
			steps = append(steps, step{'-', x, y})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		steps = append(steps, step{'=', x, y})
	}
	var ops []diffOp
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if l := len(ops); l > 0 && ops[l-1].kind == s.kind {
			ops[l-1].n++
			continue
		}
		ops = append(ops, diffOp{s.kind, s.a, s.b, 1})
	}
	return ops, true
}

// diffRows: the rows to show, with diffContext unchanged lines around each change.
func diffRows(ops []diffOp, a, b []string) (rows []DiffLine, added, removed int) {
	rows = []DiffLine{}
	for i, o := range ops {
		switch o.kind {
		case '-':
			removed += o.n
			for j := 0; j < o.n; j++ {
				rows = append(rows, DiffLine{Op: "-", A: o.a + j + 1, T: a[o.a+j]})
			}
		case '+':
			added += o.n
			for j := 0; j < o.n; j++ {
				rows = append(rows, DiffLine{Op: "+", B: o.b + j + 1, T: b[o.b+j]})
			}
		default:
			head := diffContext // after the change before it
			if i == 0 {
				head = 0
			}
			tail := diffContext // before the change after it
			if i == len(ops)-1 {
				tail = 0
			}
			if head+tail >= o.n {
				head, tail = o.n, 0
			}
			for j := 0; j < head; j++ {
				rows = append(rows, DiffLine{Op: " ", A: o.a + j + 1, B: o.b + j + 1, T: a[o.a+j]})
			}
			if head+tail < o.n {
				rows = append(rows, DiffLine{Op: "…"})
			}
			for j := o.n - tail; j < o.n && j >= head; j++ {
				rows = append(rows, DiffLine{Op: " ", A: o.a + j + 1, B: o.b + j + 1, T: a[o.a+j]})
			}
		}
		if len(rows) > diffMaxOutRows {
			rows = append(rows[:diffMaxOutRows], DiffLine{Op: "…"})
			break
		}
	}
	// a file with no changes at all shows nothing; leading "…" alone is dropped
	if len(rows) == 1 && rows[0].Op == "…" {
		rows = rows[:0]
	}
	return rows, added, removed
}
