package core

import (
	"bytes"
	"io"
)

// MediaRunner executes media commands. Close the input before waiting for
// completion and read diagnostics only after the result arrives.
type MediaRunner interface {
	RunFFmpeg(args ...string) ([]byte, error)
	RunFFprobe(args ...string) ([]byte, error)
	StartFFmpegInput(args ...string) (io.WriteCloser, chan error, *bytes.Buffer, error)
}

var mediaRunner MediaRunner = execMediaRunner{}

// RegisterMediaRunner is for platform initialization before any requests start.
func RegisterMediaRunner(r MediaRunner) {
	mediaRunner = r
}

func RunFFmpeg(args ...string) ([]byte, error) {
	return mediaRunner.RunFFmpeg(args...)
}

func RunFFprobe(args ...string) ([]byte, error) {
	return mediaRunner.RunFFprobe(args...)
}

func StartFFmpegInput(args ...string) (io.WriteCloser, chan error, *bytes.Buffer, error) {
	return mediaRunner.StartFFmpegInput(args...)
}
