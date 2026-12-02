//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Starting with the computer on Linux (0.29.0): the autostart entry and the
// menu entry point at this program, quoted; turning it off removes it; the
// entry follows the program when it moves; a translocated macOS app refuses.
func TestAutostartUnix(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the files are Linux's")
	}
	home := t.TempDir()
	oldHome, oldExe := homeDir, exePath
	defer func() { homeDir, exePath = oldHome, oldExe }()
	homeDir = func() (string, error) { return home, nil }
	t.Setenv("XDG_CONFIG_HOME", "")
	exePath = "/opt/moja moba/moba-linux-x64"
	if autostartEnabled() {
		t.Fatal("on before it was turned on")
	}
	if err := setAutostart(true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(home, ".config", "autostart", "moba.desktop"))
	if err != nil || !strings.Contains(string(b), `Exec="/opt/moja moba/moba-linux-x64" --tray`) || !autostartEnabled() {
		t.Fatalf("autostart entry: %v %s", err, b)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "applications", "moba.desktop")); err != nil {
		t.Fatal("no menu entry")
	}
	exePath = "/home/x/moba-linux-x64"
	refreshAutostart()
	if b, _ := os.ReadFile(autostartFile()); !strings.Contains(string(b), `Exec="/home/x/moba-linux-x64" --tray`) {
		t.Fatalf("the entry did not follow the program: %s", b)
	}
	if err := setAutostart(false); err != nil || autostartEnabled() {
		t.Fatal("still on after turning it off")
	}
	exePath = "/private/var/folders/x/AppTranslocation/ABC/d/Moba.app/Contents/MacOS/moba"
	if err := setAutostart(true); err == nil {
		t.Fatal("a translocated app was set to start with the computer")
	}
	if u := linuxServiceUnit("/opt/moba $x"); !strings.Contains(u, `ExecStart="/opt/moba $$x" --tray`) || !strings.Contains(u, "WantedBy=default.target") {
		t.Fatalf("systemd unit: %s", u)
	}
}
