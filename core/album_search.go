package core

import (
	"context"
	"errors"
	"log"
	"runtime/debug"
	"time"

	"github.com/guohuiyuan/music-lib/model"
)

const (
	multiSourceTimeout  = 3 * time.Second
	singleSourceTimeout = 15 * time.Second
)

var (
	albumSearchSlots    = newSearchSlots(GetAlbumSourceNames())
	playlistSearchSlots = newSearchSlots(GetPlaylistSourceNames())
	songSearchSlots     = newSearchSlots(GetAllSourceNames())
)

func newSearchSlots(sources []string) map[string]chan struct{} {
	slots := make(map[string]chan struct{}, len(sources))
	for _, src := range sources {
		slots[src] = make(chan struct{}, 8)
	}
	return slots
}

func setCollectionSource(item *model.Playlist, source string) { item.Source = source }

func SearchAlbums(ctx context.Context, keyword string, sources []string) ([]model.Playlist, map[string]string) {
	return searchSources(ctx, keyword, sources, "专辑", albumSearchSlots, GetAlbumSearchFunc, setCollectionSource)
}

func SearchPlaylists(ctx context.Context, keyword string, sources []string) ([]model.Playlist, map[string]string) {
	return searchSources(ctx, keyword, sources, "歌单", playlistSearchSlots, GetPlaylistSearchFunc, setCollectionSource)
}

func SearchSongs(ctx context.Context, keyword string, sources []string) ([]model.Song, map[string]string) {
	return searchSources(ctx, keyword, sources, "歌曲", songSearchSlots, GetSearchFunc,
		func(item *model.Song, source string) { item.Source = source })
}

// Bound both client construction and the search itself. Providers do not take
// a context, so keep their slot until they return, even after a timeout.
func searchSources[T any, F ~func(string) ([]T, error)](
	ctx context.Context, keyword string, sources []string, kind string,
	limits map[string]chan struct{}, lookup func(string) F, setSource func(*T, string),
) ([]T, map[string]string) {
	type result struct {
		source string
		items  []T
		err    error
	}
	failures := make(map[string]string)
	pending := make(map[string]chan struct{})
	unsupported := "该来源不支持" + kind + "搜索"
	for _, src := range sources {
		if slots := limits[src]; slots != nil {
			pending[src] = slots
		} else {
			failures[src] = unsupported
		}
	}
	timeout := multiSourceTimeout
	if len(pending) == 1 {
		timeout = singleSourceTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	done := make(chan result, len(pending))
	for src, slots := range pending {
		if ctx.Err() != nil {
			break
		}
		select {
		case slots <- struct{}{}:
			go func() {
				r := result{source: src}
				defer func() {
					if v := recover(); v != nil {
						log.Printf("search panic: source=%s type=%T\n%s", src, v, debug.Stack())
						r.err = errors.New(kind + "搜索异常")
					}
					<-slots
					// The caller reports all pending sources on cancellation.
					if ctx.Err() == nil {
						done <- r
					}
				}()
				if ctx.Err() != nil {
					return
				}
				fn := lookup(src)
				// Client construction can outlive the request. Avoid starting
				// another non-cancellable operation once its result is stale.
				if ctx.Err() != nil {
					return
				}
				if fn == nil {
					r.err = errors.New(unsupported)
					return
				}
				r.items, r.err = fn(keyword)
			}()
		default:
			failures[src] = kind + "搜索繁忙，请稍后重试"
			delete(pending, src)
		}
	}
	var items []T
	for len(pending) > 0 {
		select {
		case r := <-done:
			delete(pending, r.source)
			if r.err != nil {
				failures[r.source] = r.err.Error()
				// music-lib currently exposes this HTTP status as a plain error.
				if kind == "专辑" && r.source == "jamendo" && r.err.Error() == "http request failed: status 500" {
					failures[r.source] = "专辑搜索服务暂时不可用（HTTP 500），请稍后重试或选择其他来源"
				}
				continue
			}
			for i := range r.items {
				setSource(&r.items[i], r.source)
			}
			items = append(items, r.items...)
		case <-ctx.Done():
			for src := range pending {
				failures[src] = kind + "搜索超时"
				if ctx.Err() == context.Canceled {
					failures[src] = kind + "搜索已取消"
				}
			}
			return items, failures
		}
	}
	return items, failures
}
