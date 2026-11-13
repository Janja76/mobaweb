//go:build windows

package main

import (
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// Tray icon, hidden console, autostart and error dialogs — plain Win32 via
// syscall, no extra dependencies.

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	procGetConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procFreeConsole           = kernel32.NewProc("FreeConsole")
	procGetModuleHandleW      = kernel32.NewProc("GetModuleHandleW")

	procShowWindow         = user32.NewProc("ShowWindow")
	procRegisterClassExW   = user32.NewProc("RegisterClassExW")
	procCreateWindowExW    = user32.NewProc("CreateWindowExW")
	procDefWindowProcW     = user32.NewProc("DefWindowProcW")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procTranslateMessage   = user32.NewProc("TranslateMessage")
	procDispatchMessageW   = user32.NewProc("DispatchMessageW")
	procCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	procAppendMenuW        = user32.NewProc("AppendMenuW")
	procTrackPopupMenu     = user32.NewProc("TrackPopupMenu")
	procDestroyMenu        = user32.NewProc("DestroyMenu")
	procGetCursorPos       = user32.NewProc("GetCursorPos")
	procPostMessageW       = user32.NewProc("PostMessageW")
	procCreateIconIndirect = user32.NewProc("CreateIconIndirect")
	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procMessageBoxW        = user32.NewProc("MessageBoxW")
	procShellNotifyIconW   = shell32.NewProc("Shell_NotifyIconW")

	procCreateDIBSection = gdi32.NewProc("CreateDIBSection")
	procCreateBitmap     = gdi32.NewProc("CreateBitmap")

	procRegOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW   = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW  = advapi32.NewProc("RegDeleteValueW")
	procRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
	procRegCloseKey      = advapi32.NewProc("RegCloseKey")
)

const (
	wmApp           = 0x8000
	wmTray          = wmApp + 1
	wmNull          = 0x0000
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B
	ninBalloonClick = 0x0405
	nimAdd          = 0
	nimModify       = 1
	nimDelete       = 2
	nifMessage      = 0x1
	nifIcon         = 0x2
	nifTip          = 0x4
	nifInfo         = 0x10
	niifInfo        = 0x1
	mfString        = 0x0
	mfChecked       = 0x8
	mfSeparator     = 0x800
	tpmReturnCmd    = 0x100
	tpmRightButton  = 0x2
	mbIconError     = 0x10
	mbTopMost       = 0x40000
	hkeyCurrentUser = 0x80000001
	keyQueryValue   = 0x0001
	keySetValue     = 0x0002
	regSZ           = 1
	runKey          = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue        = "Moba"
	menuOpen        = 1
	menuAutostart   = 2
	menuQuit        = 3
)

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
	_       uint32
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type bitmapInfo struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
	Colors          [1]uint32
}

// hideConsoleIfOwned hides the console when Moba was started by double-click
// (it is then the only process attached to its console). Started from an
// existing terminal, the terminal is left alone.
func hideConsoleIfOwned() bool {
	var list [4]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&list[0])), 4)
	if n != 1 {
		return false
	}
	if h, _, _ := procGetConsoleWindow.Call(); h != 0 {
		procShowWindow.Call(h, 0) // SW_HIDE
	}
	procFreeConsole.Call()
	return true
}

func showError(msg string) {
	t, _ := syscall.UTF16PtrFromString("Moba")
	m, _ := syscall.UTF16PtrFromString(msg)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError|mbTopMost)
}

// ---------- autostart (HKCU\...\Run) ----------

func autostartEnabled() bool {
	var k syscall.Handle
	key, _ := syscall.UTF16PtrFromString(runKey)
	if r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(key)), 0, keyQueryValue, uintptr(unsafe.Pointer(&k))); r != 0 {
		return false
	}
	defer procRegCloseKey.Call(uintptr(k))
	name, _ := syscall.UTF16PtrFromString(runValue)
	var size uint32
	r, _, _ := procRegQueryValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(name)), 0, 0, 0, uintptr(unsafe.Pointer(&size)))
	return r == 0
}

func setAutostart(on bool) error {
	var k syscall.Handle
	key, _ := syscall.UTF16PtrFromString(runKey)
	if r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(key)), 0, keySetValue, uintptr(unsafe.Pointer(&k))); r != 0 {
		return syscall.Errno(r)
	}
	defer procRegCloseKey.Call(uintptr(k))
	name, _ := syscall.UTF16PtrFromString(runValue)
	if !on {
		procRegDeleteValueW.Call(uintptr(k), uintptr(unsafe.Pointer(name)))
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	val, _ := syscall.UTF16FromString(`"` + exe + `" --tray`)
	r, _, _ := procRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(name)), 0, regSZ,
		uintptr(unsafe.Pointer(&val[0])), uintptr(len(val)*2))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// ---------- icon (drawn in code: orange circle with a white "M") ----------

