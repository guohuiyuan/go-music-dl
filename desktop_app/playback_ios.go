//go:build ios && cgo

package main

/*
#cgo LDFLAGS: -framework AVFoundation -framework Foundation
void musicDLConfigurePlayback(void);
*/
import "C"

func init() {
	// Configure the host before WKWebView starts. WebKit activates the
	// session when playback begins, so opening the app won't interrupt audio.
	C.musicDLConfigurePlayback()
}
