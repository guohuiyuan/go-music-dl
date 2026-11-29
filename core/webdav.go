package core

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/guohuiyuan/music-lib/model"
)

const (
	DefaultWebDAVDir     = "music-dl"
	webDAVUploadTimeout  = 5 * time.Minute
	webDAVErrorBodyLimit = 4096
)

var webDAVHTTPClient = &http.Client{Timeout: webDAVUploadTimeout}

// WebDAVConfigured reports whether WebDAV should be used for downloads.
func WebDAVConfigured(settings WebSettings) bool {
	return settings.WebDAVEnabled && strings.TrimSpace(settings.WebDAVURL) != ""
}

// UploadSongToWebDAV uploads a downloaded song using the configured WebDAV
// server. The remote file keeps the same relative layout as the local download.
func UploadSongToWebDAV(settings WebSettings, filename string, data []byte) error {
	if len(data) == 0 {
		return errors.New("empty webdav upload data")
	}
	if strings.TrimSpace(filename) == "" {
		return errors.New("empty webdav upload filename")
	}
	return uploadBytesToWebDAV(settings, filename, data)
}

// UploadLyricToWebDAV uploads a standardized .lrc sidecar alongside the audio.
func UploadLyricToWebDAV(settings WebSettings, filename string, lyric string) error {
	content := StandardLRCForExport(lyric)
	if content == "" {
		content = lyric
	}
	return uploadBytesToWebDAV(settings, filename, []byte(content))
}

func uploadBytesToWebDAV(settings WebSettings, filename string, data []byte) error {
	if !WebDAVConfigured(settings) {
		return nil
	}

	base, err := parseWebDAVBaseURL(settings.WebDAVURL)
	if err != nil {
		return err
	}

	remoteRel, err := webDAVRemoteRelativePath(settings, filename)
	if err != nil {
		return err
	}

	if err := ensureWebDAVDirectories(webDAVHTTPClient, base, settings, remoteRel); err != nil {
		return err
	}

	target := *base
	target.Path = strings.TrimRight(base.Path, "/") + "/" + remoteRel
	target.RawQuery = ""
	target.Fragment = ""

	req, err := http.NewRequest(http.MethodPut, target.String(), bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("build webdav request: %w", err)
	}
	req.SetBasicAuth(settings.WebDAVUsername, settings.WebDAVPassword)
	if ext := strings.TrimPrefix(path.Ext(filename), "."); ext != "" {
		if mime := AudioMimeByExt(ext); mime != "" {
			req.Header.Set("Content-Type", mime)
		}
	}

	resp, err := webDAVHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("upload to webdav: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, webDAVErrorBodyLimit))
		message := strings.TrimSpace(string(body))
		if message == "" {
			message = resp.Status
		}
		return fmt.Errorf("upload to webdav failed: %s", message)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func DownloadSongToWebDAVOnly(song *model.Song, withCover, withLyrics bool, filenameTemplate string, dedupSet DownloadDedupIndex) (*DownloadedSong, error) {
	settings := GetWebSettings()
	if !WebDAVConfigured(settings) {
		return nil, errors.New("webdav not configured")
	}
	_ = dedupSet // 直传模式不走本地文件去重索引，避免污染本地 RelPath 记录
	// 云端去重探测：按常见扩展名逐个用完整模板构造文件名（模板含 {ext} 时
	// 必须把扩展名传进 BuildDownloadFilename，否则会拼出 "xx..flac" 双点文件名）。
	probeName := ""
	probeWarning := ""
	for _, ext := range []string{"flac", "mp3", "m4a", "wav", "ogg", "wma", "aac"} {
		probe := BuildDownloadFilename(song, ext, filenameTemplate)
		if strings.TrimSpace(probe) == "" {
			continue
		}
		exists, err := webDAVFileExists(settings, probe)
		if err != nil {
			// 探测失败（认证/网络等）：跳过去重并附警告，避免静默重复上传
			probeWarning = "WebDAV 去重探测失败: " + err.Error()
			break
		}
		if exists {
			probeName = probe
			break
		}
	}
	if probeName != "" {
		// 只写展示用的下载历史，不写本地文件去重表（云端记录没有本地 RelPath，
		// 写入会覆盖用户本地文件的真实路径，导致切回本地模式后被误判已下载）。
		_ = SaveDownloadRecordWithoutDedup(song.Name, song.Artist, song.Source, DownloadStatusSkipped, "")
		return &DownloadedSong{Skipped: true, Filename: probeName, Warning: "WebDAV 云端已存在 " + probeName + "，跳过；如需重传请先删除云端同名文件"}, nil
	}
	// 抓取歌词与否取决于「内嵌」或「保存 LRC sidecar」任一开启；
	// 是否内嵌仍由 withLyrics 单独控制（与 saveSongToFileWithTemplate 语义一致）。
	result, err := downloadSongDataWithTemplate(song, withCover, withLyrics || settings.DownloadLyricsToLocal, withLyrics, filenameTemplate)
	if err != nil {
		_ = SaveDownloadRecordWithoutDedup(song.Name, song.Artist, song.Source, DownloadStatusFailed, err.Error())
		return nil, err
	}
	if err := UploadSongToWebDAV(settings, result.Filename, result.Data); err != nil {
		_ = SaveDownloadRecordWithoutDedup(song.Name, song.Artist, song.Source, DownloadStatusFailed, "webdav: "+err.Error())
		return result, err
	}
	if strings.TrimSpace(result.Lyric) != "" && settings.DownloadLyricsToLocal {
		lrcName := strings.TrimSuffix(result.Filename, path.Ext(result.Filename)) + ".lrc"
		if lrcErr := UploadLyricToWebDAV(settings, lrcName, result.Lyric); lrcErr != nil {
			result.Warning = strings.TrimSpace(result.Warning + " WebDAV lyric: " + lrcErr.Error())
		}
	}
	result.Warning = strings.TrimSpace(probeWarning + " " + result.Warning)
	_ = SaveDownloadRecordWithoutDedup(song.Name, song.Artist, song.Source, DownloadStatusSuccess, "")
	result.SavedPath = ""
	return result, nil
}

// webDAVFileExists probes the remote WebDAV server for an existing file.
// Returns an error when the probe itself fails (auth, network, unexpected status),
// so callers can distinguish "not exists" from "cannot tell".
func webDAVFileExists(settings WebSettings, filename string) (bool, error) {
	base, err := parseWebDAVBaseURL(settings.WebDAVURL)
	if err != nil {
		return false, err
	}
	rel, err := webDAVRemoteRelativePath(settings, filename)
	if err != nil {
		return false, err
	}
	target := *base
	target.Path = strings.TrimRight(base.Path, "/") + "/" + rel
	target.RawQuery = ""
	target.Fragment = ""

	req, err := http.NewRequest(http.MethodHead, target.String(), nil)
	if err != nil {
		return false, err
	}
	req.SetBasicAuth(settings.WebDAVUsername, settings.WebDAVPassword)
	resp, err := webDAVHTTPClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	switch {
	case resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices:
		return true, nil
	case resp.StatusCode == http.StatusNotFound:
		// 405 说明服务器禁用了 HEAD 方法，视为探测失败而不是"文件不存在"，
		// 否则会静默重复上传（与去重探测失败的兜底语义保持一致）。
		return false, nil
	default:
		return false, fmt.Errorf("webdav probe %s: status %s", filename, resp.Status)
	}
}

func parseWebDAVBaseURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	base, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid webdav url: %w", err)
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return nil, errors.New("webdav url must start with http:// or https://")
	}
	if base.Host == "" {
		return nil, errors.New("webdav url is missing host")
	}
	base.Path = strings.TrimRight(base.Path, "/")
	return base, nil
}

