package core

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestIOSDownloadDir(t *testing.T) {
	for raw, want := range map[string]string{
		"": "Downloads", "data/downloads": "Downloads", `data\downloads`: "Downloads",
		" Downloads//音乐/ ": "Downloads/音乐", `我的音乐\收藏`: "我的音乐/收藏",
	} {
		if got, err := iosDownloadDir(raw); got != want || err != nil {
			t.Errorf("iosDownloadDir(%q) = %q, %v, want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{".", "..", "/sdcard/Music", `D:\Music`, `..\Library`, "a/../data/downloads", "a\x00b"} {
		if got, err := iosDownloadDir(raw); got != "Downloads" || !errors.Is(err, ErrInvalidWebSettings) {
			t.Errorf("unsafe directory %q: got %q, %v", raw, got, err)
		}
	}
}

func TestIOSDownloadAfterContainerChange(t *testing.T) {
	parent := t.TempDir()
	documents := filepath.Join(parent, "Documents")
	if err := os.Mkdir(documents, 0755); err != nil {
		t.Fatal(err)
	}
	dir, err := iosDownloadDir(DefaultWebDownloadDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(parent)
	if err := os.Chdir(documents); err != nil {
		t.Fatal(err)
	}
	result, err := saveDownloadedSongToFileWithLyricSidecar(&DownloadedSong{
		Filename: "专辑/歌曲.mp3", Data: []byte("audio"),
	}, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(parent); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(documents, "moved"); err != nil {
		t.Fatal(err)
	}
	t.Chdir("moved")
	if got, err := os.ReadFile(result.SavedPath); err != nil || string(got) != "audio" || filepath.IsAbs(result.SavedPath) {
		t.Fatalf("saved path %q did not survive container move: %v", result.SavedPath, err)
	}
}
