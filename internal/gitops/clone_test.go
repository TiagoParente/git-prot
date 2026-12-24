package gitops

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gitprot/internal/model"
)

func TestValidateBranchAndPaths(t *testing.T) {
	for _, valid := range []string{"", "main", "develop", "feat/quick-clone", "release/v1.2.3"} {
		if err := ValidateBranchName(valid); err != nil {
			t.Fatalf("expected valid branch %q, got %v", valid, err)
		}
	}
	for _, invalid := range []string{
		"--upload-pack=evil",
		"-b",
		"feat..main",
		"bad branch",
		"bad~1",
		"bad.lock",
		"/leading",
		"trailing/",
		"a@{0}",
	} {
		if err := ValidateBranchName(invalid); err == nil {
			t.Fatalf("expected invalid branch %q to be rejected", invalid)
		}
	}

	root := t.TempDir()
	if _, err := SafeCloneDestPath(root, "../escape"); err == nil {
		t.Fatalf("expected path traversal to be rejected")
	}
	if _, err := SafeCloneDestPath(root, "a/b"); err == nil {
		t.Fatalf("expected slash in repo name to be rejected")
	}
	if _, err := SafeCloneDestPath(root, "-flag"); err == nil {
		t.Fatalf("expected leading dash in repo name to be rejected")
	}
	if _, err := SafeCloneDestPath(root, ".git"); err == nil {
		t.Fatalf("expected .git repo name to be rejected")
	}
	if _, err := SafeCloneDestPath(root, ".GIT"); err == nil {
		t.Fatalf("expected .GIT repo name to be rejected")
	}
	dest, err := SafeCloneDestPath(root, "my-api")
	if err != nil || dest != filepath.Join(root, "my-api") {
		t.Fatalf("unexpected SafeCloneDestPath: %q (err=%v)", dest, err)
	}

	if u, err := BuildGitHubCloneURL("org", "repo", "ssh"); err != nil || u != "git@github.com:org/repo.git" {
		t.Fatalf("unexpected ssh URL: %q (err=%v)", u, err)
	}
	if u, err := BuildGitHubCloneURL("org", "repo", "https"); err != nil || u != "https://github.com/org/repo.git" {
		t.Fatalf("unexpected https URL: %q (err=%v)", u, err)
	}
	if u, err := BuildGitHubCloneURLWithHost("Interativa-TI", "rm-issues", "ssh", "github-trabalho"); err != nil || u != "git@github-trabalho:Interativa-TI/rm-issues.git" {
		t.Fatalf("unexpected ssh alias URL: %q (err=%v)", u, err)
	}
	if _, err := BuildGitHubCloneURLWithHost("org", "repo", "ssh", "-oProxyCommand=evil"); err == nil {
		t.Fatalf("expected invalid SSH alias to fail")
	}
	if _, err := BuildGitHubCloneURL("org", "repo", "file"); err == nil {
		t.Fatalf("expected invalid protocol to fail")
	}
}

