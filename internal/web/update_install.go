package web

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
)

type desktopInstaller struct {
	exe, archive string
	entry        string // exact tar member, when the package isn't a single-file ZIP
	openPackage  func(string) error
	cacheDir     string
	progress     atomic.Int32
	mu           sync.Mutex
	installed    atomic.Bool
}

func windowsInstaller(exe, launcher, arch string) *desktopInstaller {
	if !filepath.IsAbs(exe) {
		return nil
	}
	if strings.EqualFold(filepath.Base(exe), "music-dl-desktop-go.exe") && arch == "amd64" {
		return &desktopInstaller{exe: exe, archive: "music-dl-desktop-go_windows_amd64.zip"}
	}
	if strings.EqualFold(filepath.Base(exe), "music-dl.exe") && filepath.IsAbs(launcher) &&
		strings.EqualFold(filepath.Base(launcher), "music-dl-desktop-rust.exe") &&
		(arch == "amd64" || arch == "arm64" || arch == "386") {
		return &desktopInstaller{exe: launcher, archive: "music-dl-desktop-rust-windows-" + arch + ".zip"}
	}
	return nil
}

func (d *desktopInstaller) install(c *gin.Context) {
	r := c.Request
	if !isLoopbackOpenDownloadRequest(r) || r.Header.Get("Origin") != "http://"+r.Host ||
		r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
		c.JSON(http.StatusForbidden, gin.H{"error": "请在本机桌面应用中安装更新"})
		return
	}
	if !d.mu.TryLock() {
		c.JSON(http.StatusConflict, gin.H{"error": "正在安装更新，请稍候"})
		return
	}
	defer d.mu.Unlock()
	d.progress.Store(0)
	defer d.progress.Store(0)
	if d.installed.Load() {
		c.JSON(http.StatusConflict, gin.H{"error": "更新已安装，请退出应用后重新打开"})
		return
	}
	version := c.Query("version")
	if compareVersions(version, core.AppVersion) <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择比当前版本更新的版本"})
		return
	}

	// Never trust check results supplied by a mirror, custom repository or client.
	// Only the official API determines the package URL and expected SHA-256.
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Minute)
	defer cancel()
	release, err := officialUpdateRelease(ctx)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "无法连接 GitHub 核实版本，请稍后重试"})
		return
	}
	if release.TagName != "v"+version {
		c.JSON(http.StatusConflict, gin.H{"error": "版本信息已变化，请重新检查更新"})
		return
	}
	for _, asset := range release.Assets {
		if asset.Name != d.archive {
			continue
		}
		if err := d.apply(ctx, asset); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if d.openPackage != nil {
			c.JSON(http.StatusOK, gin.H{"installer_opened": true})
		} else {
			d.installed.Store(true)
			c.JSON(http.StatusOK, gin.H{"restart_required": true})
		}
		return
	}
	c.JSON(http.StatusConflict, gin.H{"error": "官方尚未发布适合此设备的更新包"})
}

func officialUpdateRelease(ctx context.Context) (githubRelease, error) {
	release, err := fetchLatestGitHubRelease(ctx, "guohuiyuan", "go-music-dl", false, "")
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return fetchLatestGitHubRelease(ctx, "guohuiyuan", "go-music-dl", false, "")
	}
	return release, err
}

func verifiedPackage(path string, asset githubAsset) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != asset.Size {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	hash := sha256.New()
	_, err = io.Copy(hash, f)
	return err == nil && fmt.Sprintf("sha256:%x", hash.Sum(nil)) == asset.Digest
}

