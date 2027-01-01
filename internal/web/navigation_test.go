package web

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/guohuiyuan/music-lib/model"
)

func newTestTemplate(t *testing.T) *template.Template {
	t.Helper()

	return template.Must(template.New("").Funcs(template.FuncMap{
		"artistTokens":       splitArtistTokens,
		"albumID":            songAlbumID,
		"playlistDetailURL":  playlistDetailURL,
		"playlistExtraValue": playlistExtraValue,
		"sourceLabel":        sourceLabel,
		"tojson": func(v interface{}) string {
			if v == nil {
				return ""
			}
			b, err := json.Marshal(v)
			if err != nil {
				return ""
			}
			return string(b)
		},
	}).ParseFS(templateFS,
		"templates/pages/*.html",
		"templates/partials/*.html",
	))
}

func TestRenderIndexPlaylistCardsUseAjaxNavigation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	router.GET(RoutePrefix, func(c *gin.Context) {
		renderIndex(c, nil, []model.Playlist{
			{
				ID:         "123",
				Name:       "Top Hits",
				TrackCount: 18,
				Creator:    "Tester",
				Source:     "qq",
				Cover:      "https://example.com/cover.jpg",
			},
		}, "", []string{"qq"}, "", collectionContentPlaylist, "", "", "", false, "", nil)
	})

	req := httptest.NewRequest("GET", RoutePrefix, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	body := rec.Body.String()
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if strings.Contains(body, `onclick="location.href=`) {
		t.Fatalf("rendered html still uses location.href navigation: %s", body)
	}
	if !strings.Contains(body, `onclick="navigateTo('`) {
		t.Fatalf("rendered html missing navigateTo playlist navigation: %s", body)
	}
	if strings.Contains(body, `class="detail-back-row"`) {
		t.Fatalf("playlist search results should not render the detail back button: %s", body)
	}
}

