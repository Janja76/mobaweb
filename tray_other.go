//go:build !windows

package main

import "os/exec"

func hideConsoleIfOwned() bool { return false }

func showError(msg string) {}

func startTray(panelURL, tip string, onQuit func()) (notify func(title, msg string), ok bool) {
	return nil, false
}

func trayCleanup() {}

func refreshAutostart() {}

func hideChildWindow(cmd *exec.Cmd) {}
