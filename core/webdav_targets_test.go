package core

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/guohuiyuan/music-lib/model"
)

// fakeWebDAVServer 是测试用的极简 WebDAV 服务：支持 MKCOL / PUT / PROPFIND，
// 记录每次 PUT 的路径与内容，方便断言「多目标都收到了文件」。
type fakeWebDAVServer struct {
	t      *testing.T
	server *httptest.Server
	user   string
	pass   string

	mu     sync.Mutex
	puts   map[string]string
	reqs   []string
	reject bool
}

func newFakeWebDAVServer(t *testing.T) *fakeWebDAVServer {
	t.Helper()
	fake := &fakeWebDAVServer{
		t:    t,
		user: "dav-user",
		pass: "dav-pass",
		puts: map[string]string{},
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != fake.user || pass != fake.pass {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fake.mu.Lock()
		fake.reqs = append(fake.reqs, r.Method+" "+r.URL.Path)
		fake.mu.Unlock()
		switch r.Method {
		case "MKCOL":
			w.WriteHeader(http.StatusCreated)
		case "PROPFIND":
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:"></D:multistatus>`))
		case http.MethodHead:
			w.WriteHeader(http.StatusNotFound)
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			fake.mu.Lock()
			reject := fake.reject
			if !reject {
				fake.puts[r.URL.Path] = string(body)
			}
			fake.mu.Unlock()
			if reject {
				http.Error(w, "storage full", http.StatusInsufficientStorage)
				return
			}
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *fakeWebDAVServer) target(name, dir string, enabled bool) WebDAVTarget {
	return WebDAVTarget{
		Name:     name,
		URL:      f.server.URL + "/dav",
		Username: f.user,
		Password: f.pass,
		Dir:      dir,
		Enabled:  enabled,
	}
}

func (f *fakeWebDAVServer) putBody(remotePath string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, ok := f.puts[remotePath]
	return body, ok
}

// setupWebDAVSettingsDB 隔离配置库，避免测试之间互相污染。
func setupWebDAVSettingsDB(t *testing.T) {
	t.Helper()
	baseDir := t.TempDir()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(baseDir, "data", "settings.db"))
	t.Setenv("MUSIC_DL_COOKIE_FILE", filepath.Join(baseDir, "data", "cookies.json"))
	resetConfigStateForTest()
	t.Cleanup(resetConfigStateForTest)
}

// 旧配置（没有 webdavTargets）必须继续按单目标字段工作，且远端目录沿用默认值。
func TestWebDAVEnabledTargetsFallsBackToLegacyFields(t *testing.T) {
	settings := WebSettings{
		WebDAVEnabled:  true,
		WebDAVURL:      "  https://dav.example.com/root/  ",
		WebDAVUsername: "  user  ",
		WebDAVPassword: "secret",
		WebDAVDir:      "/",
	}
	targets := WebDAVEnabledTargets(settings)
	if len(targets) != 1 {
		t.Fatalf("legacy config should synthesize exactly one target, got %#v", targets)
	}
	target := targets[0]
	if target.URL != "https://dav.example.com/root/" {
		t.Fatalf("target URL = %q, want trimmed legacy URL", target.URL)
	}
	if target.Username != "user" {
		t.Fatalf("target username = %q, want trimmed legacy username", target.Username)
	}
	if target.Password != "secret" {
		t.Fatalf("target password = %q, want legacy password", target.Password)
	}
	if target.Dir != DefaultWebDAVDir {
		t.Fatalf("target dir = %q, want default %q", target.Dir, DefaultWebDAVDir)
	}
	if !target.Enabled {
		t.Fatal("synthesized legacy target must be enabled")
	}

	// 总开关关闭时一个目标都不返回（与旧 WebDAVConfigured 语义一致）。
	if got := WebDAVEnabledTargets(WebSettings{WebDAVURL: "https://dav.example.com"}); len(got) != 0 {
		t.Fatalf("disabled webdav should yield no targets, got %#v", got)
	}
	// 未填地址时同样没有目标。
	if got := WebDAVEnabledTargets(WebSettings{WebDAVEnabled: true}); len(got) != 0 {
		t.Fatalf("empty legacy url should yield no targets, got %#v", got)
	}
}

// 一旦配置了 webdavTargets，旧的单目标字段不再参与上传，禁用的 target 被跳过。
func TestWebDAVEnabledTargetsPrefersConfiguredTargets(t *testing.T) {
	settings := WebSettings{
		WebDAVEnabled:  true,
		WebDAVURL:      "https://legacy.example.com/dav",
		WebDAVUsername: "legacy",
		WebDAVPassword: "legacy-secret",
		WebDAVDir:      "legacy",
		WebDAVTargets: []WebDAVTarget{
			{Name: "A", URL: " https://a.example.com/dav ", Username: "ua", Password: "pa", Dir: "/music/", Enabled: true},
			{Name: "B", URL: "https://b.example.com/dav", Dir: "/backup/", Enabled: false},
			{Name: "empty", URL: "  ", Enabled: true},
		},
	}
	targets := WebDAVEnabledTargets(settings)
	if len(targets) != 1 {
		t.Fatalf("expected only the enabled target, got %#v", targets)
	}
	if targets[0].URL != "https://a.example.com/dav" || targets[0].Dir != "music" {
		t.Fatalf("unexpected target after normalization: %#v", targets[0])
	}
	if targets[0].Name != "A" {
		t.Fatalf("target name = %q, want A", targets[0].Name)
	}
}

// 多目标全成功：两个假 WebDAV 都必须收到同一个文件（保留各自目录布局）。
func TestUploadSongToAllWebDAVTargets(t *testing.T) {
	primary := newFakeWebDAVServer(t)
	backup := newFakeWebDAVServer(t)
	settings := WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			primary.target("primary", "music", true),
			backup.target("backup", "mirror", true),
		},
	}

	if err := UploadSongToWebDAV(settings, "Artist/Album/Song.mp3", []byte("audio-data")); err != nil {
		t.Fatalf("UploadSongToWebDAV: %v", err)
	}

	if body, ok := primary.putBody("/dav/music/Artist/Album/Song.mp3"); !ok || body != "audio-data" {
		t.Fatalf("primary target missing upload (ok=%v body=%q)", ok, body)
	}
	if body, ok := backup.putBody("/dav/mirror/Artist/Album/Song.mp3"); !ok || body != "audio-data" {
		t.Fatalf("backup target missing upload (ok=%v body=%q)", ok, body)
	}

	result := UploadSongToWebDAVTargets(settings, "Artist/Album/Song.mp3", []byte("audio-data"))
	if result.Total != 2 || len(result.Succeeded) != 2 || len(result.Failed) != 0 {
		t.Fatalf("unexpected aggregate result: %#v", result)
	}
	if result.Error() != nil {
		t.Fatalf("all targets succeeded, got error %v", result.Error())
	}
}

