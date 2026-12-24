package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	defaultBaseURL   = "https://api.github.com"
	maxPages         = 10
	maxResponseBytes = 10 << 20 // 10 MiB per page
)

var (
	scpRemoteRegex   = regexp.MustCompile(`^(?:[^@/\s]+@)?([A-Za-z0-9][A-Za-z0-9._-]*):([^/\s]+)/([^/\s]+?)(?:\.git)?$`)
	sshAliasRegex    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	nextLinkRegex    = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)
	githubIdentRegex = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// RepoRef identifies a GitHub repository by owner and name.
type RepoRef struct {
	Owner string
	Repo  string
}

// IssuePayload represents a normalized GitHub issue fetched from the REST API.
type IssuePayload struct {
	Number        int
	Title         string
	State         string
	Labels        []string
	Assignees     []string
	CommentsCount int
	HTMLURL       string
	UpdatedAt     string
}

// IssueCommentPayload represents a single comment on a GitHub issue.
type IssueCommentPayload struct {
	ID        int64
	Author    string
	Body      string
	HTMLURL   string
	CreatedAt string
	UpdatedAt string
}

// IssueDetailPayload represents the full content and comments of a GitHub issue.
type IssueDetailPayload struct {
	Number    int
	Title     string
	State     string
	Author    string
	Body      string
	Labels    []string
	Assignees []string
	HTMLURL   string
	CreatedAt string
	UpdatedAt string
	Comments  []IssueCommentPayload
}

// Client fetches issues read-only from the official GitHub REST API.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient constructs a GitHub API client pinned strictly to https://api.github.com.
func NewClient() *Client {
	return &Client{
		baseURL: defaultBaseURL,
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("excesso de redirecionamentos da API do GitHub")
				}
				u := req.URL
				if !strings.EqualFold(u.Scheme, "https") || !strings.EqualFold(u.Host, "api.github.com") || u.User != nil || u.Opaque != "" {
					return fmt.Errorf("redirecionamento fora de api.github.com bloqueado")
				}
				return nil
			},
		},
	}
}

func newTestClient(server *httptest.Server) *Client {
	return &Client{
		baseURL:    server.URL,
		httpClient: server.Client(),
	}
}

func isValidGitHubIdent(s string) bool {
	if s == "" || s == "." || s == ".." || strings.EqualFold(s, ".git") || strings.HasPrefix(s, "-") || len(s) > 100 {
		return false
	}
	return githubIdentRegex.MatchString(s)
}

// ValidateGitHubURL ensures an external issue URL is strictly https://github.com without userinfo or control chars.
func ValidateGitHubURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("URL vazia")
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("URL contém caracteres de controle inválidos")
		}
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("URL inválida")
	}
	if !strings.EqualFold(u.Scheme, "https") || u.Opaque != "" || u.User != nil || u.Host == "" {
		return "", fmt.Errorf("apenas links https:// sem credenciais são permitidos")
	}
	if !strings.EqualFold(u.Hostname(), "github.com") {
		return "", fmt.Errorf("apenas links do domínio github.com são permitidos")
	}
	return u.String(), nil
}

// resolveSSHHostname resolves an OpenSSH Host alias to its configured HostName via `ssh -G`.
func resolveSSHHostname(alias string) string {
	if !sshAliasRegex.MatchString(alias) {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ssh", "-G", "--", alias)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return ""
	}
	for _, line := range strings.Split(stdout.String(), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.EqualFold(fields[0], "hostname") {
			return strings.TrimSpace(fields[1])
		}
	}
	return ""
}

func isGitHubHost(host string, resolver func(string) string) bool {
	if strings.EqualFold(host, "github.com") {
		return true
	}
	if resolver != nil && sshAliasRegex.MatchString(host) {
		return strings.EqualFold(resolver(host), "github.com")
	}
	return false
}

