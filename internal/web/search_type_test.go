package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

func TestDefaultSourcesForSearchType(t *testing.T) {
	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	router.GET("/search", func(c *gin.Context) {
		renderIndex(c, nil, nil, "", c.QueryArray("sources"), "", c.Query("type"), "", "", "", false, "", nil)
	})
	soda := regexp.MustCompile(`<input[^>]*name="sources"[^>]*value="soda"[^>]*>`)
	for _, kind := range []string{"song", "playlist", "album"} {
		for _, explicit := range []bool{false, true} {
			path := "/search?type=" + kind
			if explicit {
				path += "&sources=soda"
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			input := soda.FindString(rec.Body.String())
			if input == "" || strings.Contains(input, "checked") != explicit || strings.Contains(input, `data-default-`+kind+`="true"`) {
				t.Errorf("unexpected soda selection for %s: %s", path, input)
			}
		}
	}
}

func TestSearchPlaceholderForType(t *testing.T) {
	tests := []struct {
		searchType string
		want       string
	}{
		{searchType: "song", want: "歌曲"},
		{searchType: "playlist", want: "歌单"},
		{searchType: "album", want: "专辑"},
	}

	for _, tt := range tests {
		if got := searchPlaceholderForType(tt.searchType); !strings.Contains(got, tt.want) {
			t.Fatalf("searchPlaceholderForType(%q) = %q, want contains %q", tt.searchType, got, tt.want)
		}
	}
}

func TestCollectionLabelsForSearchType(t *testing.T) {
	if got := collectionLabelForSearchType("album"); got != "专辑" {
		t.Fatalf("collectionLabelForSearchType(album) = %q, want 专辑", got)
	}
	if got := collectionCreatorLabelForSearchType("album"); got != "歌手" {
		t.Fatalf("collectionCreatorLabelForSearchType(album) = %q, want 歌手", got)
	}
	if got := collectionLabelForSearchType("playlist"); got != "歌单" {
		t.Fatalf("collectionLabelForSearchType(playlist) = %q, want 歌单", got)
	}
}

func TestPlaylistDetailURLIncludesCollectionMetadata(t *testing.T) {
	playlist := model.Playlist{
		ID:          "123",
		Name:        "My Playlist",
		Description: "Top picks",
		Cover:       "https://example.com/cover.jpg",
		TrackCount:  42,
		Creator:     "Creator",
		Source:      "qq",
		Link:        "https://y.qq.com/n/ryqq/playlist/123",
	}

	got := playlistDetailURL(RoutePrefix, collectionContentPlaylist, playlist)
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("playlistDetailURL parse: %v", err)
	}

	if parsed.Path != RoutePrefix+"/playlist" {
		t.Fatalf("playlistDetailURL path = %q, want %q", parsed.Path, RoutePrefix+"/playlist")
	}

	values := parsed.Query()
	if values.Get("id") != playlist.ID {
		t.Fatalf("query id = %q, want %q", values.Get("id"), playlist.ID)
	}
	if values.Get("source") != playlist.Source {
		t.Fatalf("query source = %q, want %q", values.Get("source"), playlist.Source)
	}
	if values.Get("name") != playlist.Name {
		t.Fatalf("query name = %q, want %q", values.Get("name"), playlist.Name)
	}
	if values.Get("track_count") != "42" {
		t.Fatalf("query track_count = %q, want 42", values.Get("track_count"))
	}
	if values.Get("link") != playlist.Link {
		t.Fatalf("query link = %q, want %q", values.Get("link"), playlist.Link)
	}
}

func TestImportCollectionFromQueryBuildsSongListImportButton(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	req := httptest.NewRequest("GET", "/music/playlist?id=123&source=qq&name=Song+List&cover=https%3A%2F%2Fexample.com%2Fcover.jpg&creator=Tester&track_count=99&link=https%3A%2F%2Fy.qq.com%2Fn%2Fryqq%2Fplaylist%2F123", nil)
	ctx.Request = req

	meta := importCollectionFromQuery(ctx, collectionContentPlaylist, "qq", "123", core.GetOriginalLink("qq", "123", "playlist"), 12)
	if meta == nil {
		t.Fatal("importCollectionFromQuery returned nil")
	}
	if !meta.Enabled {
		t.Fatal("importCollectionFromQuery Enabled = false, want true")
	}
	if meta.Name != "Song List" {
		t.Fatalf("meta.Name = %q, want Song List", meta.Name)
	}
	if meta.TrackCount != 99 {
		t.Fatalf("meta.TrackCount = %d, want 99", meta.TrackCount)
	}
	if meta.ContentType != collectionContentPlaylist {
		t.Fatalf("meta.ContentType = %q, want %q", meta.ContentType, collectionContentPlaylist)
	}
	if !strings.Contains(meta.HoverText, "元数据") {
		t.Fatalf("meta.HoverText = %q, want contains 元数据", meta.HoverText)
	}
}

