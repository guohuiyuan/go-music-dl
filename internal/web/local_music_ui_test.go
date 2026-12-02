package web

import (
	"regexp"
	"strings"
	"testing"
)

func TestLocalMusicListHeaderStacksAboveHint(t *testing.T) {
	css, err := templateFS.ReadFile("templates/static/css/style.css")
	if err != nil {
		t.Fatalf("read style.css: %v", err)
	}

	// .list-header has backdrop-filter (stacking context), while the local-music
	// scan hint also has backdrop-filter and comes later in the DOM. Without an
	// explicit stacking level on the header, its list-tools popover is painted
	// underneath the hint.
	pattern := regexp.MustCompile(`(?s)\.list-header\s*\{[^}]*position:\s*relative;[^}]*z-index:\s*30;`)
	if !pattern.MatchString(strings.ReplaceAll(string(css), "\r\n", "\n")) {
		t.Fatal("list-header must create a stacking context above the local-music hint")
	}
}
