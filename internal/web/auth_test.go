package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
)

func TestPrepareSetupTokenLifecycle(t *testing.T) {
	resetAuthRuntimeForTest()
	t.Cleanup(resetAuthRuntimeForTest)

	token, err := prepareSetupToken(core.WebAuthSettings{Username: core.DefaultWebAuthUsername})
	if err != nil {
		t.Fatalf("prepare setup token: %v", err)
	}
	if token == "" {
		t.Fatal("setup token should not be empty")
	}
	if got := currentSetupToken(); got != token {
		t.Fatalf("current setup token = %q, want %q", got, token)
	}

	again, err := prepareSetupToken(core.WebAuthSettings{Username: core.DefaultWebAuthUsername})
	if err != nil {
		t.Fatalf("prepare setup token again: %v", err)
	}
	if again != token {
		t.Fatalf("setup token changed before consumption: got %q want %q", again, token)
	}

	consumeSetupToken()
	if got := currentSetupToken(); got != "" {
		t.Fatalf("setup token should be consumed, got %q", got)
	}

	configuredToken, err := prepareSetupToken(core.WebAuthSettings{
		Username:      "owner",
		PasswordHash:  "hash",
		SessionSecret: "secret",
	})
	if err != nil {
		t.Fatalf("prepare configured setup token: %v", err)
	}
	if configuredToken != "" {
		t.Fatalf("configured auth should not have setup token, got %q", configuredToken)
	}
}

func TestSessionValueValidation(t *testing.T) {
	settings := core.WebAuthSettings{
		Username:      "owner",
		PasswordHash:  "hash",
		SessionSecret: "secret",
	}
	now := time.Unix(1000, 0)

	value, err := createSessionValue(settings, now)
	if err != nil {
		t.Fatalf("create session value: %v", err)
	}
	if !validateSessionValue(settings, value, now.Add(time.Minute)) {
		t.Fatal("fresh session should be valid")
	}
	if validateSessionValue(settings, value+"x", now.Add(time.Minute)) {
		t.Fatal("tampered session should be invalid")
	}
	if validateSessionValue(settings, value, now.Add(sessionMaxAge+time.Second)) {
		t.Fatal("expired session should be invalid")
	}

	otherSettings := settings
	otherSettings.SessionSecret = "other-secret"
	if validateSessionValue(otherSettings, value, now.Add(time.Minute)) {
		t.Fatal("session signed with another secret should be invalid")
	}
}

func TestLoginFailureLocksAndClears(t *testing.T) {
	resetAuthRuntimeForTest()
	t.Cleanup(resetAuthRuntimeForTest)

	now := time.Unix(1000, 0)
	key := "owner|127.0.0.1"
	firstLockedUntil := recordLoginFailure(key, now)
	if firstLockedUntil.Sub(now) != loginLockBaseDelay {
		t.Fatalf("first lock delay = %s, want %s", firstLockedUntil.Sub(now), loginLockBaseDelay)
	}
	if got, locked := loginLockedUntil(key, now.Add(500*time.Millisecond)); !locked || !got.Equal(firstLockedUntil) {
		t.Fatalf("login should be locked until %s, got %s locked=%v", firstLockedUntil, got, locked)
	}
	if _, locked := loginLockedUntil(key, firstLockedUntil.Add(time.Millisecond)); locked {
		t.Fatal("expired lock should not remain locked")
	}

	secondLockedUntil := recordLoginFailure(key, firstLockedUntil.Add(time.Millisecond))
	if secondLockedUntil.Sub(firstLockedUntil.Add(time.Millisecond)) != 2*loginLockBaseDelay {
		t.Fatalf("second lock delay = %s, want %s", secondLockedUntil.Sub(firstLockedUntil.Add(time.Millisecond)), 2*loginLockBaseDelay)
	}
	clearLoginFailures(key)
	if _, locked := loginLockedUntil(key, secondLockedUntil.Add(-time.Millisecond)); locked {
		t.Fatal("cleared failures should unlock login")
	}
}

