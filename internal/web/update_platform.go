package web

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/guohuiyuan/go-music-dl/core"
)

// Registered by the Android shell before the HTTP server starts.
var androidUpdate *desktopInstaller

func ConfigureAndroidUpdate(filesDir string, open func(string) error) {
	androidUpdate = &desktopInstaller{
		archive:     androidUpdateAsset(runtime.GOARCH),
		cacheDir:    filepath.Join(filesDir, "updates"),
		openPackage: open,
	}
}

func androidUpdateAsset(arch string) string {
	switch arch {
	case "arm64":
		return "music-dl_arm64-v8a.apk"
	case "amd64":
		return "music-dl_x86_64.apk"
	}
	return "music-dl.apk"
}

func currentDesktopInstaller() *desktopInstaller {
	exe, _ := os.Executable()
	launcher := os.Getenv("MUSIC_DL_DESKTOP_EXE")
	switch runtime.GOOS {
	case "windows":
		return windowsInstaller(exe, launcher, runtime.GOARCH)
	case "android":
		return androidUpdate
	case "linux", "darwin":
		if filepath.Base(exe) == "music-dl" && filepath.Base(launcher) == "music-dl-desktop-rust" {
			exe = launcher
		} else if filepath.Base(exe) != "music-dl-desktop-go" {
			return nil
		}
		// APPIMAGE can be inherited from another AppImage that launched us.
		var image string
		if mount := os.Getenv("APPDIR"); filepath.IsAbs(mount) && strings.HasPrefix(exe, filepath.Clean(mount)+"/") {
			image = os.Getenv("APPIMAGE")
		}
		return unixDesktopInstaller(runtime.GOOS, runtime.GOARCH, exe, image)
	}
	return nil
}

func unixDesktopInstaller(platform, arch, exe, appImage string) *desktopInstaller {
	if !filepath.IsAbs(exe) {
		return nil
	}
	name := filepath.Base(exe)
	if name != "music-dl-desktop-rust" && name != "music-dl-desktop-go" {
		return nil
	}
	if platform == "darwin" && (arch == "arm64" || arch == "amd64") {
		return systemInstaller(name + "-macos-" + arch + ".pkg")
	}
	if platform != "linux" || arch != "amd64" {
		return nil
	}
	stem := name + "-linux-" + arch
	if appImage != "" {
		if !filepath.IsAbs(appImage) || !strings.HasSuffix(strings.ToLower(appImage), ".appimage") {
			return nil
		}
		return &desktopInstaller{exe: appImage, archive: stem + ".AppImage"}
	}
	if filepath.Dir(exe) == "/usr/bin" {
		if ext := linuxPackageType(exe); ext != "" {
			return systemInstaller(stem + ext)
		}
		return nil
	}
	if name == "music-dl-desktop-go" {
		root := name + "_linux_" + arch
		return &desktopInstaller{exe: exe, archive: root + ".tar.gz", entry: root + "/usr/bin/" + name}
	}
	return nil
}

// Check ownership, not just which package managers happen to be in PATH.
func linuxPackageType(exe string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, "dpkg-query", "-S", exe).Run() == nil {
		return ".deb"
	}
	if exec.CommandContext(ctx, "rpm", "-qf", exe).Run() == nil {
		return ".rpm"
	}
	return ""
}

func systemInstaller(asset string) *desktopInstaller {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil
	}
	return &desktopInstaller{archive: asset, cacheDir: filepath.Join(cache, "music-dl", "updates"), openPackage: openSystemPackage}
}

func openSystemPackage(path string) error {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "/usr/bin/open"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, opener, path).Run(); err != nil {
		return fmt.Errorf("无法自动打开系统安装器，请手动打开已校验的安装包 %s", path)
	}
	return nil
}

func extractTarUpdate(archive, next, entry string) error {
	in, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	gz, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	// Avoid extracting any other member (including links, icons and desktop files).
	tr := tar.NewReader(io.LimitReader(gz, 384<<20))
	found := false
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if strings.TrimPrefix(h.Name, "./") != entry {
			continue
		}
		if found || h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > 256<<20 {
			return errors.New("更新包中的程序文件无效")
		}
		found = true
		out, err := os.OpenFile(next, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
		if err != nil {
			return err
		}
		_, err = io.CopyN(out, tr, h.Size)
		if err = errors.Join(err, out.Close()); err != nil {
			return err
		}
	}
	if !found {
		return errors.New("更新包中未找到对应的程序文件")
	}
	return nil
}

func cliArchitecture() string {
	if runtime.GOARCH != "arm" {
		return runtime.GOARCH
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "GOARM" {
				return "armv" + strings.Split(s.Value, ",")[0]
			}
		}
	}
	return ""
}

