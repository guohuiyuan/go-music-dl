package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guohuiyuan/music-lib/bilibili"
	"github.com/guohuiyuan/music-lib/model"
)

const biliFavoritePrefix = "fav:"

var (
	biliShareURL   = regexp.MustCompile(`(?i)https?://(?:[a-z0-9-]+\.)*(?:bilibili\.com|b23\.tv)/[^\s，。】）]+`)
	biliSpacePath  = regexp.MustCompile(`^/(?:space/)?([1-9][0-9]*)(?:/favlist|/fav|/home)?/?$`)
	biliFolderPath = regexp.MustCompile(`^/(?:medialist/(?:detail|play)/ml|list/ml|favlist/|favfolder/|favresource/|ml)([1-9][0-9]*)(?:/|$)`)
	biliNumber     = regexp.MustCompile(`^[1-9][0-9]*$`)
	biliHTTP       = &http.Client{
		Timeout:       12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

// BilibiliShareURL 提取分享文案中的链接。短链只向 b23.tv 请求一次，不携带用户 Cookie。
func BilibiliShareURL(input string) string {
	link := biliShareURL.FindString(input)
	if link == "" {
		return input
	}
	u, err := url.Parse(link)
	if err != nil {
		return input
	}
	if strings.EqualFold(u.Hostname(), "b23.tv") {
		u.Scheme = "https"
		resp, err := biliHTTP.Get(u.String())
		if err != nil {
			return link
		}
		defer func() { _ = resp.Body.Close() }()
		target, err := resp.Location()
		if err == nil && (target.Scheme == "https" || target.Scheme == "http") {
			host := strings.ToLower(target.Hostname())
			if host == "bilibili.com" || strings.HasSuffix(host, ".bilibili.com") {
				return target.String()
			}
		}
	}
	return link
}

// BilibiliFavoriteIDs 返回空间 UID 和收藏夹媒体 ID。带 fid 的空间链接优先打开指定收藏夹。
func BilibiliFavoriteIDs(link string) (uid, mediaID string) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", ""
	}
	switch strings.ToLower(u.Hostname()) {
	case "space.bilibili.com", "m.space.bilibili.com", "m.bilibili.com", "www.bilibili.com", "bilibili.com":
	default:
		return "", ""
	}
	if match := biliFolderPath.FindStringSubmatch(u.Path); match != nil {
		return "", match[1]
	}
	if strings.HasSuffix(strings.ToLower(u.Hostname()), "space.bilibili.com") || strings.HasPrefix(u.Path, "/space/") {
		if match := biliSpacePath.FindStringSubmatch(u.Path); match != nil {
			uid = match[1]
		}
	}
	q := u.Query()
	for _, key := range []string{"fid", "media_id", "mediaId"} {
		if q.Has(key) {
			val := strings.TrimSpace(q.Get(key))
			if val == "" {
				continue
			}
			if biliNumber.MatchString(val) {
				return uid, val
			}
			return "", ""
		}
	}
	return uid, ""
}

type biliFolder struct {
	ID         int64
	Mid        int64
	Title      string
	Cover      string
	Intro      string
	Upper      struct{ Name string }
	MediaCount int `json:"media_count"`
	ViewCount  int `json:"view_count"`
}

func biliCover(cover string) string {
	if strings.HasPrefix(cover, "//") {
		return "https:" + cover
	}
	return strings.Replace(cover, "http://", "https://", 1)
}

func (f biliFolder) playlist() model.Playlist {
	id := strconv.FormatInt(f.ID, 10)
	link := "https://www.bilibili.com/medialist/detail/ml" + id
	if f.Mid > 0 {
		link = fmt.Sprintf("https://space.bilibili.com/%d/favlist?fid=%s", f.Mid, id)
	}
	return model.Playlist{
		Source: "bilibili", ID: biliFavoritePrefix + id, Name: f.Title, Creator: f.Upper.Name,
		Cover: biliCover(f.Cover), Link: link, TrackCount: f.MediaCount, Description: f.Intro, PlayCount: f.ViewCount,
		Extra: map[string]string{"type": "favorite", "media_id": id},
	}
}

type biliMedia struct {
	BVID     string
	Title    string
	Type     int
	Page     int
	Cover    string
	Duration int
	Upper    struct{ Name string }
	CID      int64
	UGC      struct {
		FirstCID int64 `json:"first_cid"`
	}
}

// 收藏夹的 duration 是全部分 P 的总时长，播放第一 P 时应取对应的分集时长。
func resolveBiliFirstPages(medias []biliMedia) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i := range medias {
		m := &medias[i]
		if m.Type != 2 || !strings.HasPrefix(m.BVID, "BV") || m.Title == "已失效视频" {
			continue
		}
		if m.Page <= 1 && (m.UGC.FirstCID > 0 || m.CID > 0) {
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			type part struct {
				CID      int64
				Duration int
			}
			pages, err := biliGet[[]part]("player/pagelist", url.Values{"bvid": {m.BVID}})
			if err == nil && len(*pages) > 0 {
				m.UGC.FirstCID = (*pages)[0].CID
				m.Duration = (*pages)[0].Duration
			} else if m.Page > 1 {
				m.Duration = 0
			}
		})
	}
	wg.Wait()
}

