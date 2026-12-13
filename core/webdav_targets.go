package core

import (
	"fmt"
	"net/url"
	"strings"
)

// maxWebDAVTargets 限制单份配置里的目标数量：每个目标都是一次串行 PUT，
// 数量失控会成倍放大下载收尾耗时，也几乎不可能是真实需求。
const maxWebDAVTargets = 16

// WebDAVTarget 描述一个 WebDAV 上传目标。
//
// 当 WebSettings.WebDAVTargets 为空时，上传逻辑完全沿用旧的单目标字段
// （WebDAVEnabled / WebDAVURL / WebDAVUsername / WebDAVPassword / WebDAVDir），
// 旧配置文件无需任何改动即可继续工作。
type WebDAVTarget struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
	Dir      string `json:"dir"`
	Enabled  bool   `json:"enabled"`
}

// WebDAVUploadFailure 记录单个目标的上传失败原因。
type WebDAVUploadFailure struct {
	Name string
	URL  string
	Dir  string
	Err  error
}

// WebDAVUploadResult 是一次「上传到全部启用目标」的聚合结果。
// 单个目标失败不会阻塞其他目标，调用方据此决定告警文案与任务状态。
type WebDAVUploadResult struct {
	Total     int
	Succeeded []string
	Failed    []WebDAVUploadFailure
}

// Error 把所有失败目标聚合成一条错误；全部成功时返回 nil。
func (r WebDAVUploadResult) Error() error {
	if len(r.Failed) == 0 {
		return nil
	}
	parts := make([]string, 0, len(r.Failed))
	for _, failure := range r.Failed {
		reason := "upload failed"
		if failure.Err != nil {
			reason = failure.Err.Error()
		}
		parts = append(parts, fmt.Sprintf("[%s] %s", failure.Name, reason))
	}
	return fmt.Errorf("webdav: %d/%d targets failed: %s", len(r.Failed), r.Total, strings.Join(parts, "; "))
}

// AllSucceeded reports whether every attempted target received the file.
func (r WebDAVUploadResult) AllSucceeded() bool {
	return len(r.Failed) == 0
}

// AnySucceeded reports whether at least one target received the file.
func (r WebDAVUploadResult) AnySucceeded() bool {
	return len(r.Succeeded) > 0
}

// normalizeWebDAVTarget 裁剪单个目标的字段，并按旧单目标规则补默认远端目录。
// 密码不做 trim：密码可能合法地包含首尾空格。
func normalizeWebDAVTarget(target WebDAVTarget) WebDAVTarget {
	target.Name = strings.TrimSpace(target.Name)
	target.URL = strings.TrimSpace(target.URL)
	target.Username = strings.TrimSpace(target.Username)
	target.Dir = strings.Trim(strings.TrimSpace(target.Dir), "/")
	if target.Dir == "" {
		target.Dir = DefaultWebDAVDir
	}
	return target
}

