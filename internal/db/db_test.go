package db

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"gitprot/internal/github"
	"gitprot/internal/model"
)

const (
	testKeyA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testKeyB = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
)

func TestSQLCipherEncryptionAndCRUD(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "vault.db")

	store, err := OpenEncrypted(dbPath, testKeyA)
	if err != nil {
		t.Fatalf("OpenEncrypted: %v", err)
	}

	ws, err := store.CreateWorkspace(model.WorkspaceInput{Name: "Empresa", Color: "#3fb950"})
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	groupA, err := store.CreateGroup(model.GroupInput{WorkspaceID: ws.ID, Name: "consultapbm", Description: "Sistema PBM", Color: "#58a6ff"})
	if err != nil {
		t.Fatalf("CreateGroup A: %v", err)
	}
	groupB, err := store.CreateGroup(model.GroupInput{WorkspaceID: ws.ID, Name: "evence", Description: "Eventos", Color: "#e3b341"})
	if err != nil {
		t.Fatalf("CreateGroup B: %v", err)
	}

	// Drag-and-drop reorder: put evence before consultapbm.
	if err := store.ReorderGroups(ws.ID, []string{groupB.ID, groupA.ID}); err != nil {
		t.Fatalf("ReorderGroups: %v", err)
	}
	ordered, err := store.ListGroups(ws.ID)
	if err != nil || len(ordered) != 2 || ordered[0].ID != groupB.ID {
		t.Fatalf("expected evence first after reorder, got %+v (err=%v)", ordered, err)
	}

	// Create two fake git repos in the same group (API + Issues).
	repoAPI := filepath.Join(tmp, "consultapbm-api")
	repoIssues := filepath.Join(tmp, "consultapbm-issues")
	for _, p := range []string{repoAPI, repoIssues} {
		if err := os.MkdirAll(filepath.Join(p, ".git"), 0o755); err != nil {
			t.Fatalf("mkdir fake repo: %v", err)
		}
	}

	imp1, err := store.ImportRepositories([]model.ImportRepoInput{
		{
			WorkspaceID:   ws.ID,
			LocalPath:     repoAPI,
			Name:          "consultapbm-api",
			GroupName:     "consultapbm",
			RoleLabel:     "API",
			Color:         "#6e56cf",
			Tags:          []string{"Backend", "API"},
			RemoteURL:     "https://user:ghp_secret@github.com/org/consultapbm-api.git",
			DefaultBranch: "main",
		},
		{
			WorkspaceID:   ws.ID,
			LocalPath:     repoIssues,
			Name:          "consultapbm-issues",
			GroupName:     "consultapbm",
			RoleLabel:     "Issues",
			RemoteURL:     "git@github.com:org/consultapbm-issues.git",
			DefaultBranch: "main",
		},
	})
	if err != nil {
		t.Fatalf("ImportRepositories 1: %v", err)
	}
	if imp1.ReposAdded != 2 || imp1.ReposSkipped != 0 || imp1.GroupsCreated != 0 {
		t.Fatalf("unexpected import 1 result: %+v", imp1)
	}

	// Re-importing the same local_path must be idempotent.
	imp2, err := store.ImportRepositories([]model.ImportRepoInput{
		{WorkspaceID: ws.ID, LocalPath: repoAPI, Name: "consultapbm-api", GroupName: "consultapbm"},
	})
	if err != nil {
		t.Fatalf("ImportRepositories 2: %v", err)
	}
	if imp2.ReposAdded != 0 || imp2.ReposSkipped != 1 {
		t.Fatalf("expected idempotent skip, got %+v", imp2)
	}

	repos, err := store.ListRepositories(ws.ID)
	if err != nil || len(repos) != 2 {
		t.Fatalf("expected 2 repos, got %+v (err=%v)", repos, err)
	}
	if repos[0].RemoteURL != "https://github.com/org/consultapbm-api.git" {
		t.Fatalf("expected sanitized remote_url, got %q", repos[0].RemoteURL)
	}

	// Test IssueCache upsert + cross-repo #123 resolution.
	if err := store.UpsertIssues(repos[1].GroupID, repos[1].ID, []github.IssuePayload{
		{
			Number:    123,
			Title:     "Corrigir timeout PBM",
			State:     "open",
			Labels:    []string{"bug", "pbm"},
			Assignees: []string{"tiago"},
			HTMLURL:   "https://github.com/org/consultapbm-issues/issues/123",
			UpdatedAt: "2026-12-22T12:00:00Z",
		},
	}, "2026-12-22T12:01:00Z"); err != nil {
		t.Fatalf("UpsertIssues: %v", err)
	}

	resolved, err := store.ResolveIssuesByNumbers(repos[0].GroupID, repos[0].ID, []int{123})
	if err != nil || resolved[123].Title != "Corrigir timeout PBM" {
		t.Fatalf("expected cross-repo issue #123 resolved, got %+v (err=%v)", resolved, err)
	}

	// Moving a repo between groups must also migrate its issues_cache.group_id.
	if _, err := store.UpdateRepository(repos[1].ID, model.RepoUpdateInput{
		GroupID:   &groupB.ID,
		Name:      repos[1].Name,
		RoleLabel: repos[1].RoleLabel,
		Color:     repos[1].Color,
		Tags:      repos[1].Tags,
	}); err != nil {
		t.Fatalf("UpdateRepository move to groupB: %v", err)
	}
	inA, err := store.ListGroupIssues(groupA.ID, "all", "", "")
	if err != nil || len(inA.Issues) != 0 {
		t.Fatalf("expected 0 issues in groupA after move, got %+v (err=%v)", inA.Issues, err)
	}
	inB, err := store.ListGroupIssues(groupB.ID, "all", "", "")
	if err != nil || len(inB.Issues) != 1 {
		t.Fatalf("expected 1 issue in groupB after move, got %+v (err=%v)", inB.Issues, err)
	}
	if inB.Issues[0].GroupName != groupB.Name {
		t.Fatalf("expected group_name=%q on cached issue, got %q", groupB.Name, inB.Issues[0].GroupName)
	}

	wsIssuesAll, err := store.ListWorkspaceIssues(ws.ID, "", "all", "", "")
	if err != nil || len(wsIssuesAll.Issues) != 1 {
		t.Fatalf("expected 1 workspace issue, got %+v (err=%v)", wsIssuesAll.Issues, err)
	}
	wsIssuesByGroup, err := store.ListWorkspaceIssues(ws.ID, groupB.ID, "open", "bug", "")
	if err != nil || len(wsIssuesByGroup.Issues) != 1 {
		t.Fatalf("expected 1 filtered workspace issue in groupB, got %+v (err=%v)", wsIssuesByGroup.Issues, err)
	}
	wsIssuesEmptyGroup, err := store.ListWorkspaceIssues(ws.ID, groupA.ID, "all", "", "")
	if err != nil || len(wsIssuesEmptyGroup.Issues) != 0 {
		t.Fatalf("expected 0 workspace issues in groupA, got %+v (err=%v)", wsIssuesEmptyGroup.Issues, err)
	}
	wsIssuesUngrouped, err := store.ListWorkspaceIssues(ws.ID, "__ungrouped__", "all", "", "")
	if err != nil || len(wsIssuesUngrouped.Issues) != 0 {
		t.Fatalf("expected 0 ungrouped workspace issues, got %+v (err=%v)", wsIssuesUngrouped.Issues, err)
	}
	if count, err := store.CountWorkspaceOpenIssues(ws.ID); err != nil || count != 1 {
		t.Fatalf("expected CountWorkspaceOpenIssues=1, got %d (err=%v)", count, err)
	}

	// Unread comments tracking: initial upsert sets seen = comments; subsequent sync preserves seen.
	if err := store.UpsertIssues(repos[1].GroupID, repos[1].ID, []github.IssuePayload{{
		Number: 123, Title: "Corrigir timeout PBM", State: "open", Labels: []string{"bug"},
		CommentsCount: 10, HTMLURL: "https://github.com/org/api/issues/123", UpdatedAt: "2026-12-22T12:00:00Z",
	}}, "2026-12-22T12:00:00Z"); err != nil {
		t.Fatalf("UpsertIssues comments=10: %v", err)
	}
	if err := store.MarkIssueCommentsSeen(repos[1].ID, 123, 10); err != nil {
		t.Fatalf("MarkIssueCommentsSeen(10): %v", err)
	}
	if err := store.UpsertIssues(repos[1].GroupID, repos[1].ID, []github.IssuePayload{{
		Number: 123, Title: "Corrigir timeout PBM", State: "open", Labels: []string{"bug"},
		CommentsCount: 11, HTMLURL: "https://github.com/org/api/issues/123", UpdatedAt: "2026-12-22T13:00:00Z",
	}}, "2026-12-22T13:00:00Z"); err != nil {
		t.Fatalf("UpsertIssues comments=11: %v", err)
	}
	afterSync, err := store.ListWorkspaceIssues(ws.ID, "", "open", "", "")
	if err != nil || len(afterSync.Issues) != 1 || afterSync.Issues[0].CommentsCount != 11 || afterSync.Issues[0].SeenCommentsCount != 10 {
		t.Fatalf("expected comments=11 seen=10, got %+v (err=%v)", afterSync.Issues, err)
	}
	if err := store.MarkIssueCommentsSeen(repos[1].ID, 123, 11); err != nil {
		t.Fatalf("MarkIssueCommentsSeen(11): %v", err)
	}
	afterSeen, err := store.ListWorkspaceIssues(ws.ID, "", "open", "", "")
	if err != nil || afterSeen.Issues[0].SeenCommentsCount != 11 {
		t.Fatalf("expected seen=11 after mark seen, got %+v (err=%v)", afterSeen.Issues, err)
	}

	// Cross-workspace UpdateRepository must be rejected.
	wsOther, err := store.CreateWorkspace(model.WorkspaceInput{Name: "Pessoal"})
	if err != nil {
		t.Fatalf("CreateWorkspace Pessoal: %v", err)
	}
	grpOther, err := store.CreateGroup(model.GroupInput{WorkspaceID: wsOther.ID, Name: "evence"})
	if err != nil {
		t.Fatalf("CreateGroup Pessoal/evence: %v", err)
	}
	if _, err := store.UpdateRepository(repos[1].ID, model.RepoUpdateInput{
		GroupID: &grpOther.ID,
		Name:    repos[1].Name,
	}); err == nil {
		t.Fatalf("expected cross-workspace move to fail")
	}

	// Repeated imports with same group name in second workspace must NOT create duplicate groups.
	repoP1 := filepath.Join(tmp, "p1")
	repoP2 := filepath.Join(tmp, "p2")
	for _, p := range []string{repoP1, repoP2} {
		if err := os.MkdirAll(filepath.Join(p, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.ImportRepositories([]model.ImportRepoInput{{WorkspaceID: wsOther.ID, LocalPath: repoP1, Name: "p1", GroupName: "evence"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportRepositories([]model.ImportRepoInput{{WorkspaceID: wsOther.ID, LocalPath: repoP2, Name: "p2", GroupName: "evence"}}); err != nil {
		t.Fatal(err)
	}
	otherGroups, err := store.ListGroups(wsOther.ID)
	if err != nil || len(otherGroups) != 1 {
		t.Fatalf("expected 1 group in wsOther without duplicates, got %+v (err=%v)", otherGroups, err)
	}

	// Delete group -> repos belonging to groupA move to ungrouped (group_id == nil); repo in groupB stays intact.
	if err := store.DeleteGroup(groupA.ID); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}

	afterDel, err := store.ListRepositories(ws.ID)
	if err != nil || len(afterDel) != 2 {
		t.Fatalf("expected 2 repos in ws after group delete, got %+v (err=%v)", afterDel, err)
	}
	foundUngrouped, foundInB := false, false
	for _, r := range afterDel {
		if r.GroupID == nil {
			foundUngrouped = true
		} else if *r.GroupID == groupB.ID {
			foundInB = true
		}
	}
	if !foundUngrouped || !foundInB {
		t.Fatalf("expected 1 ungrouped repo and 1 repo in groupB, got %+v", afterDel)
	}

	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Verify file on disk is NOT plaintext SQLite ("SQLite format 3\x00").
	raw, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("ReadFile db: %v", err)
	}
	if bytes.HasPrefix(raw, []byte("SQLite format 3\x00")) {
		t.Fatalf("database file has plaintext SQLite header; SQLCipher encryption is NOT active")
	}

	// Verify wrong key fails to open.
	if badStore, err := OpenEncrypted(dbPath, testKeyB); err == nil {
		_ = badStore.Close()
		t.Fatalf("expected OpenEncrypted with wrong key to fail")
	}

	// Verify correct key reopens and preserves persisted data.
	reopened, err := OpenEncrypted(dbPath, testKeyA)
	if err != nil {
		t.Fatalf("reopen with valid key: %v", err)
	}
	defer reopened.Close()

	persisted, err := reopened.ListRepositories(ws.ID)
	if err != nil || len(persisted) != 2 {
		t.Fatalf("expected 2 persisted repos after reopen, got %+v (err=%v)", persisted, err)
	}
}
