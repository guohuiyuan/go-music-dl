package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

func TestAutomaticSwitchRejectsCoversAndRetriesOnce(t *testing.T) {
	setupContainerTests(t)
	withSwitchSourceTestHooks(t)
	dir := t.TempDir()
	input := core.DownloadTaskInput{Directory: dir, Song: model.Song{ID: "1", Source: "qq", Name: "Rain", Artist: "Alice", Duration: 180}}
	switchDefaultSourceNames = func() []string { return []string{"other"} }
	switchAllSourceNames = switchDefaultSourceNames
	candidates := []model.Song{
		{ID: "cover", Name: "Rain", Artist: "Bob", Duration: 180},
		{ID: "live", Name: "Rain (Live)", Artist: "Alice", Duration: 180},
		{ID: "short", Name: "Rain", Artist: "Alice", Duration: 171},
		{ID: "preview", Name: "Rain", Artist: "Alice", Duration: 180, Extra: map[string]string{"preview_only": "true"}},
	}
	switchSearchFuncProvider = func(string) func(string) ([]model.Song, error) {
		return func(string) ([]model.Song, error) { return candidates, nil }
	}
	switchValidatePlayable = func(*model.Song) bool { return true }
	if song, _, err := selectSwitchSong("Rain", "Alice", "qq", "", 180, true); err == nil || song != nil {
		t.Fatal(song)
	}
	if song, _, err := findBestSwitchSong("Rain", "Alice", "qq", "", 180); err != nil || song == nil {
		t.Fatal(err)
	}
	candidates = append(candidates, model.Song{ID: "right", Name: "Rain", Artist: "Alice", Duration: 179})
	old := queueDownloadWithDedupCheck
	defer func() { queueDownloadWithDedupCheck = old }()
	calls := 0
	cause := errors.New("audio unavailable from quality high downward: qq audio quality standard is unavailable for this song or account")
	queueDownloadWithDedupCheck = func(s *model.Song, _ string, _ bool, _ bool, _ string, _ core.DownloadDedupIndex) (*core.DownloadedSong, error) {
		calls++
		if s.Source == "qq" {
			return nil, cause
		}
		if s.ID != "right" {
			t.Fatal(s)
		}
		return &core.DownloadedSong{Skipped: true}, nil
	}
	for _, enabled := range []bool{false, true} {
		if err := core.SaveWebSettings(core.WebSettings{AutoSwitchInvalidSources: enabled}); err != nil {
			t.Fatal(err)
		}
		calls = 0
		result, err := processQueuedDownload(input)
		if enabled && (err != nil || calls != 2 || result.ActualSource != "other") {
			t.Fatal(err, calls, result)
		}
		if !enabled && (!errors.Is(err, cause) || calls != 1) {
			t.Fatal(err, calls)
		}
	}
	for _, msg := range []string{"write: disk full", "audio unavailable from quality high downward: 429", "webdav: upload failed", "audio unavailable from quality high downward: VIP required"} {
		if canSwitchDownload(errors.New(msg)) {
			t.Errorf("unexpected fallback: %s", msg)
		}
	}
}