// 多目标部分失败：单个目标失败不阻塞其他目标，返回值给出失败清单与原因。
func TestUploadSongToAllWebDAVTargetsPartialFailure(t *testing.T) {
	primary := newFakeWebDAVServer(t)
	broken := newFakeWebDAVServer(t)
	broken.reject = true
	settings := WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			primary.target("primary", "music", true),
			broken.target("broken", "music", true),
		},
	}

	result := UploadSongToWebDAVTargets(settings, "Song.mp3", []byte("audio"))
	if result.Total != 2 {
		t.Fatalf("Total = %d, want 2", result.Total)
	}
	if len(result.Succeeded) != 1 || result.Succeeded[0] != "primary" {
		t.Fatalf("Succeeded = %#v, want [primary]", result.Succeeded)
	}
	if len(result.Failed) != 1 || result.Failed[0].Name != "broken" {
		t.Fatalf("Failed = %#v, want one broken target", result.Failed)
	}
	if !strings.Contains(result.Failed[0].Err.Error(), "storage full") {
		t.Fatalf("failure reason = %q, want server message", result.Failed[0].Err.Error())
	}
	if _, ok := primary.putBody("/dav/music/Song.mp3"); !ok {
		t.Fatal("primary target should still receive the file when another target fails")
	}

	err := result.Error()
	if err == nil {
		t.Fatal("partial failure must aggregate into an error")
	}
	for _, want := range []string{"1/2 targets failed", "[broken]", "storage full"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("aggregate error %q missing %q", err.Error(), want)
		}
	}

	// 兼容层把同一个聚合错误返回给老调用方。
	legacyErr := UploadSongToWebDAV(settings, "Song.mp3", []byte("audio"))
	if legacyErr == nil || !strings.Contains(legacyErr.Error(), "1/2 targets failed") {
		t.Fatalf("compat wrapper error = %v, want aggregated partial failure", legacyErr)
	}
}

