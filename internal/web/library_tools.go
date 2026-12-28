package web

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

const lyricImportLimit = 2 << 20

var timedLRC = regexp.MustCompile(`^(?:\[\d{1,3}:[0-5]?\d(?:[.:]\d{1,3})?\])+`)

func hasTimedLyrics(raw string) bool {
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSpace(line)
		if stamps := timedLRC.FindString(line); stamps != "" && strings.TrimSpace(line[len(stamps):]) != "" {
			return true
		}
	}
	return false
}

func libraryWrite(c *gin.Context) {
	if !allowSameOriginWrite(c) {
		c.AbortWithStatusJSON(403, gin.H{"error": "需要同源请求"})
		return
	}
	if !requireLocalDownloadAuth(c) {
		c.Abort()
		return
	}
	c.Next()
}

// A warm index omits the original missing-tag flags. Re-read just the edited
// file so a restart or a changed sidecar does not hide fields in the preview.
func evictTrackMetadata(rel string) {
	dir, _ := filepath.Abs(localMusicDownloadDir())
	localMusicMetaCacheMu.Lock()
	delete(localMusicMetaCache, localMusicMetaCacheKey(dir, filepath.ToSlash(filepath.Clean(rel))))
	localMusicMetaCacheMu.Unlock()
}

// Use the server's audio path exclusively, never a client-provided filename.
func libraryTrack(c *gin.Context) (*localMusicTrack, *os.Root) {
	root, err := os.OpenRoot(localMusicDownloadDir())
	if err != nil {
		c.JSON(400, gin.H{"error": "无法打开本地音乐目录"})
		return nil, nil
	}
	id := c.Query("id")
	rel, err := decodeLocalMusicID(id)
	if err == nil && filepath.IsLocal(rel) && isLocalMusicAudioFile(rel) {
		if info, e := root.Stat(rel); e == nil && info.Mode().IsRegular() {
			evictTrackMetadata(rel)
			if track, e := localMusicTrackByID(id); e == nil {
				return track, root
			}
		}
	}
	_ = root.Close()
	c.JSON(404, gin.H{"error": "未找到本地歌曲"})
	return nil, nil
}

func refreshLibraryTrack(c *gin.Context, track *localMusicTrack, warnings []string) {
	evictTrackMetadata(track.RelPath)
	invalidateLocalMusicScanCache()
	next, err := localMusicTrackByID(track.ID)
	if err != nil {
		c.JSON(500, gin.H{"error": "刷新本地歌曲失败"})
		return
	}
	upsertLocalMusicIndexRow(next)
	if next.Name != track.Name || next.Artist != track.Artist {
		_ = core.ForgetDownloadedSong(track.Name, track.Artist, track.RelPath)
		_ = core.SaveDownloadDedupEntry(next.Name, next.Artist, next.RelPath)
	}
	c.JSON(200, gin.H{"track": next, "warning": strings.Join(warnings, " · ")})
}

func writeSidecar(root *os.Root, name string, data []byte, replace bool) error {
	temp := filepath.Join(filepath.Dir(name), ".musicdl-"+rand.Text()+".part")
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, core.DownloadFileMode())
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(temp) }()
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if !replace {
		// Reserve the destination without displacing another import.
		dst, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, core.DownloadFileMode())
		if err != nil {
			return err
		}
		if err = dst.Close(); err != nil {
			_ = root.Remove(name)
			return err
		}
	}
	err = root.Rename(temp, name)
	if err != nil && !replace {
		_ = root.Remove(name)
	}
	return err
}

func importLocalLyrics(c *gin.Context) {
	track, root := libraryTrack(c)
	if track == nil {
		return
	}
	defer func() { _ = root.Close() }()
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, lyricImportLimit+65536)
	header, err := c.FormFile("file")
	if err != nil || header == nil || header.Size > lyricImportLimit {
		c.JSON(400, gin.H{"error": "请选择不超过 2 MB 的 LRC / ELRC 歌词"})
		return
	}
	uploadExt := strings.ToLower(filepath.Ext(header.Filename))
	if uploadExt != ".lrc" && uploadExt != ".elrc" {
		c.JSON(400, gin.H{"error": "请选择不超过 2 MB 的 LRC / ELRC 歌词"})
		return
	}
	f, err := header.Open()
	if err != nil {
		c.JSON(400, gin.H{"error": "无法读取文件"})
		return
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	raw := strings.TrimPrefix(string(data), "\uFEFF")
	if err != nil || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) || !hasTimedLyrics(strings.ReplaceAll(raw, "\r", "\n")) {
		c.JSON(400, gin.H{"error": "需要带有效时间和歌词正文的 UTF-8 LRC"})
		return
	}
	name := core.ReplaceLyricExt(localMusicLyricSidecarFilename(track), uploadExt)
	if existing, _, ok := sidecarCache(nil).find(track.absPath, []string{".elrc", ".lrc"}); ok {
		name = filepath.Join(filepath.Dir(name), filepath.Base(existing))
	}
	err = writeSidecar(root, name, []byte(raw), c.Query("replace") == "1")
	if errors.Is(err, os.ErrExist) {
		c.JSON(409, gin.H{"error": "同名 LRC 已存在，确认替换？"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "歌词写入失败，请检查目录权限"})
		return
	}
	var warnings []string
	if track.Extra["lyric_source"] == "embedded" {
		warnings = append(warnings, "已保存外置歌词，播放器优先使用内嵌歌词")
	}
	refreshLibraryTrack(c, track, warnings)
}

