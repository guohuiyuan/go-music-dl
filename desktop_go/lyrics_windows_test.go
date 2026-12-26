//go:build windows

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestLyricsBounds(t *testing.T) {
	primary := windows.Rect{Right: 1920, Bottom: 1040}
	secondary := windows.Rect{Left: -1920, Top: -100, Bottom: 980}
	for _, tt := range []struct {
		name  string
		work  windows.Rect
		point winPoint
		saved bool
		dpi   int32
		want  windows.Rect
	}{
		{"initial", primary, winPoint{}, false, 96, windows.Rect{Left: 510, Top: 850, Right: 1410, Bottom: 950}},
		{"zero is valid", primary, winPoint{}, true, 96, windows.Rect{Right: 900, Bottom: 100}},
		{"secondary", secondary, winPoint{-1800, -90}, true, 144, windows.Rect{Left: -1800, Top: -90, Right: -450, Bottom: 60}},
		{"removed monitor", primary, winPoint{-1800, -90}, true, 96, windows.Rect{Left: 510, Top: 850, Right: 1410, Bottom: 950}},
		{"clamp edges", primary, winPoint{1919, 1039}, true, 144, windows.Rect{Left: 570, Top: 890, Right: 1920, Bottom: 1040}},
		{"narrow screen", windows.Rect{Right: 800, Bottom: 600}, winPoint{}, false, 96, windows.Rect{Top: 410, Right: 800, Bottom: 510}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := lyricsBounds(tt.work, tt.point, tt.saved, tt.dpi); got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLyricsOnlyDragWithValidOffsets(t *testing.T) {
	if offset, ok := lyricsDragOffset("drag|630|75"); !ok || offset != (winPoint{630, 75}) {
		t.Fatalf("scaled grab point lost: %+v", offset)
	}
	for _, message := range []string{"drag", "drag|", "drag|-1|1", "drag|1|2|3", "show|1|2", "drag|65536|0"} {
		if _, ok := lyricsDragOffset(message); ok {
			t.Errorf("accepted invalid drag %q", message)
		}
	}
}

func TestLyricsPayloadRemainsData(t *testing.T) {
	payload := `{"groups":[{"lines":[{"text":"</script>\");alert(1);//\n歌词"}]}]}`
	script := lyricsScript(payload)
	quoted := strings.TrimSuffix(strings.TrimPrefix(script, "receiveLyrics(JSON.parse("), "))")
	var decoded string
	if err := json.Unmarshal([]byte(quoted), &decoded); err != nil || decoded != payload || strings.Contains(script, "</script>") {
		t.Fatalf("invalid payload encoding %q: %v", script, err)
	}
	if lyricsScript("not JSON") != "" {
		t.Fatal("invalid data was forwarded")
	}
}

func TestLyricsSettingsAndShutdown(t *testing.T) {
	l := &desktopLyrics{}
	l.onPlayer("settings|1|1")
	l.onPlayer("settings|0|invalid")
	if !l.enabled || !l.locked {
		t.Fatal("bad message changed preferences")
	}
	l.available = true
	l.onPlayer("settings|0|1")
	l.onPlayer("available")
	if l.enabled || l.available || !l.locked {
		t.Fatal("disabled lyrics accepted a track")
	}
	l.closed = true
	l.onPlayer("settings|1|0")
	if l.enabled {
		t.Fatal("late callback re-enabled lyrics")
	}
}
