package core

import (
	"bytes"
	"encoding/xml"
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

var (
	webDAVHTTPClient          = &http.Client{Timeout: webDAVUploadTimeout}
	ErrWebDAVFilenameConflict = errors.New("webdav filename conflict")
)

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

// UploadLyricToWebDAV formats provider lyrics for a new WebDAV download.
func UploadLyricToWebDAV(settings WebSettings, filename string, lyric string) error {
	content := LRCForExport(lyric, settings.LyricSaveFormat)
	if content == "" {
		content = lyric
	}
	return UploadSavedLyricToWebDAV(settings, filename, []byte(content))
}

// UploadSavedLyricToWebDAV retries a saved file without reformatting it if
// the user changed the lyric setting after the original download.
func UploadSavedLyricToWebDAV(settings WebSettings, filename string, data []byte) error {
	return uploadBytesToWebDAV(settings, filename, data)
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
	if settings.WebDAVDirectOnly {
		// The listing can be stale when two direct downloads finish together.
		req.Header.Set("If-None-Match", "*")
	}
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

	if settings.WebDAVDirectOnly && resp.StatusCode == http.StatusPreconditionFailed {
		return fmt.Errorf("%w: %s", ErrWebDAVFilenameConflict, filename)
	}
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

func DownloadSongToWebDAVOnly(song *model.Song, withCover, withLyrics bool, filenameTemplate string) (*DownloadedSong, error) {
	settings := GetWebSettings()
	if !WebDAVConfigured(settings) {
		return nil, errors.New("webdav not configured")
	}
	// 云端去重探测：按常见扩展名逐个用完整模板构造文件名（模板含 {ext} 时
	// 必须把扩展名传进 BuildDownloadFilename，否则会拼出 "xx..flac" 双点文件名）。
	// 优先用一次 PROPFIND Depth:1 拉取目标目录文件清单（把每首歌最多 7 次 HEAD
	// 降为同目录内 1 次请求；直传无跨任务缓存，同目录每首歌仍各发 1 次 PROPFIND），
	// 服务器不支持 PROPFIND 时回落逐个 HEAD。
	probeName := ""
	probeWarning := ""
	probeExts := []string{"flac", "mp3", "m4a", "wav", "ogg", "wma", "aac"}
	probeCandidates := make([]string, 0, len(probeExts))
	usedFallback := false
	for _, ext := range probeExts {
		probe, fallback := buildDownloadFilenameWithFallback(song, ext, filenameTemplate)
		if strings.TrimSpace(probe) != "" {
			probeCandidates = append(probeCandidates, probe)
			if fallback {
				usedFallback = true
			}
		}
	}
	if len(probeCandidates) > 0 {
		probeName, probeWarning = probeWebDAVExistingFile(settings, probeCandidates)
	}
	if probeName != "" {
		// Either track may have used the fallback. An album-only template
		// cannot identify a track, even when this particular album is nonempty.
		tmpl := strings.TrimSpace(filenameTemplate)
		if tmpl == "" {
			tmpl = DefaultDownloadFilenameTemplate
		}
		hasTitle := strings.Contains(tmpl, "{name}") && strings.TrimSpace(song.Name) != ""
		hasID := strings.Contains(tmpl, "{id}") && strings.TrimSpace(song.ID) != ""
		if usedFallback || (!hasTitle && !hasID) {
			conflictErr := fmt.Errorf("%w: cannot identify the track at %s, use {name} or {id} in the filename template", ErrWebDAVFilenameConflict, probeName)
			_ = SaveDownloadRecordWithoutDedup(song.Name, song.Artist, song.Source, DownloadStatusFailed, conflictErr.Error())
			return nil, conflictErr
		}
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
		exported := LRCForExport(result.Lyric, settings.LyricSaveFormat)
		lrcExt := LyricExportExt(exported, settings)
		lrcName := strings.TrimSuffix(result.Filename, path.Ext(result.Filename)) + lrcExt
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

// probeWebDAVExistingFile 在 probeCandidates（完整远程文件名，可含子目录）里查找
// 云端已存在的文件。优先用每个候选文件所在目录一次 PROPFIND Depth:1 拿到整个目录
// 的文件清单，避免大批量下载时每首歌串行发多次 HEAD；PROPFIND 失败时回落逐个 HEAD。
// 返回命中的文件名与探测失败警告（空字符串表示探测正常）。
func probeWebDAVExistingFile(settings WebSettings, probeCandidates []string) (string, string) {
	type dirCacheEntry struct {
		files map[string]bool
		err   error
	}
	dirCache := map[string]*dirCacheEntry{}
	listDir := func(dir string) (map[string]bool, error) {
		if entry, ok := dirCache[dir]; ok {
			return entry.files, entry.err
		}
		files, err := webDAVListDir(settings, dir)
		dirCache[dir] = &dirCacheEntry{files: files, err: err}
		return files, err
	}

	// 先走 PROPFIND：首个目录就失败时无法判断服务器是否支持 PROPFIND，
	// 整体回落逐个 HEAD；中途某目录失败（前面已成功过）则该目录候选跳过，
	// 其余目录仍用清单判定。所有目录清单均成功且未命中时返回未找到。
	anyListingOK := false
	for _, candidate := range probeCandidates {
		dir := path.Dir(strings.Trim(webDAVDisplayRelativePath(settings, candidate), "/"))
		files, err := listDir(dir)
		if err != nil {
			if !anyListingOK {
				// PROPFIND 不可用：全部候选回落 HEAD 探测。
				for _, fallback := range probeCandidates {
					exists, headErr := webDAVFileExists(settings, fallback)
					if headErr != nil {
						return "", "WebDAV 去重探测失败: " + headErr.Error()
					}
					if exists {
						return fallback, ""
					}
				}
				return "", ""
			}
			continue
		}
		anyListingOK = true
		if files[filepath.Base(candidate)] {
			return candidate, ""
		}
	}
	if !anyListingOK {
		return "", "WebDAV 去重探测失败: 目录列表不可用"
	}
	return "", ""
}

// webDAVDisplayRelativePath 返回文件名在 WebDAV 根（含配置的远端子目录）内的展示
// 相对路径，仅用于把候选文件拆成「目录 + 文件名」两部分；出错时退化为纯文件名。
func webDAVDisplayRelativePath(settings WebSettings, filename string) string {
	rel, err := webDAVRemoteRelativePath(settings, filename)
	if err != nil {
		return path.Base(filename)
	}
	return rel
}

// webDAVListDir 用 PROPFIND Depth:1 列出远端目录内的文件名（不含子目录）。
func webDAVListDir(settings WebSettings, dir string) (map[string]bool, error) {
	base, err := parseWebDAVBaseURL(settings.WebDAVURL)
	if err != nil {
		return nil, err
	}
	target := *base
	target.Path = strings.TrimRight(base.Path, "/")
	if strings.TrimSpace(dir) != "" && dir != "." {
		target.Path = strings.TrimRight(base.Path, "/") + "/" + dir
	}
	target.RawQuery = ""
	target.Fragment = ""
	target.Path += "/"

	req, err := http.NewRequest("PROPFIND", target.String(), strings.NewReader(`<?xml version="1.0" encoding="utf-8"?><D:propfind xmlns:D="DAV:"><D:prop><D:resourcetype/></D:prop></D:propfind>`))
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(settings.WebDAVUsername, settings.WebDAVPassword)
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml")

	resp, err := webDAVHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		// 远端目录尚不存在（首次用 {artist}/{album} 等子目录模板下载时很常见），
		// 视为空目录：跳过 PROPFIND 清单解析，也避免回落串行发 7 个扩展名的 HEAD。
		_, _ = io.Copy(io.Discard, resp.Body)
		return map[string]bool{}, nil
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("webdav propfind %s: status %s", dir, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return parseWebDAVPropfindFiles(body)
}

// parseWebDAVPropfindFiles 从 PROPFIND 多状态 XML 中提取非集合（文件）条目名。
// 仅做宽松解析，标签前缀（D:/d:/无前缀）与命名空间声明差异都能容忍。
func parseWebDAVPropfindFiles(body []byte) (map[string]bool, error) {
	type resourceType struct {
		Collection []struct{} `xml:"collection"`
	}
	type davResponse struct {
		Href string `xml:"href"`
		// 单个 response 可含多个 propstat（如 200 带 collection、404 为空），
		// 直接映射单值会被后者覆盖导致目录被当文件；聚合所有 propstat 判断。
		ResourceTypes []resourceType `xml:"propstat>prop>resourcetype"`
	}
	var payload struct {
		Responses []davResponse `xml:"response"`
	}
	if err := xml.Unmarshal(body, &payload); err != nil {
		// 解析失败必须返回错误，让调用方回落 HEAD 逐个探测；
		// 返回空清单会被误判为「目录存在且为空」，导致静默重复上传。
		return nil, err
	}
	files := map[string]bool{}
	for _, node := range payload.Responses {
		// 任一 propstat 带 <collection/> 即目录条目，跳过。
		isDir := false
		for _, rt := range node.ResourceTypes {
			if len(rt.Collection) > 0 {
				isDir = true
				break
			}
		}
		if isDir {
			continue
		}
		rawHref := strings.TrimSpace(node.Href)
		if rawHref == "" {
			continue
		}
		// href 可能是完整 URL 或带查询串：先取 URL Path 再取基名。
		hrefPath := rawHref
		parsed := false
		if u, err := url.Parse(rawHref); err == nil && u.Path != "" {
			hrefPath = u.Path
			parsed = true
		}
		name := path.Base(strings.Trim(hrefPath, "/"))
		if name == "" || name == "." {
			continue
		}
		if !parsed {
			if decoded, err := url.PathUnescape(name); err == nil {
				name = decoded
			}
		}
		files[name] = true
	}
	return files, nil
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
