package ideops

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func makeFakeRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestValidateIDECommand(t *testing.T) {
	if _, err := ValidateIDECommand(""); err != nil {
		t.Fatalf("empty command should be valid (auto-detect), got %v", err)
	}

	invalid := []string{
		"code; rm -rf /",
		"code && id",
		"code $(whoami)",
		"code --flag",
		"-rf",
		"./bin/editor",
		"foo`bar`",
		"code\nid",
	}
	for _, cmd := range invalid {
		if _, err := ValidateIDECommand(cmd); err == nil {
			t.Errorf("expected error for unsafe IDE command %q, got nil", cmd)
		}
	}

	dir := t.TempDir()
	nonExec := filepath.Join(dir, "not-exec")
	if err := os.WriteFile(nonExec, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateIDECommand(nonExec); err == nil {
		t.Errorf("expected error for non-executable file")
	}

	execPath := filepath.Join(dir, "fake-ide")
	if err := os.WriteFile(execPath, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	resolved, err := ValidateIDECommand(execPath)
	if err != nil || resolved != execPath {
		t.Fatalf("expected valid executable %q, got (%q, %v)", execPath, resolved, err)
	}
}

func TestOpenPathsExecutesDirectlyWithoutShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stub only on POSIX")
	}
	dir := t.TempDir()
	argsOut := filepath.Join(dir, "args.txt")
	stub := filepath.Join(dir, "myide")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsOut + "\n"
	if err := os.WriteFile(stub, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	repo1 := makeFakeRepo(t)
	repo2 := makeFakeRepo(t)
	noGitDir := t.TempDir()
	symRepo := filepath.Join(dir, "symrepo")
	if err := os.Symlink(repo1, symRepo); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	// Relative path rejected.
	if _, err := OpenPaths(stub, []string{"relative/repo"}); err == nil {
		t.Fatalf("expected error for relative repo path")
	}
	// Only symlink / non-git dirs -> rejected.
	if _, err := OpenPaths(stub, []string{symRepo, noGitDir}); err == nil {
		t.Fatalf("expected error when no valid non-symlink git repo dirs exist")
	}

	launched, err := OpenPaths(stub, []string{repo1, repo2, repo1, symRepo, noGitDir})
	if err != nil {
		t.Fatalf("OpenPaths failed: %v", err)
	}
	if launched != "myide" {
		t.Fatalf("expected launched=myide, got %q", launched)
	}

	deadline := time.Now().Add(2 * time.Second)
	var content string
	for time.Now().Before(deadline) {
		b, readErr := os.ReadFile(argsOut)
		if readErr == nil && len(b) > 0 {
			content = strings.TrimSpace(string(b))
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	r1Canon, _ := filepath.EvalSymlinks(repo1)
	r2Canon, _ := filepath.EvalSymlinks(repo2)
	lines := strings.Split(content, "\n")
	if len(lines) != 2 || lines[0] != r1Canon || lines[1] != r2Canon {
		t.Fatalf("expected deduplicated canonical args [%s, %s], got %v", r1Canon, r2Canon, lines)
	}
}