func TestCloneWithLocalBareRepoAndBranch(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "work")
	bare := filepath.Join(base, "bare.git")
	dest := filepath.Join(base, "cloned")

	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitIn := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Tester",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Tester",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	runGitIn(work, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("main"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(work, "add", "README.md")
	runGitIn(work, "commit", "-m", "initial")

	runGitIn(work, "checkout", "-b", "develop")
	if err := os.WriteFile(filepath.Join(work, "dev.txt"), []byte("dev"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(work, "add", "dev.txt")
	runGitIn(work, "commit", "-m", "dev commit")

	cmd := exec.Command("git", "clone", "--bare", work, bare)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git clone --bare failed: %v\n%s", err, string(out))
	}

	if err := cloneWithURL(context.Background(), bare, dest, "develop", "ssh", ""); err != nil {
		t.Fatalf("cloneWithURL: %v", err)
	}
	st, err := GetLocalStatus(context.Background(), dest)
	if err != nil {
		t.Fatalf("GetLocalStatus: %v", err)
	}
	if st.CurrentBranch != "develop" {
		t.Fatalf("expected cloned branch develop, got %q", st.CurrentBranch)
	}
	// Ensure non-single-branch clone preserves remote main branch ref.
	refsCmd := exec.Command("git", "-C", dest, "show-ref", "--verify", "refs/remotes/origin/main")
	if out, err := refsCmd.CombinedOutput(); err != nil {
		t.Fatalf("expected origin/main ref preserved: %v\n%s", err, string(out))
	}
}

func TestCloneRepositoriesExistingAndInvalidIsolation(t *testing.T) {
	root := t.TempDir()

	// Create existing git repo dir (should be marked imported, not overwritten).
	existingGit := filepath.Join(root, "already-git")
	if err := os.MkdirAll(existingGit, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", existingGit, "init", "-b", "main").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, string(out))
	}

	// Create existing non-git dir (should error without deleting).
	existingPlain := filepath.Join(root, "plain-dir")
	if err := os.MkdirAll(existingPlain, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(existingPlain, "keep.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	results, err := CloneRepositories(context.Background(), CloneRequest{
		RunID:    "run-1",
		DestRoot: root,
		Protocol: "ssh",
		Items: []model.CloneRepoInput{
			{Owner: "org", Name: "already-git", Branch: "main"},
			{Owner: "org", Name: "plain-dir", Branch: "main"},
			{Owner: "org", Name: "../bad", Branch: "main"},
			{Owner: "other", Name: "already-git", Branch: "main"},
		},
	})
	if err != nil {
		t.Fatalf("CloneRepositories: %v", err)
	}
	if results[0].Status != "imported" || results[0].LocalPath != existingGit {
		t.Fatalf("expected imported for already-git, got %+v", results[0])
	}
	if results[1].Status != "error" || !strings.Contains(results[1].Error, "não é um repositório Git") {
		t.Fatalf("expected non-git conflict error, got %+v", results[1])
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("existing non-git file must not be removed: %v", err)
	}
	if results[2].Status != "error" {
		t.Fatalf("expected traversal error for ../bad, got %+v", results[2])
	}
	if results[3].Status != "error" || !strings.Contains(results[3].Error, "duplicada") {
		t.Fatalf("expected duplicate dest error, got %+v", results[3])
	}

	// Existing git repo whose remote does not match owner/name must fail instead of importing wrong repo.
	mismatch, err := CloneRepositories(context.Background(), CloneRequest{
		RunID:    "run-2",
		DestRoot: root,
		Protocol: "ssh",
		MatchExistingRepo: func(_, _, _ string) bool {
			return false
		},
		Items: []model.CloneRepoInput{
			{Owner: "org", Name: "already-git", Branch: "main"},
		},
	})
	if err != nil || mismatch[0].Status != "error" || !strings.Contains(mismatch[0].Error, "outro repositório Git") {
		t.Fatalf("expected remote mismatch error, got %+v (err=%v)", mismatch, err)
	}
}

func TestBuildCloneEnvAndRedactAuthHeader(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "5")
	t.Setenv("GIT_CONFIG_KEY_0", "stale.key")
	t.Setenv("GIT_CONFIG_VALUE_0", "stale.val")
	t.Setenv("GIT_CONFIG_PARAMETERS", "'core.sshCommand=evil'")
	t.Setenv("GIT_TRACE", "/tmp/git-trace.log")
	t.Setenv("GIT_CURL_VERBOSE", "1")
	t.Setenv("GIT_ASKPASS", "/tmp/askpass")

	env := buildCloneEnv("https", "github_pat_SUPERSECRET123")
	var foundCount, foundKey, foundVal int
	for _, kv := range env {
		if kv == "GIT_CONFIG_COUNT=1" {
			foundCount++
		}
		if kv == "GIT_CONFIG_KEY_0=http.https://github.com/.extraheader" {
			foundKey++
		}
		if strings.HasPrefix(kv, "GIT_CONFIG_VALUE_0=AUTHORIZATION: basic ") {
			foundVal++
			if strings.Contains(kv, "github_pat_SUPERSECRET123") {
				t.Fatalf("token must be base64 encoded for basic auth header")
			}
		}
		if kv == "GIT_CONFIG_COUNT=5" ||
			strings.HasPrefix(kv, "GIT_CONFIG_KEY_0=stale") ||
			strings.HasPrefix(kv, "GIT_CONFIG_PARAMETERS=") ||
			strings.HasPrefix(kv, "GIT_TRACE=") ||
			strings.HasPrefix(kv, "GIT_CURL_VERBOSE=") ||
			strings.HasPrefix(kv, "GIT_ASKPASS=") {
			t.Fatalf("unsafe inherited GIT env var should have been stripped: %s", kv)
		}
	}
	if foundCount != 1 || foundKey != 1 || foundVal != 1 {
		t.Fatalf("missing expected GIT_CONFIG env entries: count=%d key=%d val=%d", foundCount, foundKey, foundVal)
	}

	redacted := RedactSecrets("AUTHORIZATION: basic dG9rZW46c2VjcmV0 header failed")
	if strings.Contains(redacted, "dG9rZW46c2VjcmV0") || !strings.Contains(redacted, "AUTHORIZATION: basic ***") {
		t.Fatalf("expected auth header redaction, got %q", redacted)
	}
	redactedToken := RedactSecrets("Authorization: token custom_secret_value")
	if strings.Contains(redactedToken, "custom_secret_value") || !strings.Contains(redactedToken, "Authorization: token ***") {
		t.Fatalf("expected token auth header redaction, got %q", redactedToken)
	}
	redactedURL := RedactSecrets("fatal: https://user:p@ss@github.com/org/repo.git failed")
	if strings.Contains(redactedURL, "p@ss") || !strings.Contains(redactedURL, "https://***@github.com/org/repo.git") {
		t.Fatalf("expected full URL password with @ redacted, got %q", redactedURL)
	}
}
