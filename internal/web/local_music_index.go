package web

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func formatSizeForIndex(size int64) string {
	if size == 0 {
		return "-"
	}
	mb := float64(size) / 1024 / 1024
	return fmt.Sprintf("%.2f MB", mb)
}

// LocalMusicIndex 是下载目录的搜索索引行。磁盘文件仍是唯一真相，
// 该表只用于加速对大量本地文件的关键词搜索。主键沿用 base64(相对路径)。
type LocalMusicIndex struct {
	ID        string    `gorm:"column:id;primaryKey"`
	RelPath   string    `gorm:"column:rel_path;uniqueIndex;not null"`
	Name      string    `gorm:"column:name;index"`
	Artist    string    `gorm:"column:artist;index"`
	Album     string    `gorm:"column:album;index"`
	Duration  int       `gorm:"column:duration"`
	Size      int64     `gorm:"column:size"`
	Ext       string    `gorm:"column:ext"`
	Cover     string    `gorm:"column:cover"`
	HasCover  bool      `gorm:"column:has_cover"`
	HasLyric  bool      `gorm:"column:has_lyric"`
	ModTime   time.Time `gorm:"column:mod_time"`
	ScannedAt time.Time `gorm:"column:scanned_at;index"`
}

func (LocalMusicIndex) TableName() string { return "local_music_index" }

func containsLocalSource(sources []string) bool {
	for _, s := range sources {
		if isLocalMusicSource(s) {
			return true
		}
	}
	return false
}

func localMusicIndexExtra(row *LocalMusicIndex) map[string]string {
	extra := map[string]string{
		"local_music": "true",
		"file_id":     row.ID,
		"rel_path":    row.RelPath,
		"ext":         row.Ext,
	}
	if row.HasCover {
		extra["cover"] = "true"
	}
	if row.HasLyric {
		extra["lyric"] = "true"
	}
	return extra
}

func localMusicTrackFromIndexRow(rootAbs string, row *LocalMusicIndex) *localMusicTrack {
	if row == nil || strings.TrimSpace(row.RelPath) == "" {
		return nil
	}

	cover := row.Cover
	if cover == "" && row.HasCover {
		cover = RoutePrefix + "/local_music/cover?id=" + url.QueryEscape(row.ID)
	}
	return &localMusicTrack{
		ID:         row.ID,
		Source:     localMusicSource,
		Name:       row.Name,
		Artist:     row.Artist,
		Album:      row.Album,
		Cover:      cover,
		Duration:   row.Duration,
		Filename:   filepath.Base(row.RelPath),
		RelPath:    row.RelPath,
		Ext:        row.Ext,
		Size:       row.Size,
		SizeText:   formatSizeForIndex(row.Size),
		ModifiedAt: row.ModTime,
		Extra:      localMusicIndexExtra(row),
		absPath:    filepath.Join(rootAbs, filepath.FromSlash(row.RelPath)),
		modTime:    row.ModTime,
	}
}

// hydrateLocalMusicMetaCacheFromIndex turns persisted index rows into a warm
// metadata cache. A filesystem refresh still stats files to detect additions,
// deletions and edits, but unchanged files no longer need tag parsing or a
// separate ffprobe process.
func hydrateLocalMusicMetaCacheFromIndex(rootAbs string) {
	if db == nil || strings.TrimSpace(rootAbs) == "" {
		return
	}
	rootAbs = filepath.Clean(rootAbs)
	localMusicMetaCacheMu.RLock()
	alreadyHydrated := localMusicMetaCacheRoot == rootAbs
	localMusicMetaCacheMu.RUnlock()
	if alreadyHydrated {
		return
	}
	markHydrated := func() {
		localMusicMetaCacheMu.Lock()
		localMusicMetaCacheRoot = rootAbs
		localMusicMetaCacheMu.Unlock()
	}

	const batchSize = 500
	lastID := ""
	for {
		var rows []LocalMusicIndex
		query := db.Order("id ASC").Limit(batchSize)
		if lastID != "" {
			query = query.Where("id > ?", lastID)
		}
		if err := query.Find(&rows).Error; err != nil {
			return
		}
		for i := range rows {
			track := localMusicTrackFromIndexRow(rootAbs, &rows[i])
			if track != nil {
				cacheLocalMusicTrack(rootAbs, track)
			}
		}
		if len(rows) < batchSize {
			markHydrated()
			return
		}
		lastID = rows[len(rows)-1].ID
	}
}

