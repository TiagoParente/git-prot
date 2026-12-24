package envcheck

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"gitprot/internal/model"
)

const maxEnvFileSize = 2 * 1024 * 1024 // 2 MiB guard

var envFileNamePattern = regexp.MustCompile(`^\.env(\.[A-Za-z0-9_-]+)?$`)

var exampleCandidates = []string{
	".env.example",
	".env.sample",
	".env.template",
}

// CheckGroup compares .env.example (or .env.sample / .env.template) against .env
// for every repository in the slice. Only KEY NAMES are extracted; values are discarded
// immediately during line parsing and never returned, logged, or persisted.
func CheckGroup(groupID string, repos []model.Repository) model.EnvGroupReport {
	report := model.EnvGroupReport{
		GroupID:    groupID,
		TotalRepos: len(repos),
		Repos:      make([]model.EnvRepoReport, 0, len(repos)),
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}

	for _, repo := range repos {
		rr := CheckRepo(repo)
		report.Repos = append(report.Repos, rr)
		report.MissingTotal += len(rr.MissingKeys)
		report.ExtraTotal += len(rr.ExtraKeys)
		switch rr.Status {
		case "ok":
			report.OkCount++
		case "missing", "extra", "both", "no_env", "error":
			report.IssueCount++
		}
	}

	return report
}

