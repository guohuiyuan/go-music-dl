package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
)

var appDownloadDir atomic.Pointer[string]

// ConfigureAppDownloads is only called by the desktop/mobile host. Keep
// CLI, Docker and standalone server paths relative to their working directory.
func ConfigureAppDownloads() {
	if runtime.GOOS == "ios" {
		return // relative to Documents, see iosDownloadDir
	}
	if runtime.GOOS == "android" {
		root := os.Getenv("EXTERNAL_STORAGE")
		if !filepath.IsAbs(root) {
			root = "/sdcard"
		}
		// The storage permission prompt is shown after the server starts.
		dir := filepath.Join(root, "Music", "MusicDL")
		appDownloadDir.Store(&dir)
		return
	}
	configureDesktopDownloads(systemMusicDir())
}

func configureDesktopDownloads(music string) {
	// A previous installation may already have a local library here.
	if _, err := os.Stat(DefaultWebDownloadDir); !os.IsNotExist(err) {
		return
	}
	if !filepath.IsAbs(music) {
		return
	}
	dir := filepath.Join(music, "MusicDL")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}
	probe, err := os.CreateTemp(dir, ".musicdl-write-*")
	if err != nil {
		return
	}
	probe.Close()
	os.Remove(probe.Name())
	appDownloadDir.Store(&dir)
}

func systemMusicDir() string {
	if runtime.GOOS == "windows" && windowsMusicDir != nil {
		if dir := windowsMusicDir(); dir != "" {
			return dir
		}
	}
	if runtime.GOOS == "linux" {
		if out, err := exec.Command("xdg-user-dir", "MUSIC").Output(); err == nil {
			if dir := strings.TrimSpace(string(out)); filepath.IsAbs(dir) {
				return dir
			}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Music")
}

var windowsMusicDir func() string
