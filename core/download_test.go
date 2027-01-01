package core

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohuiyuan/music-lib/model"
)

func TestBuildDownloadFilenameUsesTemplate(t *testing.T) {
	song := &model.Song{
		ID:     "12345",
		Source: "netease",
		Name:   "没地址的信",
		Artist: "阮俊霖",
		Album:  "专辑/测试",
		Extra:  map[string]string{"album_artist": "群星/合辑"},
	}

	tests := []struct {
		name     string
		template string
		ext      string
		want     string
	}{
		{
			name:     "default template appends extension",
			template: "",
			ext:      "mp3",
			want:     "阮俊霖 - 没地址的信.mp3",
		},
		{
			name:     "custom template can create subdirectories",
			template: "{artist}/{album}/{name}",
			ext:      "flac",
			want:     filepath.Join("阮俊霖", "专辑_测试", "没地址的信.flac"),
		},
		{
			name:     "extension token controls extension position in subdirectory template",
			template: "{artist}/{album}/{name} - {artist}.{ext}",
			ext:      "flac",
			want:     filepath.Join("阮俊霖", "专辑_测试", "没地址的信 - 阮俊霖.flac"),
		},
		{
			name:     "album artist token uses source metadata and sanitizes subdirectory",
			template: "{album_artist}/{artist}/{name}",
			ext:      "flac",
			want:     filepath.Join("群星_合辑", "阮俊霖", "没地址的信.flac"),
		},
		{
			name:     "path traversal segments are ignored",
			template: "../{artist}/./{name}.{ext}",
			ext:      "m4a",
			want:     filepath.Join("阮俊霖", "没地址的信.m4a"),
		},
		{
			name:     "flat template still works",
			template: "{source}-{id}-{name}.{ext}",
			ext:      "m4a",
			want:     "netease-12345-没地址的信.m4a",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BuildDownloadFilename(song, tt.ext, tt.template); got != tt.want {
				t.Fatalf("BuildDownloadFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDownloadArtistSeparator(t *testing.T) {
	newDownloadDedupTestDB(t)
	song := &model.Song{
		Artist: "周华健、成龙、李宗盛", Name: "真心英雄",
		Extra: map[string]string{"album_artist": "周华健 / 成龙"},
	}
	if got := BuildDownloadFilename(song, "flac", ""); got != "周华健、成龙、李宗盛 - 真心英雄.flac" {
		t.Fatalf("default changed: %q", got)
	}
	settings := GetWebSettings()
	settings.DownloadArtistSeparator = " & "
	if err := SaveWebSettings(settings); err != nil {
		t.Fatal(err)
	}
	want := "周华健 & 成龙 & 李宗盛 - 真心英雄.flac"
	if got := BuildDownloadFilename(song, "flac", "{album_artist}/{artist} - {name}"); got != filepath.Join("周华健 & 成龙", want) {
		t.Fatalf("custom artist path: %q", got)
	}
	if got := BuildDownloadFilename(song, "flac", "{album}"); got != want {
		t.Fatalf("fallback: %q", got)
	}
	if song.Artist != "周华健、成龙、李宗盛" || song.Extra["album_artist"] != "周华健 / 成龙" {
		t.Fatal("filename changed source metadata")
	}
	for credit, expected := range map[string]string{
		"周华健/成龙，李宗盛": "周华健 + 成龙 + 李宗盛",
		"AC/DC、R&B":  "AC/DC + R&B",
		"A / B & C":  "A + B + C",
		"A, B; C":    "A + B + C",
		"王菲&陈奕迅":     "王菲 + 陈奕迅",
		"周杰伦":        "周杰伦",
	} {
		if got := joinDownloadArtists(credit, " + "); got != expected {
			t.Errorf("%q produced %q, want %q", credit, got, expected)
		}
	}
	for _, sep := range []string{"/", "\\", "|", "?", "\n", strings.Repeat("字", 17)} {
		settings.DownloadArtistSeparator = sep
		if err := SaveWebSettings(settings); !errors.Is(err, ErrInvalidWebSettings) {
			t.Errorf("invalid separator %q: %v", sep, err)
		}
	}
	settings.DownloadArtistSeparator = ""
	if err := SaveWebSettings(settings); err != nil {
		t.Fatal(err)
	}
	if got := BuildDownloadFilename(song, "flac", ""); got != "周华健、成龙、李宗盛 - 真心英雄.flac" {
		t.Fatalf("reset: %q", got)
	}
}

func TestBuildDownloadFilenameAlbumArtistFallsBackToArtist(t *testing.T) {
	song := &model.Song{
		Name:   "没地址的信",
		Artist: "阮俊霖",
		Extra:  map[string]string{"albumArtist": "  "},
	}
	got := BuildDownloadFilename(song, "mp3", "{album_artist} - {name}")
	want := "阮俊霖 - 没地址的信.mp3"
	if got != want {
		t.Fatalf("BuildDownloadFilename() = %q, want %q", got, want)
	}
}

func TestBuildDownloadFilenameTrackNumber(t *testing.T) {
	baseSong := func(extra map[string]string) *model.Song {
		return &model.Song{
			ID:     "12345",
			Source: "netease",
			Name:   "没地址的信",
			Artist: "阮俊霖",
			Album:  "专辑/测试",
			Extra:  extra,
		}
	}

	tests := []struct {
		name     string
		extra    map[string]string
		template string
		want     string
	}{
		{
			name:     "pads single digit track number",
			extra:    map[string]string{"track": "1"},
			template: "{track} - {artist} - {name}",
			want:     "01 - 阮俊霖 - 没地址的信.flac",
		},
		{
			name:     "supports track in album subdirectory template",
			extra:    map[string]string{"album_artist": "群星/合辑", "track": "12"},
			template: "{album_artist}/{album}/{track}. {name}",
			want:     filepath.Join("群星_合辑", "专辑_测试", "12. 没地址的信.flac"),
		},
		{
			name:     "parses slash total format",
			extra:    map[string]string{"track": "3/12"},
			template: "{track} - {name}.{ext}",
			want:     "03 - 没地址的信.flac",
		},
		{
			name:     "preserves explicit three-digit padding",
			extra:    map[string]string{"track": "003"},
			template: "{track} - {name}",
			want:     "003 - 没地址的信.flac",
		},
		{
			name:     "caps excessive leading zeros",
			extra:    map[string]string{"track": "0000007"},
			template: "{track} - {name}",
			want:     "07 - 没地址的信.flac",
		},
		{
			name:     "reads alias extra keys",
			extra:    map[string]string{"track_number": "5"},
			template: "{track}_{name}",
			want:     "05_没地址的信.flac",
		},
		{
			name:     "omits leading track and dash separator when unavailable",
			extra:    nil,
			template: "{track} - {artist} - {name}",
			want:     "阮俊霖 - 没地址的信.flac",
		},
		{
			name:     "omits leading track and dot separator when unavailable",
			extra:    map[string]string{"track": "0"},
			template: "{track}. {name}",
			want:     "没地址的信.flac",
		},
		{
			name:     "omits leading track and underscore separator when unavailable",
			extra:    map[string]string{"track": "abc"},
			template: "{track}_{name}",
			want:     "没地址的信.flac",
		},
		{
			name:     "omits middle track without double separators",
			extra:    nil,
			template: "{artist} - {track} - {name}",
			want:     "阮俊霖 - 没地址的信.flac",
		},
		{
			name:     "omits trailing track before extension token",
			extra:    nil,
			template: "{name} - {track}.{ext}",
			want:     "没地址的信.flac",
		},
		{
			name:     "omits track inside subdirectory filename when unavailable",
			extra:    map[string]string{"album_artist": "群星/合辑"},
			template: "{album_artist}/{album}/{track} - {name}.{ext}",
			want:     filepath.Join("群星_合辑", "专辑_测试", "没地址的信.flac"),
		},
		{
			name:     "track-only template with ext falls back to default",
			extra:    nil,
			template: "{track}.{ext}",
			want:     "阮俊霖 - 没地址的信.flac",
		},
		{
			name:     "track-only template falls back to default",
			extra:    nil,
			template: "{track} - ",
			want:     "阮俊霖 - 没地址的信.flac",
		},
		{
			name:     "empty track directory segment is skipped",
			extra:    nil,
			template: "{track}/{name}",
			want:     "没地址的信.flac",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			song := baseSong(tt.extra)
			if got := BuildDownloadFilename(song, "flac", tt.template); got != tt.want {
				t.Fatalf("BuildDownloadFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildDownloadFilenameEmptyFinalSegmentFallback(t *testing.T) {
	song := &model.Song{
		Name:   "没地址的信",
		Artist: "阮俊霖",
		Album:  "",
	}

	tests := []struct {
		name     string
		template string
		ext      string
		want     string
	}{
		{
			name:     "empty album with ext token falls back to default filename",
			template: "{album}.{ext}",
			ext:      "flac",
			want:     "阮俊霖 - 没地址的信.flac",
		},
		{
			name:     "empty trailing album segment preserves parent dir and falls back",
			template: "{artist}/{album}",
			ext:      "mp3",
			want:     filepath.Join("阮俊霖", "阮俊霖 - 没地址的信.mp3"),
		},
		{
			name:     "empty trailing album segment with ext token preserves parent dir",
			template: "{artist}/{album}.{ext}",
			ext:      "mp3",
			want:     filepath.Join("阮俊霖", "阮俊霖 - 没地址的信.mp3"),
		},
		{
			name:     "traversal-only template falls back instead of bare extension",
			template: "../..",
			ext:      "mp3",
			want:     "阮俊霖 - 没地址的信.mp3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BuildDownloadFilename(song, tt.ext, tt.template); got != tt.want {
				t.Fatalf("BuildDownloadFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildDownloadFilenamePreservesDistinctNonEmptyStems(t *testing.T) {
	first := &model.Song{
		Name:   "Song",
		Artist: "A",
		Album:  "Live",
	}
	second := &model.Song{
		Name:   "Song.Live",
		Artist: "A",
		Album:  "",
	}

	templates := []string{
		"{artist}/{name}.{album}.{ext}",
		"{artist}/{name}.{album}",
	}
	for _, tmpl := range templates {
		t.Run(tmpl, func(t *testing.T) {
			gotFirst := BuildDownloadFilename(first, "flac", tmpl)
			gotSecond := BuildDownloadFilename(second, "flac", tmpl)
			wantFirst := filepath.Join("A", "Song.Live.flac")
			wantSecond := filepath.Join("A", "Song.Live..flac")
			if gotFirst != wantFirst {
				t.Fatalf("first path = %q, want %q", gotFirst, wantFirst)
			}
			if gotSecond != wantSecond {
				t.Fatalf("second path = %q, want %q", gotSecond, wantSecond)
			}
			if gotFirst == gotSecond {
				t.Fatalf("paths collided: %q", gotFirst)
			}
		})
	}
}

func TestSaveDownloadedSongToFileCreatesTemplateSubdirectories(t *testing.T) {
	dir := t.TempDir()
	result := &DownloadedSong{
		Data:     []byte("audio"),
		Filename: filepath.Join("阮俊霖", "专辑", "没地址的信.flac"),
	}

	saved, err := saveDownloadedSongToFile(result, dir)
	if err != nil {
		t.Fatal(err)
	}

	wantPath := filepath.Join(dir, "阮俊霖", "专辑", "没地址的信.flac")
	if saved.SavedPath != wantPath {
		t.Fatalf("SavedPath = %q, want %q", saved.SavedPath, wantPath)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "audio" {
		t.Fatalf("saved data = %q, want audio", string(data))
	}
}

func TestSaveDownloadedSongAvoidsFallbackCollisionInBothOrders(t *testing.T) {
	albumTrack := &model.Song{
		Name:   "Intro",
		Artist: "A",
		Album:  "A - Live",
	}
	fallbackTrack := &model.Song{
		Name:   "Live",
		Artist: "A",
		Album:  "",
	}

	templates := []string{
		"{artist}/{album}.{ext}",
		"{artist}/{album}",
	}
	orders := []struct {
		name   string
		first  *model.Song
		second *model.Song
		data1  string
		data2  string
	}{
		{
			name:   "album-first-then-fallback",
			first:  albumTrack,
			second: fallbackTrack,
			data1:  "intro-audio",
			data2:  "live-audio",
		},
		{
			name:   "fallback-first-then-album",
			first:  fallbackTrack,
			second: albumTrack,
			data1:  "live-audio",
			data2:  "intro-audio",
		},
	}

	for _, tmpl := range templates {
		for _, order := range orders {
			t.Run(tmpl+"_"+order.name, func(t *testing.T) {
				dir := t.TempDir()
				res1 := &DownloadedSong{
					Data:     []byte(order.data1),
					Filename: BuildDownloadFilename(order.first, "flac", tmpl),
				}
				res2 := &DownloadedSong{
					Data:     []byte(order.data2),
					Filename: BuildDownloadFilename(order.second, "flac", tmpl),
				}

				saved1, err := saveDownloadedSongToFileWithLyricSidecar(res1, dir, false)
				if err != nil {
					t.Fatalf("first save failed: %v", err)
				}
				saved2, err := saveDownloadedSongToFileWithLyricSidecar(res2, dir, false)
				if err != nil {
					t.Fatalf("second save failed: %v", err)
				}

				if saved1.SavedPath == saved2.SavedPath {
					t.Fatalf("both saves wrote to the same path %q", saved1.SavedPath)
				}
				got1, err := os.ReadFile(saved1.SavedPath)
				if err != nil {
					t.Fatalf("read first saved file: %v", err)
				}
				got2, err := os.ReadFile(saved2.SavedPath)
				if err != nil {
					t.Fatalf("read second saved file: %v", err)
				}
				if string(got1) != order.data1 {
					t.Fatalf("first file content = %q, want %q", string(got1), order.data1)
				}
				if string(got2) != order.data2 {
					t.Fatalf("second file content = %q, want %q", string(got2), order.data2)
				}
			})
		}
	}
}

func TestCommitDownloadTempFileConcurrentWithoutHardLinks(t *testing.T) {
	t.Run("retries next suffix when concurrent writer creates target", func(t *testing.T) {
		dir := t.TempDir()
		origLink := linkDownloadFile
		origOpen := openExclusiveDownloadFile
		t.Cleanup(func() {
			linkDownloadFile = origLink
			openExclusiveDownloadFile = origOpen
		})

		targetPath := filepath.Join(dir, "Song.flac")
		linkDownloadFile = func(oldname, newname string) error {
			return errors.ErrUnsupported
		}
		injected := false
		openExclusiveDownloadFile = func(path string) (*os.File, error) {
			if path == targetPath && !injected {
				injected = true
				if err := os.WriteFile(targetPath, []byte("other-writer-audio"), 0644); err != nil {
					t.Fatalf("inject concurrent file: %v", err)
				}
			}
			return origOpen(path)
		}

		saved, err := saveDownloadedSongToFileWithLyricSidecar(&DownloadedSong{
			Data:     []byte("new-audio"),
			Filename: "Song.flac",
		}, dir, false)
		if err != nil {
			t.Fatalf("save failed: %v", err)
		}
		wantSecond := filepath.Join(dir, "Song (2).flac")
		if saved.SavedPath != wantSecond {
			t.Fatalf("SavedPath = %q, want %q", saved.SavedPath, wantSecond)
		}
		gotFirst, err := os.ReadFile(targetPath)
		if err != nil {
			t.Fatalf("read existing file: %v", err)
		}
		if string(gotFirst) != "other-writer-audio" {
			t.Fatalf("existing file overwritten: got %q", string(gotFirst))
		}
		gotSecond, err := os.ReadFile(saved.SavedPath)
		if err != nil {
			t.Fatalf("read second file: %v", err)
		}
		if string(gotSecond) != "new-audio" {
			t.Fatalf("second file content = %q, want new-audio", string(gotSecond))
		}
	})

	t.Run("returns explicit error when exclusive create is unsupported", func(t *testing.T) {
		dir := t.TempDir()
		origLink := linkDownloadFile
		origOpen := openExclusiveDownloadFile
		t.Cleanup(func() {
			linkDownloadFile = origLink
			openExclusiveDownloadFile = origOpen
		})

		linkDownloadFile = func(oldname, newname string) error {
			return errors.ErrUnsupported
		}
		openExclusiveDownloadFile = func(path string) (*os.File, error) {
			return nil, errors.ErrUnsupported
		}

		_, err := saveDownloadedSongToFileWithLyricSidecar(&DownloadedSong{
			Data:     []byte("new-audio"),
			Filename: "Song.flac",
		}, dir, false)
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Fatalf("err = %v, want errors.ErrUnsupported", err)
		}
	})
}

func TestSaveDownloadedSongAvoidsCrossFormatLyricCollision(t *testing.T) {
	intro := &model.Song{
		Name:   "Intro",
		Artist: "A",
		Album:  "A - Live",
	}
	live := &model.Song{
		Name:   "Live",
		Artist: "A",
		Album:  "",
	}

	orders := []struct {
		name      string
		first     *model.Song
		firstExt  string
		firstLrc  string
		second    *model.Song
		secondExt string
		secondLrc string
	}{
		{
			name:      "flac-first-then-mp3",
			first:     intro,
			firstExt:  "flac",
			firstLrc:  "[00:01.00]intro lyric",
			second:    live,
			secondExt: "mp3",
			secondLrc: "[00:01.00]live lyric",
		},
		{
			name:      "mp3-first-then-flac",
			first:     live,
			firstExt:  "mp3",
			firstLrc:  "[00:01.00]live lyric",
			second:    intro,
			secondExt: "flac",
			secondLrc: "[00:01.00]intro lyric",
		},
	}

	for _, tc := range orders {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			res1 := &DownloadedSong{
				Data:     []byte("audio-1"),
				Filename: BuildDownloadFilename(tc.first, tc.firstExt, "{album}.{ext}"),
				Lyric:    tc.firstLrc,
			}
			res2 := &DownloadedSong{
				Data:     []byte("audio-2"),
				Filename: BuildDownloadFilename(tc.second, tc.secondExt, "{album}.{ext}"),
				Lyric:    tc.secondLrc,
			}

			saved1, err := saveDownloadedSongToFileWithLyricSidecar(res1, dir, true)
			if err != nil {
				t.Fatalf("first save failed: %v", err)
			}
			saved2, err := saveDownloadedSongToFileWithLyricSidecar(res2, dir, true)
			if err != nil {
				t.Fatalf("second save failed: %v", err)
			}

			if saved1.LyricPath == "" || saved2.LyricPath == "" {
				t.Fatalf("missing lyric paths: first=%q second=%q", saved1.LyricPath, saved2.LyricPath)
			}
			if saved1.LyricPath == saved2.LyricPath {
				t.Fatalf("both tracks shared lyric path %q", saved1.LyricPath)
			}
			if saved2.Warning != "" {
				t.Fatalf("unexpected second warning: %q", saved2.Warning)
			}

			wantLrc1 := strings.TrimSuffix(saved1.SavedPath, filepath.Ext(saved1.SavedPath)) + ".lrc"
			wantLrc2 := strings.TrimSuffix(saved2.SavedPath, filepath.Ext(saved2.SavedPath)) + ".lrc"
			if saved1.LyricPath != wantLrc1 || saved2.LyricPath != wantLrc2 {
				t.Fatalf("lyric paths do not match audio stems: (%q, %q) vs (%q, %q)", saved1.LyricPath, saved2.LyricPath, wantLrc1, wantLrc2)
			}

			lrcData1, err := os.ReadFile(saved1.LyricPath)
			if err != nil {
				t.Fatalf("read first lyric: %v", err)
			}
			lrcData2, err := os.ReadFile(saved2.LyricPath)
			if err != nil {
				t.Fatalf("read second lyric: %v", err)
			}
			if string(lrcData1) != StandardLRCForExport(tc.firstLrc) {
				t.Fatalf("first lyric = %q, want %q", string(lrcData1), StandardLRCForExport(tc.firstLrc))
			}
			if string(lrcData2) != StandardLRCForExport(tc.secondLrc) {
				t.Fatalf("second lyric = %q, want %q", string(lrcData2), StandardLRCForExport(tc.secondLrc))
			}
		})
	}
}

func TestConcurrentAudioFormatsReserveSeparateLyricNames(t *testing.T) {
	newDownloadDedupTestDB(t)
	dir := t.TempDir()
	link := linkDownloadFile
	t.Cleanup(func() { linkDownloadFile = link })
	// Interleave a second writer after the sibling check, before publication.
	var second *DownloadedSong
	linkDownloadFile = func(old, dest string) error {
		linkDownloadFile = link
		var err error
		second, err = saveDownloadedSongToFileWithLyricSidecar(&DownloadedSong{
			Filename: "Same.mp3", Data: []byte("two"), Lyric: "[00:01.00]two",
		}, dir, true)
		if err != nil {
			return err
		}
		return link(old, dest)
	}
	first, err := saveDownloadedSongToFileWithLyricSidecar(&DownloadedSong{
		Filename: "Same.flac", Data: []byte("one"), Lyric: "[00:01.00]one",
	}, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if second == nil || first.LyricPath == second.LyricPath {
		t.Fatal("concurrent downloads shared a lyric path")
	}
	for _, song := range []*DownloadedSong{first, second} {
		if data, err := os.ReadFile(song.LyricPath); err != nil || string(data) != StandardLRCForExport(song.Lyric) {
			t.Fatalf("%s has wrong lyrics %q: %v", song.Filename, data, err)
		}
	}
}

func TestAudioWithoutLyricsAvoidsExistingSidecar(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"Same.flac", "Same.lrc", "Same (2).lrc"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := saveDownloadedSongToFileWithLyricSidecar(&DownloadedSong{Filename: "Same.mp3", Data: []byte("two")}, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Filename != "Same (3).mp3" || saved.LyricPath != "" {
		t.Fatalf("unexpected association: %+v", saved)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 4 {
		t.Fatalf("unexpected temporary files: %v %v", entries, err)
	}
}

func TestLiveMiguHighestQualityDownload(t *testing.T) {
	cookie := os.Getenv("MIGU_TEST_COOKIE")
	if cookie == "" {
		t.Skip("set MIGU_TEST_COOKIE to run the live Migu download test")
	}

	CM.SetAll(map[string]string{"migu": cookie})
	t.Cleanup(func() { CM.SetAll(map[string]string{"migu": ""}) })

	song := &model.Song{
		Source:  "migu",
		ID:      "600919000009811300|2|Z3D",
		AlbumID: "1138997327",
		Extra: map[string]string{
			"content_id":    "600919000009811300",
			"resource_type": "2",
			"format_type":   "Z3D",
			"copyright_id":  "6005861HZLK",
			"song_id":       "1138997181",
			"album_id":      "1138997327",
		},
	}

	data, err := FetchDecryptedMiguAudio(song)
	if err != nil {
		t.Fatalf("FetchDecryptedMiguAudio() error = %v", err)
	}
	if len(data) < 16 {
		t.Fatalf("downloaded data is too short: %d", len(data))
	}
	if !bytes.HasPrefix(data, []byte("RIFF")) &&
		!bytes.HasPrefix(data, []byte("fLaC")) &&
		!bytes.HasPrefix(data, []byte("ID3")) &&
		!(data[0] == 0xFF && data[1]&0xE0 == 0xE0) {
		t.Fatalf("downloaded data is not a supported audio stream")
	}
}
