//go:build !windows

package main

// The splash window exists only on Windows, where Moba is started by double-click.
func showSplash() {}
