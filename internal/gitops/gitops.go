package gitops

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"gitprot/internal/model"
)

const (
	defaultStatusTimeout = 5 * time.Second
	defaultFetchTimeout  = 25 * time.Second
	defaultConcurrency   = 4
	maxPendingFiles      = 200
)

// LocalStatus summarizes branch, ahead/behind counts, and pending file changes.
type LocalStatus struct {
	CurrentBranch string
	AheadCount    int
	BehindCount   int
	DirtyCount    int
}

var (
	urlUserinfoRegex = regexp.MustCompile(`(?i)\b((?:https?|ssh|git)://)[^/\s]+@`)
	ghTokenRegex     = regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr|github_pat)_[A-Za-z0-9_]{8,}\b`)
	authHeaderRegex  = regexp.MustCompile(`(?i)(authorization:\s*(?:basic|bearer|token)\s+)\S+`)
)

// RedactSecrets masks embedded URL credentials, Authorization headers, and GitHub token patterns in command output/errors.
func RedactSecrets(msg string) string {
	redacted := urlUserinfoRegex.ReplaceAllString(msg, "${1}***@")
	redacted = authHeaderRegex.ReplaceAllString(redacted, "${1}***")
	return ghTokenRegex.ReplaceAllString(redacted, "***")
}

func runGit(ctx context.Context, repoPath string, args ...string) (string, error) {
	fullArgs := make([]string, 0, len(args)+2)
	fullArgs = append(fullArgs, "-C", repoPath)
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = err.Error()
		}
		return stdout.String(), fmt.Errorf("%s", RedactSecrets(errMsg))
	}
	return stdout.String(), nil
}

// ParseStatusPorcelainV2 parses output of `git status --porcelain=v2 --branch`.
func ParseStatusPorcelainV2(output string) LocalStatus {
	var st LocalStatus
	lines := strings.Split(output, "\n")
	for _, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "# branch.head ") {
			head := strings.TrimSpace(strings.TrimPrefix(line, "# branch.head "))
			if head == "(detached)" {
				st.CurrentBranch = "detached HEAD"
			} else {
				st.CurrentBranch = head
			}
			continue
		}
		if strings.HasPrefix(line, "# branch.ab ") {
			fields := strings.Fields(strings.TrimPrefix(line, "# branch.ab "))
			for _, f := range fields {
				if strings.HasPrefix(f, "+") {
					if n, err := strconv.Atoi(strings.TrimPrefix(f, "+")); err == nil {
						st.AheadCount = n
					}
				} else if strings.HasPrefix(f, "-") {
					if n, err := strconv.Atoi(strings.TrimPrefix(f, "-")); err == nil {
						st.BehindCount = n
					}
				}
			}
			continue
		}
		if strings.HasPrefix(line, "# ") {
			continue
		}
		// Any non-header line (1, 2, u, ?) represents a pending change in the working tree or index.
		st.DirtyCount++
	}
	return st
}

// GetLocalStatus reads branch, ahead/behind, and pending changes offline without touching the network.
func GetLocalStatus(ctx context.Context, repoPath string) (LocalStatus, error) {
	c, cancel := context.WithTimeout(ctx, defaultStatusTimeout)
	defer cancel()

	out, err := runGit(c, repoPath, "status", "--porcelain=v2", "--branch")
	if err != nil {
		return LocalStatus{}, err
	}
	st := ParseStatusPorcelainV2(out)
	if st.CurrentBranch == "detached HEAD" {
		if short, err2 := runGit(c, repoPath, "rev-parse", "--short", "HEAD"); err2 == nil {
			s := strings.TrimSpace(short)
			if s != "" {
				st.CurrentBranch = "detached@" + s
			}
		}
	}
	return st, nil
}

func classifyXY(xy string) (status, code string, staged, unstaged bool) {
	if len(xy) >= 2 {
		x, y := xy[0], xy[1]
		staged = x != '.'
		unstaged = y != '.'
		switch {
		case x == 'R' || y == 'R':
			return "renamed", "R", staged, unstaged
		case x == 'C' || y == 'C':
			return "copied", "C", staged, unstaged
		case x == 'A' || y == 'A':
			return "added", "A", staged, unstaged
		case x == 'D' || y == 'D':
			return "deleted", "D", staged, unstaged
		case x == 'T' || y == 'T':
			return "modified", "T", staged, unstaged
		default:
			return "modified", "M", staged, unstaged
		}
	}
	return "modified", "M", false, true
}

// ParsePendingFilesZ parses NUL-delimited output of `git status --porcelain=v2 -z`.
func ParsePendingFilesZ(output string) model.PendingFilesResult {
	res := model.PendingFilesResult{
		Files: []model.PendingFile{},
	}
	tokens := strings.Split(output, "\x00")
	for i := 0; i < len(tokens); i++ {
		entry := tokens[i]
		if entry == "" || strings.HasPrefix(entry, "# ") || strings.HasPrefix(entry, "! ") {
			continue
		}

		var item model.PendingFile
		switch {
		case strings.HasPrefix(entry, "1 "):
			parts := strings.SplitN(entry, " ", 9)
			if len(parts) < 9 {
				continue
			}
			item.Status, item.Code, item.Staged, item.Unstaged = classifyXY(parts[1])
			item.Path = parts[8]
		case strings.HasPrefix(entry, "2 "):
			parts := strings.SplitN(entry, " ", 10)
			if len(parts) < 10 {
				continue
			}
			item.Status, item.Code, item.Staged, item.Unstaged = classifyXY(parts[1])
			item.Path = parts[9]
			if i+1 < len(tokens) {
				item.OriginalPath = tokens[i+1]
				i++
			}
		case strings.HasPrefix(entry, "u "):
			parts := strings.SplitN(entry, " ", 11)
			if len(parts) < 11 {
				continue
			}
			item.Status = "conflicted"
			item.Code = "U"
			item.Unstaged = true
			item.Path = parts[10]
		case strings.HasPrefix(entry, "? "):
			item.Status = "untracked"
			item.Code = "?"
			item.Unstaged = true
			item.Path = strings.TrimPrefix(entry, "? ")
		default:
			continue
		}

		res.Total++
		if len(res.Files) < maxPendingFiles {
			res.Files = append(res.Files, item)
		} else {
			res.Truncated = true
		}
	}
	return res
}

// ListPendingFiles lists pending working-tree and index changes offline without touching the network.
func ListPendingFiles(ctx context.Context, repoPath string) (model.PendingFilesResult, error) {
	if !filepath.IsAbs(repoPath) {
		return model.PendingFilesResult{}, fmt.Errorf("caminho do repositório inválido")
	}
	c, cancel := context.WithTimeout(ctx, defaultStatusTimeout)
	defer cancel()

	out, err := runGit(c, repoPath, "status", "--porcelain=v2", "-z")
	if err != nil {
		return model.PendingFilesResult{}, err
	}
	return ParsePendingFilesZ(out), nil
}

// FetchAndRefresh runs `git fetch --all --prune` and then refreshes local Git status.
// If fetch fails, local status is still captured and the fetch error is returned inside RepoSyncStatus.Error.
func FetchAndRefresh(ctx context.Context, repo model.Repository) model.RepoSyncStatus {
	res := model.RepoSyncStatus{
		RepoID:        repo.ID,
		RepoName:      repo.Name,
		CurrentBranch: repo.CurrentBranch,
		AheadCount:    repo.AheadCount,
		BehindCount:   repo.BehindCount,
		DirtyCount:    repo.DirtyCount,
	}

	fetchCtx, cancel := context.WithTimeout(ctx, defaultFetchTimeout)
	_, fetchErr := runGit(fetchCtx, repo.LocalPath, "fetch", "--all", "--prune")
	cancel()

	local, localErr := GetLocalStatus(ctx, repo.LocalPath)
	if localErr == nil {
		res.CurrentBranch = local.CurrentBranch
		res.AheadCount = local.AheadCount
		res.BehindCount = local.BehindCount
		res.DirtyCount = local.DirtyCount
	}

	if fetchErr != nil {
		res.Error = truncateError(fetchErr.Error(), 320)
		return res
	}
	if localErr != nil {
		res.Error = truncateError(localErr.Error(), 320)
		return res
	}
	res.SyncedAt = time.Now().UTC().Format(time.RFC3339)
	return res
}

// SyncRepositories runs FetchAndRefresh across repos using a bounded worker pool.
func SyncRepositories(ctx context.Context, repos []model.Repository, concurrency int) []model.RepoSyncStatus {
	if len(repos) == 0 {
		return []model.RepoSyncStatus{}
	}
	if concurrency <= 0 {
		concurrency = defaultConcurrency
	}
	if concurrency > len(repos) {
		concurrency = len(repos)
	}

	results := make([]model.RepoSyncStatus, len(repos))
	jobs := make(chan int, len(repos))
	for i := range repos {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				results[idx] = FetchAndRefresh(ctx, repos[idx])
			}
		}()
	}
	wg.Wait()
	return results
}

func truncateError(msg string, max int) string {
	clean := RedactSecrets(strings.TrimSpace(strings.ReplaceAll(msg, "\n", " ")))
	if len(clean) <= max {
		return clean
	}
	return clean[:max] + "..."
}