func makeIcon() uintptr {
	const sz = 32
	px := make([]uint32, sz*sz)
	inM := func(x, y int) bool {
		if y < 9 || y > 22 {
			return false
		}
		if (x >= 8 && x <= 10) || (x >= 21 && x <= 23) {
			return true
		}
		// diagonals meeting in the middle
		d := y - 9
		if d <= 7 && (x == 10+d || x == 11+d || x == 21-d || x == 20-d) && x >= 10 && x <= 21 {
			return true
		}
		return false
	}
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			dist := dx*dx + dy*dy
			switch {
			case dist > 15.5*15.5:
				px[y*sz+x] = 0 // transparent
			case inM(x, y):
				px[y*sz+x] = 0xFFFFFFFF
			default:
				px[y*sz+x] = 0xFFD9582B // ARGB: Moba orange
			}
		}
	}
	bi := bitmapInfo{BiSize: 40, BiWidth: sz, BiHeight: -sz, BiPlanes: 1, BiBitCount: 32}
	hdc, _, _ := procGetDC.Call(0)
	var bits unsafe.Pointer
	color, _, _ := procCreateDIBSection.Call(hdc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	procReleaseDC.Call(0, hdc)
	if color == 0 || bits == nil {
		return 0
	}
	copy(unsafe.Slice((*uint32)(bits), sz*sz), px)
	mask, _, _ := procCreateBitmap.Call(sz, sz, 1, 1, 0)
	ii := iconInfo{FIcon: 1, HbmMask: mask, HbmColor: color}
	h, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return h
}

// ---------- tray ----------

type tray struct {
	mu     sync.Mutex
	hwnd   uintptr
	nid    notifyIconData
	panel  string
	onQuit func()
}

var theTray *tray

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)-1]
		u = append(u, 0)
	}
	copy(dst, u)
}

func trayWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if msg == wmTray && theTray != nil {
		switch lParam & 0xFFFF {
		case wmLButtonUp, wmLButtonDblClk, ninBalloonClick:
			openBrowser(theTray.panel)
		case wmRButtonUp, wmContextMenu:
			theTray.showMenu()
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

func (t *tray) showMenu() {
	m, _, _ := procCreatePopupMenu.Call()
	add := func(flags uintptr, id uintptr, text string) {
		p, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(m, flags, id, uintptr(unsafe.Pointer(p)))
	}
	add(mfString, menuOpen, "Otvori panel")
	auto := uintptr(mfString)
	if autostartEnabled() {
		auto |= mfChecked
	}
	add(auto, menuAutostart, "Pokreni sa Windowsom")
	add(mfSeparator, 0, "")
	add(mfString, menuQuit, "Izlaz")
	var pt struct{ X, Y int32 }
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(t.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(m, tpmReturnCmd|tpmRightButton, uintptr(pt.X), uintptr(pt.Y), 0, t.hwnd, 0)
	procPostMessageW.Call(t.hwnd, wmNull, 0, 0)
	procDestroyMenu.Call(m)
	switch cmd {
	case menuOpen:
		openBrowser(t.panel)
	case menuAutostart:
		if err := setAutostart(!autostartEnabled()); err != nil {
			showError("Podešavanje automatskog pokretanja nije uspelo: " + err.Error())
		}
	case menuQuit:
		t.remove()
		if t.onQuit != nil {
			t.onQuit()
		}
		os.Exit(0)
	}
}

func (t *tray) remove() {
	t.mu.Lock()
	defer t.mu.Unlock()
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&t.nid)))
}

// Notify shows a balloon/toast next to the tray icon.
func (t *tray) Notify(title, msg string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.nid.UFlags = nifInfo
	t.nid.DwInfoFlags = niifInfo
	t.nid.SzInfo = [256]uint16{}
	t.nid.SzInfoTitle = [64]uint16{}
	copyUTF16(t.nid.SzInfo[:], msg)
	copyUTF16(t.nid.SzInfoTitle[:], title)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&t.nid)))
}

// startTray creates the icon and runs its message loop on its own OS thread.
// It returns once the icon exists (or failed).
func startTray(panelURL, tip string, onQuit func()) (notify func(title, msg string), ok bool) {
	ready := make(chan bool, 1)
	t := &tray{panel: panelURL, onQuit: onQuit}
	go func() {
		runtime.LockOSThread()
		hinst, _, _ := procGetModuleHandleW.Call(0)
		cls, _ := syscall.UTF16PtrFromString("MobaTrayWindow")
		wc := wndClassEx{LpfnWndProc: syscall.NewCallback(trayWndProc), HInstance: hinst, LpszClassName: cls}
		wc.CbSize = uint32(unsafe.Sizeof(wc))
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		title, _ := syscall.UTF16PtrFromString("Moba")
		hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)),
			0, 0, 0, 0, 0, 0, 0, hinst, 0)
		if hwnd == 0 {
			ready <- false
			return
		}
		t.hwnd = hwnd
		t.nid.CbSize = uint32(unsafe.Sizeof(t.nid))
		t.nid.HWnd = hwnd
		t.nid.UID = 1
		t.nid.UFlags = nifMessage | nifIcon | nifTip
		t.nid.UCallbackMessage = wmTray
		t.nid.HIcon = makeIcon()
		copyUTF16(t.nid.SzTip[:], tip)
		r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&t.nid)))
		if r == 0 {
			ready <- false
			return
		}
		theTray = t
		ready <- true
		var m winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	if !<-ready {
		return nil, false
	}
	return t.Notify, true
}

func trayCleanup() {
	if theTray != nil {
		theTray.remove()
	}
}

// hideChildWindow: a restarted Moba in tray mode must not flash a console.
func hideChildWindow(cmd *exec.Cmd) {
	if guiMode {
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	}
}