func TestRemotePlaylistDetailKeepsGlobalRightToolbar(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	router.GET(RoutePrefix+"/playlist", func(c *gin.Context) {
		renderIndex(c, []model.Song{{ID: "song-1", Name: "Song One", Artist: "Artist", Source: "qq"}}, nil, "", []string{"qq"}, "", "playlist", "", "", "", false, "", nil)
	})

	req := httptest.NewRequest("GET", RoutePrefix+"/playlist", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="right-toolbar"`) {
		t.Fatalf("remote playlist detail should retain the global right toolbar: %s", body)
	}
	if !strings.Contains(body, `onclick="openSystemConfig()"`) {
		t.Fatalf("remote playlist detail should retain system settings access: %s", body)
	}
	if !strings.Contains(body, `onclick="openPlaybackHistoryModal()"`) {
		t.Fatalf("remote playlist detail should retain playback history access: %s", body)
	}
	if !strings.Contains(body, `class="detail-back-row"`) ||
		!strings.Contains(body, `onclick="navigateBack()"`) {
		t.Fatalf("remote playlist detail should render a back button: %s", body)
	}
}

func TestDetailPagePathDetection(t *testing.T) {
	for _, requestPath := range []string{
		"/playlist",
		"/music/playlist/",
		"/album",
		"/music/album/",
		"/collection",
		"/music/collection/",
	} {
		if !isDetailPagePath(requestPath) {
			t.Fatalf("isDetailPagePath(%q) = false, want true", requestPath)
		}
	}
	for _, requestPath := range []string{"/", "/search", "/playlist_categories", "/toplists", "/toplist_songs", "/my_collections", "/local_music_page"} {
		if isDetailPagePath(requestPath) {
			t.Fatalf("isDetailPagePath(%q) = true, want false", requestPath)
		}
	}
}

func TestRightToolbarPaginationMatchesRenderedPageCount(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	router.GET(RoutePrefix, func(c *gin.Context) {
		songs := []model.Song{{ID: "song-1", Name: "One", Artist: "Artist", Source: "qq"}}
		if c.Query("many") == "1" {
			songs = append(songs, model.Song{ID: "song-2", Name: "Two", Artist: "Artist", Source: "qq"})
		}
		renderIndex(c, songs, nil, "", []string{"qq"}, "", "song", "", "", "", false, "", nil)
	})

	singleReq := httptest.NewRequest("GET", RoutePrefix+"?page_size=1", nil)
	singleRec := httptest.NewRecorder()
	router.ServeHTTP(singleRec, singleReq)
	if singleRec.Code != 200 {
		t.Fatalf("single page status = %d, want 200", singleRec.Code)
	}
	if strings.Contains(singleRec.Body.String(), `id="float-page-num"`) {
		t.Fatalf("single-page result should not render right pagination: %s", singleRec.Body.String())
	}

	manyReq := httptest.NewRequest("GET", RoutePrefix+"?many=1&page_size=1", nil)
	manyRec := httptest.NewRecorder()
	router.ServeHTTP(manyRec, manyReq)
	if manyRec.Code != 200 {
		t.Fatalf("multi-page status = %d, want 200", manyRec.Code)
	}
	if !strings.Contains(manyRec.Body.String(), `id="float-page-num"`) {
		t.Fatalf("multi-page result should render right pagination: %s", manyRec.Body.String())
	}
}

func TestAppJSIncludesAjaxNavigationEntryPoints(t *testing.T) {
	content, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}

	js := string(content)
	if !strings.Contains(js, "async function navigateTo(url, options = {})") {
		t.Fatal("app.js missing navigateTo function")
	}
	if !strings.Contains(js, "function navigateBack()") {
		t.Fatal("app.js missing navigateBack function")
	}
	if !strings.Contains(js, "function bindPageNavigationEvents()") {
		t.Fatal("app.js missing bindPageNavigationEvents function")
	}
	if !strings.Contains(js, "function syncRightToolbar(nextDoc, currentContainer)") {
		t.Fatal("app.js missing right toolbar synchronization for AJAX navigation")
	}
	if !strings.Contains(js, "syncRightToolbar(nextDoc, currentContainer);") {
		t.Fatal("app.js does not synchronize the right toolbar during AJAX navigation")
	}
	if !strings.Contains(js, "function handlePaginationShortcut(event)") {
		t.Fatal("app.js missing pagination shortcut handler")
	}
	if !strings.Contains(js, `document.addEventListener("keydown", handlePaginationShortcut);`) {
		t.Fatal("app.js missing pagination shortcut binding")
	}
	if !strings.Contains(js, "initializePageContent(document);") {
		t.Fatal("app.js missing initializePageContent bootstrap")
	}
	if !strings.Contains(js, "function refreshDownloadLinks(root = document)") {
		t.Fatal("app.js missing scoped refreshDownloadLinks helper")
	}
	if !strings.Contains(js, "refreshDownloadLinks(root);") {
		t.Fatal("app.js missing download link refresh during page initialization")
	}
	if !strings.Contains(js, "function maybeAutoCheckUpdate()") {
		t.Fatal("app.js missing auto update check")
	}
	if !strings.Contains(js, "function checkAppUpdate(options = {})") {
		t.Fatal("app.js missing GitHub update check")
	}
	if !strings.Contains(js, "async function openAboutAppModal()") {
		t.Fatal("app.js missing openAboutAppModal entry point")
	}
	if !strings.Contains(js, `async function openLatestUpdatePage(target = "download")`) {
		t.Fatal("app.js missing openLatestUpdatePage helper")
	}
	if !strings.Contains(js, "function openClientExternalURL(url, popup = null)") {
		t.Fatal("app.js missing client-side external opener")
	}
	if strings.Contains(js, "/app_update/open?url=") {
		t.Fatal("app.js should not ask the server to open release pages")
	}
	if strings.Contains(js, "/app_update/install_link") {
		t.Fatal("app.js should no longer reference removed install_link API")
	}
	for _, removed := range []string{
		"function syncGithubProxyInputs",
		"function currentGithubProxyURL",
		"function updateProxyCustomState",
		"async function testGithubProxy",
		"function syncUpdateProxyInputs",
		"function currentUpdateProxyURL",
		"function updateUpdateProxyCustomState",
		"async function testUpdateGithubProxy",
		"function applyUpdateProxyVisibility",
		"async function refreshUpdateModalCheck",
	} {
		if strings.Contains(js, removed) {
			t.Fatalf("app.js should not redeclare deprecated helper %q", removed)
		}
	}
	if !strings.Contains(js, "function initializeLocalMusicPage(root = document)") {
		t.Fatal("app.js missing async local music page initializer")
	}
	for _, want := range []string{
		"function toggleSongListTools(event)",
		"function openPlaybackHistoryModal()",
		"function rememberPlaybackHistory(audio)",
		"rememberPlaybackHistory(audio);",
		"const PLAYBACK_HISTORY_STORAGE_KEY = \"musicdl:playback-history\";",
		"const PLAYBACK_HISTORY_PAGE_SIZE = 10;",
		"const DOWNLOAD_RECORDS_PAGE_SIZE = 20;",
		"const DUPLICATE_GROUP_PAGE_SIZE = 10;",
		"function renderUtilityModalPagination(page, totalPages, onPageChange)",
		"loadDownloadRecordsPage",
		"modal-overlay utility-modal-overlay is-open",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js missing %q", want)
		}
	}
	if !strings.Contains(js, "offset: String(offset)") {
		t.Fatal("app.js missing paged local music API request")
	}
}

func TestUtilityModalsShareCompactStructure(t *testing.T) {
	content, err := templateFS.ReadFile("templates/partials/modals.html")
	if err != nil {
		t.Fatalf("ReadFile(modals.html): %v", err)
	}

	modals := string(content)
	for _, want := range []string{
		`id="downloadRecordsModal" class="modal-overlay utility-modal-overlay"`,
		`class="modal utility-modal download-records-modal"`,
		`id="playbackHistoryModal" class="modal-overlay utility-modal-overlay"`,
		`class="modal utility-modal playback-history-modal"`,
		`id="playback-history-list" class="utility-modal-list playback-history-list"`,
		`id="download-records-pagination" class="utility-modal-pagination"`,
		`id="playback-history-pagination" class="utility-modal-pagination"`,
	} {
		if !strings.Contains(modals, want) {
			t.Fatalf("modals.html missing %q", want)
		}
	}
}

func TestAjaxNavigationRefreshesRightToolbarMarkup(t *testing.T) {
	content, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}

	js := string(content)
	if !strings.Contains(js, "currentToolbar.replaceWith(nextToolbar.cloneNode(true));") {
		t.Fatal("AJAX navigation must replace the existing right toolbar so conditional pagination markup stays in sync")
	}
}

func TestMobileRightToolbarCollapseWaitsForClick(t *testing.T) {
	content, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}

	js := string(content)
	start := strings.Index(js, "function initializeRightToolbar()")
	end := strings.Index(js, "const handleRightToolbarViewportChange")
	if start < 0 || end <= start {
		t.Fatal("app.js missing right toolbar initialization")
	}
	toolbarJS := js[start:end]
	for _, want := range []string{
		"let suppressToggleClickUntil = 0;",
		"if (!cancelled && wasMoved) {",
		"suppressToggleClickUntil = performance.now() + 500;",
		`toggle.addEventListener("click", (event) => {`,
		"if (performance.now() < suppressToggleClickUntil) return;",
	} {
		if !strings.Contains(toolbarJS, want) {
			t.Fatalf("right toolbar handler missing click-safe token %q", want)
		}
	}
	for _, unwanted := range []string{
		"if (!cancelled && !wasMoved) {",
		"toggle.dataset.suppressClick",
		"window.setTimeout(() => delete toggle.dataset.suppressClick, 0);",
	} {
		if strings.Contains(toolbarJS, unwanted) {
			t.Fatalf("right toolbar must not change layout during pointerup: %q", unwanted)
		}
	}
}

func TestAppJSPlaybackURLIgnoresEmbedDownloadSetting(t *testing.T) {
	content, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}

	js := string(content)
	if !strings.Contains(js, "function buildStreamURL(id, source, name, artist, album, cover, extra)") {
		t.Fatal("app.js missing buildStreamURL")
	}
	if !strings.Contains(js, "stream: true") {
		t.Fatal("buildStreamURL should force stream=1")
	}
	if strings.Contains(js, "function buildStreamURL(id, source, name, artist, album, cover, extra) {\n    return buildDownloadRequestURL(id, source, name, artist, album, cover, extra, {\n        embed: webSettings.embedDownload") {
		t.Fatal("buildStreamURL must not follow embedDownload; playback should always use plain streaming")
	}
	if !strings.Contains(js, `preload: "metadata"`) {
		t.Fatal("APlayer should preload metadata instead of full audio")
	}
}

func TestDownloadURLsCarryAlbumForMetadataEmbedding(t *testing.T) {
	jsContent, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}
	js := string(jsContent)
	for _, want := range []string{
		"function buildDownloadRequestURL(",
		"function buildBrowserDownloadURL(",
		`params.set("album", albumValue);`,
		"buildDownloadURL(",
		"buildBrowserDownloadURL(",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js missing album download URL token %q", want)
		}
	}

	htmlContent, err := templateFS.ReadFile("templates/partials/song_list.html")
	if err != nil {
		t.Fatalf("ReadFile(song_list.html): %v", err)
	}
	if !strings.Contains(string(htmlContent), `&album={{urlquery .Album}}`) {
		t.Fatal("song_list.html download link should include album query parameter")
	}
	if !strings.Contains(string(htmlContent), `class="btn-circle btn-dl btn-browser-download"`) {
		t.Fatal("song_list.html should render a dedicated browser download button")
	}
	if !strings.Contains(string(htmlContent), `title="浏览器下载"`) {
		t.Fatal("browser download button should be labeled separately from save-to-local download")
	}
}

func TestSongListIncludesSortControls(t *testing.T) {
	jsContent, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}
	js := string(jsContent)
	for _, want := range []string{
		"function setSongSortMode(mode)",
		"function toggleSongSortDirection()",
		"function applySongSort(root = document)",
		"card.dataset.sortSize = String(parseSizeToBytes(data.size));",
		"card.dataset.sortBitrate = String(parseBitrateToKbps(data.bitrate));",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js missing song sort token %q", want)
		}
	}

	htmlContent, err := templateFS.ReadFile("templates/partials/song_list.html")
	if err != nil {
		t.Fatalf("ReadFile(song_list.html): %v", err)
	}
	html := string(htmlContent)
	for _, want := range []string{
		`id="song-sort-select"`,
		`value="quality">按音质</option>`,
		`value="size">按大小</option>`,
		`value="duration">按时长</option>`,
		`data-sort-size=`,
		`data-sort-bitrate=`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("song_list.html missing sort token %q", want)
		}
	}
}

func TestBatchCopyDownloadUrlsUi(t *testing.T) {
	htmlContent, err := templateFS.ReadFile("templates/partials/song_list.html")
	if err != nil {
		t.Fatalf("ReadFile(song_list.html): %v", err)
	}
	html := string(htmlContent)
	for _, want := range []string{
		`id="btn-batch-copy-urls"`,
		`onclick="batchCopyDownloadUrls()"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("song_list.html missing batch copy URL token %q", want)
		}
	}

	jsContent, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}
	js := string(jsContent)
	for _, want := range []string{
		"function batchCopyDownloadUrls()",
		"async function copyTextToClipboard(",
		"navigator.clipboard",
		"document.execCommand",
		"buildBrowserDownloadURL(",
		"function toAbsoluteDownloadURL(",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js missing batch copy URL token %q", want)
		}
	}

	// aria2 must use the GET stream endpoint, never the POST-only save_local URL.
	start := strings.Index(js, "function batchCopyDownloadUrls()")
	end := strings.Index(js, "async function batchDownload()")
	if start < 0 || end <= start {
		t.Fatal("could not isolate batchCopyDownloadUrls implementation")
	}
	body := js[start:end]
	if strings.Contains(body, "buildDownloadURL(") {
		t.Fatal("batchCopyDownloadUrls must not build POST-only save_local URLs")
	}
}

