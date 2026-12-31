package core

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guohuiyuan/music-lib/model"
)

// setupWebDAVDirectTest isolates the config DB and returns settings pointing at
// a fake WebDAV server. Audio download paths are not exercised here; only the
// cloud probe and skip logic are tested to avoid hitting real music sources.
func setupWebDAVDirectTest(t *testing.T, existing []string) *webdavProbeServer {
	t.Helper()
	baseDir := t.TempDir()
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(baseDir, "data", "settings.db"))
	t.Setenv("MUSIC_DL_COOKIE_FILE", filepath.Join(baseDir, "data", "cookies.json"))
	resetConfigStateForTest()
	t.Cleanup(resetConfigStateForTest)

	rec := newWebDAVProbeServer(t, existing)
	settings := WebSettings{
		WebDAVEnabled:         true,
		WebDAVURL:             rec.server.URL + "/dav",
		WebDAVUsername:        rec.user,
		WebDAVPassword:        rec.pass,
		WebDAVDir:             "music",
		WebDAVDirectOnly:      true,
		DownloadLyricsToLocal: true,
	}
	if err := SaveWebSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	return rec
}

type webdavProbeServer struct {
	t        *testing.T
	server   *httptest.Server
	user     string
	pass     string
	existing map[string]bool
	head     []string
}

