package gitops

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gitprot/internal/model"
)

func TestParseStatusPorcelainV2(t *testing.T) {
	sample := `# branch.oid abcdef123456
# branch.head feat/login
# branch.upstream origin/feat/login
# branch.ab +3 -1
1 .M N... 100644 100644 100644 aaa bbb src/app.ts
2 R. N... 100644 100644 100644 aaa bbb R100 old.ts	new.ts
? untracked.txt
`
	st := ParseStatusPorcelainV2(sample)
	if st.CurrentBranch != "feat/login" {
		t.Fatalf("branch = %q, want feat/login", st.CurrentBranch)
	}
	if st.AheadCount != 3 || st.BehindCount != 1 {
		t.Fatalf("ahead/behind = +%d/-%d, want +3/-1", st.AheadCount, st.BehindCount)
	}
	if st.DirtyCount != 3 {
		t.Fatalf("dirtyCount = %d, want 3", st.DirtyCount)
	}
}

func TestExtractIssueRefs(t *testing.T) {
	got := ExtractIssueRefs("fix: resolve timeout (#142) and link #139, dup #142, skip #0")
	want := []int{142, 139}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractIssueRefs = %v, want %v", got, want)
	}
}

func TestParsePendingFilesZ(t *testing.T) {
	sample := strings.Join([]string{
		"# branch.oid abcdef123456",
		"# branch.head main",
		"1 .M N... 100644 100644 100644 aaa bbb src/my file.ts",
		"1 A. N... 000000 100644 100644 000 aaa src/added.ts",
		"1 MM N... 100644 100644 100644 aaa bbb src/both.ts",
		"1 D. N... 100644 000000 000000 aaa 000 src/deleted.ts",
		"2 R. N... 100644 100644 100644 aaa bbb R100 new name.ts",
		"old name.ts",
		"u UU N... 100644 100644 100644 100644 aaa bbb ccc src/conflict.go",
		"? untracked file.txt",
		"! ignored.log",
		"",
	}, "\x00")

	got := ParsePendingFilesZ(sample)
	want := []model.PendingFile{
		{Path: "src/my file.ts", Status: "modified", Code: "M", Staged: false, Unstaged: true},
		{Path: "src/added.ts", Status: "added", Code: "A", Staged: true, Unstaged: false},
		{Path: "src/both.ts", Status: "modified", Code: "M", Staged: true, Unstaged: true},
		{Path: "src/deleted.ts", Status: "deleted", Code: "D", Staged: true, Unstaged: false},
		{Path: "new name.ts", OriginalPath: "old name.ts", Status: "renamed", Code: "R", Staged: true, Unstaged: false},
		{Path: "src/conflict.go", Status: "conflicted", Code: "U", Staged: false, Unstaged: true},
		{Path: "untracked file.txt", Status: "untracked", Code: "?", Staged: false, Unstaged: true},
	}
	if got.Total != len(want) || got.Truncated {
		t.Fatalf("total=%d truncated=%v, want total=%d truncated=false", got.Total, got.Truncated, len(want))
	}
	if !reflect.DeepEqual(got.Files, want) {
		t.Fatalf("ParsePendingFilesZ files:\ngot:  %+v\nwant: %+v", got.Files, want)
	}
}

func TestParsePendingFilesZTruncation(t *testing.T) {
	var b strings.Builder
	for i := 0; i < maxPendingFiles+5; i++ {
		fmt.Fprintf(&b, "? file_%d.txt\x00", i)
	}
	got := ParsePendingFilesZ(b.String())
	if got.Total != maxPendingFiles+5 || !got.Truncated || len(got.Files) != maxPendingFiles {
		t.Fatalf("unexpected truncation result: total=%d len=%d truncated=%v", got.Total, len(got.Files), got.Truncated)
	}
}

func TestListPendingFilesRejectsRelativePath(t *testing.T) {
	if _, err := ListPendingFiles(context.Background(), "-weird/relative"); err == nil {
		t.Fatal("expected error for non-absolute repo path")
	}
}

func TestLocalStatusAndCommitsRealGitRepo(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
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

	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-m", "feat: initial commit #42")

	// Add one pending untracked file.
	if err := os.WriteFile(filepath.Join(dir, "pending.txt"), []byte("wip"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := GetLocalStatus(context.Background(), dir)
	if err != nil {
		t.Fatalf("GetLocalStatus: %v", err)
	}
	if st.CurrentBranch != "main" || st.DirtyCount != 1 {
		t.Fatalf("unexpected local status: %+v", st)
	}

	pending, err := ListPendingFiles(context.Background(), dir)
	if err != nil {
		t.Fatalf("ListPendingFiles: %v", err)
	}
	if pending.Total != 1 || len(pending.Files) != 1 || pending.Files[0].Path != "pending.txt" || pending.Files[0].Code != "?" {
		t.Fatalf("unexpected pending files: %+v", pending)
	}

	commits, err := ListRecentCommits(context.Background(), dir, 10)
	if err != nil {
		t.Fatalf("ListRecentCommits: %v", err)
	}
	if len(commits) != 1 || !reflect.DeepEqual(commits[0].IssueRefs, []int{42}) {
		t.Fatalf("unexpected commits: %+v", commits)
	}
}

func TestRedactSecrets(t *testing.T) {
	in := "fatal: unable to access 'https://user:ghp_1234567890abcdef@github.com/org/repo.git/' token github_pat_11ABCDEFGH"
	got := RedactSecrets(in)
	if got == in || !containsAll(got, "https://***@github.com/org/repo.git/", "***") {
		t.Fatalf("unexpected redacted output: %q", got)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
