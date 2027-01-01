package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
	"gorm.io/gorm"
)

func setupContainerTests(t *testing.T) (*gin.Engine, *core.DownloadQueue) {
	t.Helper()
	if err := core.CloseConfigDB(); err != nil {
		t.Fatal(err)
	}
	initCollectionDBForTest(t)
	t.Cleanup(func() {
		if err := core.CloseConfigDB(); err != nil {
			t.Error(err)
		}
	})
	q, err := core.OpenDownloadQueue()
	if err != nil {
		t.Fatal(err)
	}
	r := newCollectionTestRouter()
	RegisterDownloadQueueRoutes(r.Group(RoutePrefix), q)
	return r, q
}
func containerRequest(r *gin.Engine, path string, body interface{}) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, RoutePrefix+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
func TestDownloadWholePlaylistHasNoPageOr2000SongLimit(t *testing.T) {
	r, q := setupContainerTests(t)
	original := playlistDetailFuncProvider
	t.Cleanup(func() { playlistDetailFuncProvider = original })
	playlistDetailFuncProvider = func(source string) func(string) ([]model.Song, error) {
		return func(id string) ([]model.Song, error) {
			if source != "kuwo" || id != "large" {
				t.Fatalf("unexpected container %s %s", source, id)
			}
			songs := make([]model.Song, 2205)
			for i := range songs {
				songs[i] = model.Song{ID: fmt.Sprint(i), Name: fmt.Sprintf("Song %d", i)}
			}
			return songs, nil
		}
	}
	req := downloadContainerRequest{RequestID: "whole", Kind: "playlist", ID: "large", Source: "kuwo", Embed: true}
	w := containerRequest(r, "/api/downloads/queue/container", req)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var result struct{ Added, Total int }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Added != 2205 || result.Total != 2205 {
		t.Fatal(w.Body.String())
	}
	tasks, total, _, err := q.List(45, 50, "")
	if err != nil || total != 2205 || len(tasks) != 5 || tasks[4].Name != "Song 2204" || tasks[4].Source != "kuwo" {
		t.Fatal(total, tasks, err)
	}
	w = containerRequest(r, "/api/downloads/queue/container", req)
	if w.Code != 202 || !bytes.Contains(w.Body.Bytes(), []byte(`"added":0`)) {
		t.Fatal(w.Code, w.Body.String())
	}
}
func TestDownloadWholeAlbumAndImportedLocalAlbum(t *testing.T) {
	r, q := setupContainerTests(t)
	original := albumDetailFuncProvider
	t.Cleanup(func() { albumDetailFuncProvider = original })
	albumDetailFuncProvider = func(string) func(string) ([]model.Song, error) {
		return func(id string) ([]model.Song, error) {
			return []model.Song{{ID: id + "-1", Name: "Track 1", Album: "Album", Extra: map[string]string{"album_id": id}}, {ID: id + "-2", Name: "Track 2", Album: "Album"}}, nil
		}
	}
	w := containerRequest(r, "/api/downloads/queue/container", downloadContainerRequest{RequestID: "album", Kind: "album", ID: "album1", Source: "qq"})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	imported := Collection{Name: "Imported Album", Kind: collectionKindImported, ContentType: collectionContentAlbum, Source: "qq", ExternalID: "album2"}
	if err := db.Create(&imported).Error; err != nil {
		t.Fatal(err)
	}
	w = containerRequest(r, "/api/downloads/queue/container", downloadContainerRequest{RequestID: "imported", Kind: "collection", ID: fmt.Sprint(imported.ID)})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	_, total, _, err := q.List(1, 50, "")
	if err != nil || total != 4 {
		t.Fatal(total, err)
	}
}

