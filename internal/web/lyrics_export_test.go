package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

func TestLocalLyricSaveFormatDoesNotChangePlayback(t *testing.T) {
	initCollectionDBForTest(t)
	dir := t.TempDir()
	withLocalMusicDownloadDir(t, dir)
	const raw = "[00:01.00]你[00:01.50]好[00:02.00]"
	for name, data := range map[string]string{"track.mp3": "audio", "track.lrc": raw} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := newLocalMusicTestRouter()
	for _, tc := range []struct{ mode, route, format, kind, want string }{
		{"line", "download_lrc", "export", "line", "[00:01.00]你好\r\n"},
		{"word", "download_lrc", "export", "karaoke", "[00:01.00]<00:01.00>你<00:01.50>好<00:02.00>\r\n"},
		{"line", "lyric", "auto", "karaoke", raw},
		{"line", "download_lrc", "auto", "karaoke", raw},
		{"word", "lyric", "line", "line", "[00:01.00]你好"},
	} {
		if err := core.SaveWebSettings(core.WebSettings{DownloadDir: dir, LyricSaveFormat: tc.mode}); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		url := RoutePrefix + "/" + tc.route + "?source=local&id=" + encodeLocalMusicID("track.mp3") + "&format=" + tc.format
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
		if w.Code != 200 || w.Header().Get("X-Lyric-Format") != tc.kind || w.Body.String() != tc.want {
			t.Fatalf("%+v got %d %s %q", tc, w.Code, w.Header().Get("X-Lyric-Format"), w.Body.String())
		}
	}
}

func TestLyricDownloadFilenameUsesAudioFilenameTemplate(t *testing.T) {
	initCollectionDBForTest(t)
	if err := core.SaveWebSettings(core.WebSettings{
		DownloadFilenameTemplate: "{artist} - {name}",
	}); err != nil {
		t.Fatalf("SaveWebSettings: %v", err)
	}

	song := &model.Song{Name: "Song", Artist: "Artist", Album: "Album"}
	if got, want := lyricDownloadFilename(song), filepath.Join("Artist - Song.lrc"); got != want {
		t.Fatalf("lyricDownloadFilename() = %q, want %q", got, want)
	}
	settings := core.GetWebSettings()
	settings.DownloadArtistSeparator = " & "
	if err := core.SaveWebSettings(settings); err != nil {
		t.Fatal(err)
	}
	song.Artist = "甲、乙"
	if got := lyricDownloadFilename(song); got != "甲 & 乙 - Song.lrc" {
		t.Fatalf("unexpected lyric filename: %q", got)
	}
}

func TestSaveWebAssetRelativeToLocalUsesFilenameTemplate(t *testing.T) {
	initCollectionDBForTest(t)
	downloadDir := t.TempDir()
	if err := core.SaveWebSettings(core.WebSettings{
		DownloadDir:              downloadDir,
		DownloadFilenameTemplate: "{artist}/{album}/{name}.{ext}",
	}); err != nil {
		t.Fatalf("SaveWebSettings: %v", err)
	}

	song := &model.Song{Name: "Song", Artist: "Artist", Album: "Album"}
	filename := core.BuildDownloadFilename(song, "lrc", core.GetWebSettings().DownloadFilenameTemplate)
	data := []byte("[00:01.00]line\r\n")
	savedPath, savedFilename, err := saveWebAssetRelativeToLocal(filename, data)
	if err != nil {
		t.Fatal(err)
	}

	wantFilename := filepath.Join("Artist", "Album", "Song.lrc")
	if savedFilename != wantFilename {
		t.Fatalf("savedFilename = %q, want %q", savedFilename, wantFilename)
	}
	if savedPath != filepath.Join(downloadDir, wantFilename) {
		t.Fatalf("savedPath = %q, want %q", savedPath, filepath.Join(downloadDir, wantFilename))
	}
	got, err := os.ReadFile(savedPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("saved lyric = %q, want %q", got, data)
	}

	if _, _, err := saveWebAssetRelativeToLocal(filename, []byte("different")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing lyric error = %v, want os.ErrExist", err)
	}
	got, err = os.ReadFile(savedPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("existing lyric was overwritten: %q", got)
	}
}