// CheckRepo inspects a single repository directory and returns key-name differences only.
func CheckRepo(repo model.Repository) model.EnvRepoReport {
	rep := model.EnvRepoReport{
		RepoID:      repo.ID,
		RepoName:    repo.Name,
		LocalPath:   repo.LocalPath,
		RoleLabel:   repo.RoleLabel,
		EnvFile:     ".env",
		MissingKeys: []string{},
		ExtraKeys:   []string{},
	}

	root, linfo, err := openValidatedRepoRoot(repo.LocalPath)
	if err != nil {
		rep.Status = "error"
		rep.Error = err.Error()
		return rep
	}
	defer root.Close()
	_ = linfo

	exampleName, err := findExampleFile(root)
	if err != nil {
		rep.Status = "error"
		rep.Error = err.Error()
		return rep
	}
	if exampleName != "" {
		rep.HasExample = true
		rep.ExampleFile = exampleName
	}

	envInfo, err := inspectChildFile(root, ".env")
	if err != nil {
		rep.Status = "error"
		rep.Error = err.Error()
		return rep
	}
	rep.HasEnv = envInfo != nil

	if !rep.HasExample {
		if rep.HasEnv {
			envKeys, dups, parseErr := readEnvKeysOnly(root, ".env")
			if parseErr != nil {
				rep.Status = "error"
				rep.Error = parseErr.Error()
				return rep
			}
			rep.TotalEnv = len(envKeys)
			if len(dups) > 0 {
				rep.DuplicateKeys = dups
			}
		}
		rep.Status = "no_example"
		return rep
	}

	exampleKeys, _, err := readEnvKeysOnly(root, exampleName)
	if err != nil {
		rep.Status = "error"
		rep.Error = fmt.Sprintf("erro ao ler %s: %v", exampleName, err)
		return rep
	}
	rep.TotalExample = len(exampleKeys)

	if !rep.HasEnv {
		missing := sortedKeys(exampleKeys)
		rep.MissingKeys = missing
		rep.Status = "no_env"
		return rep
	}

	envKeys, dups, err := readEnvKeysOnly(root, ".env")
	if err != nil {
		rep.Status = "error"
		rep.Error = fmt.Sprintf("erro ao ler .env: %v", err)
		return rep
	}
	rep.TotalEnv = len(envKeys)
	if len(dups) > 0 {
		rep.DuplicateKeys = dups
	}

	missing := make([]string, 0)
	for k := range exampleKeys {
		if _, ok := envKeys[k]; !ok {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)

	extra := make([]string, 0)
	for k := range envKeys {
		if _, ok := exampleKeys[k]; !ok {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)

	rep.MissingKeys = missing
	rep.ExtraKeys = extra

	switch {
	case len(missing) > 0 && len(extra) > 0:
		rep.Status = "both"
	case len(missing) > 0:
		rep.Status = "missing"
	case len(extra) > 0:
		rep.Status = "extra"
	default:
		rep.Status = "ok"
	}
	return rep
}

func openValidatedRepoRoot(localPath string) (*os.Root, os.FileInfo, error) {
	p := strings.TrimSpace(localPath)
	if p == "" || !filepath.IsAbs(p) {
		return nil, nil, fmt.Errorf("caminho local inválido")
	}
	clean := filepath.Clean(p)
	linfo, err := os.Lstat(clean)
	if err != nil {
		return nil, nil, fmt.Errorf("diretório do repositório inacessível")
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return nil, nil, fmt.Errorf("diretório do repositório foi substituído por symlink (ignorado por segurança)")
	}
	if !linfo.IsDir() {
		return nil, nil, fmt.Errorf("caminho do repositório não é um diretório")
	}

	root, err := os.OpenRoot(clean)
	if err != nil {
		return nil, nil, fmt.Errorf("diretório do repositório inacessível")
	}
	// Verify the opened root handle refers to the exact same non-symlink directory inspected by Lstat.
	dot, err := root.Open(".")
	if err != nil {
		_ = root.Close()
		return nil, nil, fmt.Errorf("diretório do repositório inacessível")
	}
	rootInfo, statErr := dot.Stat()
	_ = dot.Close()
	if statErr != nil || !os.SameFile(linfo, rootInfo) {
		_ = root.Close()
		return nil, nil, fmt.Errorf("diretório do repositório alterado durante verificação (ignorado por segurança)")
	}

	gitInfo, gitErr := root.Lstat(".git")
	if gitErr != nil || gitInfo.Mode()&os.ModeSymlink != 0 || (!gitInfo.IsDir() && !gitInfo.Mode().IsRegular()) {
		_ = root.Close()
		return nil, nil, fmt.Errorf("diretório não contém metadados .git válidos")
	}
	return root, rootInfo, nil
}

func findExampleFile(root *os.Root) (string, error) {
	for _, name := range exampleCandidates {
		info, err := inspectChildFile(root, name)
		if err != nil {
			return "", err
		}
		if info != nil {
			return name, nil
		}
	}
	return "", nil
}

// inspectChildFile uses os.Root.Lstat so traversal and symlink escapes outside the repo root are impossible.
// Returns (nil, nil) when filename does not exist.
func inspectChildFile(root *os.Root, filename string) (os.FileInfo, error) {
	if filepath.Base(filename) != filename {
		return nil, fmt.Errorf("nome de arquivo inválido")
	}
	linfo, err := root.Lstat(filename)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("não foi possível inspecionar %s", filename)
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%s é um symlink (ignorado por segurança)", filename)
	}
	if !linfo.Mode().IsRegular() {
		return nil, fmt.Errorf("%s não é um arquivo regular", filename)
	}
	if linfo.Size() > maxEnvFileSize {
		return nil, fmt.Errorf("%s excede o limite de 2 MB", filename)
	}
	return linfo, nil
}

// readEnvKeysOnly opens filename strictly inside root (TOCTOU-safe via os.Root + os.SameFile)
// and reads only variable names, tracking multiline quoted values so continuation lines
// containing '=' (e.g. base64 padding, PEM blocks) are never mistaken for key names.
func readEnvKeysOnly(root *os.Root, filename string) (map[string]struct{}, []string, error) {
	linfo, err := inspectChildFile(root, filename)
	if err != nil {
		return nil, nil, err
	}
	if linfo == nil {
		return nil, nil, fmt.Errorf("arquivo não encontrado")
	}

	f, err := root.Open(filename)
	if err != nil {
		return nil, nil, fmt.Errorf("falha ao abrir arquivo")
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("falha ao inspecionar arquivo")
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("arquivo não é regular")
	}
	if !os.SameFile(linfo, info) {
		return nil, nil, fmt.Errorf("arquivo alterado durante leitura (ignorado por segurança)")
	}
	if info.Size() > maxEnvFileSize {
		return nil, nil, fmt.Errorf("arquivo excede o limite de 2 MB")
	}

	keys := make(map[string]struct{})
	dupSet := make(map[string]struct{})

	reader := bufio.NewReader(io.LimitReader(f, maxEnvFileSize+1))
	lineNum := 0
	var quote byte // 0 when outside multiline quoted value, '"' or '\'' when inside

	for {
		rawLine, readErr := reader.ReadString('\n')
		if readErr != nil && readErr != io.EOF {
			return nil, nil, fmt.Errorf("falha ao ler arquivo")
		}
		lineNum++
		if lineNum == 1 {
			rawLine = strings.TrimPrefix(rawLine, "\uFEFF")
		}

		if quote != 0 {
			quote = advanceQuoteState(rawLine, quote)
		} else {
			key, valRest := parseEnvLine(rawLine)
			if key != "" {
				if _, exists := keys[key]; exists {
					dupSet[key] = struct{}{}
				}
				keys[key] = struct{}{}
				quote = initialQuoteState(valRest)
			}
		}

		if readErr == io.EOF {
			break
		}
	}

	return keys, sortedKeys(dupSet), nil
}

// parseEnvLine extracts a valid env key identifier and returns the raw value remainder only
// to update multiline quote state (it is discarded immediately afterward).
func parseEnvLine(line string) (string, string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", ""
	}
	if strings.HasPrefix(trimmed, "export ") || strings.HasPrefix(trimmed, "export\t") {
		trimmed = strings.TrimSpace(trimmed[len("export"):])
	}
	eqIdx := strings.IndexByte(trimmed, '=')
	if eqIdx <= 0 {
		return "", ""
	}
	key := strings.TrimSpace(trimmed[:eqIdx])
	if !isValidEnvKey(key) {
		return "", ""
	}
	return key, trimmed[eqIdx+1:]
}