func TestApplyImportCollectionFallbackUsesParsedPlaylistMetadata(t *testing.T) {
	meta := &importCollectionMeta{
		Enabled:     true,
		Name:        "导入歌单",
		ContentType: collectionContentPlaylist,
	}

	pl := &model.Playlist{
		Name:        "流行热歌",
		Description: "自动解析到的歌单",
		Cover:       "https://example.com/cover.jpg",
		Creator:     "官方账号",
		TrackCount:  30,
		Link:        "https://example.com/playlist/1",
	}

	applyImportCollectionFallback(meta, pl, 8, "https://fallback.example.com")

	if meta.Name != "流行热歌" {
		t.Fatalf("meta.Name = %q, want 流行热歌", meta.Name)
	}
	if meta.Description != "自动解析到的歌单" {
		t.Fatalf("meta.Description = %q, want 自动解析到的歌单", meta.Description)
	}
	if meta.Cover != "https://example.com/cover.jpg" {
		t.Fatalf("meta.Cover = %q, want https://example.com/cover.jpg", meta.Cover)
	}
	if meta.Creator != "官方账号" {
		t.Fatalf("meta.Creator = %q, want 官方账号", meta.Creator)
	}
	if meta.TrackCount != 30 {
		t.Fatalf("meta.TrackCount = %d, want 30", meta.TrackCount)
	}
	if meta.Link != "https://example.com/playlist/1" {
		t.Fatalf("meta.Link = %q, want https://example.com/playlist/1", meta.Link)
	}
}
func TestSearchWithExplicitEmptySourcesDoesNotRestoreDefaults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	group := router.Group(RoutePrefix)
	RegisterMusicRoutes(group, group)

	req := httptest.NewRequest("GET", RoutePrefix+"/search?q=empty-selection&sources_present=1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "请至少选择一个搜索源") {
		t.Fatal("explicitly empty search sources should show an actionable message")
	}
	sourceInputs := regexp.MustCompile(`<input[^>]*name="sources"[^>]*>`)
	for _, input := range sourceInputs.FindAllString(rec.Body.String(), -1) {
		if strings.Contains(input, "checked") {
			t.Fatalf("explicitly empty selection must not restore checked source: %s", input)
		}
	}
}

func TestSearchBoxOnlyMarksSourcesPresentWhenSelectorIsRendered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))

	router.GET("/local-music-test", func(c *gin.Context) {
		renderIndex(c, nil, nil, "", nil, "", "local_music", "", "", "", false, "", nil)
	})
	router.GET("/search-test", func(c *gin.Context) {
		renderIndex(c, nil, nil, "", nil, "", "song", "", "", "", false, "", nil)
	})
	router.GET("/source-test", func(c *gin.Context) {
		renderIndex(c, nil, nil, "", []string{"qq"}, "", "playlist", "", "", "", false, "", nil)
	})

	local := httptest.NewRecorder()
	router.ServeHTTP(local, httptest.NewRequest(http.MethodGet, "/local-music-test", nil))
	if strings.Contains(local.Body.String(), `name="sources_present"`) {
		t.Fatal("pages without a source selector must not submit an explicit empty source selection")
	}

	search := httptest.NewRecorder()
	router.ServeHTTP(search, httptest.NewRequest(http.MethodGet, "/search-test", nil))
	if !strings.Contains(search.Body.String(), `name="sources_present"`) {
		t.Fatal("search pages with a source selector should mark the selection as present")
	}
	if !strings.Contains(search.Body.String(), `data-selected-sources-explicit="false"`) {
		t.Fatal("a generic search page should let the browser restore a remembered selection")
	}

	sourcePage := httptest.NewRecorder()
	router.ServeHTTP(sourcePage, httptest.NewRequest(http.MethodGet, "/source-test", nil))
	if !strings.Contains(sourcePage.Body.String(), `data-selected-sources-explicit="true"`) {
		t.Fatal("a source-specific page should keep its server-selected source")
	}
}
