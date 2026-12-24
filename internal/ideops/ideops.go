package ideops

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// candidateIDEs lists supported desktop editors in auto-detection preference order.
var candidateIDEs = []string{
	"code",
	"cursor",
	"codium",
	"zed",
	"windsurf",
	"subl",
	"idea",
	"goland",
	"webstorm",
}

// DetectIDE returns the first available IDE binary found in PATH (or empty string if none).
func DetectIDE() string {
	for _, bin := range candidateIDEs {
		if path, err := exec.LookPath(bin); err == nil && path != "" {
			return bin
		}
	}
	return ""
}

// ValidateIDECommand validates a user-configured IDE executable name or path.
// Shell metacharacters, whitespace chaining, and relative traversal paths are rejected.
func ValidateIDECommand(raw string) (string, error) {
	cmd := strings.TrimSpace(raw)
	if cmd == "" {
		return "", nil
	}
	if len(cmd) > 256 {
		return "", fmt.Errorf("comando da IDE excede 256 caracteres")
	}
	// Disallow any shell control characters or whitespace/args smuggling.
	if strings.ContainsAny(cmd, ";&|`$<>\"'\\\n\r\t") {
		return "", fmt.Errorf("comando da IDE contém caracteres não permitidos")
	}
	if strings.ContainsRune(cmd, ' ') {
		return "", fmt.Errorf("informe apenas o nome do binário ou caminho absoluto do executável (sem argumentos extras)")
	}
	if strings.HasPrefix(cmd, "-") {
		return "", fmt.Errorf("comando da IDE inválido")
	}
	if strings.ContainsRune(cmd, filepath.Separator) {
		if !filepath.IsAbs(cmd) {
			return "", fmt.Errorf("use um nome de executável no PATH ou um caminho absoluto")
		}
		info, err := os.Stat(cmd)
		if err != nil {
			return "", fmt.Errorf("executável da IDE não encontrado: %s", cmd)
		}
		if info.IsDir() {
			return "", fmt.Errorf("o caminho da IDE aponta para um diretório")
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("o caminho da IDE deve apontar para um arquivo executável regular")
		}
		if info.Mode()&0o111 == 0 {
			return "", fmt.Errorf("o arquivo da IDE não tem permissão de execução")
		}
		return cmd, nil
	}
	resolved, err := exec.LookPath(cmd)
	if err != nil {
		return "", fmt.Errorf("executável %q não encontrado no PATH", cmd)
	}
	info, statErr := os.Stat(resolved)
	if statErr != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return "", fmt.Errorf("executável %q inválido ou não é arquivo regular", cmd)
	}
	return resolved, nil
}

// ResolveIDE resolves either the configured IDE command or auto-detects one from PATH.
func ResolveIDE(configured string) (string, error) {
	if strings.TrimSpace(configured) != "" {
		return ValidateIDECommand(configured)
	}
	detected := DetectIDE()
	if detected == "" {
		return "", fmt.Errorf("nenhuma IDE detectada no PATH (code, cursor, codium, zed, etc.); configure o comando em Configurações")
	}
	return exec.LookPath(detected)
}

// OpenPaths launches the resolved IDE directly with validated absolute repository directories.
// Never uses a shell (`sh -c`). Returns the display name of the binary launched.
func OpenPaths(configuredIDE string, paths []string) (string, error) {
	if len(paths) == 0 {
		return "", fmt.Errorf("nenhum repositório disponível para abrir na IDE")
	}
	binPath, err := ResolveIDE(configuredIDE)
	if err != nil {
		return "", err
	}

	validDirs := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			return "", fmt.Errorf("caminho de repositório inválido (deve ser absoluto): %s", p)
		}
		clean := filepath.Clean(p)
		if strings.HasPrefix(clean, "-") {
			return "", fmt.Errorf("caminho de repositório inválido")
		}
		linfo, lstatErr := os.Lstat(clean)
		if lstatErr != nil || linfo.Mode()&os.ModeSymlink != 0 || !linfo.IsDir() {
			continue
		}
		gitInfo, gitErr := os.Lstat(filepath.Join(clean, ".git"))
		if gitErr != nil || gitInfo.Mode()&os.ModeSymlink != 0 || (!gitInfo.IsDir() && !gitInfo.Mode().IsRegular()) {
			continue
		}
		resolved, evalErr := filepath.EvalSymlinks(clean)
		if evalErr != nil {
			continue
		}
		resInfo, resErr := os.Stat(resolved)
		if resErr != nil || !os.SameFile(linfo, resInfo) {
			continue
		}
		if _, dup := seen[resolved]; dup {
			continue
		}
		seen[resolved] = struct{}{}
		validDirs = append(validDirs, resolved)
	}

	if len(validDirs) == 0 {
		return "", fmt.Errorf("nenhuma pasta de repositório válida encontrada no disco")
	}

	// Build direct exec arguments; prepend "--" only if IDE is known to support it?
	// VS Code / Cursor / Codium accept paths directly; all validDirs are absolute and start with '/'.
	args := validDirs
	base := filepath.Base(binPath)
	// For VS Code / Cursor / Codium / Windsurf, passing multiple folders opens them all cleanly.
	// Using -n avoids hijacking an unrelated window when opening a system group.
	switch base {
	case "code", "cursor", "codium", "windsurf":
		args = append([]string{"-n"}, validDirs...)
	}

	cmd := exec.Command(binPath, args...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("falha ao iniciar %s: %w", base, err)
	}
	// Reap child process asynchronously to avoid zombies without blocking the UI.
	go func() {
		_ = cmd.Wait()
	}()
	return base, nil
}