func TestAlbumM3U8Preference(t *testing.T) {
	r, q := setupContainerTests(t)
	album, playlist := albumDetailFuncProvider, playlistDetailFuncProvider
	t.Cleanup(func() { albumDetailFuncProvider, playlistDetailFuncProvider = album, playlist })
	tracks := func(string) func(string) ([]model.Song, error) {
		return func(id string) ([]model.Song, error) {
			return []model.Song{{ID: id, Name: "Track"}}, nil
		}
	}
	albumDetailFuncProvider, playlistDetailFuncProvider = tracks, tracks
	imported := Collection{Name: "Saved album", Kind: collectionKindImported, ContentType: collectionContentAlbum, Source: "qq", ExternalID: "imported"}
	if err := db.Create(&imported).Error; err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		kind, id            string
		enabled, wantExport bool
	}{
		{"album", "off", false, false},
		{"collection", fmt.Sprint(imported.ID), false, false},
		{"playlist", "mix", false, true},
		{"album", "on", true, true},
	} {
		settings := core.GetWebSettings()
		settings.GenerateAlbumM3U8 = tc.enabled
		if err := core.SaveWebSettings(settings); err != nil {
			t.Fatal(err)
		}
		w := containerRequest(r, "/api/downloads/queue/container", downloadContainerRequest{
			RequestID: tc.id, Kind: tc.kind, ID: tc.id, Source: "qq", PlaylistName: tc.id,
		})
		var result struct {
			Added    int
			Playlist bool
		}
		if w.Code != http.StatusAccepted || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Added != 1 || result.Playlist != tc.wantExport {
			t.Fatalf("%+v: %d %s", tc, w.Code, w.Body.String())
		}
	}
	tasks, total, _, err := q.List(1, 20, "")
	if err != nil || total != 6 {
		t.Fatalf("want 4 audio and 2 M3U8 tasks, got %d: %v", total, err)
	}
	for _, task := range tasks {
		if task.Source == "M3U8" && task.Name != "on" && task.Name != "mix" {
			t.Fatalf("unexpected playlist export: %s", task.Name)
		}
	}
}

func TestDownloadWholeAlbumCarriesCreatorAsAlbumArtist(t *testing.T) {
	r, q := setupContainerTests(t)
	original := albumDetailFuncProvider
	t.Cleanup(func() { albumDetailFuncProvider = original })
	albumDetailFuncProvider = func(string) func(string) ([]model.Song, error) {
		return func(id string) ([]model.Song, error) {
			return []model.Song{
				{ID: id + "-1", Source: "qq", Name: "Track 1", Artist: "Guest One"},
				{ID: id + "-2", Source: "qq", Name: "Track 2", Artist: "Guest Two", Extra: map[string]string{"album_artist": "Explicit Album Artist"}},
			}, nil
		}
	}

	w := containerRequest(r, "/api/downloads/queue/container", downloadContainerRequest{
		RequestID: "album-artist",
		Kind:      collectionContentAlbum,
		ID:        "album-artist-1",
		Source:    "qq",
		Creator:   "Collection Album Artist",
	})
	if w.Code != http.StatusAccepted {
		t.Fatal(w.Code, w.Body.String())
	}

	tasks, _, _, err := q.List(1, 50, "")
	if err != nil || len(tasks) != 2 {
		t.Fatalf("tasks=%#v err=%v", tasks, err)
	}
	got := make(map[string]string, len(tasks))
	for _, task := range tasks {
		var input core.DownloadTaskInput
		if err := json.Unmarshal([]byte(task.Payload), &input); err != nil {
			t.Fatalf("decode task payload: %v", err)
		}
		got[input.Song.Name] = input.Song.Extra["album_artist"]
	}
	if got["Track 1"] != "Collection Album Artist" {
		t.Fatalf("Track 1 album artist = %q", got["Track 1"])
	}
	if got["Track 2"] != "Explicit Album Artist" {
		t.Fatalf("Track 2 should preserve explicit album artist, got %q", got["Track 2"])
	}
}