func TestSaveWebAssetRelativeToLocalRejectsEscapingPath(t *testing.T) {
	initCollectionDBForTest(t)
	if _, _, err := saveWebAssetRelativeToLocal("../outside.lrc", []byte("lyric")); err == nil {
		t.Fatal("path traversal should be rejected")
	}
}

func TestLocalMusicLyricSidecarFilenameUsesActualAudioPath(t *testing.T) {
	track := &localMusicTrack{
		Name:     "Metadata Title",
		Artist:   "Metadata Artist",
		Filename: "Audio File.flac",
		RelPath:  "Folder/Audio File.flac",
	}
	if got, want := localMusicLyricSidecarFilename(track), "Folder/Audio File.lrc"; got != want {
		t.Fatalf("localMusicLyricSidecarFilename() = %q, want %q", got, want)
	}
}

func TestDownloadLRCUsesELRCExtensionWhenEnabled(t *testing.T) {
	initCollectionDBForTest(t)
	dir := t.TempDir()
	withLocalMusicDownloadDir(t, dir)

	const rawWord = "[00:01.00]你[00:01.50]好[00:02.00]"
	const rawLine = "[00:01.00]你好"
	for name, data := range map[string]string{
		"word.mp3":  "audio",
		"word.elrc": rawWord,
		"line.mp3":  "audio",
		"line.lrc":  rawLine,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}

	// Verify local music scanner discovers .elrc sidecar.
	gotLyrics, err := readLocalMusicLyrics(filepath.Join(dir, "word.mp3"))
	if err != nil || gotLyrics != rawWord {
		t.Fatalf("readLocalMusicLyrics(.elrc) = %q, %v", gotLyrics, err)
	}

	if err := core.SaveWebSettings(core.WebSettings{
		DownloadDir:        dir,
		LyricSaveFormat:    core.LyricSaveWord,
		WordLyricExtension: core.LyricExtELRC,
	}); err != nil {
		t.Fatal(err)
	}

	r := newLocalMusicTestRouter()

	// Export of word-timed lyrics gets .elrc filename.
	wWord := httptest.NewRecorder()
	urlWord := RoutePrefix + "/download_lrc?source=local&id=" + encodeLocalMusicID("word.mp3") + "&format=export"
	r.ServeHTTP(wWord, httptest.NewRequest(http.MethodGet, urlWord, nil))
	if wWord.Code != http.StatusOK {
		t.Fatalf("word export status = %d", wWord.Code)
	}
	if cd := wWord.Header().Get("Content-Disposition"); !strings.Contains(cd, ".elrc") {
		t.Fatalf("word export Content-Disposition = %q, want .elrc", cd)
	}

	// Export of line-only lyrics stays .lrc.
	wLine := httptest.NewRecorder()
	urlLine := RoutePrefix + "/download_lrc?source=local&id=" + encodeLocalMusicID("line.mp3") + "&format=export"
	r.ServeHTTP(wLine, httptest.NewRequest(http.MethodGet, urlLine, nil))
	if wLine.Code != http.StatusOK {
		t.Fatalf("line export status = %d", wLine.Code)
	}
	if cd := wLine.Header().Get("Content-Disposition"); !strings.Contains(cd, ".lrc") || strings.Contains(cd, ".elrc") {
		t.Fatalf("line export Content-Disposition = %q, want .lrc", cd)
	}

	// Explicit playback/API format keeps .lrc filename independent of export preference.
	wAuto := httptest.NewRecorder()
	urlAuto := RoutePrefix + "/download_lrc?source=local&id=" + encodeLocalMusicID("word.mp3") + "&format=auto"
	r.ServeHTTP(wAuto, httptest.NewRequest(http.MethodGet, urlAuto, nil))
	if wAuto.Code != http.StatusOK {
		t.Fatalf("auto download status = %d", wAuto.Code)
	}
	if cd := wAuto.Header().Get("Content-Disposition"); !strings.Contains(cd, ".lrc") || strings.Contains(cd, ".elrc") {
		t.Fatalf("auto download Content-Disposition = %q, want .lrc", cd)
	}
}
