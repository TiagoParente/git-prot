package updater

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gitprot/internal/model"
)

const (
	// Public GitHub repository hosting official gitProt releases.
	ReleaseRepo      = "TiagoParente/git-prot"
	latestReleaseURL = "https://api.github.com/repos/" + ReleaseRepo + "/releases/latest"

	maxMetadataBytes  = 2 << 20   // 2 MiB for release JSON / SHA256SUMS.txt
	maxDebBytes       = 250 << 20 // 250 MiB safety cap for .deb download
	checkTimeout      = 10 * time.Second
	downloadTimeout   = 2 * time.Minute
	installedBinPath  = "/usr/bin/gitprot"
	pkexecBinPath     = "/usr/bin/pkexec"
	dpkgBinPath       = "/usr/bin/dpkg"
	checksumsFilename = "SHA256SUMS.txt"
)

var (
	semverRe  = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$`)
	debNameRe = regexp.MustCompile(`^gitprot_[0-9A-Za-z.~+-]+_[a-z0-9]+\.deb$`)
	sha256Re  = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type ghReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type ghRelease struct {
	TagName string           `json:"tag_name"`
	HTMLURL string           `json:"html_url"`
	Body    string           `json:"body"`
	Draft   bool             `json:"draft"`
	Assets  []ghReleaseAsset `json:"assets"`
}

// Client checks, downloads, verifies, and installs official Linux .deb releases.
type Client struct {
	httpClient *http.Client
	apiURL     string
	arch       string
}

// NewClient constructs a Client pointing at the official public GitHub Releases API.
func NewClient() *Client {
	return &Client{
		httpClient: newSafeHTTPClient(),
		apiURL:     latestReleaseURL,
		arch:       debianArch(runtime.GOARCH),
	}
}

func newSafeHTTPClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("muitos redirecionamentos ao acessar release")
			}
			if !isAllowedGitHubURL(req.URL.String()) {
				return fmt.Errorf("redirecionamento bloqueado para host não permitido: %s", req.URL.Hostname())
			}
			return nil
		},
	}
}

func isAllowedGitHubURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n\t ") {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Opaque != "" || u.User != nil {
		return false
	}
	if port := u.Port(); port != "" && port != "443" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "api.github.com":
		return strings.HasPrefix(u.Path, "/repos/"+ReleaseRepo+"/releases/")
	case "github.com":
		return strings.HasPrefix(u.Path, "/"+ReleaseRepo+"/releases/")
	case "objects.githubusercontent.com",
		"release-assets.githubusercontent.com":
		return true
	default:
		return false
	}
}

func debianArch(goarch string) string {
	switch goarch {
	case "amd64":
		return "amd64"
	case "arm64":
		return "arm64"
	default:
		return goarch
	}
}

type parsedVersion struct {
	major int
	minor int
	patch int
	pre   string
}

func parseVersion(raw string) (parsedVersion, error) {
	m := semverRe.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return parsedVersion{}, fmt.Errorf("versão inválida: %q", raw)
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	patch, _ := strconv.Atoi(m[3])
	return parsedVersion{major: major, minor: minor, patch: patch, pre: m[4]}, nil
}

// CompareVersions returns 1 if a > b, -1 if a < b, and 0 if equal.
func CompareVersions(a, b string) (int, error) {
	va, err := parseVersion(a)
	if err != nil {
		return 0, err
	}
	vb, err := parseVersion(b)
	if err != nil {
		return 0, err
	}
	if va.major != vb.major {
		if va.major > vb.major {
			return 1, nil
		}
		return -1, nil
	}
	if va.minor != vb.minor {
		if va.minor > vb.minor {
			return 1, nil
		}
		return -1, nil
	}
	if va.patch != vb.patch {
		if va.patch > vb.patch {
			return 1, nil
		}
		return -1, nil
	}
	// Release without pre-release tag is newer than pre-release of same x.y.z.
	if va.pre == vb.pre {
		return 0, nil
	}
	if va.pre == "" {
		return 1, nil
	}
	if vb.pre == "" {
		return -1, nil
	}
	if va.pre > vb.pre {
		return 1, nil
	}
	return -1, nil
}

// CheckLatest fetches the latest public GitHub release and compares it to currentVersion.
func (c *Client) CheckLatest(ctx context.Context, currentVersion string) (model.UpdateInfo, error) {
	cleanCurrent := strings.TrimPrefix(strings.TrimSpace(currentVersion), "v")
	info := model.UpdateInfo{
		CurrentVersion: cleanCurrent,
	}

	reqCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, c.apiURL, nil)
	if err != nil {
		return info, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "gitProt-Updater/"+cleanCurrent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return info, fmt.Errorf("verificar atualizações: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return info, fmt.Errorf("GitHub Releases retornou HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMetadataBytes))
	if err != nil {
		return info, fmt.Errorf("ler resposta da release: %w", err)
	}

	var rel ghRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return info, fmt.Errorf("decodificar release: %w", err)
	}
	if rel.Draft || strings.TrimSpace(rel.TagName) == "" {
		return info, nil
	}

	latestClean := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	cmp, err := CompareVersions(latestClean, cleanCurrent)
	if err != nil {
		return info, err
	}

	info.LatestVersion = latestClean
	info.UpdateAvailable = cmp > 0
	if isAllowedGitHubURL(rel.HTMLURL) {
		info.ReleaseURL = rel.HTMLURL
	}
	notes := strings.TrimSpace(rel.Body)
	if len(notes) > 1200 {
		notes = notes[:1200] + "…"
	}
	info.ReleaseNotes = notes

	expectedSuffix := "_" + c.arch + ".deb"
	for _, asset := range rel.Assets {
		name := strings.TrimSpace(asset.Name)
		dlURL := strings.TrimSpace(asset.BrowserDownloadURL)
		if !isAllowedGitHubURL(dlURL) {
			continue
		}
		if name == checksumsFilename {
			info.ChecksumsURL = dlURL
			continue
		}
		if debNameRe.MatchString(name) && strings.HasSuffix(name, expectedSuffix) {
			info.AssetName = name
			info.AssetURL = dlURL
		}
	}

	if info.UpdateAvailable && runtime.GOOS == "linux" && info.AssetURL != "" && info.ChecksumsURL != "" {
		if _, pkErr := os.Stat(pkexecBinPath); pkErr == nil {
			if _, dpErr := os.Stat(dpkgBinPath); dpErr == nil {
				info.CanAutoInstall = true
			}
		}
	}
	return info, nil
}

// ParseChecksum looks up filename inside a SHA256SUMS.txt payload and returns the lowercase hex digest.
func ParseChecksum(content []byte, filename string) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(string(content)))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(fields[0]))
		name := strings.TrimPrefix(strings.TrimSpace(fields[1]), "*")
		name = filepath.Base(name)
		if name == filename && sha256Re.MatchString(hash) {
			return hash, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("checksum SHA-256 não encontrado para %s", filename)
}

// DownloadAndVerify downloads SHA256SUMS.txt and the .deb package into a private temp directory,
// verifying the SHA-256 digest before returning the local .deb path and temp dir for cleanup.
func (c *Client) DownloadAndVerify(
	ctx context.Context,
	info model.UpdateInfo,
	onStatus func(stage, message string),
) (debPath string, tmpDir string, err error) {
	if !debNameRe.MatchString(info.AssetName) {
		return "", "", fmt.Errorf("nome de pacote inválido: %q", info.AssetName)
	}
	if !isAllowedGitHubURL(info.AssetURL) || !isAllowedGitHubURL(info.ChecksumsURL) {
		return "", "", fmt.Errorf("URL de atualização inválida ou não permitida")
	}

	dir, err := os.MkdirTemp("", "gitprot-update-*")
	if err != nil {
		return "", "", fmt.Errorf("criar diretório temporário: %w", err)
	}
	if chmodErr := os.Chmod(dir, 0o700); chmodErr != nil {
		_ = os.RemoveAll(dir)
		return "", "", chmodErr
	}
	cleanup := func() {
		_ = os.RemoveAll(dir)
	}

	dlCtx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	if onStatus != nil {
		onStatus("downloading", fmt.Sprintf("Baixando gitProt v%s…", info.LatestVersion))
	}

	sumBytes, err := c.fetchBytes(dlCtx, info.ChecksumsURL, maxMetadataBytes)
	if err != nil {
		cleanup()
		return "", "", fmt.Errorf("baixar %s: %w", checksumsFilename, err)
	}
	expectedHash, err := ParseChecksum(sumBytes, info.AssetName)
	if err != nil {
		cleanup()
		return "", "", err
	}

	destPath := filepath.Join(dir, info.AssetName)
	actualHash, err := c.downloadToFile(dlCtx, info.AssetURL, destPath, maxDebBytes)
	if err != nil {
		cleanup()
		return "", "", fmt.Errorf("baixar %s: %w", info.AssetName, err)
	}

	if onStatus != nil {
		onStatus("verifying", "Verificando integridade SHA-256…")
	}
	if subtle.ConstantTimeCompare([]byte(actualHash), []byte(expectedHash)) != 1 {
		cleanup()
		return "", "", fmt.Errorf("falha na verificação SHA-256 de %s", info.AssetName)
	}

	return destPath, dir, nil
}

func (c *Client) fetchBytes(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

func (c *Client) downloadToFile(ctx context.Context, rawURL, destPath string, maxBytes int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, maxBytes+1)
	written, err := io.Copy(io.MultiWriter(f, hasher), limited)
	if err != nil {
		return "", err
	}
	if written > maxBytes {
		return "", fmt.Errorf("arquivo excede o limite permitido (%d bytes)", maxBytes)
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// InstallDeb installs a verified local .deb package via pkexec dpkg -i without a shell.
func InstallDeb(ctx context.Context, debPath string) error {
	clean := filepath.Clean(debPath)
	if !filepath.IsAbs(clean) || !debNameRe.MatchString(filepath.Base(clean)) {
		return fmt.Errorf("caminho de pacote inválido: %q", debPath)
	}
	cmd := exec.CommandContext(ctx, pkexecBinPath, dpkgBinPath, "-i", clean)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("falha ao instalar pacote: %s", msg)
		}
		return fmt.Errorf("instalação cancelada ou falhou: %w", err)
	}
	return nil
}

// RelaunchApp spawns the updated gitProt binary detached from the current process.
func RelaunchApp() error {
	target := installedBinPath
	if _, err := os.Stat(target); err != nil {
		exe, exeErr := os.Executable()
		if exeErr != nil {
			return fmt.Errorf("não foi possível localizar executável para reiniciar: %w", exeErr)
		}
		target = exe
	}
	cmd := exec.Command(target)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Start()
}
