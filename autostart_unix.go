//go:build !windows

package main

// Starting with the computer on macOS and Linux (0.29.0), like "Start with
// Windows": a LaunchAgent (macOS) or an XDG autostart entry (Linux desktop)
// that starts this program quietly when the user logs in. On Linux the
// program also gets an entry in the applications menu. A server without a
// desktop uses `moba linux-servis` (a systemd --user unit).

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const launchLabel = launchLabelMac

var homeDir = os.UserHomeDir

func autostartFile() string {
	h, err := homeDir()
	if err != nil {
		return ""
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(h, "Library", "LaunchAgents", launchLabel+".plist")
	}
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = filepath.Join(h, ".config")
	}
	return filepath.Join(cfg, "autostart", "moba.desktop")
}

func autostartEnabled() bool {
	f := autostartFile()
	if f == "" {
		return false
	}
	_, err := os.Stat(f)
	return err == nil
}

// translocated: macOS runs an app straight from Downloads from a hidden,
// read-only copy; it cannot start with the computer or update itself from there.
func translocated(exe string) bool { return strings.Contains(exe, "/AppTranslocation/") }

func xmlEsc(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return r.Replace(s)
}

func desktopEsc(s string) string { // Exec= in a .desktop file: quote and escape
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`).Replace(s) + `"`
}

func autostartContent(exe string) string {
	if runtime.GOOS == "darwin" {
		return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>` + launchLabel + `</string>
<key>ProgramArguments</key><array><string>` + xmlEsc(exe) + `</string><string>--tray</string></array>
<key>RunAtLoad</key><true/>
<key>ProcessType</key><string>Interactive</string>
</dict></plist>
`
	}
	return "[Desktop Entry]\nType=Application\nName=Moba\nComment=" + tr("Sajt sa tvog računara", "Your site from your computer") +
		"\nExec=" + desktopEsc(exe) + " --tray\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
}

// setAutostart turns starting with the computer on or off, for this program where it is now.
func setAutostart(on bool) error {
	f := autostartFile()
	if f == "" {
		return errors.New(tr("ne znam gde je početni folder korisnika", "the user's home folder is not known"))
	}
	if !on {
		if runtime.GOOS == "darwin" {
			exec.Command("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), launchLabel)).Run() // #nosec G204 -- fiksna oznaka
		}
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if exePath == "" {
		return errors.New(tr("ne znam gde je program", "the program's location is not known"))
	}
	if translocated(exePath) {
		return errors.New(tr("premesti Moba.app u folder Aplikacije (Applications) i otvori je odande; iz Preuzimanja macOS ne dozvoljava da se pokreće sa računarom", "move Moba.app to the Applications folder and open it from there; from Downloads macOS does not let it start with the computer"))
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o750); err != nil {
		return err
	}
	if err := os.WriteFile(f, []byte(autostartContent(exePath)), 0o600); err != nil {
		return err
	}
	if runtime.GOOS == "linux" {
		addLinuxMenu(exePath)
	}
	return nil
}

// refreshAutostart: the entry follows the program when it was moved.
func refreshAutostart() {
	if autostartEnabled() && exePath != "" && !translocated(exePath) {
		if b, err := os.ReadFile(autostartFile()); err == nil && string(b) != autostartContent(exePath) {
			os.WriteFile(autostartFile(), []byte(autostartContent(exePath)), 0o600)
		}
	}
}

// addLinuxMenu: Moba in the applications menu (a .desktop launcher).
func addLinuxMenu(exe string) {
	h, err := homeDir()
	if err != nil {
		return
	}
	d := filepath.Join(h, ".local", "share", "applications")
	if os.MkdirAll(d, 0o750) == nil {
		os.WriteFile(filepath.Join(d, "moba.desktop"), []byte("[Desktop Entry]\nType=Application\nName=Moba\nComment="+tr("Sajt sa tvog računara", "Your site from your computer")+"\nExec="+desktopEsc(exe)+"\nTerminal=false\nCategories=Network;\n"), 0o600)
	}
}

// linuxServiceUnit: a systemd --user unit for a computer without a desktop.
func linuxServiceUnit(exe string) string {
	q := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", "$$", "%", "%%").Replace(exe) + `"` // systemd quoting
	return "[Unit]\nDescription=Moba (sajt sa ovog računara)\nAfter=network-online.target\nWants=network-online.target\n\n[Service]\nExecStart=" +
		q + " --tray\nRestart=on-failure\nRestartSec=10\n\n[Install]\nWantedBy=default.target\n"
}

// runLinuxService: `moba linux-servis` writes the unit and says how to turn it on.
func runLinuxService() error {
	if runtime.GOOS != "linux" {
		return errors.New("ovo je za Linux")
	}
	h, err := homeDir()
	if err != nil || exePath == "" {
		return errors.New("ne znam gde je program ili početni folder")
	}
	d := filepath.Join(h, ".config", "systemd", "user")
	if err := os.MkdirAll(d, 0o750); err != nil {
		return err
	}
	f := filepath.Join(d, "moba.service")
	if err := os.WriteFile(f, []byte(linuxServiceUnit(exePath)), 0o600); err != nil {
		return err
	}
	fmt.Println("Upisano:", f)
	fmt.Println("Uključi i pokreni (i posle svakog paljenja računara):")
	fmt.Println("  systemctl --user daemon-reload")
	fmt.Println("  systemctl --user enable --now moba")
	fmt.Println("Da radi i kad nisi prijavljen (server):  sudo loginctl enable-linger " + os.Getenv("USER"))
	fmt.Println("Stanje: systemctl --user status moba · dnevnik: journalctl --user -u moba")
	return nil
}
