//go:build !windows

package main

// Setup is for Windows; on macOS and Linux Moba stays one program file.
func setupMode() bool     { return false }
func installedHere() bool { return false }
func runSetup()           {}
func runUninstall()       {}
