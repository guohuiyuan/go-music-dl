package core

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PlaylistEntry is ordered independently of deduplication. Local files have
// a relative path, remote songs reference the task that owns the actual path.
type PlaylistEntry struct {
	Index  int
	Local  string
	TaskID uint
}

func downloadTaskKey(input DownloadTaskInput) string {
	identity, _ := json.Marshal([]string{input.Song.Source, input.Song.ID, input.Directory})
	return fmt.Sprintf("%x", sha256.Sum256(identity))
}

func enqueueExport(tx *gorm.DB, requestID string, inputs []DownloadTaskInput, export DownloadTaskInput) error {
	export.Playlist = append([]PlaylistEntry(nil), export.Playlist...)
	if len(export.Playlist) == 0 || len(export.Playlist) > 20000 {
		return errors.New("invalid playlist")
	}
	// Include songs already waiting in another batch. Keep SQL parameters bounded.
	ids := make(map[string]uint, len(inputs))
	for start := 0; start < len(inputs); start += 300 {
		keys, requests := []string{}, []string{}
		for i := start; i < min(start+300, len(inputs)); i++ {
			keys = append(keys, downloadTaskKey(inputs[i]))
			requests = append(requests, fmt.Sprintf("%s:%d", requestID, i))
		}
		var tasks []DownloadTask
		if err := tx.Select("id", "task_key").Where("request_key IN ? OR (task_key IN ? AND status IN ?)", requests, keys, []string{TaskWaiting, TaskDownloading}).Find(&tasks).Error; err != nil {
			return err
		}
		for _, task := range tasks {
			ids[task.TaskKey] = task.ID
		}
	}
	for i, entry := range export.Playlist {
		if entry.Local != "" {
			continue
		}
		if entry.Index < 0 || entry.Index >= len(inputs) {
			return errors.New("invalid playlist index")
		}
		export.Playlist[i].TaskID = ids[downloadTaskKey(inputs[entry.Index])]
	}
	data, err := json.Marshal(export)
	if err != nil {
		return err
	}
	key := requestID + ":m3u8"
	task := DownloadTask{RequestKey: key, TaskKey: key, Payload: string(data), Name: export.Song.Name, Source: "M3U8", Directory: export.Directory, Status: TaskWaiting}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&task).Error
}

func (q *DownloadQueue) exportPlaylist(input DownloadTaskInput) (DownloadTaskResult, error) {
	var result DownloadTaskResult
	paths := make(map[uint]string)
	for i := 0; i < len(input.Playlist); i += 500 {
		ids := []uint{}
		for _, entry := range input.Playlist[i:min(i+500, len(input.Playlist))] {
			if entry.TaskID != 0 {
				ids = append(ids, entry.TaskID)
			}
		}
		if len(ids) == 0 {
			continue
		}
		var tasks []DownloadTask
		if err := q.db.Select("id", "path").Where("id IN ? AND status IN ? AND removed = ?", ids, []string{DownloadStatusSuccess, DownloadStatusSkipped}, false).Find(&tasks).Error; err != nil {
			return result, err
		}
		for _, task := range tasks {
			if rel, err := filepath.Rel(input.Directory, task.Path); err == nil && task.Path != "" {
				paths[task.ID] = rel
			}
		}
	}
	root, err := os.OpenRoot(input.Directory)
	if err != nil {
		return result, err
	}
	defer func() { _ = root.Close() }()
	var list strings.Builder
	list.WriteString("#EXTM3U\n")
	count := 0
	for _, entry := range input.Playlist {
		rel := entry.Local
		if rel == "" {
			rel = paths[entry.TaskID]
		}
		if !filepath.IsLocal(rel) || strings.ContainsAny(rel, "\r\n") || strings.Contains(filepath.ToSlash(rel), "\\") {
			continue
		}
		info, err := root.Stat(rel)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		list.WriteString("./")
		list.WriteString(filepath.ToSlash(rel))
		list.WriteByte('\n')
		count++
	}
	if count == 0 {
		return result, errors.New("没有可用的本地音频，未生成 M3U8")
	}
	base := sanitizeDownloadTemplateValue(input.Song.Name, "歌单")
	if len([]rune(base)) > 64 {
		base = string([]rune(base)[:64])
	}
	for i := 1; i <= 1000; i++ {
		name := base + ".m3u8"
		if i > 1 {
			name = fmt.Sprintf("%s (%d).m3u8", base, i)
		}
		full := filepath.Join(input.Directory, name)
		err = writeNewFile(full, []byte(list.String()), DownloadFileMode())
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return result, err
		}
		result.Status = DownloadStatusSuccess
		result.Path = full
		if skipped := len(input.Playlist) - count; skipped > 0 {
			result.Warning = fmt.Sprintf("已导出 %d 首，跳过 %d 首未落盘曲目", count, skipped)
		}
		return result, nil
	}
	return result, errors.New("存在过多同名歌单")
}
