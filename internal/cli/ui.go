package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/go-music-dl/internal/web"
	"github.com/guohuiyuan/music-lib/model"
)

// --- 常量与样式 ---
const (
	searchTypeSong           = "song"
	searchTypePlaylist       = "playlist"
	searchTypeAlbum          = "album"
	legacyCLIDefaultPageSize = 50
	listViewReservedRows     = 10
)

var (
	primaryColor   = lipgloss.Color("#874BFD")
	secondaryColor = lipgloss.Color("#7D56F4")
	subtleColor    = lipgloss.Color("#666666")
	redColor       = lipgloss.Color("#FF5555")
	greenColor     = lipgloss.Color("#50FA7B")
	yellowColor    = lipgloss.Color("#F1FA8C")

	// 表格样式
	headerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FAFAFA")).
			Background(secondaryColor).
			Bold(true).
			Padding(0, 1).
			Border(lipgloss.HiddenBorder(), false, false, false, true) // 保持对齐

	rowStyle = lipgloss.NewStyle().
			Padding(0, 1).
			Border(lipgloss.HiddenBorder(), false, false, false, true) // 占位隐藏边框，确保对齐

	selectedRowStyle = lipgloss.NewStyle().
				Foreground(primaryColor).
				Bold(true).
				Padding(0, 1).
				Border(lipgloss.NormalBorder(), false, false, false, true).
				BorderForeground(primaryColor)

	checkedStyle = lipgloss.NewStyle().Foreground(greenColor).Bold(true)
)

func nextSearchType(current string) string {
	switch current {
	case searchTypeSong:
		return searchTypePlaylist
	case searchTypePlaylist:
		return searchTypeAlbum
	default:
		return searchTypeSong
	}
}

func placeholderForSearchType(searchType string) string {
	switch searchType {
	case searchTypePlaylist:
		return "输入歌单关键词或粘贴歌单链接..."
	case searchTypeAlbum:
		return "输入专辑关键词或粘贴专辑链接..."
	default:
		return "输入歌名、歌手或粘贴分享链接 (Tab 切换)..."
	}
}

func searchTypeLabel(searchType string) string {
	switch searchType {
	case searchTypePlaylist:
		return "歌单"
	case searchTypeAlbum:
		return "专辑"
	default:
		return "单曲"
	}
}

func isCollectionSearchType(searchType string) bool {
	return searchType == searchTypePlaylist || searchType == searchTypeAlbum
}

func collectionLabel(searchType string) string {
	if searchType == searchTypeAlbum {
		return "专辑"
	}
	return "歌单"
}

func collectionCreatorLabel(searchType string) string {
	if searchType == searchTypeAlbum {
		return "歌手"
	}
	return "创建者"
}

func collectionCountLabel(searchType string) string {
	if searchType == searchTypeAlbum {
		return "曲目数"
	}
	return "歌曲数"
}

func defaultSourcesForSearchType(searchType string) []string {
	return core.DefaultSourcesForSearchType(searchType)
}

// --- 程序状态 ---
type sessionState int

const (
	stateInput           sessionState = iota // 输入搜索词
	stateLoading                             // 搜索中
	stateList                                // 歌曲结果列表 & 选择
	statePlaylistResult                      // 歌单结果列表
	stateDownloading                         // 下载中
	stateConfirmDownload                     // 下载前确认
	stateSwitching                           // 换源中
)

// --- 主模型 ---
type modelState struct {
	state     sessionState
	textInput textinput.Model // 搜索输入框
	spinner   spinner.Model   // 加载动画
	progress  progress.Model  // 进度条组件

	searchType string           // "song", "playlist" or "album"
	songs      []model.Song     // 歌曲结果
	playlists  []model.Playlist // 歌单结果
	selected   map[int]struct{} // 已选中的索引集合 (多选)
	cursor     int              // 当前光标位置

	// 配置参数
	sources    []string // 指定搜索源
	outDir     string
	withCover  bool
	withLyrics bool

	// 下载队列管理
	downloadQueue []model.Song            // 待下载队列
	totalToDl     int                     // 总共需要下载的数量
	downloaded    int                     // 成功完成数量
	skipped       int                     // 已存在跳过数量
	failed        int                     // 失败数量
	allSongsSet   core.DownloadDedupIndex // SQLite 去重集合，批量下载时复用

	// 换源队列管理
	switchQueue []int
	switchTotal int
	switched    int

	err                        error
	statusMsg                  string // 底部状态栏消息
	cancelUpdate               context.CancelFunc
	updateOffer, updateMessage string

	// 试听播放 (ffplay)
	playCmd      *exec.Cmd // 当前 ffplay 进程
	playingName  string    // 正在播放的歌名，用于状态栏
	playTempFile string    // soda 等临时文件，停止时删除

	windowWidth  int
	windowHeight int
	pageSize     int
}

// 启动 UI 的入口
func StartUI(initialKeyword string, sources []string, outDir string, withCover bool, withLyrics bool) {
	// 1. 加载 Cookies
	core.LoadSourceCookies()

	ti := textinput.New()
	ti.Placeholder = "输入歌名、歌手或粘贴分享链接 (Tab 切换搜歌单)..."
	ti.Placeholder = placeholderForSearchType(searchTypeSong)
	ti.Focus()
	ti.CharLimit = 256
	ti.Width = 50

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(primaryColor)

	prog := progress.New(progress.WithDefaultGradient())

	settings := core.GetWebSettings()
	pageSize := settings.CliPageSize
	if pageSize <= 0 {
		pageSize = core.DefaultCLIPageSize
	}

	initialState := stateInput
	if initialKeyword != "" {
		ti.SetValue(initialKeyword)
		initialState = stateLoading
	}

	m := modelState{
		state:      initialState,
		searchType: searchTypeSong,
		textInput:  ti,
		spinner:    sp,
		progress:   prog,
		selected:   make(map[int]struct{}),
		sources:    sources,
		outDir:     outDir,
		withCover:  withCover,
		withLyrics: withLyrics,
		pageSize:   pageSize,
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Println("Error running program:", err)
	}
}

