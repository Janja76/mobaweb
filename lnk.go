package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"strings"
	"unicode/utf16"
)

// A Windows shortcut (.lnk, MS-SHLLINK) written without the shell: the target
// as a local path (LinkInfo, ANSI and Unicode), a working folder, a name and
// the icon from the program itself. Setup uses it when PowerShell cannot make
// the shortcut (blocked by a policy on school and office computers).

const (
	lnkHasLinkInfo   = 0x02
	lnkHasName       = 0x04
	lnkHasWorkingDir = 0x10
	lnkHasIcon       = 0x40
	lnkIsUnicode     = 0x80
)

var lnkCLSID = []byte{0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}

func utf16z(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, 2*len(u)+2)
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return append(b, 0, 0)
}

func ansiz(s string) []byte {
	b := make([]byte, 0, len(s)+1)
	for _, r := range s {
		if r < 0x80 {
			b = append(b, byte(r)) // #nosec G115 -- r < 0x80
		} else {
			b = append(b, '?') // the Unicode path below is the one Windows uses
		}
	}
	return append(b, 0)
}

// shellLink builds the bytes of a shortcut to target.
func shellLink(target, workDir, name string, size uint32) []byte {
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	// header (76 bytes)
	le(uint32(0x4C))
	b.Write(lnkCLSID)
	le(uint32(lnkHasLinkInfo | lnkHasName | lnkHasWorkingDir | lnkHasIcon | lnkIsUnicode))
	le(uint32(0x20))               // FILE_ATTRIBUTE_ARCHIVE
	b.Write(make([]byte, 24))      // creation, access, write time
	le(size)                       // file size
	le(int32(0))                   // icon index
	le(uint32(1))                  // SW_SHOWNORMAL
	b.Write(make([]byte, 2+2+4+4)) // hotkey, reserved
	// LinkInfo with a volume (fixed disk) and the local path, ANSI and Unicode
	volume := []byte{}
	volume = binary.LittleEndian.AppendUint32(volume, 17) // VolumeIDSize
	volume = binary.LittleEndian.AppendUint32(volume, 3)  // DRIVE_FIXED
	volume = binary.LittleEndian.AppendUint32(volume, 0)  // serial number
	volume = binary.LittleEndian.AppendUint32(volume, 16) // label offset
	volume = append(volume, 0)                            // empty label
	const hdr = 0x24
	pathA, suffA := ansiz(target), []byte{0}
	pathU, suffU := utf16z(target), []byte{0, 0}
	offVol := uint32(hdr)
	offPathA := offVol + uint32(len(volume))  // #nosec G115 -- delovi su putanje, daleko ispod 4 GB
	offSuffA := offPathA + uint32(len(pathA)) // #nosec G115 -- delovi su putanje, daleko ispod 4 GB
	offPathU := offSuffA + uint32(len(suffA)) // #nosec G115 -- delovi su putanje, daleko ispod 4 GB
	offSuffU := offPathU + uint32(len(pathU)) // #nosec G115 -- delovi su putanje, daleko ispod 4 GB
	total := offSuffU + uint32(len(suffU))    // #nosec G115 -- delovi su putanje, daleko ispod 4 GB
	for _, v := range []uint32{total, hdr, 1, offVol, offPathA, 0, offSuffA, offPathU, offSuffU} {
		le(v)
	}
	b.Write(volume)
	b.Write(pathA)
	b.Write(suffA)
	b.Write(pathU)
	b.Write(suffU)
	// StringData: name, working folder, icon (counted UTF-16, no terminator)
	for _, s := range []string{name, workDir, target} {
		u := utf16.Encode([]rune(s))
		le(uint16(len(u))) // #nosec G115 -- ime, folder i putanja, kraći od 32767 znakova
		for _, c := range u {
			le(c)
		}
	}
	le(uint32(0)) // no extra data blocks
	return b.Bytes()
}

func writeShellLink(path, target, workDir, name string) error {
	var size uint32
	if fi, err := os.Stat(target); err == nil && fi.Size() < 1<<32 {
		size = uint32(fi.Size()) // #nosec G115 -- proveren je opseg iznad
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, shellLink(target, workDir, name, size), 0o644); err != nil { // #nosec G306 -- prečica, kao što ih pravi i Windows
		return err
	}
	return os.Rename(tmp, path)
}

// shellLinkTarget reads back the Unicode target path of a shortcut (self-test).
func shellLinkTarget(b []byte) (string, error) {
	if len(b) < 76+0x24 || binary.LittleEndian.Uint32(b) != 0x4C || !bytes.Equal(b[4:20], lnkCLSID) {
		return "", errors.New("nije prečica")
	}
	flags := binary.LittleEndian.Uint32(b[20:])
	if flags&lnkHasLinkInfo == 0 || flags&0x01 != 0 {
		return "", errors.New("prečica bez LinkInfo")
	}
	li := b[76:]
	size := binary.LittleEndian.Uint32(li)
	if int(size) > len(li) || binary.LittleEndian.Uint32(li[4:]) < 0x24 {
		return "", errors.New("oštećen LinkInfo")
	}
	off := binary.LittleEndian.Uint32(li[28:])
	var u []uint16
	for i := int(off); i+1 < int(size); i += 2 {
		c := binary.LittleEndian.Uint16(li[i:])
		if c == 0 {
			return strings.TrimSpace(string(utf16.Decode(u))), nil
		}
		u = append(u, c)
	}
	return "", errors.New("putanja bez kraja")
}
