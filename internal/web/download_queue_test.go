package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

func TestDownloadQueueAPIPersistsAppendAndRejectsCrossOrigin(t *testing.T) {
	if err := core.CloseConfigDB(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	t.Cleanup(func() {
		if err := core.CloseConfigDB(); err != nil {
			t.Error(err)
		}
	})
	q, err := core.OpenDownloadQueue()
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	RegisterDownloadQueueRoutes(r.Group("/music"), q)
	request := func(method, path string, body []byte, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://music.test/music/api/downloads/queue"+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	payload := []byte(`{"request_id":"one","songs":[{"id":"1","source":"kuwo","name":"One"},{"id":"2","source":"kuwo","name":"Two"}]}`)
	if w := request("POST", "", payload, "http://other.test"); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "", payload, "http://music.test"); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "", payload, "http://music.test"); w.Code != 202 || !bytes.Contains(w.Body.Bytes(), []byte(`"added":0`)) {
		t.Fatal(w.Code, w.Body.String())
	}
	second := []byte(`{"request_id":"two","songs":[{"id":"3","source":"kuwo","name":"Three"}]}`)
	if w := request("POST", "", second, "http://music.test"); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := core.CloseConfigDB(); err != nil {
		t.Fatal(err)
	}
	q, err = core.OpenDownloadQueue()
	if err != nil {
		t.Fatal(err)
	}
	r = gin.New()
	RegisterDownloadQueueRoutes(r.Group("/music"), q)
	w := request("GET", "?status=active", nil, "http://music.test")
	var response struct {
		Total  int
		Tasks  []core.DownloadTask
		Counts map[string]int
	}
	if err = json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || response.Total != 3 || len(response.Tasks) != 3 || response.Counts[core.TaskWaiting] != 3 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/1/cancel", nil, "http://music.test"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/1/retry", nil, "http://music.test"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	invalid := []byte(`{"request_id":"invalid","songs":[{"id":"4","source":"kuwo"},{"source":"kuwo"}]}`)
	if w := request("POST", "", invalid, "http://music.test"); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	_, total, _, err := q.List(1, 50, "")
	if err != nil || total != 3 {
		t.Fatal(total, err)
	}
	if w := request("DELETE", "/1", nil, "https://other.example"); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("DELETE", "", nil, "https://other.example"); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("DELETE", "/invalid", nil, "http://music.test"); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("DELETE", "/1", nil, "http://music.test"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("DELETE", "", nil, "http://music.test"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	_, total, _, err = q.List(1, 50, "")
	if err != nil || total != 0 {
		t.Fatal(total, err)
	}

}

// 队列处理器产出路径约定：普通本地与双写任务的 Path 必须是真实本地路径（reveal
// 可用），云端位置只进 RemotePath；直传任务 Path 为空、只有 RemotePath。
func TestQueuedDownloadTaskPaths(t *testing.T) {
	if err := core.CloseConfigDB(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	t.Cleanup(func() {
		_ = core.CloseConfigDB()
	})

	downloadDir := t.TempDir()
	localFilename := "Local Song.flac"
	localPath := filepath.Join(downloadDir, localFilename)
	if err := os.WriteFile(localPath, []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}

	oldDownloadDirect := queueDownloadSongToWebDAVOnly
	oldDownloadLocal := queueDownloadWithDedupCheck
	oldUploadSongTargets := queueUploadSongToWebDAVTargets
	oldUploadLyricTargets := queueUploadLyricToWebDAVTargets
	t.Cleanup(func() {
		queueDownloadSongToWebDAVOnly = oldDownloadDirect
		queueDownloadWithDedupCheck = oldDownloadLocal
		queueUploadSongToWebDAVTargets = oldUploadSongTargets
		queueUploadLyricToWebDAVTargets = oldUploadLyricTargets
	})

	queueDownloadWithDedupCheck = func(*model.Song, string, bool, bool, string, core.DownloadDedupIndex) (*core.DownloadedSong, error) {
		return &core.DownloadedSong{
			Data:      []byte("audio"),
			Filename:  localFilename,
			SavedPath: localPath,
		}, nil
	}
	queueDownloadSongToWebDAVOnly = func(*model.Song, bool, bool, string) (*core.DownloadedSong, error) {
		return &core.DownloadedSong{Data: []byte("audio"), Filename: "Direct Song.flac"}, nil
	}
	queueUploadSongToWebDAVTargets = func(core.WebSettings, string, []byte) core.WebDAVUploadResult {
		return core.WebDAVUploadResult{Total: 1, Succeeded: []string{"target #1"}}
	}
	queueUploadLyricToWebDAVTargets = func(core.WebSettings, string, string) core.WebDAVUploadResult {
		return core.WebDAVUploadResult{Total: 1, Succeeded: []string{"target #1"}}
	}

	// 本地 + 同步上传：Path 保留真实本地路径，云端位置进 RemotePath。
	if err := core.SaveWebSettings(core.WebSettings{
		WebDAVEnabled:  true,
		WebDAVURL:      "http://127.0.0.1:1/dav",
		WebDAVUsername: "u",
		WebDAVPassword: "p",
		WebDAVDir:      "music",
		DownloadDir:    downloadDir,
	}); err != nil {
		t.Fatal(err)
	}
	outcome, err := processQueuedDownload(core.DownloadTaskInput{
		Song:      model.Song{ID: "q-1", Source: "qq", Name: "Local Song", Artist: "Artist"},
		Directory: downloadDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Path != localPath || strings.HasPrefix(outcome.Path, "WebDAV:") {
		t.Fatalf("local task Path should be a real local path, got %q", outcome.Path)
	}
	if outcome.RemotePath != "WebDAV:music/"+localFilename {
		t.Fatalf("local task RemotePath = %q, want WebDAV:music/%s", outcome.RemotePath, localFilename)
	}

	// 直传：Path 必须为空，云端位置只进 RemotePath。
	if err := core.SaveWebSettings(core.WebSettings{
		WebDAVEnabled:    true,
		WebDAVURL:        "http://127.0.0.1:1/dav",
		WebDAVUsername:   "u",
		WebDAVPassword:   "p",
		WebDAVDir:        "music",
		WebDAVDirectOnly: true,
		DownloadDir:      downloadDir,
	}); err != nil {
		t.Fatal(err)
	}
	directOutcome, err := processQueuedDownload(core.DownloadTaskInput{
		Song:      model.Song{ID: "q-2", Source: "qq", Name: "Direct Song", Artist: "Artist"},
		Directory: downloadDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if directOutcome.Path != "" {
		t.Fatalf("direct task Path should be empty, got %q", directOutcome.Path)
	}
	if directOutcome.RemotePath != "WebDAV:music/Direct Song.flac" {
		t.Fatalf("direct task RemotePath = %q, want WebDAV:music/Direct Song.flac", directOutcome.RemotePath)
	}
}
