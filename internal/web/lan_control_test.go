package web

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
)

func setupLanTestDB(t *testing.T) {
	t.Helper()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	_ = core.CloseConfigDB()
	t.Cleanup(func() {
		_ = core.CloseConfigDB()
	})
}

func TestDesktopLANGuardMiddleware(t *testing.T) {
	setupLanTestDB(t)
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(desktopLANGuardMiddleware())
	api := r.Group(RoutePrefix)
	api.GET("/remote", func(c *gin.Context) { c.String(http.StatusOK, "remote-ok") })
	api.GET("/settings", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	api.POST("/settings", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"saved": true}) })
	api.GET("/cookies", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"cookies": true}) })
	api.POST("/open_download_dir", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"opened": true}) })

	// 1. Default (LanControlEnabled == false): loopback allowed, LAN blocked.
	reqLocal := httptest.NewRequest(http.MethodGet, RoutePrefix+"/remote", nil)
	reqLocal.RemoteAddr = "127.0.0.1:54321"
	recLocal := httptest.NewRecorder()
	r.ServeHTTP(recLocal, reqLocal)
	if recLocal.Code != http.StatusOK {
		t.Fatalf("loopback GET /remote = %d, want 200", recLocal.Code)
	}

	reqLAN := httptest.NewRequest(http.MethodGet, RoutePrefix+"/remote", nil)
	reqLAN.RemoteAddr = "192.168.1.50:54321"
	reqLAN.Header.Set("Accept", "application/json")
	recLAN := httptest.NewRecorder()
	r.ServeHTTP(recLAN, reqLAN)
	if recLAN.Code != http.StatusForbidden {
		t.Fatalf("LAN GET /remote when disabled = %d, want 403", recLAN.Code)
	}

	// 2. Enable LAN control: LAN allowed on remote/read settings, blocked on host-only routes.
	settings := core.GetWebSettings()
	settings.LanControlEnabled = true
	if err := core.SaveWebSettings(settings); err != nil {
		t.Fatalf("SaveWebSettings: %v", err)
	}

	reqLANEnabled := httptest.NewRequest(http.MethodGet, RoutePrefix+"/remote", nil)
	reqLANEnabled.RemoteAddr = "192.168.1.50:54321"
	recLANEnabled := httptest.NewRecorder()
	r.ServeHTTP(recLANEnabled, reqLANEnabled)
	if recLANEnabled.Code != http.StatusOK {
		t.Fatalf("LAN GET /remote when enabled = %d, want 200", recLANEnabled.Code)
	}

	reqLANReadSettings := httptest.NewRequest(http.MethodGet, RoutePrefix+"/settings", nil)
	reqLANReadSettings.RemoteAddr = "192.168.1.50:54321"
	recLANReadSettings := httptest.NewRecorder()
	r.ServeHTTP(recLANReadSettings, reqLANReadSettings)
	if recLANReadSettings.Code != http.StatusOK {
		t.Fatalf("LAN GET /settings when enabled = %d, want 200", recLANReadSettings.Code)
	}

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, RoutePrefix + "/settings"},
		{http.MethodGet, RoutePrefix + "/cookies"},
		{http.MethodPost, RoutePrefix + "/open_download_dir"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.RemoteAddr = "192.168.1.50:54321"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("LAN %s %s = %d, want 403", tc.method, tc.path, rec.Code)
		}
	}
}

func TestDesktopListenAddress(t *testing.T) {
	if got := desktopListenAddress("37777", false); got != "127.0.0.1:37777" {
		t.Fatalf("desktopListenAddress(false) = %q, want 127.0.0.1:37777", got)
	}
	if got := desktopListenAddress("37777", true); got != ":37777" {
		t.Fatalf("desktopListenAddress(true) = %q, want :37777", got)
	}
}

func TestRemoteControlPageAndInfoRoutes(t *testing.T) {
	setupLanTestDB(t)
	gin.SetMode(gin.TestMode)

	r := gin.New()
	tmpl := template.Must(template.New("").ParseFS(templateFS, "templates/pages/remote.html"))
	r.SetHTMLTemplate(tmpl)
	api := r.Group(RoutePrefix)
	RegisterRemoteControlRoutes(api)

	reqPage := httptest.NewRequest(http.MethodGet, RoutePrefix+"/remote", nil)
	recPage := httptest.NewRecorder()
	r.ServeHTTP(recPage, reqPage)
	if recPage.Code != http.StatusOK {
		t.Fatalf("GET /remote status = %d, want 200", recPage.Code)
	}
	if !strings.Contains(recPage.Body.String(), "局域网遥控") {
		t.Fatalf("GET /remote body missing expected heading")
	}

	reqInfo := httptest.NewRequest(http.MethodGet, RoutePrefix+"/api/lan/info", nil)
	recInfo := httptest.NewRecorder()
	r.ServeHTTP(recInfo, reqInfo)
	if recInfo.Code != http.StatusOK {
		t.Fatalf("GET /api/lan/info status = %d, want 200", recInfo.Code)
	}
	var info LanControlInfo
	if err := json.Unmarshal(recInfo.Body.Bytes(), &info); err != nil {
		t.Fatalf("decode /api/lan/info: %v", err)
	}
	if info.Platform == "" {
		t.Fatalf("expected non-empty platform in LanControlInfo")
	}
}

func TestAIPlayerSummaryMarksLocalClient(t *testing.T) {
	hub := newAIPlayerHub()
	_, localID, unsubLocal, err := hub.subscribe("host-player")
	if err != nil {
		t.Fatalf("subscribe local: %v", err)
	}
	defer unsubLocal()
	hub.setClientMeta(localID, "desktop-webview", "127.0.0.1", true)

	_, lanID, unsubLan, err := hub.subscribe("phone-browser")
	if err != nil {
		t.Fatalf("subscribe lan: %v", err)
	}
	defer unsubLan()
	hub.setClientMeta(lanID, "mobile-safari", "192.168.1.99", false)

	snapshot := hub.snapshot("")
	var foundLocal, foundLan bool
	for _, client := range snapshot.Clients {
		if client.ClientID == "host-player" {
			foundLocal = true
			if !client.IsLocal {
				t.Fatalf("host-player IsLocal = false, want true")
			}
		}
		if client.ClientID == "phone-browser" {
			foundLan = true
			if client.IsLocal {
				t.Fatalf("phone-browser IsLocal = true, want false")
			}
		}
	}
	if !foundLocal || !foundLan {
		t.Fatalf("missing expected clients in snapshot: %+v", snapshot.Clients)
	}
}
