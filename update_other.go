//go:build !windows

package main

func forceCloseOld(panelAddr string) bool { return false }

func tellCannotReplace() {}
