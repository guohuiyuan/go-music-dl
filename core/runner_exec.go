package core

import (
	"bytes"
	"io"
	"os/exec"
)

type execMediaRunner struct{}

func ffmpegCommand(args []string) (*exec.Cmd, error) {
	path, err := ResolveFFmpegPath()
	if err != nil {
		return nil, ErrFFmpegNotFound
	}
	cmd := exec.Command(path, args...)
	HideCommandWindow(cmd)
	return cmd, nil
}

func (execMediaRunner) RunFFmpeg(args ...string) ([]byte, error) {
	cmd, err := ffmpegCommand(args)
	if err != nil {
		return nil, err
	}
	return cmd.CombinedOutput()
}

func (execMediaRunner) RunFFprobe(args ...string) ([]byte, error) {
	path, err := ResolveFFprobePath()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, args...)
	HideCommandWindow(cmd)
	return cmd.Output()
}

// Close stdin before waiting. Read diagnostics only after completion.
func (execMediaRunner) StartFFmpegInput(args ...string) (io.WriteCloser, chan error, *bytes.Buffer, error) {
	cmd, err := ffmpegCommand(args)
	if err != nil {
		return nil, nil, nil, err
	}
	output := new(bytes.Buffer)
	cmd.Stdout = output
	cmd.Stderr = output

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, err
	}

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, nil, nil, err
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	return stdin, done, output, nil
}
