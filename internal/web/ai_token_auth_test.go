package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/guohuiyuan/go-music-dl/core"
	"gorm.io/gorm"
)

// newAITokenRouter builds a router with aiTokenRequired (and optionally
// siteAccessRequired) plus representative AI and non-AI routes, mirroring the
// middleware chain in server.go.
func newAITokenRouter(withSiteAccess bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	api := router.Group(RoutePrefix)
	api.Use(aiTokenRequired())
	if withSiteAccess {
		api.Use(siteAccessRequired())
	}
	api.GET("/api/ai/index", func(c *gin.Context) { c.String(http.StatusOK, "ai-index") })
	api.GET("/llms.txt", func(c *gin.Context) { c.String(http.StatusOK, "llms") })
	api.GET("/search", func(c *gin.Context) { c.String(http.StatusOK, "search") })
	return router
}

func aiTokenRequest(router http.Handler, path, authHeader, apiKey, cookie string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "http://example.test"+RoutePrefix+path, nil)
	req.Header.Set("Accept", "application/json")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: authCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func bearerHeader(tok string) string { return fmt.Sprintf("Bearer %s", tok) }

// setupAIToken seeds an admin account with a known AI token and returns the
// token plaintext plus a valid session cookie value.
func setupAIToken(t *testing.T) (string, core.WebAuthSettings, string) {
	t.Helper()
	authSettings := core.WebAuthSettings{
		Username:      "owner",
		PasswordHash:  "hash",
		SessionSecret: "ai-token-test-secret-owner",
	}
	tok, err := core.GenerateAIToken()
	if err != nil {
		t.Fatalf("GenerateAIToken: %v", err)
	}
	enc, err := core.EncryptAIToken(authSettings.SessionSecret, tok)
	if err != nil {
		t.Fatalf("EncryptAIToken: %v", err)
	}
	authSettings.AITokenEncrypted = enc
	if err := core.SaveWebAuthSettings(authSettings); err != nil {
		t.Fatalf("SaveWebAuthSettings: %v", err)
	}
	session, err := createSessionValue(authSettings, time.Now())
	if err != nil {
		t.Fatalf("createSessionValue: %v", err)
	}
	return tok, authSettings, session
}

func saveAITokenRequired(t *testing.T, enabled bool) {
	t.Helper()
	settings := core.GetWebSettings()
	settings.AITokenRequired = enabled
	if err := core.SaveWebSettings(settings); err != nil {
		t.Fatalf("SaveWebSettings(aiTokenRequired=%v): %v", enabled, err)
	}
}

func resetAITokenDB(t *testing.T) {
	t.Helper()
	_ = core.CloseConfigDB()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	t.Cleanup(func() { _ = core.CloseConfigDB() })
}

func TestAITokenRequiredDisabledByDefault(t *testing.T) {
	resetAITokenDB(t)
	// Empty DB: AITokenRequired must be false (zero value), middleware no-op.
	router := newAITokenRouter(false)
	for _, path := range []string{"/api/ai/index", "/llms.txt"} {
		rec := aiTokenRequest(router, path, "", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("default off: GET %s = %d, want 200", path, rec.Code)
		}
	}
}

func TestAITokenRequiredChecksAndSchemes(t *testing.T) {
	resetAITokenDB(t)
	saveAITokenRequired(t, true)
	tok, _, session := setupAIToken(t)
	router := newAITokenRouter(false)

	// No token -> 401.
	rec := aiTokenRequest(router, "/api/ai/index", "", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: GET /api/ai/index = %d, want 401 (body=%s)", rec.Code, rec.Body.String())
	}

	// Bearer scheme (case-insensitive) -> 200.
	for _, h := range []string{bearerHeader(tok), "bearer " + tok, "BEARER " + tok} {
		rec = aiTokenRequest(router, "/api/ai/index", h, "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("Bearer %q: GET /api/ai/index = %d, want 200", h[:7], rec.Code)
		}
	}

	// X-API-Key -> 200.
	rec = aiTokenRequest(router, "/api/ai/index", "", tok, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("X-API-Key: GET /api/ai/index = %d, want 200", rec.Code)
	}

	// Wrong token -> 401.
	rec = aiTokenRequest(router, "/api/ai/index", bearerHeader(tok+"x"), "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad token: GET /api/ai/index = %d, want 401", rec.Code)
	}

	// Logged-in session passes without a token.
	rec = aiTokenRequest(router, "/api/ai/index", "", "", session)
	if rec.Code != http.StatusOK {
		t.Fatalf("session: GET /api/ai/index = %d, want 200", rec.Code)
	}

	// Non-AI route is unaffected by the AI switch.
	rec = aiTokenRequest(router, "/search", "", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("non-AI route: GET /search = %d, want 200", rec.Code)
	}
}

