package main

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

// Moba.app (0.29.0): the bundle has the program with the executable bit, the
// version in Info.plist, an icon, and refuses a program that is not for macOS.
func TestMacApp(t *testing.T) {
	if _, err := buildMacApp([]byte("MZ\x90\x00windows"), "1.0.0"); err == nil {
		t.Fatal("a Windows program went into Moba.app")
	}
	prog := append([]byte{0xcf, 0xfa, 0xed, 0xfe}, []byte("program")...)
	z, err := buildMacApp(prog, "0.29.0")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*zip.File{}
	for _, f := range zr.File {
		got[f.Name] = f
	}
	read := func(n string) []byte {
		f := got[n]
		if f == nil {
			t.Fatalf("no %s", n)
		}
		rc, _ := f.Open()
		defer rc.Close()
		b, _ := io.ReadAll(rc)
		return b
	}
	if m := got["Moba.app/Contents/MacOS/moba"]; m == nil || m.Mode().Perm() != 0o755 || !bytes.Equal(read(m.Name), prog) {
		t.Fatal("the program in Moba.app is missing, changed or not executable")
	}
	pl := string(read("Moba.app/Contents/Info.plist"))
	for _, want := range []string{"<string>0.29.0</string>", "<key>CFBundleExecutable</key><string>moba</string>", "<key>LSUIElement</key><true/>"} {
		if !strings.Contains(pl, want) {
			t.Fatalf("Info.plist without %s", want)
		}
	}
	if ic := read("Moba.app/Contents/Resources/moba.icns"); len(ic) < 1000 || string(ic[:4]) != "icns" || !bytes.Contains(ic, []byte("ic10")) {
		t.Fatal("the icon is not an icns file")
	}
}
