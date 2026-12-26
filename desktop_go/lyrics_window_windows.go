//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"github.com/guohuiyuan/go-music-dl/desktop"
	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

const (
	lyricsExStyle     = 0x08000000 | 0x00000080 | 0x00000008 // NOACTIVATE | TOOLWINDOW | TOPMOST
	lyricsPassThrough = 0x00080000 | 0x00000020              // LAYERED | TRANSPARENT
	lyricsPopup       = 0x80000000 | 0x04000000              // POPUP | CLIPSIBLINGS
	swpNoActivate     = 0x0010
	swpNoSize         = 0x0001
	swpNoZOrder       = 0x0004
)

var (
	procCreateWindowExW           = taskbarUser32.NewProc("CreateWindowExW")
	procDestroyWindow             = taskbarUser32.NewProc("DestroyWindow")
	procDefWindowProcW            = taskbarUser32.NewProc("DefWindowProcW")
	procSetWindowLongW            = taskbarUser32.NewProc("SetWindowLongW")
	procSetWindowPos              = taskbarUser32.NewProc("SetWindowPos")
	procGetWindowRect             = taskbarUser32.NewProc("GetWindowRect")
	procMonitorFromWindow         = taskbarUser32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW           = taskbarUser32.NewProc("GetMonitorInfoW")
	procGetDpiForWindow           = taskbarUser32.NewProc("GetDpiForWindow")
	procDwmEnableBlurBehindWindow = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmEnableBlurBehindWindow")
	lyricsGDI                     = windows.NewLazySystemDLL("gdi32.dll")
	procCreateRectRgn             = lyricsGDI.NewProc("CreateRectRgn")
	procDeleteObject              = lyricsGDI.NewProc("DeleteObject")
)

type lyricsWindow struct {
	hwnd uintptr
	view *edge.Chromium
	send func(string)
}

// Use a plain popup as the host. A second top-level go-webview2.WebView
// would create its own dispatch queue and quit the player on WM_DESTROY.
func newLyricsWindow(positionFile string, send func(string)) (*lyricsWindow, error) {
	pos := winPoint{}
	saved := false
	if data, err := os.ReadFile(positionFile); err == nil {
		if n, _ := fmt.Sscanf(string(data), "%d,%d", &pos.X, &pos.Y); n == 2 {
			saved = true
		} else {
			pos = winPoint{}
		}
	}
	class := windows.StringToUTF16Ptr("STATIC")
	title := windows.StringToUTF16Ptr("music-dl 桌面歌词")
	hwnd, _, err := procCreateWindowExW.Call(lyricsExStyle, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		lyricsPopup, uintptr(pos.X), uintptr(pos.Y), 1, 1, 0, 0, 0, 0)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW: %w", err)
	}
	w := &lyricsWindow{hwnd: hwnd, send: send}
	if ok, _, err := procSetWindowSubclass.Call(hwnd, syscall.NewCallback(w.windowProc), lyricsSubclassID, 0); ok == 0 {
		w.destroy()
		return nil, fmt.Errorf("SetWindowSubclass(overlay): %w", err)
	}
	w.place(pos, saved)
	enableLyricsTransparency(hwnd)
	view := edge.NewChromium()
	view.MessageCallback = send
	if !view.Embed(hwnd) || view.GetController() == nil {
		w.destroy()
		return nil, errors.New("could not embed lyrics WebView2")
	}
	w.view = view
	controller := view.GetController().GetICoreWebView2Controller2()
	if controller == nil {
		w.destroy()
		return nil, errors.New("WebView2 transparency unavailable")
	}
	if err := controller.PutDefaultBackgroundColor(edge.COREWEBVIEW2_COLOR{}); err != nil {
		w.destroy()
		return nil, err
	}
	if settings, err := view.GetSettings(); err == nil {
		_ = settings.PutAreDefaultContextMenusEnabled(false)
		_ = settings.PutAreDevToolsEnabled(false)
		_ = settings.PutIsZoomControlEnabled(false)
	}
	view.Resize()
	view.Init("window.ipc = { postMessage: message => window.chrome.webview.postMessage(message) }")
	view.NavigateToString(desktop.LyricsHTML)
	return w, nil
}

// An empty DWM blur region enables per-pixel transparency without a glass tint.
func enableLyricsTransparency(hwnd uintptr) {
	region, _, _ := procCreateRectRgn.Call(0, 0, ^uintptr(0), ^uintptr(0))
	if region == 0 {
		return
	}
	defer procDeleteObject.Call(region)
	blur := struct {
		Flags, Enable uint32
		Region        uintptr
		Transition    uint32
	}{3, 1, region, 0}
	procDwmEnableBlurBehindWindow.Call(hwnd, uintptr(unsafe.Pointer(&blur)))
}