func TestSettingsModalIncludesDownloadDirPresets(t *testing.T) {
	content, err := templateFS.ReadFile("templates/partials/modals.html")
	if err != nil {
		t.Fatalf("ReadFile(modals.html): %v", err)
	}

	html := string(content)
	for _, want := range []string{
		`id="setting-download-dir-preset"`,
		`id="setting-download-lyrics-to-local"`,
		`id="setting-download-filename-template"`,
		`id="setting-auto-cache-on-play"`,
		`id="setting-floating-lyrics"`,
		`id="setting-auto-switch-invalid-sources"`,
		`id="setting-soda-client-dir"`,
		`onclick="openAboutAppModal()"`,
		`关于 go-music-dl`,
		`class="cookie-item setting-item setting-link-row"`,
		`setting-link-icon`,
		`setting-link-title`,
		`setting-link-chevron`,
		`{album}`,
		`{album_artist}`,
		`{track}`,
		`{source}`,
		`{ext}`,
		`PC 默认：data/downloads`,
		`PC 示例：D:/Music/Downloads`,
		`Android 默认：/sdcard/Music`,
		`Android 兼容：/storage/emulated/0/Music`,
		`自定义目录...`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("settings modal missing token %q", want)
		}
	}
	for _, unwanted := range []string{
		`id="setting-update-repo-url"`,
		`id="setting-github-proxy-enabled"`,
		`id="setting-github-proxy-disabled"`,
		`name="setting-github-proxy-url"`,
		`onclick="testGithubProxy()"`,
		`onclick="checkAppUpdate({ showNoUpdate: true })"`,
		`id="setting-auto-check-update"`,
		`id="updateRepoUrlInput"`,
		`id="updateGithubProxyEnabled"`,
		`name="update-github-proxy-url"`,
		`id="updateGithubProxyCustom"`,
		`onchange="applyUpdateProxyVisibility()"`,
		`onclick="testUpdateGithubProxy()"`,
		`btn-pill btn-pill-primary" onclick="openAboutAppModal()"`,
		`setting-action-row`,
	} {
		if strings.Contains(html, unwanted) {
			t.Fatalf("modals.html should not contain removed update control %q", unwanted)
		}
	}
}

