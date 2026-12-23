package core

import (
	"context"
	"time"

	"github.com/guohuiyuan/music-lib/model"
)

const (
	multiAlbumTimeout  = 3 * time.Second
	singleAlbumTimeout = 15 * time.Second
)

// SearchAlbum has no context parameter. A timed-out call keeps its slot until
// the provider actually returns, so repeated searches cannot pile up forever.
var albumSearchSlots = func() map[string]chan struct{} {
	slots := make(map[string]chan struct{})
	for _, src := range GetAlbumSourceNames() {
		slots[src] = make(chan struct{}, 8)
	}
	return slots
}()

// SearchAlbums returns completed albums and any errors keyed by source.
// Explicit single-source searches allow more time for a slow provider.
func SearchAlbums(ctx context.Context, keyword string, sources []string) ([]model.Playlist, map[string]string) {
	type result struct {
		source string
		albums []model.Playlist
		err    error
	}
	failures := make(map[string]string)
	pending := make(map[string]SearchPlaylistFunc)
	for _, src := range sources {
		if _, ok := pending[src]; ok {
			continue
		}
		fn := GetAlbumSearchFunc(src)
		if fn == nil {
			failures[src] = "该来源不支持专辑搜索"
			continue
		}
		pending[src] = fn
	}
	timeout := multiAlbumTimeout
	if len(pending) == 1 {
		timeout = singleAlbumTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Each worker sends exactly once, even if the caller has stopped waiting.
	done := make(chan result, len(pending))
	for src, fn := range pending {
		if ctx.Err() != nil {
			break
		}
		slots := albumSearchSlots[src]
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				albums, err := fn(keyword)
				done <- result{src, albums, err}
			}()
		default:
			failures[src] = "专辑搜索繁忙，请稍后重试"
			delete(pending, src)
		}
	}

	var albums []model.Playlist
	for len(pending) > 0 {
		select {
		case r := <-done:
			delete(pending, r.source)
			if r.err != nil {
				failures[r.source] = r.err.Error()
				// music-lib currently exposes this HTTP status as a plain error.
				if r.source == "jamendo" && r.err.Error() == "http request failed: status 500" {
					failures[r.source] = "专辑搜索服务暂时不可用（HTTP 500），请稍后重试或选择其他来源"
				}
				continue
			}
			for i := range r.albums {
				r.albums[i].Source = r.source
			}
			albums = append(albums, r.albums...)
		case <-ctx.Done():
			for src := range pending {
				failures[src] = "专辑搜索超时"
				if ctx.Err() == context.Canceled {
					failures[src] = "专辑搜索已取消"
				}
			}
			return albums, failures
		}
	}
	return albums, failures
}