func (m modelState) Init() tea.Cmd {
	var cmds []tea.Cmd
	cmds = append(cmds, textinput.Blink)
	if m.state == stateLoading {
		cmds = append(cmds, m.spinner.Tick, searchCmd(m.textInput.Value(), m.searchType, m.sources))
	}
	return tea.Batch(cmds...)
}

type updateResult struct{ message, version string }

func (m modelState) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case updateResult:
		m.cancelUpdate = nil
		m.updateOffer, m.updateMessage = msg.version, msg.message
		if msg.version != "" {
			m.updateMessage += "，再按 F8 安装，Esc 取消"
		}
		return m, nil
	case tea.KeyMsg:
		if m.cancelUpdate != nil {
			if msg.Type == tea.KeyEsc || msg.String() == "ctrl+c" {
				m.cancelUpdate()
				m.updateMessage = "正在取消更新…"
			}
			return m, nil
		}
		if msg.String() == "ctrl+c" {
			m.stopPlayback()
			return m, tea.Quit
		}

	case tea.WindowSizeMsg:
		m.windowWidth = msg.Width
		m.windowHeight = msg.Height
		m.progress.Width = msg.Width - 10
		if m.progress.Width > 50 {
			m.progress.Width = 50
		}
	}

	switch m.state {
	case stateInput:
		return m.updateInput(msg)
	case stateLoading:
		return m.updateLoading(msg)
	case stateList:
		return m.updateList(msg)
	case statePlaylistResult: // 新增
		return m.updatePlaylistResult(msg)
	case stateDownloading:
		return m.updateDownloading(msg)
	case stateSwitching:
		return m.updateSwitching(msg)
	case stateConfirmDownload:
		return m.updateConfirmDownload(msg)
	}

	return m, nil
}

// --- 1. 输入状态逻辑 ---
func (m modelState) updateInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.Type == tea.KeyF8 {
			expected := m.updateOffer
			ctx, cancel := context.WithCancel(context.Background())
			m.cancelUpdate = cancel
			m.updateMessage = "正在检查新版…"
			if expected != "" {
				m.updateMessage = "正在下载、校验并安装，Esc 取消…"
			}
			return m, func() tea.Msg {
				defer cancel()
				message, version, err := web.UpdateCLI(ctx, expected == "", expected)
				if err != nil && ctx.Err() != nil {
					return updateResult{message: "已取消更新"}
				}
				if err != nil {
					return updateResult{message: err.Error()}
				}
				return updateResult{message: message, version: version}
			}
		}
		if m.updateOffer != "" {
			m.updateOffer, m.updateMessage = "", ""
			if msg.Type == tea.KeyEsc {
				return m, nil
			}
		}
		if msg.Type == tea.KeyTab {
			m.searchType = nextSearchType(m.searchType)
			m.textInput.Placeholder = placeholderForSearchType(m.searchType)
			return m, nil
		}
		switch msg.Type {
		case tea.KeyTab: // 切换搜索类型
			if m.searchType == "song" {
				m.searchType = "playlist"
				m.textInput.Placeholder = "输入歌单关键词或粘贴歌单链接..."
			} else {
				m.searchType = "song"
				m.textInput.Placeholder = "输入歌名、歌手或粘贴分享链接 (Tab 切换)..."
			}
		case tea.KeyEnter:
			val := m.textInput.Value()
			if strings.TrimSpace(val) != "" {
				m.state = stateLoading
				// 重新加载 Cookie 以防外部文件变动
				core.LoadSourceCookies()
				// 清空旧数据
				m.songs = nil
				m.playlists = nil
				return m, tea.Batch(m.spinner.Tick, searchCmd(val, m.searchType, m.sources))
			}
		case tea.KeyEsc:
			return m, tea.Quit
		}
	}
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "w":
			m.state = stateLoading
			m.searchType = searchTypePlaylist
			m.textInput.Placeholder = placeholderForSearchType(m.searchType)
			m.songs = nil
			m.playlists = nil
			m.statusMsg = "正在获取每日推荐歌单..."
			// 重新加载 Cookie 以防外部文件变动
			core.LoadSourceCookies()
			return m, tea.Batch(m.spinner.Tick, recommendPlaylistsCmd(m.sources))
		}
	}
	m.textInput, cmd = m.textInput.Update(msg)
	return m, cmd
}

// --- 2. 加载状态逻辑 ---
type searchResultMsg []model.Song
type playlistResultMsg []model.Playlist
type searchErrorMsg error

func (m modelState) updateLoading(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case searchResultMsg:
		m.songs = msg
		m.playlists = nil
		m.state = stateList
		m.cursor = 0
		m.selected = make(map[int]struct{})

		// 如果是单曲解析（通常通过 URL），自动选中
		if len(m.songs) == 1 && strings.HasPrefix(m.textInput.Value(), "http") {
			m.selected[0] = struct{}{}
			m.statusMsg = fmt.Sprintf("解析成功: %s。按回车下载。", m.songs[0].Name)
		} else {
			if m.searchType == "playlist" { // 从歌单进入
				m.statusMsg = fmt.Sprintf("歌单解析完成，包含 %d 首歌曲（每页 %d）。空格选择，回车下载。", len(m.songs), m.currentPageSize())
			} else {
				m.statusMsg = fmt.Sprintf("找到 %d 首歌曲（每页 %d）。空格选择，回车下载。", len(m.songs), m.currentPageSize())
			}
		}
		if isCollectionSearchType(m.searchType) && !(len(m.songs) == 1 && strings.HasPrefix(m.textInput.Value(), "http")) {
			m.statusMsg = fmt.Sprintf("%s解析完成，包含 %d 首歌曲（每页 %d）。空格选择，回车下载。", collectionLabel(m.searchType), len(m.songs), m.currentPageSize())
		}
		return m, nil
	case playlistResultMsg:
		if len(msg) > 0 && msg[0].Source == "bilibili" && msg[0].Extra["type"] == "favorite" {
			m.searchType = searchTypePlaylist
		}
		m.playlists = msg
		m.songs = nil
		m.state = statePlaylistResult
		m.cursor = 0
		m.statusMsg = fmt.Sprintf("找到 %d 个歌单（每页 %d）。回车查看详情。", len(m.playlists), m.currentPageSize())
		m.statusMsg = fmt.Sprintf("找到 %d 个%s（每页 %d）。回车查看详情。", len(m.playlists), collectionLabel(m.searchType), m.currentPageSize())
		return m, textinput.Blink
	case searchErrorMsg:
		m.state = stateInput
		m.statusMsg = fmt.Sprintf("搜索失败: %v", msg)
		return m, textinput.Blink
	}
	return m, nil
}

