package main

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// applying the edit runs to a gives b, whatever the two texts are
func applyOps(t *testing.T, ops []diffOp, a, b []string) []string {
	t.Helper()
	var out []string
	ia, ib := 0, 0
	for _, o := range ops {
		switch o.kind {
		case '=':
			if o.a != ia || o.b != ib {
				t.Fatalf("run out of place: %+v at %d,%d", o, ia, ib)
			}
			for j := 0; j < o.n; j++ {
				if a[ia+j] != b[ib+j] {
					t.Fatalf("kept line differs: %q / %q", a[ia+j], b[ib+j])
				}
			}
			out = append(out, a[ia:ia+o.n]...)
			ia += o.n
			ib += o.n
		case '-':
			ia += o.n
		case '+':
			out = append(out, b[ib:ib+o.n]...)
			ib += o.n
		}
	}
	if ia != len(a) || ib != len(b) {
		t.Fatalf("runs end at %d,%d, want %d,%d", ia, ib, len(a), len(b))
	}
	return out
}

func TestLineDiff(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	words := []string{"a", "b", "c", "d", "<p>", "</p>", ""}
	gen := func(n int) []string {
		s := make([]string, n)
		for i := range s {
			s[i] = words[r.Intn(len(words))]
		}
		return s
	}
	for i := 0; i < 2000; i++ {
		a, b := gen(r.Intn(30)), gen(r.Intn(30))
		ops, ok := lineDiff(a, b, 1000)
		if !ok {
			t.Fatal("small texts are always compared")
		}
		if got := applyOps(t, ops, a, b); strings.Join(got, "\n") != strings.Join(b, "\n") {
			t.Fatalf("%q → %q gives %q", a, b, got)
		}
	}
	// one changed line in a long file: exactly one removed and one added
	a := make([]string, 500)
	for i := range a {
		a[i] = "red " + string(rune('a'+i%26))
	}
	b := append([]string(nil), a...)
	b[250] = "promenjen"
	ops, _ := lineDiff(a, b, 10)
	rows, add, rem := diffRows(ops, a, b)
	if add != 1 || rem != 1 {
		t.Fatalf("added %d removed %d, want 1 and 1", add, rem)
	}
	// 3 lines before, the change, 3 after, and "…" for the rest on both sides
	if len(rows) != 2+2*diffContext+2 || rows[0].Op != "…" || rows[len(rows)-1].Op != "…" {
		t.Fatalf("rows: %+v", rows)
	}
	if rows[1+diffContext].Op != "-" || rows[1+diffContext].A != 251 || rows[2+diffContext].B != 251 {
		t.Fatalf("change at the wrong line: %+v", rows[1+diffContext:3+diffContext])
	}
	// too many changes: refused, not slow
	x, y := make([]string, 5000), make([]string, 5000)
	for i := range x {
		x[i], y[i] = "x"+string(rune(i)), "y"+string(rune(i))
	}
	if _, ok := lineDiff(x, y, 100); ok {
		t.Fatal("5000 changed lines with a limit of 100 must be refused")
	}
}

func TestHistoryDiffFile(t *testing.T) {
	dir := t.TempDir()
	h := openHistory(dir)
	site := filepath.Join(dir, "sajt")
	write := func(rel, body string) {
		p := filepath.Join(site, rel)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte(body), 0o600)
	}
	write("index.html", "<h1>Zdravo</h1>\n<p>Stara cena: 100</p>\n")
	write("slika.png", "\x89PNG\x00\x01")
	write("stara.html", "x\n")
	if err := h.Record(site, 1, 0); err != nil {
		t.Fatal(err)
	}
	write("index.html", "<h1>Zdravo</h1>\r\n<p>Nova cena: 120</p>\r\n")
	write("slika.png", "\x89PNG\x00\x02")
	os.Remove(filepath.Join(site, "stara.html"))
	write("nova.html", "novo\n")
	if err := h.Record(site, 2, 0); err != nil {
		t.Fatal(err)
	}
	c, err := h.Compare(1, 2)
	if err != nil || strings.Join(c.Added, ",") != "nova.html" || strings.Join(c.Removed, ",") != "stara.html" || strings.Join(c.Changed, ",") != "index.html,slika.png" {
		t.Fatalf("compare: %+v %v", c, err)
	}
	d, err := h.DiffFile(1, 2, "index.html")
	if err != nil || d.Kind != "tekst" || d.Added != 1 || d.Removed != 1 {
		t.Fatalf("index.html (CRLF must not count as a change): %+v %v", d, err)
	}
	if d.Lines[0].Op != " " || d.Lines[1].T != "<p>Stara cena: 100</p>" || d.Lines[2].T != "<p>Nova cena: 120</p>" {
		t.Fatalf("lines: %+v", d.Lines)
	}
	if d, _ := h.DiffFile(1, 2, "slika.png"); d.Kind != "binarni" || d.SizeA != 6 {
		t.Fatalf("image: %+v", d)
	}
	if d, _ := h.DiffFile(1, 2, "nova.html"); d.InA || !d.InB || d.Added != 1 || d.Removed != 0 {
		t.Fatalf("new file: %+v", d)
	}
	if d, _ := h.DiffFile(1, 2, "stara.html"); !d.InA || d.InB || d.Removed != 1 {
		t.Fatalf("deleted file: %+v", d)
	}
	if d, _ := h.DiffFile(2, 1, "nova.html"); d.Removed != 1 || d.Added != 0 {
		t.Fatalf("backwards: %+v", d)
	}
	if _, err := h.DiffFile(1, 2, "../moba.key"); err == nil {
		t.Fatal("a path out of the site must be refused")
	}
	if _, err := h.Compare(1, 99); err == nil {
		t.Fatal("a version that is not kept must be refused")
	}
	if c, _ := h.Compare(0, 1); len(c.Added) != 3 {
		t.Fatalf("from nothing: %+v", c)
	}
}

// whatever two texts: the runs rebuild the newer one and stay inside both
func FuzzLineDiff(f *testing.F) {
	f.Add("a\nb\nc", "a\nc\nd")
	f.Add("", "x")
	f.Add("<p>1</p>\n<p>2</p>", "<p>2</p>\n<p>1</p>")
	f.Fuzz(func(t *testing.T, x, y string) {
		a, b := splitLines([]byte(x)), splitLines([]byte(y))
		if len(a) > 400 || len(b) > 400 {
			return
		}
		ops, ok := lineDiff(a, b, 1000)
		if !ok {
			t.Fatal("refused a small diff")
		}
		if got := applyOps(t, ops, a, b); strings.Join(got, "\n") != strings.Join(b, "\n") {
			t.Fatalf("%q → %q", x, y)
		}
		rows, add, rem := diffRows(ops, a, b)
		na, nb := 0, 0
		for _, r := range rows {
			switch r.Op {
			case "+":
				nb++
			case "-":
				na++
			}
		}
		if na != rem || nb != add || len(a)-rem != len(b)-add {
			t.Fatalf("counts: rows -%d +%d, said -%d +%d (%d → %d lines)", na, nb, rem, add, len(a), len(b))
		}
	})
}
