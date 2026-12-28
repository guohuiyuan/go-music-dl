package web

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/guohuiyuan/go-music-dl/core"
)

func TestUpdateTargets(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("LOCALAPPDATA", dir)
	goApp := filepath.Join(dir, "music-dl-desktop-go")
	rust := filepath.Join(dir, "music-dl-desktop-rust")
	cli := filepath.Join(dir, "music-dl")
	image := filepath.Join(dir, "player.AppImage")
	tests := map[string]*desktopInstaller{
		"music-dl-desktop-go-linux-amd64.AppImage":   unixDesktopInstaller("linux", "amd64", goApp, image),
		"music-dl-desktop-rust-linux-amd64.AppImage": unixDesktopInstaller("linux", "amd64", rust, image),
		"music-dl-desktop-go_linux_amd64.tar.gz":     unixDesktopInstaller("linux", "amd64", goApp, ""),
		"music-dl-desktop-go-macos-arm64.pkg":        unixDesktopInstaller("darwin", "arm64", goApp, ""),
		"music-dl-desktop-rust-macos-amd64.pkg":      unixDesktopInstaller("darwin", "amd64", rust, ""),
		"go-music-dl_linux_armv7.tar.gz":             cliInstaller("linux", "armv7", cli),
		"go-music-dl_darwin_arm64.tar.gz":            cliInstaller("darwin", "arm64", cli),
		"go-music-dl_windows_amd64.zip":              cliInstaller("windows", "amd64", cli+".exe"),
	}
	for want, d := range tests {
		if d == nil || d.archive != want {
			t.Errorf("wrong selection for %s", want)
		}
	}
	if unixDesktopInstaller("linux", "arm64", goApp, image) != nil || unixDesktopInstaller("linux", "amd64", rust, "") != nil {
		t.Fatal("unsupported platform offered update")
	}
	for arch, asset := range map[string]string{"arm64": "music-dl_arm64-v8a.apk", "amd64": "music-dl_x86_64.apk", "386": "music-dl.apk", "arm": "music-dl.apk"} {
		if androidUpdateAsset(arch) != asset {
			t.Errorf("wrong APK for %s", arch)
		}
	}
}

