package web

import (
	"errors"
	"testing"

	"github.com/guohuiyuan/music-lib/model"
)

func TestFetchCategoryPlaylistsAllPages(t *testing.T) {
	pages := map[int][]model.Playlist{
		1: {{ID: "1", Name: "one"}, {ID: "2", Name: "two"}},
		2: {{ID: "2", Name: "duplicate"}, {ID: "3", Name: "three"}},
		3: {{ID: "4", Name: "four"}},
	}
	calls := 0
	fn := func(_ string, page, limit int) ([]model.Playlist, error) {
		calls++
		if limit != 2 {
			t.Fatalf("page size = %d, want 2", limit)
		}
		return pages[page], nil
	}

	got, err := fetchCategoryPlaylistsAllPages(fn, "KTV", 2, 10)
	if err != nil {
		t.Fatalf("fetchCategoryPlaylistsAllPages: %v", err)
	}
	if calls != 3 {
		t.Fatalf("page requests = %d, want 3", calls)
	}
	if len(got) != 4 {
		t.Fatalf("playlist count = %d, want 4 (%v)", len(got), got)
	}
	for i, want := range []string{"1", "2", "3", "4"} {
		if got[i].ID != want {
			t.Fatalf("playlist[%d].ID = %q, want %q", i, got[i].ID, want)
		}
	}
}

func TestFetchCategoryPlaylistsAllPagesReturnsPartialOnError(t *testing.T) {
	wantErr := errors.New("page 2 failed")
	fn := func(_ string, page, limit int) ([]model.Playlist, error) {
		if page == 1 {
			return []model.Playlist{{ID: "1", Name: "one"}}, nil
		}
		return nil, wantErr
	}

	got, err := fetchCategoryPlaylistsAllPages(fn, "KTV", 1, 10)
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("partial playlists = %v, want first page", got)
	}
}
