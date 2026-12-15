package core

import "golang.org/x/sys/windows"

func init() {
	windowsMusicDir = func() string {
		dir, _ := windows.KnownFolderPath(windows.FOLDERID_Music, 0)
		return dir
	}
}
