package web

import (
	"strings"
	"testing"
)

func TestClassifyLyricFormat(t *testing.T) {
	rich := "[00:01.00]你[00:01.50]好[00:02.00]\n[00:01.00]hello[00:02.00]\n[00:01.00]ni hao[00:02.00]"
	if got := classifyLyricFormat(rich); got != lyricFormatKaraoke {
		t.Fatalf("rich format = %q, want %q", got, lyricFormatKaraoke)
	}

	line := "[00:01.00]你好\n[00:02.00]世界"
	if got := classifyLyricFormat(line); got != lyricFormatLine {
		t.Fatalf("line format = %q, want %q", got, lyricFormatLine)
	}
}

func TestEnhancedLRCPlayback(t *testing.T) {
	const raw = "[00:01.00]<00:01.00>甲<00:01.125>乙<00:02.00>"
	if classifyLyricFormat(raw) != lyricFormatKaraoke || formatLyricForMode(raw, "auto") != raw {
		t.Fatal("enhanced word timing must survive playback")
	}
	if got := formatLyricForMode(raw, "line"); got != "[00:01.00]甲乙" {
		t.Fatalf("line playback: %q", got)
	}
}

func TestLyricOriginalLineOnly(t *testing.T) {
	raw := "[ti:test]\n[00:01.00]你[00:01.50]好[00:02.00]\n[00:01.00]hello[00:02.00]\n[00:03.00]世界[00:04.00]"
	got := lyricOriginalLineOnly(raw)
	for _, want := range []string{"[ti:test]", "[00:01.00]你好", "[00:03.00]世界"} {
		if !strings.Contains(got, want) {
			t.Fatalf("line-only lyric missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "hello") || strings.Contains(got, "[00:01.50]") {
		t.Fatalf("line-only lyric still contains translation or word timestamp:\n%s", got)
	}
}

func TestLyricOriginalLineOnlyEmptyLineDoesNotHideText(t *testing.T) {
	raw := "[00:10.00]\n[00:10.00]第一句\n[00:10.00]first line"
	got := lyricOriginalLineOnly(raw)
	if got != "[00:10.00]第一句" {
		t.Fatalf("got %q, want %q", got, "[00:10.00]第一句")
	}
}

func TestClassifyLyricFormatIgnoresEmptyTimestampLines(t *testing.T) {
	raw := "[00:10.00]\n[00:10.00]actual lyric"
	if got := classifyLyricFormat(raw); got != lyricFormatLine {
		t.Fatalf("classifyLyricFormat = %q, want %q", got, lyricFormatLine)
	}
}

func TestLyricTimestampPrecisionAndNumericOrder(t *testing.T) {
	bilingual := "[00:01.50]原文\n[00:01.500]translation"
	if got := classifyLyricFormat(bilingual); got != lyricFormatKaraoke {
		t.Fatalf("classifyLyricFormat = %q, want %q", got, lyricFormatKaraoke)
	}
	if got := lyricOriginalLineOnly(bilingual); got != "[00:01.50]原文" {
		t.Fatalf("lyricOriginalLineOnly precision dedupe got %q, want %q", got, "[00:01.50]原文")
	}

	unordered := "[10:00.00]ten\n[2:00.00]two\n[100:00.00]hundred\n[99:00.00]ninety-nine"
	got := lyricOriginalLineOnly(unordered)
	want := "[2:00.00]two\n[10:00.00]ten\n[99:00.00]ninety-nine\n[100:00.00]hundred"
	if got != want {
		t.Fatalf("lyricOriginalLineOnly order:\ngot:\n%s\nwant:\n%s", got, want)
	}
}
