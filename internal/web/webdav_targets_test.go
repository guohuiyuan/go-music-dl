package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

// setupWebDAVTargetsDB 隔离配置库，避免测试之间互相污染。
func setupWebDAVTargetsDB(t *testing.T) {
	t.Helper()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	_ = core.CloseConfigDB()
	t.Cleanup(func() {
		_ = core.CloseConfigDB()
	})
}

// newFakeWebDAVHandler 起一个极简 WebDAV 服务，记录收到的 PUT 内容。
func newFakeWebDAVHandler(t *testing.T) (*httptest.Server, *sync.Map) {
	t.Helper()
	received := &sync.Map{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case "PROPFIND":
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:"></D:multistatus>`))
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			received.Store(r.URL.Path, string(body))
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(server.Close)
	return server, received
}

// 多目标部分失败：本地文件已保存，成功的目标仍写 RemotePath，
// 失败目标进 Warning（对应上游「下载完成，有警告」的展示路径）。
func TestQueuedDownloadMultiTargetPartialFailure(t *testing.T) {
	setupWebDAVTargetsDB(t)

	downloadDir := t.TempDir()
	localFilename := "Local Song.flac"
	localPath := filepath.Join(downloadDir, localFilename)

	server, received := newFakeWebDAVHandler(t)

	oldDownloadLocal := queueDownloadWithDedupCheck
	t.Cleanup(func() {
		queueDownloadWithDedupCheck = oldDownloadLocal
	})
	queueDownloadWithDedupCheck = func(*model.Song, string, bool, bool, string, core.DownloadDedupIndex) (*core.DownloadedSong, error) {
		return &core.DownloadedSong{
			Data:      []byte("audio"),
			Filename:  localFilename,
			SavedPath: localPath,
		}, nil
	}

	if err := core.SaveWebSettings(core.WebSettings{
		DownloadDir:   downloadDir,
		WebDAVEnabled: true,
		WebDAVTargets: []core.WebDAVTarget{
			{Name: "primary", URL: server.URL + "/dav", Dir: "music", Enabled: true},
			// 127.0.0.1:1 必定连接失败，用来模拟单个目标不可用。
			{Name: "broken", URL: "http://127.0.0.1:1/dav", Dir: "music", Enabled: true},
		},
	}); err != nil {
		t.Fatal(err)
	}

	outcome, err := processQueuedDownload(core.DownloadTaskInput{
		Song:      model.Song{ID: "m-1", Source: "qq", Name: "Local Song", Artist: "Artist"},
		Directory: downloadDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Path != localPath {
		t.Fatalf("local task Path = %q, want real local path %q", outcome.Path, localPath)
	}
	if outcome.RemotePath != "WebDAV:music/"+localFilename+" 等 2 个目标" {
		t.Fatalf("RemotePath = %q, want first target plus target count", outcome.RemotePath)
	}
	for _, want := range []string{"WebDAV:", "1/2 targets failed", "[broken]", "connection refused"} {
		if !strings.Contains(outcome.Warning, want) {
			t.Fatalf("Warning %q missing %q", outcome.Warning, want)
		}
	}
	if body, ok := received.Load("/dav/music/Local Song.flac"); !ok || body != "audio" {
		t.Fatalf("working target did not receive the file (ok=%v body=%v)", ok, body)
	}
}

// GET /music/settings 不返回多目标密码；把脱敏结果原样存回去也不能丢密码。
func TestPublicWebSettingsMasksWebDAVTargetPasswords(t *testing.T) {
	setupWebDAVTargetsDB(t)

	if err := core.SaveWebSettings(core.WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []core.WebDAVTarget{
			{Name: "primary", URL: "https://a.example.com/dav", Username: "ua", Password: "secret-a", Dir: "music", Enabled: true},
			{Name: "backup", URL: "https://b.example.com/dav", Username: "ub", Password: "secret-b", Dir: "backup", Enabled: true},
		},
	}); err != nil {
		t.Fatal(err)
	}

	public := publicWebSettings()
	if len(public.WebDAVTargets) != 2 {
		t.Fatalf("public settings targets = %#v, want 2 rows", public.WebDAVTargets)
	}
	for _, target := range public.WebDAVTargets {
		if target.Password != "" {
			t.Fatalf("target %q password leaked: %q", target.Name, target.Password)
		}
	}
	if public.WebDAVTargets[0].URL != "https://a.example.com/dav" {
		t.Fatalf("target URL should stay visible, got %q", public.WebDAVTargets[0].URL)
	}

	// 模拟前端把脱敏后的整份配置 POST 回来：密码必须按 URL+Dir 继承。
	if err := core.SaveWebSettings(public); err != nil {
		t.Fatal(err)
	}
	reloaded := core.GetWebSettings()
	if got := reloaded.WebDAVTargets[0].Password; got != "secret-a" {
		t.Fatalf("primary password after masked round-trip = %q, want secret-a", got)
	}
	if got := reloaded.WebDAVTargets[1].Password; got != "secret-b" {
		t.Fatalf("backup password after masked round-trip = %q, want secret-b", got)
	}
}

// 设置页必须有多目标编辑入口，且前端收集/渲染逻辑齐全（沿用上游 UI token 测试风格）。
func TestSettingsPageHasMultiWebDAVTargetUI(t *testing.T) {
	modal := readEmbeddedTemplate(t, "templates/partials/modals.html")
	for _, want := range []string{
		`id="webdav-targets-block"`,
		`id="webdav-targets-list"`,
		`id="webdav-target-add"`,
		`id="webdav-targets-hint"`,
	} {
		if !strings.Contains(modal, want) {
			t.Fatalf("modals.html missing multi-target token %q", want)
		}
	}

	js := readEmbeddedTemplate(t, "templates/static/js/app.js")
	for _, want := range []string{
		`function normalizeWebDAVTarget(target)`,
		`function renderWebDAVTargetRows(targets)`,
		`function addWebDAVTargetRow()`,
		`function readWebDAVTargetsFromForm()`,
		`webdavTargets,`,
		`webdavTargets: [],`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js missing multi-target token %q", want)
		}
	}
	// 旧单目标字段与总开关必须保留，保证老用户界面与配置不变。
	for _, want := range []string{
		`setting-webdav-enabled`,
		`setting-webdav-url`,
		`webdav-settings-fields`,
		// 与 WebDAV 无关的设置项不能被多目标改动顺手删掉。
		`function bindSearchFilterSettingEvents()`,
		`function syncSearchFilterControls()`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js dropped legacy single-target token %q", want)
		}
	}
}
