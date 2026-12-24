package cliops

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"gitprot/internal/model"
)

const MaxExtraDirs = 20

type toolSpec struct {
	ID     string
	Label  string
	Binary string
}

var supportedTools = []toolSpec{
	{ID: "claude", Label: "Claude Code", Binary: "claude"},
	{ID: "agy", Label: "Antigravity CLI", Binary: "agy"},
	{ID: "codex", Label: "Codex", Binary: "codex"},
}

func lookupTool(id string) (toolSpec, bool) {
	norm := strings.ToLower(strings.TrimSpace(id))
	for _, t := range supportedTools {
		if t.ID == norm {
			return t, true
		}
	}
	return toolSpec{}, false
}

// ValidateCLIID validates an optional or required AI CLI identifier.
// When allowEmpty is true, "" is accepted (meaning unset preference).
func ValidateCLIID(raw string, allowEmpty bool) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "" {
		if allowEmpty {
			return "", nil
		}
		return "", fmt.Errorf("selecione um CLI de IA (claude, agy ou codex)")
	}
	spec, ok := lookupTool(norm)
	if !ok {
		return "", fmt.Errorf("CLI de IA não suportado: %s (use claude, agy ou codex)", norm)
	}
	return spec.ID, nil
}

func findExecutable(bin string) (string, bool) {
	resolved, err := exec.LookPath(bin)
	if err != nil || resolved == "" {
		return "", false
	}
	info, statErr := os.Stat(resolved)
	if statErr != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return "", false
	}
	return resolved, true
}

// DetectTools returns all supported AI CLI tools with their availability in PATH.
func DetectTools() []model.AICLITool {
	out := make([]model.AICLITool, 0, len(supportedTools))
	for _, t := range supportedTools {
		_, available := findExecutable(t.Binary)
		out = append(out, model.AICLITool{
			ID:        t.ID,
			Label:     t.Label,
			Binary:    t.Binary,
			Available: available,
		})
	}
	return out
}

// ValidateRepoDir verifies raw is an absolute, non-symlink git repository directory.
func ValidateRepoDir(raw string) (string, error) {
	if strings.ContainsAny(raw, "\x00\n\r") {
		return "", fmt.Errorf("caminho de repositório contém caracteres inválidos")
	}
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", fmt.Errorf("caminho de repositório vazio")
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("caminho de repositório inválido (deve ser absoluto): %s", p)
	}
	clean := filepath.Clean(p)
	if strings.HasPrefix(clean, "-") {
		return "", fmt.Errorf("caminho de repositório inválido")
	}
	linfo, err := os.Lstat(clean)
	if err != nil {
		return "", fmt.Errorf("pasta do repositório não encontrada: %s", clean)
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("pasta do repositório não pode ser link simbólico: %s", clean)
	}
	if !linfo.IsDir() {
		return "", fmt.Errorf("caminho do repositório não é uma pasta: %s", clean)
	}
	gitInfo, err := os.Lstat(filepath.Join(clean, ".git"))
	if err != nil || gitInfo.Mode()&os.ModeSymlink != 0 || (!gitInfo.IsDir() && !gitInfo.Mode().IsRegular()) {
		return "", fmt.Errorf("pasta não contém um repositório Git válido: %s", clean)
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", fmt.Errorf("falha ao resolver caminho do repositório: %w", err)
	}
	if strings.ContainsAny(resolved, "\x00\n\r") || strings.HasPrefix(resolved, "-") {
		return "", fmt.Errorf("caminho resolvido do repositório contém caracteres inválidos")
	}
	resInfo, err := os.Stat(resolved)
	if err != nil || !os.SameFile(linfo, resInfo) {
		return "", fmt.Errorf("caminho do repositório alterado durante validação: %s", clean)
	}
	return resolved, nil
}

// BuildCLIArgs builds direct, shell-free arguments for the selected AI CLI.
// extraDirs must already be canonical, unique, and must not include primaryDir.
func BuildCLIArgs(cliID, primaryDir string, extraDirs []string) ([]string, error) {
	spec, ok := lookupTool(cliID)
	if !ok {
		return nil, fmt.Errorf("CLI de IA não suportado: %s", cliID)
	}
	args := make([]string, 0, 2+len(extraDirs)*2)
	if spec.ID == "codex" {
		args = append(args, "-C", primaryDir)
	}
	for _, dir := range extraDirs {
		args = append(args, "--add-dir", dir)
	}
	return args, nil
}

type terminalSpec struct {
	binary string
	args   []string
}

