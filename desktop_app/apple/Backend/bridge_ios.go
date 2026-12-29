package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"unsafe"

	"github.com/guohuiyuan/go-music-dl/internal/web"
)

//export MusicDLStart
func MusicDLStart(support, cache, documents *C.char) *C.char {
	result, err := start(C.GoString(support), C.GoString(cache), C.GoString(documents))
	if err != nil {
		result = session{Error: err.Error()}
	}
	data, _ := json.Marshal(result)
	return C.CString(string(data))
}

//export MusicDLProbe
func MusicDLProbe() { web.ProbeDesktopListener() }

//export MusicDLFree
func MusicDLFree(result *C.char) {
	C.free(unsafe.Pointer(result))
}
