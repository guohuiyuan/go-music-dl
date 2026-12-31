package main

/*
#include <stdlib.h>
int musicDLRunMedia(int probe, const char *json, char **output);
*/
import "C"

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"unsafe"

	"github.com/guohuiyuan/go-music-dl/core"
)

type appleMediaRunner struct{}

func init() {
	core.RegisterMediaRunner(appleMediaRunner{})
}

func runMediaIOS(probe C.int, args []string) ([]byte, error) {
	data, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	input := C.CString(string(data))
	defer C.free(unsafe.Pointer(input))
	var output *C.char
	code := C.musicDLRunMedia(probe, input, &output)
	defer C.free(unsafe.Pointer(output))
	logs := []byte(C.GoString(output))
	if code != 0 {
		return logs, fmt.Errorf("FFmpegKitNext exited with code %d", code)
	}
	return logs, nil
}

func (appleMediaRunner) RunFFmpeg(args ...string) ([]byte, error) {
	return runMediaIOS(0, append([]string{"-nostdin"}, args...))
}
func (appleMediaRunner) RunFFprobe(args ...string) ([]byte, error) { return runMediaIOS(1, args) }

// Use a private descriptor per render. Never redirect the app's stdin.
func (r appleMediaRunner) StartFFmpegInput(args ...string) (io.WriteCloser, chan error, *bytes.Buffer, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, nil, nil, err
	}
	fd := fmt.Sprintf("pipe:%d", reader.Fd())
	cmd := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "pipe:0":
			cmd = append(cmd, fd)
		case args[i] == "-c:v" && i+1 < len(args) && args[i+1] == "libx264":
			cmd = append(cmd, "-c:v", "h264_videotoolbox", "-allow_sw", "1", "-b:v", "5M")
			i++
		case args[i] == "-preset" && i+1 < len(args) && args[i+1] == "ultrafast":
			i++
		default:
			cmd = append(cmd, args[i])
		}
	}
	done := make(chan error, 1)
	output := new(bytes.Buffer)
	go func() {
		logs, err := r.RunFFmpeg(cmd...)
		reader.Close()
		output.Write(logs)
		done <- err
	}()
	return writer, done, output, nil
}
