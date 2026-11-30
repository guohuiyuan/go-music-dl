package web

import (
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
)

const localDownloadAuthEnvKey = "MUSIC_DL_REQUIRE_AUTH_FOR_LOCAL_DOWNLOAD"

var localDownloadAuthBypass atomic.Bool

func wantsSaveLocal(c *gin.Context) bool {
	return c != nil && strings.TrimSpace(c.Query("save_local")) == "1"
}

func localDownloadRequiresAuth() bool {
	if localDownloadAuthBypass.Load() {
		return false
	}
	return isTruthyEnvValue(os.Getenv(localDownloadAuthEnvKey))
}

func isTruthyEnvValue(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func requireLocalDownloadAuth(c *gin.Context) bool {
	if !localDownloadRequiresAuth() {
		return true
	}
	return verifyRequestAuth(c, core.GetWebAuthSettings)
}

func verifyRequestAuth(c *gin.Context, provider authSettingsProvider) bool {
	if c == nil {
		return false
	}
	settings, err := provider()
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "读取登录配置失败"})
		return false
	}
	if !authConfigured(settings) {
		if wantsHTML(c) {
			c.Redirect(http.StatusFound, RoutePrefix+"/setup")
		} else {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "请先初始化管理员账号", "setupRequired": true})
		}
		c.Abort()
		return false
	}

	value, err := c.Cookie(authCookieName)
	if err == nil && validateSessionValue(settings, value, time.Now()) {
		c.Set("AuthUsername", settings.Username)
		return true
	}

	clearAuthCookie(c)
	if wantsHTML(c) {
		c.Redirect(http.StatusFound, loginRedirectTarget(c))
	} else {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
	}
	c.Abort()
	return false
}

func allowSameOriginWrite(c *gin.Context) bool {
	if c == nil {
		return false
	}
	if c.GetHeader("X-Requested-With") != "XMLHttpRequest" {
		return false
	}

	origin := strings.TrimSpace(c.GetHeader("Origin"))
	if origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil {
			return false
		}
		return strings.EqualFold(parsed.Host, c.Request.Host)
	}

	secFetchSite := strings.TrimSpace(strings.ToLower(c.GetHeader("Sec-Fetch-Site")))
	return secFetchSite == "" || secFetchSite == "same-origin" || secFetchSite == "same-site" || secFetchSite == "none"
}

func allowSaveLocalRequest(c *gin.Context) bool {
	if !wantsSaveLocal(c) {
		return false
	}
	if c.Request.Method != http.MethodPost {
		c.AbortWithStatusJSON(http.StatusMethodNotAllowed, gin.H{"error": "save_local requires POST"})
		return false
	}
	if !allowSameOriginWrite(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return false
	}
	return requireLocalDownloadAuth(c)
}