func newWebDAVProbeServer(t *testing.T, existing []string) *webdavProbeServer {
	r := &webdavProbeServer{
		t:        t,
		user:     "test",
		pass:     "123456",
		existing: map[string]bool{},
	}
	for _, p := range existing {
		r.existing[p] = true
	}
	r.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		user, pass, ok := req.BasicAuth()
		if !ok || user != r.user || pass != r.pass {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if req.Method == http.MethodHead {
			r.head = append(r.head, req.URL.Path)
			if r.existing[req.URL.Path] {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if req.Method == "PROPFIND" {
			// 模拟支持 PROPFIND 的 WebDAV 服务器：Depth:1 列出目录内文件。
			files := []string{}
			for p := range r.existing {
				if path.Dir(p) == path.Clean(req.URL.Path) {
					files = append(files, path.Base(p))
				}
			}
			var entries strings.Builder
			for _, name := range files {
				entries.WriteString(`<D:response><D:href>`)
				entries.WriteString(path.Join(req.URL.Path, name))
				entries.WriteString(`</D:href><D:propstat><D:prop></D:prop></D:propstat></D:response>`)
			}
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">` + entries.String() + `</D:multistatus>`))
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
	t.Cleanup(r.server.Close)
	return r
}

func TestWebDAVFileExistsProbesConfiguredPath(t *testing.T) {
	rec := setupWebDAVDirectTest(t, []string{"/dav/music/song.flac"})
	settings := WebSettings{
		WebDAVEnabled:  true,
		WebDAVURL:      rec.server.URL + "/dav",
		WebDAVUsername: rec.user,
		WebDAVPassword: rec.pass,
		WebDAVDir:      "music",
	}

	if ok, err := webDAVFileExists(settings, "song.flac"); err != nil || !ok {
		t.Fatalf("expected probe to find existing remote file (ok=%v, err=%v)", ok, err)
	}
	if ok, err := webDAVFileExists(settings, "missing.flac"); err != nil || ok {
		t.Fatalf("expected probe to miss non-existing remote file (ok=%v, err=%v)", ok, err)
	}
	if len(rec.head) == 0 {
		t.Fatal("expected HEAD requests against the remote server")
	}
}

func TestDownloadSongToWebDAVOnlySkipsWhenCloudFileExists(t *testing.T) {
	rec := setupWebDAVDirectTest(t, nil)
	song := &model.Song{ID: "2", Source: "netease", Name: "Existing Song", Artist: "Tester"}
	base := strings.TrimSpace(BuildDownloadFilename(&model.Song{Name: "Existing Song", Artist: "Tester"}, "", ""))
	if base == "" {
		t.Fatal("probe base name should not be empty")
	}
	for _, ext := range []string{".flac", ".mp3", ".m4a", ".wav", ".ogg", ".wma"} {
		rec.existing["/dav/music/"+base+ext] = true
	}

	result, err := DownloadSongToWebDAVOnly(song, false, false, "")
	if err != nil {
		t.Fatalf("DownloadSongToWebDAVOnly: %v", err)
	}
	if !result.Skipped {
		t.Fatal("expected skip when cloud file exists")
	}
	if !strings.Contains(result.Warning, "WebDAV") {
		t.Fatalf("skip warning should mention WebDAV, got %q", result.Warning)
	}
}

// 含 {ext} 的模板必须把扩展名传进 BuildDownloadFilename，否则探测会拼出
// "xx..flac" 双点文件名导致云端去重失效。
func TestDownloadSongToWebDAVOnlySkipsWithExtTemplate(t *testing.T) {
	song := &model.Song{ID: "3", Source: "netease", Name: "Ext Song", Artist: "Tester"}
	tmpl := "{artist} - {name}.{ext}"
	existing := BuildDownloadFilename(song, "flac", tmpl)
	if !strings.HasSuffix(existing, ".flac") || strings.Contains(existing, "..") {
		t.Fatalf("unexpected probe name %q", existing)
	}
	rec := setupWebDAVDirectTest(t, nil)
	rec.existing["/dav/music/"+existing] = true

	result, err := DownloadSongToWebDAVOnly(song, false, false, tmpl)
	if err != nil {
		t.Fatalf("DownloadSongToWebDAVOnly: %v", err)
	}
	if !result.Skipped {
		t.Fatalf("expected skip for existing cloud file %q", existing)
	}
	if result.Filename != existing {
		t.Fatalf("probe hit mismatch: got %q want %q", result.Filename, existing)
	}
}

// 服务器支持 PROPFIND 时，探测用目录清单命中，不应逐个发 HEAD。
func TestDownloadSongToWebDAVOnlyUsesPropfindListing(t *testing.T) {
	song := &model.Song{ID: "4", Source: "netease", Name: "Prop Song", Artist: "Tester"}
	existing := BuildDownloadFilename(song, "m4a", "")
	rec := setupWebDAVDirectTest(t, nil)
	rec.existing["/dav/music/"+existing] = true

	result, err := DownloadSongToWebDAVOnly(song, false, false, "")
	if err != nil {
		t.Fatalf("DownloadSongToWebDAVOnly: %v", err)
	}
	if !result.Skipped {
		t.Fatalf("expected skip via PROPFIND listing for %q", existing)
	}
	if len(rec.head) != 0 {
		t.Fatalf("expected no HEAD fallback when PROPFIND works, got %d HEADs: %v", len(rec.head), rec.head)
	}
}

func TestDownloadSongToWebDAVOnlyReportsFallbackFilenameConflict(t *testing.T) {
	intro := &model.Song{ID: "10", Source: "netease", Name: "Intro", Artist: "A", Album: "A - Live"}
	live := &model.Song{ID: "11", Source: "netease", Name: "Live", Artist: "A", Album: ""}
	tmpl := "{album}.{ext}"

	existing := BuildDownloadFilename(intro, "flac", tmpl)
	rec := setupWebDAVDirectTest(t, []string{"/dav/music/" + existing})
	_ = rec

	result, err := DownloadSongToWebDAVOnly(live, false, false, tmpl)
	if !errors.Is(err, ErrWebDAVFilenameConflict) {
		t.Fatalf("err = %v, want ErrWebDAVFilenameConflict (result=%+v)", err, result)
	}
	if result != nil && result.Skipped {
		t.Fatalf("fallback collision must not be treated as Skipped: %+v", result)
	}
}

func TestWebDAVReverseFallbackConflict(t *testing.T) {
	// The first upload used its default artist-title fallback. The next
	// song has a real album of the same name, so a name match proves nothing.
	for _, tmpl := range []string{"{album}.{ext}", "{artist}/{album}"} {
		t.Run(tmpl, func(t *testing.T) {
			rec := setupWebDAVDirectTest(t, nil)
			first := &model.Song{Artist: "A", Name: "Live", ID: "1", Source: "qq"}
			second := &model.Song{Artist: "A", Name: "Intro", Album: "A - Live", ID: "2", Source: "qq"}
			rec.existing["/dav/music/"+filepath.ToSlash(BuildDownloadFilename(first, "flac", tmpl))] = true
			got, err := DownloadSongToWebDAVOnly(second, false, false, tmpl)
			if !errors.Is(err, ErrWebDAVFilenameConflict) || got != nil {
				t.Fatalf("expected conflict: %+v %v", got, err)
			}
		})
	}
}

func TestParseWebDAVPropfindFilesWhitespaceAndPercent(t *testing.T) {
	body := []byte(`<?xml version="1.0" encoding="utf-8"?>
<D:multistatus xmlns:D="DAV:">
  <D:response>
    <D:href>
      /dav/music/Song%20Name.flac
    </D:href>
    <D:propstat><D:prop><D:resourcetype/></D:prop></D:propstat>
  </D:response>
  <D:response>
    <D:href>/dav/music/50%2520Off.mp3</D:href>
    <D:propstat><D:prop><D:resourcetype/></D:prop></D:propstat>
  </D:response>
  <D:response>
    <D:href>/dav/music/100%25%20Love.flac</D:href>
    <D:propstat><D:prop><D:resourcetype/></D:prop></D:propstat>
  </D:response>
</D:multistatus>`)

	files, err := parseWebDAVPropfindFiles(body)
	if err != nil {
		t.Fatalf("parseWebDAVPropfindFiles: %v", err)
	}
	for _, want := range []string{"Song Name.flac", "50%20Off.mp3", "100% Love.flac"} {
		if !files[want] {
			t.Fatalf("missing expected file %q in parsed listing %v", want, files)
		}
	}
	if files["50 Off.mp3"] {
		t.Fatalf("filename was double-unescaped in %v", files)
	}
}
