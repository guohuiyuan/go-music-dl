package core

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	LyricSaveLine = "line"
	LyricSaveWord = "word"
	LyricExtLRC   = "lrc"
	LyricExtELRC  = "elrc"
)

var (
	lrcTimingTokenRe         = regexp.MustCompile(`\[\d{1,3}:\d{1,2}(?:[.:]\d{1,3})?\]`)
	lrcEnhancedTimingTokenRe = regexp.MustCompile(`<\d{1,3}:\d{1,2}(?:[.:]\d{1,3})?>`)
	lrcAnyTimingRe           = regexp.MustCompile(lrcTimingTokenRe.String() + "|" + lrcEnhancedTimingTokenRe.String())
	lrcTimingLineStartRe     = regexp.MustCompile(`^(?:\[\d{1,3}:\d{1,2}(?:[.:]\d{1,3})?\][\s\p{Zs}]*)+`)
	lrcMetadataLineRe        = regexp.MustCompile(`^\[[A-Za-z][A-Za-z0-9_-]*:[^\]]*\]$`)
)

// StandardLRCForExport converts provider-specific karaoke timing into a
// conservative line-based LRC suitable for local music players. It preserves
// metadata, translations, valid repeated leading timestamps, and line order.
func StandardLRCForExport(raw string) string {
	return LRCForExport(raw, LyricSaveLine)
}

// enhancedLRCLine uses a square line start and angle-bracket word starts.
// Multiple leading timestamps alone denote repeated lines, not word timing.
func enhancedLRCLine(line, prefix string) string {
	if !lrcTimingTokenRe.MatchString(line[len(prefix):]) {
		return line
	}
	stamps := lrcAnyTimingRe.FindAllStringIndex(line, -1)
	var out strings.Builder
	out.Grow(len(line) + stamps[0][1])
	out.WriteString(line[:stamps[0][1]])
	for i, stamp := range stamps {
		end := len(line)
		if i+1 < len(stamps) {
			end = stamps[i+1][0]
		}
		text := line[stamp[1]:end]
		// Adjacent end/start times have no word between them. Keep spaces
		// in the lyrics and retain an explicit final end time.
		if i+1 == len(stamps) || strings.TrimSpace(text) != "" {
			out.WriteByte('<')
			out.WriteString(line[stamp[0]+1 : stamp[1]-1])
			out.WriteByte('>')
		}
		out.WriteString(text)
	}
	return out.String()
}

// LRCForExport emits Enhanced LRC in word mode. A source
// with only line timestamps stays line-timed without inventing word times.
func LRCForExport(raw, format string) string {
	raw = strings.TrimPrefix(raw, "\uFEFF")
	if strings.TrimSpace(raw) == "" {
		return ""
	}

	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := make([]string, 0, strings.Count(raw, "\n")+1)
	for _, rawLine := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if lrcMetadataLineRe.MatchString(line) {
			lines = append(lines, line)
			continue
		}

		start := lrcTimingLineStartRe.FindString(line)
		if start == "" {
			// Keep non-timestamped text rather than silently discarding content.
			lines = append(lines, line)
			continue
		}
		if format == LyricSaveWord {
			lines = append(lines, enhancedLRCLine(line, start))
			continue
		}
		prefix := strings.Join(lrcTimingTokenRe.FindAllString(start, -1), "")
		text := lrcTimingTokenRe.ReplaceAllString(line[len(start):], "")
		text = lrcEnhancedTimingTokenRe.ReplaceAllString(text, "")
		text = strings.TrimSpace(text)
		lines = append(lines, prefix+text)
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}

// HasEnhancedLRCTiming reports whether exported lyrics contain at least one
// timed line with inline Enhanced LRC word timestamps (`<mm:ss.xx>`).
func HasEnhancedLRCTiming(lrc string) bool {
	lrc = strings.TrimPrefix(lrc, "\uFEFF")
	lrc = strings.ReplaceAll(lrc, "\r\n", "\n")
	lrc = strings.ReplaceAll(lrc, "\r", "\n")
	for _, rawLine := range strings.Split(lrc, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || lrcMetadataLineRe.MatchString(line) {
			continue
		}
		start := lrcTimingLineStartRe.FindString(line)
		if start == "" {
			continue
		}
		if lrcEnhancedTimingTokenRe.MatchString(line[len(start):]) {
			return true
		}
	}
	return false
}

// LyricExportExtension returns the configured file extension without leading
// dot ("elrc" or "lrc") for exported lyrics. `.elrc` is only used when word
// format and `.elrc` extension are both enabled and the exported lyrics
// actually carry Enhanced LRC word timestamps; line-only lyrics stay `.lrc`.
func LyricExportExtension(exportedLRC string, settings WebSettings) string {
	if settings.LyricSaveFormat == LyricSaveWord &&
		settings.WordLyricExtension == LyricExtELRC &&
		HasEnhancedLRCTiming(exportedLRC) {
		return LyricExtELRC
	}
	return LyricExtLRC
}

// LyricExportExt returns the leading-dot extension (".elrc" or ".lrc") for
// exported lyrics under the given settings.
func LyricExportExt(exportedLRC string, settings WebSettings) string {
	return "." + LyricExportExtension(exportedLRC, settings)
}

// ReplaceLyricExt replaces the file extension on name with ext (normalized to
// have a leading dot, defaulting to ".lrc").
func ReplaceLyricExt(name, ext string) string {
	ext = strings.TrimSpace(ext)
	if ext == "" {
		ext = "." + LyricExtLRC
	} else if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return strings.TrimSuffix(name, filepath.Ext(name)) + ext
}

func saveDownloadedSongLyricSidecar(result *DownloadedSong, lrc, lyricExt string) {
	if lrc == "" || result == nil || result.SavedPath == "" {
		return
	}
	lrcPath := ReplaceLyricExt(result.SavedPath, lyricExt)
	result.LyricPath = lrcPath

	existing, err := os.ReadFile(lrcPath)
	if err == nil {
		if !bytes.Equal(existing, []byte(lrc)) {
			result.Warning = appendDownloadWarning(result.Warning, "lyrics file already exists; kept existing file")
		}
		return
	}
	if !os.IsNotExist(err) {
		result.LyricPath = ""
		result.Warning = appendDownloadWarning(result.Warning, fmt.Sprintf("lyrics file check failed: %v", err))
		return
	}
	if err := writeNewFile(lrcPath, []byte(lrc), DownloadFileMode()); err != nil {
		result.LyricPath = ""
		result.Warning = appendDownloadWarning(result.Warning, fmt.Sprintf("lyrics file write failed: %v", err))
	}
}

func writeNewFile(path string, data []byte, perm os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		_ = file.Close()
		if !keep {
			_ = os.Remove(path)
		}
	}()

	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	keep = true
	return nil
}

func appendDownloadWarning(current, next string) string {
	current = strings.TrimSpace(current)
	next = strings.TrimSpace(next)
	if current == "" {
		return next
	}
	if next == "" {
		return current
	}
	return current + "; " + next
}
