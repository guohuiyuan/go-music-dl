package core

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDetectAudioExtBySignature(t *testing.T) {
	id3Flac := append([]byte{'I', 'D', '3', 0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x04, 'T', 'A', 'G', 'S'}, []byte{'f', 'L', 'a', 'C', 0x00}...)
	id3FooterFlac := append([]byte{'I', 'D', '3', 0x04, 0x00, 0x10, 0x00, 0x00, 0x00, 0x02, 'A', 'B', '3', 'D', 'I', 0x04, 0x00, 0x10, 0x00, 0x00, 0x00, 0x02}, []byte{'f', 'L', 'a', 'C', 0x00}...)
	id3Mp3 := append([]byte{'I', 'D', '3', 0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x02, 0x00, 0x00}, []byte{0xFF, 0xFB, 0x90, 0x64}...)

	tests := []struct {
		name string
		data []byte
		want string
	}{
		{name: "flac", data: []byte{'f', 'L', 'a', 'C', 0x00}, want: "flac"},
		{name: "wav", data: []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'A', 'V', 'E', 'f', 'm', 't', ' '}, want: "wav"},
		{name: "riff webp is not wav", data: []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P'}, want: ""},
		{name: "truncated riff is not wav", data: []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00}, want: ""},
		{name: "id3 mp3", data: []byte{'I', 'D', '3', 0x04}, want: "mp3"},
		{name: "id3 tagged mp3", data: id3Mp3, want: "mp3"},
		{name: "id3 tagged flac", data: id3Flac, want: "flac"},
		{name: "id3v2.4 footer tagged flac", data: id3FooterFlac, want: "flac"},
		{name: "mpeg1 layer3 sync", data: []byte{0xFF, 0xFB, 0x90, 0x64}, want: "mp3"},
		{name: "mpeg2 layer3 sync", data: []byte{0xFF, 0xF3, 0x48, 0xC4}, want: "mp3"},
		{name: "adts aac is not mp3", data: []byte{0xFF, 0xF1, 0x50, 0x80}, want: ""},
		{name: "reserved mpeg version is not mp3", data: []byte{0xFF, 0xEB, 0x90, 0x64}, want: ""},
		{name: "unknown", data: []byte("not-audio"), want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DetectAudioExtBySignature(tc.data); got != tc.want {
				t.Fatalf("DetectAudioExtBySignature() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDetectAudioExtWAVContentTypeAndMime(t *testing.T) {
	wavHeader := []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'A', 'V', 'E', 'f', 'm', 't', ' '}
	if got := DetectAudioExt(wavHeader); got != "wav" {
		t.Fatalf("DetectAudioExt(wav) = %q, want %q", got, "wav")
	}

	for _, contentType := range []string{
		"audio/wav",
		"audio/x-wav; charset=binary",
		"audio/wave",
		"audio/vnd.wave",
	} {
		if got := DetectAudioExtByContentType(contentType); got != "wav" {
			t.Fatalf("DetectAudioExtByContentType(%q) = %q, want %q", contentType, got, "wav")
		}
	}

	for _, ext := range []string{"wav", "WAV"} {
		if got := AudioMimeByExt(ext); got != "audio/wav" {
			t.Fatalf("AudioMimeByExt(%q) = %q, want %q", ext, got, "audio/wav")
		}
	}
}

func TestParseContentRangeTotal(t *testing.T) {
	total, ok := parseContentRangeTotal("bytes 0-15/61520341")
	if !ok {
		t.Fatal("parseContentRangeTotal() ok = false")
	}
	if total != 61520341 {
		t.Fatalf("parseContentRangeTotal() = %d, want 61520341", total)
	}
}

func TestRangeProbeDetectsAudioWithoutMime(t *testing.T) {
	for _, tc := range []struct{ ext, mime, data string }{
		{"wav", "audio/wav", "RIFF\x24\x00\x00\x00WAVEfmt data"},
		{"wma", "audio/x-ms-wma", "\x30\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa\x00\x62\xce\x6c"},
		{"m4a", "audio/mp4", "\x00\x00\x00\x14ftypM4A "},
		{"flac", "audio/flac", "fLaC"},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				http.ServeContent(w, r, "track", time.Time{}, bytes.NewReader([]byte(tc.data)))
			}))
			defer server.Close()
			fetch, handled, err := NewSourceRangeFetch(server.URL, "qq", "bytes=1-3")
			if err != nil || !handled {
				t.Fatalf("range probe: handled=%v err=%v", handled, err)
			}
			if fetch.Ext != tc.ext || fetch.ContentType != tc.mime {
				t.Fatalf("got %q (%s), want %q (%s)", fetch.Ext, fetch.ContentType, tc.ext, tc.mime)
			}
			var body bytes.Buffer
			if err := fetch.WriteRangeTo(&body); err != nil || body.String() != tc.data[1:4] {
				t.Fatalf("requested range: body=%x err=%v", body.Bytes(), err)
			}
		})
	}
}

func TestFetchBytesWithMimeUsesRangeDownload(t *testing.T) {
	payload := append([]byte{'f', 'L', 'a', 'C'}, bytes.Repeat([]byte("audio"), 4096)...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "song.flac", time.Now(), bytes.NewReader(payload))
	}))
	defer server.Close()

	data, contentType, err := FetchBytesWithMime(server.URL, "netease")
	if err != nil {
		t.Fatalf("FetchBytesWithMime returned error: %v", err)
	}
	if !bytes.Equal(data, payload) {
		t.Fatalf("FetchBytesWithMime data mismatch: got %d bytes want %d", len(data), len(payload))
	}
	if contentType == "" {
		t.Fatal("FetchBytesWithMime returned empty content type")
	}
}

func TestFetchBytesWithMimeRejectsPartialFallback(t *testing.T) {
	t.Run("rejects 206 partial response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Range") != "" {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("probe"))
				return
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Header().Set("Content-Range", "bytes 0-3/100")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("part"))
		}))
		defer server.Close()

		if _, _, err := FetchBytesWithMime(server.URL, "netease"); err == nil {
			t.Fatal("FetchBytesWithMime() accepted HTTP 206 partial response on non-range fallback GET")
		}
	})

	t.Run("accepts 200 full response", func(t *testing.T) {
		want := []byte{'f', 'L', 'a', 'C', 0x00, 0x01, 0x02, 0x03}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "audio/flac")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(want)
		}))
		defer server.Close()

		got, contentType, err := FetchBytesWithMime(server.URL, "netease")
		if err != nil {
			t.Fatalf("FetchBytesWithMime() returned error on 200 fallback: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("FetchBytesWithMime() data = %x, want %x", got, want)
		}
		if contentType != "audio/flac" {
			t.Fatalf("FetchBytesWithMime() contentType = %q, want %q", contentType, "audio/flac")
		}
	})
}
