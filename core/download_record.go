package core

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/guohuiyuan/music-lib/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	DownloadStatusSuccess = "success"
	DownloadStatusSkipped = "skipped"
	DownloadStatusFailed  = "failed"
)

// DownloadRecord keeps the user-visible download history in SQLite.
type DownloadRecord struct {
	ID         uint      `gorm:"primaryKey"`
	Name       string    `gorm:"size:512;not null;index"`
	Artist     string    `gorm:"size:512;not null;index"`
	Source     string    `gorm:"size:64;not null"`
	Status     string    `gorm:"size:32;not null;index"`
	Error      string    `gorm:"size:1024"`
	RelPath    string    `gorm:"size:1024"`
	RemoteOnly bool      `gorm:"not null;default:false" json:"-"`
	CreatedAt  time.Time `gorm:"autoCreateTime;index"`
}

// DownloadDedupEntry is intentionally separate from the visible history. Clearing
// the history therefore does not make previously downloaded songs downloadable again.
// RelPath 记录这首歌落在下载目录内的相对路径：文件被删除后要靠它回收这条记录，
// 否则再下载会被判定为「已下载」而跳过。
type DownloadDedupEntry struct {
	SongKey   string    `gorm:"primaryKey;size:1024"`
	Name      string    `gorm:"size:512;not null"`
	Artist    string    `gorm:"size:512;not null"`
	RelPath   string    `gorm:"size:1024"`
	CreatedAt time.Time `gorm:"autoCreateTime"`
}

// DownloadDedupIndex 是去重索引的内存视图：key 为 SongKey，value 为记录到的
// 下载目录内相对路径（空字符串表示旧数据，路径未知）。
type DownloadDedupIndex map[string]string

// SaveDownloadRecord persists one download outcome and records successful songs in
// the durable de-duplication index. Control characters are removed before writing.
func SaveDownloadRecord(name, artist, source, status, errStr string) error {
	return SaveDownloadRecordWithRelPath(name, artist, source, status, errStr, "")
}

// SaveDownloadRecordWithoutDedup 只写展示用的下载历史，不更新去重索引。
// WebDAV 直传成功后没有本地文件，不能让去重索引误判为「本地已下载」，
// 否则切回本地下载模式会被静默跳过。
func SaveDownloadRecordWithoutDedup(name, artist, source, status, errStr string) error {
	return saveDownloadRecord(name, artist, source, status, errStr, "", true)
}

// SaveDownloadRecordWithRelPath 同 SaveDownloadRecord，额外记录文件在下载目录内的
// 相对路径，供后续校验文件是否还在磁盘上。
func SaveDownloadRecordWithRelPath(name, artist, source, status, errStr, relPath string) error {
	return saveDownloadRecord(name, artist, source, status, errStr, relPath, false)
}

func saveDownloadRecord(name, artist, source, status, errStr, relPath string, remoteOnly bool) error {
	if err := ensureConfigDB(); err != nil {
		return err
	}

	name = cleanDownloadRecordText(name)
	artist = cleanDownloadRecordText(artist)
	relPath = cleanDownloadRelPath(relPath)
	record := DownloadRecord{
		Name:       name,
		Artist:     artist,
		Source:     cleanDownloadRecordText(source),
		Status:     cleanDownloadRecordText(status),
		Error:      cleanDownloadRecordText(errStr),
		RelPath:    relPath,
		RemoteOnly: remoteOnly,
	}
	if remoteOnly || record.Status != DownloadStatusSuccess {
		return configDB.Create(&record).Error
	}
	return configDB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		return saveDownloadDedupEntry(tx, record.Name, record.Artist, relPath)
	})
}

// SaveDownloadDedupEntry records a song as already available locally without
// adding an item to the user-visible download history.
func SaveDownloadDedupEntry(name, artist, relPath string) error {
	if err := ensureConfigDB(); err != nil {
		return err
	}
	return saveDownloadDedupEntry(configDB, name, artist, relPath)
}

