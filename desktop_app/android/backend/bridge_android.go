package main

/*
#include <stdlib.h>
int musicdlOpenDirectory(const char *path);
int musicdlInstall(const char *name);
*/
import "C"

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/guohuiyuan/go-music-dl/core"
	"github.com/guohuiyuan/go-music-dl/internal/appshell"
	"github.com/guohuiyuan/go-music-dl/internal/web"
)

var registerHost sync.Once

func launchAPKInstaller(path string) error {
	name := C.CString(filepath.Base(path))
	defer C.free(unsafe.Pointer(name))
	switch C.musicdlInstall(name) {
	case 1:
		return nil
	case 0:
		return errors.New("请在系统设置中允许本应用安装软件，然后返回并再次点击安装")
	default:
		return errors.New("无法打开系统安装程序")
	}
}

//export musicdlStart
func musicdlStart(files, cache, libs *C.char) *C.char {
	registerHost.Do(func() {
		web.ConfigureAndroidUpdate(C.GoString(files), launchAPKInstaller)
		web.RegisterMobileDirectoryOpener(func(path string) bool {
			dir := C.CString(path)
			defer C.free(unsafe.Pointer(dir))
			return C.musicdlOpenDirectory(dir) == 1
		})
	})
	target, err := start(C.GoString(files), C.GoString(cache), C.GoString(libs))
	if err != nil {
		target = appshell.StartupErrorDataURL(err.Error(), target)
	}
	return C.CString(target)
}

//export musicdlCheckTools
func musicdlCheckTools() C.int {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	for i, resolve := range []func() (string, error){core.ResolveFFmpegPath, core.ResolveFFprobePath} {
		path, err := resolve()
		if err != nil || exec.CommandContext(ctx, path, "-version").Run() != nil {
			return C.int(i + 1)
		}
	}
	return 0
}
