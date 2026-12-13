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

var webDAVHTTPClient = &http.Client{Timeout: webDAVUploadTimeout}

// WebDAVConfigured reports whether WebDAV should be used for downloads.
// 多目标配置下任意一个启用目标存在即视为已配置；旧单目标字段为空时行为不变。
func WebDAVConfigured(settings WebSettings) bool {
	return len(WebDAVEnabledTargets(settings)) > 0
}

// UploadSongToWebDAV uploads a downloaded song to every enabled WebDAV target
// (the legacy single-target fields are used when no explicit targets exist).
// The remote file keeps the same relative layout as the local download.
// 保留旧签名：兼容原有调用方，失败时返回聚合后的错误。
func UploadSongToWebDAV(settings WebSettings, filename string, data []byte) error {
	if len(data) == 0 {
		return errors.New("empty webdav upload data")
	}
	if strings.TrimSpace(filename) == "" {
		return errors.New("empty webdav upload filename")
	}
	return UploadSongToWebDAVTargets(settings, filename, data).Error()
}

// UploadLyricToWebDAV uploads a standardized .lrc sidecar alongside the audio
// to every enabled WebDAV target.
func UploadLyricToWebDAV(settings WebSettings, filename string, lyric string) error {
	return UploadLyricToWebDAVTargets(settings, filename, lyric).Error()
}

