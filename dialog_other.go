//go:build !linux

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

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

func (a *App) openDirectoryDialog(_ context.Context, title, defaultDir string) (string, error) {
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