func TestSettingsModalOpensBeforeConfigRequestsFinish(t *testing.T) {
	appContent, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}
	appJS := string(appContent)
	start := strings.Index(appJS, "async function openSystemConfig(")
	end := strings.Index(appJS, "function openCookieModal(")
	if start < 0 || end <= start {
		t.Fatal("could not isolate openSystemConfig implementation")
	}
	body := appJS[start:end]
	showIndex := strings.Index(body, `if (modal) modal.style.display = "flex";`)
	requestIndex := strings.Index(body, "await Promise.all(")
	if showIndex < 0 || requestIndex < 0 || showIndex > requestIndex {
		t.Fatal("settings modal must be displayed before configuration requests are awaited")
	}
	if strings.Count(body, "setSettingsTab(initialTab)") != 1 {
		t.Fatal("configuration loading must not reset the user's selected settings tab")
	}
	if tabIndex := strings.Index(body, "setSettingsTab(initialTab)"); tabIndex > requestIndex {
		t.Fatal("initial settings tab must be selected before configuration requests are awaited")
	}
	for _, want := range []string{
		"systemConfigLoadController?.abort()",
		`saveButton.disabled = loading`,
		`"正在加载设置..."`,
	} {
		if !strings.Contains(appJS, want) {
			t.Fatalf("openSystemConfig missing responsive loading token %q", want)
		}
	}

	modalContent, err := templateFS.ReadFile("templates/partials/modals.html")
	if err != nil {
		t.Fatalf("ReadFile(modals.html): %v", err)
	}
	if !strings.Contains(string(modalContent), `id="settings-save-button"`) {
		t.Fatal("settings modal missing stable save button id")
	}
}