func (m biliMedia) song(album string) (model.Song, bool) {
	// 每条收藏对应一个视频，使用第一分 P 的 CID，避免逐个请求视频详情。
	cid := m.UGC.FirstCID
	if cid == 0 {
		cid = m.CID
	}
	if m.Type != 2 || !strings.HasPrefix(m.BVID, "BV") || cid <= 0 || m.Title == "已失效视频" {
		return model.Song{}, false
	}
	c := strconv.FormatInt(cid, 10)
	return model.Song{
		Source: "bilibili", ID: m.BVID + "|" + c, Name: m.Title, Artist: m.Upper.Name, Album: album,
		Duration: m.Duration, Cover: biliCover(m.Cover), Link: "https://www.bilibili.com/video/" + m.BVID + "?p=1",
		Extra: map[string]string{"bvid": m.BVID, "cid": c},
	}, true
}

type biliFavPage struct {
	List    []biliFolder
	Info    biliFolder
	Medias  []biliMedia
	HasMore bool `json:"has_more"`
}

func fetchBiliFavPage(path string, params url.Values, page int) (*biliFavPage, error) {
	params.Set("pn", strconv.Itoa(page))
	params.Set("ps", "20")
	return biliGet[biliFavPage]("v3/fav/"+path, params)
}

func biliGet[T any](path string, params url.Values) (*T, error) {
	req, err := BuildSourceRequest("GET", "https://api.bilibili.com/x/"+path+"?"+params.Encode(), "bilibili", "")
	if err != nil {
		return nil, err
	}
	resp, err := biliHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("请求 B 站收藏夹失败 (HTTP %d)", resp.StatusCode)
	}
	var result struct {
		Code    int
		Message string
		Data    *T
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&result); err != nil {
		return nil, fmt.Errorf("读取B站收藏夹失败: %w", err)
	}
	if result.Code != 0 {
		return nil, fmt.Errorf("无法访问 B 站收藏夹 (%d) %s", result.Code, result.Message)
	}
	if result.Data == nil {
		return nil, errors.New("B站收藏夹不存在或无权访问")
	}
	return result.Data, nil
}

// BilibiliFavoriteFolders 加载当前登录状态可见的全部收藏夹。
func BilibiliFavoriteFolders(uid string) ([]model.Playlist, error) {
	if !biliNumber.MatchString(uid) {
		return nil, errors.New("无效的B站用户 UID")
	}
	var folders []model.Playlist
	seen := map[int64]bool{}
	for page := 1; page <= 500; page++ {
		data, err := fetchBiliFavPage("folder/created/list", url.Values{"up_mid": {uid}}, page)
		if err != nil {
			return nil, err
		}
		before := len(folders)
		for _, f := range data.List {
			if f.ID <= 0 || seen[f.ID] {
				continue
			}
			seen[f.ID] = true
			folders = append(folders, f.playlist())
		}
		if !data.HasMore {
			return folders, nil
		}
		if len(folders) == before {
			break
		}
	}
	return nil, errors.New("B站收藏夹分页异常，请稍后重试")
}

func biliUserPlaylists(page, limit int) ([]model.Playlist, error) {
	req := http.Request{Header: http.Header{"Cookie": {CM.Get("bilibili")}}}
	uid, err := req.Cookie("DedeUserID")
	if err != nil || !biliNumber.MatchString(uid.Value) {
		return nil, errors.New("请先登录 Bilibili 或设置包含 DedeUserID 的 Cookie")
	}
	folders, err := BilibiliFavoriteFolders(uid.Value)
	if err != nil {
		return nil, err
	}
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 50
	}
	if page-1 > len(folders)/limit {
		return nil, nil
	}
	start := (page - 1) * limit
	return folders[start : start+min(limit, len(folders)-start)], nil
}

func biliFavoritePlaylist(mediaID string) (*model.Playlist, []model.Song, error) {
	if !biliNumber.MatchString(mediaID) {
		return nil, nil, errors.New("无效的B站收藏夹 ID")
	}
	var playlist model.Playlist
	var songs []model.Song
	seen := map[string]bool{}
	for page := 1; page <= 500; page++ {
		data, err := fetchBiliFavPage("resource/list", url.Values{"media_id": {mediaID}, "platform": {"web"}}, page)
		if err != nil {
			return nil, nil, err
		}
		if page == 1 {
			if data.Info.ID <= 0 {
				return nil, nil, errors.New("B站收藏夹不存在或无权访问")
			}
			playlist = data.Info.playlist()
		}
		before := len(seen)
		resolveBiliFirstPages(data.Medias)
		for _, media := range data.Medias {
			if seen[media.BVID] {
				continue
			}
			seen[media.BVID] = true
			if song, ok := media.song(playlist.Name); ok {
				songs = append(songs, song)
			}
		}
		if !data.HasMore {
			if len(songs) == 0 {
				return &playlist, nil, errors.New("此收藏夹为空或没有可播放的视频")
			}
			return &playlist, songs, nil
		}
		if len(seen) == before {
			break
		}
	}
	return nil, nil, errors.New("B站收藏夹视频分页异常，请稍后重试")
}

func biliPlaylistSongs(id string) ([]model.Song, error) {
	if mediaID, ok := strings.CutPrefix(id, biliFavoritePrefix); ok {
		_, songs, err := biliFavoritePlaylist(mediaID)
		return songs, err
	}
	return bilibili.New(CM.Get("bilibili")).GetPlaylistSongs(id)
}

func parseBiliPlaylist(link string) (*model.Playlist, []model.Song, error) {
	if _, mediaID := BilibiliFavoriteIDs(link); mediaID != "" {
		return biliFavoritePlaylist(mediaID)
	}
	return bilibili.New(CM.Get("bilibili")).ParsePlaylist(link)
}