func TestRetryWebDAVUploadsOnlyMissingFiles(t *testing.T) {
	setupContainerTests(t)
	dir := t.TempDir()
	if err := core.SaveWebSettings(core.WebSettings{WebDAVEnabled: true, WebDAVURL: "http://127.0.0.1:1", WebDAVDir: "music"}); err != nil {
		t.Fatal(err)
	}
	oldAudio, oldLyrics := queueUploadSongToWebDAV, queueUploadSavedLyricToWebDAV
	defer func() { queueUploadSongToWebDAV = oldAudio; queueUploadSavedLyricToWebDAV = oldLyrics }()
	puts := 0
	queueUploadSongToWebDAV = func(_ core.WebSettings, path string, data []byte) error {
		puts++
		if path != "x.mp3" || string(data) != "data" {
			t.Fatal(path)
		}
		return nil
	}
	queueUploadSavedLyricToWebDAV = func(_ core.WebSettings, path string, text []byte) error {
		if path != "x.lrc" || string(text) != "[00:01]A[00:02]B" {
			t.Fatal(path, text)
		}
		return nil
	}
	task := &core.DownloadTask{Directory: dir, Path: filepath.Join(dir, "x.mp3"), SyncPending: "both"}
	if err := os.WriteFile(task.Path, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := retryWebDAV(task)
	if err == nil || out.SyncPending != "lyric" || out.RemotePath == "" {
		t.Fatal(out, err)
	}
	task.SyncPending, task.RemotePath = out.SyncPending, out.RemotePath
	if err = os.WriteFile(filepath.Join(dir, "x.lrc"), []byte("[00:01]A[00:02]B"), 0600); err != nil {
		t.Fatal(err)
	}
	out, err = retryWebDAV(task)
	if err != nil || out.SyncPending != "" || puts != 1 {
		t.Fatal(out, err, puts)
	}
	task.Path = filepath.Join(dir, "..", "outside.mp3")
	if _, err = retryWebDAV(task); err == nil {
		t.Fatal("escaped original directory")
	}
}

func TestImportLyricsAndScrapeLocalFile(t *testing.T) {
	setupContainerTests(t)
	dir := t.TempDir()
	withLocalMusicDownloadDir(t, dir)
	withSwitchSourceTestHooks(t)
	router := newLocalMusicTestRouter()
	name := "original.mp3"
	id := encodeLocalMusicID(name)
	if err := os.WriteFile(filepath.Join(dir, name), []byte("test audio"), 0600); err != nil {
		t.Fatal(err)
	}
	upload := func(text, query, origin string) int {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		file, err := form.CreateFormFile("file", "different.lrc")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		if err = form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", RoutePrefix+"/local_music/lyrics?id="+id+query, &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code
	}
	if upload("bad", "", "") != 400 || upload("[00:01.00]test", "", "http://other.test") != 403 {
		t.Fatal("invalid import accepted")
	}
	if upload("[00:01.00]first", "", "") != 200 || upload("[00:01.00]new", "", "") != 409 {
		t.Fatal("import/overwrite")
	}
	if upload("[00:01.00]new", "&replace=1", "") != 200 {
		t.Fatal("replace")
	}
	if text, err := readLocalMusicLyrics(filepath.Join(dir, name)); err != nil || !strings.Contains(text, "new") {
		t.Fatal(text, err)
	}
	switchSearchFuncProvider = func(string) func(string) ([]model.Song, error) {
		return func(string) ([]model.Song, error) {
			return []model.Song{{ID: "chosen", Name: "Track", Artist: "Alice", Album: "Album", Cover: "https://example.org/cover.png"}}, nil
		}
	}
	before := fetchCoverImage
	defer func() { fetchCoverImage = before }()
	fetchCoverImage = func(string, string) ([]byte, string, error) { return []byte("picture"), "image/png", nil }
	action := func(songID string) *httptest.ResponseRecorder {
		return containerRequest(router, "/local_music/metadata?id="+id, scrapeRequest{Source: "qq", Keyword: "Track", SongID: songID, Tags: true, Lyrics: true, Cover: true})
	}
	// Simulate a warm index row that lacks the missing-fields list.
	cached, err := localMusicTrackByID(id)
	if err != nil {
		t.Fatal(err)
	}
	cached.Missing = nil
	cacheLocalMusicTrack(dir, cached)
	if w := action(""); w.Code != 200 || !strings.Contains(w.Body.String(), "chosen") || !strings.Contains(w.Body.String(), "title") {
		t.Fatal(w.Code, w.Body)
	}
	if w := action("unlisted"); w.Code != 409 {
		t.Fatal(w.Code, w.Body)
	}
	if w := action("chosen"); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	track, err := localMusicTrackByID(id)
	if err != nil || track.Name != "Track" || track.Artist != "Alice" || track.Album != "Album" || track.Cover == "" || track.Extra["lyric"] != "true" {
		t.Fatal(track, err)
	}
	for file, want := range map[string]string{name: "test audio", "original.lrc": "[00:01.00]new", "original.png": "picture"} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil || string(data) != want {
			t.Fatal(file, err)
		}
	}
}

func TestSavePlaybackQueueOrderAndDedup(t *testing.T) {
	router, _ := setupContainerTests(t)
	a := map[string]any{"id": "one", "name": "First", "source": "qq", "album": "Album"}
	b := map[string]any{"id": "two", "name": "Second", "source": "local"}
	w := containerRequest(router, "/collections/from-queue", map[string]any{"name": "Mix", "songs": []any{a, b, a}})
	var reply struct {
		ID               uint
		Added, Duplicate int
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || reply.Added != 2 || reply.Duplicate != 1 {
		t.Fatal(err, w.Body)
	}
	songs, err := loadSavedSongs(reply.ID)
	if err != nil || len(songs) != 2 || songs[0].ID != "one" || songs[0].Album != "Album" || songs[1].ID != "two" {
		t.Fatal(songs, err)
	}
}
