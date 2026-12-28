package core

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guohuiyuan/music-lib/model"
)

type timedAlbumSource struct {
	stubAlbumSource
	delay time.Duration
	err   error
}

func (s timedAlbumSource) SearchAlbum(keyword string) ([]model.Playlist, error) {
	time.Sleep(s.delay)
	if s.err != nil {
		return nil, s.err
	}
	return s.stubAlbumSource.SearchAlbum(keyword)
}

func (s timedAlbumSource) SearchPlaylist(keyword string) ([]model.Playlist, error) {
	return s.SearchAlbum(keyword)
}

func (s timedAlbumSource) Search(keyword string) ([]model.Song, error) {
	time.Sleep(s.delay)
	return []model.Song{{ID: keyword}}, s.err
}

func useAlbumSource(t *testing.T, src string, delay time.Duration, err error) {
	t.Helper()
	original := audioQualitySources[src]
	t.Cleanup(func() { audioQualitySources[src] = original })
	audioQualitySources[src] = sourceDefinition{provider: func(string) sourceClient {
		return timedAlbumSource{delay: delay, err: err}
	}}
}

func TestSearchAlbumsPartialResults(t *testing.T) {
	useAlbumSource(t, "qq", time.Millisecond, nil)
	useAlbumSource(t, "apple", 5*time.Second, nil)
	useAlbumSource(t, "jamendo", time.Second, errors.New("http request failed: status 500"))
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		got, failures := SearchAlbums(t.Context(), "test", []string{"qq", "apple", "jamendo", "qq"})
		if time.Since(start) != multiSourceTimeout || len(got) != 1 || got[0].Source != "qq" || got[0].ID != "test" {
			t.Fatalf("after %s: albums %v, failures %v", time.Since(start), got, failures)
		}
		if len(failures) != 2 || failures["apple"] != "专辑搜索超时" || !strings.Contains(failures["jamendo"], "HTTP 500") {
			t.Fatalf("unexpected failures: %v", failures)
		}
		// The late provider must be able to finish without a waiting receiver.
		time.Sleep(3 * time.Second)
		if len(albumSearchSlots["apple"]) != 0 {
			t.Fatal("late provider did not release its slot")
		}
	})
}

func TestSearchAlbumsExplicitSingleSource(t *testing.T) {
	useAlbumSource(t, "apple", 5*time.Second, nil)
	synctest.Test(t, func(t *testing.T) {
		got, failures := SearchAlbums(t.Context(), "test", []string{"apple", "apple"})
		if len(got) != 1 || got[0].Source != "apple" || len(failures) != 0 {
			t.Fatalf("single source: %v %v", got, failures)
		}
	})
}

func TestSearchAlbumsDeadlineAndCancellation(t *testing.T) {
	useAlbumSource(t, "qq", time.Minute, nil)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(time.Second, cancel)
		start := time.Now()
		got, failures := SearchAlbums(ctx, "test", []string{"qq"})
		if len(got) != 0 || failures["qq"] != "专辑搜索已取消" || time.Since(start) != time.Second {
			t.Fatalf("cancellation: %v %v", got, failures)
		}
		start = time.Now()
		got, failures = SearchAlbums(t.Context(), "test", []string{"qq"})
		if len(got) != 0 || failures["qq"] != "专辑搜索超时" || time.Since(start) != singleSourceTimeout {
			t.Fatalf("timeout: %v %v", got, failures)
		}
		time.Sleep(time.Minute)
		if len(albumSearchSlots["qq"]) != 0 {
			t.Fatal("cancelled and timed-out calls did not finish")
		}
	})
}

