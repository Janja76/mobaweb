package main

// Moba.app for macOS (0.29.0): the same program in an application bundle, so
// it opens with a double-click from Finder and lives in Applications. Made at
// release time on any system (`moba napravi-mac-app <program> <izlaz.zip> <verzija>`):
// Info.plist, the program in Contents/MacOS (executable bit kept in the zip),
// the icon (.icns drawn from the Moba mark). LSUIElement: no Dock icon and no
// menu bar; Moba runs in the background and the panel is in the browser.
// The automatic update replaces Contents/MacOS/moba (the same program file).

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"strings"
	"time"
)

func macInfoPlist(v string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Moba</string>
<key>CFBundleDisplayName</key><string>Moba</string>
<key>CFBundleIdentifier</key><string>` + launchLabelMac + `</string>
<key>CFBundleVersion</key><string>` + xmlEscape(v) + `</string>
<key>CFBundleShortVersionString</key><string>` + xmlEscape(v) + `</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleExecutable</key><string>moba</string>
<key>CFBundleIconFile</key><string>moba</string>
<key>LSMinimumSystemVersion</key><string>12.0</string>
<key>LSUIElement</key><true/>
<key>NSHighResolutionCapable</key><true/>
<key>NSHumanReadableCopyright</key><string>Moba · FSL-1.1-ALv2</string>
</dict></plist>
`
}

const launchLabelMac = "net.mobaweb.moba"

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// buildICNS: the Moba mark in the sizes macOS asks for (PNG inside ICNS).
func buildICNS() []byte {
	var body bytes.Buffer
	for _, e := range []struct {
		typ string
		sz  int
	}{{"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024}} {
		png := iconPNG(e.sz)
		body.WriteString(e.typ)
		binary.Write(&body, binary.BigEndian, uint32(8+len(png))) // #nosec G115 -- icon PNG is a few hundred KB
		body.Write(png)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	binary.Write(&out, binary.BigEndian, uint32(8+body.Len())) // #nosec G115 -- four icons, well under 4 GB
	out.Write(body.Bytes())
	return out.Bytes()
}

// buildMacApp: Moba.app in a zip, from a macOS program file.
func buildMacApp(prog []byte, v string) ([]byte, error) {
	if len(prog) < 4 || !(bytes.Equal(prog[:4], []byte{0xcf, 0xfa, 0xed, 0xfe}) || bytes.Equal(prog[:4], []byte{0xca, 0xfe, 0xba, 0xbe})) {
		return nil, errors.New("to nije program za macOS (Mach-O)")
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	when := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) // the same zip from the same program (reproducible)
	add := func(name string, mode os.FileMode, b []byte) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: when}
		h.SetMode(mode)
		if mode.IsDir() {
			h.Method = zip.Store
		}
		w, err := zw.CreateHeader(h)
		if err == nil && b != nil {
			_, err = w.Write(b)
		}
		return err
	}
	for _, d := range []string{"Moba.app/", "Moba.app/Contents/", "Moba.app/Contents/MacOS/", "Moba.app/Contents/Resources/"} {
		if err := add(d, os.ModeDir|0o755, nil); err != nil {
			return nil, err
		}
	}
	for _, f := range []struct {
		name string
		mode os.FileMode
		b    []byte
	}{
		{"Moba.app/Contents/Info.plist", 0o644, []byte(macInfoPlist(v))},
		{"Moba.app/Contents/PkgInfo", 0o644, []byte("APPL????")},
		{"Moba.app/Contents/MacOS/moba", 0o755, prog},
		{"Moba.app/Contents/Resources/moba.icns", 0o644, buildICNS()},
	} {
		if err := add(f.name, f.mode, f.b); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// runMakeMacApp: `moba napravi-mac-app <program> <izlaz.zip> <verzija>` (izdanje.sh).
func runMakeMacApp(args []string) error {
	if len(args) != 3 {
		return errors.New("upotreba: moba napravi-mac-app <program> <izlaz.zip> <verzija>")
	}
	prog, err := os.ReadFile(args[0]) // #nosec G304 -- fajl koji je naveo onaj ko pravi izdanje
	if err != nil {
		return err
	}
	z, err := buildMacApp(prog, args[2])
	if err != nil {
		return err
	}
	return os.WriteFile(args[1], z, 0o644) // #nosec G306 -- javni paket za preuzimanje
}
