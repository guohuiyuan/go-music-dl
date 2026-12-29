// Package main runs the Go backend in the Android app process through JNI.
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/go-music-dl/internal/appshell"
)

func main() {}

func configure(files, cache, libs string) error {
	if !filepath.IsAbs(files) || !filepath.IsAbs(cache) || !filepath.IsAbs(libs) {
		return fmt.Errorf("Android storage paths must be absolute")
	}
	// The web backend also uses relative paths such as data/downloads and data/video_output.
	if err := os.Chdir(files); err != nil {
		return err
	}
	for key, value := range map[string]string{
		"MUSIC_DL_CONFIG_DB":   filepath.Join(files, "settings.db"),
		"MUSIC_DL_COOKIE_FILE": filepath.Join(files, "cookies.json"),
		"TMPDIR":               cache,
	} {
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	ffmpeg := filepath.Join(libs, "libffmpeg.so")
	if _, err := os.Stat(ffmpeg); err == nil {
		for key, value := range map[string]string{
			"MUSIC_DL_FFMPEG":  ffmpeg,
			"MUSIC_DL_FFPROBE": filepath.Join(libs, "libffprobe.so"),
			"LD_LIBRARY_PATH":  libs + string(os.PathListSeparator) + os.Getenv("LD_LIBRARY_PATH"),
		} {
			if err := os.Setenv(key, value); err != nil {
				return err
			}
		}
	}
	// Apply Android defaults only on the first launch, never overwrite a user's settings.
	if _, err := os.Stat(core.ConfigDBPath()); os.IsNotExist(err) {
		settings := core.GetWebSettings()
		settings.DownloadToLocal = true
		return core.SaveWebSettings(settings)
	}
	return nil
}

// Keep one server for the process, including Activity recreation and startup retries.
var server struct {
	sync.Mutex
	port string
}

func start(files, cache, libs string) (string, error) {
	server.Lock()
	defer server.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), appshell.ReadyTimeout)
	defer cancel()
	if server.port != "" {
		return appshell.AppURL(server.port), appshell.WaitForServerReady(ctx, server.port)
	}
	if err := configure(files, cache, libs); err != nil {
		return "", err
	}
	// Prefer a stable WebView origin, but don't attach to an already running server.
	listener, err := net.Listen("tcp4", "127.0.0.1:"+appshell.DefaultPort)
	if err != nil {
		listener, err = net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return "", err
		}
	}
	server.port = strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	listener.Close()
	return appshell.StartDesktopServerAndWait(ctx, server.port)
}