// Sidecar tags are portable across index rebuilds and never rewrite the audio.
type localTags struct{ Title, Artist, Album string }

func (cache sidecarCache) fillTags(track *localMusicTrack) {
	if len(track.Missing) == 0 {
		return
	}
	file, _, ok := cache.find(track.absPath, []string{".musicdl"})
	if !ok {
		return
	}
	f, err := os.Open(file)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	var tags localTags
	if json.NewDecoder(io.LimitReader(f, 65536)).Decode(&tags) != nil {
		return
	}
	fill := func(field string, target *string, value string) {
		if value != "" && slices.Contains(track.Missing, field) {
			*target = value
			track.Missing = removeString(track.Missing, field)
		}
	}
	fill("title", &track.Name, tags.Title)
	fill("artist", &track.Artist, tags.Artist)
	fill("album", &track.Album, tags.Album)
	if track.Album != "" {
		track.Extra["album"] = track.Album
	}
}

type scrapeRequest struct {
	Source, Keyword, SongID string
	Tags, Cover, Lyrics     bool
}

func scrapeLocalTrack(c *gin.Context) {
	track, root := libraryTrack(c)
	if track == nil {
		return
	}
	defer func() { _ = root.Close() }()
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var req scrapeRequest
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Keyword) == "" || len(req.Keyword) > 1024 || isLocalMusicSource(req.Source) {
		c.JSON(400, gin.H{"error": "请选择在线音源并填写关键词"})
		return
	}
	search := switchSearchFuncProvider(req.Source)
	if search == nil {
		c.JSON(400, gin.H{"error": "此音源暂不支持搜索"})
		return
	}
	// Re-resolve the chosen ID so URLs and provider metadata only come from search.
	songs, err := search(req.Keyword)
	if err != nil {
		c.JSON(502, gin.H{"error": "音源搜索失败，请切换音源"})
		return
	}
	matches := []gin.H{}
	for _, song := range songs[:min(len(songs), 12)] {
		if song.ID == "" {
			continue
		}
		if req.SongID == "" {
			matches = append(matches, gin.H{"id": song.ID, "name": song.Name, "artist": song.Artist, "album": song.Album, "duration": song.Duration})
			continue
		}
		if song.ID == req.SongID {
			song.Source = req.Source
			warnings := saveScrapedFiles(root, track, song, req)
			refreshLibraryTrack(c, track, warnings)
			return
		}
	}
	if req.SongID != "" {
		c.JSON(409, gin.H{"error": "候选结果已变化，请重新搜索"})
		return
	}
	c.JSON(200, gin.H{"track": track, "matches": matches})
}

func saveScrapedFiles(root *os.Root, track *localMusicTrack, song model.Song, req scrapeRequest) []string {
	base := strings.TrimSuffix(track.RelPath, filepath.Ext(track.RelPath))
	var warnings []string
	write := func(field, ext string, data []byte) {
		if len(data) == 0 {
			warnings = append(warnings, field+"不可用")
			return
		}
		if err := writeSidecar(root, base+ext, data, false); err != nil {
			warnings = append(warnings, field+"未写入，请检查同名文件及目录权限")
		}
	}
	if req.Tags && len(track.Missing) > 0 {
		tags := localTags{}
		if slices.Contains(track.Missing, "title") {
			tags.Title = song.Name
		}
		if slices.Contains(track.Missing, "artist") {
			tags.Artist = song.Artist
		}
		if slices.Contains(track.Missing, "album") {
			tags.Album = song.Album
		}
		if tags != (localTags{}) {
			data, _ := json.Marshal(tags)
			write("歌曲信息", ".musicdl", data)
		} else {
			warnings = append(warnings, "没有可补充的歌曲信息")
		}
	}
	if req.Cover && track.Cover == "" {
		var data []byte
		mime := ""
		if song.Cover != "" {
			if b, m, e := fetchCoverImage(song.Cover, song.Source); e == nil {
				data, mime = b, m
			}
		}
		write("封面", coverFileExtension(mime), data)
	}
	if req.Lyrics && track.Extra["lyric"] != "true" {
		var lyric string
		settings := core.GetWebSettings()
		if fn := core.GetLyricFunc(song.Source); fn != nil {
			if text, err := fn(&song); err == nil {
				lyric = core.LRCForExport(text, settings.LyricSaveFormat)
			}
		}
		write("歌词", core.LyricExportExt(lyric, settings), []byte(lyric))
	}
	return warnings
}
