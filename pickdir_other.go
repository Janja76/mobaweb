//go:build !windows

package main

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
)

// pickDir shows a native folder dialog on macOS (osascript) or Linux (zenity/kdialog).
func pickDir(start string) (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("osascript", "-e",
			`POSIX path of (choose folder with prompt "Izaberi folder sa sajtom (mora imati index.html)")`)
	} else if p, err := exec.LookPath("zenity"); err == nil {
		args := []string{"--file-selection", "--directory", "--title=Izaberi folder sa sajtom"}
		if start != "" {
			args = append(args, "--filename="+strings.TrimRight(start, "/")+"/")
		}
		cmd = exec.Command(p, args...) // #nosec G204 -- pokreće se sama Moba ili pregledač/izbor foldera sa fiksnim argumentima
	} else if p, err := exec.LookPath("kdialog"); err == nil {
		if start == "" {
			start = "."
		}
		cmd = exec.Command(p, "--getexistingdirectory", start) // #nosec G204 -- pokreće se sama Moba ili pregledač/izbor foldera sa fiksnim argumentima
	} else {
		return "", errors.New("nema programa za izbor foldera (instaliraj zenity) — upiši putanju ručno")
	}
	out, err := cmd.Output()
	if err != nil {
		if _, ok := err.(*exec.ExitError); ok {
			return "", nil // cancelled
		}
		return "", err
	}
	return strings.TrimRight(strings.TrimSpace(string(out)), "/"), nil
}
