package core

import (
	"context"

	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/guohuiyuan/music-lib/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	TaskWaiting     = "waiting"
	TaskDownloading = "downloading"
	TaskCanceled    = "canceled"
)

// DownloadTaskInput stores metadata, not expiring stream URLs. Settings are captured
// when enqueued so a later directory change cannot redirect an existing batch.
type DownloadTaskInput struct {
	SyncRetry        *DownloadTask   `json:"-"`
	Playlist         []PlaylistEntry `json:",omitempty"`
	Song             model.Song
	Directory        string
	FilenameTemplate string
	Embed            bool
}

type DownloadTask struct {
	ActualSource string
	SyncPending  string
	SyncLyricExt string `json:"-"` // Original sidecar extension, empty for legacy tasks.
	SyncQueued   bool   `gorm:"index;not null;default:false"`
	ID           uint   `gorm:"primaryKey"`
	Removed      bool   `gorm:"not null;default:false" json:"-"`
	RequestKey   string `gorm:"uniqueIndex" json:"-"`
	TaskKey      string `gorm:"index" json:"-"`
	Payload      string `gorm:"type:text;not null" json:"-"`
	Name         string
	Artist       string
	Source       string
	Directory    string
	Status       string `gorm:"index"`
	Attempts     int
	Error        string
	Warning      string
	Path         string
	// RemotePath 仅用于展示云端位置（WebDAV 直传/双写），不参与本地 reveal。
	RemotePath string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// DownloadTaskResult 中 Path 必须是真实本地路径（供 reveal 使用）；云端位置
// 用 RemotePath 单独传递，前端据此展示并决定是否显示「打开文件目录」按钮。
type DownloadTaskResult struct {
	ActualSource string
	SyncPending  string
	SyncLyricExt string
	Status       string
	Path         string
	Warning      string
	RemotePath   string
}

type DownloadTaskProcessor func(DownloadTaskInput) (DownloadTaskResult, error)

type DownloadQueue struct {
	db       *gorm.DB
	start    sync.Once
	startErr error
	mu       sync.Mutex
	done     chan struct{}
}

func OpenDownloadQueue() (*DownloadQueue, error) {
	if err := ensureConfigDB(); err != nil {
		return nil, err
	}
	if err := configDB.AutoMigrate(&DownloadTask{}); err != nil {
		return nil, err
	}
	if err := configDB.Exec("CREATE UNIQUE INDEX IF NOT EXISTS download_tasks_active_key ON download_tasks(task_key) WHERE status IN ('waiting', 'downloading')").Error; err != nil {
		return nil, err
	}
	// Classify warnings saved before separate WebDAV retries were introduced.
	if err := configDB.Exec("UPDATE download_tasks SET sync_pending = CASE WHEN warning LIKE '%WebDAV lyric: %' THEN 'lyric' ELSE 'audio' END WHERE sync_pending IS NULL AND status = 'success' AND path <> '' AND (warning LIKE '%WebDAV: %' OR warning LIKE '%WebDAV lyric: %')").Error; err != nil {
		return nil, err
	}
	return &DownloadQueue{db: configDB, done: make(chan struct{})}, nil
}

// Enqueue commits the entire batch before acknowledging it to the client.
func (q *DownloadQueue) Enqueue(requestID string, inputs []DownloadTaskInput) (added int, err error) {
	return q.EnqueuePlaylist(requestID, inputs, nil)
}

// EnqueuePlaylist places an optional export job after all its audio jobs in the same transaction.
func (q *DownloadQueue) EnqueuePlaylist(requestID string, inputs []DownloadTaskInput, export *DownloadTaskInput) (added int, err error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if strings.TrimSpace(requestID) == "" || len(requestID) > 128 || (len(inputs) == 0 && export == nil) || len(inputs) > 20000 {
		return 0, errors.New("invalid download batch")
	}
	err = q.db.Transaction(func(tx *gorm.DB) error {
		// Bound the SQLite parameter count, retaining one transaction and
		// the original FIFO order even across duplicate request keys.
		const batchSize = 50
		batch := make([]DownloadTask, 0, batchSize)
		for i, input := range inputs {
			if strings.TrimSpace(input.Song.ID) == "" || strings.TrimSpace(input.Song.Source) == "" {
				return errors.New("missing song id or source")
			}
			payload, err := json.Marshal(input)
			if err != nil {
				return err
			}

			batch = append(batch, DownloadTask{
				RequestKey: fmt.Sprintf("%s:%d", requestID, i),
				TaskKey:    downloadTaskKey(input),
				Payload:    string(payload),
				Name:       input.Song.Name,
				Artist:     input.Song.Artist,
				Source:     input.Song.Source,
				Directory:  input.Directory,
				Status:     TaskWaiting,
			})
			if len(batch) == batchSize || i+1 == len(inputs) {
				result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&batch)
				if result.Error != nil {
					return result.Error
				}
				added += int(result.RowsAffected)
				batch = batch[:0]
			}
		}
		if export != nil {
			return enqueueExport(tx, requestID, inputs, *export)
		}
		return nil
	})
	if err != nil {
		added = 0
	}
	return
}

