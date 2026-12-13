package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/dhowden/tag"
	"github.com/guohuiyuan/music-lib/apple"
	"github.com/guohuiyuan/music-lib/bilibili"
	"github.com/guohuiyuan/music-lib/fivesing"
	"github.com/guohuiyuan/music-lib/jamendo"
	"github.com/guohuiyuan/music-lib/joox"
	"github.com/guohuiyuan/music-lib/kugou"
	"github.com/guohuiyuan/music-lib/kuwo"
	"github.com/guohuiyuan/music-lib/migu"
	"github.com/guohuiyuan/music-lib/model"
	"github.com/guohuiyuan/music-lib/netease"
	"github.com/guohuiyuan/music-lib/qianqian"
	"github.com/guohuiyuan/music-lib/qq"
	"github.com/guohuiyuan/music-lib/soda"
	"github.com/guohuiyuan/music-lib/spotify"
	"gorm.io/gorm"
)

var ErrFFmpegNotFound = errors.New("ffmpeg not found")

const (
	UA_Common    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	UA_Mobile    = "Mozilla/5.0 (iPhone; CPU iPhone OS 9_1 like Mac OS X) AppleWebKit/601.1.46 (KHTML, like Gecko) Version/9.0 Mobile/13B143 Safari/601.1"
	Ref_Netease  = "http://music.163.com/"
	Ref_Bilibili = "https://www.bilibili.com/"
	Ref_Migu     = "http://music.migu.cn/"
	CookieFile   = "data/cookies.json"
)

// ==========================================
// Cookie 管理系统
// ==========================================

type CookieManager struct {
	mu      sync.RWMutex
	cookies map[string]string
}

var CM = &CookieManager{cookies: make(map[string]string)}

func (m *CookieManager) Load() {
	if err := ensureConfigDB(); err != nil {
		return
	}

	var rows []cookieEntry
	if err := configDB.Order("source ASC").Find(&rows).Error; err != nil {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.cookies = make(map[string]string, len(rows))
	for _, row := range rows {
		m.cookies[row.Source] = row.Value
	}
}

func (m *CookieManager) Save() {
	if err := ensureConfigDB(); err != nil {
		return
	}

	m.mu.RLock()
	rows := make([]cookieEntry, 0, len(m.cookies))
	for source, value := range m.cookies {
		source = strings.TrimSpace(source)
		value = strings.TrimSpace(value)
		if source == "" || value == "" {
			continue
		}
		rows = append(rows, cookieEntry{Source: source, Value: value})
	}
	m.mu.RUnlock()

	_ = configDB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("1 = 1").Delete(&cookieEntry{}).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
	// 🌟 确保写入前目录存在
	os.MkdirAll("data", 0755)
}

func (m *CookieManager) Get(source string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cookies[source]
}

func (m *CookieManager) SetAll(c map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, v := range c {
		if v == "" {
			delete(m.cookies, k)
		} else {
			m.cookies[k] = v
		}
	}
}

func (m *CookieManager) GetAll() map[string]string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	res := make(map[string]string)
	for k, v := range m.cookies {
		res[k] = v
	}
	return res
}

// ==========================================
// 工厂函数映射
// ==========================================

type SearchFunc func(keyword string) ([]model.Song, error)
type SearchPlaylistFunc func(keyword string) ([]model.Playlist, error)
type PlaylistCategoriesFunc func() ([]model.PlaylistCategory, error)
type CategoryPlaylistsFunc func(string, int, int) ([]model.Playlist, error)
type TopListsFunc func() ([]model.TopList, error)
type TopListSongsFunc func(topListID string) ([]model.Song, error)
type QRLoginCreateFunc func() (*model.QRLoginSession, error)
type QRLoginCheckFunc func(string) (*model.QRLoginResult, error)
type UserPlaylistsFunc func(page, limit int) ([]model.Playlist, error)

func GetSearchFunc(source string) SearchFunc {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).Search
	case "qq":
		return qq.New(c).Search
	case "kugou":
		return kugou.New(c).Search
	case "kuwo":
		return kuwo.New(c).Search
	case "migu":
		return migu.New(c).Search
	case "bilibili":
		return bilibili.New(c).Search
	case "fivesing":
		return fivesing.New(c).Search
	case "jamendo":
		return jamendo.New(c).Search
	case "joox":
		return joox.New(c).Search
	case "qianqian":
		return qianqian.New(c).Search
	case "soda":
		return NewSodaClient(c).Search
	case "apple":
		return apple.New(c).Search
	case "spotify":
		return spotify.New(c).Search
	default:
		return nil
	}
}

func GetAlbumSearchFunc(source string) SearchPlaylistFunc {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).SearchAlbum
	case "qq":
		return qq.New(c).SearchAlbum
	case "kugou":
		return kugou.New(c).SearchAlbum
	case "kuwo":
		return kuwo.New(c).SearchAlbum
	case "migu":
		return migu.New(c).SearchAlbum
	case "jamendo":
		return jamendo.New(c).SearchAlbum
	case "joox":
		return joox.New(c).SearchAlbum
	case "qianqian":
		return qianqian.New(c).SearchAlbum
	case "soda":
		return NewSodaClient(c).SearchAlbum
	case "apple":
		return apple.New(c).SearchAlbum
	case "spotify":
		return spotify.New(c).SearchAlbum
	default:
		return nil
	}
}

func GetPlaylistSearchFunc(source string) SearchPlaylistFunc {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).SearchPlaylist
	case "qq":
		return qq.New(c).SearchPlaylist
	case "kugou":
		return kugou.New(c).SearchPlaylist
	case "kuwo":
		return kuwo.New(c).SearchPlaylist
	case "migu":
		return migu.New(c).SearchPlaylist
	case "jamendo":
		return jamendo.New(c).SearchPlaylist
	case "joox":
		return joox.New(c).SearchPlaylist
	case "qianqian":
		return qianqian.New(c).SearchPlaylist
	case "bilibili":
		return bilibili.New(c).SearchPlaylist
	case "soda":
		return NewSodaClient(c).SearchPlaylist
	case "fivesing":
		return fivesing.New(c).SearchPlaylist
	case "apple":
		return apple.New(c).SearchPlaylist
	case "spotify":
		return spotify.New(c).SearchPlaylist
	default:
		return nil
	}
}

func GetAlbumDetailFunc(source string) func(string) ([]model.Song, error) {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).GetAlbumSongs
	case "qq":
		return qq.New(c).GetAlbumSongs
	case "kugou":
		return kugou.New(c).GetAlbumSongs
	case "kuwo":
		return kuwo.New(c).GetAlbumSongs
	case "migu":
		return migu.New(c).GetAlbumSongs
	case "jamendo":
		return jamendo.New(c).GetAlbumSongs
	case "joox":
		return joox.New(c).GetAlbumSongs
	case "qianqian":
		return qianqian.New(c).GetAlbumSongs
	case "soda":
		return NewSodaClient(c).GetAlbumSongs
	case "apple":
		return apple.New(c).GetAlbumSongs
	case "spotify":
		return spotify.New(c).GetAlbumSongs
	default:
		return nil
	}
}

