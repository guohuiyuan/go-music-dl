package web

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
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
	queueUploadSavedLyricToWebDAV = core.UploadSavedLyricToWebDAV
)

type queueSongRequest struct {
	ID       string `json:"id"`
	Source   string `json:"source"`
	Name     string `json:"name"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Cover    string `json:"cover"`
	Extra    string `json:"extra"`
	Duration int    `json:"duration"`
	Embed    bool   `json:"embed"`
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
			inputs = append(inputs, core.DownloadTaskInput{Song: model.Song{ID: s.ID, Source: s.Source, Name: s.Name, Duration: s.Duration, Artist: s.Artist, Album: s.Album, Cover: s.Cover, Extra: parseSongExtraQuery(s.Extra)}, Directory: taskDirectory, FilenameTemplate: settings.DownloadFilenameTemplate, Embed: s.Embed})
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
		if (err != nil || id == 0) && (c.Param("id") != "all" || c.Param("action") != "sync") {
			c.JSON(400, gin.H{"error": "invalid task id"})
			return
		}
		switch c.Param("action") {
		case "sync":
			err = queue.QueueSync(uint(id))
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
	if input.SyncRetry != nil {
		return retryWebDAV(input.SyncRetry)
	}
	result, err := downloadFromSource(input)
	if err == nil || !canSwitchDownload(err) || !core.GetWebSettings().AutoSwitchInvalidSources {
		return result, err
	}
	original := input.Song
	alternate, _, matchErr := selectSwitchSong(original.Name, original.Artist, original.Source, "", original.Duration, true)
	if matchErr != nil {
		return result, fmt.Errorf("%w（未找到可信的替代音源）", err)
	}
	input.Song = *alternate
	input.Song.Name, input.Song.Artist = original.Name, original.Artist
	if original.Album != "" {
		input.Song.Album = original.Album
	}
	if track := core.DownloadTrackNumber(&original); track != "" && core.DownloadTrackNumber(&input.Song) == "" {
		extra := maps.Clone(input.Song.Extra)
		if extra == nil {
			extra = make(map[string]string, 1)
		}
		extra["track"] = track
		input.Song.Extra = extra
	}
	result, secondErr := downloadFromSource(input)
	result.ActualSource = alternate.Source
	if secondErr != nil {
		return result, fmt.Errorf("%v；换源至 %s 后失败：%w", err, alternate.Source, secondErr)
	}
	return result, nil
}

// Only retry resolution failures. Never repeat local writes or failed WebDAV requests here.
func canSwitchDownload(err error) bool {
	msg := strings.ToLower(err.Error())
	for _, s := range []string{"webdav", "401", "403", "429", "unauthorized", "forbidden", "vip required", "requires cookie", "版权", "登录", "会员", "timeout", "rate limit"} {
		if strings.Contains(msg, s) {
			return false
		}
	}
	return strings.HasPrefix(msg, "audio unavailable from quality ") || strings.Contains(msg, "audio quality") && strings.Contains(msg, "unavailable") || msg == "empty download url" || strings.HasPrefix(msg, "no playable quality") || strings.HasPrefix(msg, "track unavailable")
}

func downloadFromSource(input core.DownloadTaskInput) (core.DownloadTaskResult, error) {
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
			outcome.SyncPending = "audio"
			if result.LyricPath != "" && settings.DownloadLyricsToLocal {
				outcome.SyncPending = "both"
				outcome.SyncLyricExt = filepath.Ext(result.LyricPath)
			}
			outcome.Warning += " WebDAV: " + err.Error()
		} else {
			// 本地 + 云端双写：Path 保留真实本地路径（reveal 可用），云端位置放 RemotePath
			remoteDir := strings.Trim(strings.TrimSpace(settings.WebDAVDir), "/")
			outcome.RemotePath = "WebDAV:" + remoteDir + "/" + result.Filename
			if strings.TrimSpace(result.Lyric) != "" && settings.DownloadLyricsToLocal {
				lrcExt := filepath.Ext(result.LyricPath)
				if lrcExt == "" {
					lrcExt = core.LyricExportExt(core.LRCForExport(result.Lyric, settings.LyricSaveFormat), settings)
				}
				lrcName := core.ReplaceLyricExt(result.Filename, lrcExt)
				if err := queueUploadLyricToWebDAV(settings, lrcName, result.Lyric); err != nil {
					outcome.SyncPending = "lyric"
					outcome.SyncLyricExt = lrcExt
					outcome.Warning += " WebDAV lyric: " + err.Error()
				}
			}
		}
	}
	return outcome, nil
}

// Retry from the original local directory, without contacting the music provider.
func retryWebDAV(task *core.DownloadTask) (core.DownloadTaskResult, error) {
	out := core.DownloadTaskResult{RemotePath: task.RemotePath, SyncPending: task.SyncPending}
	settings := core.GetWebSettings()
	if !core.WebDAVConfigured(settings) {
		return out, fmt.Errorf("请先启用 WebDAV")
	}
	rel, err := filepath.Rel(task.Directory, task.Path)
	if err != nil || !filepath.IsLocal(rel) || !isLocalMusicAudioFile(rel) {
		return out, fmt.Errorf("原始文件路径无效")
	}
	root, err := os.OpenRoot(task.Directory)
	if err != nil {
		return out, err
	}
	defer func() { _ = root.Close() }()
	if task.SyncPending != "lyric" {
		data, err := root.ReadFile(rel)
		if err != nil {
			return out, fmt.Errorf("原始音频不可读：%w", err)
		}
		if err = queueUploadSongToWebDAV(settings, rel, data); err != nil {
			return out, err
		}
	}
	out.RemotePath = "WebDAV:" + path.Join(settings.WebDAVDir, filepath.ToSlash(rel))
	if task.SyncPending != "audio" {
		out.SyncPending = "lyric"
		ext := task.SyncLyricExt
		if ext != "" && ext != "."+core.LyricExtLRC && ext != "."+core.LyricExtELRC {
			return out, fmt.Errorf("原始歌词扩展名无效")
		}
		name := core.ReplaceLyricExt(rel, ext)
		data, err := root.ReadFile(name)
		// Only legacy tasks lack the original extension. Never substitute a stale sidecar.
		if ext == "" && errors.Is(err, os.ErrNotExist) {
			name = core.ReplaceLyricExt(rel, core.LyricExtELRC)
			data, err = root.ReadFile(name)
		}
		if err != nil {
			return out, fmt.Errorf("原始歌词不可读：%w", err)
		}
		if err = queueUploadSavedLyricToWebDAV(settings, name, data); err != nil {
			return out, err
		}
	}
	out.SyncPending = ""
	return out, nil
}