func saveDownloadDedupEntry(db *gorm.DB, name, artist, relPath string) error {
	name = cleanDownloadRecordText(name)
	artist = cleanDownloadRecordText(artist)
	relPath = cleanDownloadRelPath(relPath)
	entry := DownloadDedupEntry{
		SongKey: songKeyFromParts(name, artist),
		Name:    name,
		Artist:  artist,
		RelPath: relPath,
	}
	// 路径未知时不能覆盖已有路径，只有拿到了真实路径才回填。
	if relPath == "" {
		return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&entry).Error
	}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "song_key"}},
		DoUpdates: clause.AssignmentColumns([]string{"rel_path"}),
	}).Create(&entry).Error
}

func cleanDownloadRecordText(value string) string {
	return strings.TrimSpace(stripControl(value))
}

// cleanDownloadRelPath 归一化下载目录内的相对路径：去掉控制字符、统一成斜杠、
// 去掉开头斜杠，保证跨平台存进 SQLite 的形态一致。
func cleanDownloadRelPath(relPath string) string {
	relPath = strings.ReplaceAll(stripControl(relPath), "\\", "/")
	relPath = strings.TrimSpace(relPath)
	return strings.TrimLeft(relPath, "/")
}

// GetDownloadRecords returns the most recent 200 user-visible download records.
func GetDownloadRecords() ([]DownloadRecord, error) {
	records, _, err := GetDownloadRecordPage(1, 200)
	return records, err
}

// GetDownloadRecordPage returns one page of user-visible download records and
// the total number of records available for pagination.
func GetDownloadRecordPage(page, pageSize int) ([]DownloadRecord, int64, error) {
	if err := ensureConfigDB(); err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}

	var total int64
	if err := configDB.Model(&DownloadRecord{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if int64(page-1) > total/int64(pageSize) {
		return []DownloadRecord{}, total, nil
	}
	var records []DownloadRecord
	err := configDB.Order("created_at DESC, id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&records).Error
	return records, total, err
}

// GetDownloadRecord returns one user-visible history row by its stable database ID.
func GetDownloadRecord(id uint) (DownloadRecord, error) {
	if err := ensureConfigDB(); err != nil {
		return DownloadRecord{}, err
	}
	var record DownloadRecord
	err := configDB.Where("id = ?", id).First(&record).Error
	return record, err
}

// ResolveDownloadRecordRelPath returns the file path recorded with the history
// row, falling back to the durable de-duplication index for records created by
// older versions that did not persist RelPath directly.
func ResolveDownloadRecordRelPath(record DownloadRecord) (string, error) {
	if record.RemoteOnly {
		return "", nil
	}
	if relPath := cleanDownloadRelPath(record.RelPath); relPath != "" {
		return relPath, nil
	}
	key := songKeyFromParts(record.Name, record.Artist)
	index, err := LoadDownloadDedupKeys([]string{key})
	return index[key], err
}

// DownloadRecordLocalRevealable reports whether a history row has a usable
// local file path.  Remote-only records and legacy rows without a resolvable
// path must not advertise a local reveal action.
func DownloadRecordLocalRevealable(record DownloadRecord) bool {
	if record.RemoteOnly {
		return false
	}
	relPath, err := ResolveDownloadRecordRelPath(record)
	return err == nil && strings.TrimSpace(relPath) != ""
}

// ClearDownloadRecords clears only the history displayed in the UI. The durable
// de-duplication index is retained so the download decision remains correct.
func ClearDownloadRecords() error {
	if err := ensureConfigDB(); err != nil {
		return err
	}
	return configDB.Where("1 = 1").Delete(&DownloadRecord{}).Error
}

// SongKey generates a stable de-duplication key from artist and title.
func SongKey(song *model.Song) string {
	artist := normalizeVariantText(cleanDownloadRecordText(song.Artist))
	name := normalizeVariantText(cleanDownloadRecordText(song.Name))
	if artist == "" {
		artist = "Unknown"
	}
	if name == "" {
		name = "Unknown"
	}
	return artist + " - " + name
}

func songKeyFromParts(name, artist string) string {
	return SongKey(&model.Song{Name: name, Artist: artist})
}

func lookupSongKey(song *model.Song, index DownloadDedupIndex) (string, string, bool) {
	if len(index) == 0 || song == nil {
		return "", "", false
	}
	key := SongKey(song)
	if relPath, ok := index[key]; ok {
		return key, relPath, true
	}

	normalizedKey := normalizeVariantText(key)
	for existingKey, relPath := range index {
		if normalizeVariantText(existingKey) == normalizedKey {
			return existingKey, relPath, true
		}
	}
	return "", "", false
}

func stripControl(value string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
}

// DownloadDirOrDefault 返回实际使用的下载目录（空值回落到默认目录）。
func DownloadDirOrDefault(outDir string) string {
	if runtime.GOOS == "ios" {
		// Saved settings and queued tasks can predate the iOS directory fix.
		dir, _ := iosDownloadDir(outDir)
		return dir
	}
	dir := strings.TrimSpace(outDir)
	if dir == "" {
		dir = DefaultWebDownloadDir
	}
	dir = filepath.Clean(dir)
	if filepath.ToSlash(dir) == DefaultWebDownloadDir {
		if appDir := appDownloadDir.Load(); appDir != nil {
			return *appDir
		}
	}
	return dir
}

// inspectDownloadFile 返回文件是否存在以及判断是否明确。权限错误、临时 I/O
// 故障或挂载异常返回 known=false，调用方必须保守处理，不能当作文件已删除。
func inspectDownloadFile(outDir, relPath string) (exists bool, known bool) {
	relPath = cleanDownloadRelPath(relPath)
	if relPath == "" {
		return false, false
	}
	if !filepath.IsLocal(filepath.FromSlash(relPath)) {
		return false, true
	}
	root := DownloadDirOrDefault(outDir)
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(relPath)))
	if err == nil {
		return !info.IsDir(), true
	}
	if os.IsNotExist(err) {
		// An unavailable download root (for example, a detached NAS) is
		// not evidence that each individual file was deleted.
		dir, statErr := os.Stat(root)
		return false, statErr == nil && dir.IsDir()
	}
	return false, false
}

