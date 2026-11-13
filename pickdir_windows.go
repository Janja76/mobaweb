//go:build windows

package main

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// pickDir shows the native Windows "Browse for folder" dialog by calling
// shell32 directly (no PowerShell, no extra processes).

var (
	shell32                  = syscall.NewLazyDLL("shell32.dll")
	ole32                    = syscall.NewLazyDLL("ole32.dll")
	user32                   = syscall.NewLazyDLL("user32.dll")
	procSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	procCoInitializeEx       = ole32.NewProc("CoInitializeEx")
	procCoUninitialize       = ole32.NewProc("CoUninitialize")
	procCoTaskMemFree        = ole32.NewProc("CoTaskMemFree")
	procGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
	procSendMessageW         = user32.NewProc("SendMessageW")
	procSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	browseCallback           = syscall.NewCallback(browseCallbackProc)
)

type browseInfoW struct {
	Owner       uintptr
	Root        uintptr
	DisplayName *uint16
	Title       *uint16
	Flags       uint32
	Callback    uintptr
	LParam      uintptr
	Image       int32
}

const (
	bifReturnOnlyFSDirs  = 0x0001
	bifNewDialogStyle    = 0x0040
	bifNoNewFolderButton = 0x0200
	bffmInitialized      = 1
	bffmSetSelectionW    = 0x0400 + 103
)

func browseCallbackProc(hwnd, msg, lParam, lpData uintptr) uintptr {
	if msg == bffmInitialized {
		procSetForegroundWindow.Call(hwnd)
		if lpData != 0 {
			procSendMessageW.Call(hwnd, bffmSetSelectionW, 1, lpData)
		}
	}
	return 0
}

func pickDir(start string) (string, error) {
	type result struct {
		path string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				guardLog("izbor foldera", r)
				ch <- result{"", fmt.Errorf("prozor za izbor foldera nije uspeo, upiši putanju ručno")}
			}
		}()
		// The dialog needs a single-threaded COM apartment on one OS thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		procCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED
		defer procCoUninitialize.Call()

		title, _ := syscall.UTF16PtrFromString("Izaberi folder sa sajtom (mora imati index.html)")
		display := make([]uint16, syscall.MAX_PATH)
		var startPtr uintptr
		var startBuf *uint16
		if start != "" {
			if p, err := syscall.UTF16PtrFromString(start); err == nil {
				startBuf = p
				startPtr = uintptr(unsafe.Pointer(p))
			}
		}
		owner, _, _ := procGetForegroundWindow.Call()
		bi := browseInfoW{
			Owner:       owner,
			DisplayName: &display[0],
			Title:       title,
			Flags:       bifReturnOnlyFSDirs | bifNewDialogStyle | bifNoNewFolderButton,
			Callback:    browseCallback,
			LParam:      startPtr,
		}
		pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
		runtime.KeepAlive(startBuf)
		runtime.KeepAlive(title)
		if pidl == 0 {
			ch <- result{"", nil} // cancelled
			return
		}
		defer procCoTaskMemFree.Call(pidl)
		buf := make([]uint16, 32768)
		ok, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
		if ok == 0 {
			ch <- result{"", errors.New("izabrana stavka nije folder na disku")}
			return
		}
		ch <- result{syscall.UTF16ToString(buf), nil}
	}()
	r := <-ch
	return r.path, r.err
}
