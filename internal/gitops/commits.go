package gitops

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gitprot/internal/model"
)

var issueRefRegex = regexp.MustCompile(`#(\d+)`)

// ExtractIssueRefs returns unique positive issue numbers referenced as #123 in text.
func ExtractIssueRefs(text string) []int {
	matches := issueRefRegex.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return []int{}
	}
	seen := make(map[int]struct{}, len(matches))
	refs := make([]int, 0, len(matches))
	for _, m := range matches {
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		refs = append(refs, n)
	}
	return refs
}

// ListRecentCommits reads recent commits using ASCII record/unit separators to avoid delimiter collisions.
func ListRecentCommits(ctx context.Context, repoPath string, limit int) ([]model.CommitInfo, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	out, err := runGit(c, repoPath, "log", "-n", strconv.Itoa(limit), "--pretty=format:%H%x1f%h%x1f%an%x1f%aI%x1f%s%x1e")
	if err != nil {
		// Empty repositories without commits return an error from git log.
		if strings.Contains(strings.ToLower(err.Error()), "does not have any commits") {
			return []model.CommitInfo{}, nil
		}
		return nil, fmt.Errorf("ler commits locais: %w", err)
	}

	records := strings.Split(out, "\x1e")
	commits := make([]model.CommitInfo, 0, len(records))
	for _, rec := range records {
		trimmed := strings.TrimSpace(rec)
		if trimmed == "" {
			continue
		}
		parts := strings.SplitN(trimmed, "\x1f", 5)
		if len(parts) < 5 {
			continue
		}
		subject := strings.TrimSpace(parts[4])
		commits = append(commits, model.CommitInfo{
			Hash:          parts[0],
			ShortHash:     parts[1],
			Author:        parts[2],
			Date:          parts[3],
			Subject:       subject,
			IssueRefs:     ExtractIssueRefs(subject),
			MatchedIssues: []model.CachedIssue{},
		})
	}
	return commits, nil
}
