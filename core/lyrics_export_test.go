package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStandardLRCForExport(t *testing.T) {
	raw := "\uFEFF[ti:test]\r\n" +
		"[00:01.00]你[00:01.50]好[00:02.00]\n" +
		"[00:01.00]hello[00:02.00]\r" +
		"[00:03.00][00:10.00]世界[00:04.00]"
	want := "[ti:test]\r\n" +
		"[00:01.00]你好\r\n" +
		"[00:01.00]hello\r\n" +
		"[00:03.00][00:10.00]世界\r\n"

	if got := StandardLRCForExport(raw); got != want {
		t.Fatalf("StandardLRCForExport() mismatch\ngot:  %q\nwant: %q", got, want)
	}
}

func TestStandardLRCForExportSpacedTimestampsAndEnhancedTags(t *testing.T) {
	raw := "[00:03.00] [00:10.00] Chorus line\n" +
		"[00:04.00]\u3000[00:08.00]\u00a0[00:11.00]副歌\u3000结束\n" +
		"[00:12.00]<00:12.00>Hello <00:12.50>world<00:13.00>"
	want := "[00:03.00][00:10.00]Chorus line\r\n" +
		"[00:04.00][00:08.00][00:11.00]副歌\u3000结束\r\n" +
		"[00:12.00]Hello world\r\n"

	if got := StandardLRCForExport(raw); got != want {
		t.Fatalf("StandardLRCForExport() mismatch\ngot:  %q\nwant: %q", got, want)
	}
	if got, want := LRCForExport(raw, LyricSaveWord), strings.ReplaceAll(raw, "\n", "\r\n")+"\r\n"; got != want {
		t.Fatalf("word export changed timing or spacing: %q", got)
	}
}

func TestEnhancedLRCExport(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"[00:01.00]A[00:01.20][00:01.20]B[00:01.45][00:01.55]C[00:02.00]", "[00:01.00]<00:01.00>A<00:01.20>B<00:01.55>C<00:02.00>"},
		{"[00:01.000][00:01.125]one [00:01.500]two", "[00:01.000]<00:01.125>one <00:01.500>two"},
		{"[00:03.00]甲[00:04.00]乙\n[00:03.00]translation", "[00:03.00]<00:03.00>甲<00:04.00>乙\r\n[00:03.00]translation"},
		{"[00:01.00]A[00:01.20] [00:01.30]B", "[00:01.00]<00:01.00>A <00:01.30>B"},
		{"[00:01.00][00:02.00]repeat", "[00:01.00][00:02.00]repeat"},
		{"[00:10.00]", "[00:10.00]"},
		{"[ar:test]", "[ar:test]"},
		{"untimed [aside]", "untimed [aside]"},
	} {
		got := LRCForExport(tc.raw, LyricSaveWord)
		if got != tc.want+"\r\n" {
			t.Errorf("input %q: got %q want %q", tc.raw, got, tc.want)
		}
		if again := LRCForExport(got, LyricSaveWord); again != got {
			t.Errorf("second export changed %q to %q", got, again)
		}
	}
}