// 歌词 sidecar 也要分发到全部目标。
func TestUploadLyricToAllWebDAVTargets(t *testing.T) {
	primary := newFakeWebDAVServer(t)
	backup := newFakeWebDAVServer(t)
	settings := WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			primary.target("primary", "music", true),
			backup.target("backup", "music", true),
		},
	}

	if err := UploadLyricToWebDAV(settings, "Song.lrc", "[00:00.00]hello"); err != nil {
		t.Fatalf("UploadLyricToWebDAV: %v", err)
	}
	for name, fake := range map[string]*fakeWebDAVServer{"primary": primary, "backup": backup} {
		body, ok := fake.putBody("/dav/music/Song.lrc")
		if !ok {
			t.Fatalf("%s target missing lyric upload", name)
		}
		if !strings.Contains(body, "hello") {
			t.Fatalf("%s lyric body = %q, want original text", name, body)
		}
	}
}

// 同 URL+Dir 的重复目标必须在保存时被拒绝；禁用后允许保留。
func TestSaveWebSettingsRejectsDuplicateWebDAVTargets(t *testing.T) {
	setupWebDAVSettingsDB(t)

	settings := WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{Name: "A", URL: "https://dav.example.com/dav", Dir: "music", Enabled: true},
			{Name: "B", URL: "https://DAV.example.com/dav/", Dir: "/music/", Enabled: true},
		},
	}
	err := SaveWebSettings(settings)
	if !errors.Is(err, ErrInvalidWebSettings) {
		t.Fatalf("duplicate targets should be rejected with ErrInvalidWebSettings, got %v", err)
	}
	if !strings.Contains(err.Error(), "duplicates") {
		t.Fatalf("duplicate error should explain the conflict, got %v", err)
	}

	// 禁用其中一个重复目标后允许保存（方便临时关闭而不是删配置）。
	settings.WebDAVTargets[1].Enabled = false
	if err := SaveWebSettings(settings); err != nil {
		t.Fatalf("disabled duplicate target should be allowed: %v", err)
	}
	saved := GetWebSettings()
	if len(saved.WebDAVTargets) != 2 {
		t.Fatalf("saved targets = %#v, want both rows kept", saved.WebDAVTargets)
	}

	// 不同远端目录不算重复。
	settings.WebDAVTargets[1].Enabled = true
	settings.WebDAVTargets[1].Dir = "backup"
	if err := SaveWebSettings(settings); err != nil {
		t.Fatalf("targets with different dir should be allowed: %v", err)
	}
}

// 同一实例、同一 URL、同一远端目录，用户名不同就是不同目标：
// 不同用户各自有 base_path，远端目录相同也不冲突，保存必须放行。
func TestSaveWebSettingsAllowsSameEndpointDifferentUsers(t *testing.T) {
	setupWebDAVSettingsDB(t)

	settings := WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{Name: "有道", URL: "http://127.0.0.1:5244/dav/", Username: "music-ydc", Password: "pass-ydc", Dir: "music", Enabled: true},
			{Name: "本地", URL: "http://127.0.0.1:5244/dav", Username: "music", Password: "pass-local", Dir: "music", Enabled: true},
			{Name: "R2", URL: "http://127.0.0.1:5244/dav/", Username: "music-r2", Password: "pass-r2", Dir: "music", Enabled: true},
		},
	}
	if err := SaveWebSettings(settings); err != nil {
		t.Fatalf("targets differing only by username should be allowed: %v", err)
	}
	saved := GetWebSettings()
	if len(saved.WebDAVTargets) != 3 {
		t.Fatalf("saved targets = %#v, want all 3 rows kept", saved.WebDAVTargets)
	}
	for index, want := range []string{"pass-ydc", "pass-local", "pass-r2"} {
		if got := saved.WebDAVTargets[index].Password; got != want {
			t.Fatalf("target %d password = %q, want %q", index, got, want)
		}
	}
}

