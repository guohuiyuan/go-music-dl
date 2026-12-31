package core

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/dhowden/tag"
	"github.com/guohuiyuan/music-lib/model"
)

func TestMP3ReleaseYearIsPreserved(t *testing.T) {
	audio := []byte{0xff, 0xfb, 0x90, 0x64, 0, 0, 0, 0}
	for _, date := range []string{"1992-02-14", "2026"} {
		song := &model.Song{Ext: "mp3", Name: "Fixture", Extra: map[string]string{"publish_time": date}}
		out, err := EmbedSongMetadata(audio, song, "", nil, "")
		if err != nil {
			t.Fatal(err)
		}
		m, err := tag.ReadFrom(bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		if m.Year() != 1992 || bytes.Count(out, []byte("TYER")) != 1 {
			t.Fatalf("year=%d, want 1992 without duplicate frames", m.Year())
		}
		audio = out
	}
}

func TestMetadataYear(t *testing.T) {
	for raw, want := range map[string]string{"2022": "2022", "2021-01-01": "2021", "2020-12": "2020", "2015-09-10T10:30:00Z": "2015", "0000-00-00": "", "1999-15-01": "", "1234567890": "", "": ""} {
		if got := metadataYear(&model.Song{Extra: map[string]string{"release_date": raw}}); got != want {
			t.Errorf("%q: got %q want %q", raw, got, want)
		}
	}
}

func TestQQLegacyReleaseYear(t *testing.T) {
	for raw, want := range map[string]string{
		"946656000": "2000", "946656000000": "2000",
		"1609430400": "2021", "1609430400000": "2021",
		"1992-02-14 00:00:00": "1992", "0": "", "20241301": "", "unknown": "",
	} {
		for _, key := range []string{"publish_time", "pubtime"} {
			song := &model.Song{Source: "qq", Extra: map[string]string{key: raw}}
			if got := metadataYear(song); got != want {
				t.Errorf("%s=%q: got %q want %q", key, raw, got, want)
			}
		}
	}
}

func TestQQAlbumCoverAndYearEmbedded(t *testing.T) {
	const prefix = "https://y.gtimg.cn/music/photo_new/T002R"
	const large = prefix + "800x800M000abc123.jpg"
	var cover bytes.Buffer
	if err := jpeg.Encode(&cover, image.NewGray(image.Rect(0, 0, 800, 800)), nil); err != nil {
		t.Fatal(err)
	}
	for _, song := range []*model.Song{
		{Cover: prefix + "150x150M000abc123.jpg?max_age=60"},
		{Cover: large},
		{Extra: map[string]string{"album_mid": "abc123"}},
		{Extra: map[string]string{"albummid": "abc123"}},
	} {
		song.Source = "qq"
		if song.Extra == nil {
			song.Extra = map[string]string{}
		}
		song.Extra["pubtime"] = "946656000"
		fillQQMetadata(song, true)
		data, mime := downloadCover(song, func(url, _, _ string, _ int64) ([]byte, string, error) {
			if url != large {
				t.Fatalf("unexpected cover URL %s", url)
			}
			return cover.Bytes(), "image/jpeg", nil
		})
		out, err := EmbedSongMetadata([]byte{0xff, 0xfb, 0x90, 0x64}, song, "", data, mime)
		if err != nil {
			t.Fatal(err)
		}
		meta, err := tag.ReadFrom(bytes.NewReader(out))
		if err != nil || meta.Year() != 2000 || meta.Picture() == nil || !bytes.Equal(meta.Picture().Data, cover.Bytes()) {
			t.Fatalf("expected year 2000 and 800px artwork for %+v, err=%v", song, err)
		}
	}
	if mid := qqAlbumMID(&model.Song{Extra: map[string]string{"album_mid": "abc/../bad"}}); mid != "" {
		t.Fatalf("invalid album MID accepted: %q", mid)
	}
}

func TestQQEmbeddedCoverFallback(t *testing.T) {
	const thumbnail = "https://y.gtimg.cn/music/photo_new/T002R300x300M000abc123.jpg"
	const large = "https://y.gtimg.cn/music/photo_new/T002R800x800M000abc123.jpg"
	for _, tc := range []struct {
		source    string
		size      int
		wantCalls string
	}{
		{"qq", 800, large}, {"qq", 0, large + " " + thumbnail}, {"qq", 100, large + " " + thumbnail}, {"netease", 800, thumbnail},
	} {
		var calls []string
		song := &model.Song{Source: tc.source, Cover: thumbnail}
		data, _ := downloadCover(song, func(url, _, _ string, _ int64) ([]byte, string, error) {
			calls = append(calls, url)
			if url == thumbnail {
				return []byte("fallback"), "image/jpeg", nil
			}
			if tc.size == 0 {
				return nil, "", errors.New("not available")
			}
			var img bytes.Buffer
			if err := jpeg.Encode(&img, image.NewGray(image.Rect(0, 0, tc.size, tc.size)), nil); err != nil {
				t.Fatal(err)
			}
			return img.Bytes(), "image/jpeg", nil
		})
		if strings.Join(calls, " ") != tc.wantCalls || song.Cover != thumbnail || (string(data) == "fallback") != (tc.wantCalls != large) {
			t.Fatalf("unexpected cover choice: %+v calls=%v", tc, calls)
		}
	}
}

type fixtureMetadataSource struct {
	sourceClient
	url string
}

func (s fixtureMetadataSource) GetDownloadURLWithQuality(*model.Song, string) (string, error) {
	return s.url, nil
}
func (s fixtureMetadataSource) GetLyrics(*model.Song) (string, error) {
	return "[00:01.00]A[00:01.50]B[00:02.00]", nil
}

func TestDownloadFLACUsesLyricSettingsAndReleaseYear(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	audio, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=8000:cl=mono", "-t", "0.05", "-f", "flac", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "fixture.flac", time.Time{}, bytes.NewReader(audio))
	}))
	defer srv.Close()
	setLyricSidecarSettingForTest(t, true)
	orig := audioQualitySources["qq"]
	defer func() { audioQualitySources["qq"] = orig }()
	fake := orig
	fake.provider = func(string) sourceClient { return fixtureMetadataSource{url: srv.URL} }
	audioQualitySources["qq"] = fake
	// The catalog says MP3, but the selected quality returned FLAC.
	song := &model.Song{Source: "qq", ID: "fixture", Name: "Fixture", Ext: "mp3", Extra: map[string]string{"publish_time": "1992-02-14"}}
	for _, mode := range []string{LyricSaveLine, LyricSaveWord} {
		settings := GetWebSettings()
		settings.LyricSaveFormat = mode
		if err := SaveWebSettings(settings); err != nil {
			t.Fatal(err)
		}
		dl, err := SaveSongToFile(song, t.TempDir(), false, true)
		if err != nil {
			t.Fatal(err)
		}
		if dl.Ext != "flac" || !bytes.HasPrefix(dl.Data, []byte("fLaC")) || song.Ext != "mp3" {
			t.Fatal("metadata must use the actual FLAC container without mutating the catalog song")
		}
		meta, err := tag.ReadFrom(bytes.NewReader(dl.Data))
		if err != nil {
			t.Fatal(err)
		}
		sidecar, err := os.ReadFile(dl.LyricPath)
		if err != nil {
			t.Fatal(err)
		}
		want := "[00:01.00]AB"
		if mode == LyricSaveWord {
			want = "[00:01.00]<00:01.00>A<00:01.50>B<00:02.00>"
		}
		if meta.Year() != 1992 || meta.Lyrics() != want || strings.TrimSpace(string(sidecar)) != want || dl.Lyric != "[00:01.00]A[00:01.50]B[00:02.00]" {
			t.Fatalf("%s: year=%d lyrics=%q file=%q raw=%q warning=%q", mode, meta.Year(), meta.Lyrics(), sidecar, dl.Lyric, dl.Warning)
		}
	}
}
