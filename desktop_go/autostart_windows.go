//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	windowsRunRegistryPath  = `Software\Microsoft\Windows\CurrentVersion\Run`
	windowsRunRegistryValue = "go-music-dl"
)

func startupArgsMinimized(args []string) bool {
	for _, arg := range args {
		switch strings.ToLower(strings.TrimSpace(arg)) {
		case "--minimized", "-minimized", "--tray", "-tray":
			return true
		}
	}
	return false
}

func buildAutoStartCommand(exePath string, startMinimized bool) string {
	exePath = filepath.Clean(strings.TrimSpace(exePath))
	if exePath == "" || exePath == "." {
		return ""
	}
	cmd := fmt.Sprintf(`"%s"`, exePath)
	if startMinimized {
		cmd += " --minimized"
	}
	return cmd
}

func syncWindowsAutoStart(enabled bool, startMinimized bool) error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	return syncWindowsAutoStartForExecutable(exePath, enabled, startMinimized)
}

func syncWindowsAutoStartForExecutable(exePath string, enabled bool, startMinimized bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, windowsRunRegistryPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("open Windows Run registry key: %w", err)
	}
	defer func() { _ = key.Close() }()

	if !enabled {
		err = key.DeleteValue(windowsRunRegistryValue)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}

	command := buildAutoStartCommand(exePath, startMinimized)
	if command == "" {
		return errors.New("empty executable path")
	}
	return key.SetStringValue(windowsRunRegistryValue, command)
}
