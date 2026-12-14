package main

import (
	"errors"
	"io"
	"testing"

	"github.com/spf13/cobra"
)

type closedUpdateOutput struct{}

func (closedUpdateOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestUpdateStopsOnOutputError(t *testing.T) {
	cmd, _, err := rootCmd.Find([]string{"update"})
	if err != nil {
		t.Fatal(err)
	}
	// Run the handler without changing the shared root command's output.
	out := &cobra.Command{}
	out.SetOut(closedUpdateOutput{})
	if err := cmd.RunE(out, nil); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("want output failure before checking GitHub, got %v", err)
	}
}
