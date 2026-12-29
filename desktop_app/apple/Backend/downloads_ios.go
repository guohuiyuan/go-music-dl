//go:build ios && cgo

package main

/*
#cgo LDFLAGS: -framework UIKit -framework UniformTypeIdentifiers
#include <stdlib.h>
int DLShowDownloads(const char *path);
*/
import "C"

import (
	"unsafe"

	"github.com/guohuiyuan/go-music-dl/internal/web"
)

func init() {
	web.RegisterMobileDirectoryOpener(func(path string) bool {
		dir := C.CString(path)
		defer C.free(unsafe.Pointer(dir))
		return C.DLShowDownloads(dir) != 0
	})
}
