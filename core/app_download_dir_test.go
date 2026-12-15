package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopMusicFolder(t *testing.T) {
	t.Chdir(t.TempDir())
	defer appDownloadDir.Store(appDownloadDir.Load())
	music := filepath.Join(t.TempDir(), "音乐")
	configureDesktopDownloads(music)
	want := filepath.Join(music, "MusicDL")
	if got := defaultWebSettings().DownloadDir; got != want {
		t.Fatalf("default dir = %q, want %q", got, want)
	}
	if entries, err := os.ReadDir(want); err != nil || len(entries) != 0 {
		t.Fatalf("expected empty writable folder, got %v, %v", entries, err)
	}
	if got := normalizeWebDownloadDir("custom"); got != "custom" {
		t.Fatalf("overrode custom dir: %s", got)
	}
}

func TestDesktopKeepsExistingLibraryAndFallsBack(t *testing.T) {
	t.Chdir(t.TempDir())
	defer appDownloadDir.Store(appDownloadDir.Load())
	if err := os.WriteFile("blocked", []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	configureDesktopDownloads(filepath.Join(cwd, "blocked"))
	if got := defaultWebSettings().DownloadDir; got != DefaultWebDownloadDir {
		t.Fatalf("missing fallback: %s", got)
	}
	if err := os.MkdirAll(DefaultWebDownloadDir, 0755); err != nil {
		t.Fatal(err)
	}
	configureDesktopDownloads(t.TempDir())
	if got := defaultWebSettings().DownloadDir; got != DefaultWebDownloadDir {
		t.Fatalf("lost existing library: %s", got)
	}
}
