package cli

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/music-lib/model"
)

func TestNextSearchTypeCyclesAllModes(t *testing.T) {
	if got := nextSearchType(searchTypeSong); got != searchTypePlaylist {
		t.Fatalf("nextSearchType(song) = %q, want %q", got, searchTypePlaylist)
	}
	if got := nextSearchType(searchTypePlaylist); got != searchTypeAlbum {
		t.Fatalf("nextSearchType(playlist) = %q, want %q", got, searchTypeAlbum)
	}
	if got := nextSearchType(searchTypeAlbum); got != searchTypeSong {
		t.Fatalf("nextSearchType(album) = %q, want %q", got, searchTypeSong)
	}
}

func TestPlaceholderForSearchType(t *testing.T) {
	tests := []struct {
		name       string
		searchType string
		want       string
	}{
		{name: "song", searchType: searchTypeSong, want: "歌名"},
		{name: "playlist", searchType: searchTypePlaylist, want: "歌单"},
		{name: "album", searchType: searchTypeAlbum, want: "专辑"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := placeholderForSearchType(tt.searchType); !strings.Contains(got, tt.want) {
				t.Fatalf("placeholderForSearchType(%q) = %q, want contains %q", tt.searchType, got, tt.want)
			}
		})
	}
}

func TestDefaultSourcesForSearchType(t *testing.T) {
	for kind, supported := range map[string][]string{
		"song":     core.GetAllSourceNames(),
		"playlist": core.GetPlaylistSourceNames(),
		"album":    core.GetAlbumSourceNames(),
	} {
		if !slices.Contains(supported, "soda") {
			t.Errorf("%s should still allow selecting soda", kind)
		}
		got := defaultSourcesForSearchType(kind)
		if slices.Contains(got, "soda") || !slices.Contains(got, "qq") {
			t.Errorf("unexpected defaults for %s: %v", kind, got)
		}
		if kind == "playlist" && !slices.Equal(got, slices.DeleteFunc(supported, func(s string) bool { return s == "soda" })) {
			t.Errorf("playlist should default to all supported sources except soda, got %v", got)
		}
		if kind == "album" && !slices.Equal(got, []string{"netease", "qq", "kugou", "kuwo", "migu", "qianqian"}) {
			t.Errorf("unexpected default album sources: %v", got)
		}
	}
}

func TestAlbumFunctionsAreWiredForSupportedSources(t *testing.T) {
	supported := core.GetAlbumSourceNames()
	for _, source := range supported {
		if fn := core.GetAlbumSearchFunc(source); fn == nil {
			t.Fatalf("core.GetAlbumSearchFunc(%q) returned nil", source)
		}
		if fn := core.GetAlbumDetailFunc(source); fn == nil {
			t.Fatalf("core.GetAlbumDetailFunc(%q) returned nil", source)
		}
		if fn := core.GetParseAlbumFunc(source); fn == nil {
			t.Fatalf("core.GetParseAlbumFunc(%q) returned nil", source)
		}
	}
}

func TestConfirmDownloadUsesVisibleOrderAndSelectedKeys(t *testing.T) {
	t.Setenv("MUSIC_DL_CONFIG_DB", filepath.Join(t.TempDir(), "cli.db"))
	if err := core.CloseConfigDB(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = core.CloseConfigDB() })
	for _, name := range []string{"A", "B"} {
		if err := core.SaveDownloadDedupEntry(name, "Artist", ""); err != nil {
			t.Fatal(err)
		}
	}
	m := modelState{state: stateList, songs: []model.Song{{Name: "A", Artist: "Artist"}, {Name: "B", Artist: "Artist"}, {Name: "C", Artist: "Artist"}}, selected: map[int]struct{}{2: {}, 0: {}, 7: {}}}
	next, _ := m.updateList(tea.KeyMsg{Type: tea.KeyEnter})
	got := next.(modelState)
	if got.state != stateConfirmDownload || len(got.downloadQueue) != 2 || got.downloadQueue[0].Name != "A" || got.downloadQueue[1].Name != "C" || len(got.allSongsSet) != 1 || !strings.Contains(got.statusMsg, "其中 1 首") {
		t.Fatalf("unexpected confirmation: %q, queue=%v, keys=%v", got.statusMsg, got.downloadQueue, got.allSongsSet)
	}
}

func TestCLIInvalidSelectionAndProbe(t *testing.T) {
	m := modelState{state: statePlaylistResult, playlists: []model.Playlist{{Name: "Test"}}, cursor: 1}
	next, cmd := m.updatePlaylistResult(tea.KeyMsg{Type: tea.KeyEnter})
	if next.(modelState).state != statePlaylistResult || cmd != nil {
		t.Fatal("stale cursor opened a playlist")
	}
	song := model.Song{Source: "unknown"}
	if probeSongDetails(nil) || probeSongDetails(&song) || !song.IsInvalid {
		t.Fatal("unknown source was playable")
	}
	if truncate("歌单", 0) != "" || truncate("歌单", 1) != "…" {
		t.Fatal("unexpected truncation")
	}
}
