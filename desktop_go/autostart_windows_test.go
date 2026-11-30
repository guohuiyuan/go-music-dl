//go:build windows

package main

import "testing"

func TestBuildAutoStartCommand(t *testing.T) {
	got := buildAutoStartCommand(`C:\Apps\music-dl-desktop-go.exe`, false)
	want := `"C:\Apps\music-dl-desktop-go.exe"`
	if got != want {
		t.Fatalf("buildAutoStartCommand(false) = %q, want %q", got, want)
	}

	gotMin := buildAutoStartCommand(`C:\Apps\music-dl-desktop-go.exe`, true)
	wantMin := `"C:\Apps\music-dl-desktop-go.exe" --minimized`
	if gotMin != wantMin {
		t.Fatalf("buildAutoStartCommand(true) = %q, want %q", gotMin, wantMin)
	}

	if empty := buildAutoStartCommand("   ", true); empty != "" {
		t.Fatalf("buildAutoStartCommand(empty) = %q, want empty", empty)
	}
}

func TestStartupArgsMinimized(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{args: nil, want: false},
		{args: []string{"--debug"}, want: false},
		{args: []string{"--minimized"}, want: true},
		{args: []string{"-minimized"}, want: true},
		{args: []string{"--tray"}, want: true},
		{args: []string{"--foo", "--MINIMIZED"}, want: true},
	} {
		if got := startupArgsMinimized(tc.args); got != tc.want {
			t.Fatalf("startupArgsMinimized(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}