// 用户名也相同才是真正的重复目标；用户名大小写不同按同一个用户处理。
func TestSaveWebSettingsRejectsDuplicateTargetsWithSameUsername(t *testing.T) {
	setupWebDAVSettingsDB(t)

	settings := WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{Name: "A", URL: "https://dav.example.com/dav", Username: "music", Dir: "music", Enabled: true},
			{Name: "B", URL: "https://DAV.example.com/dav/", Username: "Music", Dir: "/music/", Enabled: true},
		},
	}
	err := SaveWebSettings(settings)
	if !errors.Is(err, ErrInvalidWebSettings) {
		t.Fatalf("same url+dir+username should be rejected with ErrInvalidWebSettings, got %v", err)
	}
	if !strings.Contains(err.Error(), "duplicates") {
		t.Fatalf("duplicate error should explain the conflict, got %v", err)
	}

	// 只改用户名，就是另一份合法目标。
	settings.WebDAVTargets[1].Username = "music-r2"
	if err := SaveWebSettings(settings); err != nil {
		t.Fatalf("target with a different username should be allowed: %v", err)
	}
}

// 匿名 WebDAV（用户名为空）仍然只靠 URL+Dir 判重，两个空用户名不能并存。
func TestSaveWebSettingsRejectsDuplicateAnonymousTargets(t *testing.T) {
	setupWebDAVSettingsDB(t)

	settings := WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{Name: "A", URL: "https://dav.example.com/dav", Dir: "music", Enabled: true},
			{Name: "B", URL: "https://dav.example.com/dav/", Dir: "/music/", Enabled: true},
		},
	}
	err := SaveWebSettings(settings)
	if !errors.Is(err, ErrInvalidWebSettings) {
		t.Fatalf("two anonymous targets with same url+dir should be rejected, got %v", err)
	}

	// 匿名目标旁边可以再挂一个带用户名的目标。
	settings.WebDAVTargets[1].Username = "backup"
	if err := SaveWebSettings(settings); err != nil {
		t.Fatalf("anonymous target plus named target should be allowed: %v", err)
	}
}

// 页面不回显密码：保存时密码为空必须按 URL+Dir+Username 继承（含旧单目标字段）。
func TestSaveWebSettingsInheritsWebDAVTargetPasswords(t *testing.T) {
	setupWebDAVSettingsDB(t)

	if err := SaveWebSettings(WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{URL: "https://a.example.com/dav", Username: "ua", Password: "secret-a", Dir: "music", Enabled: true},
			{URL: "https://b.example.com/dav", Username: "ub", Password: "secret-b", Dir: "music", Enabled: true},
		},
	}); err != nil {
		t.Fatalf("initial save: %v", err)
	}

	// 模拟 GET /music/settings 脱敏后原样回存。
	saved := GetWebSettings()
	for index := range saved.WebDAVTargets {
		saved.WebDAVTargets[index].Password = ""
	}
	if err := SaveWebSettings(saved); err != nil {
		t.Fatalf("save without passwords: %v", err)
	}
	reloaded := GetWebSettings()
	if got := reloaded.WebDAVTargets[0].Password; got != "secret-a" {
		t.Fatalf("target A password = %q, want inherited secret-a", got)
	}
	if got := reloaded.WebDAVTargets[1].Password; got != "secret-b" {
		t.Fatalf("target B password = %q, want inherited secret-b", got)
	}

	// 旧单目标配置平滑迁移到 targets 时，密码同样继承。
	if err := SaveWebSettings(WebSettings{
		WebDAVEnabled:  true,
		WebDAVURL:      "https://legacy.example.com/dav",
		WebDAVUsername: "legacy",
		WebDAVPassword: "legacy-secret",
		WebDAVDir:      "music",
	}); err != nil {
		t.Fatalf("save legacy config: %v", err)
	}
	if err := SaveWebSettings(WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{URL: "https://legacy.example.com/dav", Username: "legacy", Dir: "music", Enabled: true},
		},
	}); err != nil {
		t.Fatalf("save migrated config: %v", err)
	}
	migrated := GetWebSettings()
	if got := migrated.WebDAVTargets[0].Password; got != "legacy-secret" {
		t.Fatalf("migrated target password = %q, want legacy-secret", got)
	}
}

