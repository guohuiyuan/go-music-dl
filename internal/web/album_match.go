package web

import (
	"strings"

	"github.com/guohuiyuan/music-lib/model"
)

func normalizeLookupText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ""
	}

	value = strings.Join(strings.Fields(value), "")
	replacer := strings.NewReplacer(
		"\uFF08", "(",
		"\uFF09", ")",
		"\u3010", "[",
		"\u3011", "]",
		"\u201C", "\"",
		"\u201D", "\"",
		"\u2018", "'",
		"\u2019", "'",
	)
	return replacer.Replace(value)
}

func pickBestAlbumMatch(name string, artist string, albums []model.Playlist) *model.Playlist {
	if len(albums) == 0 {
		return nil
	}

	targetName := normalizeLookupText(name)
	targetArtists := splitArtistTokens(artist)
	bestIndex := -1
	bestScore := -1

	for i, album := range albums {
		albumName := normalizeLookupText(album.Name)
		if albumName == "" {
			// 空专辑名没有可用于跳转的有效标题，直接跳过；
			// 否则仅凭歌手匹配也可能被选中。
			continue
		}

		score := 0
		switch {
		case targetName != "" && albumName == targetName:
			score += 100
		case targetName != "" && (strings.Contains(albumName, targetName) || strings.Contains(targetName, albumName)):
			score += 60
		}

		creatorTokens := splitArtistTokens(album.Creator)
		creatorText := normalizeLookupText(album.Creator)
		artistScore := 0
		for _, targetArtist := range targetArtists {
			normalizedTargetArtist := normalizeArtistToken(targetArtist)
			if normalizedTargetArtist == "" {
				continue
			}

			for _, creator := range creatorTokens {
				if normalizeArtistToken(creator) == normalizedTargetArtist {
					artistScore = 30
					break
				}
			}
			if artistScore == 30 {
				break
			}

			targetText := normalizeLookupText(targetArtist)
			if artistScore < 10 && targetText != "" && creatorText != "" && (strings.Contains(creatorText, targetText) || strings.Contains(targetText, creatorText)) {
				artistScore = 10
			}
		}
		score += artistScore

		if score > bestScore {
			bestScore = score
			bestIndex = i
		}
	}

	if bestIndex < 0 {
		return nil
	}
	return &albums[bestIndex]
}
