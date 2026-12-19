package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalPageRefillsAndMatchesLiteralTitles(t *testing.T) {
	initCollectionDBForTest(t)
	dir := t.TempDir()
	withLocalMusicDownloadDir(t, dir)
	// A stale leading row previously shifted the second live song off both pages.
	for i, name := range []string{"Deleted", "Alpha", "100%_!", "ZZZ"} {
		path := name + ".mp3"
		if i != 0 {
			if err := os.WriteFile(filepath.Join(dir, path), []byte("data"), 0644); err != nil {
				t.Fatal(err)
			}
		}
		row := LocalMusicIndex{ID: encodeLocalMusicID(path), Name: name, RelPath: path, Artist: "Singer", ModTime: time.Unix(int64(5-i), 0)}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	rows, total, ok := loadTracksFromIndex(0, 2)
	if !ok || len(rows) != 2 || total != 3 || rows[1].Name != "100%_!" {
		t.Fatalf("page: %+v %d %v", rows, total, ok)
	}
	rows, total, ok = loadTracksFromIndex(2, 2)
	if !ok || len(rows) != 1 || total != 3 || rows[0].Name != "ZZZ" {
		t.Fatalf("last page: %+v %d %v", rows, total, ok)
	}
	row, _, err := findLocalMusicMatch("%_!", "Singer")
	if err != nil || row == nil || row.Name != "100%_!" {
		t.Fatalf("literal match: %+v %v", row, err)
	}
	for _, q := range []string{"%", "_", "!"} {
		if songs := localMusicSearchSongs(q, 10); len(songs) != 1 || songs[0].Name != "100%_!" {
			t.Fatalf("literal %q: %+v", q, songs)
		}
	}
}

func TestIndexedPageMarksOnlyRequestedCollection(t *testing.T) {
	initCollectionDBForTest(t)
	dir := t.TempDir()
	withLocalMusicDownloadDir(t, dir)
	const path = "plain.mp3"
	if err := os.WriteFile(filepath.Join(dir, path), []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}
	id := encodeLocalMusicID(path)
	if err := db.Create(&LocalMusicIndex{ID: id, RelPath: path, Name: "plain"}).Error; err != nil {
		t.Fatal(err)
	}
	c := Collection{Name: "Tracks", Kind: collectionKindManual, Source: "local"}
	if err := db.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&SavedSong{CollectionID: c.ID, SongID: id, Source: localMusicSource, Name: "plain"}).Error; err != nil {
		t.Fatal(err)
	}
	storeLocalMusicScanSnapshot(localMusicScanSnapshot{Dir: dir, Exists: true, ScannedAt: time.Now()})
	router := newLocalMusicTestRouter()
	for _, query := range []string{fmt.Sprintf("?collection_id=%d", c.ID), ""} {
		out := httptest.NewRecorder()
		router.ServeHTTP(out, httptest.NewRequest(http.MethodGet, RoutePrefix+"/local_music"+query, nil))
		var page struct{ Tracks []localMusicTrack }
		if err := json.Unmarshal(out.Body.Bytes(), &page); err != nil || len(page.Tracks) != 1 || page.Tracks[0].AlreadyAdded != (query != "") {
			t.Fatalf("query=%s, response=%s, err=%v", query, out.Body, err)
		}
	}
}

func TestLocalFileReservationAndSidecars(t *testing.T) {
	dir := t.TempDir()
	for _, want := range []string{"Track.mp3", "Track (1).mp3"} {
		f, err := createLocalMusicFile(dir, "Track.mp3")
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if filepath.Base(f.Name()) != want {
			t.Fatalf("got %s, want %s", f.Name(), want)
		}
	}
	for _, file := range []string{"trAck.JPG", "TRACK.lrc"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("data"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cache := make(sidecarCache)
	for _, exts := range [][]string{localMusicLyricExts, localMusicCoverExts} {
		if _, _, ok := cache.find(filepath.Join(dir, "Track.mp3"), exts); !ok {
			t.Fatalf("sidecar missing: %v", exts)
		}
	}
	if len(cache) != 1 {
		t.Fatalf("cached %d directories", len(cache))
	}
}