func GetPlaylistDetailFunc(source string) func(string) ([]model.Song, error) {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).GetPlaylistSongs
	case "qq":
		return qq.New(c).GetPlaylistSongs
	case "kugou":
		return kugou.New(c).GetPlaylistSongs
	case "kuwo":
		return kuwo.New(c).GetPlaylistSongs
	case "migu":
		return migu.New(c).GetPlaylistSongs
	case "jamendo":
		return jamendo.New(c).GetPlaylistSongs
	case "joox":
		return joox.New(c).GetPlaylistSongs
	case "qianqian":
		return qianqian.New(c).GetPlaylistSongs
	case "bilibili":
		return bilibili.New(c).GetPlaylistSongs
	case "soda":
		return NewSodaClient(c).GetPlaylistSongs
	case "fivesing":
		return fivesing.New(c).GetPlaylistSongs
	case "apple":
		return apple.New(c).GetPlaylistSongs
	case "spotify":
		return spotify.New(c).GetPlaylistSongs
	default:
		return nil
	}
}

func GetRecommendFunc(source string) func() ([]model.Playlist, error) {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).GetRecommendedPlaylists
	case "qq":
		return qq.New(c).GetRecommendedPlaylists
	case "kugou":
		return kugou.New(c).GetRecommendedPlaylists
	case "kuwo":
		return kuwo.New(c).GetRecommendedPlaylists
	case "spotify":
		return spotify.New(c).GetRecommendedPlaylists
	default:
		return nil
	}
}

func GetPlaylistCategoriesFunc(source string) PlaylistCategoriesFunc {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).GetPlaylistCategories
	case "qq":
		return qq.New(c).GetPlaylistCategories
	case "kugou":
		return kugou.New(c).GetPlaylistCategories
	case "kuwo":
		return kuwo.New(c).GetPlaylistCategories
	case "migu":
		return migu.New(c).GetPlaylistCategories
	case "joox":
		return joox.New(c).GetPlaylistCategories
	case "qianqian":
		return qianqian.New(c).GetPlaylistCategories
	case "soda":
		return NewSodaClient(c).GetPlaylistCategories
	case "apple":
		return apple.New(c).GetPlaylistCategories
	case "spotify":
		return spotify.New(c).GetPlaylistCategories
	default:
		return nil
	}
}

func GetCategoryPlaylistsFunc(source string) CategoryPlaylistsFunc {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).GetCategoryPlaylists
	case "qq":
		return qq.New(c).GetCategoryPlaylists
	case "kugou":
		return kugou.New(c).GetCategoryPlaylists
	case "kuwo":
		return kuwo.New(c).GetCategoryPlaylists
	case "migu":
		return migu.New(c).GetCategoryPlaylists
	case "joox":
		return joox.New(c).GetCategoryPlaylists
	case "qianqian":
		return qianqian.New(c).GetCategoryPlaylists
	case "soda":
		return NewSodaClient(c).GetCategoryPlaylists
	case "apple":
		return apple.New(c).GetCategoryPlaylists
	case "spotify":
		return spotify.New(c).GetCategoryPlaylists
	default:
		return nil
	}
}

// GetTopListsFunc 返回指定平台的排行榜列表能力，不支持时返回 nil。
func GetTopListsFunc(source string) TopListsFunc {
	switch source {
	case "netease":
		return netease.New(CM.Get(source)).GetTopLists
	case "qq":
		return qq.New(CM.Get(source)).GetTopLists
	case "kugou":
		return kugou.New(CM.Get(source)).GetTopLists
	case "kuwo":
		return kuwo.New(CM.Get(source)).GetTopLists
	case "soda":
		return NewSodaClient(CM.Get(source)).GetTopLists
	case "migu":
		return migu.New(CM.Get(source)).GetTopLists
	case "apple":
		return apple.New(CM.Get(source)).GetTopLists
	case "spotify":
		return spotify.New(CM.Get(source)).GetTopLists
	default:
		return nil
	}
}

// GetTopListSongsFunc 返回指定平台的榜单歌曲能力，不支持时返回 nil。
func GetTopListSongsFunc(source string) TopListSongsFunc {
	switch source {
	case "netease":
		return netease.New(CM.Get(source)).GetTopListSongs
	case "qq":
		return qq.New(CM.Get(source)).GetTopListSongs
	case "kugou":
		return kugou.New(CM.Get(source)).GetTopListSongs
	case "kuwo":
		return kuwo.New(CM.Get(source)).GetTopListSongs
	case "soda":
		return NewSodaClient(CM.Get(source)).GetTopListSongs
	case "migu":
		return migu.New(CM.Get(source)).GetTopListSongs
	case "apple":
		return apple.New(CM.Get(source)).GetTopListSongs
	case "spotify":
		return spotify.New(CM.Get(source)).GetTopListSongs
	default:
		return nil
	}
}

func GetQRLoginCreateFunc(source string) QRLoginCreateFunc {
	switch source {
	case "netease":
		return netease.CreateQRLogin
	case "qq":
		return qq.CreateQRLogin
	case "qq_wx":
		return qq.CreateWXQRLogin
	case "kugou":
		return kugou.CreateQRLogin
	case "bilibili":
		return bilibili.CreateQRLogin
	case "soda":
		return soda.CreateQRLogin
	default:
		return nil
	}
}

func GetQRLoginCheckFunc(source string) QRLoginCheckFunc {
	switch source {
	case "netease":
		return netease.CheckQRLogin
	case "qq":
		return qq.CheckQRLogin
	case "qq_wx":
		return qq.CheckWXQRLogin
	case "kugou":
		return kugou.CheckQRLogin
	case "bilibili":
		return bilibili.CheckQRLogin
	case "soda":
		return soda.CheckQRLogin
	default:
		return nil
	}
}

func GetQRLoginSourceNames() []string {
	return []string{"netease", "qq", "qq_wx", "kugou", "bilibili"}
}

func GetUserPlaylistsFunc(source string) UserPlaylistsFunc {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).GetUserPlaylists
	case "qq":
		return qq.New(c).GetUserPlaylists
	case "kugou":
		return kugou.New(c).GetUserPlaylists
	case "soda":
		return NewSodaClient(c).GetUserPlaylists
	case "spotify":
		return spotify.New(c).GetUserPlaylists
	default:
		return nil
	}
}

func GetUserPlaylistSourceNames() []string {
	return []string{"netease", "qq", "kugou", "soda", "spotify"}
}

func GetRecommendSourceNames() []string {
	return []string{"netease", "qq", "kugou", "kuwo", "spotify"}
}

func GetDownloadFunc(source string) func(*model.Song) (string, error) {
	return GetDownloadFuncWithQuality(source, "")
}

// GetDownloadFuncWithQuality returns a download resolver that applies an
// explicit quality when provided, a per-song quality override when present, or
// the configured default quality. If that tier is unavailable for the song,
// playback falls back through lower tiers in the source's declared order.
func GetDownloadFuncWithQuality(source, requestedQuality string) func(*model.Song) (string, error) {
	c := CM.Get(source)
	if provider, ok := audioQualityProviderForSource(source, c); ok {
		return func(song *model.Song) (string, error) {
			return downloadURLWithQualityFallback(provider, song, requestedQuality)
		}
	}
	switch source {
	case "bilibili":
		return bilibili.New(c).GetDownloadURL
	case "fivesing":
		return fivesing.New(c).GetDownloadURL
	case "jamendo":
		return jamendo.New(c).GetDownloadURL
	case "joox":
		return joox.New(c).GetDownloadURL
	default:
		return nil
	}
}

