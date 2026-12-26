//go:build windows

package main

import (
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/go-music-dl/internal/web"
	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

const (
	traySubclassID  = 0xE002
	trayCallbackMsg = wmApp + 0x422
	trayIconID      = 1
	trayAppIconRes  = 2

	wmClose         uint32 = 0x0010
	wmNull          uint32 = 0x0000
	wmLButtonUp     uint32 = 0x0202
	wmLButtonDblClk uint32 = 0x0203
	wmRButtonUp     uint32 = 0x0205
	wmContextMenu   uint32 = 0x007B

	nimAdd    uint32 = 0x00000000
	nimDelete uint32 = 0x00000002

	nifMessage uint32 = 0x00000001
	nifIcon    uint32 = 0x00000002
	nifTip     uint32 = 0x00000004

	swHide    uintptr = 0
	swShow    uintptr = 5
	swRestore uintptr = 9

	imageIcon      uintptr = 1
	lrDefaultColor uintptr = 0x00000000
	idiApplication uintptr = 32512

	mfString       uintptr = 0x00000000
	mfChecked      uintptr = 0x00000008
	mfSeparator    uintptr = 0x00000800
	tpmRightAlign  uintptr = 0x0008
	tpmBottomAlign uintptr = 0x0020
	tpmReturnCmd   uintptr = 0x0100
	tpmRightBtn    uintptr = 0x0002

	trayMenuShowHide   uintptr = 40001
	trayMenuPlayPause  uintptr = 40002
	trayMenuPrevious   uintptr = 40003
	trayMenuNext       uintptr = 40004
	trayMenuLAN        uintptr = 40005
	trayMenuAutoStart  uintptr = 40006
	trayMenuExit       uintptr = 40007
	trayMenuLyrics     uintptr = 40008
	trayMenuLyricsLock uintptr = 40009
)

var (
	trayShell32  = windows.NewLazySystemDLL("shell32.dll")
	trayKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procShellNotifyIconW    = trayShell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW    = trayKernel32.NewProc("GetModuleHandleW")
	procLoadImageW          = taskbarUser32.NewProc("LoadImageW")
	procLoadIconW           = taskbarUser32.NewProc("LoadIconW")
	procShowWindow          = taskbarUser32.NewProc("ShowWindow")
	procIsWindowVisible     = taskbarUser32.NewProc("IsWindowVisible")
	procIsIconic            = taskbarUser32.NewProc("IsIconic")
	procSetForegroundWindow = taskbarUser32.NewProc("SetForegroundWindow")
	procCreatePopupMenu     = taskbarUser32.NewProc("CreatePopupMenu")
	procAppendMenuW         = taskbarUser32.NewProc("AppendMenuW")
	procTrackPopupMenu      = taskbarUser32.NewProc("TrackPopupMenu")
	procDestroyMenu         = taskbarUser32.NewProc("DestroyMenu")
	procGetCursorPos        = taskbarUser32.NewProc("GetCursorPos")

	traySubclassProc uintptr
	trayByWindow     sync.Map
)

func init() {
	traySubclassProc = syscall.NewCallback(trayWindowProc)
}

type winPoint struct {
	X int32
	Y int32
}

type notifyIconDataW struct {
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
	UTimeoutOrVer    uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     uintptr
}

type systemTrayController struct {
	webview webview2.WebView
	lyrics  *desktopLyrics
	hwnd    uintptr
	icon    uintptr
	ownIcon bool

	taskbarCreatedMessage uint32
	closeToTray           atomic.Bool
	autoStart             atomic.Bool
	startMinimized        atomic.Bool
	lanEnabled            atomic.Bool
	exiting               atomic.Bool
	closed                atomic.Bool
	closeOnce             sync.Once
}

func installSystemTray(w webview2.WebView, settings core.WebSettings, lyrics *desktopLyrics) (*systemTrayController, error) {
	if w == nil {
		return nil, errors.New("webview is nil")
	}
	hwnd := uintptr(w.Window())
	if hwnd == 0 {
		return nil, errors.New("native window handle is unavailable")
	}

	icon, ownIcon := loadTrayIcon()
	ctrl := &systemTrayController{
		webview:               w,
		lyrics:                lyrics,
		hwnd:                  hwnd,
		icon:                  icon,
		ownIcon:               ownIcon,
		taskbarCreatedMessage: registerTaskbarCreatedMessage(),
	}
	ctrl.closeToTray.Store(settings.CloseToTray)
	ctrl.autoStart.Store(settings.AutoStart)
	ctrl.startMinimized.Store(settings.StartMinimized)
	ctrl.lanEnabled.Store(settings.LanControlEnabled)

	ok, _, callErr := procSetWindowSubclass.Call(hwnd, traySubclassProc, traySubclassID, 0)
	if ok == 0 {
		ctrl.destroyIcon()
		return nil, fmt.Errorf("SetWindowSubclass(tray): %w", callErr)
	}

	trayByWindow.Store(hwnd, ctrl)
	if err := ctrl.addIcon(); err != nil {
		ctrl.Close()
		return nil, err
	}
	return ctrl, nil
}

func (t *systemTrayController) ApplySettings(settings core.WebSettings) {
	if t == nil {
		return
	}
	t.closeToTray.Store(settings.CloseToTray)
	t.autoStart.Store(settings.AutoStart)
	t.startMinimized.Store(settings.StartMinimized)
	t.lanEnabled.Store(settings.LanControlEnabled)
	if err := syncWindowsAutoStart(settings.AutoStart, settings.StartMinimized); err != nil {
		log.Printf("sync Windows autostart failed: %v", err)
	}
}

func (t *systemTrayController) HideWindow() {
	if t == nil || t.hwnd == 0 {
		return
	}
	_, _, _ = procShowWindow.Call(t.hwnd, swHide)
}

func (t *systemTrayController) ShowWindow() {
	if t == nil || t.hwnd == 0 {
		return
	}
	_, _, _ = procShowWindow.Call(t.hwnd, swShow)
	iconic, _, _ := procIsIconic.Call(t.hwnd)
	if iconic != 0 {
		_, _, _ = procShowWindow.Call(t.hwnd, swRestore)
	}
	_, _, _ = procSetForegroundWindow.Call(t.hwnd)
}

func (t *systemTrayController) isWindowVisible() bool {
	if t == nil || t.hwnd == 0 {
		return false
	}
	visible, _, _ := procIsWindowVisible.Call(t.hwnd)
	return visible != 0
}

func (t *systemTrayController) RequestExit() {
	if t == nil {
		return
	}
	t.exiting.Store(true)
	t.removeIcon()
	if t.hwnd != 0 {
		_, _, _ = procPostMessageW.Call(t.hwnd, uintptr(wmClose), 0, 0)
	}
}

func (t *systemTrayController) Close() {
	if t == nil {
		return
	}
	t.closeOnce.Do(func() {
		t.closed.Store(true)
		t.removeIcon()
		if t.hwnd != 0 {
			trayByWindow.Delete(t.hwnd)
			_, _, _ = procRemoveWindowSubclass.Call(t.hwnd, traySubclassProc, traySubclassID)
		}
		t.destroyIcon()
	})
}

func (t *systemTrayController) destroyIcon() {
	if t.ownIcon && t.icon != 0 {
		_, _, _ = procDestroyIcon.Call(t.icon)
	}
	t.icon = 0
	t.ownIcon = false
}

func (t *systemTrayController) newNotifyData() notifyIconDataW {
	data := notifyIconDataW{
		CbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
		HWnd:             t.hwnd,
		UID:              trayIconID,
		UFlags:           nifMessage | nifIcon | nifTip,
		UCallbackMessage: trayCallbackMsg,
		HIcon:            t.icon,
	}
	tip, err := windows.UTF16FromString("music-dl")
	if err == nil {
		copy(data.SzTip[:len(data.SzTip)-1], tip)
	}
	return data
}

func (t *systemTrayController) addIcon() error {
	data := t.newNotifyData()
	ok, _, callErr := procShellNotifyIconW.Call(uintptr(nimAdd), uintptr(unsafe.Pointer(&data)))
	if ok == 0 {
		return fmt.Errorf("Shell_NotifyIconW(NIM_ADD): %w", callErr)
	}
	return nil
}

func (t *systemTrayController) removeIcon() {
	if t.hwnd == 0 {
		return
	}
	data := notifyIconDataW{
		CbSize: uint32(unsafe.Sizeof(notifyIconDataW{})),
		HWnd:   t.hwnd,
		UID:    trayIconID,
	}
	_, _, _ = procShellNotifyIconW.Call(uintptr(nimDelete), uintptr(unsafe.Pointer(&data)))
}

func (t *systemTrayController) dispatchPlayerControl(action taskbarAction) {
	if t.closed.Load() || t.webview == nil {
		return
	}
	script := taskbarControlScript(action)
	t.webview.Dispatch(func() {
		if t.closed.Load() {
			return
		}
		t.webview.Eval(script)
	})
}

func (t *systemTrayController) showContextMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer func() { _, _, _ = procDestroyMenu.Call(menu) }()

	showLabel := "显示主窗口"
	if t.isWindowVisible() {
		showLabel = "隐藏到系统托盘"
	}
	appendTrayMenuItem(menu, mfString, trayMenuShowHide, showLabel)
	appendTrayMenuItem(menu, mfSeparator, 0, "")
	appendTrayMenuItem(menu, mfString, trayMenuPlayPause, "播放 / 暂停")
	appendTrayMenuItem(menu, mfString, trayMenuPrevious, "上一首")
	appendTrayMenuItem(menu, mfString, trayMenuNext, "下一首")
	if t.lyrics != nil {
		appendTrayMenuItem(menu, mfSeparator, 0, "")
		title := "开启桌面歌词"
		if t.lyrics.enabled {
			title = "关闭桌面歌词"
		}
		appendTrayMenuItem(menu, mfString, trayMenuLyrics, title)
		if t.lyrics.enabled {
			lockTitle := "锁定桌面歌词（鼠标穿透）"
			if t.lyrics.locked {
				lockTitle = "解锁桌面歌词"
			}
			appendTrayMenuItem(menu, mfString, trayMenuLyricsLock, lockTitle)
		}
	}
	appendTrayMenuItem(menu, mfSeparator, 0, "")

	lanInfo := web.CurrentLanControlInfo()
	lanFlags := mfString
	lanLabel := "局域网远程控制"
	if lanInfo.Enabled {
		lanFlags |= mfChecked
		if len(lanInfo.RemoteURLs) > 0 {
			lanLabel = fmt.Sprintf("局域网遥控 (%s)", lanInfo.RemoteURLs[0])
		} else {
			lanLabel = "局域网远程控制（已开启）"
		}
	}
	appendTrayMenuItem(menu, lanFlags, trayMenuLAN, lanLabel)

	autoStartFlags := mfString
	if t.autoStart.Load() {
		autoStartFlags |= mfChecked
	}
	appendTrayMenuItem(menu, autoStartFlags, trayMenuAutoStart, "随 Windows 开机自启")
	appendTrayMenuItem(menu, mfSeparator, 0, "")
	appendTrayMenuItem(menu, mfString, trayMenuExit, "退出 music-dl")

	var pt winPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(t.hwnd)

	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightAlign|tpmBottomAlign|tpmReturnCmd|tpmRightBtn,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		t.hwnd,
		0,
	)
	_, _, _ = procPostMessageW.Call(t.hwnd, uintptr(wmNull), 0, 0)

	switch cmd {
	case trayMenuShowHide:
		if t.isWindowVisible() {
			t.HideWindow()
		} else {
			t.ShowWindow()
		}
	case trayMenuPlayPause:
		t.dispatchPlayerControl(taskbarActionToggle)
	case trayMenuPrevious:
		t.dispatchPlayerControl(taskbarActionPrevious)
	case trayMenuNext:
		t.dispatchPlayerControl(taskbarActionNext)
	case trayMenuLyrics:
		t.webview.Eval("window.musicDlDesktopLyrics?.setEnabled(!window.musicDlDesktopLyrics.enabled)")
	case trayMenuLyricsLock:
		t.webview.Eval("window.musicDlDesktopLyrics?.toggleLock()")
	case trayMenuLAN:
		go t.handleLanMenuAction()
	case trayMenuAutoStart:
		go t.handleAutoStartToggle()
	case trayMenuExit:
		t.RequestExit()
	}
}

