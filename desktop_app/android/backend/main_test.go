package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guohuiyuan/go-music-dl/core"
)

// Run in a child process because the actual desktop server, database and working
// directory are process-scoped, just as they are on Android.
func TestAndroidStartup(t *testing.T) {
	dir := os.Getenv("MUSICDL_STARTUP_TEST_DIR")
	if dir == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestAndroidStartup$")
		cmd.Env = append(os.Environ(), "MUSICDL_STARTUP_TEST_DIR="+t.TempDir())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("startup: %v\n%s", err, out)
		}
		return
	}
	for _, name := range []string{"libffmpeg.so", "libffprobe.so", "libc++_shared.so"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0755); err != nil {
			t.Fatal(err)
		}
	}
	target, err := start(dir, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(target, "http://127.0.0.1:") || !strings.HasSuffix(target, "/music/") {
		t.Fatalf("invalid start URL %q", target)
	}
	if core.ConfigDBPath() != filepath.Join(dir, "settings.db") || os.Getenv("MUSIC_DL_COOKIE_FILE") != filepath.Join(dir, "cookies.json") {
		t.Fatal("wrong Android storage paths")
	}
	if _, err := os.Stat(core.ConfigDBPath()); err != nil {
		t.Fatal(err)
	}
	if p, err := core.ResolveFFmpegPath(); err != nil || p != filepath.Join(dir, "libffmpeg.so") {
		t.Fatalf("ffmpeg %q: %v", p, err)
	}
	if p, err := core.ResolveFFprobePath(); err != nil || p != filepath.Join(dir, "libffprobe.so") {
		t.Fatalf("ffprobe %q: %v", p, err)
	}
	if !core.GetWebSettings().DownloadToLocal {
		t.Fatal("local downloads disabled")
	}
	again, err := start(dir, dir, dir)
	if err != nil || again != target {
		t.Fatalf("restart: %q %v", again, err)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	// Match the initial WebView read. Full quality probes depend on remote providers.
	const settings = "settings?local=1"
	for _, endpoint := range []string{"healthz", "app.js", settings, ""} {
		resp, err := client.Get(target + endpoint)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || len(body) == 0 {
			t.Fatalf("%s: %s %v", endpoint, resp.Status, err)
		}
		if endpoint == settings {
			var payload core.WebSettings
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatalf("decode Android settings: %v", err)
			}
			if !payload.DownloadToLocal {
				t.Fatal("settings response disabled Android local downloads")
			}
		}
	}
}
