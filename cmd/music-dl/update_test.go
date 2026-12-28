package main

import (
	"errors"
	"io"
	"reflect"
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

func TestResolveComposeUpdateArgs(t *testing.T) {
	t.Setenv("COMPOSE_PROJECT_NAME", "")
	got, err := resolveComposeUpdateArgs("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantDefault := []string{"compose", "up", "-d", "--pull", "always", "--no-deps", "music-dl"}
	if !reflect.DeepEqual(got, wantDefault) {
		t.Fatalf("default args = %v, want %v", got, wantDefault)
	}

	t.Setenv("COMPOSE_PROJECT_NAME", "env-proj")
	got, err = resolveComposeUpdateArgs("")
	if err != nil {
		t.Fatalf("unexpected error with env: %v", err)
	}
	wantEnv := []string{"compose", "-p", "env-proj", "up", "-d", "--pull", "always", "--no-deps", "music-dl"}
	if !reflect.DeepEqual(got, wantEnv) {
		t.Fatalf("env args = %v, want %v", got, wantEnv)
	}

	got, err = resolveComposeUpdateArgs("flag-proj")
	if err != nil {
		t.Fatalf("unexpected error with flag: %v", err)
	}
	wantFlag := []string{"compose", "-p", "flag-proj", "up", "-d", "--pull", "always", "--no-deps", "music-dl"}
	if !reflect.DeepEqual(got, wantFlag) {
		t.Fatalf("flag args = %v, want %v", got, wantFlag)
	}

	if _, err := resolveComposeUpdateArgs("bad;project"); err == nil {
		t.Fatal("expected error for invalid explicit --project flag")
	}
	if _, err := resolveComposeUpdateArgs("My-NAS"); err == nil {
		t.Fatal("expected error for uppercase --project flag")
	}
	t.Setenv("COMPOSE_PROJECT_NAME", "my-NAS")
	if _, err := resolveComposeUpdateArgs(""); err == nil {
		t.Fatal("expected error for uppercase COMPOSE_PROJECT_NAME")
	}
}