func localMusicTrackToIndexRow(track *localMusicTrack, scannedAt time.Time) LocalMusicIndex {
	hasCover := strings.TrimSpace(track.Cover) != ""
	hasLyric := false
	if track.Extra != nil {
		if track.Extra["cover"] == "true" {
			hasCover = true
		}
		hasLyric = track.Extra["lyric"] == "true"
	}
	return LocalMusicIndex{
		ID:        track.ID,
		RelPath:   track.RelPath,
		Name:      track.Name,
		Artist:    track.Artist,
		Album:     track.Album,
		Duration:  track.Duration,
		Size:      track.Size,
		Ext:       track.Ext,
		Cover:     track.Cover,
		HasCover:  hasCover,
		HasLyric:  hasLyric,
		ModTime:   track.modTime,
		ScannedAt: scannedAt,
	}
}

// syncLocalMusicIndex 全量扫描下载目录并把结果 upsert 进索引表，
// 同时清扫掉本轮未出现（文件已消失）的行。
func syncLocalMusicIndex() error {
	if db == nil {
		return nil
	}
	tracks, dir, exists, err := scanLocalMusicTracks()
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	if err := syncTracksToIndex(tracks); err != nil {
		return err
	}
	// 磁盘是唯一真相：扫完盘顺手对账下载去重索引，把文件已经不在本地的记录回收掉，
	// 否则用户在 NAS 后台删掉文件后再下载，仍然会被判定为「已下载」而跳过。
	reconcileDownloadDedupWithScan(tracks, dir)
	storeLocalMusicScanSnapshot(localMusicScanSnapshot{
		Dir:       dir,
		Tracks:    tracks,
		Exists:    exists,
		ScannedAt: time.Now(),
	})
	return nil
}

// syncLocalMusicIndexAsync runs an explicit background rebuild. Normal startup
// uses the persisted index and defers scanning until local music is opened.
func syncLocalMusicIndexAsync() {
	go func() {
		_ = syncLocalMusicIndex()
	}()
}

// reconcileDownloadDedupWithScan 用一次全量扫盘结果对账下载去重索引。keep 之外的
// 歌说明磁盘上已经没有文件，对应记录会被回收；路径有变化的会被更新。
//
// 只在扫描到至少一个音频文件时才动去重索引：下载目录被整个清空（或挂载点掉了）
// 时宁可保守，避免一次性清光下载去重记录。
func reconcileDownloadDedupWithScan(tracks []*localMusicTrack, outDir string) {
	if len(tracks) == 0 {
		return
	}
	keep := make(map[string]string, len(tracks))
	for _, track := range tracks {
		if track == nil {
			continue
		}
		keep[core.SongKey(&model.Song{Name: track.Name, Artist: track.Artist})] = track.RelPath
	}
	_, _ = core.PruneDownloadDedup(outDir, keep)
}