// normalizeWebDAVTargets 规范化整份目标列表。空地址的行是前端占位行，直接丢弃；
// 结果为空时返回 nil，保证 omitempty 不会把空数组写进配置库。
func normalizeWebDAVTargets(targets []WebDAVTarget) []WebDAVTarget {
	if len(targets) == 0 {
		return nil
	}
	normalized := make([]WebDAVTarget, 0, len(targets))
	for _, target := range targets {
		target = normalizeWebDAVTarget(target)
		if target.URL == "" {
			continue
		}
		normalized = append(normalized, target)
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

// webDAVTargetKey 生成「同一目标」的判重键：URL 的 scheme/host 不区分大小写、
// 路径去掉末尾斜杠，远端目录按原样比较（大小写敏感，避免误伤合法目录）。
//
// 用户名必须参与判重，并且与 internal/web/auth.go 的登录逻辑一样不区分大小写：
// 同一个 WebDAV 实例上，不同用户可以有各自的 base_path，远端目录相同也不冲突，
// 只按 URL+Dir 判重会把这种合法的多目标配置误判成重复。
func webDAVTargetKey(target WebDAVTarget) string {
	base := strings.TrimSpace(target.URL)
	if parsed, err := url.Parse(base); err == nil && parsed.Scheme != "" && parsed.Host != "" {
		normalized := url.URL{
			Scheme: strings.ToLower(parsed.Scheme),
			Host:   strings.ToLower(parsed.Host),
			Path:   strings.TrimRight(parsed.Path, "/"),
		}
		if parsed.RawQuery != "" {
			normalized.RawQuery = parsed.RawQuery
		}
		base = normalized.String()
	} else {
		base = strings.TrimRight(base, "/")
	}
	dir := strings.Trim(strings.TrimSpace(target.Dir), "/")
	username := strings.ToLower(strings.TrimSpace(target.Username))
	return base + "|" + dir + "|" + username
}

// webDAVTargetName 返回目标的展示名：优先用用户填写的名称，否则用序号兜底。
func webDAVTargetName(target WebDAVTarget, index int) string {
	if name := strings.TrimSpace(target.Name); name != "" {
		return name
	}
	return fmt.Sprintf("target #%d", index+1)
}

// WebDAVEnabledTargets 返回本次下载真正要上传的目标列表。
//
//   - 旧配置（WebDAVTargets 为空）：WebDAVEnabled 且 WebDAVURL 非空时，
//     在内存里合成为一个目标，绝不写回磁盘，因此旧配置保持可逆。
//   - 新配置（WebDAVTargets 非空）：取 enabled 且 url 非空的行；此时旧的单目标
//     字段不再参与上传。
//   - WebDAVEnabled 是「下载时同步到 WebDAV」总开关，关闭时一律不上传。
func WebDAVEnabledTargets(settings WebSettings) []WebDAVTarget {
	if !settings.WebDAVEnabled {
		return nil
	}
	if len(settings.WebDAVTargets) > 0 {
		targets := make([]WebDAVTarget, 0, len(settings.WebDAVTargets))
		for _, target := range settings.WebDAVTargets {
			target = normalizeWebDAVTarget(target)
			if !target.Enabled || target.URL == "" {
				continue
			}
			targets = append(targets, target)
		}
		return targets
	}
	if strings.TrimSpace(settings.WebDAVURL) == "" {
		return nil
	}
	dir := strings.Trim(strings.TrimSpace(settings.WebDAVDir), "/")
	if dir == "" {
		dir = DefaultWebDAVDir
	}
	return []WebDAVTarget{{
		URL:      strings.TrimSpace(settings.WebDAVURL),
		Username: strings.TrimSpace(settings.WebDAVUsername),
		Password: settings.WebDAVPassword,
		Dir:      dir,
		Enabled:  true,
	}}
}

// inheritWebDAVTargetPasswords 为「密码留空」的目标继承已保存的密码。
// 页面从不回显密码，保存时密码字段必然为空；这里按 URL+Dir+Username 匹配旧配置
// （含旧单目标字段合成的目标），从而做到「不回显也不丢密码」。用户名也参与匹配，
// 同一实例上不同用户的密码才不会串到别的目标上。
func inheritWebDAVTargetPasswords(targets []WebDAVTarget, previous WebSettings) []WebDAVTarget {
	if len(targets) == 0 {
		return targets
	}
	stored := map[string]string{}
	if strings.TrimSpace(previous.WebDAVURL) != "" {
		legacy := normalizeWebDAVTarget(WebDAVTarget{
			URL:      previous.WebDAVURL,
			Username: previous.WebDAVUsername,
			Password: previous.WebDAVPassword,
			Dir:      previous.WebDAVDir,
			Enabled:  true,
		})
		stored[webDAVTargetKey(legacy)] = previous.WebDAVPassword
	}
	for _, target := range previous.WebDAVTargets {
		target = normalizeWebDAVTarget(target)
		if target.URL == "" {
			continue
		}
		stored[webDAVTargetKey(target)] = target.Password
	}
	inherited := make([]WebDAVTarget, len(targets))
	copy(inherited, targets)
	for index := range inherited {
		if inherited[index].Password != "" {
			continue
		}
		candidate := normalizeWebDAVTarget(inherited[index])
		if password, ok := stored[webDAVTargetKey(candidate)]; ok && password != "" {
			inherited[index].Password = password
		}
	}
	return inherited
}

// UploadSongToWebDAVTargets 把一首歌上传到全部启用目标，返回聚合结果。
// 未配置目标时返回零结果（不报错），与旧实现的 no-op 语义一致。
func UploadSongToWebDAVTargets(settings WebSettings, filename string, data []byte) WebDAVUploadResult {
	return uploadBytesToWebDAVTargets(settings, filename, data)
}

// UploadLyricToWebDAVTargets 把标准化后的 .lrc sidecar 上传到全部启用目标。
func UploadLyricToWebDAVTargets(settings WebSettings, filename string, lyric string) WebDAVUploadResult {
	content := StandardLRCForExport(lyric)
	if content == "" {
		content = lyric
	}
	return uploadBytesToWebDAVTargets(settings, filename, []byte(content))
}

func uploadBytesToWebDAVTargets(settings WebSettings, filename string, data []byte) WebDAVUploadResult {
	targets := WebDAVEnabledTargets(settings)
	result := WebDAVUploadResult{Total: len(targets)}
	for index, target := range targets {
		name := webDAVTargetName(target, index)
		if err := uploadBytesToTarget(target, filename, data); err != nil {
			result.Failed = append(result.Failed, WebDAVUploadFailure{
				Name: name,
				URL:  target.URL,
				Dir:  target.Dir,
				Err:  err,
			})
			continue
		}
		result.Succeeded = append(result.Succeeded, name)
	}
	return result
}

// WebDAVRemoteDisplay 返回下载任务在 UI 上展示的云端位置。
// 单目标（含旧配置合成的目标）保持原有 "WebDAV:<dir>/<file>" 格式；
// 多目标时以第一个目标的路径为主并标注目标数量，避免破坏前端既有展示逻辑。
func WebDAVRemoteDisplay(settings WebSettings, filename string) string {
	targets := WebDAVEnabledTargets(settings)
	if len(targets) == 0 {
		dir := strings.Trim(strings.TrimSpace(settings.WebDAVDir), "/")
		return "WebDAV:" + dir + "/" + filename
	}
	dir := strings.Trim(strings.TrimSpace(targets[0].Dir), "/")
	display := "WebDAV:" + dir + "/" + filename
	if len(targets) > 1 {
		display += fmt.Sprintf(" 等 %d 个目标", len(targets))
	}
	return display
}

// validateWebDAVTargets 校验多目标配置：数量上限 + 启用目标不得重复（同 URL+Dir+Username）。
// 禁用的重复行允许保留，方便用户临时关闭某个目标而不必删除配置。
func validateWebDAVTargets(settings WebSettings) error {
	if len(settings.WebDAVTargets) > maxWebDAVTargets {
		return fmt.Errorf("%w: at most %d webdav targets are supported", ErrInvalidWebSettings, maxWebDAVTargets)
	}
	seen := map[string]string{}
	for index, target := range settings.WebDAVTargets {
		if !target.Enabled || strings.TrimSpace(target.URL) == "" {
			continue
		}
		key := webDAVTargetKey(target)
		name := webDAVTargetName(target, index)
		if previous, exists := seen[key]; exists {
			return fmt.Errorf("%w: webdav target %q duplicates %q (same url, dir and username)", ErrInvalidWebSettings, name, previous)
		}
		seen[key] = name
	}
	return nil
}
