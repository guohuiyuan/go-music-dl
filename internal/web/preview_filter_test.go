package web

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

func TestFilterSongsForDisplayRemovesPreviewMetadata(t *testing.T) {
	songs := []model.Song{
		{ID: "short", Duration: 30},
		{ID: "sixty", Duration: 60},
		{ID: "spotify", Duration: 210, Extra: map[string]string{"preview_only": "true"}},
		{
			ID:       "soda-vip-playback",
			Duration: 145,
			IsVIP:    true,
			Extra: map[string]string{
				"is_vip":             "true",
				"only_vip_playable":  "true",
				"only_vip_download":  "true",
				"vip_play_qualities": "lossless",
			},
		},
		{
			ID:       "vip-download-only",
			Duration: 180,
			IsVIP:    true,
			Extra:    map[string]string{"only_vip_download": "true"},
		},
		{ID: "unknown-duration", Duration: 0},
		{ID: "full", Duration: 181},
	}

	got := filterSongsForDisplay(songs, core.WebSettings{FilterShortTracks: true})
	want := []string{"vip-download-only", "unknown-duration", "full"}
	if len(got) != len(want) {
		t.Fatalf("filtered songs = %#v, want IDs %v", got, want)
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("filtered song %d = %q, want %q", i, got[i].ID, id)
		}
	}
}

func TestFilterSongsForDisplayLeavesSongsWhenDisabled(t *testing.T) {
	songs := []model.Song{
		{ID: "short", Duration: 30},
		{ID: "soda-vip-playback", Duration: 145, Extra: map[string]string{"only_vip_playable": "true"}},
	}

	got := filterSongsForDisplay(songs, core.WebSettings{FilterShortTracks: false})
	if len(got) != len(songs) {
		t.Fatalf("filtered songs = %#v, want both songs preserved", got)
	}
}

func TestCollectionDetailsExplainDisplayFiltersBeforePagination(t *testing.T) {
	setupLanTestDB(t)
	gin.SetMode(gin.TestMode)
	settings := core.GetWebSettings()
	settings.FilterShortTracks = true
	settings.FilterVersionKeywords = true
	settings.VersionFilterKeywords = "Demo"
	if err := core.SaveWebSettings(settings); err != nil {
		t.Fatal(err)
	}

	tracks := []model.Song{
		{ID: "short", Source: "kugou", Name: "Short Demo", Duration: 30},
		{ID: "version", Source: "kugou", Name: "Long Demo", Duration: 180},
		{ID: "a", Source: "kugou", Name: "One", Duration: 180},
		{ID: "b", Source: "kugou", Name: "Two", Duration: 180},
	}
	r := gin.New()
	r.SetHTMLTemplate(newTestTemplate(t))
	r.GET(RoutePrefix+"/playlist", func(c *gin.Context) {
		meta := importCollectionFromQuery(c, collectionContentPlaylist, "kugou", "42", "", len(tracks))
		applyImportCollectionFallback(meta, &model.Playlist{TrackCount: 7}, len(tracks), "")
		renderIndex(c, tracks, nil, "", nil, "", "playlist", "", "", "", false, "", meta)
	})
	r.GET(RoutePrefix+"/album", func(c *gin.Context) {
		meta := importCollectionFromQuery(c, collectionContentAlbum, "qq", "42", "", 2)
		renderIndex(c, tracks[:2], nil, "", nil, "", "album", "", "", "", false, "", meta)
	})
	r.GET(RoutePrefix+"/collection", func(c *gin.Context) {
		renderIndex(c, tracks, nil, "", nil, "", "song", "", "42", "Test", false, collectionKindManual, nil)
	})
	render := func(path string) string {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("GET", RoutePrefix+path, nil))
		return rec.Body.String()
	}

	body := render("/playlist?track_count=60&page=2&page_size=1")
	for _, want := range []string{
		"已过滤 2 首", "其中 3 首未返回曲目信息", "显示 2 - 2 / 2", `data-track-count="4"`,
		`class="page-summary" data-current-page="2" data-total-pages="2"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("playlist detail missing %q", want)
		}
	}
	if !strings.Contains(render("/album"), "已过滤 2 首") {
		t.Error("fully filtered album should explain the empty list")
	}
	if !strings.Contains(render("/collection"), "已过滤 2 首") {
		t.Error("local playlist should explain hidden tracks")
	}
	settings.FilterShortTracks = false
	settings.FilterVersionKeywords = false
	if err := core.SaveWebSettings(settings); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(render("/playlist?page_size=1"), "已过滤") {
		t.Error("pagination and unavailable metadata are not display filters")
	}
}
