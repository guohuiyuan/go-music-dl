package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohuiyuan/music-lib/model"
)

func TestFilenameNormalizesAlbumArtistAliases(t *testing.T) {
	newDownloadDedupTestDB(t)
	for _, enabled := range []bool{true, false} {
		if err := SaveWebSettings(WebSettings{NormalizeChineseVariants: enabled}); err != nil {
			t.Fatal(err)
		}
		expected := "久石讓"
		if enabled {
			expected = "久石让"
		}
		for _, key := range []string{"albumArtist", "album_artist", "album artist", "albumartist", "album-artist", "missing"} {
			s := &model.Song{Artist: "久石讓", Name: "Test", Extra: map[string]string{key: "久石讓"}}
			if got := BuildDownloadFilename(s, "flac", "{album_artist}/{name}"); got != filepath.Join(expected, "Test.flac") || s.Extra[key] != "久石讓" {
				t.Fatalf("%v %s: %s", enabled, key, got)
			}
		}
	}
}

func TestPlaylistFollowsQueueOrderAndLocalPaths(t *testing.T) {
	q := testDownloadQueue(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "测试"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"测试/一.mp3", "two.flac", "local.wav", "Mix.m3u8"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	inputs := queueInputs(3)
	for i := range inputs {
		inputs[i].Directory = dir
	}
	if n, err := q.Enqueue("prior", inputs[:1]); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	export := DownloadTaskInput{Directory: dir, Song: model.Song{Name: "Mix"}, Playlist: []PlaylistEntry{{Index: 1}, {Local: "local.wav"}, {Index: 0}, {Index: 2}, {Local: "../oops.mp3"}, {Local: "bad\n.mp3"}}}
	if n, err := q.EnqueuePlaylist("batch", inputs, &export); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := q.EnqueuePlaylist("batch", inputs, &export); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	if err := CloseConfigDB(); err != nil {
		t.Fatal(err)
	}
	q, err := OpenDownloadQueue()
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range []DownloadTaskResult{
		{Status: DownloadStatusSuccess, Path: filepath.Join(dir, "测试", "一.mp3")},
		{Status: DownloadStatusSkipped, Path: filepath.Join(dir, "two.flac")},
		{Status: DownloadStatusFailed},
	} {
		task, err := q.claim()
		if err != nil {
			t.Fatal(err)
		}
		if err = q.finish(task.ID, result, nil); err != nil {
			t.Fatal(err)
		}
	}
	task, err := q.claim()
	if err != nil {
		t.Fatal(err)
	}
	var in DownloadTaskInput
	if err = json.Unmarshal([]byte(task.Payload), &in); err != nil {
		t.Fatal(err)
	}
	out, err := q.exportPlaylist(in)
	if err != nil || out.Warning == "" {
		t.Fatal(out, err)
	}
	data, err := os.ReadFile(out.Path)
	if err != nil || string(data) != "#EXTM3U\n./two.flac\n./local.wav\n./测试/一.mp3\n" {
		t.Fatal(string(data), err)
	}
	if data, err = os.ReadFile(filepath.Join(dir, "Mix.m3u8")); err != nil || string(data) != "original" {
		t.Fatal("overwritten", err)
	}
	if _, err = q.claim(); err == nil {
		t.Fatal("duplicate playlist")
	}
}

func TestWebDAVRepairPreservesLocalSuccess(t *testing.T) {
	q := testDownloadQueue(t)
	if _, err := q.Enqueue("dual", queueInputs(2)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		task, err := q.claim()
		if err != nil {
			t.Fatal(err)
		}
		if err = q.finish(task.ID, DownloadTaskResult{Status: DownloadStatusSuccess, Path: "audio.mp3", SyncPending: "both", SyncLyricExt: ".elrc", Warning: "other WebDAV: failed"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	tasks, total, _, err := q.List(1, 50, "sync")
	if err != nil || total != 2 {
		t.Fatal(total, err)
	}
	if err = q.QueueSync(tasks[0].ID); err != nil {
		t.Fatal(err)
	}
	if err = q.QueueSync(tasks[0].ID); err == nil {
		t.Fatal("duplicate sync")
	}
	if err = q.QueueSync(0); err != nil {
		t.Fatal(err)
	}
	if err = CloseConfigDB(); err != nil {
		t.Fatal(err)
	}
	q, err = OpenDownloadQueue()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		task, err := q.claim()
		if err != nil || !task.SyncQueued || task.Status != DownloadStatusSuccess || task.SyncLyricExt != ".elrc" {
			t.Fatal(task, err)
		}
		result := DownloadTaskResult{RemotePath: "WebDAV:music/audio.mp3"}
		var failure error
		if i == 1 {
			result.SyncPending = "lyric"
			failure = errors.New("retry lyrics")
		}
		if err = q.finishSync(task, result, failure); err != nil {
			t.Fatal(err)
		}
		updated, err := q.Get(task.ID)
		if err != nil || updated.SyncQueued || updated.Path != task.Path || updated.SyncPending != result.SyncPending || !strings.HasPrefix(updated.Warning, "other") || updated.Status != DownloadStatusSuccess {
			t.Fatal(updated, err)
		}
	}
	if _, total, _, err = q.List(1, 50, "sync"); err != nil || total != 1 {
		t.Fatal(total, err)
	}
}