// IsGitHubSSHHost reports whether host is "github.com" or an OpenSSH alias resolving to github.com.
func IsGitHubSSHHost(host string) bool {
	return isGitHubHost(strings.TrimSpace(host), resolveSSHHostname)
}

// ExtractSSHHostAlias returns the SSH host alias used by a GitHub remote URL (empty for HTTPS/git:// or invalid hosts).
func ExtractSSHHostAlias(remoteURL string) string {
	return extractSSHHostAlias(remoteURL, resolveSSHHostname)
}

func extractSSHHostAlias(remoteURL string, resolver func(string) string) string {
	raw := strings.TrimSpace(remoteURL)
	if raw == "" {
		return ""
	}
	if m := scpRemoteRegex.FindStringSubmatch(raw); len(m) == 4 && !strings.Contains(raw, "://") {
		host := m[1]
		if isGitHubHost(host, resolver) {
			if strings.EqualFold(host, "github.com") {
				return "github.com"
			}
			return host
		}
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "ssh") {
		return ""
	}
	host := u.Hostname()
	if isGitHubHost(host, resolver) {
		if strings.EqualFold(host, "github.com") {
			return "github.com"
		}
		return host
	}
	return ""
}

// ListGitHubSSHAliases returns "github.com" followed by any ~/.ssh/config Host aliases that resolve to github.com.
func ListGitHubSSHAliases() []string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return []string{"github.com"}
	}
	return listGitHubSSHAliasesFromFile(filepath.Join(home, ".ssh", "config"), resolveSSHHostname)
}

const (
	maxSSHConfigBytes = 256 << 10
	maxSSHAliases     = 32
)

func listGitHubSSHAliasesFromFile(configPath string, resolver func(string) string) []string {
	hosts := []string{"github.com"}
	seen := map[string]struct{}{"github.com": {}}

	f, err := os.Open(configPath)
	if err != nil {
		return hosts
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxSSHConfigBytes))
	if err != nil {
		return hosts
	}
	resolvedCache := make(map[string]string)
	cachedResolver := func(alias string) string {
		if resolver == nil {
			return ""
		}
		if v, ok := resolvedCache[alias]; ok {
			return v
		}
		v := resolver(alias)
		resolvedCache[alias] = v
		return v
	}
	evaluated := 0
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "host") {
			continue
		}
		for _, alias := range fields[1:] {
			if evaluated >= maxSSHAliases {
				return hosts
			}
			if strings.ContainsAny(alias, "*?!") || !sshAliasRegex.MatchString(alias) {
				continue
			}
			key := strings.ToLower(alias)
			if _, ok := seen[key]; ok {
				continue
			}
			evaluated++
			if isGitHubHost(alias, cachedResolver) {
				seen[key] = struct{}{}
				hosts = append(hosts, alias)
			}
		}
	}
	return hosts
}

// ParseGitHubRepo extracts and validates owner/repo from SSH (including ~/.ssh/config host aliases) or HTTPS GitHub remote URLs.
func ParseGitHubRepo(remoteURL string) (RepoRef, error) {
	return parseGitHubRepo(remoteURL, resolveSSHHostname)
}

