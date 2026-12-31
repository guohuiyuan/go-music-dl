package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/go-music-dl/internal/web"
)

const sessionCookie = "MusicDLSession"

func restrictSettings(s *core.WebSettings, downloads string) {
	// The core validates custom iOS paths relative to Documents on save.
	if !filepath.IsLocal(s.DownloadDir) {
		s.DownloadDir = downloads
	}
	s.LanControlEnabled = false
	s.AutoCheckUpdate = false
}

func guard(host, token, downloads string) func(http.Handler) http.Handler {
	fingerprint := sha256.Sum256([]byte(token))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if r.Host != host || (origin != "" && origin != "http://"+host) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			path := strings.TrimPrefix(r.URL.Path, web.DefaultRoutePrefix)
			if path == "/healthz" {
				w.Header().Set("X-MusicDL-Instance", hex.EncodeToString(fingerprint[:]))
				w.Header().Set("Cache-Control", "no-store")
			} else {
				cookie, err := r.Cookie(sessionCookie)
				if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(token)) != 1 {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				// This credential has no purpose in Gin or in upstream requests.
				r.Header.Del("Cookie")
			}
			w.Header().Set("Content-Security-Policy", "script-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'self'; base-uri 'self'")
			if r.Method == http.MethodPost && path == "/settings" {
				var settings core.WebSettings
				defer r.Body.Close()
				data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
				if err != nil || json.Unmarshal(data, &settings) != nil {
					http.Error(w, "Invalid request", http.StatusBadRequest)
					return
				}
				restrictSettings(&settings, downloads)
				data, err = json.Marshal(settings)
				if err != nil {
					http.Error(w, "Invalid settings", http.StatusBadRequest)
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(data))
				r.ContentLength = int64(len(data))
			}
			next.ServeHTTP(w, r)
		})
	}
}
