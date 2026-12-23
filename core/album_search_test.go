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
		if time.Since(start) != multiAlbumTimeout || len(got) != 1 || got[0].Source != "qq" || got[0].ID != "test" {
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
		if len(got) != 0 || failures["qq"] != "专辑搜索超时" || time.Since(start) != singleAlbumTimeout {
			t.Fatalf("timeout: %v %v", got, failures)
		}
		time.Sleep(time.Minute)
		if len(albumSearchSlots["qq"]) != 0 {
			t.Fatal("cancelled and timed-out calls did not finish")
		}
	})
}