func cliInstaller(platform, arch, exe string) *desktopInstaller {
	if !filepath.IsAbs(exe) {
		return nil
	}
	stem := "go-music-dl_" + platform + "_" + arch
	switch platform {
	case "windows":
		if arch == "amd64" && strings.EqualFold(filepath.Base(exe), "music-dl.exe") {
			return &desktopInstaller{exe: exe, archive: stem + ".zip"}
		}
	case "linux", "darwin":
		if filepath.Base(exe) != "music-dl" {
			return nil
		}
		if platform == "linux" && filepath.Dir(exe) == "/usr/bin" {
			if ext := linuxPackageType(exe); ext != "" {
				return systemInstaller(stem + ext)
			}
			return nil
		}
		if platform == "darwin" && filepath.Dir(exe) == "/usr/local/bin" {
			return systemInstaller(stem + ".pkg")
		}
		return &desktopInstaller{exe: exe, archive: stem + ".tar.gz", entry: "music-dl"}
	}
	return nil
}

// ValidateComposeProjectName checks that a Docker Compose project name is safe
// to pass as `-p <name>` without flag or shell injection.
func ValidateComposeProjectName(raw string) (string, error) {
	project := strings.TrimSpace(raw)
	if project == "" {
		return "", nil
	}
	if len(project) > 128 {
		return "", errors.New("Docker Compose 项目名过长")
	}
	for i := 0; i < len(project); i++ {
		c := project[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if i == 0 {
			if !isAlphaNum {
				return "", fmt.Errorf("无效的 Docker Compose 项目名 %q：必须以字母或数字开头", project)
			}
			continue
		}
		if !isAlphaNum && c != '-' && c != '_' {
			return "", fmt.Errorf("无效的 Docker Compose 项目名 %q：仅支持字母、数字、- 和 _", project)
		}
	}
	return project, nil
}

// ConfiguredComposeProjectName reads COMPOSE_PROJECT_NAME when valid, returning
// an empty string if unset or invalid.
func ConfiguredComposeProjectName() string {
	project, err := ValidateComposeProjectName(os.Getenv("COMPOSE_PROJECT_NAME"))
	if err != nil {
		return ""
	}
	return project
}

// ComposeUpdateArgs returns the `docker` subcommand arguments for updating the
// music-dl Compose service, adding `-p <project>` when a valid project name is
// provided.
func ComposeUpdateArgs(project string) []string {
	validated, err := ValidateComposeProjectName(project)
	if err == nil && validated != "" {
		return []string{"compose", "-p", validated, "up", "-d", "--pull", "always", "--no-deps", "music-dl"}
	}
	return []string{"compose", "up", "-d", "--pull", "always", "--no-deps", "music-dl"}
}

// ComposeUpdateCommand formats the host-side Docker Compose update command.
func ComposeUpdateCommand(project string) string {
	return "docker " + strings.Join(ComposeUpdateArgs(project), " ")
}

// UpdateCLI checks the official release again before applying a TUI confirmation.
// With checkOnly, no file is written and the second return value is the offered version.
func UpdateCLI(ctx context.Context, checkOnly bool, expected string) (string, string, error) {
	if os.Getenv("MUSIC_DL_CONTAINER") == "1" {
		project := ConfiguredComposeProjectName()
		if project != "" {
			return "", "", fmt.Errorf("请在宿主机的 Compose 目录执行 %s", ComposeUpdateCommand(project))
		}
		return "", "", fmt.Errorf("请在宿主机的 Compose 目录执行 %s（若项目名与目录名不一致，请加 -p <项目名>）", ComposeUpdateCommand(""))
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	release, err := officialUpdateRelease(ctx)
	if err != nil {
		return "", "", err
	}
	version := normalizeVersion(release.TagName)
	if version == "" || release.TagName != "v"+version || (expected != "" && expected != version) {
		return "", "", errors.New("发布版本已变化或无效，请重新检查")
	}
	if compareVersions(version, core.AppVersion) <= 0 {
		return "已是最新版本 v" + core.AppVersion, "", nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", "", err
	}
	d := cliInstaller(runtime.GOOS, cliArchitecture(), exe)
	if d == nil {
		return "", "", errors.New("无法识别安装方式，请保留原始文件名或使用系统包管理器更新")
	}
	for _, asset := range release.Assets {
		if asset.Name != d.archive {
			continue
		}
		if checkOnly {
			return fmt.Sprintf("v%s → v%s (%s)", core.AppVersion, version, core.FormatSize(asset.Size)), version, nil
		}
		if err := d.apply(ctx, asset); err != nil {
			return "", "", err
		}
		if d.openPackage != nil {
			return "已打开安装包，请在系统安装器中完成更新", "", nil
		}
		return "已更新至 v" + version + "，下次启动生效", "", nil
	}
	return "", "", fmt.Errorf("官方尚未发布 %s", d.archive)
}