// DownloadFileExists 判断下载目录内的相对路径是否仍然指向一个真实文件。
func DownloadFileExists(outDir, relPath string) bool {
	exists, _ := inspectDownloadFile(outDir, relPath)
	return exists
}

// SongFileRelPath 返回去重索引里记录的文件相对路径（"" 表示没有记录或路径未知）。
func SongFileRelPath(song *model.Song, index DownloadDedupIndex) string {
	_, relPath, _ := lookupSongKey(song, index)
	return relPath
}

// IsSongDownloaded 只查去重索引，不校验磁盘。需要判断「现在还能不能跳过」时用
// IsSongStillDownloaded。
func IsSongDownloaded(song *model.Song, index DownloadDedupIndex) bool {
	_, _, exists := lookupSongKey(song, index)
	return exists
}

// IsSongStillDownloaded 在去重索引命中的基础上校验文件是否还在下载目录里。
// 记录里没有路径（旧数据）时按「仍在」处理，由上层用本地曲库索引反查。
// 一旦确认文件已被删除，会顺手回收这条去重记录，避免以后一直被判定为已下载。
func IsSongStillDownloaded(song *model.Song, index DownloadDedupIndex, outDir string) bool {
	key, _, ok := lookupSongKey(song, index)
	return ok && stillDownloaded(key, index, outDir)
}

func stillDownloaded(key string, index DownloadDedupIndex, outDir string) bool {
	relPath, found := index[key]
	if !found {
		return false
	}
	if cleanDownloadRelPath(relPath) == "" {
		return true
	}
	exists, known := inspectDownloadFile(outDir, relPath)
	if !known || exists {
		return true
	}
	// A concurrent download may already have replaced this path.
	if ensureConfigDB() == nil {
		_ = configDB.Where("song_key = ? AND rel_path = ?", key, relPath).Delete(&DownloadDedupEntry{}).Error
	}
	delete(index, key)
	return false
}

// ForgetDownloadedSong 清理去重索引中与这首歌相关的记录（按歌名+歌手，或按文件
// 相对路径）。删除本地文件后调用，这样再下载时不会因为记录残留而被跳过。
func ForgetDownloadedSong(name, artist, relPath string) error {
	if err := ensureConfigDB(); err != nil {
		return err
	}
	query := configDB.Where("song_key = ?", songKeyFromParts(name, artist))
	if path := cleanDownloadRelPath(relPath); path != "" {
		query = query.Or("rel_path = ?", path)
	}
	return query.Delete(&DownloadDedupEntry{}).Error
}