func resolveTerminalCommand(workingDir, cliBin string, cliArgs []string) (terminalSpec, error) {
	if runtime.GOOS == "windows" {
		if strings.ContainsRune(workingDir, ';') || strings.ContainsRune(cliBin, ';') {
			return terminalSpec{}, fmt.Errorf("caminho contém ';' não suportado pelo Windows Terminal")
		}
		for _, a := range cliArgs {
			if strings.ContainsRune(a, ';') {
				return terminalSpec{}, fmt.Errorf("argumento contém ';' não suportado pelo Windows Terminal")
			}
		}
		if wt, err := exec.LookPath("wt.exe"); err == nil {
			args := make([]string, 0, 4+len(cliArgs))
			args = append(args, "new-tab", "-d", workingDir, "--", cliBin)
			args = append(args, cliArgs...)
			return terminalSpec{binary: wt, args: args}, nil
		}
		return terminalSpec{}, fmt.Errorf("Windows Terminal (wt.exe) não encontrado no PATH")
	}

	candidates := []struct {
		name  string
		build func(dir string) []string
	}{
		{
			name: "gnome-terminal",
			build: func(dir string) []string {
				return []string{"--working-directory=" + dir, "--"}
			},
		},
		{
			name: "konsole",
			build: func(dir string) []string {
				return []string{"--workdir", dir, "-e"}
			},
		},
		{
			name: "xfce4-terminal",
			build: func(dir string) []string {
				return []string{"--disable-server", "--working-directory=" + dir, "-x"}
			},
		},
		{
			name: "kitty",
			build: func(dir string) []string {
				return []string{"--directory", dir, "--"}
			},
		},
		{
			name: "alacritty",
			build: func(dir string) []string {
				return []string{"--working-directory", dir, "-e"}
			},
		},
		{
			name: "wezterm",
			build: func(dir string) []string {
				return []string{"start", "--cwd", dir, "--"}
			},
		},
		{
			name: "xterm",
			build: func(_ string) []string {
				return []string{"-e"}
			},
		},
	}

	for _, c := range candidates {
		if bin, ok := findExecutable(c.name); ok {
			prefix := c.build(workingDir)
			args := make([]string, 0, len(prefix)+1+len(cliArgs))
			args = append(args, prefix...)
			args = append(args, cliBin)
			args = append(args, cliArgs...)
			return terminalSpec{binary: bin, args: args}, nil
		}
	}
	return terminalSpec{}, fmt.Errorf("nenhum emulador de terminal suportado encontrado (gnome-terminal, konsole, xfce4-terminal, kitty, alacritty, wezterm ou xterm)")
}

// Launch validates the AI CLI and repository paths, then opens the native OS terminal
// rooted at primaryPath with additional repositories passed via --add-dir.
// Never uses a shell (`sh -c`). Returns the display label of the launched CLI.
func Launch(cliID, primaryPath string, extraPaths []string) (string, error) {
	id, err := ValidateCLIID(cliID, false)
	if err != nil {
		return "", err
	}
	spec, _ := lookupTool(id)

	cliBin, ok := findExecutable(spec.Binary)
	if !ok {
		return "", fmt.Errorf("%s (%q) não encontrado no PATH", spec.Label, spec.Binary)
	}

	primaryDir, err := ValidateRepoDir(primaryPath)
	if err != nil {
		return "", err
	}

	seen := map[string]struct{}{primaryDir: {}}
	extraDirs := make([]string, 0, len(extraPaths))
	for _, raw := range extraPaths {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		dir, valErr := ValidateRepoDir(raw)
		if valErr != nil {
			return "", valErr
		}
		if _, dup := seen[dir]; dup {
			continue
		}
		seen[dir] = struct{}{}
		extraDirs = append(extraDirs, dir)
		if len(extraDirs) > MaxExtraDirs {
			return "", fmt.Errorf("limite máximo de %d repositórios extras excedido", MaxExtraDirs)
		}
	}

	cliArgs, err := BuildCLIArgs(id, primaryDir, extraDirs)
	if err != nil {
		return "", err
	}
	term, err := resolveTerminalCommand(primaryDir, cliBin, cliArgs)
	if err != nil {
		return "", err
	}

	cmd := exec.Command(term.binary, term.args...)
	cmd.Dir = primaryDir
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("falha ao iniciar %s em %s: %w", spec.Label, filepath.Base(term.binary), err)
	}
	go func() {
		_ = cmd.Wait()
	}()
	return spec.Label, nil
}