// --- 3.5 歌单结果逻辑 ---
func (m modelState) updatePlaylistResult(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.playlists)-1 {
				m.cursor++
			}
		case "pgup":
			m.cursor = m.moveCursorByPage(m.cursor, -1, len(m.playlists))
		case "pgdown":
			m.cursor = m.moveCursorByPage(m.cursor, 1, len(m.playlists))
		case "q":
			return m, tea.Quit
		case "esc", "b":
			m.state = stateInput
			m.textInput.SetValue("")
			m.textInput.Focus()
			return m, textinput.Blink
		case "enter":
			if m.cursor >= 0 && m.cursor < len(m.playlists) {
				target := m.playlists[m.cursor]
				m.state = stateLoading
				m.statusMsg = fmt.Sprintf("正在获取%s [%s] 详情...", collectionLabel(m.searchType), target.Name)
				return m, tea.Batch(
					m.spinner.Tick,
					fetchCollectionSongsCmd(target.ID, target.Source, m.searchType),
				)
			}
		}
	}
	return m, nil
}

// --- 3. 列表状态逻辑 ---
func (m modelState) updateList(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.songs)-1 {
				m.cursor++
			}
		case "pgup":
			m.cursor = m.moveCursorByPage(m.cursor, -1, len(m.songs))
		case "pgdown":
			m.cursor = m.moveCursorByPage(m.cursor, 1, len(m.songs))
		case " ":
			if _, ok := m.selected[m.cursor]; ok {
				delete(m.selected, m.cursor)
			} else {
				m.selected[m.cursor] = struct{}{}
			}
		case "a":
			if len(m.selected) == len(m.songs) && len(m.songs) > 0 {
				m.selected = make(map[int]struct{})
				m.statusMsg = "已取消全部选择"
			} else {
				for i := range m.songs {
					m.selected[i] = struct{}{}
				}
				m.statusMsg = fmt.Sprintf("已选中全部 %d 首歌曲", len(m.songs))
			}
		case "q":
			m.stopPlayback()
			return m, tea.Quit
		case "esc", "b":
			m.stopPlayback()
			m.state = stateInput
			m.textInput.SetValue("")
			m.textInput.Focus()
			return m, textinput.Blink
		case "p":
			if len(m.songs) == 0 || m.cursor < 0 || m.cursor >= len(m.songs) {
				return m, nil
			}
			m.stopPlayback()
			if err := m.startPlayback(m.songs[m.cursor]); err != nil {
				m.statusMsg = fmt.Sprintf("播放失败: %v", err)
			} else {
				m.statusMsg = fmt.Sprintf("▶ 正在播放: %s", m.playingName)
			}
			return m, nil
		case "s":
			if m.playCmd != nil {
				m.stopPlayback()
				m.statusMsg = "⏹ 已停止播放"
			}
			return m, nil
		case "enter":
			if len(m.selected) == 0 && m.cursor >= 0 && m.cursor < len(m.songs) {
				m.selected = map[int]struct{}{m.cursor: {}}
			}
			m.downloadQueue = nil
			keys := make([]string, 0, len(m.selected))
			for i := range m.songs {
				if _, selected := m.selected[i]; selected {
					m.downloadQueue = append(m.downloadQueue, m.songs[i])
					keys = append(keys, core.SongKey(&m.songs[i]))
				}
			}
			if len(m.downloadQueue) == 0 {
				return m, nil
			}
			index, err := core.LoadDownloadDedupKeys(keys)
			if err != nil {
				m.statusMsg = fmt.Sprintf("读取下载记录失败: %v", err)
				return m, nil
			}
			m.allSongsSet = index
			m.totalToDl = len(m.downloadQueue)
			m.downloaded = 0
			m.skipped = 0
			m.failed = 0

			skipCount := core.CountSkippable(m.downloadQueue, m.allSongsSet, m.outDir)
			m.state = stateConfirmDownload
			if skipCount > 0 {
				m.statusMsg = fmt.Sprintf("共 %d 首，其中 %d 首已在本地曲库（将跳过），Enter 确认下载 / Esc 取消", m.totalToDl, skipCount)
			} else {
				m.statusMsg = fmt.Sprintf("共 %d 首，确认开始下载？Enter 确认 / Esc 取消", m.totalToDl)
			}
			return m, nil
		case "r":
			if len(m.songs) == 0 || m.cursor < 0 || m.cursor >= len(m.songs) {
				return m, nil
			}

			if len(m.selected) == 0 {
				m.selected[m.cursor] = struct{}{}
			}

			m.switchQueue = m.switchQueue[:0]
			for idx := range m.selected {
				if idx >= 0 && idx < len(m.songs) {
					m.switchQueue = append(m.switchQueue, idx)
				}
			}
			if len(m.switchQueue) == 0 {
				return m, nil
			}

			m.switchTotal = len(m.switchQueue)
			m.switched = 0
			m.state = stateSwitching
			m.statusMsg = fmt.Sprintf("正在换源... 0/%d", m.switchTotal)

			firstIdx := m.switchQueue[0]
			return m, tea.Batch(
				m.spinner.Tick,
				m.progress.SetPercent(0),
				switchSourceCmd(firstIdx, m.songs[firstIdx]),
			)
		}
	}
	return m, nil
}

