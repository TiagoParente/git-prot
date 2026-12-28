package gitops

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gitprot/internal/model"
)

const (
	defaultCloneTimeout     = 3 * time.Minute
	defaultCloneConcurrency = 3
)

var (
	safeGitHubIdentRegex = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	safeSSHHostRegex     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// ValidateDestRoot verifies that the destination directory exists, is a directory, and returns its resolved clean path.
func ValidateDestRoot(destRoot string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(destRoot))
	if clean == "" || clean == "." || !filepath.IsAbs(clean) {
		return "", fmt.Errorf("pasta de destino deve ser um caminho absoluto")
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", fmt.Errorf("pasta de destino inacessível: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("pasta de destino inacessível: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("pasta de destino não é um diretório: %s", resolved)
	}
	return filepath.Clean(resolved), nil
}

// ValidateGitHubIdent strictly validates a GitHub owner or repository name for safe URL and filesystem path usage.
func ValidateGitHubIdent(s string) error {
	if s == "" || s == "." || s == ".." || strings.EqualFold(s, ".git") || len(s) > 100 || strings.HasPrefix(s, "-") {
		return fmt.Errorf("identificador GitHub inválido: %q", s)
	}
	if strings.ContainsAny(s, `/\`) || !safeGitHubIdentRegex.MatchString(s) {
		return fmt.Errorf("identificador GitHub inválido: %q", s)
	}
	return nil
}

// ValidateBranchName rejects flag injection, control chars, traversal sequences, and invalid Git ref characters.
func ValidateBranchName(branch string) error {
	b := strings.TrimSpace(branch)
	if b == "" {
		return nil
	}
	if len(b) > 255 {
		return fmt.Errorf("nome de branch muito longo")
	}
	if strings.HasPrefix(b, "-") || strings.HasPrefix(b, "/") || strings.HasSuffix(b, "/") ||
		strings.HasSuffix(b, ".") || strings.HasSuffix(b, ".lock") {
		return fmt.Errorf("nome de branch inválido: %q", b)
	}
	if strings.Contains(b, "..") || strings.Contains(b, "//") || strings.Contains(b, "@{") {
		return fmt.Errorf("nome de branch inválido: %q", b)
	}
	for _, r := range b {
		if r <= 0x20 || r == 0x7f || strings.ContainsRune(`~^:?*[\`, r) {
			return fmt.Errorf("nome de branch contém caracteres inválidos: %q", b)
		}
	}
	return nil
}

// SafeCloneDestPath validates repoName and guarantees the target path sits strictly inside resolvedRoot.
func SafeCloneDestPath(resolvedRoot, repoName string) (string, error) {
	if err := ValidateGitHubIdent(repoName); err != nil {
		return "", fmt.Errorf("nome de pasta inválido: %w", err)
	}
	dest := filepath.Join(resolvedRoot, repoName)
	rel, err := filepath.Rel(resolvedRoot, dest)
	if err != nil || rel != repoName || rel == "." || rel == ".." {
		return "", fmt.Errorf("caminho de destino fora da pasta raiz")
	}
	return dest, nil
}

// BuildGitHubCloneURL constructs a strict GitHub SSH or HTTPS URL without embedded credentials.
func BuildGitHubCloneURL(owner, name, protocol string) (string, error) {
	return BuildGitHubCloneURLWithHost(owner, name, protocol, "github.com")
}

// BuildGitHubCloneURLWithHost constructs a strict GitHub clone URL allowing a validated SSH Host alias
// (e.g. "github-trabalho" from ~/.ssh/config) when protocol is "ssh".
func BuildGitHubCloneURLWithHost(owner, name, protocol, sshHost string) (string, error) {
	if err := ValidateGitHubIdent(owner); err != nil {
		return "", err
	}
	if err := ValidateGitHubIdent(name); err != nil {
		return "", err
	}
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "", "ssh":
		host := strings.TrimSpace(sshHost)
		if host == "" {
			host = "github.com"
		}
		if !safeSSHHostRegex.MatchString(host) {
			return "", fmt.Errorf("alias SSH inválido: %q", host)
		}
		return fmt.Sprintf("git@%s:%s/%s.git", host, owner, name), nil
	case "https":
		return fmt.Sprintf("https://github.com/%s/%s.git", owner, name), nil
	default:
		return "", fmt.Errorf("protocolo de clone inválido: %s", protocol)
	}
}

func buildCloneEnv(protocol, pat string) []string {
	base := os.Environ()
	env := make([]string, 0, len(base)+6)
	for _, kv := range base {
		key, _, _ := strings.Cut(kv, "=")
		switch {
		case key == "GIT_TERMINAL_PROMPT",
			key == "LC_ALL",
			key == "GIT_CONFIG_COUNT",
			key == "GIT_CONFIG_PARAMETERS",
			key == "GIT_CONFIG_GLOBAL",
			key == "GIT_CONFIG_SYSTEM",
			key == "GIT_CURL_VERBOSE",
			key == "GIT_ASKPASS",
			strings.HasPrefix(key, "GIT_TRACE"),
			strings.HasPrefix(key, "GIT_CONFIG_KEY_"),
			strings.HasPrefix(key, "GIT_CONFIG_VALUE_"):
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	if strings.EqualFold(protocol, "https") && strings.TrimSpace(pat) != "" {
		// Pass PAT strictly in-process env scoped to https://github.com/ (never in URL, argv, or .git/config).
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + strings.TrimSpace(pat)))
		env = append(env,
			"GIT_CONFIG_COUNT=1",
			"GIT_CONFIG_KEY_0=http.https://github.com/.extraheader",
			"GIT_CONFIG_VALUE_0=AUTHORIZATION: basic "+basic,
		)
	}
	return env
}

func inspectExistingDest(destPath string) (exists bool, isGitRepo bool, err error) {
	info, statErr := os.Lstat(destPath)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return false, false, nil
		}
		return false, false, statErr
	}
	if !info.IsDir() {
		return true, false, nil
	}
	if _, gitErr := os.Stat(filepath.Join(destPath, ".git")); gitErr == nil {
		return true, true, nil
	}
	return true, false, nil
}

func cloneWithURL(ctx context.Context, cloneURL, destPath, branch, protocol, pat string) error {
	if err := ValidateBranchName(branch); err != nil {
		return err
	}
	args := []string{"clone"}
	cleanBranch := strings.TrimSpace(branch)
	if cleanBranch != "" {
		args = append(args, "--branch", cleanBranch)
	}
	args = append(args, "--", cloneURL, destPath)

	cloneCtx, cancel := context.WithTimeout(ctx, defaultCloneTimeout)
	defer cancel()

	cmd := exec.CommandContext(cloneCtx, "git", args...)
	cmd.Env = buildCloneEnv(protocol, pat)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = err.Error()
		}
		return fmt.Errorf("%s", truncateError(errMsg, 320))
	}
	return nil
}

// GetRemoteOriginURL reads origin remote URL from an existing local Git repository without touching the network.
func GetRemoteOriginURL(ctx context.Context, repoPath string) string {
	c, cancel := context.WithTimeout(ctx, defaultStatusTimeout)
	defer cancel()
	out, err := runGit(c, repoPath, "config", "--get", "remote.origin.url")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// CloneRequest holds validated parameters for batch cloning GitHub repositories.
type CloneRequest struct {
	RunID             string
	DestRoot          string
	Protocol          string
	SSHHost           string
	HTTPSPAT          string
	Items             []model.CloneRepoInput
	Concurrency       int
	MatchExistingRepo func(localPath, owner, name string) bool
	OnProgress        func(model.CloneProgressEvent)
}

// CloneRepositories clones a batch of GitHub repositories safely in parallel without overwriting existing folders.
func CloneRepositories(ctx context.Context, req CloneRequest) ([]model.CloneRepoResult, error) {
	resolvedRoot, err := ValidateDestRoot(req.DestRoot)
	if err != nil {
		return nil, err
	}
	if len(req.Items) == 0 {
		return []model.CloneRepoResult{}, nil
	}
	proto := strings.ToLower(strings.TrimSpace(req.Protocol))
	if proto == "" {
		proto = "ssh"
	}
	if proto != "ssh" && proto != "https" {
		return nil, fmt.Errorf("protocolo de clone inválido (use ssh ou https)")
	}
	concurrency := req.Concurrency
	if concurrency <= 0 {
		concurrency = defaultCloneConcurrency
	}
	if concurrency > len(req.Items) {
		concurrency = len(req.Items)
	}

	results := make([]model.CloneRepoResult, len(req.Items))
	emit := func(ev model.CloneProgressEvent) {
		if req.OnProgress != nil {
			req.OnProgress(ev)
		}
	}

	// Pre-claim destination paths in input order so duplicate detection is deterministic across workers.
	type preparedCloneJob struct {
		idx      int
		owner    string
		name     string
		branch   string
		fullName string
		cloneURL string
		destPath string
	}
	jobs := make(chan preparedCloneJob, len(req.Items))
	claimedDest := make(map[string]struct{}, len(req.Items))
	for i, item := range req.Items {
		owner := strings.TrimSpace(item.Owner)
		name := strings.TrimSpace(item.Name)
		branch := strings.TrimSpace(item.Branch)
		if branch == "" {
			branch = strings.TrimSpace(item.DefaultBranch)
		}
		fullName := owner + "/" + name
		res := model.CloneRepoResult{
			FullName: fullName,
			Name:     name,
			Branch:   branch,
		}

		cloneURL, urlErr := BuildGitHubCloneURLWithHost(owner, name, proto, req.SSHHost)
		if urlErr != nil {
			res.Status = "error"
			res.Error = urlErr.Error()
			results[i] = res
			emit(model.CloneProgressEvent{
				RunID: req.RunID, FullName: fullName, Name: name, Branch: branch,
				Status: res.Status, Error: res.Error,
			})
			continue
		}

		destPath, pathErr := SafeCloneDestPath(resolvedRoot, name)
		if pathErr != nil {
			res.Status = "error"
			res.Error = pathErr.Error()
			results[i] = res
			emit(model.CloneProgressEvent{
				RunID: req.RunID, FullName: fullName, Name: name, Branch: branch,
				Status: res.Status, Error: res.Error,
			})
			continue
		}

		destKey := filepath.Clean(destPath)
		if _, duplicate := claimedDest[destKey]; duplicate {
			res.Status = "error"
			res.Error = "pasta de destino duplicada neste lote"
			results[i] = res
			emit(model.CloneProgressEvent{
				RunID: req.RunID, FullName: fullName, Name: name, Branch: branch,
				Status: res.Status, Error: res.Error,
			})
			continue
		}
		claimedDest[destKey] = struct{}{}

		jobs <- preparedCloneJob{
			idx:      i,
			owner:    owner,
			name:     name,
			branch:   branch,
			fullName: fullName,
			cloneURL: cloneURL,
			destPath: destPath,
		}
	}
	close(jobs)

	var wg sync.WaitGroup
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				idx := job.idx
				owner := job.owner
				name := job.name
				branch := job.branch
				fullName := job.fullName
				cloneURL := job.cloneURL
				destPath := job.destPath
				res := model.CloneRepoResult{
					FullName: fullName,
					Name:     name,
					Branch:   branch,
				}

				if err := ctx.Err(); err != nil {
					res.Status = "skipped"
					res.Error = "operação cancelada"
					results[idx] = res
					emit(model.CloneProgressEvent{
						RunID: req.RunID, FullName: fullName, Name: name, Branch: branch,
						Status: res.Status, Error: res.Error,
					})
					continue
				}

				if branchErr := ValidateBranchName(branch); branchErr != nil {
					res.Status = "error"
					res.Error = branchErr.Error()
					results[idx] = res
					emit(model.CloneProgressEvent{
						RunID: req.RunID, FullName: fullName, Name: name, Branch: branch,
						Status: res.Status, Error: res.Error,
					})
					continue
				}

				exists, isGit, checkErr := inspectExistingDest(destPath)
				if checkErr != nil {
					res.Status = "error"
					res.Error = truncateError(checkErr.Error(), 240)
					results[idx] = res
					emit(model.CloneProgressEvent{
						RunID: req.RunID, FullName: fullName, Name: name, Branch: branch,
						Status: res.Status, Error: res.Error,
					})
					continue
				}
				if exists {
					if isGit {
						if req.MatchExistingRepo != nil && !req.MatchExistingRepo(destPath, owner, name) {
							res.Status = "error"
							res.Error = "pasta já existe com outro repositório Git"
						} else {
							res.Status = "imported"
							res.LocalPath = destPath
						}
					} else {
						res.Status = "error"
						res.Error = "pasta já existe e não é um repositório Git"
					}
					results[idx] = res
					emit(model.CloneProgressEvent{
						RunID: req.RunID, FullName: fullName, Name: name, Branch: branch,
						Status: res.Status, LocalPath: res.LocalPath, Error: res.Error,
					})
					continue
				}

				emit(model.CloneProgressEvent{
					RunID: req.RunID, FullName: fullName, Name: name, Branch: branch,
					Status: "cloning",
				})

				if cloneErr := cloneWithURL(ctx, cloneURL, destPath, branch, proto, req.HTTPSPAT); cloneErr != nil {
					res.Status = "error"
					res.Error = cloneErr.Error()
				} else {
					res.Status = "cloned"
					res.LocalPath = destPath
				}
				results[idx] = res
				emit(model.CloneProgressEvent{
					RunID: req.RunID, FullName: fullName, Name: name, Branch: branch,
					Status: res.Status, LocalPath: res.LocalPath, Error: res.Error,
				})
			}
		}()
	}
	wg.Wait()
	return results, nil
}
