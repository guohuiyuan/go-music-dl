//go:build windows

package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/go-music-dl/internal/appshell"
	"github.com/guohuiyuan/go-music-dl/internal/web"
	"github.com/jchv/go-webview2"
)

func main() {
	dataDir, err := prepareDesktopDataDir()
	if err != nil {
		log.Fatalf("desktop data directory setup failed: %v", err)
	}

	settings := core.GetWebSettings()
	if settings.AutoStart {
		if err := syncWindowsAutoStart(true, settings.StartMinimized); err != nil {
			log.Printf("sync Windows autostart failed: %v", err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), appshell.ReadyTimeout)
	defer cancel()

	target, err := appshell.StartDesktopServerAndWait(ctx, appshell.DefaultPort)
	if err != nil {
		log.Printf("desktop server startup probe failed: %v", err)
		target = appshell.StartupErrorDataURL(err.Error(), target)
	}

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  "music-dl-desktop-go",
			Width:  1350,
			Height: 780,
			IconId: 2, // icon resource id
			Center: true,
		},
	})
	if w == nil {
		//引导下载 webview2
		user32 := syscall.NewLazyDLL("user32.dll")

		title, _ := syscall.UTF16PtrFromString("Error!")
		text, _ := syscall.UTF16PtrFromString("打开Webview2失败！请下载相关Window组件后再试。\n点击确定前往下载,下载地址:https://developer.microsoft.com/microsoft-edge/webview2/")

		// 参数：父窗口句柄(0), 消息文本, 标题, 按钮类型(0=仅确定)
		ret, _, _ := user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x00000001)
		// 根据返回值执行操作IDOK = 1, IDCANCEL = 2
		if int(ret) == 1 {
			_ = exec.Command("cmd", "/c", "start", "https://developer.microsoft.com/microsoft-edge/webview2/").Start()
		}
		log.Fatalln("Failed to load webview.")
	}
	defer w.Destroy()
	w.SetSize(1350, 780, webview2.Hint(webview2.HintNone))
	taskbarToolbar, err := installTaskbarToolbar(w)
	if err != nil {
		log.Printf("taskbar thumbnail toolbar is unavailable: %v", err)
	} else {
		defer taskbarToolbar.Close()
	}
	lyrics, err := installDesktopLyrics(w, dataDir)
	if err != nil {
		log.Printf("desktop lyrics are unavailable: %v", err)
	} else {
		defer lyrics.close()
	}
	trayController, err := installSystemTray(w, settings, lyrics)
	if err != nil {
		log.Printf("system tray is unavailable: %v", err)
	} else {
		defer trayController.Close()
		web.SetDesktopSettingsObserver(trayController.ApplySettings)
		defer web.SetDesktopSettingsObserver(nil)
	}
	w.Navigate(target)
	if trayController != nil && (startupArgsMinimized(os.Args[1:]) || settings.StartMinimized) {
		trayController.HideWindow()
	}
	w.Run()
}