func GetLyricFunc(source string) func(*model.Song) (string, error) {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).GetLyrics
	case "qq":
		return qq.New(c).GetLyrics
	case "kugou":
		return kugou.New(c).GetLyrics
	case "kuwo":
		return kuwo.New(c).GetLyrics
	case "migu":
		return migu.New(c).GetLyrics
	case "soda":
		return NewSodaClient(c).GetLyrics
	case "bilibili":
		return bilibili.New(c).GetLyrics
	case "fivesing":
		return fivesing.New(c).GetLyrics
	case "jamendo":
		return jamendo.New(c).GetLyrics
	case "joox":
		return joox.New(c).GetLyrics
	case "qianqian":
		return qianqian.New(c).GetLyrics
	case "apple":
		return apple.New(c).GetLyrics
	case "spotify":
		return spotify.New(c).GetLyrics
	default:
		return nil
	}
}

func GetParseFunc(source string) func(string) (*model.Song, error) {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).Parse
	case "qq":
		return qq.New(c).Parse
	case "kugou":
		return kugou.New(c).Parse
	case "kuwo":
		return kuwo.New(c).Parse
	case "migu":
		return migu.New(c).Parse
	case "soda":
		return NewSodaClient(c).Parse
	case "bilibili":
		return bilibili.New(c).Parse
	case "fivesing":
		return fivesing.New(c).Parse
	case "jamendo":
		return jamendo.New(c).Parse
	case "joox":
		return joox.New(c).Parse
	case "qianqian":
		return qianqian.New(c).Parse
	case "apple":
		return apple.New(c).Parse
	case "spotify":
		return spotify.New(c).Parse
	default:
		return nil
	}
}

func GetParsePlaylistFunc(source string) func(string) (*model.Playlist, []model.Song, error) {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).ParsePlaylist
	case "qq":
		return qq.New(c).ParsePlaylist
	case "kugou":
		return kugou.New(c).ParsePlaylist
	case "kuwo":
		return kuwo.New(c).ParsePlaylist
	case "migu":
		return migu.New(c).ParsePlaylist
	case "jamendo":
		return jamendo.New(c).ParsePlaylist
	case "joox":
		return joox.New(c).ParsePlaylist
	case "qianqian":
		return qianqian.New(c).ParsePlaylist
	case "bilibili":
		return bilibili.New(c).ParsePlaylist
	case "soda":
		return NewSodaClient(c).ParsePlaylist
	case "fivesing":
		return fivesing.New(c).ParsePlaylist
	case "apple":
		return apple.New(c).ParsePlaylist
	case "spotify":
		return spotify.New(c).ParsePlaylist
	default:
		return nil
	}
}

func GetParseAlbumFunc(source string) func(string) (*model.Playlist, []model.Song, error) {
	c := CM.Get(source)
	switch source {
	case "netease":
		return netease.New(c).ParseAlbum
	case "qq":
		return qq.New(c).ParseAlbum
	case "kugou":
		return kugou.New(c).ParseAlbum
	case "kuwo":
		return kuwo.New(c).ParseAlbum
	case "migu":
		return migu.New(c).ParseAlbum
	case "jamendo":
		return jamendo.New(c).ParseAlbum
	case "joox":
		return joox.New(c).ParseAlbum
	case "qianqian":
		return qianqian.New(c).ParseAlbum
	case "soda":
		return NewSodaClient(c).ParseAlbum
	case "apple":
		return apple.New(c).ParseAlbum
	case "spotify":
		return spotify.New(c).ParseAlbum
	default:
		return nil
	}
}

// ==========================================
// 辅助与解析方法
// ==========================================

func DetectSource(link string) string {
	if strings.Contains(link, "163.com") {
		return "netease"
	}
	if strings.Contains(link, "qq.com") {
		return "qq"
	}
	if strings.Contains(link, "5sing") {
		return "fivesing"
	}
	if strings.Contains(link, "kugou.com") {
		return "kugou"
	}
	if strings.Contains(link, "kuwo.cn") {
		return "kuwo"
	}
	if strings.Contains(link, "migu.cn") {
		return "migu"
	}
	if strings.Contains(link, "joox.com") {
		return "joox"
	}
	if strings.Contains(link, "bilibili.com") || strings.Contains(link, "b23.tv") {
		return "bilibili"
	}
	if strings.Contains(link, "douyin.com") || strings.Contains(link, "qishui") {
		return "soda"
	}
	if strings.Contains(link, "91q.com") {
		return "qianqian"
	}
	if strings.Contains(link, "jamendo.com") {
		return "jamendo"
	}
	if strings.Contains(link, "music.apple.com") || strings.Contains(link, "itunes.apple.com") {
		return "apple"
	}
	if strings.Contains(link, "open.spotify.com") || strings.HasPrefix(strings.TrimSpace(link), "spotify:") {
		return "spotify"
	}
	return ""
}

var spotifyTopListPlaylistIDs = map[string]string{
	"global-top-50": "37i9dQZEVXbMDoHDwVN2tF",
	"us-top-50":     "37i9dQZEVXbLRQDuF5jeBp",
	"uk-top-50":     "37i9dQZEVXbLnolsZ8PSNw",
	"jp-top-50":     "37i9dQZEVXbKXQ4mDTEBXq",
	"au-top-50":     "37i9dQZEVXbJPcfkRz0wJ0",
	"ca-top-50":     "37i9dQZEVXbKj23U1GF4IR",
}

