package cliops

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func makeFakeGitRepo(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestValidateCLIID(t *testing.T) {
	if id, err := ValidateCLIID("", true); err != nil || id != "" {
		t.Fatalf("expected empty allowed, got (%q, %v)", id, err)
	}
	if _, err := ValidateCLIID("", false); err == nil {
		t.Fatalf("expected error when empty not allowed")
	}
	for _, valid := range []string{"claude", "AGY", " codex "} {
		if _, err := ValidateCLIID(valid, false); err != nil {
			t.Errorf("expected %q valid, got %v", valid, err)
		}
	}
	for _, invalid := range []string{"bash", "sh -c id", "claude;id", "../claude", "code"} {
		if _, err := ValidateCLIID(invalid, false); err == nil {
			t.Errorf("expected %q rejected, got nil", invalid)
		}
	}
}

func TestBuildCLIArgs(t *testing.T) {
	p := "/tmp/repo-main"
	extras := []string{"/tmp/repo-api", "/tmp/repo-web"}

	claudeArgs, err := BuildCLIArgs("claude", p, extras)
	if err != nil {
		t.Fatal(err)
	}
	wantClaude := []string{"--add-dir", "/tmp/repo-api", "--add-dir", "/tmp/repo-web"}
	if !reflect.DeepEqual(claudeArgs, wantClaude) {
		t.Fatalf("claude args = %v, want %v", claudeArgs, wantClaude)
	}

	agyArgs, err := BuildCLIArgs("agy", p, extras)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(agyArgs, wantClaude) {
		t.Fatalf("agy args = %v, want %v", agyArgs, wantClaude)
	}

	codexArgs, err := BuildCLIArgs("codex", p, extras)
	if err != nil {
		t.Fatal(err)
	}
	wantCodex := []string{"-C", "/tmp/repo-main", "--add-dir", "/tmp/repo-api", "--add-dir", "/tmp/repo-web"}
	if !reflect.DeepEqual(codexArgs, wantCodex) {
		t.Fatalf("codex args = %v, want %v", codexArgs, wantCodex)
	}

	singleCodex, err := BuildCLIArgs("codex", p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(singleCodex, []string{"-C", "/tmp/repo-main"}) {
		t.Fatalf("single codex args = %v", singleCodex)
	}
}

func TestValidateRepoDir(t *testing.T) {
	repo := makeFakeGitRepo(t, "repo with space")
	got, err := ValidateRepoDir(repo)
	if err != nil || got != repo {
		t.Fatalf("expected %q, got (%q, %v)", repo, got, err)
	}

	if _, err := ValidateRepoDir("relative/path"); err == nil {
		t.Error("expected relative path rejected")
	}
	if _, err := ValidateRepoDir("/tmp/bad\npath"); err == nil {
		t.Error("expected newline path rejected")
	}
	if _, err := ValidateRepoDir(repo + "\n"); err == nil {
		t.Error("expected trailing newline path rejected")
	}
	noGit := t.TempDir()
	if _, err := ValidateRepoDir(noGit); err == nil {
		t.Error("expected non-git dir rejected")
	}

	sym := filepath.Join(t.TempDir(), "sym-repo")
	if err := os.Symlink(repo, sym); err == nil {
		if _, err := ValidateRepoDir(sym); err == nil {
			t.Error("expected symlink repo dir rejected")
		}
	}
}

func TestLaunchExecutesTerminalDirectlyWithoutShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX stub test")
	}
	binDir := t.TempDir()
	outFile := filepath.Join(t.TempDir(), "capture.txt")

	termStub := filepath.Join(binDir, "gnome-terminal")
	termScript := "#!/bin/sh\npwd > " + outFile + "\nprintf '%s\\n' \"$@\" >> " + outFile + "\n"
	if err := os.WriteFile(termStub, []byte(termScript), 0o700); err != nil {
		t.Fatal(err)
	}
	claudeStub := filepath.Join(binDir, "claude")
	if err := os.WriteFile(claudeStub, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", binDir)

	primary := makeFakeGitRepo(t, "main-app")
	extra := makeFakeGitRepo(t, "shared lib")

	label, err := Launch("claude", primary, []string{primary, extra, extra})
	if err != nil {
		t.Fatalf("Launch failed: %v", err)
	}
	if label != "Claude Code" {
		t.Fatalf("label = %q, want Claude Code", label)
	}

	deadline := time.Now().Add(2 * time.Second)
	var content string
	for time.Now().Before(deadline) {
		b, readErr := os.ReadFile(outFile)
		if readErr == nil && len(b) > 0 {
			content = strings.TrimSpace(string(b))
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	lines := strings.Split(content, "\n")
	want := []string{
		primary,
		"--working-directory=" + primary,
		"--",
		claudeStub,
		"--add-dir",
		extra,
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("captured = %v, want %v", lines, want)
	}
}
