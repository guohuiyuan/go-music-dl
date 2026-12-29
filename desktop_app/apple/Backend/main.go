// Package main embeds the MusicDL server in the iOS application process.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/go-music-dl/internal/appshell"
	"github.com/guohuiyuan/go-music-dl/internal/web"
)

func main() {}

type session struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	Error string `json:"error,omitempty"`
}

var server struct {
	sync.Mutex
	session session
	health  string
	run     context.Context
}

// Bind before starting the queue. Never probe or navigate to another process
// that happened to win the preferred port.
func listen() (*net.TCPListener, error) {
	addr := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}
	addr.Port, _ = strconv.Atoi(appshell.DefaultPort)
	l, err := net.ListenTCP("tcp4", addr)
	if err != nil {
		addr.Port = 0
		return net.ListenTCP("tcp4", addr)
	}
	return l, nil
}

func configure(support, cache, documents string) (string, error) {
	for _, dir := range []string{support, cache, documents} {
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("iOS requires absolute storage paths")
		}
	}
	downloads := filepath.Join(documents, "Downloads")
	for _, dir := range []string{support, cache, downloads} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
	}
	// Upstream resolves iOS download paths relative to Documents.
	if err := os.Chdir(documents); err != nil {
		return "", err
	}
	for key, value := range map[string]string{
		"MUSIC_DL_CONFIG_DB":    filepath.Join(support, "settings.db"),
		"MUSIC_DL_COOKIE_FILE":  filepath.Join(support, "cookies.json"),
		"MUSIC_DL_FAVORITES_DB": filepath.Join(support, "data", "favorites.db"),
		"TMPDIR":                cache,
	} {
		if err := os.Setenv(key, value); err != nil {
			return "", err
		}
	}
	const relative = "Downloads"
	if _, err := os.Stat(core.ConfigDBPath()); os.IsNotExist(err) {
		settings := core.GetWebSettings()
		settings.DownloadDir = relative
		settings.DownloadToLocal = true
		settings.DownloadLyricsToLocal = true
		restrictSettings(&settings, relative)
		if err := core.SaveWebSettings(settings); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	return relative, nil
}

func start(support, cache, documents string) (session, error) {
	server.Lock()
	defer server.Unlock()
	if server.run == nil || server.run.Err() != nil {
		dir, err := configure(support, cache, documents)
		if err != nil {
			return session{}, err
		}
		l, err := listen()
		if err != nil {
			return session{}, err
		}
		port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
		secret := make([]byte, 32)
		rand.Read(secret)
		token := hex.EncodeToString(secret)
		server.session = session{URL: appshell.AppURL(port), Token: token}
		server.health = appshell.HealthURL(port)
		run, stop := context.WithCancelCause(context.Background())
		server.run = run
		go func() {
			// InitDB and template initialization can panic. Turn a failed
			// startup into a retryable error rather than crashing UIKit.
			defer func() {
				if failure := recover(); failure != nil {
					stop(fmt.Errorf("MusicDL initialization failed: %v", failure))
				} else {
					stop(errors.New("MusicDL server stopped"))
				}
			}()
			web.ServeEmbedded(l, guard(l.Addr().String(), token, dir))
		}()
	}
	ctx, cancel := context.WithTimeout(server.run, appshell.ReadyTimeout)
	defer cancel()
	err := appshell.WaitForURL(ctx, server.health)
	if cause := context.Cause(server.run); cause != nil {
		return session{}, cause
	}
	if err != nil {
		return session{}, fmt.Errorf("MusicDL startup: %w", err)
	}
	return server.session, nil
}