// --- 4. 下载状态逻辑 ---
type downloadOneFinishedMsg struct {
	err     error
	song    model.Song
	skipped bool // 因已存在而跳过
}

type switchSourceResultMsg struct {
	index int
	song  model.Song
	err   error
}

func (m modelState) updateDownloading(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case progress.FrameMsg:
		progressModel, cmd := m.progress.Update(msg)
		m.progress = progressModel.(progress.Model)
		return m, cmd

	case downloadOneFinishedMsg:
		if msg.skipped {
			m.skipped++
			m.statusMsg = fmt.Sprintf("⏭ 已跳过: %s - %s (已存在)", msg.song.Name, msg.song.Artist)
		} else if msg.err != nil {
			m.failed++
			m.statusMsg = fmt.Sprintf("❌ 失败: %s - %s (%v)", msg.song.Name, msg.song.Artist, msg.err)
		} else {
			m.downloaded++
			m.statusMsg = fmt.Sprintf("✅ 完成: %s - %s", msg.song.Name, msg.song.Artist)
		}

		pct := float64(m.downloaded+m.skipped+m.failed) / float64(m.totalToDl)
		if len(m.downloadQueue) > 0 {
			m.downloadQueue = m.downloadQueue[1:]
		}

		cmds := []tea.Cmd{m.progress.SetPercent(pct)}

		if m.downloaded+m.skipped+m.failed >= m.totalToDl {
			m.state = stateList
			m.selected = make(map[int]struct{})
			m.statusMsg = fmt.Sprintf("✅ 任务结束  成功: %d | 跳过: %d | 失败: %d", m.downloaded, m.skipped, m.failed)
			return m, nil
		}

		cmds = append(cmds, downloadNextCmd(m.downloadQueue, m.outDir, m.withCover, m.withLyrics, m.allSongsSet))
		return m, tea.Batch(cmds...)
	}
	return m, nil
}

// --- 4.3 下载前确认状态逻辑 ---
func (m modelState) updateConfirmDownload(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			m.state = stateDownloading
			m.statusMsg = "正在准备下载..."
			return m, tea.Batch(
				m.spinner.Tick,
				downloadNextCmd(m.downloadQueue, m.outDir, m.withCover, m.withLyrics, m.allSongsSet),
			)
		case "esc":
			m.state = stateList
			m.statusMsg = "已取消下载"
			return m, nil
		}
	}
	return m, nil
}

// --- 4.5 换源状态逻辑 ---
func (m modelState) updateSwitching(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case progress.FrameMsg:
		progressModel, cmd := m.progress.Update(msg)
		m.progress = progressModel.(progress.Model)
		return m, cmd
	case switchSourceResultMsg:
		m.switched++
		if msg.err == nil && msg.index >= 0 && msg.index < len(m.songs) {
			m.songs[msg.index] = msg.song
		}

		pct := float64(m.switched) / float64(m.switchTotal)
		if m.switched >= m.switchTotal {
			m.state = stateList
			m.statusMsg = fmt.Sprintf("换源完成: %d/%d", m.switched, m.switchTotal)
			m.selected = make(map[int]struct{})
			m.switchQueue = nil
			return m, m.progress.SetPercent(1)
		}

		m.statusMsg = fmt.Sprintf("正在换源... %d/%d", m.switched, m.switchTotal)
		if len(m.switchQueue) > 0 {
			m.switchQueue = m.switchQueue[1:]
		}
		if len(m.switchQueue) == 0 {
			m.state = stateList
			m.statusMsg = fmt.Sprintf("换源完成: %d/%d", m.switched, m.switchTotal)
			m.selected = make(map[int]struct{})
			return m, m.progress.SetPercent(1)
		}

		nextIdx := m.switchQueue[0]
		return m, tea.Batch(
			m.progress.SetPercent(pct),
			switchSourceCmd(nextIdx, m.songs[nextIdx]),
		)
	}
	return m, nil
}

// --- 辅助命令 ---

func probeSongDetails(song *model.Song) (playable bool) {
	if song == nil {
		return false
	}
	defer func() { song.IsInvalid = !playable }()
	dlFunc := core.GetProbeURLFunc(song.Source)
	if dlFunc == nil {
		return false
	}
	urlStr, err := dlFunc(song)
	if err != nil || urlStr == "" {
		return false
	}
	req, err := core.BuildSourceRequest(http.MethodGet, urlStr, song.Source, "bytes=0-1")
	if err != nil {
		return false
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return false
	}

	var size int64
	// 优先从 Content-Range 获取总大小
	cr := resp.Header.Get("Content-Range")
	if parts := strings.Split(cr, "/"); len(parts) == 2 {
		fmt.Sscanf(parts[1], "%d", &size)
	}
	// 降级使用 Content-Length
	if size == 0 && resp.StatusCode == http.StatusOK {
		size = resp.ContentLength
	}

	if size > 0 {
		song.Size = size
		// 计算码率: Size(bytes) * 8 / Duration(seconds) / 1000 = kbps
		if song.Duration > 0 {
			song.Bitrate = int(size / 125 / int64(song.Duration))
		}
	}
	return true
}

// 批量并发探测
func probeSongsBatch(songs []model.Song) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 5) // 限制并发数为 5

	for i := range songs {
		if songs[i].Size == 0 {
			sem <- struct{}{}
			wg.Add(1)
			go func(s *model.Song) {
				defer wg.Done()
				defer func() { <-sem }() // 释放令牌
				probeSongDetails(s)
			}(&songs[i])
		}
	}
	wg.Wait()
}

