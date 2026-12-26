// Package desktop exposes the same embedded lyric UI to both Windows shells.
package desktop

import _ "embed"

//go:embed src/lyrics_bridge.js
var LyricsBridge string

//go:embed src/lyrics.html
var LyricsHTML string
