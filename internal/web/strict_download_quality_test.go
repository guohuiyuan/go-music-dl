package web

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

func TestStrictDownloadQualitySettingAndUIWiring(t *testing.T) {
	_ = core.CloseConfigDB()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	t.Cleanup(func() { _ = core.CloseConfigDB() })

	settings := core.GetWebSettings()
	if settings.StrictDownloadQuality {
		t.Fatal("default StrictDownloadQuality should be false")
	}

	settings.StrictDownloadQuality = true
	if err := core.SaveWebSettings(settings); err != nil {
		t.Fatalf("SaveWebSettings: %v", err)
	}
	if !core.GetWebSettings().StrictDownloadQuality {
		t.Fatal("StrictDownloadQuality did not persist as true")
	}

	strictErr := fmt.Errorf("%w (lossless): qq lossless missing", core.ErrStrictAudioQualityUnavailable)
	if canSwitchDownload(strictErr) {
		t.Fatal("canSwitchDownload must NOT switch sources on ErrStrictAudioQualityUnavailable")
	}

	modalsHTML, err := os.ReadFile(filepath.Join("templates", "partials", "modals.html"))
	if err != nil {
		t.Fatalf("read modals.html: %v", err)
	}
	if !strings.Contains(string(modalsHTML), `id="setting-strict-download-quality"`) {
		t.Fatal("modals.html missing setting-strict-download-quality toggle")
	}

	appJS, err := os.ReadFile(filepath.Join("templates", "static", "js", "app.js"))
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	for _, token := range []string{
		"strictDownloadQuality: false",
		`raw.strictDownloadQuality === "boolean"`,
		`"setting-strict-download-quality"`,
	} {
		if !strings.Contains(string(appJS), token) {
			t.Fatalf("app.js missing %s", token)
		}
	}
}

func TestQueuedDownloadDoesNotAutoSwitchOnStrictQualityUnavailable(t *testing.T) {
	_ = core.CloseConfigDB()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	t.Cleanup(func() { _ = core.CloseConfigDB() })

	settings := core.GetWebSettings()
	settings.AutoSwitchInvalidSources = true
	settings.StrictDownloadQuality = true
	if err := core.SaveWebSettings(settings); err != nil {
		t.Fatalf("SaveWebSettings: %v", err)
	}

	origDownload := queueDownloadWithDedupCheck
	t.Cleanup(func() { queueDownloadWithDedupCheck = origDownload })

	calls := 0
	queueDownloadWithDedupCheck = func(song *model.Song, outDir string, withCover, withLyrics bool, filenameTemplate string, dedupSet core.DownloadDedupIndex) (*core.DownloadedSong, error) {
		calls++
		return nil, fmt.Errorf("%w (lossless): missing flac", core.ErrStrictAudioQualityUnavailable)
	}

	_, err := processQueuedDownload(core.DownloadTaskInput{
		Song:      model.Song{ID: "song-1", Source: "qq", Name: "Test", Artist: "Artist"},
		Directory: t.TempDir(),
	})
	if !errors.Is(err, core.ErrStrictAudioQualityUnavailable) {
		t.Fatalf("processQueuedDownload error = %v, want ErrStrictAudioQualityUnavailable", err)
	}
	if calls != 1 {
		t.Fatalf("download calls = %d, want 1 (must not auto-switch to another source)", calls)
	}
}