func GetOriginalLink(source, id, typeStr string) string {
	switch source {
	case "netease":
		if typeStr == "album" {
			return "https://music.163.com/#/album?id=" + id
		}
		if typeStr == "playlist" {
			return "https://music.163.com/#/playlist?id=" + id
		}
		return "https://music.163.com/#/song?id=" + id
	case "qq":
		if typeStr == "album" {
			return "https://y.qq.com/n/ryqq/albumDetail/" + id
		}
		if strings.HasPrefix(id, "profile:") {
			return "https://y.qq.com/n/ryqq/profile"
		}
		if typeStr == "playlist" {
			return "https://y.qq.com/n/ryqq/playlist/" + id
		}
		return "https://y.qq.com/n/ryqq/songDetail/" + id
	case "kugou":
		if typeStr == "album" {
			return "https://www.kugou.com/album/" + id + ".html"
		}
		if typeStr == "playlist" {
			if strings.HasPrefix(id, "cloudlist:") {
				return ""
			}
			return "https://www.kugou.com/yy/special/single/" + id + ".html"
		}
		return "https://www.kugou.com/song/#hash=" + id
	case "kuwo":
		if typeStr == "album" {
			return "http://www.kuwo.cn/album_detail/" + id
		}
		if typeStr == "playlist" {
			return "http://www.kuwo.cn/playlist_detail/" + id
		}
		return "http://www.kuwo.cn/play_detail/" + id
	case "migu":
		if typeStr == "album" {
			return "https://music.migu.cn/v3/music/album/" + id
		}
		if typeStr == "playlist" {
			return "https://music.migu.cn/v5/#/playlist?playlistId=" + id + "&playlistType=ordinary"
		}
		if typeStr == "song" {
			return "https://music.migu.cn/v3/music/song/" + id
		}
	case "jamendo":
		if typeStr == "album" {
			return "https://www.jamendo.com/album/" + id
		}
		if typeStr == "playlist" {
			return "https://www.jamendo.com/playlist/" + id
		}
		if typeStr == "song" {
			return "https://www.jamendo.com/track/" + id
		}
	case "joox":
		if typeStr == "album" {
			return "https://www.joox.com/hk/album/" + id
		}
		if typeStr == "playlist" {
			return "https://www.joox.com/hk/playlist/" + id
		}
		if typeStr == "song" {
			return "https://www.joox.com/hk/single/" + id
		}
	case "qianqian":
		if typeStr == "album" {
			return "https://music.91q.com/album/" + id
		}
		if typeStr == "playlist" {
			return "https://music.91q.com/songlist/" + id
		}
		if typeStr == "song" {
			return "https://music.91q.com/song/" + id
		}
	case "soda":
		if typeStr == "album" {
			return "https://www.qishui.com/share/album?album_id=" + id
		}
		if typeStr == "playlist" {
			return "https://www.qishui.com/playlist/" + id
		}
	case "bilibili":
		return "https://www.bilibili.com/video/" + id
	case "apple":
		// Apple 榜单 ID 形如 most-played:songs:cn，没有独立页面，回退到官方排行榜页。
		if parts := strings.Split(id, ":"); len(parts) == 3 && parts[0] == "most-played" {
			return "https://music.apple.com/" + parts[2] + "/new/top-charts"
		}
		if typeStr == "album" {
			return "https://music.apple.com/album/" + id
		}
		if typeStr == "playlist" {
			return "https://music.apple.com/playlist/" + id
		}
		return "https://music.apple.com/song/" + id
	case "spotify":
		if typeStr == "album" {
			return "https://open.spotify.com/album/" + id
		}
		if typeStr == "playlist" {
			if playlistID, ok := spotifyTopListPlaylistIDs[id]; ok {
				return "https://open.spotify.com/playlist/" + playlistID
			}
			return "https://open.spotify.com/playlist/" + id
		}
		return "https://open.spotify.com/track/" + id
	case "fivesing":
		if typeStr == "playlist" {
			return "http://5sing.kugou.com/dj/" + id + ".html"
		}
		if strings.Contains(id, "/") {
			return "http://5sing.kugou.com/" + id + ".html"
		}
	}
	return ""
}

// sourceCookieHostSuffixes 限定各音源的 Cookie 只能发往对应平台的域名。
// 播放直链或封面地址可能来自 CDN，但绝不能把登录 Cookie 带到任意外部主机。
var sourceCookieHostSuffixes = map[string][]string{
	"apple":    {"apple.com"},
	"bilibili": {"bilibili.com", "bilivideo.com", "bilivideo.cn", "biliapi.net", "hdslb.com"},
	"fivesing": {"5sing.com", "kugou.com"},
	"jamendo":  {"jamendo.com", "jamendo.net"},
	"joox":     {"joox.com", "jooxcdn.com"},
	"kugou":    {"kugou.com", "kugou.net", "kgimg.com"},
	"kuwo":     {"kuwo.cn", "kuwo.com", "kwcdn.com"},
	"migu":     {"migu.cn", "migumusic.com", "12530.com"},
	"netease":  {"163.com", "126.net", "127.net", "netease.com"},
	"qianqian": {"taihe.com", "91q.com", "baidu.com", "bdstatic.com", "bdimg.com"},
	"qq":       {"qq.com", "qqmusic.qq.com", "tencentmusic.com", "gtimg.cn", "qpic.cn"},
	"soda":     {"douyin.com", "douyinvod.com", "douyinpic.com", "douyinstatic.com", "qishui.com", "bytecdn.cn", "bytecdntp.com", "pstatp.com", "byteimg.com", "snssdk.com", "ibytedtos.com"},
}

