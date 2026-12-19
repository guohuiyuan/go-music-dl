package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/guohuiyuan/go-music-dl/core"
	"gorm.io/gorm"
)

// Exercise the real Gin routes and SQLite store, without network, media tools
// or changes to the user's music library. Fixture creation is outside b.Loop.
func BenchmarkDownloadAPI(b *testing.B) {
	dir := b.TempDir()
	b.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(dir, "bench.db"))
	b.Setenv("MUSIC_DL_COOKIE_FILE", filepath.Join(dir, "cookies.json"))
	if err := core.CloseConfigDB(); err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := core.CloseConfigDB(); err != nil {
			b.Errorf("close config database: %v", err)
		}
	})
	if _, err := core.LoadDownloadDedupSet(); err != nil {
		b.Fatal(err)
	}
	store, err := gorm.Open(sqlite.Open(core.ConfigDBPath()), &gorm.Config{})
	if err != nil {
		b.Fatal(err)
	}
	conn, err := store.DB()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := conn.Close(); err != nil {
			b.Errorf("close benchmark database: %v", err)
		}
	})
	entries := make([]core.DownloadDedupEntry, 1000)
	for i := range entries {
		name := fmt.Sprintf("歌曲 %d", i)
		entries[i] = core.DownloadDedupEntry{SongKey: "歌手 - " + name, Name: name, Artist: "歌手", RelPath: name + ".mp3"}
	}
	if err := store.CreateInBatches(entries, 100).Error; err != nil {
		b.Fatal(err)
	}
	for i := range 20 {
		if err := core.SaveDownloadRecord(entries[i].Name, "歌手", "qq", core.DownloadStatusSuccess, ""); err != nil {
			b.Fatal(err)
		}
	}
	r := newLocalMusicTestRouter()
	songs := make([]map[string]string, 200)
	for i := range songs {
		songs[i] = map[string]string{"name": fmt.Sprintf("新歌 %d", i), "artist": "歌手"}
	}
	payload, err := json.Marshal(map[string]any{"songs": songs})
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name, method, path string
		body               []byte
		want               string
	}{
		{"Precheck200", "POST", "precheck", payload, `"skipped":0`},
		{"LegacyRecords20", "GET", "records", nil, `"localRevealable":true`},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				req := httptest.NewRequest(tc.method, RoutePrefix+"/api/downloads/"+tc.path, bytes.NewReader(tc.body))
				req.Header.Set("Content-Type", "application/json")
				res := httptest.NewRecorder()
				r.ServeHTTP(res, req)
				if res.Code != http.StatusOK || !bytes.Contains(res.Body.Bytes(), []byte(tc.want)) {
					b.Fatalf("status %d: %s", res.Code, res.Body)
				}
			}
		})
	}
}