// 异步搜索/解析命令 (修改版)
func searchCmd(keyword string, searchType string, sources []string) tea.Cmd {
	return func() tea.Msg {
		// 1. 链接解析模式
		keyword = core.BilibiliShareURL(keyword)
		if strings.HasPrefix(keyword, "http") || strings.HasPrefix(keyword, "spotify:") {
			uid, mediaID := core.BilibiliFavoriteIDs(keyword)
			if mediaID != "" {
				_, songs, err := core.GetParsePlaylistFunc("bilibili")(keyword)
				if err != nil {
					return searchErrorMsg(err)
				}
				return searchResultMsg(songs)
			}
			if uid != "" {
				folders, err := core.BilibiliFavoriteFolders(uid)
				if err != nil {
					return searchErrorMsg(err)
				}
				if len(folders) == 0 {
					return searchErrorMsg(fmt.Errorf("该用户没有可见的B站收藏夹"))
				}
				return playlistResultMsg(folders)
			}
			src := core.DetectSource(keyword)
			if src == "" {
				return searchErrorMsg(fmt.Errorf("不支持该链接的解析，或无法识别来源"))
			}

			// 优先尝试单曲解析
			parseFn := core.GetParseFunc(src)
			if parseFn != nil {
				if song, err := parseFn(keyword); err == nil && song != nil {
					probeSongDetails(song)
					return searchResultMsg([]model.Song{*song})
				}
			}

			// 尝试歌单解析
			parsePlFn := core.GetParsePlaylistFunc(src)
			if parsePlFn != nil {
				if _, songs, err := parsePlFn(keyword); err == nil && len(songs) > 0 {
					probeSongsBatch(songs)
					return searchResultMsg(songs)
				}
			}

			parseAlbumFn := core.GetParseAlbumFunc(src)
			if parseAlbumFn != nil {
				if _, songs, err := parseAlbumFn(keyword); err == nil && len(songs) > 0 {
					probeSongsBatch(songs)
					return searchResultMsg(songs)
				}
			}

			return searchErrorMsg(fmt.Errorf("解析失败: 暂不支持 %s 平台的此链接类型或解析出错", src))
		}

		// 2. 关键词搜索模式
		targetSources := sources
		if len(targetSources) == 0 {
			targetSources = defaultSourcesForSearchType(searchType)
		}

		var wg sync.WaitGroup
		var mu sync.Mutex

		if searchType == searchTypeAlbum {
			albums, failures := core.SearchAlbums(context.Background(), keyword, targetSources)
			if len(albums) > 0 {
				return playlistResultMsg(albums)
			}
			var messages []string
			for _, src := range targetSources {
				if reason := failures[src]; reason != "" {
					messages = append(messages, core.GetSourceDescription(src)+": "+reason)
				}
			}
			if len(messages) > 0 {
				return searchErrorMsg(fmt.Errorf("%s", strings.Join(messages, "；")))
			}
			return searchErrorMsg(fmt.Errorf("未找到专辑"))
		}

		if searchType == searchTypePlaylist {
			var collections []model.Playlist
			for _, src := range targetSources {
				fn := core.GetPlaylistSearchFunc(src)
				if fn == nil {
					continue
				}
				wg.Go(func() {
					if res, err := fn(keyword); err == nil {
						for i := range res {
							res[i].Source = src
						}
						mu.Lock()
						collections = append(collections, res...)
						mu.Unlock()
					}
				})
			}
			wg.Wait()
			if len(collections) == 0 {
				return searchErrorMsg(fmt.Errorf("未找到%s", collectionLabel(searchType)))
			}
			return playlistResultMsg(collections)
		}

		var allSongs []model.Song
		for _, src := range targetSources {
			fn := core.GetSearchFunc(src)
			if fn == nil {
				continue
			}

			wg.Add(1)
			go func(s string, f func(string) ([]model.Song, error)) {
				defer wg.Done()
				res, err := f(keyword)
				if err == nil && len(res) > 0 {
					for i := range res {
						res[i].Source = s
					}
					mu.Lock()
					allSongs = append(allSongs, res...)
					mu.Unlock()
				}
			}(src, fn)
		}
		wg.Wait()

		if len(allSongs) == 0 {
			return searchErrorMsg(fmt.Errorf("未找到结果"))
		}
		return searchResultMsg(allSongs)
	}
}

func recommendPlaylistsCmd(sources []string) tea.Cmd {
	return func() tea.Msg {
		targetSources := sources
		if len(targetSources) == 0 {
			targetSources = []string{"netease", "qq", "kugou", "kuwo"}
		}

		var wg sync.WaitGroup
		var mu sync.Mutex
		var allPlaylists []model.Playlist

		for _, src := range targetSources {
			fn := core.GetRecommendFunc(src)
			if fn == nil {
				continue
			}
			wg.Add(1)
			go func(s string) {
				defer wg.Done()
				if res, err := fn(); err == nil && len(res) > 0 {
					for i := range res {
						res[i].Source = s
					}
					mu.Lock()
					allPlaylists = append(allPlaylists, res...)
					mu.Unlock()
				}
			}(src)
		}
		wg.Wait()

		if len(allPlaylists) == 0 {
			return searchErrorMsg(fmt.Errorf("未找到推荐歌单"))
		}
		return playlistResultMsg(allPlaylists)
	}
}

