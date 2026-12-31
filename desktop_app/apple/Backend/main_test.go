package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/go-music-dl/internal/appshell"
)

// The server owns process globals, its working directory and an open SQLite DB.
// Exercise the real startup and clean up after the child exits, like iOS does.
func TestEmbeddedServer(t *testing.T) {
	root := os.Getenv("MUSICDL_IOS_TEST_ROOT")
	if root == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestEmbeddedServer$", "-test.timeout=40s")
		cmd.Env = append(os.Environ(), "MUSICDL_IOS_TEST_ROOT="+t.TempDir())
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %s", err, output)
		}
		return
	}
	if _, err := configure("relative", root, root); err == nil {
		t.Fatal("accepted relative path")
	}
	if busy, err := net.Listen("tcp4", "127.0.0.1:"+appshell.DefaultPort); err == nil {
		defer busy.Close()
	}
	support := filepath.Join(root, "Library", "Application Support")
	docs := filepath.Join(root, "Documents")
	boot := func() session {
		s, err := start(support, filepath.Join(root, "Caches"), docs)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := boot()
	if s != boot() || s.URL == appshell.AppURL(appshell.DefaultPort) || len(s.Token) != 64 {
		t.Fatal("invalid session or port reuse")
	}
	if core.ConfigDBPath() != filepath.Join(support, "settings.db") ||
		os.Getenv("MUSIC_DL_FAVORITES_DB") != filepath.Join(support, "favorites.db") ||
		os.Getenv("MUSIC_DL_COOKIE_FILE") != filepath.Join(support, "cookies.json") {
		t.Fatal("wrong storage paths")
	}
	cfg := core.GetWebSettings()
	downloads := filepath.Join(docs, "Downloads")
	if !cfg.DownloadToLocal || cfg.EmbedDownload || cfg.DownloadDir != "Downloads" {
		t.Fatal("invalid defaults")
	}
	client := &http.Client{Timeout: 8 * time.Second}
	request := func(path, body, token, origin, byteRange string, want int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req, err := http.NewRequest(method, s.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if byteRange != "" {
			req.Header.Set("Range", byteRange)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if path == "healthz" && resp.Header.Get("X-MusicDL-Instance") != fmt.Sprintf("%x", sha256.Sum256([]byte(s.Token))) {
			t.Fatal("incorrect server fingerprint")
		}
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("%s: got %d want %d, %v", path, resp.StatusCode, want, err)
		}
		return string(data)
	}
	request("healthz", "", "", "", "", 200)
	request("local_music/reveal", "{}", s.Token, strings.TrimSuffix(s.URL, "/music/"), "", 400)
	request("open_download_dir", "{}", "", "", "", 401)
	request("local_music/reveal", "{}", "", "", "", 401)
	request("cookies", "", "", "", "", 401)
	request("settings", "", "invalid", "", "", 401)
	request("settings", "", s.Token, "https://example.com", "", 403)
	if !strings.Contains(request("", "", s.Token, "", "", 200), "/music/app.js") {
		t.Fatal("missing embedded UI")
	}
	request("videogen/init", "{}", s.Token, "", "", 501)
	request("api/downloads/queue", `{"songs":[{"embed":true}]}`, s.Token, "", "", 501)
	if err := os.WriteFile(filepath.Join(downloads, "sample.mp3"), []byte("0123456789"), 0600); err != nil {
		t.Fatal(err)
	}
	stream := "download?source=local&stream=1&id=" + base64.RawURLEncoding.EncodeToString([]byte("sample.mp3"))
	if got := request(stream, "", s.Token, "", "bytes=2-5", 206); got != "2345" {
		t.Fatal("incorrect range")
	}
}

func TestRelativeDownloadDir(t *testing.T) {
	for raw, want := range map[string]string{"Downloads/Albums": "Downloads/Albums", "../Library": "Downloads", "": "Downloads"} {
		s := core.WebSettings{DownloadDir: raw}
		restrictSettings(&s, "Downloads")
		if s.DownloadDir != want {
			t.Errorf("%q: got %q, want %q", raw, s.DownloadDir, want)
		}
	}
}

// Don't hit live music-provider quality probes in the settings response.
func TestSettingsPolicy(t *testing.T) {
	const dir = "Downloads"
	req := httptest.NewRequest("POST", "http://127.0.0.1:37777/music/settings", strings.NewReader(`{"embedDownload":true,"lanControlEnabled":true,"downloadDir":"/tmp","bluetoothLyric":true}`))
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "valid"})
	var saved core.WebSettings
	handler := guard(req.Host, "valid", dir)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("forwarded credentials")
		}
		if err := json.NewDecoder(r.Body).Decode(&saved); err != nil {
			t.Fatal(err)
		}
	}))
	handler.ServeHTTP(httptest.NewRecorder(), req)
	if saved.EmbedDownload || saved.LanControlEnabled || !saved.BluetoothLyric || saved.DownloadDir != dir {
		t.Fatal("invalid saved settings")
	}
}