func (w *lyricsWindow) windowProc(hwnd, msg, wp, lp, _, _ uintptr) uintptr {
	switch uint32(msg) {
	case wmClose:
		w.send("close")
		return 0
	case 0x000f, 0x0014: // WM_PAINT, WM_ERASEBKGND: don't paint the STATIC background.
		result, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
		return result
	case 0x0005: // WM_SIZE
		if w.view != nil {
			w.view.Resize()
		}
	case 0x0003: // WM_MOVE
		if w.view != nil {
			_ = w.view.NotifyParentWindowPositionChanged()
		}
	case 0x007e: // WM_DISPLAYCHANGE: a monitor may have been disconnected.
		if pos, ok := w.position(); ok {
			w.place(pos, true)
		}
	}
	return callDefSubclassProc(hwnd, msg, wp, lp)
}

func (w *lyricsWindow) post(payload string) {
	if script := lyricsScript(payload); script != "" {
		w.view.Eval(script)
	}
}

func (w *lyricsWindow) lock(locked bool) {
	style := uintptr(lyricsExStyle)
	if locked {
		style |= lyricsPassThrough
	}
	procSetWindowLongW.Call(w.hwnd, ^uintptr(19), style) // GWL_EXSTYLE = -20
}

func (w *lyricsWindow) visible() bool {
	visible, _, _ := procIsWindowVisible.Call(w.hwnd)
	return visible != 0
}

func (w *lyricsWindow) position() (winPoint, bool) {
	var r windows.Rect
	ok, _, _ := procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	return winPoint{r.Left, r.Top}, ok != 0
}

func (w *lyricsWindow) show() {
	if !w.visible() {
		if pos, ok := w.position(); ok {
			w.place(pos, true)
		}
		procShowWindow.Call(w.hwnd, 4) // SW_SHOWNOACTIVATE
		// The controller was created on a hidden HWND and stays hidden otherwise.
		_ = w.view.Show()
	}
}

func (w *lyricsWindow) hide(file string) {
	if !w.visible() {
		return
	}
	if pos, ok := w.position(); ok {
		_ = os.WriteFile(file, []byte(fmt.Sprintf("%d,%d", pos.X, pos.Y)), 0600)
	}
	_ = w.view.Hide()
	procShowWindow.Call(w.hwnd, swHide)
}

func (w *lyricsWindow) destroy() {
	if w.view != nil {
		_ = w.view.Hide()
	}
	procDestroyWindow.Call(w.hwnd)
}

func (w *lyricsWindow) drag(offset winPoint) {
	var cursor winPoint
	if ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor))); ok == 0 {
		return
	}
	procSetWindowPos.Call(w.hwnd, 0, uintptr(cursor.X-offset.X), uintptr(cursor.Y-offset.Y), 0, 0, swpNoActivate|swpNoSize|swpNoZOrder)
}

func (w *lyricsWindow) place(pos winPoint, saved bool) {
	monitor, _, _ := procMonitorFromWindow.Call(w.hwnd, 1) // MONITOR_DEFAULTTOPRIMARY
	var info struct {
		Size          uint32
		Monitor, Work windows.Rect
		Flags         uint32
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		info.Work = windows.Rect{Right: 900, Bottom: 100}
	}
	dpi := uintptr(96)
	if procGetDpiForWindow.Find() == nil {
		if value, _, _ := procGetDpiForWindow.Call(w.hwnd); value != 0 {
			dpi = value
		}
	}
	r := lyricsBounds(info.Work, pos, saved, int32(dpi))
	procSetWindowPos.Call(w.hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoActivate|swpNoZOrder)
}

func lyricsBounds(work windows.Rect, pos winPoint, saved bool, dpi int32) windows.Rect {
	width := min(900*dpi/96, work.Right-work.Left)
	height := min(100*dpi/96, work.Bottom-work.Top)
	if !saved || pos.X < work.Left || pos.X >= work.Right || pos.Y < work.Top || pos.Y >= work.Bottom {
		pos.X = work.Left + (work.Right-work.Left-width)/2
		pos.Y = work.Bottom - height - 90*dpi/96
	}
	x := max(work.Left, min(pos.X, work.Right-width))
	y := max(work.Top, min(pos.Y, work.Bottom-height))
	return windows.Rect{Left: x, Top: y, Right: x + width, Bottom: y + height}
}
