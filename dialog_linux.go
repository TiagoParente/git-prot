//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func buildZenityDirArgs(title, defaultDir string) []string {
	args := []string{
		"--file-selection",
		"--directory",
		"--title=" + title,
	}
	if initial := cleanExistingDir(defaultDir); initial != "" {
		// Trailing slash tells GTK4/Zenity to open inside the directory instead of highlighting it in its parent.
		if !strings.HasSuffix(initial, "/") {
			initial += "/"
		}
		args = append(args, "--filename="+initial)
	}
	return args
}

func cleanExistingDir(raw string) string {
	clean := filepath.Clean(strings.TrimSpace(raw))
	if clean == "" || clean == "." || !filepath.IsAbs(clean) {
		return ""
	}
	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return ""
	}
	return clean
}

// openDirectoryDialog prefers GTK4/libadwaita zenity on Linux to avoid Wails v2's GTK3
// folder-chooser quirk where navigating to a parent keeps a subfolder selected on Open.
func (a *App) openDirectoryDialog(ctx context.Context, title, defaultDir string) (string, error) {
	if zenityPath, err := exec.LookPath("zenity"); err == nil {
		cmd := exec.CommandContext(ctx, zenityPath, buildZenityDirArgs(title, defaultDir)...)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		err := cmd.Run()
		if err == nil {
			picked := strings.TrimRight(stdout.String(), "\r\n")
			if picked == "" {
				return "", nil
			}
			return filepath.Clean(picked), nil
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return "", nil
		}
		// Unexpected zenity error: fall back to Wails GTK dialog below.
	}

	if a.ctx == nil {
		return "", fmt.Errorf("contexto da janela não inicializado")
	}
	opts := runtime.OpenDialogOptions{
		Title:                title,
		CanCreateDirectories: true,
	}
	if initial := cleanExistingDir(defaultDir); initial != "" {
		opts.DefaultDirectory = initial
	}
	return runtime.OpenDirectoryDialog(a.ctx, opts)
}
