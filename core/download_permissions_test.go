package core

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDownloadPermissions(t *testing.T) {
	for _, tc := range []struct {
		name, container, mask string
		file, dir             os.FileMode
	}{
		{"native", "", "002", 0o644, 0o755},
		{"default", "1", "", 0o644, 0o755},
		{"shared", "1", "002", 0o664, 0o775},
		{"four digits", "1", "0002", 0o664, 0o775},
		{"private", "1", "077", 0o600, 0o700},
		{"open", "1", "000", 0o666, 0o777},
		{"invalid", "1", "008", 0o644, 0o755},
		{"out of range", "1", "1000", 0o644, 0o755},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MUSIC_DL_CONTAINER", tc.container)
			t.Setenv("UMASK", tc.mask)
			if file, dir := DownloadFileMode(), DownloadDirMode(); file != tc.file || dir != tc.dir {
				t.Fatalf("got %04o/%04o, want %04o/%04o", file, dir, tc.file, tc.dir)
			}
		})
	}
}

func TestPrivateDownloadPermissions(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux file permissions")
	}
	newDownloadDedupTestDB(t)
	t.Setenv("MUSIC_DL_CONTAINER", "1")
	t.Setenv("UMASK", "077")
	original := linkDownloadFile
	t.Cleanup(func() { linkDownloadFile = original })
	dir := t.TempDir()
	for _, name := range []string{"link", "copy"} {
		if name == "copy" {
			linkDownloadFile = func(string, string) error { return errors.ErrUnsupported }
		}
		song := &DownloadedSong{Filename: name + "/song.flac", Data: []byte("audio"), Lyric: "[00:01.00]test"}
		saved, err := saveDownloadedSongToFileWithLyricSidecar(song, dir, true)
		if err != nil {
			t.Fatal(err)
		}
		var input DownloadTaskInput
		input.Directory = dir
		input.Song.Name = name
		input.Playlist = []PlaylistEntry{{Local: saved.Filename}}
		playlist, err := (&DownloadQueue{}).exportPlaylist(input)
		if err != nil {
			t.Fatal(err)
		}
		for path, want := range map[string]os.FileMode{
			filepath.Join(dir, name): 0o700,
			saved.SavedPath:          0o600,
			saved.LyricPath:          0o600,
			playlist.Path:            0o600,
		} {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != want {
				t.Errorf("%s mode = %04o, want %04o", path, got, want)
			}
		}
	}
}
