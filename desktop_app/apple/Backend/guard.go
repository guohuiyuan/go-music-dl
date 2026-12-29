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
	s.EmbedDownload = false
	s.VgExportVideo = false
	s.NormalizePlaybackVolume = false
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
			if strings.HasPrefix(path, "/videogen/") || path == "/render" || (path == "/download" && r.URL.Query().Get("embed") == "1") {
				unsupported(w)
				return
			}
			if r.Method == http.MethodPost {
				switch path {
				case "/settings":
					var settings core.WebSettings
					if !readBody(w, r, &settings) {
						return
					}
					restrictSettings(&settings, downloads)
					data, _ := json.Marshal(settings)
					replaceBody(r, data)
				case "/api/downloads/queue", "/api/downloads/queue/container":
					var batch struct {
						Embed bool `json:"embed"`
						Songs []struct {
							Embed bool `json:"embed"`
						} `json:"songs"`
					}
					if !readBody(w, r, &batch) {
						return
					}
					for _, song := range batch.Songs {
						if song.Embed {
							unsupported(w)
							return
						}
					}
					if batch.Embed {
						unsupported(w)
						return
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func unsupported(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusNotImplemented)
	_, _ = io.WriteString(w, `{"error":"iOS 不支持外部工具，请使用原始音频和「文件」App。"}`)
}

func readBody(w http.ResponseWriter, r *http.Request, value any) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	_ = r.Body.Close()
	if err != nil || json.Unmarshal(data, value) != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return false
	}
	replaceBody(r, data)
	return true
}

func replaceBody(r *http.Request, data []byte) {
	r.Body = io.NopCloser(bytes.NewReader(data))
	r.ContentLength = int64(len(data))
}