func initialQuoteState(valRest string) byte {
	s := strings.TrimLeft(valRest, " \t")
	if len(s) == 0 {
		return 0
	}
	q := s[0]
	if q != '"' && q != '\'' && q != '`' {
		return 0
	}
	return advanceQuoteState(s[1:], q)
}

func advanceQuoteState(s string, quote byte) byte {
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote == '"' {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
		}
		if c == quote {
			return 0
		}
	}
	return quote
}

func isValidEnvKey(k string) bool {
	if k == "" || len(k) > 128 {
		return false
	}
	for i, r := range k {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '.' && r != '-' {
			return false
		}
	}
	return true
}

func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ValidateEnvFileName ensures name is a safe direct-child .env filename (e.g. .env, .env.local, .env.example).
func ValidateEnvFileName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || len(trimmed) > 64 {
		return "", fmt.Errorf("nome de arquivo .env inválido")
	}
	if strings.ContainsAny(trimmed, "/\\") || strings.Contains(trimmed, "..") || filepath.Base(trimmed) != trimmed {
		return "", fmt.Errorf("nome de arquivo .env inválido")
	}
	if !envFileNamePattern.MatchString(trimmed) {
		return "", fmt.Errorf("use apenas .env ou .env.<sufixo> (letras, números, _ ou -)")
	}
	return trimmed, nil
}

// ReadEnvContent reads the raw content of a validated .env* file strictly inside repo.LocalPath
// (non-symlink, regular file, <= 2 MiB). Callers must never log or persist the returned content.
func ReadEnvContent(repo model.Repository, filename string) (string, error) {
	cleanName, err := ValidateEnvFileName(filename)
	if err != nil {
		return "", err
	}
	root, _, err := openValidatedRepoRoot(repo.LocalPath)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return readEnvContentFromRoot(root, cleanName)
}

func readEnvContentFromRoot(root *os.Root, cleanName string) (string, error) {
	linfo, err := inspectChildFile(root, cleanName)
	if err != nil {
		return "", err
	}
	if linfo == nil {
		return "", fmt.Errorf("arquivo %s não encontrado", cleanName)
	}

	f, err := root.Open(cleanName)
	if err != nil {
		return "", fmt.Errorf("falha ao abrir %s", cleanName)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("falha ao inspecionar %s", cleanName)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s não é um arquivo regular", cleanName)
	}
	if !os.SameFile(linfo, info) {
		return "", fmt.Errorf("%s foi alterado durante a leitura (ignorado por segurança)", cleanName)
	}
	if info.Size() > maxEnvFileSize {
		return "", fmt.Errorf("%s excede o limite de 2 MB", cleanName)
	}

	data, err := io.ReadAll(io.LimitReader(f, maxEnvFileSize+1))
	if err != nil {
		return "", fmt.Errorf("falha ao ler %s", cleanName)
	}
	if len(data) > maxEnvFileSize {
		return "", fmt.Errorf("%s excede o limite de 2 MB", cleanName)
	}
	return string(data), nil
}

