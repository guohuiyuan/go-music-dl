//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/guohuiyuan/go-music-dl/desktop"
	"github.com/jchv/go-webview2"
)

const lyricsSubclassID = 0xE003

// All state lives on the main WebView's UI thread. In particular, defer
// creation of the second WebView until after the player IPC callback returns.
type desktopLyrics struct {
	player         webview2.WebView
	main, subclass uintptr
	positionFile   string
	overlay        *lyricsWindow

	enabled, locked bool
	available       bool // the player has timed lyrics
	ready           bool // the overlay has installed its message handler
	active          bool // the player is forwarding its clock to the overlay
	closed          bool
}

func installDesktopLyrics(player webview2.WebView, dir string) (*desktopLyrics, error) {
	l := &desktopLyrics{
		player:       player,
		main:         uintptr(player.Window()),
		positionFile: filepath.Join(dir, "lyrics-position.txt"),
	}
	l.subclass = syscall.NewCallback(l.mainProc)
	if ok, _, err := procSetWindowSubclass.Call(l.main, l.subclass, lyricsSubclassID, 0); ok == 0 {
		return nil, fmt.Errorf("SetWindowSubclass(lyrics): %w", err)
	}
	if err := player.Bind("musicDlLyricsMessage", func(message string) {
		player.Dispatch(func() { l.onPlayer(message) })
	}); err != nil {
		l.close()
		return nil, err
	}
	player.Init(desktop.LyricsBridge)
	return l, nil
}

func (l *desktopLyrics) mainProc(hwnd, msg, wp, lp, _, _ uintptr) uintptr {
	switch uint32(msg) {
	case 0x0005, 0x0018: // WM_SIZE, WM_SHOWWINDOW (before the visibility flag changes)
		l.player.Dispatch(l.sync)
	case wmNCDestroy:
		l.close()
	}
	return callDefSubclassProc(hwnd, msg, wp, lp)
}

func (l *desktopLyrics) close() {
	if l.closed {
		return
	}
	l.closed = true
	procRemoveWindowSubclass.Call(l.main, l.subclass, lyricsSubclassID)
	if l.overlay != nil {
		l.overlay.hide(l.positionFile)
		l.overlay.destroy()
	}
}

func (l *desktopLyrics) onPlayer(message string) {
	if l.closed {
		return
	}
	switch {
	case strings.HasPrefix(message, "settings|"):
		enabled, locked, ok := strings.Cut(strings.TrimPrefix(message, "settings|"), "|")
		if !ok || (enabled != "0" && enabled != "1") || (locked != "0" && locked != "1") {
			return
		}
		l.enabled, l.locked = enabled == "1", locked == "1"
		if !l.enabled {
			l.available = false
		}
		if l.overlay != nil {
			l.overlay.lock(l.locked)
			if l.ready && l.locked {
				l.overlay.post(`{"locked":true}`)
			}
		}
	case message == "available":
		l.available = l.enabled
	case message == "clear":
		l.available = false
	case strings.HasPrefix(message, "data|"):
		if l.active {
			l.overlay.post(strings.TrimPrefix(message, "data|"))
		}
		return
	default:
		return
	}
	l.sync()
}

func (l *desktopLyrics) sync() {
	if l.closed || (!l.active && (!l.enabled || !l.available)) {
		return
	}
	visible, _, _ := procIsWindowVisible.Call(l.main)
	iconic, _, _ := procIsIconic.Call(l.main)
	wanted := l.enabled && l.available && (visible == 0 || iconic != 0)
	if wanted && l.overlay == nil {
		overlay, err := newLyricsWindow(l.positionFile, func(message string) {
			l.player.Dispatch(func() { l.onOverlay(message) })
		})
		if err != nil {
			log.Printf("open desktop lyrics: %v", err)
			l.available = false
			return
		}
		l.overlay = overlay
		l.overlay.lock(l.locked)
	}
	active := wanted && l.ready
	if l.active == active {
		return
	}
	l.active = active
	if !active {
		l.overlay.hide(l.positionFile)
		l.overlay.post(`{"stop":true}`)
	}
	l.player.Eval(fmt.Sprintf("window.musicDlDesktopLyrics?.setActive(%t)", active))
}

func (l *desktopLyrics) onOverlay(message string) {
	if l.closed || l.overlay == nil {
		return
	}
	if message == "ready" {
		l.ready = true
		l.sync()
		return
	}
	if !l.active {
		return
	}
	switch message {
	case "show":
		l.overlay.show()
		return
	case "hide":
		l.overlay.hide(l.positionFile)
		return
	case "close":
		l.player.Eval("window.musicDlDesktopLyrics?.setEnabled(false)")
		return
	}
	if l.locked || !l.overlay.visible() {
		return
	}
	switch taskbarAction(message) {
	case taskbarActionPrevious, taskbarActionToggle, taskbarActionNext:
		l.player.Eval(taskbarControlScript(taskbarAction(message)))
	case "lock":
		l.player.Eval("window.musicDlDesktopLyrics?.toggleLock()")
	default:
		if offset, ok := lyricsDragOffset(message); ok {
			l.overlay.drag(offset)
		}
	}
}

func lyricsDragOffset(message string) (winPoint, bool) {
	coords, ok := strings.CutPrefix(message, "drag|")
	if !ok {
		return winPoint{}, false
	}
	sx, sy, ok := strings.Cut(coords, "|")
	x, errX := strconv.ParseUint(sx, 10, 16)
	y, errY := strconv.ParseUint(sy, 10, 16)
	return winPoint{int32(x), int32(y)}, ok && errX == nil && errY == nil
}

// The Go WebView API exposes Eval but no PostWebMessageAsJSON. Quote the
// complete payload as a string; never interpret lyric text as source code.
func lyricsScript(payload string) string {
	if !json.Valid([]byte(payload)) {
		return ""
	}
	quoted, _ := json.Marshal(payload)
	return "receiveLyrics(JSON.parse(" + string(quoted) + "))"
}