func fetchCollectionSongsCmd(id, source, searchType string) tea.Cmd {
	return func() tea.Msg {
		var fn func(string) ([]model.Song, error)
		switch searchType {
		case searchTypeAlbum:
			fn = core.GetAlbumDetailFunc(source)
		default:
			fn = core.GetPlaylistDetailFunc(source)
		}
		if fn == nil {
			return searchErrorMsg(fmt.Errorf("%s 源暂不支持%s详情", source, collectionLabel(searchType)))
		}
		songs, err := fn(id)
		if err != nil {
			return searchErrorMsg(err)
		}
		if len(songs) == 0 {
			return searchErrorMsg(fmt.Errorf("歌单为空"))
		}

		// 收藏夹已提供视频元数据，大歌单无需逐条请求播放地址。
		if source != "bilibili" || !strings.HasPrefix(id, "fav:") {
			probeSongsBatch(songs)
		}

		return searchResultMsg(songs)
	}
}

func downloadNextCmd(queue []model.Song, outDir string, withCover bool, withLyrics bool, allSongsSet core.DownloadDedupIndex) tea.Cmd {
	return func() tea.Msg {
		if len(queue) == 0 {
			return nil
		}
		target := queue[0]
		result, err := core.DownloadWithDedupCheck(&target, outDir, withCover, withLyrics, allSongsSet)
		return downloadOneFinishedMsg{
			err:     err,
			song:    target,
			skipped: err == nil && result != nil && result.Skipped,
		}
	}
}

// 换源命令
func switchSourceCmd(index int, song model.Song) tea.Cmd {
	return func() tea.Msg {
		newSong, err := findBestSwitchSong(song)
		return switchSourceResultMsg{index: index, song: newSong, err: err}
	}
}

// stopPlayback 停止当前 ffplay 进程并清理临时文件。
func (m *modelState) stopPlayback() {
	if m.playCmd != nil && m.playCmd.Process != nil {
		_ = m.playCmd.Process.Kill()
		_ = m.playCmd.Wait()
	}
	m.playCmd = nil
	if m.playTempFile != "" {
		_ = os.Remove(m.playTempFile)
		m.playTempFile = ""
	}
	m.playingName = ""
}

// startPlayback 启动 ffplay 试听指定歌曲。
func (m *modelState) startPlayback(song model.Song) error {
	ffplayPath, err := core.ResolveFFplayPath()
	if err != nil || ffplayPath == "" {
		return fmt.Errorf("未找到 ffplay，请确认已安装 ffmpeg 并在 PATH 中")
	}

	playURL, tempFile, err := core.PreparePlaybackSource(&song)
	if err != nil {
		return err
	}

	cmd := exec.Command(ffplayPath, core.PlaybackArgs(&song, playURL)...)
	if err := cmd.Start(); err != nil {
		if tempFile != "" {
			_ = os.Remove(tempFile)
		}
		return err
	}

	m.playCmd = cmd
	m.playTempFile = tempFile
	m.playingName = song.Display()
	return nil
}

// --- 换源逻辑（与 Web 相同约束） ---
type switchCandidate struct {
	song    model.Song
	score   float64
	durDiff int
}

func findBestSwitchSong(current model.Song) (model.Song, error) {
	if current.Name == "" {
		return model.Song{}, fmt.Errorf("缺少歌名")
	}
	if current.Source == "" {
		return model.Song{}, fmt.Errorf("缺少来源")
	}

	keyword := current.Name
	if current.Artist != "" {
		keyword = current.Name + " " + current.Artist
	}

	sources := core.GetAllSourceNames()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var candidates []switchCandidate

	for _, src := range sources {
		if src == "" || src == current.Source {
			continue
		}
		if src == "soda" || src == "fivesing" || src == "spotify" {
			continue
		}
		fn := core.GetSearchFunc(src)
		if fn == nil {
			continue
		}

		wg.Add(1)
		go func(s string) {
			defer wg.Done()
			res, err := fn(keyword)
			if (err != nil || len(res) == 0) && current.Artist != "" {
				res, _ = fn(current.Name)
			}
			if len(res) == 0 {
				return
			}
			limit := len(res)
			if limit > 8 {
				limit = 8
			}

			for i := 0; i < limit; i++ {
				cand := res[i]
				cand.Source = s
				score := core.CalcSongSimilarity(current.Name, current.Artist, cand.Name, cand.Artist)
				if score <= 0 {
					continue
				}

				durDiff := 0
				if current.Duration > 0 && cand.Duration > 0 {
					durDiff = core.IntAbs(current.Duration - cand.Duration)
					if !core.IsDurationClose(current.Duration, cand.Duration) {
						continue
					}
				}

				mu.Lock()
				candidates = append(candidates, switchCandidate{song: cand, score: score, durDiff: durDiff})
				mu.Unlock()
			}
		}(src)
	}

	wg.Wait()
	if len(candidates) == 0 {
		return model.Song{}, fmt.Errorf("未找到可换源结果")
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score == candidates[j].score {
			return candidates[i].durDiff < candidates[j].durDiff
		}
		return candidates[i].score > candidates[j].score
	})

	for _, cand := range candidates {
		if validatePlayable(&cand.song) {
			return cand.song, nil
		}
	}

	return model.Song{}, fmt.Errorf("无可播放的换源结果")
}

func validatePlayable(song *model.Song) bool {
	return song != nil && song.ID != "" && song.Source != "soda" && song.Source != "fivesing" && probeSongDetails(song)
}

func truncate(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	return string([]rune(s)[:maxLen-1]) + "…"
}

func getSourceDisplay(s []string) string {
	if len(s) == 0 {
		return "默认源"
	}
	return strings.Join(s, ", ")
}