func TestLyricSaveFormat(t *testing.T) {
	const raw = "[ti:Test]\n[00:01.00]你[00:01.50]好[00:02.00]\n[00:01.00]Hello"
	const word = "[ti:Test]\r\n[00:01.00]<00:01.00>你<00:01.50>好<00:02.00>\r\n[00:01.00]Hello\r\n"
	const line = "[ti:Test]\r\n[00:01.00]你好\r\n[00:01.00]Hello\r\n"
	for mode, want := range map[string]string{LyricSaveLine: line, LyricSaveWord: word, "invalid": line} {
		if got := LRCForExport(raw, mode); got != want {
			t.Errorf("%s: got %q, want %q", mode, got, want)
		}
		if got := LRCForExport(line, mode); got != line {
			t.Errorf("unexpected change to line-only source: %q", got)
		}
	}
	setLyricSidecarSettingForTest(t, true)
	settings := GetWebSettings()
	settings.LyricSaveFormat = LyricSaveWord
	if err := SaveWebSettings(settings); err != nil {
		t.Fatal(err)
	}
	saved, err := saveDownloadedSongToFile(&DownloadedSong{Filename: "song.mp3", Data: []byte("audio"), Lyric: raw}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(saved.LyricPath); err != nil || string(b) != word {
		t.Fatalf("word sidecar %q: %v", b, err)
	}
}

func TestWordLyricELRCExtension(t *testing.T) {
	const rawWord = "[ti:Test]\n[00:01.00]你[00:01.50]好[00:02.00]\n[00:01.00]Hello"
	const rawLine = "[ti:Test]\n[00:01.00]你好\n[00:02.00]世界"

	setLyricSidecarSettingForTest(t, true)
	settings := GetWebSettings()
	settings.LyricSaveFormat = LyricSaveWord
	settings.WordLyricExtension = LyricExtELRC
	if err := SaveWebSettings(settings); err != nil {
		t.Fatal(err)
	}

	// Word-timed song writes .elrc sidecar.
	outDir := t.TempDir()
	savedWord, err := saveDownloadedSongToFile(&DownloadedSong{
		Filename: "WordSong.flac",
		Data:     []byte("audio"),
		Lyric:    rawWord,
	}, outDir)
	if err != nil {
		t.Fatal(err)
	}
	wantElrc := filepath.Join(outDir, "WordSong.elrc")
	if savedWord.LyricPath != wantElrc {
		t.Fatalf("word LyricPath = %q, want %q", savedWord.LyricPath, wantElrc)
	}
	if _, err := os.Stat(wantElrc); err != nil {
		t.Fatalf("expected .elrc sidecar: %v", err)
	}

	// Line-only song keeps .lrc even when .elrc is enabled.
	savedLine, err := saveDownloadedSongToFile(&DownloadedSong{
		Filename: "LineSong.flac",
		Data:     []byte("audio"),
		Lyric:    rawLine,
	}, outDir)
	if err != nil {
		t.Fatal(err)
	}
	wantLrc := filepath.Join(outDir, "LineSong.lrc")
	if savedLine.LyricPath != wantLrc {
		t.Fatalf("line-only LyricPath = %q, want %q", savedLine.LyricPath, wantLrc)
	}

	// Line save mode always uses .lrc even if wordLyricExtension is elrc.
	settings.LyricSaveFormat = LyricSaveLine
	if err := SaveWebSettings(settings); err != nil {
		t.Fatal(err)
	}
	savedLineMode, err := saveDownloadedSongToFile(&DownloadedSong{
		Filename: "LineModeSong.flac",
		Data:     []byte("audio"),
		Lyric:    rawWord,
	}, outDir)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := savedLineMode.LyricPath, filepath.Join(outDir, "LineModeSong.lrc"); got != want {
		t.Fatalf("line mode LyricPath = %q, want %q", got, want)
	}
}

func TestSaveDownloadedSongLyricSidecarWhenEnabled(t *testing.T) {
	setLyricSidecarSettingForTest(t, true)
	outDir := t.TempDir()
	result := &DownloadedSong{
		Data:     []byte("audio"),
		Filename: filepath.Join("Artist", "Album", "Song - Artist.flac"),
		Lyric:    "[00:01.00]你[00:01.50]好[00:02.00]",
	}

	saved, err := saveDownloadedSongToFile(result, outDir)
	if err != nil {
		t.Fatal(err)
	}

	wantPath := filepath.Join(outDir, "Artist", "Album", "Song - Artist.lrc")
	if saved.LyricPath != wantPath {
		t.Fatalf("LyricPath = %q, want %q", saved.LyricPath, wantPath)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "[00:01.00]你好\r\n"; got != want {
		t.Fatalf("sidecar lyric = %q, want %q", got, want)
	}
}

func TestSaveDownloadedSongLyricSidecarDisabled(t *testing.T) {
	setLyricSidecarSettingForTest(t, false)
	outDir := t.TempDir()
	result := &DownloadedSong{
		Data:     []byte("audio"),
		Filename: "Song.mp3",
		Lyric:    "[00:01.00]line",
	}

	saved, err := saveDownloadedSongToFile(result, outDir)
	if err != nil {
		t.Fatal(err)
	}
	if saved.LyricPath != "" {
		t.Fatalf("LyricPath = %q, want empty", saved.LyricPath)
	}
	if _, err := os.Stat(filepath.Join(outDir, "Song.lrc")); !os.IsNotExist(err) {
		t.Fatalf("sidecar should not exist, stat error = %v", err)
	}
}

func TestSaveDownloadedSongLyricSidecarExplicitlyDisabled(t *testing.T) {
	setLyricSidecarSettingForTest(t, true)
	outDir := t.TempDir()
	result := &DownloadedSong{
		Data:     []byte("audio"),
		Filename: "Staged.mp3",
		Lyric:    "[00:01.00]should not be exported",
	}

	saved, err := saveDownloadedSongToFileWithLyricSidecar(result, outDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if saved.LyricPath != "" {
		t.Fatalf("LyricPath = %q, want empty", saved.LyricPath)
	}
	if _, err := os.Stat(filepath.Join(outDir, "Staged.lrc")); !os.IsNotExist(err) {
		t.Fatalf("sidecar should not exist, stat error = %v", err)
	}
}

func TestSaveDownloadedSongLyricSidecarPreservesExistingFile(t *testing.T) {
	setLyricSidecarSettingForTest(t, true)
	outDir := t.TempDir()
	lyricPath := filepath.Join(outDir, "Song.lrc")
	if err := os.WriteFile(lyricPath, []byte("user lyric"), 0644); err != nil {
		t.Fatal(err)
	}
	result := &DownloadedSong{
		Data:     []byte("audio"),
		Filename: "Song.mp3",
		Lyric:    "[00:01.00]new lyric",
	}

	saved, err := saveDownloadedSongToFile(result, outDir)
	if err != nil {
		t.Fatal(err)
	}
	if saved.LyricPath != lyricPath {
		t.Fatalf("LyricPath = %q, want %q", saved.LyricPath, lyricPath)
	}
	if !strings.Contains(saved.Warning, "kept existing file") {
		t.Fatalf("warning = %q, want existing file warning", saved.Warning)
	}
	data, err := os.ReadFile(lyricPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "user lyric" {
		t.Fatalf("existing lyric was overwritten: %q", data)
	}
}

func setLyricSidecarSettingForTest(t *testing.T, enabled bool) {
	t.Helper()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "settings.db"))
	resetConfigStateForTest()
	t.Cleanup(resetConfigStateForTest)
	if err := SaveWebSettings(WebSettings{DownloadLyricsToLocal: enabled}); err != nil {
		t.Fatalf("SaveWebSettings: %v", err)
	}
}