func (t *systemTrayController) handleLanMenuAction() {
	info := web.CurrentLanControlInfo()
	if info.Enabled && len(info.RemoteURLs) > 0 {
		core.OpenBrowser(info.RemoteURLs[0])
		return
	}
	if _, err := web.UpdateDesktopSettings(func(s *core.WebSettings) {
		s.LanControlEnabled = !s.LanControlEnabled
	}); err != nil {
		log.Printf("toggle LAN remote control from tray failed: %v", err)
	}
}

func (t *systemTrayController) handleAutoStartToggle() {
	if _, err := web.UpdateDesktopSettings(func(s *core.WebSettings) {
		s.AutoStart = !s.AutoStart
	}); err != nil {
		log.Printf("toggle Windows autostart from tray failed: %v", err)
	}
}

func appendTrayMenuItem(menu uintptr, flags uintptr, id uintptr, text string) {
	if flags&mfSeparator != 0 {
		_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
		return
	}
	ptr, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	_, _, _ = procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
}

func loadTrayIcon() (uintptr, bool) {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	if hInst != 0 {
		icon, _, _ := procLoadImageW.Call(hInst, trayAppIconRes, imageIcon, 16, 16, lrDefaultColor)
		if icon != 0 {
			return icon, true
		}
	}
	icon, _, _ := procLoadIconW.Call(0, idiApplication)
	return icon, false
}

