//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

// echoOff: what is typed is not shown (the console of a release-key command).
func echoOff() func() {
	k := syscall.NewLazyDLL("kernel32.dll")
	get, set := k.NewProc("GetConsoleMode"), k.NewProc("SetConsoleMode")
	h := os.Stdin.Fd()
	var mode uint32
	if r, _, _ := get.Call(h, uintptr(unsafe.Pointer(&mode))); r == 0 {
		return func() {}
	}
	set.Call(h, uintptr(mode&^0x0004)) // ENABLE_ECHO_INPUT
	return func() { set.Call(h, uintptr(mode)) }
}