// resolveLegacyDedupForSong 处理没有记录文件路径的旧去重记录：拿歌名+歌手去本地曲库
// 索引反查，确认真实文件还在不在。查不到就回收记录（这次下载不再被跳过），查到就
// 把路径补回去，后续判定可以直接走文件校验。
func resolveLegacyDedupForSong(index core.DownloadDedupIndex, song *model.Song) {
	if index == nil || song == nil {
		return
	}
	key := core.SongKey(song)
	relPath, exists := index[key]
	if !exists || strings.TrimSpace(relPath) != "" {
		return
	}

	if row, _, err := findLocalMusicMatch(song.Name, song.Artist); err != nil {
		return
	} else if row != nil &&
		strings.EqualFold(strings.TrimSpace(row.Name), strings.TrimSpace(song.Name)) &&
		strings.EqualFold(strings.TrimSpace(row.Artist), strings.TrimSpace(song.Artist)) {
		index[key] = row.RelPath
		_ = core.SaveDownloadDedupEntry(song.Name, song.Artist, row.RelPath)
		return
	}

	tracks, _, dirExists, err, _, _ := scanLocalMusicTracksCached(true)
	if err != nil || !dirExists {
		return
	}

	var match *localMusicTrack
	for _, track := range tracks {
		if track == nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(track.Name), strings.TrimSpace(song.Name)) &&
			strings.EqualFold(strings.TrimSpace(track.Artist), strings.TrimSpace(song.Artist)) {
			match = track
			break
		}
	}
	if match == nil {
		_ = core.ForgetDownloadedSong(song.Name, song.Artist, "")
		delete(index, key)
		return
	}

	index[key] = match.RelPath
	_ = core.SaveDownloadDedupEntry(song.Name, song.Artist, match.RelPath)
}

// Read past stale rows so removing a file cannot shift the next page past
// a live track. Only confirmed missing files are removed, never I/O errors.
func readLocalIndexPage(query *gorm.DB, root string, offset, limit int) ([]LocalMusicIndex, int64, error) {
	var live []LocalMusicIndex
	var stale []string
	if limit <= 0 {
		limit = 200
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, 0, err
	}
	for len(live) < limit {
		var rows []LocalMusicIndex
		n := min(500, max(32, limit-len(live)))
		err := query.Session(&gorm.Session{}).Order("mod_time DESC, rel_path COLLATE NOCASE, rel_path").Offset(offset).Limit(n).Find(&rows).Error
		if err != nil {
			return nil, 0, err
		}
		for _, row := range rows {
			if len(live) == limit {
				break
			}
			if !filepath.IsLocal(filepath.FromSlash(row.RelPath)) {
				stale = append(stale, row.ID)
				continue
			}
			info, err := os.Stat(filepath.Join(root, filepath.FromSlash(row.RelPath)))
			switch {
			case os.IsNotExist(err), err == nil && info.IsDir():
				stale = append(stale, row.ID)
			case err == nil:
				live = append(live, row)
			default:
				return nil, 0, err
			}
		}
		if len(rows) < n {
			break
		}
		offset += n
	}
	var removed int64
	for ids := range slices.Chunk(stale, 500) {
		result := db.Where("id IN ?", ids).Delete(&LocalMusicIndex{})
		if result.Error != nil {
			return nil, removed, result.Error
		}
		removed += result.RowsAffected
	}
	return live, removed, nil
}

func loadTracksFromIndex(offset int, limit int) ([]*localMusicTrack, int, bool) {
	if db == nil {
		return nil, 0, false
	}
	var total int64
	if err := db.Model(&LocalMusicIndex{}).Count(&total).Error; err != nil || total == 0 {
		return nil, 0, false
	}
	if int64(offset) >= total {
		return []*localMusicTrack{}, int(total), true
	}
	root, err := filepath.Abs(localMusicDownloadDir())
	if err != nil {
		return nil, 0, false
	}
	rows, removed, err := readLocalIndexPage(db, root, offset, limit)
	if err != nil || len(rows) == 0 {
		return nil, 0, false
	}
	tracks := make([]*localMusicTrack, 0, len(rows))
	for i := range rows {
		tracks = append(tracks, localMusicTrackFromIndexRow(root, &rows[i]))
	}
	return tracks, int(total - removed), true
}

// syncTracksToIndex writes one completed scan and removes rows that did not
// appear in that scan, including the case where the directory is now empty.
func syncTracksToIndex(tracks []*localMusicTrack) error {
	database := db
	if database == nil {
		return nil
	}
	runStart := time.Now()
	rows := make([]LocalMusicIndex, 0, len(tracks))
	for _, t := range tracks {
		if t == nil {
			continue
		}
		rows = append(rows, localMusicTrackToIndexRow(t, runStart))
	}
	return database.Transaction(func(tx *gorm.DB) error {
		if len(rows) > 0 {
			if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).CreateInBatches(rows, 75).Error; err != nil {
				return err
			}
		}
		return tx.Where("scanned_at < ?", runStart).Delete(&LocalMusicIndex{}).Error
	})
}

