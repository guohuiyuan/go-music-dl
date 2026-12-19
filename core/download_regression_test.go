package core

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/guohuiyuan/music-lib/model"
	"gorm.io/gorm"
)

func TestDedupDeletionSurvivesRestartWithHistory(t *testing.T) {
	newDownloadDedupTestDB(t)
	song := model.Song{Name: "Last", Artist: "A"}
	if err := SaveDownloadRecordWithRelPath(song.Name, song.Artist, "qq", DownloadStatusSuccess, "", "last.mp3"); err != nil {
		t.Fatal(err)
	}
	index, err := LoadDownloadDedupSet()
	if err != nil {
		t.Fatal(err)
	}
	if !IsSongStillDownloaded(&song, index, filepath.Join(t.TempDir(), "offline")) {
		t.Fatal("unavailable root evicted record")
	}
	if IsSongStillDownloaded(&song, index, t.TempDir()) {
		t.Fatal("confirmed deletion still skipped")
	}
	if err := CloseConfigDB(); err != nil {
		t.Fatal(err)
	}
	index, err = LoadDownloadDedupSet()
	if err != nil || len(index) != 0 {
		t.Fatalf("history resurrected dedup entry: %v %v", index, err)
	}
	records, total, err := GetDownloadRecordPage(math.MaxInt, 200)
	if err != nil || len(records) != 0 || total != 1 {
		t.Fatalf("overflow page: %d records, total=%d, err=%v", len(records), total, err)
	}
}

func TestDedupBatchAndLegacyKeyMigration(t *testing.T) {
	newDownloadDedupTestDB(t)
	db, err := gorm.Open(sqlite.Open(ConfigDBPath()), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.AutoMigrate(&DownloadDedupEntry{}); err != nil {
		t.Fatal(err)
	}
	entry := DownloadDedupEntry{SongKey: "久石讓 - 夏", Artist: "久石讓", Name: "夏", RelPath: "summer.mp3"}
	if err := db.Create(&entry).Error; err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeDownloadDedupFile(t, dir, entry.RelPath)
	song := model.Song{Artist: "久石让", Name: "夏"}
	if n := CountSkippable([]model.Song{song}, DownloadDedupIndex{entry.SongKey: entry.RelPath}, dir); n != 1 {
		t.Fatalf("legacy map count=%d", n)
	}
	keys := make([]string, 1100)
	for i := range keys {
		keys[i] = fmt.Sprintf("A - %d", i)
	}
	keys[0], keys[1099] = SongKey(&song), SongKey(&song)
	if n, err := CountDownloaded(keys, dir); err != nil || n != 2 {
		t.Fatalf("skipped=%d err=%v", n, err)
	}
	if index, err := LoadDownloadDedupKeys([]string{}); err != nil || len(index) != 0 {
		t.Fatalf("empty selection: %v %v", index, err)
	}
	stale := DownloadDedupIndex{keys[0]: "old.mp3"}
	if IsSongStillDownloaded(&song, stale, dir) {
		t.Fatal("old path still exists")
	}
	if n, err := CountDownloaded(keys, dir); err != nil || n != 2 {
		t.Fatalf("stale client deleted replacement: %d %v", n, err)
	}
}

func TestQueueRollbackAfterBatchAndMixedConflicts(t *testing.T) {
	q := testDownloadQueue(t)
	inputs := queueInputs(108)
	invalid := slices.Clone(inputs)
	invalid[105].Song.ID = ""
	if n, err := q.Enqueue("batch", invalid); n != 0 || err == nil {
		t.Fatalf("invalid enqueue: %d %v", n, err)
	}
	if _, total, _, err := q.List(1, 10, ""); err != nil || total != 0 {
		t.Fatalf("partial commit: %d %v", total, err)
	}
	inputs[50] = inputs[0]
	if n, err := q.Enqueue("batch", inputs); n != 107 || err != nil {
		t.Fatalf("enqueue: %d %v", n, err)
	}
	rows, total, _, err := q.List(1, 200, "")
	if err != nil || total != 107 || len(rows) != 107 || rows[50].Name != "Song 51" {
		t.Fatalf("FIFO: %d/%d %v", len(rows), total, err)
	}
	if rows, _, _, err := q.List(math.MaxInt, 50, ""); err != nil || len(rows) != 0 {
		t.Fatalf("overflow page: %d %v", len(rows), err)
	}
}