func TestDownloadLyricsToLocalSettingIsWired(t *testing.T) {
	content, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}
	js := string(content)
	for _, want := range []string{
		`downloadLyricsToLocal: false`,
		`typeof raw.downloadLyricsToLocal === "boolean"`,
		`setting-download-lyrics-to-local`,
		`downloadLyricsToggle.checked = webSettings.downloadLyricsToLocal`,
		`downloadLyricsToLocal: !!document.getElementById(`,
		`async function handleLyricLocalSave(link)`,
		`!link || !webSettings.downloadLyricsToLocal`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js missing download lyric setting token %q", want)
		}
	}
}

func TestDefaultPageSizePrompts(t *testing.T) {
	jsContent, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}
	for _, want := range []string{
		`const DEFAULT_WEB_PAGE_SIZE = 50;`,
		`const DEFAULT_CLI_PAGE_SIZE = 20;`,
	} {
		if !strings.Contains(string(jsContent), want) {
			t.Fatalf("app.js missing default page size token %q", want)
		}
	}

	modalContent, err := templateFS.ReadFile("templates/partials/modals.html")
	if err != nil {
		t.Fatalf("ReadFile(modals.html): %v", err)
	}
	html := string(modalContent)
	for _, want := range []string{
		`id="setting-web-page-size" aria-label="Web 每页条数"`,
		`<option value="50" selected>50 条/页（默认）</option>`,
		`搜索结果列表每页显示的歌曲数量，默认 50。`,
		`id="setting-cli-page-size" min="1" max="200" step="1" placeholder="默认 20"`,
		`用于 TUI 分页显示，默认 20。`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("modals.html missing page size prompt %q", want)
		}
	}
}