func TestSearchPlaylistsAndSongsKeepFastResults(t *testing.T) {
	useAlbumSource(t, "qq", time.Millisecond, nil)
	useAlbumSource(t, "apple", 6*time.Second, nil)
	sources := []string{"qq", "apple", "qq", "unknown"}
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		lists, failed := SearchPlaylists(t.Context(), "fast", sources)
		if time.Since(start) != 3*time.Second || len(lists) != 1 || lists[0].Source != "qq" ||
			failed["apple"] != "歌单搜索超时" || failed["unknown"] == "" {
			t.Fatalf("playlists: %v, failures: %v", lists, failed)
		}
		if len(playlistSearchSlots["apple"]) != 1 {
			t.Fatal("provider slot released before the call completed")
		}
		songs, failed := SearchSongs(t.Context(), "fast", sources)
		if time.Since(start) != 6*time.Second || len(songs) != 1 || songs[0].Source != "qq" ||
			failed["apple"] != "歌曲搜索超时" {
			t.Fatalf("songs: %v, failures: %v", songs, failed)
		}
		time.Sleep(4 * time.Second)
		if len(playlistSearchSlots["apple"]) != 0 || len(songSearchSlots["apple"]) != 0 {
			t.Fatal("timed-out calls did not release slots")
		}
	})
}

func TestSearchPlaylistsSingleSourceLimitsAndCancellation(t *testing.T) {
	useAlbumSource(t, "qq", 5*time.Second, nil)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(time.Second, cancel)
		_, failed := SearchPlaylists(ctx, "cancel", []string{"qq"})
		if failed["qq"] != "歌单搜索已取消" {
			t.Fatalf("cancel: %v", failed)
		}
		lists, failed := SearchPlaylists(t.Context(), "ok", []string{"qq", "qq"})
		if len(lists) != 1 || lists[0].ID != "ok" || len(failed) != 0 {
			t.Fatalf("single: %v, %v", lists, failed)
		}
	})
	slots := playlistSearchSlots["qq"]
	for range cap(slots) {
		slots <- struct{}{}
		defer func() { <-slots }()
	}
	if _, failed := SearchPlaylists(t.Context(), "busy", []string{"qq"}); !strings.Contains(failed["qq"], "繁忙") {
		t.Fatalf("busy: %v", failed)
	}
}

func TestSearchSkipsProviderAfterSlowLookup(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel bool
		want   string
	}{
		{"timeout", false, "歌单搜索超时"},
		{"cancel", true, "歌单搜索已取消"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tc.cancel {
					time.AfterFunc(time.Second, cancel)
				}
				slots := newSearchSlots([]string{"slow"})
				lookup := func(string) SearchPlaylistFunc {
					time.Sleep(singleSourceTimeout + time.Second)
					return func(string) ([]model.Playlist, error) {
						t.Error("started a playlist search after the request ended")
						return nil, nil
					}
				}
				_, failed := searchSources(ctx, "test", []string{"slow"}, "歌单", slots, lookup, setCollectionSource)
				if failed["slow"] != tc.want || len(slots["slow"]) != 1 {
					t.Fatalf("failures: %v, occupied slots: %d", failed, len(slots["slow"]))
				}
				time.Sleep(singleSourceTimeout + 2*time.Second)
				if len(slots["slow"]) != 0 {
					t.Fatal("late lookup did not release its slot")
				}
			})
		})
	}
}

func TestSearchPlaylistsIsolatesPanics(t *testing.T) {
	useAlbumSource(t, "qq", 0, nil)
	useAlbumSource(t, "apple", 0, errors.New("offline"))
	_, failed := SearchPlaylists(t.Context(), "bad", []string{"qq", "apple"})
	if failed["qq"] != "歌单搜索异常" || failed["apple"] != "offline" {
		t.Fatalf("search panic: %v", failed)
	}
	audioQualitySources["apple"] = sourceDefinition{provider: func(string) sourceClient { panic("private") }}
	lists, failed := SearchPlaylists(t.Context(), "good", []string{"qq", "apple"})
	if failed["apple"] != "歌单搜索异常" || len(lists) != 1 || lists[0].Source != "qq" {
		t.Fatalf("constructor panic: %v, %v", lists, failed)
	}
}
