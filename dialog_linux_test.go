//go:build linux

package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestBuildZenityDirArgs(t *testing.T) {
	dir := t.TempDir()
	parent := filepath.Dir(dir)

	got := buildZenityDirArgs("Selecionar pasta", dir)
	want := []string{
		"--file-selection",
		"--directory",
		"--title=Selecionar pasta",
		"--filename=" + dir + "/",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("buildZenityDirArgs(dir) = %#v, want %#v", got, want)
	}

	gotParent := buildZenityDirArgs("Selecionar pasta", parent+"/")
	wantParent := []string{
		"--file-selection",
		"--directory",
		"--title=Selecionar pasta",
		"--filename=" + parent + "/",
	}
	if !reflect.DeepEqual(gotParent, wantParent) {
		t.Fatalf("buildZenityDirArgs(parent) = %#v, want %#v", gotParent, wantParent)
	}

	gotRoot := buildZenityDirArgs("Selecionar pasta", "/")
	wantRoot := []string{
		"--file-selection",
		"--directory",
		"--title=Selecionar pasta",
		"--filename=/",
	}
	if !reflect.DeepEqual(gotRoot, wantRoot) {
		t.Fatalf("buildZenityDirArgs(root) = %#v, want %#v", gotRoot, wantRoot)
	}

	// Invalid/relative/missing directories must omit --filename.
	for _, bad := range []string{"", "relative/dir", filepath.Join(dir, "does-not-exist")} {
		args := buildZenityDirArgs("Selecionar pasta", bad)
		if len(args) != 3 {
			t.Fatalf("expected 3 args without --filename for %q, got %#v", bad, args)
		}
	}
}