func (q *DownloadQueue) List(page, size int, status string) ([]DownloadTask, int64, map[string]int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 50
	}
	counts := map[string]int64{}
	var groups []struct {
		Status string
		Count  int64
	}
	if err := q.db.Model(&DownloadTask{}).Where("removed = ?", false).Select("status, count(*) as count").Group("status").Scan(&groups).Error; err != nil {
		return nil, 0, nil, err
	}
	for _, g := range groups {
		counts[g.Status] = g.Count
	}
	query := q.db.Model(&DownloadTask{}).Where("removed = ?", false)
	if status == "sync" {
		query = query.Where("sync_pending <> ?", "")
	} else if status == "active" {
		query = query.Where("status IN ?", []string{TaskWaiting, TaskDownloading})
	} else if status != "" {
		query = query.Where("status = ?", status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, nil, err
	}
	tasks := []DownloadTask{}
	if int64(page-1) > total/int64(size) {
		return tasks, total, counts, nil
	}
	err := query.Order("CASE status WHEN 'downloading' THEN 0 WHEN 'waiting' THEN 1 ELSE 2 END, CASE WHEN status IN ('waiting', 'downloading') THEN id END ASC, id DESC").Offset((page - 1) * size).Limit(size).Find(&tasks).Error
	return tasks, total, counts, err
}

// Get returns one visible queue task by ID.
func (q *DownloadQueue) Get(id uint) (DownloadTask, error) {
	var task DownloadTask
	if id == 0 {
		return task, gorm.ErrRecordNotFound
	}
	err := q.db.Where("id = ? AND removed = ?", id, false).First(&task).Error
	return task, err
}

// QueueSync keeps local success intact, including across restarts. Zero selects all failures.
func (q *DownloadQueue) QueueSync(id uint) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	tx := q.db.Model(&DownloadTask{}).Where("removed = ? AND sync_queued = ? AND sync_pending <> '' AND status = ? AND path <> ''", false, false, DownloadStatusSuccess)
	if id != 0 {
		tx = tx.Where("id = ?", id)
	}
	result := tx.Update("sync_queued", true)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("没有可补传的任务")
	}
	return nil
}

func (q *DownloadQueue) finishSync(task *DownloadTask, result DownloadTaskResult, err error) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	warning, _, _ := strings.Cut(task.Warning, "WebDAV:")
	warning, _, _ = strings.Cut(warning, "WebDAV lyric:")
	warning = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(warning), ";"))
	if err != nil {
		if result.SyncPending == "" {
			result.SyncPending = task.SyncPending
		}
		if result.RemotePath == "" {
			result.RemotePath = task.RemotePath
		}
		warning = appendDownloadWarning(warning, "WebDAV: "+err.Error())
	}
	return q.db.Model(&DownloadTask{}).Where("id = ? AND sync_queued = ?", task.ID, true).Updates(map[string]any{
		"warning": strings.TrimSpace(warning), "remote_path": result.RemotePath, "sync_pending": result.SyncPending, "sync_queued": false,
	}).Error
}

func (q *DownloadQueue) Retry(id uint) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	result := q.db.Model(&DownloadTask{}).Where("id = ? AND removed = ? AND status IN ?", id, false, []string{DownloadStatusFailed, TaskCanceled}).Updates(map[string]interface{}{"status": TaskWaiting, "error": "", "warning": "", "path": "", "remote_path": ""})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("task cannot be retried")
	}
	return nil
}
func (q *DownloadQueue) Cancel(id uint) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	result := q.db.Model(&DownloadTask{}).Where("id = ? AND removed = ? AND status = ?", id, false, TaskWaiting).Update("status", TaskCanceled)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("only waiting tasks can be canceled")
	}
	return nil
}

