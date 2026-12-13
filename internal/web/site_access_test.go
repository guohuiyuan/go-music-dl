package web

import (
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

// newSiteAccessRouter builds a minimal gin router with the same middleware
// chain siteAccessRequired is registered with in server.go.
func newSiteAccessRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	api := router.Group(RoutePrefix)
	api.Use(siteAccessRequired())
	api.GET("/healthz", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	api.GET("/search", func(c *gin.Context) { c.String(http.StatusOK, "search") })
	api.GET("/settings", func(c *gin.Context) { c.String(http.StatusOK, "settings") })
	api.GET("/app.js", func(c *gin.Context) { c.String(http.StatusOK, "js") })
	return router
}

func siteAccessRequest(router http.Handler, method, path string, withCookie string, acceptHTML bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://example.test"+RoutePrefix+path, nil)
	if acceptHTML {
		req.Header.Set("Accept", "text/html")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	if withCookie != "" {
		req.AddCookie(&http.Cookie{Name: authCookieName, Value: withCookie})
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func setupSiteAccessAuth(t *testing.T, username string) core.WebAuthSettings {
	t.Helper()
	settings := core.WebAuthSettings{
		Username:      username,
		PasswordHash:  "hash",
		SessionSecret: "site-access-test-secret-" + username,
	}
	if err := core.SaveWebAuthSettings(settings); err != nil {
		t.Fatalf("SaveWebAuthSettings: %v", err)
	}
	return settings
}

func saveRequireAuth(t *testing.T, enabled bool) {
	t.Helper()
	settings := core.GetWebSettings()
	settings.RequireAuth = enabled
	if err := core.SaveWebSettings(settings); err != nil {
		t.Fatalf("SaveWebSettings(requireAuth=%v): %v", enabled, err)
	}
}

func TestSiteAccessRequiredDisabled(t *testing.T) {
	_ = core.CloseConfigDB()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	t.Cleanup(func() { _ = core.CloseConfigDB() })
	saveRequireAuth(t, false)

	router := newSiteAccessRouter()
	for _, path := range []string{"/search", "/settings"} {
		rec := siteAccessRequest(router, http.MethodGet, path, "", false)
		if rec.Code != http.StatusOK {
			t.Fatalf("requireAuth off: GET %s = %d, want 200", path, rec.Code)
		}
	}
}

func TestSiteAccessRequiredEnabled(t *testing.T) {
	_ = core.CloseConfigDB()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	t.Cleanup(func() { _ = core.CloseConfigDB() })
	saveRequireAuth(t, true)
	authSettings := setupSiteAccessAuth(t, "owner")

	router := newSiteAccessRouter()

	// Anonymous HTML request redirects to login.
	htmlRec := siteAccessRequest(router, http.MethodGet, "/search", "", true)
	if htmlRec.Code != http.StatusFound {
		t.Fatalf("anon HTML GET /search = %d, want 302", htmlRec.Code)
	}
	if loc := htmlRec.Header().Get("Location"); !strings.Contains(loc, RoutePrefix+"/login") {
		t.Fatalf("redirect Location = %q, want login page", loc)
	}

	// Anonymous API request returns 401.
	apiRec := siteAccessRequest(router, http.MethodGet, "/search", "", false)
	if apiRec.Code != http.StatusUnauthorized {
		t.Fatalf("anon API GET /search = %d, want 401", apiRec.Code)
	}

	// Public paths remain reachable.
	for _, path := range []string{"/healthz", "/app.js"} {
		rec := siteAccessRequest(router, http.MethodGet, path, "", false)
		if rec.Code != http.StatusOK {
			t.Fatalf("public GET %s = %d, want 200", path, rec.Code)
		}
	}

	// Valid session passes.
	session, err := createSessionValue(authSettings, time.Now())
	if err != nil {
		t.Fatalf("createSessionValue: %v", err)
	}
	authRec := siteAccessRequest(router, http.MethodGet, "/search", session, false)
	if authRec.Code != http.StatusOK {
		t.Fatalf("authenticated GET /search = %d, want 200", authRec.Code)
	}

	// Invalid session is rejected.
	badRec := siteAccessRequest(router, http.MethodGet, "/search", session+"x", false)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("bad session GET /search = %d, want 401", badRec.Code)
	}
}

func TestSiteAccessRequiredFailsClosedOnBrokenConfig(t *testing.T) {
	_ = core.CloseConfigDB()
	dir := t.TempDir()
	// Point the config DB *inside* a regular file: ensureConfigDB's MkdirAll
	// fails, so GetWebSettingsStrict returns an error. GetWebSettings() would
	// silently return RequireAuth=false here (the fail-open this fixes).
	blocker := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(blocker, "settings.db"))
	t.Cleanup(func() { _ = core.CloseConfigDB() })

	router := newSiteAccessRouter()

	// Non-public path must fail closed with 503, even for HTML clients.
	for _, acceptHTML := range []bool{false, true} {
		rec := siteAccessRequest(router, http.MethodGet, "/search", "", acceptHTML)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("corrupt settings: GET /search (html=%v) = %d, want 503", acceptHTML, rec.Code)
		}
	}

	// Public paths stay reachable so the operator can recover.
	for _, path := range []string{"/healthz", "/app.js"} {
		rec := siteAccessRequest(router, http.MethodGet, path, "", false)
		if rec.Code != http.StatusOK {
			t.Fatalf("corrupt settings: public GET %s = %d, want 200", path, rec.Code)
		}
	}
}