func (m modelState) View() string {
	var s strings.Builder
	if m.state == stateInput {
		s.WriteString(m.renderInputView())
		return s.String()
	}
	s.WriteString(lipgloss.NewStyle().Foreground(primaryColor).Bold(true).Render("\n🎵 Go Music DL TUI") + "\n\n")

	switch m.state {
	case stateInput:
		s.WriteString("请输入搜索关键字:\n")
		s.WriteString(m.textInput.View())
		modeLabel := "单曲"
		if m.searchType == "playlist" {
			modeLabel = "歌单"
		}
		s.WriteString(fmt.Sprintf("\n\n(当前源: %v)", getSourceDisplay(m.sources)))
		s.WriteString(fmt.Sprintf("\n(当前模式: %s搜索)", modeLabel))
		s.WriteString("\n(按 Enter 搜索/解析, Tab 切换搜歌/歌单, w 每日推荐, Ctrl+C 退出)")
		cookies := core.CM.GetAll()
		if len(cookies) > 0 {
			loadedSources := make([]string, 0, len(cookies))
			for k := range cookies {
				loadedSources = append(loadedSources, k)
			}
			sort.Strings(loadedSources)
			cookieHint := fmt.Sprintf("\n(已加载 Cookie: %s)", strings.Join(loadedSources, ", "))
			s.WriteString(lipgloss.NewStyle().Foreground(greenColor).Render(cookieHint))
		}
		if m.err != nil {
			s.WriteString(lipgloss.NewStyle().Foreground(redColor).Render(fmt.Sprintf("\n\n❌ %v", m.err)))
		}
	case stateLoading:
		s.WriteString(fmt.Sprintf("\n %s 正在处理 '%s' ...\n", m.spinner.View(), m.textInput.Value()))
	case stateList:
		s.WriteString(m.renderTable())
		s.WriteString("\n")
		statusStyle := lipgloss.NewStyle().Foreground(subtleColor)
		s.WriteString(statusStyle.Render(m.statusMsg))
		s.WriteString("\n\n")
		s.WriteString(statusStyle.Render("↑/↓: 移动 • PgUp/PgDn: 翻页 • 空格: 选择 • a: 全选/清空 • p: 播放 • s: 停止 • r: 换源 • Enter: 下载 • b: 返回 • q: 退出"))
	case statePlaylistResult: // 新增
		s.WriteString(m.renderCollectionTable())
		s.WriteString("\n")
		statusStyle := lipgloss.NewStyle().Foreground(subtleColor)
		s.WriteString(statusStyle.Render(m.statusMsg))
		s.WriteString("\n\n")
		s.WriteString(statusStyle.Render("↑/↓: 移动 • PgUp/PgDn: 翻页 • Enter: 查看详情 • b: 返回 • q: 退出"))
	case stateDownloading:
		s.WriteString("\n")
		s.WriteString(m.progress.View() + "\n\n")
		s.WriteString(fmt.Sprintf("%s 成功: %d | 跳过: %d | 失败: %d  (共 %d)\n", m.spinner.View(), m.downloaded, m.skipped, m.failed, m.totalToDl))
		if len(m.downloadQueue) > 0 {
			current := m.downloadQueue[0]
			s.WriteString(lipgloss.NewStyle().Foreground(yellowColor).Render(fmt.Sprintf("-> %s - %s", current.Name, current.Artist)))
		}
		s.WriteString("\n\n" + lipgloss.NewStyle().Foreground(subtleColor).Render(m.statusMsg))
	case stateConfirmDownload:
		s.WriteString("\n")
		s.WriteString(lipgloss.NewStyle().Foreground(yellowColor).Render("⚠ 下载确认\n\n"))
		s.WriteString(lipgloss.NewStyle().Foreground(subtleColor).Render(m.statusMsg + "\n\n"))
		s.WriteString(lipgloss.NewStyle().Foreground(subtleColor).Render("Enter: 确认下载  •  Esc: 取消"))
	case stateSwitching:
		s.WriteString("\n")
		s.WriteString(m.progress.View() + "\n\n")
		s.WriteString(fmt.Sprintf("%s %s\n", m.spinner.View(), m.statusMsg))
	}
	return s.String()
}

func (m modelState) renderInputView() string {
	var s strings.Builder
	s.WriteString("请输入搜索关键字:\n")
	s.WriteString(m.textInput.View())
	s.WriteString(fmt.Sprintf("\n\n(当前源: %v)", getSourceDisplay(m.sources)))
	s.WriteString(fmt.Sprintf("\n(当前模式: %s搜索)", searchTypeLabel(m.searchType)))
	s.WriteString("\n(按 Enter 搜索/解析, Tab 切换单曲/歌单/专辑, w 每日推荐, F8 检查更新, Ctrl+C 退出)")
	if m.updateMessage != "" {
		s.WriteString("\n" + m.updateMessage)
	}

	cookies := core.CM.GetAll()
	if len(cookies) > 0 {
		loadedSources := make([]string, 0, len(cookies))
		for k := range cookies {
			loadedSources = append(loadedSources, k)
		}
		sort.Strings(loadedSources)
		cookieHint := fmt.Sprintf("\n(已加载 Cookie: %s)", strings.Join(loadedSources, ", "))
		s.WriteString(lipgloss.NewStyle().Foreground(greenColor).Render(cookieHint))
	}
	if m.err != nil {
		s.WriteString(lipgloss.NewStyle().Foreground(redColor).Render(fmt.Sprintf("\n\n错误: %v", m.err)))
	}
	return s.String()
}