// uploadBytesToTarget PUTs one file to a single WebDAV target.
func uploadBytesToTarget(target WebDAVTarget, filename string, data []byte) error {
	if strings.TrimSpace(target.URL) == "" {
		return nil
	}

	base, err := parseWebDAVBaseURL(target.URL)
	if err != nil {
		return err
	}

	remoteRel, err := webDAVRemoteRelativePath(target, filename)
	if err != nil {
		return err
	}

	if err := ensureWebDAVDirectories(webDAVHTTPClient, base, target, remoteRel); err != nil {
		return err
	}

	dest := *base
	dest.Path = strings.TrimRight(base.Path, "/") + "/" + remoteRel
	dest.RawQuery = ""
	dest.Fragment = ""

	req, err := http.NewRequest(http.MethodPut, dest.String(), bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("build webdav request: %w", err)
	}
	req.SetBasicAuth(target.Username, target.Password)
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

func DownloadSongToWebDAVOnly(song *model.Song, withCover, withLyrics bool, filenameTemplate string) (*DownloadedSong, error) {
	settings := GetWebSettings()
	targets := WebDAVEnabledTargets(settings)
	if len(targets) == 0 {
		return nil, errors.New("webdav not configured")
	}
	// 多目标时云端去重探测只针对第一个启用目标：逐目标 PROPFIND 会成倍放大请求，
	// 而「主目标已有该文件」就足以判定为已下载（与旧单目标语义一致）。
	primary := targets[0]
	// 云端去重探测：按常见扩展名逐个用完整模板构造文件名（模板含 {ext} 时
	// 必须把扩展名传进 BuildDownloadFilename，否则会拼出 "xx..flac" 双点文件名）。
	// 优先用一次 PROPFIND Depth:1 拉取目标目录文件清单（把每首歌最多 7 次 HEAD
	// 降为同目录内 1 次请求；直传无跨任务缓存，同目录每首歌仍各发 1 次 PROPFIND），
	// 服务器不支持 PROPFIND 时回落逐个 HEAD。
	probeName := ""
	probeWarning := ""
	probeExts := []string{"flac", "mp3", "m4a", "wav", "ogg", "wma", "aac"}
	probeCandidates := make([]string, 0, len(probeExts))
	for _, ext := range probeExts {
		probe := BuildDownloadFilename(song, ext, filenameTemplate)
		if strings.TrimSpace(probe) != "" {
			probeCandidates = append(probeCandidates, probe)
		}
	}
	if len(probeCandidates) > 0 {
		probeName, probeWarning = probeWebDAVExistingFile(primary, probeCandidates)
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
	uploads := UploadSongToWebDAVTargets(settings, result.Filename, result.Data)
	if !uploads.AnySucceeded() {
		// 直传模式音频只在内存里，所有目标都失败才算任务失败。
		uploadErr := uploads.Error()
		if uploadErr == nil {
			uploadErr = errors.New("upload to webdav failed")
		}
		_ = SaveDownloadRecordWithoutDedup(song.Name, song.Artist, song.Source, DownloadStatusFailed, "webdav: "+uploadErr.Error())
		return result, uploadErr
	}
	if uploadErr := uploads.Error(); uploadErr != nil {
		// 文件已落到成功的目标，任务仍算成功，只回传「部分失败」警告。
		result.Warning = strings.TrimSpace(result.Warning + " " + uploadErr.Error())
	}
	if strings.TrimSpace(result.Lyric) != "" && settings.DownloadLyricsToLocal {
		lrcName := strings.TrimSuffix(result.Filename, path.Ext(result.Filename)) + ".lrc"
		if lyricErr := UploadLyricToWebDAVTargets(settings, lrcName, result.Lyric).Error(); lyricErr != nil {
			result.Warning = strings.TrimSpace(result.Warning + " WebDAV lyric: " + lyricErr.Error())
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
func webDAVFileExists(target WebDAVTarget, filename string) (bool, error) {
	base, err := parseWebDAVBaseURL(target.URL)
	if err != nil {
		return false, err
	}
	rel, err := webDAVRemoteRelativePath(target, filename)
	if err != nil {
		return false, err
	}
	dest := *base
	dest.Path = strings.TrimRight(base.Path, "/") + "/" + rel
	dest.RawQuery = ""
	dest.Fragment = ""

	req, err := http.NewRequest(http.MethodHead, dest.String(), nil)
	if err != nil {
		return false, err
	}
	req.SetBasicAuth(target.Username, target.Password)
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
func probeWebDAVExistingFile(target WebDAVTarget, probeCandidates []string) (string, string) {
	type dirCacheEntry struct {
		files map[string]bool
		err   error
	}
	dirCache := map[string]*dirCacheEntry{}
	listDir := func(dir string) (map[string]bool, error) {
		if entry, ok := dirCache[dir]; ok {
			return entry.files, entry.err
		}
		files, err := webDAVListDir(target, dir)
		dirCache[dir] = &dirCacheEntry{files: files, err: err}
		return files, err
	}

	// 先走 PROPFIND：首个目录就失败时无法判断服务器是否支持 PROPFIND，
	// 整体回落逐个 HEAD；中途某目录失败（前面已成功过）则该目录候选跳过，
	// 其余目录仍用清单判定。所有目录清单均成功且未命中时返回未找到。
	anyListingOK := false
	for _, candidate := range probeCandidates {
		dir := path.Dir(strings.Trim(webDAVDisplayRelativePath(target, candidate), "/"))
		files, err := listDir(dir)
		if err != nil {
			if !anyListingOK {
				// PROPFIND 不可用：全部候选回落 HEAD 探测。
				for _, fallback := range probeCandidates {
					exists, headErr := webDAVFileExists(target, fallback)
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
		if files[path.Base(candidate)] {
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
func webDAVDisplayRelativePath(target WebDAVTarget, filename string) string {
	rel, err := webDAVRemoteRelativePath(target, filename)
	if err != nil {
		return path.Base(filename)
	}
	return rel
}

// webDAVListDir 用 PROPFIND Depth:1 列出远端目录内的文件名（不含子目录）。
func webDAVListDir(target WebDAVTarget, dir string) (map[string]bool, error) {
	base, err := parseWebDAVBaseURL(target.URL)
	if err != nil {
		return nil, err
	}
	dest := *base
	dest.Path = strings.TrimRight(base.Path, "/")
	if strings.TrimSpace(dir) != "" && dir != "." {
		dest.Path = strings.TrimRight(base.Path, "/") + "/" + dir
	}
	dest.RawQuery = ""
	dest.Fragment = ""
	dest.Path += "/"

	req, err := http.NewRequest("PROPFIND", dest.String(), strings.NewReader(`<?xml version="1.0" encoding="utf-8"?><D:propfind xmlns:D="DAV:"><D:prop><D:resourcetype/></D:prop></D:propfind>`))
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(target.Username, target.Password)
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

func webDAVRemoteRelativePath(target WebDAVTarget, filename string) (string, error) {
	rel := filepath.ToSlash(sanitizeDownloadRelativePath(filename))
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return "", errors.New("webdav upload path is empty")
	}

	dir := strings.Trim(strings.TrimSpace(target.Dir), "/")
	if dir == "" {
		dir = DefaultWebDAVDir
	}
	rel = path.Join(dir, rel)
	if strings.Trim(rel, "/") == "" {
		return "", errors.New("webdav upload path is empty")
	}
	return rel, nil
}

func ensureWebDAVDirectories(client *http.Client, base *url.URL, target WebDAVTarget, remoteRel string) error {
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
		dest := *base
		dest.Path = current + "/"
		dest.RawQuery = ""
		dest.Fragment = ""

		req, err := http.NewRequest("MKCOL", dest.String(), nil)
		if err != nil {
			return fmt.Errorf("build webdav directory request: %w", err)
		}
		req.SetBasicAuth(target.Username, target.Password)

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
