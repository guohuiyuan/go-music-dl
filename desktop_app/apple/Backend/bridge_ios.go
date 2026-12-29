package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"unsafe"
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

//export MusicDLFree
func MusicDLFree(result *C.char) {
	C.free(unsafe.Pointer(result))
}