func TestDownloadWholeAlbumAssignsTrackNumbersAndPlaylistsDoNot(t *testing.T) {
	r, q := setupContainerTests(t)
	origAlbum, origPlaylist := albumDetailFuncProvider, playlistDetailFuncProvider
	t.Cleanup(func() {
		albumDetailFuncProvider = origAlbum
		playlistDetailFuncProvider = origPlaylist
	})
	albumDetailFuncProvider = func(string) func(string) ([]model.Song, error) {
		return func(id string) ([]model.Song, error) {
			return []model.Song{
				{ID: id + "-1", Source: "qq", Name: "Track 1", Artist: "Singer"},
				{ID: id + "-2", Source: "qq", Name: "Track 2", Artist: "Singer", Extra: map[string]string{"track_number": "9"}},
				{ID: id + "-3", Source: "qq", Name: "Track 3", Artist: "Singer"},
			}, nil
		}
	}
	playlistDetailFuncProvider = func(string) func(string) ([]model.Song, error) {
		return func(id string) ([]model.Song, error) {
			return []model.Song{
				{ID: id + "-1", Source: "qq", Name: "Playlist Track 1", Artist: "Singer"},
			}, nil
		}
	}

	if w := containerRequest(r, "/api/downloads/queue/container", downloadContainerRequest{
		RequestID: "album-tracks",
		Kind:      collectionContentAlbum,
		ID:        "album-tracks-1",
		Source:    "qq",
	}); w.Code != http.StatusAccepted {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := containerRequest(r, "/api/downloads/queue/container", downloadContainerRequest{
		RequestID: "playlist-tracks",
		Kind:      collectionContentPlaylist,
		ID:        "playlist-tracks-1",
		Source:    "qq",
	}); w.Code != http.StatusAccepted {
		t.Fatal(w.Code, w.Body.String())
	}

	tasks, _, _, err := q.List(1, 50, "")
	if err != nil || len(tasks) != 4 {
		t.Fatalf("tasks=%#v err=%v", tasks, err)
	}
	gotTrack := make(map[string]string, len(tasks))
	for _, task := range tasks {
		var input core.DownloadTaskInput
		if err := json.Unmarshal([]byte(task.Payload), &input); err != nil {
			t.Fatalf("decode task payload: %v", err)
		}
		gotTrack[input.Song.Name] = core.DownloadTrackNumber(&input.Song)
	}
	if gotTrack["Track 1"] != "01" || gotTrack["Track 2"] != "09" || gotTrack["Track 3"] != "03" {
		t.Fatalf("unexpected album tracks: %#v", gotTrack)
	}
	if gotTrack["Playlist Track 1"] != "" {
		t.Fatalf("playlist track should not get synthetic album track number, got %q", gotTrack["Playlist Track 1"])
	}

	large := make([]model.Song, 100)
	sharedExtra := map[string]string{"album_id": "alb-100"}
	for i := range large {
		large[i] = model.Song{ID: fmt.Sprintf("s-%d", i+1), Source: "qq", Extra: sharedExtra}
	}
	numbered := ensureCollectionTrackNumbers(large)
	if numbered[0].Extra["track"] != "001" || numbered[99].Extra["track"] != "100" {
		t.Fatalf("large album padding mismatch: first=%q last=%q", numbered[0].Extra["track"], numbered[99].Extra["track"])
	}
	if _, mutated := sharedExtra["track"]; mutated {
		t.Fatalf("ensureCollectionTrackNumbers mutated caller's shared Extra map: %#v", sharedExtra)
	}
}

func TestAlbumPageRendersTrackNumbersInSongExtra(t *testing.T) {
	origAlbum := albumDetailFuncProvider
	t.Cleanup(func() { albumDetailFuncProvider = origAlbum })
	albumDetailFuncProvider = func(string) func(string) ([]model.Song, error) {
		return func(id string) ([]model.Song, error) {
			return []model.Song{
				{ID: id + "-1", Source: "qq", Name: "Opening", Artist: "Band", Album: "Debut"},
				{ID: id + "-2", Source: "qq", Name: "Second", Artist: "Band", Album: "Debut"},
			}, nil
		}
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	group := router.Group(RoutePrefix)
	RegisterMusicRoutes(group, group)

	req := httptest.NewRequest(http.MethodGet, RoutePrefix+"/album?id=alb-1&source=qq", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{`"track":"01"`, `"track":"02"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("album page response missing %s", want)
		}
	}
}
func TestDownloadManualCollectionSkipsLocalAudioAndIncludesAllPages(t *testing.T) {
	r, q := setupContainerTests(t)
	col := Collection{Name: "Manual"}
	if err := db.Create(&col).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 125; i++ {
		if err := db.Create(&SavedSong{CollectionID: col.ID, SongID: fmt.Sprint(i), Source: "kuwo", Name: fmt.Sprint(i)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	db.Create(&SavedSong{CollectionID: col.ID, SongID: "existing-local", Source: "local", Name: "Local"})
	w := containerRequest(r, "/api/downloads/queue/container", downloadContainerRequest{RequestID: "manual", Kind: "collection", ID: fmt.Sprint(col.ID)})
	if w.Code != 202 || !bytes.Contains(w.Body.Bytes(), []byte(`"skipped_local":1`)) {
		t.Fatal(w.Code, w.Body.String())
	}
	_, total, _, err := q.List(1, 50, "")
	if err != nil || total != 125 {
		t.Fatal(total, err)
	}
}
func TestDownloadContainerUpstreamErrorDoesNotEnqueuePartialResults(t *testing.T) {
	originalParser := parsePlaylistFuncProvider
	parsePlaylistFuncProvider = func(string) func(string) (*model.Playlist, []model.Song, error) { return nil }
	t.Cleanup(func() { parsePlaylistFuncProvider = originalParser })

	r, q := setupContainerTests(t)
	original := playlistDetailFuncProvider
	t.Cleanup(func() { playlistDetailFuncProvider = original })
	playlistDetailFuncProvider = func(string) func(string) ([]model.Song, error) {
		return func(string) ([]model.Song, error) {
			return []model.Song{{ID: "partial", Source: "kuwo"}}, errors.New("upstream error")
		}
	}
	w := containerRequest(r, "/api/downloads/queue/container", downloadContainerRequest{RequestID: "failed", Kind: "playlist", ID: "playlist", Source: "kuwo"})
	if w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	_, total, _, err := q.List(1, 50, "")
	if err != nil || total != 0 {
		t.Fatal(total, err)
	}
}

func TestDownloadContainerSkipsInvalidSongsAndEnqueuesValidSongs(t *testing.T) {
	r, q := setupContainerTests(t)
	original := playlistDetailFuncProvider
	t.Cleanup(func() { playlistDetailFuncProvider = original })
	playlistDetailFuncProvider = func(source string) func(string) ([]model.Song, error) {
		return func(id string) ([]model.Song, error) {
			if source != "qq" || id != "mixed-playlist" {
				t.Fatalf("unexpected container %s %s", source, id)
			}
			return []model.Song{
				{ID: "valid-1", Source: "qq", Name: "Valid One", Artist: "Artist One"},
				{ID: "", Source: "qq", Name: "Cloud One", Artist: "Cloud Artist"},
				{ID: "valid-2", Source: "qq", Name: "Valid Two"},
				{ID: "", Source: "qq", Name: "Cloud Two"},
			}, nil
		}
	}

	w := containerRequest(r, "/api/downloads/queue/container", downloadContainerRequest{
		RequestID: "mixed",
		Kind:      collectionContentPlaylist,
		ID:        "mixed-playlist",
		Source:    "qq",
	})
	if w.Code != http.StatusAccepted {
		t.Fatal(w.Code, w.Body.String())
	}
	var result struct {
		Added          int      `json:"added"`
		Total          int      `json:"total"`
		SkippedInvalid int      `json:"skipped_invalid"`
		SkippedSongs   []string `json:"skipped_songs"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Added != 2 || result.Total != 4 || result.SkippedInvalid != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(result.SkippedSongs) != 2 || result.SkippedSongs[0] != "Cloud One - Cloud Artist" || result.SkippedSongs[1] != "Cloud Two" {
		t.Fatalf("unexpected skipped songs: %#v", result.SkippedSongs)
	}
	tasks, total, _, err := q.List(1, 50, "")
	if err != nil || total != 2 || len(tasks) != 2 {
		t.Fatal(total, tasks, err)
	}
	for _, task := range tasks {
		if task.ID == 0 || task.Source != "qq" || task.Name == "" {
			t.Fatalf("invalid queued task: %#v", task)
		}
	}
}

func TestDownloadContainerRejectsPlaylistWhenAllSongsLackIDs(t *testing.T) {
	r, q := setupContainerTests(t)
	original := playlistDetailFuncProvider
	t.Cleanup(func() { playlistDetailFuncProvider = original })
	playlistDetailFuncProvider = func(string) func(string) ([]model.Song, error) {
		return func(string) ([]model.Song, error) {
			return []model.Song{
				{ID: "", Source: "qq", Name: "Cloud One"},
				{ID: "", Source: "qq", Name: "Cloud Two"},
			}, nil
		}
	}

	w := containerRequest(r, "/api/downloads/queue/container", downloadContainerRequest{
		RequestID: "all-invalid",
		Kind:      collectionContentPlaylist,
		ID:        "all-invalid-playlist",
		Source:    "qq",
	})
	if w.Code != http.StatusBadRequest {
		t.Fatal(w.Code, w.Body.String())
	}
	if !bytes.Contains(w.Body.Bytes(), []byte(`"skipped_invalid":2`)) || !bytes.Contains(w.Body.Bytes(), []byte("Cloud One")) {
		t.Fatal(w.Body.String())
	}
	_, total, _, err := q.List(1, 50, "")
	if err != nil || total != 0 {
		t.Fatal(total, err)
	}
}

func TestDownloadWholeCollectionUIReportsSkippedInvalidSongs(t *testing.T) {
	content, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"data.skipped_invalid",
		"data.skipped_songs",
		"已加入下载队列（部分跳过）",
		"跳过缺少歌曲 ID 或音源",
	} {
		if !bytes.Contains(content, []byte(want)) {
			t.Fatalf("app.js missing %q", want)
		}
	}
}

func TestDeleteCollectionRemovesReferencesAndKeepsFilesAndQueue(t *testing.T) {
	r, q := setupContainerTests(t)
	col := Collection{Name: "Disposable"}
	db.Create(&col)
	db.Create(&SavedSong{CollectionID: col.ID, SongID: "song", Source: "kuwo", Name: "Song"})
	if _, err := q.Enqueue("saved-queue", []core.DownloadTaskInput{{Song: model.Song{ID: "song", Source: "kuwo", Name: "Song"}, Directory: t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	audio := filepath.Join(t.TempDir(), "audio.mp3")
	if err := os.WriteFile(audio, []byte("audio"), 0644); err != nil {
		t.Fatal(err)
	}
	deleteRequest := func(id, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodDelete, RoutePrefix+"/collections/"+id, nil)
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	if w := deleteRequest(fmt.Sprint(col.ID), "https://other.example"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := deleteRequest("invalid", ""); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := deleteRequest(fmt.Sprint(col.ID), ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var count int64
	db.Model(&SavedSong{}).Where("collection_id = ?", col.ID).Count(&count)
	if count != 0 {
		t.Fatal("orphan saved songs", count)
	}
	db.Model(&Collection{}).Where("id = ?", col.ID).Count(&count)
	if count != 0 {
		t.Fatal("collection still present")
	}
	_, total, _, err := q.List(1, 50, "")
	if err != nil || total != 1 {
		t.Fatal("queue modified", total, err)
	}
	if data, err := os.ReadFile(audio); err != nil || string(data) != "audio" {
		t.Fatal("audio changed", err)
	}
	if w := deleteRequest(fmt.Sprint(col.ID), ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
}
func TestDeleteCollectionRollsBackSavedSongsOnFailure(t *testing.T) {
	r, _ := setupContainerTests(t)
	col := Collection{Name: "Rollback"}
	db.Create(&col)
	db.Create(&SavedSong{CollectionID: col.ID, SongID: "keep", Source: "kuwo"})
	name := "test:fail_collection_delete"
	if err := db.Callback().Delete().Before("gorm:delete").Register(name, func(tx *gorm.DB) {
		if tx.Statement.Table == "collections" {
			_ = tx.AddError(errors.New("simulated failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Callback().Delete().Remove(name); err != nil {
			t.Error(err)
		}
	})
	req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("%s/collections/%d", RoutePrefix, col.ID), nil)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 500 {
		t.Fatal(w.Code, w.Body.String())
	}
	var count int64
	db.Model(&SavedSong{}).Where("collection_id = ?", col.ID).Count(&count)
	if count != 1 {
		t.Fatal("saved songs not restored", count)
	}
}

func TestWholeDownloadButtonsRenderOnCardsAndDetail(t *testing.T) {
	appContent, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(appContent, []byte(`creator:button.dataset.creator || ""`)) {
		t.Fatal("whole-download frontend must pass the container creator to the queue")
	}

	for _, kind := range []string{"playlist", "album"} {
		t.Run(kind, func(t *testing.T) {
			r, _ := setupContainerTests(t)
			r.SetHTMLTemplate(newTestTemplate(t))
			r.GET("/test-card", func(c *gin.Context) {
				renderIndex(c, nil, []model.Playlist{{ID: "remote1", Source: "kuwo", Name: "Container", Creator: "Container Artist", TrackCount: 125}}, "", []string{"kuwo"}, "", kind, "", "", "", false, "", nil)
			})
			r.GET("/test-detail", func(c *gin.Context) {
				renderIndex(c, []model.Song{{ID: "s1", Source: "kuwo", Name: "Song"}}, nil, "", []string{"kuwo"}, "", kind, "", "", "", false, "", &importCollectionMeta{Enabled: true, ContentType: kind, ExternalID: "remote1", Source: "kuwo", Creator: "Container Artist"})
			})
			for _, path := range []string{"/test-card", "/test-detail"} {
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if w.Code != 200 ||
					!bytes.Contains(w.Body.Bytes(), []byte(`data-container-kind="`+kind+`"`)) ||
					!bytes.Contains(w.Body.Bytes(), []byte(`data-container-id="remote1"`)) ||
					!bytes.Contains(w.Body.Bytes(), []byte(`data-creator="Container Artist"`)) {
					t.Fatal(path, w.Code, w.Body.String())
				}
			}
		})
	}
}
