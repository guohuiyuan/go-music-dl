package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

type downloadContainerRequest struct {
	PlaylistName string `json:"playlist_name"`
	RequestID    string `json:"request_id"`
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	Source       string `json:"source"`
	Link         string `json:"link"`
	Creator      string `json:"creator"`
	Embed        bool   `json:"embed"`
}

const maxSkippedDownloadSongLabels = 5

func downloadSongLabel(song model.Song) string {
	name := strings.TrimSpace(song.Name)
	if name == "" {
		name = "未知歌曲"
	}
	artist := strings.TrimSpace(song.Artist)
	if artist == "" {
		return name
	}
	return name + " - " + artist
}

func loadDownloadContainerSongs(req downloadContainerRequest) ([]model.Song, string, error) {
	var collection *Collection
	switch req.Kind {
	case "collection":
		id, err := strconv.ParseUint(req.ID, 10, 32)
		if err != nil || id == 0 {
			return nil, "", fmt.Errorf("无效的本地歌单 ID")
		}
		collection, err = loadCollection(req.ID)
		if err != nil {
			return nil, "", fmt.Errorf("本地歌单不存在")
		}
	case collectionContentPlaylist, collectionContentAlbum:
		source := strings.TrimSpace(req.Source)
		if source == "" || isLocalMusicSource(source) || strings.TrimSpace(req.ID) == "" {
			return nil, "", fmt.Errorf("缺少平台或歌单/专辑 ID")
		}
		collection = &Collection{
			Kind:        collectionKindImported,
			ContentType: req.Kind,
			Source:      source,
			ExternalID:  req.ID,
			Link:        req.Link,
			Creator:     strings.TrimSpace(req.Creator),
		}
	default:
		return nil, "", fmt.Errorf("不支持的下载类型")
	}
	songs, err := loadCollectionSongs(collection)
	return songs, collection.normalizedContentType(), err
}

func registerDownloadContainerRoute(api *gin.RouterGroup, queue *core.DownloadQueue) {
	api.POST("/api/playback/container", func(c *gin.Context) {
		if !allowSameOriginWrite(c) {
			c.JSON(403, gin.H{"error": "forbidden"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var req downloadContainerRequest
		if c.ShouldBindJSON(&req) != nil {
			c.JSON(400, gin.H{"error": "无效歌单"})
			return
		}
		songs, _, err := loadDownloadContainerSongs(req)
		if err != nil || len(songs) > 20000 {
			c.JSON(400, gin.H{"error": "读取完整歌单失败或超过 20000 首"})
			return
		}
		rows := make([]gin.H, 0, len(songs))
		for _, s := range songs {
			if s.ID != "" && s.Source != "" {
				rows = append(rows, gin.H{"id": s.ID, "name": s.Name, "artist": s.Artist, "source": s.Source, "album": s.Album, "duration": s.Duration, "cover": s.Cover, "extra": s.Extra})
			}
		}
		c.JSON(200, gin.H{"songs": rows})
	})
	api.POST("/api/downloads/queue/container", func(c *gin.Context) {
		if !allowSameOriginWrite(c) {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		if !requireLocalDownloadAuth(c) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var req downloadContainerRequest
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.RequestID) == "" || len(req.RequestID) > 128 {
			c.JSON(400, gin.H{"error": "无效的下载请求"})
			return
		}
		settings := core.GetWebSettings()
		songs, contentType, err := loadDownloadContainerSongs(req)
		if err != nil {
			c.JSON(400, gin.H{"error": "获取完整曲目失败：" + err.Error()})
			return
		}
		if len(songs) == 0 {
			c.JSON(400, gin.H{"error": "歌单或专辑中没有可下载的歌曲"})
			return
		}
		if len(songs) > 20000 {
			c.JSON(400, gin.H{"error": "曲目超过 20000 首，请拆分歌单后下载；本次未加入队列"})
			return
		}
		// input.Directory 始终保存真实本地目录：直传模式不把 "WebDAV:..." 伪路径
		// 写进任务字段，避免失败/取消后关闭直传再重试时把伪路径当本地目录
		//（Windows 含 ":" 直接 MkdirAll 失败，POSIX 会创建字面 "WebDAV:.../" 目录）。
		// 等待/下载中的展示目录由前端按 webSettings.webdavDirectOnly 处理。
		taskDirectory := core.DownloadDirOrDefault(settings.DownloadDir)
		inputs := make([]core.DownloadTaskInput, 0, len(songs))
		var export *core.DownloadTaskInput
		exportEnabled := contentType != collectionContentAlbum || settings.GenerateAlbumM3U8
		directOnly := settings.WebDAVDirectOnly && core.WebDAVConfigured(settings)
		if name := strings.TrimSpace(req.PlaylistName); name != "" && exportEnabled && !directOnly {
			export = &core.DownloadTaskInput{Directory: taskDirectory, Song: model.Song{Name: name}}
		}
		local := 0
		skippedInvalid := 0
		skippedSongs := make([]string, 0, maxSkippedDownloadSongLabels)
		for _, song := range songs {
			if isLocalMusicSource(song.Source) {
				local++
				if export != nil {
					if rel, err := decodeLocalMusicID(song.ID); err == nil && isLocalMusicAudioFile(rel) {
						export.Playlist = append(export.Playlist, core.PlaylistEntry{Local: rel})
					}
				}
				continue
			}
			if strings.TrimSpace(song.ID) == "" || strings.TrimSpace(song.Source) == "" {
				skippedInvalid++
				if len(skippedSongs) < maxSkippedDownloadSongLabels {
					skippedSongs = append(skippedSongs, downloadSongLabel(song))
				}
				continue
			}
			if export != nil {
				export.Playlist = append(export.Playlist, core.PlaylistEntry{Index: len(inputs)})
			}
			inputs = append(inputs, core.DownloadTaskInput{Song: song, Directory: taskDirectory, FilenameTemplate: settings.DownloadFilenameTemplate, Embed: req.Embed})
		}
		if len(inputs) == 0 && (export == nil || len(export.Playlist) == 0) {
			if skippedInvalid > 0 {
				message := fmt.Sprintf("没有可加入下载队列的歌曲，已跳过 %d 首缺少歌曲 ID 或音源的歌曲", skippedInvalid)
				if len(skippedSongs) > 0 {
					message += "：" + strings.Join(skippedSongs, "、")
					if skippedInvalid > len(skippedSongs) {
						message += "等"
					}
				}
				c.JSON(400, gin.H{"error": message, "skipped_invalid": skippedInvalid, "skipped_songs": skippedSongs})
				return
			}
			c.JSON(400, gin.H{"error": "歌单中均为已有本地音乐，无需重复下载"})
			return
		}
		added, err := queue.EnqueuePlaylist(req.RequestID, inputs, export)
		if err != nil {
			c.JSON(500, gin.H{"error": "加入队列失败：" + err.Error()})
			return
		}
		c.JSON(http.StatusAccepted, gin.H{
			"playlist":        export != nil,
			"added":           added,
			"existing":        len(inputs) - added,
			"total":           len(songs),
			"skipped_local":   local,
			"skipped_invalid": skippedInvalid,
			"skipped_songs":   skippedSongs,
		})
	})
}
