package core

import (
	"bytes"
	"image/jpeg"
	"maps"
	"regexp"
	"strconv"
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
	for _, key := range []string{"year", "publish_time", "release_date", "publish_date", "time_public", "pubtime"} {
		raw := strings.TrimSpace(song.Extra[key])
		if raw == "" {
			continue
		}
		for _, layout := range []string{"2006", time.DateOnly, "2006-01", time.RFC3339, time.DateTime} {
			if d, err := time.Parse(layout, raw); err == nil && d.Year() >= 1000 {
				return d.Format("2006")
			}
		}
		// Legacy QQ playlists use Unix seconds or milliseconds in China time.
		if song.Source != "qq" || (key != "pubtime" && key != "publish_time") {
			continue
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			continue
		}
		switch len(raw) {
		case 9, 10:
		case 12, 13:
			n /= 1000
		default:
			continue
		}
		return time.Unix(n, 0).In(time.FixedZone("CST", 8*3600)).Format("2006")
	}
	return ""
}

// Older saved playlists may contain only the QQ song ID.
func fillQQMetadata(song *model.Song, withCover bool) {
	needYear := metadataYear(song) == ""
	needCover := withCover && strings.TrimSpace(song.Cover) == "" && qqAlbumMID(song) == ""
	if !needYear && !needCover {
		return
	}
	id := strings.TrimSpace(song.Extra["songmid"])
	if id == "" {
		id = song.ID
	}
	detail, err := qq.New(CM.Get("qq")).GetSongMetadata(id)
	if err != nil || detail == nil {
		return
	}
	extra := make(map[string]string, len(song.Extra)+3)
	maps.Copy(extra, song.Extra)
	if needYear && detail.Extra["publish_time"] != "" {
		extra["publish_time"] = detail.Extra["publish_time"]
	}
	for _, key := range []string{"song_id", "album_mid"} {
		if value := detail.Extra[key]; value != "" && extra[key] == "" {
			extra[key] = value
		}
	}
	song.Extra = extra
	if needCover {
		song.Cover = detail.Cover
	}
}

var qqAlbumThumbnail = regexp.MustCompile(`^https?://y\.gtimg\.cn/music/photo_new/T002R[0-9]+x[0-9]+M000([a-zA-Z0-9]+)\.jpg(?:\?.*)?$`)
var qqAlbumID = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

func qqAlbumMID(song *model.Song) string {
	if cover := strings.TrimSpace(song.Cover); cover != "" {
		if match := qqAlbumThumbnail.FindStringSubmatch(cover); match != nil {
			return match[1]
		}
		return ""
	}
	for _, key := range []string{"album_mid", "albummid"} {
		if mid := strings.TrimSpace(song.Extra[key]); qqAlbumID.MatchString(mid) {
			return mid
		}
	}
	return ""
}

func downloadCover(song *model.Song, fetch func(string, string, string, int64) ([]byte, string, error)) ([]byte, string) {
	ua, ref := playbackUserAgent(song.Source), playbackReferer(song.Source)
	cover := strings.TrimSpace(song.Cover)
	if song.Source == "qq" {
		if mid := qqAlbumMID(song); mid != "" {
			url := "https://y.gtimg.cn/music/photo_new/T002R800x800M000" + mid + ".jpg"
			if cover == "" || cover == url {
				cover = "https://y.gtimg.cn/music/photo_new/T002R300x300M000" + mid + ".jpg"
			}
			if data, mime, err := fetch(url, ua, ref, safefetch.DefaultMaxImageBytes); err == nil {
				if cfg, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width == 800 && cfg.Height == 800 {
					return data, mime
				}
			}
		}
	}
	if cover == "" {
		return nil, ""
	}
	data, mime, _ := fetch(cover, ua, ref, safefetch.DefaultMaxImageBytes)
	return data, mime
}
