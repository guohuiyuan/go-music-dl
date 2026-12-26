package web

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	lyricFormatKaraoke = "karaoke"
	lyricFormatLine    = "line"
)

var (
	lrcTimestampRe = regexp.MustCompile(`\[(\d+):(\d+)(?:[.:](\d{1,3}))?\]`)
	lrcWordTimeRe  = regexp.MustCompile(`<(\d+:\d+(?:[.:]\d{1,3})?)>`)
	lrcTagLineRe   = regexp.MustCompile(`^\[[A-Za-z]+:[^\]]*\]$`)
)

func parseLrcTimestampMs(tag string) (int, bool) {
	sub := lrcTimestampRe.FindStringSubmatch(tag)
	if len(sub) != 4 {
		return 0, false
	}
	mins, err1 := strconv.Atoi(sub[1])
	secs, err2 := strconv.Atoi(sub[2])
	frac, err3 := strconv.Atoi("0" + sub[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	switch len(sub[3]) {
	case 1:
		frac *= 100
	case 2:
		frac *= 10
	}
	return mins*60_000 + secs*1000 + frac, true
}

func classifyLyricFormat(raw string) string {
	raw = lrcWordTimeRe.ReplaceAllString(raw, "[$1]")
	startCounts := map[int]int{}
	for _, rawLine := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || lrcTagLineRe.MatchString(line) {
			continue
		}
		matches := lrcTimestampRe.FindAllStringIndex(line, -1)
		if len(matches) == 0 {
			continue
		}
		// 空歌词行（常见于纯音乐段落）不参与重复时间戳判断，
		// 否则它会和同一时间点的真实歌词一起被误判为 karaoke。
		if strings.TrimSpace(lrcTimestampRe.ReplaceAllString(line, "")) == "" {
			continue
		}
		if len(matches) > 1 {
			return lyricFormatKaraoke
		}
		start := line[matches[0][0]:matches[0][1]]
		startMs, ok := parseLrcTimestampMs(start)
		if !ok {
			continue
		}
		startCounts[startMs]++
		if startCounts[startMs] > 1 {
			return lyricFormatKaraoke
		}
	}
	return lyricFormatLine
}

func formatLyricForMode(raw string, mode string) string {
	if strings.EqualFold(mode, lyricFormatLine) {
		return lyricOriginalLineOnly(raw)
	}
	return raw
}

func lyricOriginalLineOnly(raw string) string {
	raw = lrcWordTimeRe.ReplaceAllString(raw, "[$1]")
	seenStarts := map[int]struct{}{}
	type lyricLine struct {
		ms    int
		start string
		text  string
	}
	var tags []string
	var lines []lyricLine

	for _, rawLine := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if lrcTagLineRe.MatchString(line) {
			tags = append(tags, line)
			continue
		}
		matches := lrcTimestampRe.FindAllStringIndex(line, -1)
		if len(matches) == 0 {
			continue
		}
		text := strings.TrimSpace(lrcTimestampRe.ReplaceAllString(line, ""))
		if text == "" {
			continue
		}
		start := line[matches[0][0]:matches[0][1]]
		startMs, ok := parseLrcTimestampMs(start)
		if !ok {
			continue
		}
		if _, ok := seenStarts[startMs]; ok {
			continue
		}
		seenStarts[startMs] = struct{}{}

		lines = append(lines, lyricLine{ms: startMs, start: start, text: text})
	}

	sort.SliceStable(lines, func(i, j int) bool {
		return lines[i].ms < lines[j].ms
	})

	var b strings.Builder
	for _, tag := range tags {
		b.WriteString(tag)
		b.WriteByte('\n')
	}
	if len(tags) > 0 && len(lines) > 0 {
		b.WriteByte('\n')
	}
	for _, line := range lines {
		b.WriteString(line.start)
		b.WriteString(line.text)
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}