func TestInspectQueueUsesAdaptivePerSourceLimitingAndIsCancelable(t *testing.T) {
	content, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}
	js := string(content)
	for _, want := range []string{
		`const INSPECT_REQUEST_DELAY_MS = 20;`,
		`const INSPECT_MAX_CONCURRENCY = 50;`,
		`const INSPECT_SOURCE_MAX_CONCURRENCY = 32;`,
		`const INSPECT_SOURCE_MIN_CONCURRENCY = 4;`,
		`const inspectActiveRequests = new Map();`,
		`inspectActiveRequests.size < INSPECT_MAX_CONCURRENCY`,
		`const inspectSourceStates = new Map();`,
		`function recordInspectSourcePressure(source, requestedDelay = 0)`,
		`function scheduleInspectPump(delay = 0)`,
		`function cancelPendingSongInspections()`,
		`controller.abort();`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js missing inspect queue invariant %q", want)
		}
	}
	if got := strings.Count(js, "cancelPendingSongInspections();"); got < 2 {
		t.Fatalf("cancelPendingSongInspections call count = %d, want at least 2", got)
	}
}

func TestAppUpdateModalOffersOptionalInstall(t *testing.T) {
	content, err := templateFS.ReadFile("templates/partials/modals.html")
	if err != nil {
		t.Fatalf("ReadFile(modals.html): %v", err)
	}
	html := string(content)
	for _, want := range []string{
		`id="appUpdateModal"`,
		`id="appUpdateTitle"`,
		`id="appUpdateSummary"`,
		`id="updateCheckStatus"`,
		`id="appUpdateInstallBtn" class="btn-pill btn-pill-primary" hidden onclick="installUpdateFromModal()"`,
		`onclick="closeUpdateModal()"`,
		`onclick="openLatestUpdatePage('release')"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("app update modal missing %q", want)
		}
	}
	for _, unwanted := range []string{
		`id="updateRepoUrlInput"`,
		`id="updateGithubProxyEnabled"`,
		`id="updateGithubProxyDisabled"`,
		`id="updateGithubProxyCustom"`,
		`id="updateGithubProxyCustomRadio"`,
		`name="update-github-proxy-url"`,
		`name="update-github-proxy-mode"`,
		`name="update-install-mode"`,
		`id="updatePackageFile"`,
		`id="appUpdateNotes"`,
		`id="updateProxyTestStatus"`,
		`onclick="testUpdateGithubProxy()"`,
		`onclick="refreshUpdateModalCheck()"`,
		`onclick="openLatestUpdatePage('download')"`,
		`onchange="applyUpdateProxyVisibility()"`,
		`重新检查`,
		`前往 GitHub 下载`,
		`从文件安装`,
		`https://edgeone.gh-proxy.com`,
		`https://gh.llkk.cc`,
	} {
		if strings.Contains(html, unwanted) {
			t.Fatalf("app update modal should be minimal but contains %q", unwanted)
		}
	}
}

