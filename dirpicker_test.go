package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListDirectories(t *testing.T) {
	root := t.TempDir()
	for _, sub := range []string{"beta", "Alpha", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := listDirectories(root)
	if err != nil {
		t.Fatalf("listDirectories(root): %v", err)
	}
	if res.Current != filepath.Clean(root) {
		t.Fatalf("Current = %q, want %q", res.Current, filepath.Clean(root))
	}
	if res.Parent != filepath.Dir(filepath.Clean(root)) {
		t.Fatalf("Parent = %q, want %q", res.Parent, filepath.Dir(filepath.Clean(root)))
	}
	if len(res.Dirs) != 2 || res.Dirs[0].Name != "Alpha" || res.Dirs[1].Name != "beta" {
		t.Fatalf("expected [Alpha beta], got %+v", res.Dirs)
	}

	// Navigating to parent works cleanly and includes root dir itself.
	parentRes, err := listDirectories(res.Parent)
	if err != nil {
		t.Fatalf("listDirectories(parent): %v", err)
	}
	found := false
	for _, d := range parentRes.Dirs {
		if d.Path == res.Current {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected parent %q to list child %q", res.Parent, res.Current)
	}

	// Empty path resolves to home directory.
	homeRes, err := listDirectories("")
	if err != nil || homeRes.Current == "" {
		t.Fatalf("expected valid home directory listing, got %+v (err=%v)", homeRes, err)
	}

	// Invalid / non-dir paths return error.
	if _, err := listDirectories(filepath.Join(root, "file.txt")); err == nil {
		t.Fatalf("expected error for regular file path")
	}
	if _, err := listDirectories("relative/path"); err == nil {
		t.Fatalf("expected error for relative path")
	}
}
