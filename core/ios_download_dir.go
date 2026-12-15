package core

import (
	"fmt"
	"path"
	"strings"
)

// iOS starts the file service in Documents. Store relative paths so queues,
// history and local music still resolve after signing and reinstalling.
func iosDownloadDir(raw string) (string, error) {
	const fallback = "Downloads"
	dir := strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
	if dir == "" {
		return fallback, nil
	}
	if path.IsAbs(dir) || path.Clean(dir) == "." || strings.ContainsAny(dir, ":\x00") || strings.Contains("/"+dir+"/", "/../") {
		return fallback, fmt.Errorf("%w: 请使用“文件”中 MusicDL 下的相对目录，例如 Downloads", ErrInvalidWebSettings)
	}
	dir = path.Clean(dir)
	if dir == DefaultWebDownloadDir {
		return fallback, nil
	}
	return dir, nil
}
