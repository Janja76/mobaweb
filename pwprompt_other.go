//go:build !windows

package main

import (
	"os"
	"os/exec"
)

// echoOff: what is typed is not shown (the terminal of a release-key command).
func echoOff() func() {
	c := exec.Command("stty", "-echo")
	c.Stdin = os.Stdin
	if c.Run() != nil {
		return func() {}
	}
	return func() {
		r := exec.Command("stty", "echo")
		r.Stdin = os.Stdin
		r.Run()
	}
}