func webDAVRemoteRelativePath(settings WebSettings, filename string) (string, error) {
	rel := filepath.ToSlash(sanitizeDownloadRelativePath(filename))
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return "", errors.New("webdav upload path is empty")
	}

	dir := strings.Trim(strings.TrimSpace(settings.WebDAVDir), "/")
	if dir != "" {
		rel = path.Join(dir, rel)
	}
	if strings.Trim(rel, "/") == "" {
		return "", errors.New("webdav upload path is empty")
	}
	return rel, nil
}

func ensureWebDAVDirectories(client *http.Client, base *url.URL, settings WebSettings, remoteRel string) error {
	parts := strings.Split(remoteRel, "/")
	if len(parts) <= 1 {
		return nil
	}

	current := base.Path
	for _, part := range parts[:len(parts)-1] {
		if strings.TrimSpace(part) == "" {
			continue
		}
		current = strings.TrimRight(current, "/") + "/" + part
		target := *base
		target.Path = current + "/"
		target.RawQuery = ""
		target.Fragment = ""

		req, err := http.NewRequest("MKCOL", target.String(), nil)
		if err != nil {
			return fmt.Errorf("build webdav directory request: %w", err)
		}
		req.SetBasicAuth(settings.WebDAVUsername, settings.WebDAVPassword)

		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("create webdav directory %s: %w", part, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		switch resp.StatusCode {
		case http.StatusOK, http.StatusCreated, http.StatusNoContent, http.StatusMethodNotAllowed:
			continue
		default:
			return fmt.Errorf("create webdav directory %s: status %s", part, resp.Status)
		}
	}
	return nil
}