func (m modelState) renderTable() string {
	const (
		colCheck  = 6
		colIdx    = 4
		colTitle  = 25
		colArtist = 15
		colAlbum  = 15
		colDur    = 8
		colSize   = 10
		colBit    = 11
		colSrc    = 10
	)
	var b strings.Builder
	header := lipgloss.JoinHorizontal(lipgloss.Left,
		headerStyle.Width(colCheck).Render("[选]"),
		headerStyle.Width(colIdx).Render("ID"),
		headerStyle.Width(colTitle).Render("歌名"),
		headerStyle.Width(colArtist).Render("歌手"),
		headerStyle.Width(colAlbum).Render("专辑"),
		headerStyle.Width(colDur).Render("时长"),
		headerStyle.Width(colSize).Render("大小"),
		headerStyle.Width(colBit).Render("码率"),
		headerStyle.Width(colSrc).Render("来源"),
	)
	b.WriteString(header + "\n")
	currentPage, totalPages := m.currentPageInfo(len(m.songs))
	b.WriteString(lipgloss.NewStyle().Foreground(subtleColor).Render(fmt.Sprintf("第 %d/%d 页，每页 %d 条", currentPage, totalPages, m.currentPageSize())) + "\n")
	start, end := m.calculatePagination()
	for i := start; i < end; i++ {
		song := m.songs[i]
		isCursor := (m.cursor == i)
		_, isSelected := m.selected[i]

		checkStr := "[ ]"
		if isSelected {
			checkStr = checkedStyle.Render("[✓]")
		}

		var sizeStr string
		if song.IsInvalid {
			// 仅标记文件详情为红色提示，但不影响勾选状态显示
			sizeStr = lipgloss.NewStyle().Foreground(redColor).Render("!无效")
		} else {
			sizeStr = song.FormatSize()
		}

		idxStr := fmt.Sprintf("%d", i+1)
		title := truncate(song.Name, colTitle-4)
		artist := truncate(song.Artist, colArtist-2)
		album := truncate(song.Album, colAlbum-2)
		dur := song.FormatDuration()
		bitrate := "-"
		if song.Bitrate > 0 {
			bitrate = fmt.Sprintf("%d kbps", song.Bitrate)
		}
		src := song.Source
		style := rowStyle
		if isCursor {
			style = selectedRowStyle
		}
		renderCell := func(text string, width int, style lipgloss.Style) string {
			return style.Width(width).MaxHeight(1).Render(text)
		}
		row := lipgloss.JoinHorizontal(lipgloss.Left,
			renderCell(checkStr, colCheck, style),
			renderCell(idxStr, colIdx, style),
			renderCell(title, colTitle, style),
			renderCell(artist, colArtist, style),
			renderCell(album, colAlbum, style),
			renderCell(dur, colDur, style),
			renderCell(sizeStr, colSize, style),
			renderCell(bitrate, colBit, style),
			renderCell(src, colSrc, style),
		)
		b.WriteString(row + "\n")
	}
	return b.String()
}

func (m modelState) renderCollectionTable() string {
	const (
		colIdx     = 4
		colTitle   = 40
		colCount   = 10
		colCreator = 20
		colSrc     = 10
	)

	var b strings.Builder
	header := lipgloss.JoinHorizontal(lipgloss.Left,
		headerStyle.Width(colIdx).Render("ID"),
		headerStyle.Width(colTitle).Render(collectionLabel(m.searchType)+"名称"),
		headerStyle.Width(colCount).Render(collectionCountLabel(m.searchType)),
		headerStyle.Width(colCreator).Render(collectionCreatorLabel(m.searchType)),
		headerStyle.Width(colSrc).Render("来源"),
	)
	b.WriteString(header + "\n")

	currentPage, totalPages := m.currentPageInfo(len(m.playlists))
	b.WriteString(lipgloss.NewStyle().Foreground(subtleColor).Render(fmt.Sprintf("第 %d/%d 页，每页 %d 条", currentPage, totalPages, m.currentPageSize())) + "\n")

	start, end := m.calculatePlaylistPagination()
	for i := start; i < end; i++ {
		pl := m.playlists[i]
		isCursor := (m.cursor == i)

		idxStr := fmt.Sprintf("%d", i+1)
		title := truncate(pl.Name, colTitle-2)
		count := fmt.Sprintf("%d", pl.TrackCount)
		creator := truncate(pl.Creator, colCreator-2)
		src := pl.Source

		style := rowStyle
		if isCursor {
			style = selectedRowStyle
		}
		renderCell := func(text string, width int, style lipgloss.Style) string {
			return style.Width(width).MaxHeight(1).Render(text)
		}
		row := lipgloss.JoinHorizontal(lipgloss.Left,
			renderCell(idxStr, colIdx, style),
			renderCell(title, colTitle, style),
			renderCell(count, colCount, style),
			renderCell(creator, colCreator, style),
			renderCell(src, colSrc, style),
		)
		b.WriteString(row + "\n")
	}
	return b.String()
}

func (m modelState) calculatePagination() (int, int) {
	return m.pageRangeForCursor(len(m.songs))
}

func (m modelState) calculatePlaylistPagination() (int, int) {
	return m.pageRangeForCursor(len(m.playlists))
}

func (m modelState) currentPageSize() int {
	if m.pageSize <= 0 {
		return core.DefaultCLIPageSize
	}
	pageSize := m.pageSize
	if pageSize == legacyCLIDefaultPageSize {
		if maxRows := m.maxRowsForListView(); maxRows > 0 && maxRows < pageSize {
			pageSize = maxRows
		}
	}
	return pageSize
}

func (m modelState) maxRowsForListView() int {
	if m.windowHeight <= 0 {
		return 0
	}
	available := m.windowHeight - listViewReservedRows
	if available < 1 {
		return 1
	}
	return available
}

func (m modelState) pageRangeForCursor(total int) (int, int) {
	if total <= 0 {
		return 0, 0
	}
	pageSize := m.currentPageSize()
	start := (m.cursor / pageSize) * pageSize
	if start < 0 {
		start = 0
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return start, end
}

func (m modelState) currentPageInfo(total int) (int, int) {
	if total <= 0 {
		return 1, 1
	}
	pageSize := m.currentPageSize()
	totalPages := (total + pageSize - 1) / pageSize
	page := (m.cursor / pageSize) + 1
	if page < 1 {
		page = 1
	}
	if page > totalPages {
		page = totalPages
	}
	return page, totalPages
}

func (m modelState) moveCursorByPage(cursor int, delta int, total int) int {
	if total <= 0 {
		return 0
	}
	next := cursor + delta*m.currentPageSize()
	if next < 0 {
		next = 0
	}
	if next >= total {
		next = total - 1
	}
	return next
}
