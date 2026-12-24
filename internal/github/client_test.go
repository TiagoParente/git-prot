package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestParseGitHubRepo(t *testing.T) {
	cases := map[string]RepoRef{
		"git@github.com:org/my-api.git":            {Owner: "org", Repo: "my-api"},
		"ssh://git@github.com/org/my-app.git":      {Owner: "org", Repo: "my-app"},
		"https://github.com/org/my-issues":         {Owner: "org", Repo: "my-issues"},
		"https://github.com/org/my-repo.git":       {Owner: "org", Repo: "my-repo"},
	}
	for raw, want := range cases {
		got, err := ParseGitHubRepo(raw)
		if err != nil {
			t.Fatalf("ParseGitHubRepo(%q) unexpected error: %v", raw, err)
		}
		if got != want {
			t.Fatalf("ParseGitHubRepo(%q) = %+v, want %+v", raw, got, want)
		}
	}

	if _, err := ParseGitHubRepo("https://gitlab.com/org/repo.git"); err == nil {
		t.Fatalf("expected error for non-github host")
	}
	if _, err := ParseGitHubRepo("git@github.com:../user.git"); err == nil {
		t.Fatalf("expected error for path traversal in remote")
	}
	if _, err := ValidateGitHubURL("https://github.com@evil.example/org/repo/issues/1"); err == nil {
		t.Fatalf("expected error for userinfo phishing URL")
	}
	if _, err := ValidateGitHubURL("https://evil.example/org/repo/issues/1"); err == nil {
		t.Fatalf("expected error for non-github.com URL")
	}
	if got, err := ValidateGitHubURL("https://github.com/org/repo/issues/10"); err != nil || got != "https://github.com/org/repo/issues/10" {
		t.Fatalf("expected valid github issue URL, got %q (err=%v)", got, err)
	}

	aliasResolver := func(alias string) string {
		if alias == "github-trabalho" {
			return "github.com"
		}
		if alias == "gitlab-corp" {
			return "gitlab.com"
		}
		return ""
	}
	for _, raw := range []string{
		"github-trabalho:Interativa-TI/pharmusmc-api.git",
		"git@github-trabalho:Interativa-TI/pharmusmc-api.git",
		"ssh://git@github-trabalho/Interativa-TI/pharmusmc-api.git",
	} {
		got, err := parseGitHubRepo(raw, aliasResolver)
		if err != nil {
			t.Fatalf("parseGitHubRepo(%q) unexpected error: %v", raw, err)
		}
		want := RepoRef{Owner: "Interativa-TI", Repo: "pharmusmc-api"}
		if got != want {
			t.Fatalf("parseGitHubRepo(%q) = %+v, want %+v", raw, got, want)
		}
	}
	if _, err := parseGitHubRepo("gitlab-corp:org/repo.git", aliasResolver); err == nil {
		t.Fatalf("expected non-github SSH alias to be rejected")
	}
	for _, rejected := range []string{
		"https://github-trabalho/org/repo.git",
		"http://github-trabalho/org/repo.git",
		"git://github-trabalho/org/repo.git",
	} {
		if _, err := parseGitHubRepo(rejected, aliasResolver); err == nil {
			t.Fatalf("expected SSH alias NOT to apply to %q", rejected)
		}
	}
}

func TestListIssuesFiltersPullRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-pat" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"number":     10,
				"title":      "Real bug",
				"state":      "open",
				"labels":     []map[string]string{{"name": "bug"}},
				"assignees":  []map[string]string{{"login": "tiago"}},
				"comments":   3,
				"html_url":   "https://github.com/org/repo/issues/10",
				"updated_at": "2026-12-22T10:00:00Z",
			},
			{
				"number":       11,
				"title":        "A pull request",
				"state":        "open",
				"html_url":     "https://github.com/org/repo/pull/11",
				"updated_at":   "2026-12-22T10:00:00Z",
				"pull_request": map[string]string{"url": "https://api.github.com/repos/org/repo/pulls/11"},
			},
		})
	}))
	defer srv.Close()

	client := newTestClient(srv)
	issues, err := client.ListIssues(context.Background(), "secret-pat", RepoRef{Owner: "org", Repo: "repo"})
	if err != nil {
		t.Fatalf("ListIssues: %v", err)
	}
	if len(issues) != 1 || issues[0].Number != 10 {
		t.Fatalf("expected only issue #10 (PR filtered out), got %+v", issues)
	}
	if issues[0].CommentsCount != 3 {
		t.Fatalf("expected comments_count=3, got %d", issues[0].CommentsCount)
	}
}