func trayWindowProc(hwnd, message, wParam, lParam, _ uintptr, _ uintptr) uintptr {
	value, ok := trayByWindow.Load(hwnd)
	if !ok {
		return callDefSubclassProc(hwnd, message, wParam, lParam)
	}
	ctrl, ok := value.(*systemTrayController)
	if !ok {
		return callDefSubclassProc(hwnd, message, wParam, lParam)
	}

	switch uint32(message) {
	case wmClose:
		if !ctrl.exiting.Load() && ctrl.closeToTray.Load() {
			ctrl.HideWindow()
			return 0
		}
		ctrl.removeIcon()
		return callDefSubclassProc(hwnd, message, wParam, lParam)
	case trayCallbackMsg:
		switch uint32(lParam & 0xFFFF) {
		case wmLButtonUp, wmLButtonDblClk:
			ctrl.ShowWindow()
			return 0
		case wmRButtonUp, wmContextMenu:
			ctrl.showContextMenu()
			return 0
		}
	case wmNCDestroy:
		ctrl.Close()
		return callDefSubclassProc(hwnd, message, wParam, lParam)
	default:
		if ctrl.taskbarCreatedMessage != 0 && uint32(message) == ctrl.taskbarCreatedMessage {
			_ = ctrl.addIcon()
			return 0
		}
	}

	return callDefSubclassProc(hwnd, message, wParam, lParam)
}
