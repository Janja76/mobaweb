//go:build windows

package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	procCreateCompatibleDC           = gdi32.NewProc("CreateCompatibleDC")
	procSelectObject                 = gdi32.NewProc("SelectObject")
	procDeleteObject                 = gdi32.NewProc("DeleteObject")
	procDeleteDC                     = gdi32.NewProc("DeleteDC")
	procUpdateLayeredWindow          = user32.NewProc("UpdateLayeredWindow")
	procSetTimer                     = user32.NewProc("SetTimer")
	procKillTimer                    = user32.NewProc("KillTimer")
	procDestroyWindow                = user32.NewProc("DestroyWindow")
	procPostQuitMessage              = user32.NewProc("PostQuitMessage")
	procGetSystemMetrics             = user32.NewProc("GetSystemMetrics")
	procSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
	procGetDpiForSystem              = user32.NewProc("GetDpiForSystem")
)

const (
	wmTimer         = 0x0113
	wmSplashClose   = wmApp + 2
	splashMinShown  = 1200 * time.Millisecond
	splashFadeIn    = 250 * time.Millisecond
	splashFadeOut   = 300 * time.Millisecond
	splashMaxShown  = 25 * time.Second
	splashSizeAt96  = 240
	wsPopup         = 0x80000000
	wsExLayered     = 0x00080000
	wsExTopmost     = 0x00000008
	wsExToolWindow  = 0x00000080
	wsExTransparent = 0x00000020
	wsExNoActivate  = 0x08000000
	swShowNoActive  = 4
	ulwAlpha        = 2
)

type splashWin struct {
	hwnd, screen, mem uintptr
	bits              unsafe.Pointer
	sz, x, y          int32
	start, closeAt    time.Time
}

var theSplash *splashWin // used only on the splash thread

func (s *splashWin) paint() bool {
	now := time.Now()
	fade := 1.0
	if d := now.Sub(s.start); d < splashFadeIn {
		fade = float64(d) / float64(splashFadeIn)
	}
	if !s.closeAt.IsZero() && now.After(s.closeAt) {
		fade = 1 - float64(now.Sub(s.closeAt))/float64(splashFadeOut)
		if fade <= 0 {
			return false
		}
	}
	px := splashFrame(int(s.sz), now.Sub(s.start).Seconds(), fade)
	copy(unsafe.Slice((*uint32)(s.bits), len(px)), px)
	type point struct{ X, Y int32 }
	dst, src, size := point{s.x, s.y}, point{}, point{s.sz, s.sz}
	blendFn := [4]byte{0, 0, 255, 1} // AC_SRC_OVER, 0, 255, AC_SRC_ALPHA
	procUpdateLayeredWindow.Call(s.hwnd, s.screen, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&size)),
		s.mem, uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blendFn)), ulwAlpha)
	return true
}

func splashWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	s := theSplash
	switch {
	case s != nil && msg == wmTimer:
		if !s.paint() {
			procKillTimer.Call(hwnd, 1)
			procDestroyWindow.Call(hwnd)
			procPostQuitMessage.Call(0)
		}
		return 0
	case s != nil && msg == wmSplashClose:
		if s.closeAt.IsZero() {
			s.closeAt = time.Now()
			if min := s.start.Add(splashMinShown); s.closeAt.Before(min) {
				s.closeAt = min
			}
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

// showSplash puts the animated mark in the middle of the screen. It closes
// when the panel has opened in the browser (splashDone), at the latest after
// splashMaxShown. Any failure just means no splash.
func showSplash() {
	splashMu.Lock()
	defer splashMu.Unlock()
	if splashClose != nil {
		return
	}
	started := make(chan uintptr, 1)
	go func() {
		runtime.LockOSThread()
		defer func() {
			if recover() != nil {
				select {
				case started <- 0:
				default:
				}
			}
		}()
		// sharp on high-DPI screens: this thread (only) is DPI aware
		if procSetThreadDpiAwarenessContext.Find() == nil {
			procSetThreadDpiAwarenessContext.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
		}
		dpi := uintptr(96)
		if procGetDpiForSystem.Find() == nil {
			if d, _, _ := procGetDpiForSystem.Call(); d >= 96 {
				dpi = d
			}
		}
		sz := int32(splashSizeAt96 * dpi / 96)
		sw, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
		sh, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
		s := &splashWin{sz: sz, x: (int32(sw) - sz) / 2, y: (int32(sh) - sz) / 2, start: time.Now()}

		hinst, _, _ := procGetModuleHandleW.Call(0)
		cls, _ := syscall.UTF16PtrFromString("MobaSplash")
		wc := wndClassEx{LpfnWndProc: syscall.NewCallback(splashWndProc), HInstance: hinst, LpszClassName: cls}
		wc.CbSize = uint32(unsafe.Sizeof(wc))
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		title, _ := syscall.UTF16PtrFromString("Moba")
		s.hwnd, _, _ = procCreateWindowExW.Call(wsExLayered|wsExTopmost|wsExToolWindow|wsExTransparent|wsExNoActivate,
			uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)), wsPopup,
			uintptr(s.x), uintptr(s.y), uintptr(sz), uintptr(sz), 0, 0, hinst, 0)
		if s.hwnd == 0 {
			started <- 0
			return
		}
		s.screen, _, _ = procGetDC.Call(0)
		s.mem, _, _ = procCreateCompatibleDC.Call(s.screen)
		bi := bitmapInfo{BiSize: 40, BiWidth: sz, BiHeight: -sz, BiPlanes: 1, BiBitCount: 32}
		dib, _, _ := procCreateDIBSection.Call(s.screen, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&s.bits)), 0, 0)
		if s.mem == 0 || dib == 0 || s.bits == nil {
			procDestroyWindow.Call(s.hwnd)
			started <- 0
			return
		}
		old, _, _ := procSelectObject.Call(s.mem, dib)
		theSplash = s
		s.paint()
		procShowWindow.Call(s.hwnd, swShowNoActive)
		procSetTimer.Call(s.hwnd, 1, 30, 0)
		started <- s.hwnd
		var m winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
		theSplash = nil
		procSelectObject.Call(s.mem, old)
		procDeleteObject.Call(dib)
		procDeleteDC.Call(s.mem)
		procReleaseDC.Call(0, s.screen)
	}()
	hwnd := <-started
	if hwnd == 0 {
		return
	}
	splashClose = func() { procPostMessageW.Call(hwnd, wmSplashClose, 0, 0) }
	go func() {
		time.Sleep(splashMaxShown)
		splashDone()
	}()
}