func TestGetIssueDetail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-pat" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/org/repo/issues/42":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"number":     42,
				"title":      "Erro ao salvar",
				"state":      "open",
				"body":       "Passos para reproduzir\n\n- Abrir tela",
				"user":       map[string]string{"login": "maria"},
				"labels":     []map[string]string{{"name": "bug"}},
				"assignees":  []map[string]string{{"login": "tiago"}},
				"html_url":   "https://github.com/org/repo/issues/42",
				"created_at": "2026-12-20T09:00:00Z",
				"updated_at": "2026-12-22T10:00:00Z",
			})
		case "/repos/org/repo/issues/42/comments":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"id":         101,
					"user":       map[string]string{"login": "joao"},
					"body":       "Já estou investigando.",
					"html_url":   "https://github.com/org/repo/issues/42#issuecomment-101",
					"created_at": "2026-12-21T11:00:00Z",
					"updated_at": "2026-12-21T11:00:00Z",
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := newTestClient(srv)
	detail, err := client.GetIssueDetail(context.Background(), "secret-pat", RepoRef{Owner: "org", Repo: "repo"}, 42)
	if err != nil {
		t.Fatalf("GetIssueDetail: %v", err)
	}
	if detail.Number != 42 || detail.Author != "maria" || detail.Body == "" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	if len(detail.Comments) != 1 || detail.Comments[0].Author != "joao" {
		t.Fatalf("unexpected comments: %+v", detail.Comments)
	}
	if _, err := client.GetIssueDetail(context.Background(), "secret-pat", RepoRef{Owner: "org", Repo: "repo"}, 0); err == nil {
		t.Fatalf("expected error for invalid issue number")
	}
}

func TestListUserReposAndBranches(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-pat" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/user/repos":
			if r.URL.Query().Get("page") == "2" {
				_ = json.NewEncoder(w).Encode([]map[string]any{
					{
						"id":             2,
						"name":           "consultapbm-app",
						"full_name":      "org/consultapbm-app",
						"private":        false,
						"archived":       false,
						"default_branch": "develop",
						"ssh_url":        "git@github.com:org/consultapbm-app.git",
						"clone_url":      "https://github.com/org/consultapbm-app.git",
						"owner":          map[string]string{"login": "org"},
					},
					{
						"id":             3,
						"name":           "legacy-archived",
						"full_name":      "org/legacy-archived",
						"private":        true,
						"archived":       true,
						"default_branch": "main",
						"owner":          map[string]string{"login": "org"},
					},
				})
				return
			}
			w.Header().Set("Link", `<`+srv.URL+`/user/repos?page=2>; rel="next"`)
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"id":             1,
					"name":           "consultapbm-api",
					"full_name":      "org/consultapbm-api",
					"private":        true,
					"archived":       false,
					"default_branch": "main",
					"ssh_url":        "git@github.com:org/consultapbm-api.git",
					"clone_url":      "https://github.com/org/consultapbm-api.git",
					"owner":          map[string]string{"login": "org"},
				},
			})
		case "/repos/org/consultapbm-api/branches":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"name": "main"},
				{"name": "develop"},
				{"name": "main"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := newTestClient(srv)
	repos, err := client.ListUserRepos(context.Background(), "secret-pat")
	if err != nil {
		t.Fatalf("ListUserRepos: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("expected 2 non-archived repos across 2 pages, got %+v", repos)
	}
	if repos[0].FullName != "org/consultapbm-api" || !repos[0].Private || repos[1].DefaultBranch != "develop" {
		t.Fatalf("unexpected repos: %+v", repos)
	}

	branches, err := client.ListRepoBranches(context.Background(), "secret-pat", RepoRef{Owner: "org", Repo: "consultapbm-api"})
	if err != nil {
		t.Fatalf("ListRepoBranches: %v", err)
	}
	if len(branches) != 2 || branches[0] != "main" || branches[1] != "develop" {
		t.Fatalf("unexpected deduplicated branches: %+v", branches)
	}
}

func TestSSHAliasesDetection(t *testing.T) {
	resolver := func(alias string) string {
		if alias == "github-trabalho" {
			return "github.com"
		}
		if alias == "gitlab-corp" {
			return "gitlab.com"
		}
		return ""
	}
	if got := extractSSHHostAlias("github-trabalho:Interativa-TI/rm-issues.git", resolver); got != "github-trabalho" {
		t.Fatalf("expected github-trabalho, got %q", got)
	}
	if got := extractSSHHostAlias("ssh://git@github-trabalho/Interativa-TI/rm-issues.git", resolver); got != "github-trabalho" {
		t.Fatalf("expected github-trabalho for ssh://, got %q", got)
	}
	if got := extractSSHHostAlias("https://github.com/org/repo.git", resolver); got != "" {
		t.Fatalf("expected empty alias for https, got %q", got)
	}
	if got := extractSSHHostAlias("gitlab-corp:org/repo.git", resolver); got != "" {
		t.Fatalf("expected empty alias for non-github host, got %q", got)
	}

	cfg := filepath.Join(t.TempDir(), "config")
	content := "# comment\nHost *\n  AddKeysToAgent yes\nHost github-trabalho\n  HostName github.com\nHost gitlab-corp\n  HostName gitlab.com\nHost github-trabalho\n"
	if err := os.WriteFile(cfg, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	aliases := listGitHubSSHAliasesFromFile(cfg, resolver)
	if len(aliases) != 2 || aliases[0] != "github.com" || aliases[1] != "github-trabalho" {
		t.Fatalf("unexpected aliases: %#v", aliases)
	}
}