func TestSearchSourceSelectorSupportsDesktopAndMobileCollapse(t *testing.T) {
	htmlContent, err := templateFS.ReadFile("templates/partials/search_box.html")
	if err != nil {
		t.Fatalf("ReadFile(search_box.html): %v", err)
	}
	html := string(htmlContent)
	for _, want := range []string{
		`id="source-selector"`,
		`class="source-collapse-btn"`,
		`onclick="toggleSourceSelector()"`,
		`aria-controls="source-grid"`,
		`fa-chevron-up source-collapse-icon`,
		`id="source-grid"`,
		`class="source-actions"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("search_box.html missing collapse token %q", want)
		}
	}

	cssContent, err := templateFS.ReadFile("templates/static/css/style.css")
	if err != nil {
		t.Fatalf("ReadFile(style.css): %v", err)
	}
	css := string(cssContent)
	for _, want := range []string{
		`.source-selector.is-collapsed .source-grid { display: none; }`,
		`.source-selector.is-collapsed .source-collapse-icon { transform: rotate(180deg); }`,
		`.source-collapse-btn { background: none; border: none; padding: 0; display: inline-flex; align-items: center; gap: 6px; cursor: pointer;`,
		`display: inline-block;`,
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("style.css missing collapse rule %q", want)
		}
	}

	jsContent, err := templateFS.ReadFile("templates/static/js/app.js")
	if err != nil {
		t.Fatalf("ReadFile(app.js): %v", err)
	}
	js := string(jsContent)
	for _, want := range []string{
		`function toggleSourceSelector(force)`,
		`function initSourceSelectorCollapse(root = document)`,
		`function isMobileSourceSelectorViewport()`,
		`function applySourceSelectorCollapsed(selector, collapsed)`,
		`"(max-width: 720px)"`,
		`sessionStorage.setItem("sourceSelectorCollapsed"`,
		`initSourceSelectorCollapse(root);`,
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("app.js missing collapse helper %q", want)
		}
	}
	for _, unwanted := range []string{
		`if (!isMobileSourceSelectorViewport()) return;`,
		`if (!isMobile) {
        collapsed = false;
    }`,
	} {
		if strings.Contains(js, unwanted) {
			t.Fatalf("app.js still limits source selector collapse to mobile: %q", unwanted)
		}
	}
}

func TestAppToastFitsMobileViewport(t *testing.T) {
	cssContent, err := templateFS.ReadFile("templates/static/css/style.css")
	if err != nil {
		t.Fatalf("ReadFile(style.css): %v", err)
	}

	css := string(cssContent)
	for _, want := range []string{
		`.app-toast-container {`,
		`right: 18px;`,
		`width: min(360px, calc(100vw - 36px));`,
		`box-sizing: border-box;`,
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("style.css missing mobile-safe toast rule %q", want)
		}
	}
}

func TestPaginationTemplatesExposeShortcutMetadata(t *testing.T) {
	paths := []string{
		"templates/partials/song_list.html",
		"templates/partials/playlist_grid.html",
	}

	for _, path := range paths {
		content, err := templateFS.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", path, err)
		}

		html := string(content)
		if !strings.Contains(html, `data-current-page="{{ .Page }}"`) {
			t.Fatalf("%s missing current page metadata", path)
		}
		if !strings.Contains(html, `data-total-pages="{{ .TotalPages }}"`) {
			t.Fatalf("%s missing total pages metadata", path)
		}
		if !strings.Contains(html, `data-shortcut-hint="PgUp / PgDn"`) {
			t.Fatalf("%s missing pagination shortcut hint", path)
		}
	}
}

func TestQuickActionsUseFlatOnlineThenLocalOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	router.GET(RoutePrefix, func(c *gin.Context) {
		renderIndex(c, nil, nil, "", []string{"netease"}, "", "song", "", "", "", false, "", nil)
	})

	req := httptest.NewRequest("GET", RoutePrefix, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	body := rec.Body.String()
	if strings.Contains(body, `data-quick-group=`) ||
		strings.Contains(body, `quick-action-group`) {
		t.Fatal("quick actions must render as one flat row")
	}

	order := []string{
		`onclick="goToRecommend()"`,
		`onclick="goToPlaylistCategories()"`,
		`onclick="goToTopLists()"`,
		`onclick="goToUserPlaylists()"`,
		`onclick="openCollectionManager()"`,
		`onclick="openLocalMusicPage()"`,
	}
	previous := -1
	for _, marker := range order {
		index := strings.Index(body, marker)
		if index < 0 {
			t.Fatalf("quick action %q is missing", marker)
		}
		if index <= previous {
			t.Fatalf("quick action order is inconsistent at %q", marker)
		}
		previous = index
	}
}

func TestSourceSelectorHiddenOnLocalPages(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	router.GET(RoutePrefix, func(c *gin.Context) {
		switch c.Query("page") {
		case "local_music":
			renderIndex(c, nil, nil, "", nil, "", "local_music", "", "", "", false, "", nil)
		case "my_collections":
			renderIndex(c, nil, nil, "", nil, "", "playlist", "", "", "", true, "", nil)
		case "collection":
			renderIndex(c, nil, nil, "", nil, "", "song", "", "local-1", "Local", false, collectionKindManual, nil)
		default:
			renderIndex(c, nil, nil, "", []string{"netease"}, "", "song", "", "", "", false, "", nil)
		}
	})

	assertSourceSelector := func(path string, want bool) {
		t.Helper()
		req := httptest.NewRequest("GET", RoutePrefix+path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s status = %d, want 200", path, rec.Code)
		}
		hasSelector := strings.Contains(rec.Body.String(), `id="source-selector"`)
		if hasSelector != want {
			t.Fatalf("%s source selector presence = %v, want %v", path, hasSelector, want)
		}
	}

	assertSourceSelector("", true)
	assertSourceSelector("?page=local_music", false)
	assertSourceSelector("?page=my_collections", false)
	assertSourceSelector("?page=collection", false)
}

func TestSourceOrderIsConsistentAcrossSettings(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.SetHTMLTemplate(newTestTemplate(t))
	router.GET(RoutePrefix, func(c *gin.Context) {
		renderIndex(c, nil, nil, "", []string{"netease"}, "", "song", "", "", "", false, "", nil)
	})

	req := httptest.NewRequest("GET", RoutePrefix, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	order := []string{
		"netease",
		"qq",
		"kugou",
		"kuwo",
		"migu",
		"soda",
		"apple",
		"spotify",
		"qianqian",
		"joox",
		"bilibili",
		"fivesing",
		"jamendo",
		"local",
	}
	body := rec.Body.String()
	surfaces := []struct {
		name      string
		marker    string
		sourceIDs []string
	}{
		{
			name:      "search",
			marker:    `name="sources" value="%s"`,
			sourceIDs: order,
		},
		{
			name:      "cookies",
			marker:    `id="cookie-%s"`,
			sourceIDs: order[:len(order)-1],
		},
	}
	for _, surface := range surfaces {
		previous := -1
		for _, source := range surface.sourceIDs {
			marker := fmt.Sprintf(surface.marker, source)
			index := strings.Index(body, marker)
			if index < 0 {
				t.Fatalf("%s source %q is missing", surface.name, source)
			}
			if index <= previous {
				t.Fatalf("%s source order is inconsistent at %q", surface.name, source)
			}
			previous = index
		}
	}

	wantQualityOrder := fmt.Sprintf(
		`data-source-order="%s"`,
		strings.Join(order, ","),
	)
	if !strings.Contains(body, wantQualityOrder) {
		t.Fatalf("download settings source order is missing %q", wantQualityOrder)
	}
}

func TestPlayerVolumeIconUsesCenteredLineBoxFreeLayout(t *testing.T) {
	cssContent, err := templateFS.ReadFile("templates/static/css/style.css")
	if err != nil {
		t.Fatalf("ReadFile(style.css): %v", err)
	}
	css := strings.ReplaceAll(string(cssContent), "\r\n", "\n")
	for _, want := range []string{
		".aplayer .aplayer-time .aplayer-volume-wrap .aplayer-icon {\n    line-height: 0;\n}",
		".aplayer .aplayer-time .aplayer-volume-wrap .aplayer-icon svg {\n    display: block;\n}",
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("style.css missing centered volume icon rule %q", want)
		}
	}
}

func TestKugouPlaylistShowsMissingMetadataWithoutInflatingImportCount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.SetHTMLTemplate(newTestTemplate(t))
	r.GET(RoutePrefix+"/playlist", func(c *gin.Context) {
		songs := []model.Song{{ID: "one", Source: "kugou", Name: "One", Duration: 240}}
		meta := importCollectionFromQuery(c, collectionContentPlaylist, "kugou", "cloudlist:42", "", len(songs))
		applyImportCollectionFallback(meta, &model.Playlist{TrackCount: 3}, len(songs), "")
		renderIndex(c, songs, nil, "", []string{"kugou"}, "", "playlist", "", "", "", false, "", meta)
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", RoutePrefix+"/playlist?track_count=60", nil))
	for _, want := range []string{"酷狗歌单共 3 首，其中 2 首未返回曲目信息", `data-track-count="1"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestPlaylistDetailsUseLiveCountAndDisplayLabels(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.SetHTMLTemplate(newTestTemplate(t))
	r.GET(RoutePrefix+"/playlist", func(c *gin.Context) {
		songs := []model.Song{
			{ID: "one", Source: "bilibili", Name: "One", Duration: 240},
			{ID: "two", Source: "bilibili", Name: "Two", Duration: 240},
		}
		meta := importCollectionFromQuery(c, collectionContentPlaylist, "bilibili", "abc", "", len(songs))
		renderIndex(c, songs, nil, "", []string{"bilibili"}, "", "playlist", "", "", "", false, "", meta)
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", RoutePrefix+"/playlist?track_count=60&page_size=1", nil))
	for _, want := range []string{
		`data-track-count="2"`, `data-loaded-count`, `data-source="bilibili"`,
		`class="tag tag-src">哔哩哔哩</span>`, `class="source-name">哔哩哔哩</div>`,
		`for="cookie-bilibili">哔哩哔哩</label>`, `平台歌单`, `本地歌单`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
}
