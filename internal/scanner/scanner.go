package scanner

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gitprot/internal/model"
)

const defaultMaxDepth = 3

var skippedDirs = map[string]struct{}{
	"node_modules": {},
	"vendor":       {},
	"dist":         {},
	"build":        {},
	"target":       {},
	".cache":       {},
	"__pycache__":  {},
	"venv":         {},
	".venv":        {},
}

var knownRoles = map[string]string{
	"api":      "API",
	"app":      "App",
	"admin":    "Admin",
	"agent":    "Agent",
	"issues":   "Issues",
	"worker":   "Worker",
	"web":      "Web",
	"cli":      "CLI",
	"docs":     "Docs",
	"server":   "Server",
	"service":  "Service",
	"mobile":   "Mobile",
	"backend":  "Backend",
	"frontend": "Frontend",
	"cadadm":   "Admin",
	"cadapi":   "API",
}

// CheckGit verifies that the git binary is available on PATH and returns its version string.
func CheckGit() (bool, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "--version")
	out, err := cmd.Output()
	if err != nil {
		return false, ""
	}
	return true, strings.TrimSpace(string(out))
}

// Scan finds Git repositories under rootPath (up to maxDepth), reads remote.origin.url & current branch,
// and suggests group names & role labels based on naming prefixes/suffixes.
func Scan(rootPath string, existingPaths map[string]struct{}) (model.ScanResult, error) {
	start := time.Now()
	cleanRoot := filepath.Clean(strings.TrimSpace(rootPath))
	if cleanRoot == "" || cleanRoot == "." {
		return model.ScanResult{}, fmt.Errorf("pasta raiz não informada")
	}

	info, err := os.Stat(cleanRoot)
	if err != nil {
		return model.ScanResult{}, fmt.Errorf("acessar pasta raiz: %w", err)
	}
	if !info.IsDir() {
		return model.ScanResult{}, fmt.Errorf("caminho informado não é um diretório: %s", cleanRoot)
	}

	result := model.ScanResult{
		RootPath: cleanRoot,
		Repos:    make([]model.ScannedRepo, 0),
	}

	err = filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s: %v", path, walkErr))
			return nil
		}
		if !d.IsDir() {
			return nil
		}

		name := d.Name()
		if path != cleanRoot {
			if _, skip := skippedDirs[name]; skip {
				return filepath.SkipDir
			}
			if strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
		}

		rel, relErr := filepath.Rel(cleanRoot, path)
		if relErr != nil {
			return nil
		}
		depth := 0
		if rel != "." {
			depth = strings.Count(rel, string(filepath.Separator)) + 1
		}

		// Support both .git directory and .git file (worktrees/submodules).
		if _, statErr := os.Stat(filepath.Join(path, ".git")); statErr == nil {
			cleanPath := filepath.Clean(path)
			_, already := existingPaths[cleanPath]
			repo := model.ScannedRepo{
				Name:              filepath.Base(cleanPath),
				LocalPath:         cleanPath,
				RemoteURL:         SanitizeRemoteURL(gitOutput(cleanPath, "config", "--get", "remote.origin.url")),
				CurrentBranch:     detectBranch(cleanPath),
				SuggestedRole:     SuggestRole(filepath.Base(cleanPath)),
				AlreadyRegistered: already,
			}
			result.Repos = append(result.Repos, repo)
			// Avoid recursing inside a discovered repository.
			return filepath.SkipDir
		}

		if depth >= defaultMaxDepth {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return result, fmt.Errorf("escanear diretório: %w", err)
	}

	applyGroupSuggestions(result.Repos)

	sort.Slice(result.Repos, func(i, j int) bool {
		gi := strings.ToLower(result.Repos[i].SuggestedGroup)
		gj := strings.ToLower(result.Repos[j].SuggestedGroup)
		if gi != gj {
			return gi < gj
		}
		return strings.ToLower(result.Repos[i].Name) < strings.ToLower(result.Repos[j].Name)
	})

	result.DurationMs = time.Since(start).Milliseconds()
	return result, nil
}

var (
	scpPassRegex = regexp.MustCompile(`^([^:@/\s]+):[^@/\s]+@([A-Za-z0-9._-]+:.*)$`)
	scpSafeRegex = regexp.MustCompile(`^[^:@/\s]+@[A-Za-z0-9._-]+:[^\s]+$`)
)

