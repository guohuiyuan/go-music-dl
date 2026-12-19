package web

import (
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

// These seams keep the queue path contract testable without downloading from a
// real music source. Production values are the core implementations.
var (
	queueDownloadSongToWebDAVOnly = core.DownloadSongToWebDAVOnly
	queueDownloadWithDedupCheck   = core.DownloadWithDedupCheckWithTemplate
	queueUploadSongToWebDAV       = core.UploadSongToWebDAV
	queueUploadLyricToWebDAV      = core.UploadLyricToWebDAV
)

type queueSongRequest struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Name   string `json:"name"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	Cover  string `json:"cover"`
	Extra  string `json:"extra"`
	Embed  bool   `json:"embed"`
}

func RegisterDownloadQueueRoutes(api *gin.RouterGroup, queue *core.DownloadQueue) {
	registerDownloadContainerRoute(api, queue)
	api.GET("/api/downloads/queue", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		if page < 1 {
			page = 1
		}
		tasks, total, counts, err := queue.List(page, 50, c.Query("status"))
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"tasks": tasks, "total": total, "counts": counts, "page": page, "total_pages": (total + 49) / 50})
	})
	api.POST("/api/downloads/queue", func(c *gin.Context) {
		if !allowSameOriginWrite(c) {
			c.JSON(403, gin.H{"error": "forbidden"})
			return
		}
		if !requireLocalDownloadAuth(c) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<20)
		var req struct {
			RequestID string             `json:"request_id"`
			Songs     []queueSongRequest `json:"songs"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || len(req.Songs) == 0 || len(req.Songs) > 2000 || strings.TrimSpace(req.RequestID) == "" || len(req.RequestID) > 128 {
			c.JSON(400, gin.H{"error": "无效的下载批次（每次最多 2000 首）"})
			return
		}
		settings := core.GetWebSettings()
		// input.Directory 始终保存真实本地目录：直传不写 "WebDAV:..." 伪路径，
		// 避免切回本地模式重试时把伪路径当本地目录（见 review round2 #1）。
		// 等待/下载中的展示目录由前端按 webSettings.webdavDirectOnly 处理。
		taskDirectory := core.DownloadDirOrDefault(settings.DownloadDir)
		inputs := make([]core.DownloadTaskInput, 0, len(req.Songs))
		for _, s := range req.Songs {
			if strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.Source) == "" || isLocalMusicSource(s.Source) {
				c.JSON(400, gin.H{"error": "歌曲缺少 ID 或音源，或属于本地音乐"})
				return
			}
			inputs = append(inputs, core.DownloadTaskInput{Song: model.Song{ID: s.ID, Source: s.Source, Name: s.Name, Artist: s.Artist, Album: s.Album, Cover: s.Cover, Extra: parseSongExtraQuery(s.Extra)}, Directory: taskDirectory, FilenameTemplate: settings.DownloadFilenameTemplate, Embed: s.Embed})
		}
		added, err := queue.Enqueue(req.RequestID, inputs)
		if err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"added": added, "existing": len(inputs) - added})
	})
	api.DELETE("/api/downloads/queue", func(c *gin.Context) {
		if !allowSameOriginWrite(c) {
			c.JSON(403, gin.H{"error": "forbidden"})
			return
		}
		if !requireLocalDownloadAuth(c) {
			return
		}
		if err := queue.Clear(); err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})
	api.DELETE("/api/downloads/queue/:id", func(c *gin.Context) {
		if !allowSameOriginWrite(c) {
			c.JSON(403, gin.H{"error": "forbidden"})
			return
		}
		if !requireLocalDownloadAuth(c) {
			return
		}
		id, err := strconv.ParseUint(c.Param("id"), 10, 32)
		if err != nil || id == 0 {
			c.JSON(400, gin.H{"error": "invalid task id"})
			return
		}
		if err := queue.Remove(uint(id)); err != nil {
			c.JSON(409, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})

	api.POST("/api/downloads/queue/:id/:action", func(c *gin.Context) {
		if !allowSameOriginWrite(c) {
			c.JSON(403, gin.H{"error": "forbidden"})
			return
		}
		if !requireLocalDownloadAuth(c) {
			return
		}
		id, err := strconv.ParseUint(c.Param("id"), 10, 32)
		if err != nil {
			c.JSON(400, gin.H{"error": "invalid task id"})
			return
		}
		switch c.Param("action") {
		case "retry":
			err = queue.Retry(uint(id))
		case "cancel":
			err = queue.Cancel(uint(id))
		case "reveal":
			revealQueuedDownloadFile(c, queue, uint(id))
			return
		default:
			c.Status(404)
			return
		}
		if err != nil {
			c.JSON(409, gin.H{"error": err.Error()})
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})
}

func processQueuedDownload(input core.DownloadTaskInput) (core.DownloadTaskResult, error) {
	input.Directory = core.DownloadDirOrDefault(input.Directory)
	song := input.Song
	settings := core.GetWebSettings()
	if core.WebDAVConfigured(settings) && settings.WebDAVDirectOnly {
		// WebDAV 直传模式：音频在内存中下载后直接 PUT 到 WebDAV，不落本地磁盘。
		// Path 保持为空（没有本地文件可供 reveal），云端位置放在 RemotePath。
		result, err := queueDownloadSongToWebDAVOnly(&song, input.Embed, input.Embed, input.FilenameTemplate)
		if err != nil {
			return core.DownloadTaskResult{}, err
		}
		remoteDir := strings.Trim(strings.TrimSpace(settings.WebDAVDir), "/")
		remoteDisplay := "WebDAV:" + remoteDir + "/" + result.Filename
		if result.Skipped {
			return core.DownloadTaskResult{Status: core.DownloadStatusSkipped, RemotePath: remoteDisplay, Warning: result.Warning}, nil
		}
		return core.DownloadTaskResult{Status: core.DownloadStatusSuccess, RemotePath: remoteDisplay, Warning: strings.TrimSpace(result.Warning)}, nil
	}
	index, err := core.LoadDownloadDedupKeys([]string{core.SongKey(&song)})
	if err != nil {
		return core.DownloadTaskResult{}, err
	}
	resolveLegacyDedupForSong(index, &song)
	result, err := queueDownloadWithDedupCheck(&song, input.Directory, input.Embed, input.Embed, input.FilenameTemplate, index)
	if err != nil {
		return core.DownloadTaskResult{}, err
	}
	outcome := core.DownloadTaskResult{Status: core.DownloadStatusSuccess, Path: result.SavedPath, Warning: result.Warning}
	if result.Skipped {
		outcome.Status = core.DownloadStatusSkipped
		return outcome, nil
	}
	indexSavedLocalMusicFile(result, input.Directory)
	if core.WebDAVConfigured(settings) {
		if err := queueUploadSongToWebDAV(settings, result.Filename, result.Data); err != nil {
			outcome.Warning += " WebDAV: " + err.Error()
		} else {
			// 本地 + 云端双写：Path 保留真实本地路径（reveal 可用），云端位置放 RemotePath
			remoteDir := strings.Trim(strings.TrimSpace(settings.WebDAVDir), "/")
			outcome.RemotePath = "WebDAV:" + remoteDir + "/" + result.Filename
			if strings.TrimSpace(result.Lyric) != "" && settings.DownloadLyricsToLocal {
				lrcName := strings.TrimSuffix(result.Filename, path.Ext(result.Filename)) + ".lrc"
				if err := queueUploadLyricToWebDAV(settings, lrcName, result.Lyric); err != nil {
					outcome.Warning += " WebDAV lyric: " + err.Error()
				}
			}
		}
	}
	return outcome, nil
}