// 同 URL+Dir、不同用户时，密码必须按用户名分别继承，不能串到别的目标上。
func TestSaveWebSettingsInheritsPasswordsPerUser(t *testing.T) {
	setupWebDAVSettingsDB(t)

	if err := SaveWebSettings(WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{URL: "http://127.0.0.1:5244/dav", Username: "music-ydc", Password: "pass-ydc", Dir: "music", Enabled: true},
			{URL: "http://127.0.0.1:5244/dav", Username: "music", Password: "pass-local", Dir: "music", Enabled: true},
			{URL: "http://127.0.0.1:5244/dav", Username: "music-r2", Password: "pass-r2", Dir: "music", Enabled: true},
		},
	}); err != nil {
		t.Fatalf("initial save: %v", err)
	}

	// 模拟 GET /music/settings 脱敏后原样回存。
	saved := GetWebSettings()
	for index := range saved.WebDAVTargets {
		saved.WebDAVTargets[index].Password = ""
	}
	if err := SaveWebSettings(saved); err != nil {
		t.Fatalf("save without passwords: %v", err)
	}
	reloaded := GetWebSettings()
	for index, want := range []string{"pass-ydc", "pass-local", "pass-r2"} {
		if got := reloaded.WebDAVTargets[index].Password; got != want {
			t.Fatalf("target %d password = %q, want %q", index, got, want)
		}
	}
}

// 判重键的归一化：URL 的 scheme/host 与用户名不区分大小写，URL 末尾斜杠和目录首尾
// 斜杠忽略，目录本身大小写敏感，空用户名可用。
func TestWebDAVTargetKeyNormalization(t *testing.T) {
	equivalent := []WebDAVTarget{
		{URL: "https://DAV.example.com/dav/", Username: " Music ", Dir: "/music/"},
		{URL: "https://dav.example.com/dav", Username: "music", Dir: "music"},
	}
	if left, right := webDAVTargetKey(equivalent[0]), webDAVTargetKey(equivalent[1]); left != right {
		t.Fatalf("equivalent targets should share a key: %q != %q", left, right)
	}

	distinct := []WebDAVTarget{
		{URL: "https://dav.example.com/dav", Username: "music", Dir: "music"},
		{URL: "https://dav.example.com/dav", Username: "music", Dir: "Music"},
		{URL: "https://dav.example.com/dav", Username: "music-r2", Dir: "music"},
		{URL: "https://dav.example.com/dav", Dir: "music"},
		{URL: "https://other.example.com/dav", Username: "music", Dir: "music"},
	}
	seen := map[string]bool{}
	for _, target := range distinct {
		key := webDAVTargetKey(target)
		if seen[key] {
			t.Fatalf("distinct targets collided on key %q: %#v", key, target)
		}
		seen[key] = true
	}

	// 没有 scheme/host 的地址沿用原来的 TrimRight 兜底。
	noScheme := []WebDAVTarget{
		{URL: "dav.example.com/dav/", Username: "music", Dir: "music"},
		{URL: "dav.example.com/dav", Username: "music", Dir: "music"},
	}
	if left, right := webDAVTargetKey(noScheme[0]), webDAVTargetKey(noScheme[1]); left != right {
		t.Fatalf("trailing slash should be ignored without scheme: %q != %q", left, right)
	}
}

// 规范化：裁剪字段、补默认目录、丢弃空地址占位行；空列表保持 nil 以便 omitempty。
func TestNormalizeWebDAVTargets(t *testing.T) {
	normalized := normalizeWebSettings(WebSettings{
		WebDAVTargets: []WebDAVTarget{
			{Name: "  A  ", URL: "  https://dav.example.com/dav  ", Dir: "/music/", Enabled: true},
			{Name: "占位行", URL: "   "},
		},
	}).WebDAVTargets
	if len(normalized) != 1 {
		t.Fatalf("normalized targets = %#v, want only the real row", normalized)
	}
	if normalized[0].Name != "A" || normalized[0].URL != "https://dav.example.com/dav" {
		t.Fatalf("unexpected normalized target: %#v", normalized[0])
	}
	if normalized[0].Dir != "music" {
		t.Fatalf("dir = %q, want music", normalized[0].Dir)
	}

	if got := normalizeWebSettings(WebSettings{WebDAVTargets: []WebDAVTarget{}}).WebDAVTargets; got != nil {
		t.Fatalf("empty target list should stay nil for omitempty, got %#v", got)
	}
}

