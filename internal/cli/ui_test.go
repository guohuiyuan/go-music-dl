package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/guohuiyuan/go-music-dl/core"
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
		if kind != "song" && !slices.Equal(got, slices.DeleteFunc(supported, func(s string) bool { return s == "soda" })) {
			t.Errorf("%s should default to all supported sources except soda, got %v", kind, got)
		}
	}
}

func TestAlbumFunctionsAreWiredForSupportedSources(t *testing.T) {
	supported := core.GetAlbumSourceNames()
	for _, source := range supported {
		if fn := getAlbumSearchFunc(source); fn == nil {
			t.Fatalf("getAlbumSearchFunc(%q) returned nil", source)
		}
		if fn := getAlbumDetailFunc(source); fn == nil {
			t.Fatalf("getAlbumDetailFunc(%q) returned nil", source)
		}
		if fn := getParseAlbumFunc(source); fn == nil {
			t.Fatalf("getParseAlbumFunc(%q) returned nil", source)
		}
	}
}