// SanitizeRemoteURL strips embedded credentials (tokens/passwords) from HTTP(S), git, or SSH remote URLs.
func SanitizeRemoteURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if m := scpPassRegex.FindStringSubmatch(trimmed); len(m) == 3 {
		return m[1] + "@" + m[2]
	}
	if scpSafeRegex.MatchString(trimmed) {
		return trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	if u.Scheme == "" || u.User == nil {
		return trimmed
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "git":
		u.User = nil
		return u.String()
	case "ssh":
		if _, hasPass := u.User.Password(); hasPass {
			u.User = url.User(u.User.Username())
			return u.String()
		}
	}
	return trimmed
}

func gitOutput(repoPath string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	fullArgs := make([]string, 0, len(args)+2)
	fullArgs = append(fullArgs, "-C", repoPath)
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return ""
	}
	return strings.TrimSpace(stdout.String())
}

func detectBranch(repoPath string) string {
	branch := gitOutput(repoPath, "symbolic-ref", "--short", "HEAD")
	if branch != "" {
		return branch
	}
	branch = gitOutput(repoPath, "rev-parse", "--abbrev-ref", "HEAD")
	if branch == "HEAD" {
		short := gitOutput(repoPath, "rev-parse", "--short", "HEAD")
		if short != "" {
			return "detached@" + short
		}
	}
	return branch
}

type tokenizedName struct {
	raw    string
	tokens []string // original casing
	lower  []string
	seps   []string // separator preceding token[i] (for i >= 1)
}

func tokenize(name string) tokenizedName {
	t := tokenizedName{raw: name}
	var cur strings.Builder
	pendingSep := ""
	for _, r := range name {
		if r == '-' || r == '_' {
			if cur.Len() > 0 {
				tok := cur.String()
				if len(t.tokens) > 0 {
					t.seps = append(t.seps, pendingSep)
				}
				t.tokens = append(t.tokens, tok)
				t.lower = append(t.lower, strings.ToLower(tok))
				cur.Reset()
			}
			pendingSep = string(r)
			continue
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		tok := cur.String()
		if len(t.tokens) > 0 {
			t.seps = append(t.seps, pendingSep)
		}
		t.tokens = append(t.tokens, tok)
		t.lower = append(t.lower, strings.ToLower(tok))
	}
	if len(t.tokens) == 0 {
		t.tokens = []string{name}
		t.lower = []string{strings.ToLower(name)}
	}
	return t
}

// SuggestRole guesses a human-readable role label from repo name suffixes.
func SuggestRole(name string) string {
	tok := tokenize(name)
	for i := len(tok.lower) - 1; i >= 0; i-- {
		if role, ok := knownRoles[tok.lower[i]]; ok {
			return role
		}
	}
	return ""
}

// SuggestGroups computes prefix-based group names for a slice of repository names.
func SuggestGroups(names []string) []string {
	suggestions := make([]string, len(names))
	if len(names) == 0 {
		return suggestions
	}

	parsed := make([]tokenizedName, len(names))
	buckets := make(map[string][]int)

	for i, name := range names {
		tok := tokenize(name)
		parsed[i] = tok
		key := tok.lower[0]
		buckets[key] = append(buckets[key], i)
	}

	for _, idxs := range buckets {
		if len(idxs) == 1 {
			idx := idxs[0]
			suggestions[idx] = parsed[idx].tokens[0]
			continue
		}

		// Extend to the longest common token prefix across all repos sharing the first token.
		first := parsed[idxs[0]]
		commonLen := len(first.lower)
		for _, idx := range idxs[1:] {
			cur := parsed[idx]
			limit := commonLen
			if len(cur.lower) < limit {
				limit = len(cur.lower)
			}
			matched := 0
			for matched < limit && first.lower[matched] == cur.lower[matched] {
				matched++
			}
			commonLen = matched
		}
		if commonLen < 1 {
			commonLen = 1
		}

		var nameBuf strings.Builder
		for t := 0; t < commonLen; t++ {
			if t > 0 {
				nameBuf.WriteString(first.seps[t-1])
			}
			nameBuf.WriteString(first.tokens[t])
		}
		groupName := nameBuf.String()
		for _, idx := range idxs {
			suggestions[idx] = groupName
		}
	}
	return suggestions
}

func applyGroupSuggestions(repos []model.ScannedRepo) {
	if len(repos) == 0 {
		return
	}
	names := make([]string, len(repos))
	for i, r := range repos {
		names[i] = r.Name
	}
	groups := SuggestGroups(names)
	for i := range repos {
		repos[i].SuggestedGroup = groups[i]
	}
}
