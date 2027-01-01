package core

import (
	"errors"
	"log"
	"runtime/debug"
	"slices"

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
)

type SearchFunc func(keyword string) ([]model.Song, error)
type SearchPlaylistFunc func(keyword string) ([]model.Playlist, error)
type PlaylistCategoriesFunc func() ([]model.PlaylistCategory, error)
type CategoryPlaylistsFunc func(string, int, int) ([]model.Playlist, error)
type TopListsFunc func() ([]model.TopList, error)
type TopListSongsFunc func(topListID string) ([]model.Song, error)
type QRLoginCreateFunc func() (*model.QRLoginSession, error)
type QRLoginCheckFunc func(string) (*model.QRLoginResult, error)
type UserPlaylistsFunc func(page, limit int) ([]model.Playlist, error)

// Each online source must implement these operations. Optional features are
// gated by the same ordered lists the UI uses, even when the library supplies
// a stub method. Construct a fresh client to pick up cookie and setting changes.
type sourceClient interface {
	accountAudioQualityProvider
	Search(string) ([]model.Song, error)
	SearchPlaylist(string) ([]model.Playlist, error)
	GetPlaylistSongs(string) ([]model.Song, error)
	GetDownloadURL(*model.Song) (string, error)
	GetLyrics(*model.Song) (string, error)
	Parse(string) (*model.Song, error)
	ParsePlaylist(string) (*model.Playlist, []model.Song, error)
}

type sourceDefinition struct {
	choices  func() []model.AudioQualityOption
	provider func(string) sourceClient
}

func defineSource[T sourceClient](newClient func(string) T, choices func() []model.AudioQualityOption) sourceDefinition {
	return sourceDefinition{choices, func(cookie string) sourceClient { return newClient(cookie) }}
}

var audioQualitySources = map[string]sourceDefinition{
	"qq":       defineSource(qq.New, qq.ListQualityOptions),
	"netease":  defineSource(netease.New, netease.ListQualityOptions),
	"kugou":    defineSource(kugou.New, kugou.ListQualityOptions),
	"kuwo":     defineSource(kuwo.New, kuwo.ListQualityOptions),
	"migu":     defineSource(migu.New, migu.ListQualityOptions),
	"soda":     defineSource(NewSodaClient, soda.ListQualityOptions),
	"qianqian": defineSource(qianqian.New, qianqian.ListQualityOptions),
	"apple":    defineSource(apple.New, apple.ListQualityOptions),
	"spotify":  defineSource(spotify.New, spotify.ListQualityOptions),
	"fivesing": defineSource(fivesing.New, fivesing.ListQualityOptions),
	"jamendo":  defineSource(jamendo.New, jamendo.ListQualityOptions),
	"joox":     defineSource(joox.New, joox.ListQualityOptions),
	"bilibili": defineSource(bilibili.New, bilibili.ListQualityOptions),
}

func clientFor(source string) sourceClient {
	if def, ok := audioQualitySources[source]; ok {
		return def.provider(CM.Get(source))
	}
	return nil
}

func optionalClient[T any](source string, enabled []string) (T, bool) {
	if slices.Contains(enabled, source) {
		client, ok := clientFor(source).(T)
		return client, ok
	}
	var zero T
	return zero, false
}

type albumClient interface {
	SearchAlbum(string) ([]model.Playlist, error)
	GetAlbumSongs(string) ([]model.Song, error)
	ParseAlbum(string) (*model.Playlist, []model.Song, error)
}
type categoryClient interface {
	GetPlaylistCategories() ([]model.PlaylistCategory, error)
	GetCategoryPlaylists(string, int, int) ([]model.Playlist, error)
}
type chartClient interface {
	GetTopLists() ([]model.TopList, error)
	GetTopListSongs(string) ([]model.Song, error)
}
type userPlaylistClient interface {
	GetUserPlaylists(int, int) ([]model.Playlist, error)
}
type recommendClient interface {
	GetRecommendedPlaylists() ([]model.Playlist, error)
}

func GetSearchFunc(source string) SearchFunc {
	if client := clientFor(source); client != nil {
		return client.Search
	}
	return nil
}

func GetPlaylistSearchFunc(source string) SearchPlaylistFunc {
	if client := clientFor(source); client != nil {
		return client.SearchPlaylist
	}
	return nil
}

func GetPlaylistDetailFunc(source string) func(string) ([]model.Song, error) {
	if source == "bilibili" {
		return biliPlaylistSongs
	}
	if client := clientFor(source); client != nil {
		return client.GetPlaylistSongs
	}
	return nil
}

// GetPlaylistWithMetadataFunc keeps the platform's reported total when the
// detail endpoint also returns rows without song metadata.
func GetPlaylistWithMetadataFunc(source string) func(string) (*model.Playlist, []model.Song, error) {
	if source == "kugou" {
		return kugou.New(CM.Get(source)).GetPlaylistDetail
	}
	fetch := GetPlaylistDetailFunc(source)
	if fetch == nil {
		return nil
	}
	return func(id string) (*model.Playlist, []model.Song, error) {
		songs, err := fetch(id)
		return nil, songs, err
	}
}

func GetParsePlaylistFunc(source string) func(string) (*model.Playlist, []model.Song, error) {
	if source == "bilibili" {
		return parseBiliPlaylist
	}
	if client := clientFor(source); client != nil {
		return client.ParsePlaylist
	}
	return nil
}

func GetParseFunc(source string) func(string) (*model.Song, error) {
	if client := clientFor(source); client != nil {
		return client.Parse
	}
	return nil
}

func GetLyricFunc(source string) func(*model.Song) (string, error) {
	if client := clientFor(source); client != nil {
		return client.GetLyrics
	}
	return nil
}