// CreateEnvFile writes content to a validated .env* file strictly inside repo.LocalPath with 0600 permissions.
// Symlinks and non-regular files are always rejected. Existing files are preserved unless overwrite is true.
func CreateEnvFile(repo model.Repository, filename, content string, overwrite bool) error {
	cleanName, err := ValidateEnvFileName(filename)
	if err != nil {
		return err
	}
	if len(content) > maxEnvFileSize {
		return fmt.Errorf("conteúdo excede o limite de 2 MB")
	}
	root, _, err := openValidatedRepoRoot(repo.LocalPath)
	if err != nil {
		return err
	}
	defer root.Close()
	return writeEnvFileInRoot(root, cleanName, content, overwrite)
}

func writeEnvFileInRoot(root *os.Root, cleanName, content string, overwrite bool) error {
	linfo, statErr := root.Lstat(cleanName)
	if statErr == nil {
		if linfo.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s é um symlink (ignorado por segurança)", cleanName)
		}
		if !linfo.Mode().IsRegular() {
			return fmt.Errorf("%s não é um arquivo regular", cleanName)
		}
		if !overwrite {
			return fmt.Errorf("o arquivo %s já existe (ative sobrescrever para substituí-lo)", cleanName)
		}
	} else if !os.IsNotExist(statErr) {
		return fmt.Errorf("não foi possível inspecionar %s", cleanName)
	}

	if !overwrite {
		f, err := root.OpenFile(cleanName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			if os.IsExist(err) {
				return fmt.Errorf("o arquivo %s já existe (ative sobrescrever para substituí-lo)", cleanName)
			}
			return fmt.Errorf("falha ao criar %s", cleanName)
		}
		return writeSyncClose(f, content, cleanName)
	}

	// Overwrite atomically via sibling temp file created with O_EXCL so symlinks/FIFOs
	// swapped into cleanName can never be followed, truncated, or chmodded.
	var randBuf [8]byte
	if _, err := rand.Read(randBuf[:]); err != nil {
		return fmt.Errorf("falha ao gerar arquivo temporário para %s", cleanName)
	}
	tmpName := ".env.gitprot-tmp-" + hex.EncodeToString(randBuf[:])
	f, err := root.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("falha ao criar arquivo temporário para %s", cleanName)
	}
	if err := writeSyncClose(f, content, cleanName); err != nil {
		_ = root.Remove(tmpName)
		return err
	}
	if err := root.Rename(tmpName, cleanName); err != nil {
		_ = root.Remove(tmpName)
		return fmt.Errorf("falha ao substituir %s", cleanName)
	}
	return nil
}

func writeSyncClose(f *os.File, content, displayName string) error {
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return fmt.Errorf("falha ao aplicar permissão restrita em %s", displayName)
	}
	if _, err := io.WriteString(f, content); err != nil {
		_ = f.Close()
		return fmt.Errorf("falha ao gravar %s", displayName)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("falha ao sincronizar %s", displayName)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("falha ao finalizar %s", displayName)
	}
	return nil
}

// CloneEnvFile copies a validated .env* file from srcRepo to dstRepo with 0600 permissions.
// Symlinks, non-regular files, and identical source/destination pairs are always rejected.
func CloneEnvFile(srcRepo model.Repository, srcName string, dstRepo model.Repository, dstName string, overwrite bool) error {
	cleanSrc, err := ValidateEnvFileName(srcName)
	if err != nil {
		return err
	}
	cleanDst, err := ValidateEnvFileName(dstName)
	if err != nil {
		return err
	}

	srcRoot, srcInfo, err := openValidatedRepoRoot(srcRepo.LocalPath)
	if err != nil {
		return err
	}
	defer srcRoot.Close()

	dstRoot, dstInfo, err := openValidatedRepoRoot(dstRepo.LocalPath)
	if err != nil {
		return err
	}
	defer dstRoot.Close()

	if os.SameFile(srcInfo, dstInfo) && cleanSrc == cleanDst {
		return fmt.Errorf("origem e destino não podem ser o mesmo arquivo")
	}

	content, err := readEnvContentFromRoot(srcRoot, cleanSrc)
	if err != nil {
		return err
	}
	return writeEnvFileInRoot(dstRoot, cleanDst, content, overwrite)
}