func TestAITokenRefreshInvalidatesOld(t *testing.T) {
	resetAITokenDB(t)
	saveAITokenRequired(t, true)
	oldToken, authSettings, _ := setupAIToken(t)
	router := newAITokenRouter(false)

	rec := aiTokenRequest(router, "/api/ai/index", bearerHeader(oldToken), "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("old token before refresh = %d, want 200", rec.Code)
	}

	// Simulate refresh: generate + store a new token over the old one.
	newToken, err := core.GenerateAIToken()
	if err != nil {
		t.Fatalf("GenerateAIToken: %v", err)
	}
	enc, err := core.EncryptAIToken(authSettings.SessionSecret, newToken)
	if err != nil {
		t.Fatalf("EncryptAIToken: %v", err)
	}
	authSettings.AITokenEncrypted = enc
	if err := core.SaveWebAuthSettings(authSettings); err != nil {
		t.Fatalf("SaveWebAuthSettings after refresh: %v", err)
	}

	rec = aiTokenRequest(router, "/api/ai/index", bearerHeader(oldToken), "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("old token after refresh = %d, want 401", rec.Code)
	}
	rec = aiTokenRequest(router, "/api/ai/index", bearerHeader(newToken), "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("new token after refresh = %d, want 200", rec.Code)
	}
}

func TestAITokenFailsClosedOnBrokenConfig(t *testing.T) {
	resetAITokenDB(t)
	// Seed a valid DB so config_kvs exists, then corrupt the stored JSON.
	// Using corrupt JSON (rather than a bad DB path) keeps configDB healthy so
	// CloseConfigDB in cleanup can reset it for subsequent tests.
	saveAITokenRequired(t, true)
	dbPath := core.ConfigDBPath()
	if err := core.CloseConfigDB(); err != nil {
		t.Fatalf("CloseConfigDB: %v", err)
	}
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Exec("UPDATE config_kvs SET value = ? WHERE key = ?", "{not valid json", "web_settings").Error; err != nil {
		t.Fatalf("corrupt web_settings: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}

	router := newAITokenRouter(false)
	// AI path must fail closed with 503 even with a token header.
	rec := aiTokenRequest(router, "/api/ai/index", bearerHeader("mdl_anything"), "", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("broken config: GET /api/ai/index = %d, want 503 (body=%s)", rec.Code, rec.Body.String())
	}
	// Non-AI path: aiTokenRequired does not介入, stays 200.
	rec = aiTokenRequest(router, "/search", "", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("broken config: GET /search = %d, want 200", rec.Code)
	}
}

func TestAITokenBypassesSiteAccessWhenBothEnabled(t *testing.T) {
	resetAITokenDB(t)
	saveAITokenRequired(t, true)
	// Also enable the global password switch.
	webSettings := core.GetWebSettings()
	webSettings.RequireAuth = true
	if err := core.SaveWebSettings(webSettings); err != nil {
		t.Fatalf("SaveWebSettings(requireAuth): %v", err)
	}
	tok, _, _ := setupAIToken(t)
	router := newAITokenRouter(true)

	// Both switches on: a valid token reaches AI path (bypasses site access).
	rec := aiTokenRequest(router, "/api/ai/index", bearerHeader(tok), "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("token with both switches on: GET /api/ai/index = %d, want 200", rec.Code)
	}
	// Non-AI path still requires global password (token does not bypass it).
	rec = aiTokenRequest(router, "/search", bearerHeader(tok), "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token on non-AI path: GET /search = %d, want 401", rec.Code)
	}
}
