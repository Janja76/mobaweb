//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	return c
}

// forceCloseOld: Moba versions before 0.10.20 cannot be asked to close, so
// the process that listens on the panel address is ended, but only when it
// is a Moba program (its name). Its tray icon disappears when the mouse
// passes over it.
func forceCloseOld(panelAddr string) bool {
	out, err := hiddenCmd("netstat", "-ano", "-p", "TCP").Output()
	if err != nil {
		return false
	}
	// "TCP  127.0.0.1:7777  0.0.0.0:0  LISTENING  1234" (the state word is translated on some systems)
	re := regexp.MustCompile(`(?m)^\s*TCP\s+` + regexp.QuoteMeta(panelAddr) + `\s+0\.0\.0\.0:0\s+\S+\s+(\d+)\s*$`)
	m := re.FindSubmatch(out)
	if m == nil {
		return false
	}
	pid, _ := strconv.Atoi(string(m[1]))
	if pid <= 0 || pid == os.Getpid() {
		return false
	}
	t, err := hiddenCmd("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/FO", "CSV", "/NH").Output()
	if err != nil {
		return false
	}
	name := strings.ToLower(strings.Trim(strings.SplitN(strings.TrimSpace(string(t)), ",", 2)[0], `"`))
	self := ""
	if exe, err := os.Executable(); err == nil {
		self = strings.ToLower(filepath.Base(exe))
	}
	if !strings.HasSuffix(name, ".exe") || !(strings.Contains(name, "moba") || name == self) {
		return false
	}
	return hiddenCmd("taskkill", "/PID", strconv.Itoa(pid), "/F").Run() == nil
}

// tellCannotReplace: the older Moba could not be closed by itself.
func tellCannotReplace() {
	showError(tr("Starija Moba je još pokrenuta i nije mogla sama da se zatvori.\n\nZatvori je: desni klik na ikonicu Mobe pored sata → Izlaz. Zatim ponovo pokreni ovu (noviju) Mobu.",
		"An older Moba is still running and could not close by itself.\n\nClose it: right-click the Moba icon by the clock → Quit. Then start this (newer) Moba again."))
}