func TestUpdateArchives(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "music-dl.exe")
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{"README.md", "LICENSE", "music-dl.exe"} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "archive")
	if err := os.WriteFile(archive, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := extractUpdate(archive, target); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != "music-dl.exe" {
		t.Fatal("wrong zip payload")
	}
	if _, err := os.Stat(filepath.Join(dir, "LICENSE")); !os.IsNotExist(err) {
		t.Fatal("extracted metadata")
	}

	for _, kind := range []byte{tar.TypeReg, tar.TypeSymlink} {
		buf.Reset()
		gz := gzip.NewWriter(&buf)
		w := tar.NewWriter(gz)
		d := unixDesktopInstaller("linux", "amd64", filepath.Join(dir, "music-dl-desktop-go"), "")
		header := &tar.Header{Name: "music-dl-desktop-go_linux_amd64/usr/bin/music-dl-desktop-go", Typeflag: kind, Mode: 0755}
		if kind == tar.TypeReg {
			header.Size = 3
		} else {
			header.Linkname = "../foreign"
		}
		if err := w.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if kind == tar.TypeReg {
			if _, err := io.WriteString(w, "new"); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(archive, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		next := filepath.Join(t.TempDir(), "next")
		err := extractTarUpdate(archive, next, d.entry)
		if kind == tar.TypeSymlink {
			if err == nil {
				t.Fatal("accepted a link")
			}
		} else if err != nil {
			t.Fatal(err)
		} else if b, err := os.ReadFile(next); err != nil || string(b) != "new" {
			t.Fatal("wrong tar payload")
		}
	}
}

func TestUpdateHandoffAndAppImage(t *testing.T) {
	dir := t.TempDir()
	payload := []byte("official package")
	previous := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = previous })
	downloads := 0
	http.DefaultClient = &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
		downloads++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(payload))}, nil
	})}
	asset := githubAsset{Name: "music-dl.apk", Size: int64(len(payload)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(payload)), BrowserDownloadURL: core.DefaultUpdateRepoURL + "/releases/download/v2.0.0/music-dl.apk"}
	opened := 0
	d := &desktopInstaller{archive: asset.Name, cacheDir: dir, openPackage: func(path string) error {
		if !verifiedPackage(path, asset) {
			t.Fatal("installer given an unverified package")
		}
		opened++
		return nil
	}}
	for i := 0; i < 2; i++ {
		if err := d.apply(context.Background(), asset); err != nil {
			t.Fatal(err)
		}
	}
	if opened != 2 || downloads != 1 || d.progress.Load() != 100 {
		t.Fatal("verified retry should reuse the APK")
	}
	if err := os.WriteFile(filepath.Join(dir, asset.Name), bytes.Repeat([]byte{'x'}, len(payload)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.apply(context.Background(), asset); err != nil || downloads != 2 {
		t.Fatal("failed to replace corrupted cache", err)
	}
	image := filepath.Join(dir, "player.AppImage")
	if err := os.WriteFile(image, []byte("old"), 0755); err != nil {
		t.Fatal(err)
	}
	app := unixDesktopInstaller("linux", "amd64", filepath.Join(dir, "music-dl-desktop-rust"), image)
	asset.Name = app.archive
	asset.BrowserDownloadURL = core.DefaultUpdateRepoURL + "/releases/download/v2.0.0/" + asset.Name
	if err := app.apply(context.Background(), asset); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(image)
	if err != nil || !verifiedPackage(image, asset) || (runtime.GOOS != "windows" && info.Mode()&0111 == 0) {
		t.Fatal("AppImage not correctly replaced")
	}
}

func TestComposeProjectNameAndUpdateCommand(t *testing.T) {
	if got := ComposeUpdateCommand(""); got != "docker compose up -d --pull always --no-deps music-dl" {
		t.Fatalf("default ComposeUpdateCommand = %q", got)
	}
	if got := ComposeUpdateCommand("music-dl"); got != "docker compose -p music-dl up -d --pull always --no-deps music-dl" {
		t.Fatalf("named ComposeUpdateCommand = %q", got)
	}
	if got := ComposeUpdateCommand("  my_stack-01  "); got != "docker compose -p my_stack-01 up -d --pull always --no-deps music-dl" {
		t.Fatalf("trimmed ComposeUpdateCommand = %q", got)
	}
	for _, invalid := range []string{"My-nas", "my-NAS", "-leading", "_leading", "a b", "music;rm -rf /", "a/b", "music$(id)"} {
		if _, err := ValidateComposeProjectName(invalid); err == nil {
			t.Fatalf("ValidateComposeProjectName(%q) expected error, got nil", invalid)
		}
		if got := ComposeUpdateCommand(invalid); got != "docker compose up -d --pull always --no-deps music-dl" {
			t.Fatalf("ComposeUpdateCommand(%q) = %q, want fallback without -p", invalid, got)
		}
	}

	t.Setenv("MUSIC_DL_CONTAINER", "1")
	t.Setenv("COMPOSE_PROJECT_NAME", "")
	if _, _, err := UpdateCLI(context.Background(), false, ""); err == nil || !strings.Contains(err.Error(), "-p <项目名>") {
		t.Fatalf("container UpdateCLI without project = %v", err)
	}

	t.Setenv("COMPOSE_PROJECT_NAME", "music-dl")
	if _, _, err := UpdateCLI(context.Background(), false, ""); err == nil || !strings.Contains(err.Error(), "docker compose -p music-dl up -d --pull always --no-deps music-dl") {
		t.Fatalf("container UpdateCLI with project = %v", err)
	}

	t.Setenv("COMPOSE_PROJECT_NAME", "bad;cmd")
	if got := ConfiguredComposeProjectName(); got != "" {
		t.Fatalf("ConfiguredComposeProjectName with invalid env = %q, want empty", got)
	}
}