func GetAlbumSearchFunc(source string) SearchPlaylistFunc {
	if client, ok := optionalClient[albumClient](source, GetAlbumSourceNames()); ok {
		// Web and CLI searches run each source in its own goroutine. Keep a
		// provider panic local to that source so other results can still be used.
		return func(keyword string) (albums []model.Playlist, err error) {
			defer func() {
				if r := recover(); r != nil {
					// Provider panic values may contain request or response data.
					log.Printf("album search panic: source=%s type=%T\n%s", source, r, debug.Stack())
					err = errors.New("专辑搜索异常")
				}
			}()
			return client.SearchAlbum(keyword)
		}
	}
	return nil
}

func GetAlbumDetailFunc(source string) func(string) ([]model.Song, error) {
	if client, ok := optionalClient[albumClient](source, GetAlbumSourceNames()); ok {
		return client.GetAlbumSongs
	}
	return nil
}

func GetParseAlbumFunc(source string) func(string) (*model.Playlist, []model.Song, error) {
	if client, ok := optionalClient[albumClient](source, GetAlbumSourceNames()); ok {
		return client.ParseAlbum
	}
	return nil
}

func GetPlaylistCategoriesFunc(source string) PlaylistCategoriesFunc {
	if client, ok := optionalClient[categoryClient](source, GetPlaylistCategorySourceNames()); ok {
		return client.GetPlaylistCategories
	}
	return nil
}

func GetCategoryPlaylistsFunc(source string) CategoryPlaylistsFunc {
	if client, ok := optionalClient[categoryClient](source, GetPlaylistCategorySourceNames()); ok {
		return client.GetCategoryPlaylists
	}
	return nil
}

func GetTopListsFunc(source string) TopListsFunc {
	if client, ok := optionalClient[chartClient](source, GetTopListSourceNames()); ok {
		return client.GetTopLists
	}
	return nil
}

func GetTopListSongsFunc(source string) TopListSongsFunc {
	if client, ok := optionalClient[chartClient](source, GetTopListSourceNames()); ok {
		return client.GetTopListSongs
	}
	return nil
}

func GetUserPlaylistsFunc(source string) UserPlaylistsFunc {
	if source == "bilibili" {
		return biliUserPlaylists
	}
	if client, ok := optionalClient[userPlaylistClient](source, GetUserPlaylistSourceNames()); ok {
		return client.GetUserPlaylists
	}
	return nil
}

func GetRecommendFunc(source string) func() ([]model.Playlist, error) {
	if client, ok := optionalClient[recommendClient](source, GetRecommendSourceNames()); ok {
		return client.GetRecommendedPlaylists
	}
	return nil
}

var qrLogins = map[string]struct {
	create QRLoginCreateFunc
	check  QRLoginCheckFunc
}{
	"netease":  {netease.CreateQRLogin, netease.CheckQRLogin},
	"qq":       {qq.CreateQRLogin, qq.CheckQRLogin},
	"qq_wx":    {qq.CreateWXQRLogin, qq.CheckWXQRLogin},
	"kugou":    {kugou.CreateQRLogin, kugou.CheckQRLogin},
	"bilibili": {bilibili.CreateQRLogin, bilibili.CheckQRLogin},
	"soda":     {soda.CreateQRLogin, soda.CheckQRLogin},
}

func GetQRLoginCreateFunc(source string) QRLoginCreateFunc {
	return qrLogins[source].create
}

func GetQRLoginCheckFunc(source string) QRLoginCheckFunc {
	return qrLogins[source].check
}

func GetQRLoginSourceNames() []string {
	return []string{"netease", "qq", "qq_wx", "kugou", "bilibili"}
}

func GetUserPlaylistSourceNames() []string {
	return []string{"netease", "qq", "kugou", "soda", "spotify", "bilibili"}
}

func GetRecommendSourceNames() []string {
	return []string{"netease", "qq", "kugou", "kuwo", "spotify"}
}

// GetProbeURLFunc preserves the CLI's provider-default quality for quick
// metadata probes. Actual downloads use the configured quality and fallback.
func GetProbeURLFunc(source string) func(*model.Song) (string, error) {
	if c := clientFor(source); c != nil {
		return c.GetDownloadURL
	}
	return nil
}

func GetDownloadFunc(source string) func(*model.Song) (string, error) {
	return GetDownloadFuncWithQuality(source, "")
}

// GetDownloadFuncForDownload returns a download resolver for saving files.
// When StrictDownloadQuality is enabled, non-auto tiers do not fall back to
// lower qualities; online playback callers continue using GetDownloadFunc.
func GetDownloadFuncForDownload(source string) func(*model.Song) (string, error) {
	return GetDownloadFuncWithQualityAndFallback(source, "", !GetWebSettings().StrictDownloadQuality)
}

// GetDownloadFuncWithQuality returns a download resolver that applies an
// explicit quality when provided, a per-song quality override when present, or
// the configured default quality. If that tier is unavailable for the song,
// playback falls back through lower tiers in the source's declared order.
func GetDownloadFuncWithQuality(source, requestedQuality string) func(*model.Song) (string, error) {
	return GetDownloadFuncWithQualityAndFallback(source, requestedQuality, true)
}

// GetDownloadFuncWithQualityAndFallback resolves the download URL using the
// requested/configured quality, optionally disabling downward fallback.
func GetDownloadFuncWithQualityAndFallback(source, requestedQuality string, allowFallback bool) func(*model.Song) (string, error) {
	c := CM.Get(source)
	if provider, ok := audioQualityProviderForSource(source, c); ok {
		return func(song *model.Song) (string, error) {
			return downloadURLWithQualityPolicy(provider, song, requestedQuality, allowFallback)
		}
	}
	return nil
}
