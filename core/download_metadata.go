package core

import (
	"bytes"
	"image/jpeg"
	"maps"
	"regexp"
	"strings"
	"time"

	"github.com/guohuiyuan/go-music-dl/internal/safefetch"
	"github.com/guohuiyuan/music-lib/model"
	"github.com/guohuiyuan/music-lib/qq"
)

func metadataYear(song *model.Song) string {
	if song == nil {
		return ""
	}
	for _, key := range []string{"year", "publish_time", "release_date", "publish_date", "time_public"} {
		raw := strings.TrimSpace(song.Extra[key])
		if raw == "" {
			continue
		}
		for _, layout := range []string{"2006", time.DateOnly, "2006-01", time.RFC3339} {
			if d, err := time.Parse(layout, raw); err == nil && d.Year() >= 1000 {
				return d.Format("2006")
			}
		}
	}
	return ""
}

// Older saved playlists may contain only the QQ song ID. Keep the lookup
// best-effort and avoid mutating the caller's shared Extra map.
func fillQQReleaseDate(song *model.Song) {
	id := song.Extra["songmid"]
	if id == "" {
		id = song.ID
	}
	detail, err := qq.New(CM.Get("qq")).GetSongMetadata(id)
	if err != nil || detail == nil {
		return
	}
	extra := make(map[string]string, len(song.Extra)+2)
	maps.Copy(extra, song.Extra)
	for _, key := range []string{"publish_time", "song_id"} {
		if value := detail.Extra[key]; value != "" {
			extra[key] = value
		}
	}
	song.Extra = extra
	if song.Cover == "" {
		song.Cover = detail.Cover
	}
}

var qqAlbumThumbnail = regexp.MustCompile(`^https?://y\.gtimg\.cn/music/photo_new/T002R300x300M000([a-zA-Z0-9]+)\.jpg(?:\?.*)?$`)

func downloadCover(song *model.Song, fetch func(string, string, string, int64) ([]byte, string, error)) ([]byte, string) {
	ua, ref := playbackUserAgent(song.Source), playbackReferer(song.Source)
	if song.Source == "qq" {
		if match := qqAlbumThumbnail.FindStringSubmatch(strings.TrimSpace(song.Cover)); match != nil {
			url := "https://y.gtimg.cn/music/photo_new/T002R800x800M000" + match[1] + ".jpg"
			if data, mime, err := fetch(url, ua, ref, safefetch.DefaultMaxImageBytes); err == nil {
				if cfg, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width == 800 && cfg.Height == 800 {
					return data, mime
				}
			}
		}
	}
	data, mime, _ := fetch(song.Cover, ua, ref, safefetch.DefaultMaxImageBytes)
	return data, mime
}
