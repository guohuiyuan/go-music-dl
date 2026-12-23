package core

import (
	"os"
	"strconv"
)

// The container entrypoint applies UMASK to new files, but chmod on the
// completed audio bypasses it. Use the same mask for both write paths.
func downloadUmask() os.FileMode {
	if os.Getenv("MUSIC_DL_CONTAINER") == "1" {
		s := os.Getenv("UMASK")
		if len(s) == 3 || (len(s) == 4 && s[0] == '0') {
			if mask, err := strconv.ParseUint(s, 8, 9); err == nil {
				return os.FileMode(mask)
			}
		}
	}
	return 0o022
}

// DownloadFileMode is the requested mode for newly saved media and sidecars.
func DownloadFileMode() os.FileMode { return 0o666 &^ downloadUmask() }

// DownloadDirMode is the requested mode for new media directories.
func DownloadDirMode() os.FileMode { return 0o777 &^ downloadUmask() }