// 单目标展示保持旧格式，多目标额外标注数量。
func TestWebDAVRemoteDisplay(t *testing.T) {
	legacy := WebSettings{WebDAVEnabled: true, WebDAVURL: "https://dav.example.com/dav", WebDAVDir: "music"}
	if got := WebDAVRemoteDisplay(legacy, "Song.mp3"); got != "WebDAV:music/Song.mp3" {
		t.Fatalf("legacy display = %q, want WebDAV:music/Song.mp3", got)
	}

	multi := WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []WebDAVTarget{
			{URL: "https://a.example.com/dav", Dir: "music", Enabled: true},
			{URL: "https://b.example.com/dav", Dir: "music", Enabled: true},
		},
	}
	if got := WebDAVRemoteDisplay(multi, "Song.mp3"); got != "WebDAV:music/Song.mp3 等 2 个目标" {
		t.Fatalf("multi display = %q, want first target plus target count", got)
	}
}

// 直传模式的多目标：云端去重探测只针对第一个启用目标（不产生 N 倍 PROPFIND）。
func TestDownloadSongToWebDAVOnlyMultiTargetProbeUsesPrimary(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(baseDir, "data", "settings.db"))
	t.Setenv("MUSIC_DL_COOKIE_FILE", filepath.Join(baseDir, "data", "cookies.json"))
	resetConfigStateForTest()
	t.Cleanup(resetConfigStateForTest)

	primary := newWebDAVProbeServer(t, nil)
	backup := newWebDAVProbeServer(t, nil)
	song := &model.Song{ID: "m-1", Source: "netease", Name: "Multi Song", Artist: "Tester"}
	existing := BuildDownloadFilename(song, "flac", "")
	primary.existing["/dav/music/"+existing] = true

	if err := SaveWebSettings(WebSettings{
		WebDAVEnabled:         true,
		WebDAVDirectOnly:      true,
		DownloadLyricsToLocal: true,
		WebDAVTargets: []WebDAVTarget{
			{Name: "primary", URL: primary.server.URL + "/dav", Username: primary.user, Password: primary.pass, Dir: "music", Enabled: true},
			{Name: "backup", URL: backup.server.URL + "/dav", Username: backup.user, Password: backup.pass, Dir: "music", Enabled: true},
		},
	}); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	result, err := DownloadSongToWebDAVOnly(song, false, false, "")
	if err != nil {
		t.Fatalf("DownloadSongToWebDAVOnly: %v", err)
	}
	if !result.Skipped || result.Filename != existing {
		t.Fatalf("expected skip from primary target probe, got skipped=%v filename=%q", result.Skipped, result.Filename)
	}
	if len(backup.head) != 0 {
		t.Fatalf("backup target must not be probed, got HEADs: %v", backup.head)
	}
}

// 目标数量上限校验：超过上限时返回可识别的配置错误。
func TestValidateWebDAVTargetsRejectsTooManyTargets(t *testing.T) {
	setupWebDAVSettingsDB(t)
	targets := make([]WebDAVTarget, 0, maxWebDAVTargets+1)
	for index := 0; index <= maxWebDAVTargets; index++ {
		targets = append(targets, WebDAVTarget{
			URL:     "https://dav" + string(rune('a'+index)) + ".example.com/dav",
			Dir:     "music",
			Enabled: true,
		})
	}
	err := SaveWebSettings(WebSettings{WebDAVEnabled: true, WebDAVTargets: targets})
	if !errors.Is(err, ErrInvalidWebSettings) {
		t.Fatalf("too many targets should be rejected with ErrInvalidWebSettings, got %v", err)
	}
}