// Run once per database. An empty index after a deletion is meaningful and
// must never cause visible history to repopulate it on the next read.
func migrateDownloadDedup(db *gorm.DB) error {
	const marker = "download_dedup_v1"
	return db.Transaction(func(tx *gorm.DB) error {
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&configKV{Key: marker, Value: "1"})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		var keys []string
		if err := tx.Model(&DownloadDedupEntry{}).Pluck("song_key", &keys).Error; err != nil {
			return err
		}
		if len(keys) != 0 {
			// Preserve existing exact matches on normalization collisions.
			for _, old := range keys {
				key := normalizeVariantText(cleanDownloadRecordText(old))
				if key != "" && key != old {
					if err := tx.Exec("UPDATE OR IGNORE download_dedup_entries SET song_key = ? WHERE song_key = ?", key, old).Error; err != nil {
						return err
					}
				}
			}
			return nil
		}

		// Newest success wins. Read and insert in bounded batches so upgrading
		// long histories also works with SQLite's lower parameter limits.
		history := tx.Select("id", "name", "artist", "rel_path").
			Where("status = ? AND remote_only = ?", DownloadStatusSuccess, false).Order("id DESC")
		var before uint
		for {
			var records []DownloadRecord
			page := history.Session(&gorm.Session{}).Limit(150)
			if before != 0 {
				page = page.Where("id < ?", before)
			}
			if err := page.Find(&records).Error; err != nil || len(records) == 0 {
				return err
			}
			entries := make([]DownloadDedupEntry, len(records))
			for i, r := range records {
				entries[i] = DownloadDedupEntry{
					SongKey: songKeyFromParts(r.Name, r.Artist),
					Name:    r.Name,
					Artist:  r.Artist,
					RelPath: cleanDownloadRelPath(r.RelPath),
				}
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entries).Error; err != nil {
				return err
			}
			before = records[len(records)-1].ID
		}
	})
}

// LoadDownloadDedupSet loads the complete index. Prefer LoadDownloadDedupKeys for a known selection.
func LoadDownloadDedupSet() (DownloadDedupIndex, error) {
	if err := ensureConfigDB(); err != nil {
		return nil, err
	}
	index := make(DownloadDedupIndex)
	return index, index.load(configDB)
}

// LoadDownloadDedupKeys reads only the requested SongKeys.
func LoadDownloadDedupKeys(keys []string) (DownloadDedupIndex, error) {
	if err := ensureConfigDB(); err != nil {
		return nil, err
	}
	index := make(DownloadDedupIndex)
	for batch := range slices.Chunk(keys, 500) {
		if err := index.load(configDB.Where("song_key IN ?", batch)); err != nil {
			return nil, err
		}
	}
	return index, nil
}

func (index DownloadDedupIndex) load(query *gorm.DB) error {
	var entries []DownloadDedupEntry
	if err := query.Select("song_key", "rel_path").Find(&entries).Error; err != nil {
		return err
	}
	for _, entry := range entries {
		index[entry.SongKey] = cleanDownloadRelPath(entry.RelPath)
	}
	return nil
}

// CountDownloaded checks a batch against one directory and preserves duplicate
// requests in the count. Missing keys never require a scan of the library.
func CountDownloaded(keys []string, outDir string) (int, error) {
	if len(keys) == 0 {
		return 0, nil
	}
	index, err := LoadDownloadDedupKeys(keys)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, key := range keys {
		if stillDownloaded(key, index, outDir) {
			count++
		}
	}
	return count, nil
}

