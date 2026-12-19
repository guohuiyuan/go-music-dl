package core

import (
	"slices"
	"testing"
)

func TestSourceCapabilityMatrix(t *testing.T) {
	newDownloadDedupTestDB(t)
	for _, source := range append(GetAllSourceNames(), "unknown", "") {
		online := slices.Contains(GetPlaylistSourceNames(), source)
		for _, ok := range []bool{
			GetSearchFunc(source) != nil,
			GetPlaylistDetailFunc(source) != nil,
			GetParsePlaylistFunc(source) != nil,
			GetPlaylistSearchFunc(source) != nil,
			GetParseFunc(source) != nil,
			GetLyricFunc(source) != nil,
			GetDownloadFunc(source) != nil,
			GetProbeURLFunc(source) != nil,
		} {
			if ok != online {
				t.Errorf("%q: incomplete or unexpected online support", source)
			}
		}
		if (GetAlbumDetailFunc(source) != nil) != slices.Contains(GetAlbumSourceNames(), source) ||
			(GetRecommendFunc(source) != nil) != slices.Contains(GetRecommendSourceNames(), source) ||
			(GetUserPlaylistsFunc(source) != nil) != slices.Contains(GetUserPlaylistSourceNames(), source) ||
			(GetTopListsFunc(source) != nil) != slices.Contains(GetTopListSourceNames(), source) ||
			(GetPlaylistCategoriesFunc(source) != nil) != slices.Contains(GetPlaylistCategorySourceNames(), source) {
			t.Errorf("%q: optional feature list differs from factory", source)
		}
	}
	for _, source := range append(GetQRLoginSourceNames(), "soda") {
		if GetQRLoginCheckFunc(source) == nil || GetQRLoginCreateFunc(source) == nil {
			t.Errorf("unpaired QR login for %q", source)
		}
	}
}