// findLocalMusicMatch finds a real file among plausible index candidates.
// An index can temporarily retain rows for files moved outside the download
// directory, so checking only the first row makes otherwise valid matches fail.
func findLocalMusicMatch(name string, artist string) (*LocalMusicIndex, string, error) {
	if db == nil {
		return nil, "", nil
	}
	rootAbs, err := filepath.Abs(localMusicDownloadDir())
	if err != nil {
		return nil, "", err
	}

	if strings.TrimSpace(name) == "" {
		return nil, "", nil
	}
	query := db
	if artist != "" {
		query = db.Where("artist = ?", artist)
	}
	// Use a new statement for each lookup so the exact and fuzzy predicates
	// do not accumulate on the same GORM query.
	for _, fuzzy := range []bool{false, true} {
		q := query.Session(&gorm.Session{})
		if fuzzy {
			q = q.Where("name LIKE ? ESCAPE '!'", localSearchPattern(name))
		} else {
			q = q.Where("name = ?", name)
		}
		rows, _, err := readLocalIndexPage(q, rootAbs, 0, 1)
		if err != nil {
			return nil, "", err
		}
		if len(rows) > 0 {
			return &rows[0], filepath.Join(rootAbs, filepath.FromSlash(rows[0].RelPath)), nil
		}
	}
	return nil, "", nil
}

var localSearchEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func localSearchPattern(text string) string {
	return "%" + localSearchEscaper.Replace(text) + "%"
}

// upsertLocalMusicIndexRow 针对单个文件做定向 upsert（上传后用）。
func upsertLocalMusicIndexRow(track *localMusicTrack) {
	if db == nil || track == nil {
		return
	}
	row := localMusicTrackToIndexRow(track, time.Now())
	_ = db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

// deleteLocalMusicIndexRow 删除单个索引行（删除文件后用）。
func deleteLocalMusicIndexRow(id string) {
	if db == nil || strings.TrimSpace(id) == "" {
		return
	}
	_ = db.Delete(&LocalMusicIndex{}, "id = ?", id).Error
}

// localMusicSearchSongs 在索引表里按关键词搜索本地歌曲。对返回的每行做
// os.Stat 校验，已不在磁盘上的（删除/移动）一律剔除，保证已删除本地音乐
// 不会出现在搜索结果里。
func localMusicSearchSongs(keyword string, limit int) []model.Song {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" || db == nil {
		return nil
	}
	if limit <= 0 {
		limit = 200
	}

	root, err := filepath.Abs(localMusicDownloadDir())
	if err != nil {
		return nil
	}
	like := localSearchPattern(keyword)
	query := db.Where("name LIKE ? ESCAPE '!' OR artist LIKE ? ESCAPE '!' OR album LIKE ? ESCAPE '!'", like, like, like)
	rows, _, err := readLocalIndexPage(query, root, 0, limit)
	if err != nil {
		return nil
	}
	tracks := make([]*localMusicTrack, 0, len(rows))
	for i := range rows {
		tracks = append(tracks, localMusicTrackFromIndexRow(root, &rows[i]))
	}
	return localMusicTracksToSongs(tracks)
}

// localCollectionSearchPlaylists 在本地歌单（Collection）里按名称/描述/创建者搜索，
// 返回 model.Playlist 卡片（Source=local），用于"歌单搜索 + 勾选 local"。
func localCollectionSearchPlaylists(keyword string) []model.Playlist {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" || db == nil {
		return nil
	}
	like := localSearchPattern(keyword)
	var collections []Collection
	if err := db.Where("name LIKE ? ESCAPE '!' OR description LIKE ? ESCAPE '!' OR creator LIKE ? ESCAPE '!'", like, like, like).
		Order("id DESC").
		Find(&collections).Error; err != nil {
		return nil
	}
	playlists := make([]model.Playlist, 0, len(collections))
	for _, collection := range collections {
		playlists = append(playlists, collection.playlistCard())
	}
	return playlists
}