func parseGitHubRepo(remoteURL string, resolver func(string) string) (RepoRef, error) {
	raw := strings.TrimSpace(remoteURL)
	if raw == "" {
		return RepoRef{}, fmt.Errorf("repositório sem remote origin")
	}

	// Check SCP-style SSH remotes first (e.g. git@github.com:org/repo.git or github-trabalho:org/repo.git).
	if m := scpRemoteRegex.FindStringSubmatch(raw); len(m) == 4 && !strings.Contains(raw, "://") {
		host, owner, repo := m[1], m[2], m[3]
		if !isGitHubHost(host, resolver) {
			return RepoRef{}, fmt.Errorf("remote não pertence ao github.com (%s)", host)
		}
		if !isValidGitHubIdent(owner) || !isValidGitHubIdent(repo) {
			return RepoRef{}, fmt.Errorf("owner/repo GitHub inválidos no remote")
		}
		return RepoRef{Owner: owner, Repo: repo}, nil
	}

	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return RepoRef{}, fmt.Errorf("URL remota inválida")
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "ssh", "git":
	default:
		return RepoRef{}, fmt.Errorf("esquema de remote não suportado (%s)", u.Scheme)
	}
	host := u.Hostname()
	var hostResolver func(string) string
	if scheme == "ssh" {
		// SSH config aliases apply only to ssh remotes.
		hostResolver = resolver
	}
	if !isGitHubHost(host, hostResolver) {
		return RepoRef{}, fmt.Errorf("remote não pertence ao github.com (%s)", host)
	}

	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return RepoRef{}, fmt.Errorf("caminho de repositório GitHub inválido")
	}
	owner := parts[0]
	repo := strings.TrimSuffix(parts[1], ".git")
	if !isValidGitHubIdent(owner) || !isValidGitHubIdent(repo) {
		return RepoRef{}, fmt.Errorf("owner/repo GitHub inválidos no remote")
	}
	return RepoRef{Owner: owner, Repo: repo}, nil
}

type apiIssue struct {
	Number      int              `json:"number"`
	Title       string           `json:"title"`
	State       string           `json:"state"`
	Labels      []apiLabel       `json:"labels"`
	Assignees   []apiUser        `json:"assignees"`
	Comments    int              `json:"comments"`
	HTMLURL     string           `json:"html_url"`
	UpdatedAt   string           `json:"updated_at"`
	PullRequest *json.RawMessage `json:"pull_request"`
}

type apiLabel struct {
	Name string `json:"name"`
}

type apiUser struct {
	Login string `json:"login"`
}

// ListIssues fetches all issues (excluding pull requests) for a GitHub repository.
func (c *Client) ListIssues(ctx context.Context, pat string, ref RepoRef) ([]IssuePayload, error) {
	token := strings.TrimSpace(pat)
	if token == "" {
		return nil, fmt.Errorf("PAT do GitHub não configurado para este workspace")
	}
	if !isValidGitHubIdent(ref.Owner) || !isValidGitHubIdent(ref.Repo) {
		return nil, fmt.Errorf("owner/repo GitHub inválidos")
	}

	baseParsed, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("base URL inválida")
	}

	nextURL := fmt.Sprintf(
		"%s/repos/%s/%s/issues?state=all&per_page=100&sort=updated&direction=desc",
		strings.TrimRight(c.baseURL, "/"),
		url.PathEscape(ref.Owner),
		url.PathEscape(ref.Repo),
	)

	issues := make([]IssuePayload, 0)
	for page := 0; page < maxPages && nextURL != ""; page++ {
		parsedNext, err := url.Parse(nextURL)
		if err != nil ||
			!strings.EqualFold(parsedNext.Host, baseParsed.Host) ||
			!strings.EqualFold(parsedNext.Scheme, baseParsed.Scheme) ||
			parsedNext.User != nil ||
			parsedNext.Opaque != "" {
			return nil, fmt.Errorf("link de paginação inesperado rejeitado por segurança")
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, nextURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", "gitProt-Desktop")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("falha de rede ao consultar GitHub: %w", err)
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			switch resp.StatusCode {
			case http.StatusUnauthorized:
				return nil, fmt.Errorf("PAT inválido ou expirado (401)")
			case http.StatusForbidden:
				return nil, fmt.Errorf("acesso negado ou limite de requisições atingido (403)")
			case http.StatusNotFound:
				return nil, fmt.Errorf("repositório %s/%s não encontrado ou sem permissão (404)", ref.Owner, ref.Repo)
			default:
				return nil, fmt.Errorf("API do GitHub retornou HTTP %d", resp.StatusCode)
			}
		}

		var batch []apiIssue
		decErr := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&batch)
		linkHeader := resp.Header.Get("Link")
		_ = resp.Body.Close()
		if decErr != nil {
			return nil, fmt.Errorf("erro ao decodificar resposta do GitHub: %w", decErr)
		}

		for _, item := range batch {
			// Skip Pull Requests returned by GitHub's /issues endpoint.
			if item.PullRequest != nil {
				continue
			}
			labels := make([]string, 0, len(item.Labels))
			for _, l := range item.Labels {
				if strings.TrimSpace(l.Name) != "" {
					labels = append(labels, l.Name)
				}
			}
			assignees := make([]string, 0, len(item.Assignees))
			for _, u := range item.Assignees {
				if strings.TrimSpace(u.Login) != "" {
					assignees = append(assignees, u.Login)
				}
			}
			safeURL := ""
			if validURL, err := ValidateGitHubURL(item.HTMLURL); err == nil {
				safeURL = validURL
			}
			commentsCount := item.Comments
			if commentsCount < 0 {
				commentsCount = 0
			}
			issues = append(issues, IssuePayload{
				Number:        item.Number,
				Title:         item.Title,
				State:         item.State,
				Labels:        labels,
				Assignees:     assignees,
				CommentsCount: commentsCount,
				HTMLURL:       safeURL,
				UpdatedAt:     item.UpdatedAt,
			})
		}

		if m := nextLinkRegex.FindStringSubmatch(linkHeader); len(m) == 2 {
			nextURL = m[1]
		} else {
			nextURL = ""
		}
	}

	return issues, nil
}