func sourceCookieHostAllowed(source, host string) bool {
	source = strings.ToLower(strings.TrimSpace(source))
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if source == "" || host == "" || net.ParseIP(host) != nil {
		return false
	}
	for _, suffix := range sourceCookieHostSuffixes[source] {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}

// SourceReferer 返回该音源请求使用的 Referer；没有时返回空串。
func SourceReferer(source string) string {
	return playbackReferer(source)
}

func BuildSourceRequest(method, urlStr, source, rangeHeader string) (*http.Request, error) {
	req, err := http.NewRequest(method, urlStr, nil)
	if err != nil {
		return nil, err
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	req.Header.Set("User-Agent", UA_Common)
	if source == "bilibili" {
		req.Header.Set("Referer", Ref_Bilibili)
	}
	if source == "netease" {
		req.Header.Set("Referer", Ref_Netease)
	}
	if source == "migu" {
		req.Header.Set("User-Agent", UA_Mobile)
		req.Header.Set("Referer", Ref_Migu)
	}
	if source == "qq" {
		req.Header.Set("Referer", "http://y.qq.com")
	}
	if cookie := CM.Get(source); cookie != "" && source != "spotify" && sourceCookieHostAllowed(source, req.URL.Hostname()) {
		req.Header.Set("Cookie", cookie)
	}
	return req, nil
}

func ValidatePlayable(song *model.Song) bool {
	if song == nil || song.ID == "" || song.Source == "" {
		return false
	}
	if song.Source == "soda" || song.Source == "fivesing" || song.Source == "local" || song.Source == "local-file" {
		return false
	}
	fn := GetDownloadFunc(song.Source)
	if fn == nil {
		return false
	}
	urlStr, err := fn(&model.Song{ID: song.ID, Source: song.Source})
	if err != nil || urlStr == "" {
		return false
	}

	req, err := BuildSourceRequest("GET", urlStr, song.Source, "bytes=0-1")
	if err != nil {
		return false
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200 || resp.StatusCode == 206
}

// ==========================================
// 算法与通用工具
// ==========================================

func FormatSize(s int64) string {
	if s <= 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f MB", float64(s)/1024/1024)
}

func DetectAudioExt(data []byte) string {
	if ext := DetectAudioExtBySignature(data); ext != "" {
		return ext
	}
	return "mp3"
}

func DetectAudioExtBySignature(data []byte) string {
	if len(data) >= 16 && bytes.Equal(data[:16], []byte{0x30, 0x26, 0xB2, 0x75, 0x8E, 0x66, 0xCF, 0x11, 0xA6, 0xD9, 0x00, 0xAA, 0x00, 0x62, 0xCE, 0x6C}) {
		return "wma"
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{'f', 'L', 'a', 'C'}) {
		return "flac"
	}
	if len(data) >= 3 && bytes.Equal(data[:3], []byte{'I', 'D', '3'}) {
		return "mp3"
	}
	if len(data) >= 2 && data[0] == 0xFF && (data[1]&0xE0) == 0xE0 {
		return "mp3"
	}
	if len(data) >= 4 && bytes.Equal(data[:4], []byte{'O', 'g', 'g', 'S'}) {
		return "ogg"
	}
	if len(data) >= 12 && bytes.Equal(data[4:8], []byte{'f', 't', 'y', 'p'}) {
		return "m4a"
	}
	return ""
}

func DetectAudioExtByContentType(contentType string) string {
	contentType = strings.TrimSpace(strings.ToLower(contentType))
	if idx := strings.Index(contentType, ";"); idx >= 0 {
		contentType = strings.TrimSpace(contentType[:idx])
	}

	switch contentType {
	case "audio/flac", "audio/x-flac":
		return "flac"
	case "audio/x-ms-wma", "audio/wma", "video/x-ms-asf", "application/vnd.ms-asf":
		return "wma"
	case "audio/mpeg", "audio/mp3", "audio/x-mp3":
		return "mp3"
	case "audio/ogg", "application/ogg":
		return "ogg"
	case "audio/mp4", "audio/x-m4a", "audio/aac", "audio/aacp":
		return "m4a"
	default:
		return ""
	}
}

func AudioMimeByExt(ext string) string {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case "wma":
		return "audio/x-ms-wma"
	case "flac":
		return "audio/flac"
	case "ogg":
		return "audio/ogg"
	case "m4a":
		return "audio/mp4"
	default:
		return "audio/mpeg"
	}
}

func IsDurationClose(a, b int) bool {
	if a <= 0 || b <= 0 {
		return true
	}
	diff := IntAbs(a - b)
	if diff <= 10 {
		return true
	}
	maxAllowed := int(float64(a) * 0.15)
	if maxAllowed < 10 {
		maxAllowed = 10
	}
	return diff <= maxAllowed
}

func IntAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func CalcSongSimilarity(name, artist, candName, candArtist string) float64 {
	nameA := NormalizeText(name)
	nameB := NormalizeText(candName)
	if nameA == "" || nameB == "" {
		return 0
	}
	nameSim := SimilarityScore(nameA, nameB)

	artistA := NormalizeText(artist)
	artistB := NormalizeText(candArtist)
	if artistA == "" || artistB == "" {
		return nameSim
	}

	artistSim := SimilarityScore(artistA, artistB)
	return nameSim*0.7 + artistSim*0.3
}

func NormalizeText(s string) string {
	if s == "" {
		return ""
	}
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.In(r, unicode.Han) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func SimilarityScore(a, b string) float64 {
	if a == b {
		return 1
	}
	if a == "" || b == "" {
		return 0
	}
	la := len([]rune(a))
	lb := len([]rune(b))
	maxLen := la
	if lb > maxLen {
		maxLen = lb
	}
	if maxLen == 0 {
		return 0
	}
	dist := LevenshteinDistance(a, b)
	if dist >= maxLen {
		return 0
	}
	return 1 - float64(dist)/float64(maxLen)
}

func LevenshteinDistance(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	la := len(ra)
	lb := len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	prev := make([]int, lb+1)
	cur := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		for j := 1; j <= lb; j++ {
			cost := 0
			if ra[i-1] != rb[j-1] {
				cost = 1
			}
			del := prev[j] + 1
			ins := cur[j-1] + 1
			sub := prev[j-1] + cost
			cur[j] = del
			if ins < cur[j] {
				cur[j] = ins
			}
			if sub < cur[j] {
				cur[j] = sub
			}
		}
		prev, cur = cur, prev
	}
	return prev[lb]
}

func OpenBrowser(url string) {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "windows":
		cmd, args = "cmd", []string{"/c", "start"}
	case "darwin":
		cmd = "open"
	default:
		cmd = "xdg-open"
	}
	args = append(args, url)
	_ = exec.Command(cmd, args...).Start()
}

func GetAllSourceNames() []string {
	// UI surfaces share this order: catalog/download coverage first, then
	// quality-capable and niche sources, with local files last.
	return []string{"netease", "qq", "kugou", "kuwo", "migu", "soda", "apple", "spotify", "qianqian", "joox", "bilibili", "fivesing", "jamendo", "local"}
}

func GetPlaylistSourceNames() []string {
	return []string{"netease", "qq", "kugou", "kuwo", "migu", "jamendo", "joox", "qianqian", "bilibili", "soda", "fivesing", "apple", "spotify"}
}

func GetAlbumSourceNames() []string {
	return []string{"netease", "qq", "kugou", "kuwo", "migu", "jamendo", "joox", "qianqian", "soda", "apple", "spotify"}
}

func GetPlaylistCategorySourceNames() []string {
	return []string{"netease", "qq", "kugou", "kuwo", "migu", "qianqian", "joox", "soda", "apple", "spotify"}
}

func GetTopListSourceNames() []string {
	return []string{"netease", "qq", "kugou", "kuwo", "soda", "migu", "apple", "spotify"}
}

func GetDefaultSourceNames() []string {
	allSources := GetAllSourceNames()
	var defaultSources []string
	excluded := map[string]bool{"bilibili": true, "joox": true, "jamendo": true, "fivesing": true, "spotify": true, "local": true}
	for _, source := range allSources {
		if !excluded[source] {
			defaultSources = append(defaultSources, source)
		}
	}
	return defaultSources
}

func GetSourceDescription(source string) string {
	descriptions := map[string]string{
		"netease":  "网易云音乐",
		"qq":       "QQ音乐",
		"kugou":    "酷狗音乐",
		"kuwo":     "酷我音乐",
		"migu":     "咪咕音乐",
		"fivesing": "5sing",
		"jamendo":  "Jamendo (CC)",
		"joox":     "JOOX",
		"qianqian": "千千音乐",
		"soda":     "汽水音乐",
		"bilibili": "Bilibili",
		"apple":    "Apple Music",
		"spotify":  "Spotify",
		"local":    "本地音乐",
	}
	if desc, exists := descriptions[source]; exists {
		return desc
	}
	return "未知音乐源"
}

// ==========================================
// ID3v2 元数据内嵌（支持 Web & CLI 下载）
// ==========================================

func stripID3v2Prefix(audioData []byte) []byte {
	if len(audioData) < 10 || string(audioData[:3]) != "ID3" {
		return audioData
	}
	tagSize, ok := decodeID3SynchsafeSize(audioData[6:10])
	if !ok {
		return audioData
	}
	total := 10 + tagSize
	if audioData[5]&0x10 != 0 {
		total += 10
	}
	if total <= 0 || total > len(audioData) {
		return audioData
	}
	return audioData[total:]
}

func decodeID3SynchsafeSize(data []byte) (int, bool) {
	if len(data) < 4 {
		return 0, false
	}
	if data[0]&0x80 != 0 || data[1]&0x80 != 0 || data[2]&0x80 != 0 || data[3]&0x80 != 0 {
		return 0, false
	}
	return int(data[0])<<21 | int(data[1])<<14 | int(data[2])<<7 | int(data[3]), true
}

func id3SynchsafeSize(size int) [4]byte {
	return [4]byte{
		byte((size >> 21) & 0x7F),
		byte((size >> 14) & 0x7F),
		byte((size >> 7) & 0x7F),
		byte(size & 0x7F),
	}
}

func id3UTF16LEText(value string) []byte {
	units := utf16.Encode([]rune(value))
	data := make([]byte, 0, 2+len(units)*2)
	data = append(data, 0xFF, 0xFE)
	for _, unit := range units {
		data = binary.LittleEndian.AppendUint16(data, unit)
	}
	return data
}

func id3TextFramePayload(value string) []byte {
	payload := []byte{0x01}
	payload = append(payload, id3UTF16LEText(value)...)
	return payload
}

// id3FrameTextPayload returns a text frame payload for the given tag version.
// ID3v2.3 only allows Latin-1/UTF-16, so it keeps the UTF-16LE + BOM encoding the
// code already wrote; ID3v2.4 allows UTF-8, which is far more compact for lyrics
// and is what every mainstream parser expects from a v2.4 tag.
func id3FrameTextPayload(version byte, value string) []byte {
	if version >= 4 {
		return append([]byte{0x03}, []byte(value)...)
	}
	return id3TextFramePayload(value)
}

func id3USLTPayload(lyric string) []byte {
	return id3USLTPayloadForVersion(3, lyric)
}

// id3USLTPayloadForVersion builds a standard USLT (unsynchronised lyrics) frame
// payload: encoding byte, three-byte language, a NUL-terminated descriptor and the
// lyrics themselves. The frame has to be encoded exactly like the tag version that
// wraps it, otherwise players decode the leading bytes as part of the lyrics.
func id3USLTPayloadForVersion(version byte, lyric string) []byte {
	if version >= 4 {
		payload := []byte{0x03, 'e', 'n', 'g', 0x00}
		return append(payload, []byte(lyric)...)
	}
	payload := []byte{0x01, 'e', 'n', 'g'}
	payload = append(payload, id3UTF16LEText("")...)
	payload = append(payload, 0x00, 0x00)
	payload = append(payload, id3UTF16LEText(lyric)...)
	return payload
}

func id3APICPayload(coverData []byte, coverMime string) []byte {
	mimeType := normalizeCoverMime(coverMime)
	payload := []byte{0x00}
	payload = append(payload, []byte(mimeType)...)
	payload = append(payload, 0x00, 0x03, 0x00)
	payload = append(payload, coverData...)
	return payload
}

// id3Frame serialises one ID3v2 frame. The 32-bit size field is NOT the same in
// both tag versions: ID3v2.3 stores a plain big-endian uint32 while ID3v2.4
// requires syncsafe bytes (7 bits per byte). Writing v2.3-sized frames into a
// v2.4 tag (or the reverse) makes every parser misread the following frames, so
// the size encoding always follows the tag version this frame will live in.
func id3Frame(version byte, id string, payload []byte) []byte {
	if len(id) != 4 || len(payload) == 0 {
		return nil
	}
	frame := make([]byte, 0, 10+len(payload))
	frame = append(frame, id...)
	if version >= 4 {
		size := id3SynchsafeSize(len(payload))
		frame = append(frame, size[:]...)
	} else {
		frame = binary.BigEndian.AppendUint32(frame, uint32(len(payload)))
	}
	frame = append(frame, 0x00, 0x00)
	frame = append(frame, payload...)
	return frame
}

func id3v23Frame(id string, payload []byte) []byte {
	return id3Frame(3, id, payload)
}

func isID3v23FrameID(id []byte) bool {
	if len(id) != 4 {
		return false
	}
	for _, c := range id {
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

// id3TagVersion reports the leading ID3v2 tag version (3 or 4) of audioData,
// or 0 when there is no plain v2.3/v2.4 tag to rewrite.
func id3TagVersion(audioData []byte) byte {
	if len(audioData) < 10 || string(audioData[:3]) != "ID3" {
		return 0
	}
	if version := audioData[3]; version == 3 || version == 4 {
		return version
	}
	return 0
}

func preservedID3Frames(audioData []byte, version byte, replace map[string]bool) []byte {
	if len(audioData) < 10 || string(audioData[:3]) != "ID3" || audioData[3] != version {
		return nil
	}
	// Unsynchronisation and extended headers change how the frame area has to be
	// interpreted; drop everything and write a clean tag instead of guessing.
	if audioData[5]&0x80 != 0 || audioData[5]&0x40 != 0 {
		return nil
	}
	if version >= 4 && audioData[5]&0x10 != 0 {
		// Footer present: it already lives outside the tag size.
		return nil
	}
	tagSize, ok := decodeID3SynchsafeSize(audioData[6:10])
	if !ok {
		return nil
	}
	tagEnd := 10 + tagSize
	if tagEnd > len(audioData) {
		return nil
	}

	tagData := audioData[10:tagEnd]
	preserved := make([]byte, 0, len(tagData))
	for pos := 0; pos+10 <= len(tagData); {
		header := tagData[pos : pos+10]
		if bytes.Equal(header, make([]byte, 10)) {
			break
		}
		if !isID3v23FrameID(header[:4]) {
			break
		}
		var frameSize int
		if version >= 4 {
			syncsafeSize, ok := decodeID3SynchsafeSize(header[4:8])
			if !ok {
				break
			}
			frameSize = syncsafeSize
		} else {
			frameSize = int(binary.BigEndian.Uint32(header[4:8]))
		}
		if frameSize <= 0 || pos+10+frameSize > len(tagData) {
			break
		}
		frameID := string(header[:4])
		if !replace[frameID] {
			preserved = append(preserved, tagData[pos:pos+10+frameSize]...)
		}
		pos += 10 + frameSize
	}
	return preserved
}

// embedMP3ID3Metadata rewrites the leading ID3v2 tag of an MP3 (or prepends one
// when the file has none). Frames are written in the same version as the source
// tag -- v2.3 keeps big-endian frame sizes, v2.4 uses syncsafe ones -- because a
// size encoding that disagrees with the tag version makes players misparse every
// frame after the first one whose length exceeds 127 bytes (typically the lyrics
// frame itself).
func embedMP3ID3Metadata(audioData []byte, version byte, title, artist, album, lyric string, coverData []byte, coverMime string) ([]byte, error) {
	if version != 3 && version != 4 {
		version = 3
	}
	var frames bytes.Buffer
	replaceFrames := map[string]bool{}
	if title != "" {
		replaceFrames["TIT2"] = true
	}
	if artist != "" {
		replaceFrames["TPE1"] = true
	}
	if album != "" {
		replaceFrames["TALB"] = true
	}
	if lyric != "" {
		replaceFrames["USLT"] = true
	}
	if len(coverData) > 0 {
		replaceFrames["APIC"] = true
	}
	frames.Write(preservedID3Frames(audioData, version, replaceFrames))

	if title != "" {
		frames.Write(id3Frame(version, "TIT2", id3FrameTextPayload(version, title)))
	}
	if artist != "" {
		frames.Write(id3Frame(version, "TPE1", id3FrameTextPayload(version, artist)))
	}
	if album != "" {
		frames.Write(id3Frame(version, "TALB", id3FrameTextPayload(version, album)))
	}
	if lyric != "" {
		frames.Write(id3Frame(version, "USLT", id3USLTPayloadForVersion(version, lyric)))
	}
	if len(coverData) > 0 {
		frames.Write(id3Frame(version, "APIC", id3APICPayload(coverData, coverMime)))
	}

	frameData := frames.Bytes()
	if len(frameData) == 0 {
		return audioData, nil
	}

	size := id3SynchsafeSize(len(frameData))
	out := make([]byte, 0, 10+len(frameData)+len(audioData))
	out = append(out, 'I', 'D', '3', version, 0x00, 0x00)
	out = append(out, size[:]...)
	out = append(out, frameData...)
	out = append(out, stripID3v2Prefix(audioData)...)
	return out, nil
}

func normalizeCoverMime(coverMime string) string {
	coverMime = strings.TrimSpace(strings.ToLower(coverMime))
	if coverMime == "" {
		return "image/jpeg"
	}
	if strings.Contains(coverMime, "png") {
		return "image/png"
	}
	if strings.Contains(coverMime, "webp") {
		return "image/webp"
	}
	if strings.Contains(coverMime, "avif") {
		return "image/avif"
	}
	if strings.Contains(coverMime, "gif") {
		return "image/gif"
	}
	return "image/jpeg"
}

func FetchBytesWithMime(urlStr string, source string) ([]byte, string, error) {
	if fetch, handled, err := NewSourceRangeFetch(urlStr, source, ""); handled || err != nil {
		if err != nil {
			return nil, "", err
		}
		var buf bytes.Buffer
		if fetch.ContentLength > 0 && fetch.ContentLength <= int64(1<<(strconv.IntSize-1)-1) {
			buf.Grow(int(fetch.ContentLength))
		}
		if err := fetch.WriteRangeTo(&buf); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), fetch.ContentType, nil
	}
	return fetchBytesSingle(urlStr, source)
}

func fetchBytesSingle(urlStr string, source string) ([]byte, string, error) {
	req, err := BuildSourceRequest("GET", urlStr, source, "")
	if err != nil {
		return nil, "", err
	}

	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}

	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if contentType == "" && len(data) > 0 {
		contentType = http.DetectContentType(data)
	}

	if idx := strings.Index(contentType, ";"); idx >= 0 {
		contentType = strings.TrimSpace(contentType[:idx])
	}

	return data, contentType, nil
}

type SourceRangeFetch struct {
	URL           string
	Source        string
	StatusCode    int
	ContentLength int64
	ContentRange  string
	ContentType   string
	Ext           string
	Start         int64
	End           int64
	Total         int64
}

func NewSourceRangeFetch(urlStr string, source string, rangeHeader string) (*SourceRangeFetch, bool, error) {
	req, err := BuildSourceRequest("GET", urlStr, source, "bytes=0-3")
	if err != nil {
		return nil, false, err
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false, nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent {
		return nil, false, nil
	}

	total, ok := parseContentRangeTotal(resp.Header.Get("Content-Range"))
	if !ok || total <= 0 {
		return nil, false, nil
	}
	if total > int64(1<<(strconv.IntSize-1)-1) {
		return nil, true, fmt.Errorf("download too large: %d bytes", total)
	}

	probeData, _ := io.ReadAll(resp.Body)
	ext := DetectAudioExtBySignature(probeData)
	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if idx := strings.Index(contentType, ";"); idx >= 0 {
		contentType = strings.TrimSpace(contentType[:idx])
	}
	if ext == "" {
		ext = DetectAudioExtByContentType(contentType)
	}
	if ext != "" && (contentType == "" || strings.HasPrefix(strings.ToLower(contentType), "application/octet-stream")) {
		contentType = AudioMimeByExt(ext)
	}

	start, end, partial, ok := resolveRangeHeader(rangeHeader, total)
	if !ok {
		return nil, true, fmt.Errorf("invalid range: %s", rangeHeader)
	}

	fetch := &SourceRangeFetch{
		URL:           urlStr,
		Source:        source,
		StatusCode:    http.StatusOK,
		ContentLength: end - start + 1,
		ContentType:   contentType,
		Ext:           ext,
		Start:         start,
		End:           end,
		Total:         total,
	}
	if partial {
		fetch.StatusCode = http.StatusPartialContent
		fetch.ContentRange = fmt.Sprintf("bytes %d-%d/%d", start, end, total)
	}
	return fetch, true, nil
}

func (f *SourceRangeFetch) WriteRangeTo(w io.Writer) error {
	if f == nil {
		return errors.New("nil range fetch")
	}
	return writeParallelRange(w, f.URL, f.Source, f.Start, f.End)
}

type rangeChunkJob struct {
	index int
	start int64
	end   int64
}

type rangeChunkResult struct {
	index       int
	data        []byte
	contentType string
	err         error
}

func writeParallelRange(w io.Writer, urlStr string, source string, start int64, end int64) error {
	if end < start {
		return nil
	}

	const firstChunkSize int64 = 32 * 1024
	const chunkSize int64 = 256 * 1024
	const maxConcurrentChunks = 16

	jobs := buildRangeChunkJobs(start, end, firstChunkSize, chunkSize)

	sem := make(chan struct{}, maxConcurrentChunks)
	results := make(chan rangeChunkResult, len(jobs))

	for _, job := range jobs {
		job := job
		go func() {
			sem <- struct{}{}
			chunk, chunkContentType, err := fetchRangeChunk(urlStr, source, job.start, job.end)
			<-sem
			results <- rangeChunkResult{index: job.index, data: chunk, contentType: chunkContentType, err: err}
		}()
	}

	next := 0
	pending := make(map[int]rangeChunkResult)
	for next < len(jobs) {
		result := <-results
		if result.err != nil {
			return result.err
		}
		pending[result.index] = result

		for {
			ready, ok := pending[next]
			if !ok {
				break
			}
			if _, err := w.Write(ready.data); err != nil {
				return err
			}
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			delete(pending, next)
			next++
		}
	}

	return nil
}

func buildRangeChunkJobs(start int64, end int64, firstChunkSize int64, chunkSize int64) []rangeChunkJob {
	var jobs []rangeChunkJob
	firstEnd := start + firstChunkSize - 1
	if firstEnd > end {
		firstEnd = end
	}
	jobs = append(jobs, rangeChunkJob{index: len(jobs), start: start, end: firstEnd})
	for chunkStart := firstEnd + 1; chunkStart <= end; chunkStart += chunkSize {
		chunkEnd := chunkStart + chunkSize - 1
		if chunkEnd > end {
			chunkEnd = end
		}
		jobs = append(jobs, rangeChunkJob{index: len(jobs), start: chunkStart, end: chunkEnd})
	}
	return jobs
}

func fetchRangeChunk(urlStr string, source string, start int64, end int64) ([]byte, string, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := BuildSourceRequest("GET", urlStr, source, fmt.Sprintf("bytes=%d-%d", start, end))
		if err != nil {
			return nil, "", err
		}

		client := &http.Client{Timeout: 90 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		data, readErr := io.ReadAll(resp.Body)
		contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
		if idx := strings.Index(contentType, ";"); idx >= 0 {
			contentType = strings.TrimSpace(contentType[:idx])
		}
		_ = resp.Body.Close()

		if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("range %d-%d returned status %d", start, end, resp.StatusCode)
			continue
		}
		if readErr != nil {
			lastErr = readErr
			continue
		}
		expected := int(end - start + 1)
		if len(data) != expected {
			lastErr = fmt.Errorf("range %d-%d returned %d bytes, want %d", start, end, len(data), expected)
			continue
		}
		return data, contentType, nil
	}
	return nil, "", lastErr
}

func parseContentRangeTotal(value string) (int64, bool) {
	parts := strings.Split(strings.TrimSpace(value), "/")
	if len(parts) != 2 || strings.TrimSpace(parts[1]) == "*" {
		return 0, false
	}
	total, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
	if err != nil {
		return 0, false
	}
	return total, true
}

func resolveRangeHeader(value string, total int64) (int64, int64, bool, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, total - 1, false, true
	}
	if !strings.HasPrefix(strings.ToLower(value), "bytes=") {
		return 0, 0, false, false
	}

	spec := strings.TrimSpace(value[len("bytes="):])
	if strings.Contains(spec, ",") {
		return 0, 0, false, false
	}

	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 {
		return 0, 0, false, false
	}

	left := strings.TrimSpace(parts[0])
	right := strings.TrimSpace(parts[1])
	var start, end int64
	var err error

	switch {
	case left == "" && right == "":
		return 0, 0, false, false
	case left == "":
		suffix, err := strconv.ParseInt(right, 10, 64)
		if err != nil || suffix <= 0 {
			return 0, 0, false, false
		}
		if suffix > total {
			suffix = total
		}
		start = total - suffix
		end = total - 1
	case right == "":
		start, err = strconv.ParseInt(left, 10, 64)
		if err != nil || start < 0 || start >= total {
			return 0, 0, false, false
		}
		end = total - 1
	default:
		start, err = strconv.ParseInt(left, 10, 64)
		if err != nil || start < 0 {
			return 0, 0, false, false
		}
		end, err = strconv.ParseInt(right, 10, 64)
		if err != nil || end < start {
			return 0, 0, false, false
		}
		if start >= total {
			return 0, 0, false, false
		}
		if end >= total {
			end = total - 1
		}
	}

	return start, end, true, true
}