func TestSafeAuthRedirectTarget(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{raw: "", want: RoutePrefix},
		{raw: "/music/search?q=test", want: "/music/search?q=test"},
		{raw: "/music/login", want: RoutePrefix},
		{raw: "/music/setup", want: RoutePrefix},
		{raw: "/other", want: RoutePrefix},
		{raw: "https://example.com/music", want: RoutePrefix},
		{raw: "//example.com/music", want: RoutePrefix},
	}

	for _, tt := range tests {
		if got := safeAuthRedirectTarget(tt.raw); got != tt.want {
			t.Fatalf("safeAuthRedirectTarget(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestLoginAuthPageDoesNotRenderProvidedUsername(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	router.GET(RoutePrefix+"/login", func(c *gin.Context) {
		renderAuthPage(c, "login", "", "private-owner")
	})

	req := httptest.NewRequest(http.MethodGet, RoutePrefix+"/login", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if strings.Contains(body, "private-owner") {
		t.Fatal("login page should not render configured username")
	}
	if strings.Contains(body, `name="username" value=`) {
		t.Fatal("login username input should not render a value attribute")
	}
	if !strings.Contains(body, `name="username"`) || !strings.Contains(body, `autocomplete="off"`) {
		t.Fatal("login username input should disable autocomplete")
	}
}

func TestSetupAuthPageKeepsProvidedUsername(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	router.GET(RoutePrefix+"/setup", func(c *gin.Context) {
		renderAuthPage(c, "setup", "", "setup-owner")
	})

	req := httptest.NewRequest(http.MethodGet, RoutePrefix+"/setup", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `name="username" value="setup-owner" autocomplete="username"`) {
		t.Fatal("setup username input should preserve the provided username")
	}
}

func TestAllowSaveLocalRequestRequiresPostAndSameOriginXHR(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		method     string
		origin     string
		xrw        string
		wantStatus int
		wantAllow  bool
	}{
		{name: "get rejected", method: http.MethodGet, xrw: "XMLHttpRequest", wantStatus: http.StatusMethodNotAllowed},
		{name: "missing xhr rejected", method: http.MethodPost, wantStatus: http.StatusForbidden},
		{name: "cross origin rejected", method: http.MethodPost, xrw: "XMLHttpRequest", origin: "https://evil.example", wantStatus: http.StatusForbidden},
		{name: "same origin allowed", method: http.MethodPost, xrw: "XMLHttpRequest", origin: "http://example.test", wantAllow: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			req := httptest.NewRequest(tt.method, "http://example.test"+RoutePrefix+"/download?save_local=1", nil)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.xrw != "" {
				req.Header.Set("X-Requested-With", tt.xrw)
			}
			c.Request = req

			gotAllow := allowSaveLocalRequest(c)
			if gotAllow != tt.wantAllow {
				t.Fatalf("allowSaveLocalRequest = %v, want %v", gotAllow, tt.wantAllow)
			}
			if !tt.wantAllow && rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestAuthRequiredRedirectsWhenSetupMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(authRequired(func() (core.WebAuthSettings, error) {
		return core.WebAuthSettings{Username: core.DefaultWebAuthUsername}, nil
	}))
	router.GET(RoutePrefix, func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, RoutePrefix, nil)
	req.Header.Set("Accept", "text/html")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if got := rec.Header().Get("Location"); got != RoutePrefix+"/setup" {
		t.Fatalf("Location = %q, want setup", got)
	}
}

func TestAuthRequiredAllowsSignedSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	settings := core.WebAuthSettings{
		Username:      "owner",
		PasswordHash:  "hash",
		SessionSecret: "secret",
	}
	value, err := createSessionValue(settings, time.Now())
	if err != nil {
		t.Fatalf("create session value: %v", err)
	}

	router := gin.New()
	router.Use(authRequired(func() (core.WebAuthSettings, error) {
		return settings, nil
	}))
	router.GET(RoutePrefix, func(c *gin.Context) {
		username, _ := c.Get("AuthUsername")
		c.String(http.StatusOK, username.(string))
	})

	req := httptest.NewRequest(http.MethodGet, RoutePrefix, nil)
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: value})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.String() != "owner" {
		t.Fatalf("body = %q, want owner", rec.Body.String())
	}
}

func TestDesktopModeSkipsWebAuthMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	api := router.Group(RoutePrefix)
	bindAuthMiddleware(api, StartOptions{DisableAuth: true})
	api.GET("", func(c *gin.Context) {
		c.String(http.StatusOK, "desktop")
	})

	req := httptest.NewRequest(http.MethodGet, RoutePrefix, nil)
	req.Header.Set("Accept", "text/html")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.String() != "desktop" {
		t.Fatalf("body = %q, want desktop", rec.Body.String())
	}
}

func TestConfigAuthOnlyProtectsConfigRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	api := router.Group(RoutePrefix)
	configAPI := api.Group("")
	configAPI.Use(authRequired(func() (core.WebAuthSettings, error) {
		return core.WebAuthSettings{Username: core.DefaultWebAuthUsername}, nil
	}))
	api.GET("", func(c *gin.Context) {
		c.String(http.StatusOK, "public")
	})
	configAPI.GET("/cookies", func(c *gin.Context) {
		c.String(http.StatusOK, "config")
	})
	configAPI.HEAD("/cookies", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	publicReq := httptest.NewRequest(http.MethodGet, RoutePrefix, nil)
	publicReq.Header.Set("Accept", "text/html")
	publicRec := httptest.NewRecorder()
	router.ServeHTTP(publicRec, publicReq)
	if publicRec.Code != http.StatusOK {
		t.Fatalf("public status = %d, want %d", publicRec.Code, http.StatusOK)
	}

	configReq := httptest.NewRequest(http.MethodGet, RoutePrefix+"/cookies", nil)
	configReq.Header.Set("Accept", "application/json")
	configRec := httptest.NewRecorder()
	router.ServeHTTP(configRec, configReq)
	if configRec.Code != http.StatusUnauthorized {
		t.Fatalf("config status = %d, want %d", configRec.Code, http.StatusUnauthorized)
	}

	headReq := httptest.NewRequest(http.MethodHead, RoutePrefix+"/cookies", nil)
	headReq.Header.Set("Accept", "application/json")
	headRec := httptest.NewRecorder()
	router.ServeHTTP(headRec, headReq)
	if headRec.Code != http.StatusUnauthorized {
		t.Fatalf("config HEAD status = %d, want %d", headRec.Code, http.StatusUnauthorized)
	}
}

func TestLocalDownloadAuthEnvGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	_ = core.CloseConfigDB()
	t.Cleanup(func() {
		_ = core.CloseConfigDB()
		localDownloadAuthBypass.Store(false)
	})
	localDownloadAuthBypass.Store(false)

	authSettings := core.WebAuthSettings{
		Username:      "admin",
		PasswordHash:  "hash",
		SessionSecret: "test-session-secret-for-local-dl",
	}
	if err := core.SaveWebAuthSettings(authSettings); err != nil {
		t.Fatalf("SaveWebAuthSettings: %v", err)
	}
	sessionValue, err := createSessionValue(authSettings, time.Now())
	if err != nil {
		t.Fatalf("createSessionValue: %v", err)
	}

	newSaveLocalCtx := func(withCookie bool) (*gin.Context, *httptest.ResponseRecorder) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		req := httptest.NewRequest(http.MethodPost, "http://example.test"+RoutePrefix+"/download?save_local=1", nil)
		req.Header.Set("Origin", "http://example.test")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Accept", "application/json")
		if withCookie {
			req.AddCookie(&http.Cookie{Name: authCookieName, Value: sessionValue})
		}
		c.Request = req
		return c, rec
	}

	// 1. Without env var: local download allowed without login.
	t.Setenv(localDownloadAuthEnvKey, "")
	c, _ := newSaveLocalCtx(false)
	if !allowSaveLocalRequest(c) {
		t.Fatal("expected allowSaveLocalRequest = true when env var is unset")
	}

	// 2. With env var = 1: unauthenticated local download rejected with 401.
	t.Setenv(localDownloadAuthEnvKey, "1")
	c, rec := newSaveLocalCtx(false)
	if allowSaveLocalRequest(c) {
		t.Fatal("expected allowSaveLocalRequest = false when env var = 1 and unauthenticated")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated save_local status = %d, want 401", rec.Code)
	}

	// 3. With env var = 1 and valid session cookie: allowed.
	c, _ = newSaveLocalCtx(true)
	if !allowSaveLocalRequest(c) {
		t.Fatal("expected allowSaveLocalRequest = true when authenticated")
	}

	// 4. With env var = 1: download queue endpoints require login, while browser GET /download is unrestricted.
	queue, err := core.OpenDownloadQueue()
	if err != nil {
		t.Fatalf("OpenDownloadQueue: %v", err)
	}
	router := gin.New()
	api := router.Group(RoutePrefix)
	RegisterDownloadQueueRoutes(api, queue)
	api.GET("/download", func(c *gin.Context) {
		if wantsSaveLocal(c) && !allowSaveLocalRequest(c) {
			return
		}
		c.String(http.StatusOK, "browser-download-ok")
	})

	browserReq := httptest.NewRequest(http.MethodGet, "http://example.test"+RoutePrefix+"/download?id=1&source=netease", nil)
	browserRec := httptest.NewRecorder()
	router.ServeHTTP(browserRec, browserReq)
	if browserRec.Code != http.StatusOK {
		t.Fatalf("browser GET /download status = %d, want 200 (must stay unrestricted)", browserRec.Code)
	}

	queueBody := `{"request_id":"req-1","songs":[{"id":"1","source":"netease","name":"Song","artist":"Artist"}]}`
	unauthQueueReq := httptest.NewRequest(http.MethodPost, "http://example.test"+RoutePrefix+"/api/downloads/queue", strings.NewReader(queueBody))
	unauthQueueReq.Header.Set("Content-Type", "application/json")
	unauthQueueReq.Header.Set("Origin", "http://example.test")
	unauthQueueReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	unauthQueueRec := httptest.NewRecorder()
	router.ServeHTTP(unauthQueueRec, unauthQueueReq)
	if unauthQueueRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated POST /api/downloads/queue status = %d, want 401", unauthQueueRec.Code)
	}

	authQueueReq := httptest.NewRequest(http.MethodPost, "http://example.test"+RoutePrefix+"/api/downloads/queue", strings.NewReader(queueBody))
	authQueueReq.Header.Set("Content-Type", "application/json")
	authQueueReq.Header.Set("Origin", "http://example.test")
	authQueueReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	authQueueReq.AddCookie(&http.Cookie{Name: authCookieName, Value: sessionValue})
	authQueueRec := httptest.NewRecorder()
	router.ServeHTTP(authQueueRec, authQueueReq)
	if authQueueRec.Code != http.StatusAccepted {
		t.Fatalf("authenticated POST /api/downloads/queue status = %d, want 202 (body=%s)", authQueueRec.Code, authQueueRec.Body.String())
	}

	unauthContainerReq := httptest.NewRequest(http.MethodPost, "http://example.test"+RoutePrefix+"/api/downloads/queue/container", strings.NewReader(`{"request_id":"req-2","kind":"collection","id":"1"}`))
	unauthContainerReq.Header.Set("Content-Type", "application/json")
	unauthContainerReq.Header.Set("Origin", "http://example.test")
	unauthContainerReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	unauthContainerRec := httptest.NewRecorder()
	router.ServeHTTP(unauthContainerRec, unauthContainerReq)
	if unauthContainerRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated POST /api/downloads/queue/container status = %d, want 401", unauthContainerRec.Code)
	}
}

func TestDockerEntrypointInjectsLocalDownloadAuthEnv(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docker-entrypoint.sh"))
	if err != nil {
		t.Fatalf("read docker-entrypoint.sh: %v", err)
	}
	if bytes.Contains(raw, []byte("\r\n")) {
		t.Fatal("docker-entrypoint.sh must use LF line endings for Linux containers")
	}
	if !strings.Contains(string(raw), localDownloadAuthEnvKey) {
		t.Fatalf("docker-entrypoint.sh does not inject %s", localDownloadAuthEnvKey)
	}
}
