//go:build ios && cgo

package main

/*
#cgo CFLAGS: -fobjc-arc -fblocks
#cgo LDFLAGS: -framework UIKit -framework WebKit
#include <stdint.h>
#include <stdlib.h>
void DLWatchWebView(uintptr_t controller, const char *home);
*/
import "C"

import (
	"unsafe"

	"gioui.org/app"
	"github.com/guohuiyuan/go-music-dl/internal/web"
)

//export DLProbeLocalServer
func DLProbeLocalServer() {
	web.ProbeDesktopListener()
}

func init() {
	watchWebView = func(event app.ViewEvent, home string) {
		view, ok := event.(app.UIKitViewEvent)
		if !ok || !view.Valid() {
			return
		}
		url := C.CString(home)
		defer C.free(unsafe.Pointer(url))
		C.DLWatchWebView(C.uintptr_t(view.ViewController), url)
	}
}