func EmbedSongMetadata(audioData []byte, song *model.Song, lyric string, coverData []byte, coverMime string) ([]byte, error) {
	if len(audioData) == 0 {
		return nil, errors.New("empty audio data")
	}

	ext := DetectAudioExt(audioData)
	if song != nil && song.Ext != "" {
		songExt := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(song.Ext, ".")))
		switch songExt {
		case "mp3", "flac", "m4a", "wma":
			ext = songExt
		}
	}

	title := ""
	artist := ""
	album := ""
	if song != nil {
		title = strings.TrimSpace(song.Name)
		artist = strings.TrimSpace(song.Artist)
		album = strings.TrimSpace(song.Album)
	}
	lyric = strings.TrimSpace(lyric)
	coverMime = normalizeCoverMime(coverMime)
	incomingCover := len(coverData) > 0

	if existing, err := tag.ReadFrom(bytes.NewReader(audioData)); err == nil {
		if existingTitle := strings.TrimSpace(existing.Title()); title == "" && existingTitle != "" {
			title = existingTitle
		}
		if existingArtist := strings.TrimSpace(existing.Artist()); artist == "" && existingArtist != "" {
			artist = existingArtist
		}
		if existingAlbum := strings.TrimSpace(existing.Album()); album == "" && existingAlbum != "" {
			album = existingAlbum
		}
		if existingLyric := strings.TrimSpace(existing.Lyrics()); lyric == "" && existingLyric != "" {
			lyric = existingLyric
		}
		if ext == "mp3" && !incomingCover {
			if picture := existing.Picture(); picture != nil && len(picture.Data) > 0 {
				coverData = append([]byte(nil), picture.Data...)
				if picture.MIMEType != "" {
					coverMime = picture.MIMEType
				}
			}
		}
	}

	if ext != "mp3" && ext != "flac" && ext != "m4a" && ext != "wma" {
		return audioData, nil
	}
	if title == "" && artist == "" && album == "" && lyric == "" && len(coverData) == 0 {
		return audioData, nil
	}

	if ext == "mp3" {
		version := id3TagVersion(audioData)
		if version == 0 {
			version = 3
		}
		return embedMP3ID3Metadata(audioData, version, title, artist, album, lyric, coverData, coverMime)
	}

	return embedAudioMetadataByFFmpeg(audioData, ext, title, artist, album, lyric, coverData, coverMime)
}