// Remove hides an in-flight task until its write completes; waiting tasks are
// deleted immediately. Files and the separate download history are untouched.
func (q *DownloadQueue) Remove(id uint) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.db.Transaction(func(tx *gorm.DB) error {
		var task DownloadTask
		if err := tx.Where("id = ? AND removed = ?", id, false).First(&task).Error; err != nil {
			return err
		}
		if task.Status == TaskDownloading {
			return tx.Model(&task).Update("removed", true).Error
		}
		return tx.Delete(&task).Error
	})
}

func (q *DownloadQueue) Clear() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("status <> ?", TaskDownloading).Delete(&DownloadTask{}).Error; err != nil {
			return err
		}
		return tx.Model(&DownloadTask{}).Where("status = ?", TaskDownloading).Update("removed", true).Error
	})
}

func (q *DownloadQueue) recoverInterrupted() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("removed = ?", true).Delete(&DownloadTask{}).Error; err != nil {
			return err
		}
		return tx.Model(&DownloadTask{}).Where("status = ?", TaskDownloading).Updates(map[string]interface{}{"status": TaskWaiting, "error": ""}).Error
	})
}
func (q *DownloadQueue) claim() (*DownloadTask, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var task DownloadTask
	err := q.db.Transaction(func(tx *gorm.DB) error {
		lookup := tx.Where("removed = ? AND (status = ? OR sync_queued = ?)", false, TaskWaiting, true).
			Order("id ASC").Limit(1).Find(&task)
		if lookup.Error != nil {
			return lookup.Error
		}
		if lookup.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		if task.SyncQueued {
			return nil
		} // Single worker. Keep local success visible during a retry.
		result := tx.Model(&DownloadTask{}).Where("id = ? AND removed = ? AND status = ?", task.ID, false, TaskWaiting).
			Updates(map[string]interface{}{"status": TaskDownloading, "attempts": gorm.Expr("attempts + 1")})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	return &task, err
}
func (q *DownloadQueue) finish(id uint, result DownloadTaskResult, err error) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	status := result.Status
	message := ""
	if err != nil {
		status = DownloadStatusFailed
		message = err.Error()
	}
	if status != DownloadStatusSuccess && status != DownloadStatusSkipped && status != DownloadStatusFailed {
		status = DownloadStatusFailed
		message = "invalid download result"
	}
	return q.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND removed = ?", id, true).Delete(&DownloadTask{}).Error; err != nil {
			return err
		}
		return tx.Model(&DownloadTask{}).Where("id = ? AND status = ?", id, TaskDownloading).Updates(map[string]interface{}{
			"status": status, "error": message, "warning": result.Warning,
			"path": result.Path, "remote_path": result.RemotePath, "actual_source": result.ActualSource,
			"sync_pending": result.SyncPending, "sync_lyric_ext": result.SyncLyricExt,
		}).Error
	})
}
func processDownloadTask(process DownloadTaskProcessor, input DownloadTaskInput) (result DownloadTaskResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("download panic: %v", r)
		}
	}()
	return process(input)
}

// Start is called once after the server has bound its port. A single worker keeps
// FIFO ordering and avoids concurrent writes to the same song's output file.
func (q *DownloadQueue) Start(ctx context.Context, process DownloadTaskProcessor) error {
	q.start.Do(func() {
		if q.startErr = q.recoverInterrupted(); q.startErr != nil {
			return
		}
		go func() {
			defer close(q.done)
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				if ctx.Err() != nil {
					return
				}
				task, err := q.claim()
				if err == nil {
					var input DownloadTaskInput
					err = json.Unmarshal([]byte(task.Payload), &input)
					var result DownloadTaskResult
					if err == nil {
						if task.SyncQueued {
							input.SyncRetry = task
						}
						if len(input.Playlist) > 0 {
							result, err = q.exportPlaylist(input)
						} else {
							result, err = processDownloadTask(process, input)
						}
					}
					for {
						var saveErr error
						if task.SyncQueued {
							saveErr = q.finishSync(task, result, err)
						} else {
							saveErr = q.finish(task.ID, result, err)
						}
						if saveErr == nil {
							break
						} else {
							log.Printf("persist download task %d: %v", task.ID, saveErr)
						}
						select {
						case <-ctx.Done():
							return
						case <-ticker.C:
						}
					}
					continue
				}
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					log.Printf("claim download task: %v", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	})
	return q.startErr
}