// PruneDownloadDedup 用一次全量扫盘结果对账去重索引：keep 里没有的记录说明文件
// 已经不在下载目录里，整条回收；keep 里有记录的顺手把文件路径回填/更新。
// 返回被回收的记录条数。
//
// 调用方必须先确认下载目录真实存在，否则目录未挂载时会把整张索引清空。
func PruneDownloadDedup(outDir string, keep map[string]string) (int, error) {
	if err := ensureConfigDB(); err != nil {
		return 0, err
	}

	var entries []DownloadDedupEntry
	if err := configDB.Find(&entries).Error; err != nil {
		return 0, err
	}

	removed := 0
	for _, entry := range entries {
		relPath, exists := keep[entry.SongKey]
		if !exists {
			// 扫描和下载可能并发：新记录未必在这轮扫描快照里。删除前再看
			// 一次磁盘，只要文件明确存在，或状态无法判断，就保留记录。
			fileExists, fileKnown := inspectDownloadFile(outDir, entry.RelPath)
			if fileExists || !fileKnown {
				continue
			}
			result := configDB.Where("song_key = ? AND rel_path = ?", entry.SongKey, entry.RelPath).Delete(&DownloadDedupEntry{})
			if result.Error != nil {
				return removed, result.Error
			}
			removed += int(result.RowsAffected)
			continue
		}
		if relPath != "" && cleanDownloadRelPath(entry.RelPath) != cleanDownloadRelPath(relPath) {
			// 文件被改名或换目录后，把路径同步过来，下次校验才不会误判。
			if err := configDB.Model(&DownloadDedupEntry{}).
				Where("song_key = ? AND rel_path = ?", entry.SongKey, entry.RelPath).
				Update("rel_path", cleanDownloadRelPath(relPath)).Error; err != nil {
				return removed, err
			}
		}
	}
	return removed, nil
}

func CountSkippable(queue []model.Song, index DownloadDedupIndex, outDir string) int {
	// Callers may pass an old, unnormalized map. Build the fallback once
	// on the first miss instead of converting every key for every song.
	var legacy map[string]string
	count := 0
	for i := range queue {
		key := SongKey(&queue[i])
		if _, ok := index[key]; !ok {
			if legacy == nil {
				legacy = make(map[string]string)
				for k := range index {
					if normalized := normalizeVariantText(k); normalized != k {
						legacy[normalized] = k
					}
				}
			}
			if old, ok := legacy[key]; ok {
				key = old
			}
		}
		if stillDownloaded(key, index, outDir) {
			count++
		}
	}
	return count
}

func DownloadWithDedupCheck(song *model.Song, outDir string, withCover, withLyrics bool, dedupSet DownloadDedupIndex) (*DownloadedSong, error) {
	return DownloadWithDedupCheckWithTemplate(song, outDir, withCover, withLyrics, "", dedupSet)
}

func DownloadWithDedupCheckWithTemplate(song *model.Song, outDir string, withCover, withLyrics bool, filenameTemplate string, dedupSet DownloadDedupIndex) (*DownloadedSong, error) {
	key := SongKey(song)
	if IsSongStillDownloaded(song, dedupSet, outDir) {
		_, relPath, _ := lookupSongKey(song, dedupSet)
		relPath = cleanDownloadRelPath(relPath)
		_ = SaveDownloadRecordWithRelPath(song.Name, song.Artist, song.Source, DownloadStatusSkipped, "", relPath)
		savedPath := ""
		if relPath != "" {
			savedPath = filepath.Join(DownloadDirOrDefault(outDir), filepath.FromSlash(relPath))
		}
		return &DownloadedSong{Skipped: true, Filename: key, SavedPath: savedPath}, nil
	}

	if filenameTemplate == "" {
		filenameTemplate = DefaultDownloadFilenameTemplate
	}
	result, dlErr := SaveSongToFileWithTemplate(song, outDir, withCover, withLyrics, filenameTemplate)
	if dlErr != nil {
		_ = SaveDownloadRecord(song.Name, song.Artist, song.Source, DownloadStatusFailed, dlErr.Error())
		return result, dlErr
	}

	// 记下文件落在下载目录里的相对路径，下次判定「是否已下载」时会用它校验磁盘。
	relPath := ""
	if result != nil {
		relPath = relativeDownloadPath(outDir, result.SavedPath)
	}
	_ = SaveDownloadRecordWithRelPath(song.Name, song.Artist, song.Source, DownloadStatusSuccess, "", relPath)
	if dedupSet != nil {
		dedupSet[key] = relPath
	}
	return result, nil
}

// relativeDownloadPath 把落盘后的绝对路径换算成下载目录内的相对路径。
func relativeDownloadPath(outDir, savedPath string) string {
	savedPath = strings.TrimSpace(savedPath)
	if savedPath == "" {
		return ""
	}
	rel, err := filepath.Rel(DownloadDirOrDefault(outDir), savedPath)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	return cleanDownloadRelPath(rel)
}