func embedAudioMetadataByFFmpeg(audioData []byte, ext, title, artist, album, lyric string, coverData []byte, coverMime string) ([]byte, error) {
	ffmpegPath, err := ResolveFFmpegPath()
	if err != nil {
		return nil, ErrFFmpegNotFound
	}

	inFile, err := os.CreateTemp("", "gomusicdl-in-*"+"."+ext)
	if err != nil {
		return nil, err
	}
	inPath := inFile.Name()
	defer os.Remove(inPath)
	if _, err := inFile.Write(audioData); err != nil {
		_ = inFile.Close()
		return nil, err
	}
	if err := inFile.Close(); err != nil {
		return nil, err
	}

	outFile, err := os.CreateTemp("", "gomusicdl-out-*"+"."+ext)
	if err != nil {
		return nil, err
	}
	outPath := outFile.Name()
	if err := outFile.Close(); err != nil {
		return nil, err
	}
	defer os.Remove(outPath)

	args := []string{"-y", "-hide_banner", "-loglevel", "error", "-i", inPath}

	hasCover := len(coverData) > 0
	coverPath := ""
	if hasCover {
		coverExt := ffmpegCoverFileExtension(coverMime)
		coverFile, err := os.CreateTemp("", "gomusicdl-cover-*"+coverExt)
		if err != nil {
			return nil, err
		}
		coverPath = coverFile.Name()
		defer os.Remove(coverPath)
		if _, err := coverFile.Write(coverData); err != nil {
			_ = coverFile.Close()
			return nil, err
		}
		if err := coverFile.Close(); err != nil {
			return nil, err
		}
		args = append(args, "-i", coverPath)
	}

	if hasCover {
		args = append(args, "-map", "0:a:0", "-map", "1:v:0")
	} else {
		args = append(args, "-map", "0:a:0")
	}
	args = append(args, "-map_metadata", "0")

	if hasCover {
		args = append(args, "-c:a", "copy")
		// MP4 only accepts a limited set of attached-picture codecs. Soda can
		// return WebP/AVIF covers, so normalize every non-MP3 cover to MJPEG.
		args = append(args, "-c:v", "mjpeg", "-pix_fmt", "yuvj420p", "-disposition:v:0", "attached_pic", "-metadata:s:v:0", "title=Album cover", "-metadata:s:v:0", "comment=Cover (front)")
	} else {
		args = append(args, "-c:a", "copy")
	}

	if title != "" {
		args = append(args, "-metadata", "title="+title)
	}
	if artist != "" {
		args = append(args, "-metadata", "artist="+artist)
	}
	if album != "" {
		args = append(args, "-metadata", "album="+album)
	}
	if lyric != "" {
		args = append(args, "-metadata", "lyrics="+lyric)
	}

	if ext == "mp3" {
		args = append(args, "-id3v2_version", "3", "-write_id3v1", "1")
	}
	// The .m4a suffix makes FFmpeg choose the ipod muxer, which rejects FLAC.
	// Soda lossless streams are FLAC inside MP4, so force the general MP4 muxer.
	if ext == "m4a" {
		args = append(args, "-f", "mp4")
	}

	args = append(args, outPath)

	cmd := exec.Command(ffmpegPath, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg metadata embed failed: %v, output: %s", err, strings.TrimSpace(string(out)))
	}

	finalData, err := os.ReadFile(filepath.Clean(outPath))
	if err != nil {
		return nil, err
	}
	if len(finalData) == 0 {
		return nil, errors.New("embedded output is empty")
	}

	return finalData, nil
}

func ffmpegCoverFileExtension(coverMime string) string {
	switch normalizeCoverMime(coverMime) {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/avif":
		return ".avif"
	case "image/gif":
		return ".gif"
	default:
		return ".jpg"
	}
}