type apiIssueDetail struct {
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	State     string     `json:"state"`
	Body      string     `json:"body"`
	User      apiUser    `json:"user"`
	Labels    []apiLabel `json:"labels"`
	Assignees []apiUser  `json:"assignees"`
	HTMLURL   string     `json:"html_url"`
	CreatedAt string     `json:"created_at"`
	UpdatedAt string     `json:"updated_at"`
}

type apiIssueComment struct {
	ID        int64   `json:"id"`
	User      apiUser `json:"user"`
	Body      string  `json:"body"`
	HTMLURL   string  `json:"html_url"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

// GetIssueDetail fetches the full body and comments for a single GitHub issue on demand.
func (c *Client) GetIssueDetail(ctx context.Context, pat string, ref RepoRef, number int) (IssueDetailPayload, error) {
	token := strings.TrimSpace(pat)
	if token == "" {
		return IssueDetailPayload{}, fmt.Errorf("PAT do GitHub não configurado para este workspace")
	}
	if !isValidGitHubIdent(ref.Owner) || !isValidGitHubIdent(ref.Repo) {
		return IssueDetailPayload{}, fmt.Errorf("owner/repo GitHub inválidos")
	}
	if number <= 0 {
		return IssueDetailPayload{}, fmt.Errorf("número de issue inválido")
	}

	baseParsed, err := url.Parse(c.baseURL)
	if err != nil {
		return IssueDetailPayload{}, fmt.Errorf("base URL inválida")
	}

	base := strings.TrimRight(c.baseURL, "/")
	issueURL := fmt.Sprintf("%s/repos/%s/%s/issues/%d", base, url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), number)
	notFoundMsg := fmt.Sprintf("issue #%d não encontrada em %s/%s (404)", number, ref.Owner, ref.Repo)

	var raw apiIssueDetail
	if _, err := c.getPage(ctx, token, issueURL, baseParsed, notFoundMsg, &raw); err != nil {
		return IssueDetailPayload{}, err
	}

	labels := make([]string, 0, len(raw.Labels))
	for _, l := range raw.Labels {
		if name := strings.TrimSpace(l.Name); name != "" {
			labels = append(labels, name)
		}
	}
	assignees := make([]string, 0, len(raw.Assignees))
	for _, u := range raw.Assignees {
		if login := strings.TrimSpace(u.Login); login != "" {
			assignees = append(assignees, login)
		}
	}
	safeIssueURL := ""
	if validURL, err := ValidateGitHubURL(raw.HTMLURL); err == nil {
		safeIssueURL = validURL
	}

	detail := IssueDetailPayload{
		Number:    raw.Number,
		Title:     raw.Title,
		State:     raw.State,
		Author:    strings.TrimSpace(raw.User.Login),
		Body:      raw.Body,
		Labels:    labels,
		Assignees: assignees,
		HTMLURL:   safeIssueURL,
		CreatedAt: raw.CreatedAt,
		UpdatedAt: raw.UpdatedAt,
		Comments:  make([]IssueCommentPayload, 0),
	}

	nextURL := fmt.Sprintf("%s/repos/%s/%s/issues/%d/comments?per_page=100", base, url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), number)
	for page := 0; page < maxPages && nextURL != ""; page++ {
		var batch []apiIssueComment
		next, err := c.getPage(ctx, token, nextURL, baseParsed, notFoundMsg, &batch)
		if err != nil {
			return IssueDetailPayload{}, err
		}
		for _, cm := range batch {
			safeCommentURL := ""
			if validURL, err := ValidateGitHubURL(cm.HTMLURL); err == nil {
				safeCommentURL = validURL
			}
			detail.Comments = append(detail.Comments, IssueCommentPayload{
				ID:        cm.ID,
				Author:    strings.TrimSpace(cm.User.Login),
				Body:      cm.Body,
				HTMLURL:   safeCommentURL,
				CreatedAt: cm.CreatedAt,
				UpdatedAt: cm.UpdatedAt,
			})
		}
		nextURL = next
	}

	return detail, nil
}

// RepoPayload represents a normalized GitHub repository fetched from /user/repos.
type RepoPayload struct {
	ID            int64
	Owner         string
	Name          string
	FullName      string
	Private       bool
	DefaultBranch string
	SSHURL        string
	CloneURL      string
	Archived      bool
}

type apiRepo struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	FullName      string  `json:"full_name"`
	Private       bool    `json:"private"`
	Archived      bool    `json:"archived"`
	DefaultBranch string  `json:"default_branch"`
	SSHURL        string  `json:"ssh_url"`
	CloneURL      string  `json:"clone_url"`
	Owner         apiUser `json:"owner"`
}

type apiBranch struct {
	Name string `json:"name"`
}

func (c *Client) getPage(ctx context.Context, token, nextURL string, baseParsed *url.URL, notFoundMsg string, out any) (string, error) {
	parsedNext, err := url.Parse(nextURL)
	if err != nil ||
		!strings.EqualFold(parsedNext.Host, baseParsed.Host) ||
		!strings.EqualFold(parsedNext.Scheme, baseParsed.Scheme) ||
		parsedNext.User != nil ||
		parsedNext.Opaque != "" {
		return "", fmt.Errorf("link de paginação inesperado rejeitado por segurança")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, nextURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "gitProt-Desktop")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("falha de rede ao consultar GitHub: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return "", fmt.Errorf("PAT inválido ou expirado (401)")
		case http.StatusForbidden:
			return "", fmt.Errorf("acesso negado ou limite atingido (403) — para repos privados/branches inclua Contents: Read e Metadata: Read no PAT")
		case http.StatusNotFound:
			if notFoundMsg != "" {
				return "", fmt.Errorf("%s", notFoundMsg)
			}
			return "", fmt.Errorf("recurso não encontrado ou sem permissão no GitHub (404)")
		default:
			return "", fmt.Errorf("API do GitHub retornou HTTP %d", resp.StatusCode)
		}
	}

	decErr := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out)
	linkHeader := resp.Header.Get("Link")
	_ = resp.Body.Close()
	if decErr != nil {
		return "", fmt.Errorf("erro ao decodificar resposta do GitHub: %w", decErr)
	}

	if m := nextLinkRegex.FindStringSubmatch(linkHeader); len(m) == 2 {
		return m[1], nil
	}
	return "", nil
}

// ListUserRepos fetches repositories accessible by the workspace PAT (owner, collaborator, organization member).
func (c *Client) ListUserRepos(ctx context.Context, pat string) ([]RepoPayload, error) {
	token := strings.TrimSpace(pat)
	if token == "" {
		return nil, fmt.Errorf("PAT do GitHub não configurado para este workspace")
	}
	baseParsed, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("base URL inválida")
	}

	nextURL := fmt.Sprintf(
		"%s/user/repos?affiliation=owner,collaborator,organization_member&per_page=100&sort=pushed&direction=desc",
		strings.TrimRight(c.baseURL, "/"),
	)

	repos := make([]RepoPayload, 0)
	for page := 0; page < maxPages && nextURL != ""; page++ {
		var batch []apiRepo
		next, err := c.getPage(ctx, token, nextURL, baseParsed, "", &batch)
		if err != nil {
			return nil, err
		}
		for _, item := range batch {
			if item.Archived {
				continue
			}
			owner := strings.TrimSpace(item.Owner.Login)
			name := strings.TrimSpace(item.Name)
			if !isValidGitHubIdent(owner) || !isValidGitHubIdent(name) {
				continue
			}
			defaultBranch := strings.TrimSpace(item.DefaultBranch)
			if defaultBranch == "" {
				defaultBranch = "main"
			}
			sshURL := fmt.Sprintf("git@github.com:%s/%s.git", owner, name)
			cloneURL := fmt.Sprintf("https://github.com/%s/%s.git", owner, name)
			if parsedClone, pErr := ValidateGitHubURL(item.CloneURL); pErr == nil {
				cloneURL = parsedClone
			}
			if strings.HasPrefix(strings.TrimSpace(item.SSHURL), "git@github.com:") {
				sshURL = strings.TrimSpace(item.SSHURL)
			}
			repos = append(repos, RepoPayload{
				ID:            item.ID,
				Owner:         owner,
				Name:          name,
				FullName:      owner + "/" + name,
				Private:       item.Private,
				DefaultBranch: defaultBranch,
				SSHURL:        sshURL,
				CloneURL:      cloneURL,
				Archived:      item.Archived,
			})
		}
		nextURL = next
	}
	return repos, nil
}

// ListRepoBranches fetches branch names for a GitHub repository on demand.
func (c *Client) ListRepoBranches(ctx context.Context, pat string, ref RepoRef) ([]string, error) {
	token := strings.TrimSpace(pat)
	if token == "" {
		return nil, fmt.Errorf("PAT do GitHub não configurado para este workspace")
	}
	if !isValidGitHubIdent(ref.Owner) || !isValidGitHubIdent(ref.Repo) {
		return nil, fmt.Errorf("owner/repo GitHub inválidos")
	}
	baseParsed, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("base URL inválida")
	}

	nextURL := fmt.Sprintf(
		"%s/repos/%s/%s/branches?per_page=100",
		strings.TrimRight(c.baseURL, "/"),
		url.PathEscape(ref.Owner),
		url.PathEscape(ref.Repo),
	)

	notFound := fmt.Sprintf("repositório %s/%s não encontrado ou sem permissão Contents: Read (404)", ref.Owner, ref.Repo)
	branches := make([]string, 0)
	seen := make(map[string]struct{})
	for page := 0; page < maxPages && nextURL != ""; page++ {
		var batch []apiBranch
		next, err := c.getPage(ctx, token, nextURL, baseParsed, notFound, &batch)
		if err != nil {
			return nil, err
		}
		for _, b := range batch {
			name := strings.TrimSpace(b.Name)
			if name == "" {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			branches = append(branches, name)
		}
		nextURL = next
	}
	return branches, nil
}
