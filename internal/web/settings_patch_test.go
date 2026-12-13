package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
)

// postSettingsRequest 走 POST /music/settings 的解析与保存步骤，返回保存后的设置、
// 是否成功以及响应码。响应体里的运行时音质探测不参与，避免测试依赖外部服务。
func postSettingsRequest(t *testing.T, body string) (core.WebSettings, bool, int) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, RoutePrefix+"/settings", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	saved, ok := applySettingsRequest(c)
	return saved, ok, recorder.Code
}

func seedMultiTargetSettings(t *testing.T) {
	t.Helper()
	if err := core.SaveWebSettings(core.WebSettings{
		WebDAVEnabled: true,
		WebDAVTargets: []core.WebDAVTarget{
			{Name: "NAS", URL: "https://nas.example.com/dav", Username: "nas", Password: "nas-secret", Dir: "music", Enabled: true},
			{Name: "Backup", URL: "https://backup.example.com/dav", Username: "backup", Password: "backup-secret", Dir: "backup", Enabled: true},
		},
	}); err != nil {
		t.Fatalf("seed multi-target settings: %v", err)
	}
}

// 旧客户端 / 第三方脚本 POST 设置时不带 webdavTargets：已配置的多目标不能被清空。
func TestSaveSettingsEndpointKeepsWebDAVTargetsWhenFieldMissing(t *testing.T) {
	setupWebDAVTargetsDB(t)
	seedMultiTargetSettings(t)

	saved, ok, status := postSettingsRequest(t, `{"webdavEnabled":true,"webdavUrl":"https://legacy.example.com/dav","webdavUsername":"legacy","webdavPassword":"","webdavDir":"legacy","downloadTipDuration":12}`)
	if !ok || status != http.StatusOK {
		t.Fatalf("save settings = ok:%v status:%d, want 200", ok, status)
	}
	if len(saved.WebDAVTargets) != 2 {
		t.Fatalf("response targets = %#v, want both rows kept", saved.WebDAVTargets)
	}
	reloaded := core.GetWebSettings()
	if len(reloaded.WebDAVTargets) != 2 {
		t.Fatalf("stored targets = %#v, want both rows kept", reloaded.WebDAVTargets)
	}
	if got := reloaded.WebDAVTargets[0].Password; got != "nas-secret" {
		t.Fatalf("first password = %q, want nas-secret", got)
	}
	if got := reloaded.WebDAVTargets[1].Password; got != "backup-secret" {
		t.Fatalf("second password = %q, want backup-secret", got)
	}
	if reloaded.DownloadTipDuration != 12 {
		t.Fatalf("downloadTipDuration = %d, want 12", reloaded.DownloadTipDuration)
	}
}

// 显式传空数组表示用户删光了所有目标，保存后清空并回退旧单目标字段。
func TestSaveSettingsEndpointClearsWebDAVTargetsOnExplicitEmptyArray(t *testing.T) {
	setupWebDAVTargetsDB(t)
	seedMultiTargetSettings(t)

	_, ok, status := postSettingsRequest(t, `{"webdavEnabled":true,"webdavUrl":"https://legacy.example.com/dav","webdavDir":"music","webdavTargets":[]}`)
	if !ok || status != http.StatusOK {
		t.Fatalf("save settings = ok:%v status:%d, want 200", ok, status)
	}
	reloaded := core.GetWebSettings()
	if len(reloaded.WebDAVTargets) != 0 {
		t.Fatalf("stored targets = %#v, want cleared", reloaded.WebDAVTargets)
	}
	targets := core.WebDAVEnabledTargets(reloaded)
	if len(targets) != 1 || targets[0].URL != "https://legacy.example.com/dav" {
		t.Fatalf("fallback targets = %#v, want legacy single target", targets)
	}
}

// 带非空数组时整体替换目标列表。
func TestSaveSettingsEndpointReplacesWebDAVTargets(t *testing.T) {
	setupWebDAVTargetsDB(t)
	seedMultiTargetSettings(t)

	_, ok, status := postSettingsRequest(t, `{"webdavEnabled":true,"webdavTargets":[{"name":"New","url":"https://new.example.com/dav","username":"new","dir":"music","enabled":true}]}`)
	if !ok || status != http.StatusOK {
		t.Fatalf("save settings = ok:%v status:%d, want 200", ok, status)
	}
	reloaded := core.GetWebSettings()
	if len(reloaded.WebDAVTargets) != 1 {
		t.Fatalf("stored targets = %#v, want exactly one row", reloaded.WebDAVTargets)
	}
	if got := reloaded.WebDAVTargets[0].URL; got != "https://new.example.com/dav" {
		t.Fatalf("stored target URL = %q, want https://new.example.com/dav", got)
	}
}

// 载荷解析失败仍然返回 400，错误处理不变。
func TestSaveSettingsEndpointRejectsInvalidPayload(t *testing.T) {
	setupWebDAVTargetsDB(t)
	seedMultiTargetSettings(t)

	for _, body := range []string{`{`, `{"webdavEnabled":"yes"}`} {
		_, ok, status := postSettingsRequest(t, body)
		if ok || status != http.StatusBadRequest {
			t.Fatalf("body %q = ok:%v status:%d, want 400", body, ok, status)
		}
	}
	if got := len(core.GetWebSettings().WebDAVTargets); got != 2 {
		t.Fatalf("invalid payload should not touch stored targets, got %d", got)
	}
}