func (d *desktopInstaller) apply(ctx context.Context, asset githubAsset) error {
	if asset.Name != d.archive || asset.Size <= 0 || asset.Size > 384<<20 ||
		len(asset.Digest) != len("sha256:")+sha256.Size*2 || !strings.HasPrefix(asset.Digest, "sha256:") ||
		!strings.HasPrefix(asset.BrowserDownloadURL, core.DefaultUpdateRepoURL+"/releases/download/") {
		return errors.New("官方更新包信息不完整，无法安全安装")
	}
	base := filepath.Dir(d.exe)
	if d.openPackage != nil {
		base = d.cacheDir
		if err := os.MkdirAll(base, 0700); err != nil {
			return fmt.Errorf("无法创建安装包目录：%w", err)
		}
		// Returning from Android settings or a cancelled installer should not
		// require another download. Recheck against the current official digest.
		if dest := filepath.Join(base, d.archive); verifiedPackage(dest, asset) {
			if err := ctx.Err(); err != nil {
				return err
			}
			return d.openPackage(dest)
		}
	}
	dir, err := os.MkdirTemp(base, ".musicdl-update-*")
	if err != nil {
		return errors.New("无法写入应用目录，请检查目录权限或手动更新")
	}
	defer func() { _ = os.RemoveAll(dir) }()
	archive := filepath.Join(dir, "package")
	if err := d.downloadUpdate(ctx, asset, archive); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.openPackage != nil {
		// The OS installer reads asynchronously. Keep one verified package per target.
		dest := filepath.Join(base, d.archive)
		if err := os.Rename(archive, dest); err != nil {
			return err
		}
		return d.openPackage(dest)
	}
	next := filepath.Join(dir, filepath.Base(d.exe))
	switch {
	case strings.HasSuffix(d.archive, ".AppImage"):
		next = archive
		err = os.Chmod(next, 0755)
	case d.entry != "":
		err = extractTarUpdate(archive, next, d.entry)
	default:
		err = extractUpdate(archive, next)
	}
	if err != nil {
		return fmt.Errorf("解压更新包失败：%w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return replaceDesktopExecutable(d.exe, next)
}

func (d *desktopInstaller) downloadUpdate(ctx context.Context, asset githubAsset, path string) error {
	settings := core.GetWebSettings()
	first := asset.BrowserDownloadURL
	fallback := proxiedGitHubURL(first, core.DefaultGithubProxyURL, true)
	if settings.GithubProxyEnabled {
		first, fallback = proxiedGitHubURL(first, settings.GithubProxyURL, true), first
	}
	err := d.downloadUpdateFrom(ctx, asset, path, first)
	if err == nil || ctx.Err() != nil {
		return err
	}
	return d.downloadUpdateFrom(ctx, asset, path, fallback)
}

const updateIdleTimeout = 15 * time.Second

type updateWatchdog struct {
	timer             *time.Timer
	downloaded, total int64
	progress          *atomic.Int32
}

func (w *updateWatchdog) Write(p []byte) (int, error) {
	w.timer.Reset(updateIdleTimeout)
	w.downloaded += int64(len(p))
	w.progress.Store(int32(min(w.downloaded*100/w.total, 100)))
	return len(p), nil
}

func (d *desktopInstaller) downloadUpdateFrom(ctx context.Context, asset githubAsset, path, url string) error {
	d.progress.Store(0)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(updateIdleTimeout, cancel)
	defer timer.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return errors.New("更新包下载地址无效")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("下载更新包失败，请检查网络或 GitHub 代理设置")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载更新包失败，HTTP %d", resp.StatusCode)
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	hash := sha256.New()
	watch := &updateWatchdog{timer: timer, total: asset.Size, progress: &d.progress}
	n, err := io.Copy(io.MultiWriter(out, hash, watch), io.LimitReader(resp.Body, asset.Size+1))
	closeErr := out.Close()
	if err != nil || closeErr != nil || n != asset.Size || fmt.Sprintf("sha256:%x", hash.Sum(nil)) != asset.Digest {
		return errors.New("下载不完整或 SHA-256 校验失败，已取消安装")
	}
	return nil
}

// GoReleaser also includes README and LICENSE. Never extract paths supplied by the ZIP.
func extractUpdate(archive, next string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer func() { _ = z.Close() }()
	var file *zip.File
	for _, candidate := range z.File {
		if !strings.EqualFold(candidate.Name, filepath.Base(next)) {
			continue
		}
		if file != nil {
			return errors.New("更新包包含重复的程序文件")
		}
		file = candidate
	}
	if file == nil {
		return errors.New("更新包与当前桌面版不匹配")
	}
	if !file.Mode().IsRegular() || file.UncompressedSize64 == 0 || file.UncompressedSize64 > 256<<20 {
		return errors.New("更新包中的程序文件无效")
	}
	src, err := file.Open()
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	out, err := os.OpenFile(next, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	return errors.Join(err, out.Close())
}

// Windows permits renaming a running executable but blocks overwriting it.
// Keep the previous version next to the launcher until the next upgrade.
func replaceDesktopExecutable(exe, next string) error {
	backup := exe + ".musicdl-previous"
	if err := os.Rename(exe, backup); err != nil {
		return fmt.Errorf("无法备份旧版本：%w", err)
	}
	if err := os.Rename(next, exe); err != nil {
		if restoreErr := os.Rename(backup, exe); restoreErr != nil {
			return fmt.Errorf("安装失败，请将 %s 改回原文件名：%w", backup, restoreErr)
		}
		return fmt.Errorf("安装失败，已恢复旧版本：%w", err)
	}
	return nil
}
