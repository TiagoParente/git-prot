package sshops

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"

	"gitprot/internal/db"
	"gitprot/internal/keyvault"
	"gitprot/internal/model"
)

type activeDeploy struct {
	cancel    context.CancelFunc
	cancelled bool
	rawConn   net.Conn
	session   *ssh.Session
	client    *ssh.Client
}

func (d *activeDeploy) abortLocked() (net.Conn, *ssh.Session, *ssh.Client) {
	d.cancelled = true
	return d.rawConn, d.session, d.client
}

// Manager tracks active streaming deploys and ephemeral SSH key dirs so Lock/shutdown wipes everything.
type Manager struct {
	mu            sync.Mutex
	wg            sync.WaitGroup
	ephemeralDirs map[string]struct{}
	deploys       map[string]*activeDeploy
}

// NewManager creates an SSH/Deploy lifecycle manager.
func NewManager() *Manager {
	return &Manager{
		ephemeralDirs: make(map[string]struct{}),
		deploys:       make(map[string]*activeDeploy),
	}
}

// Cleanup cancels all running deploys and removes any ephemeral key directories immediately.
func (m *Manager) Cleanup() {
	type handle struct {
		cancel  context.CancelFunc
		rawConn net.Conn
		session *ssh.Session
		client  *ssh.Client
	}
	m.mu.Lock()
	handles := make([]handle, 0, len(m.deploys))
	for id, d := range m.deploys {
		raw, sess, cli := d.abortLocked()
		handles = append(handles, handle{cancel: d.cancel, rawConn: raw, session: sess, client: cli})
		delete(m.deploys, id)
	}
	dirs := make([]string, 0, len(m.ephemeralDirs))
	for dir := range m.ephemeralDirs {
		dirs = append(dirs, dir)
		delete(m.ephemeralDirs, dir)
	}
	m.mu.Unlock()

	for _, h := range handles {
		h.cancel()
		if h.session != nil {
			_ = h.session.Close()
		}
		if h.client != nil {
			_ = h.client.Close()
		}
		if h.rawConn != nil {
			_ = h.rawConn.Close()
		}
	}
	for _, dir := range dirs {
		_ = os.RemoveAll(dir)
	}
}

// WaitDeploys waits up to timeout for active deploy goroutines to finish emitting final events.
func (m *Manager) WaitDeploys(timeout time.Duration) {
	if timeout <= 0 {
		return
	}
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

// CancelDeploy cancels an active streaming deploy by runID.
func (m *Manager) CancelDeploy(runID string) error {
	m.mu.Lock()
	d, ok := m.deploys[strings.TrimSpace(runID)]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("execução de deploy não encontrada ou já finalizada")
	}
	raw, sess, cli := d.abortLocked()
	cancel := d.cancel
	m.mu.Unlock()

	cancel()
	if sess != nil {
		_ = sess.Close()
	}
	if cli != nil {
		_ = cli.Close()
	}
	if raw != nil {
		_ = raw.Close()
	}
	return nil
}

func (m *Manager) isCancelled(entry *activeDeploy, runCtx context.Context) bool {
	m.mu.Lock()
	c := entry.cancelled
	m.mu.Unlock()
	return c || runCtx.Err() != nil
}

func (m *Manager) trackDir(dir string) {
	m.mu.Lock()
	m.ephemeralDirs[dir] = struct{}{}
	m.mu.Unlock()
}

func (m *Manager) removeDir(dir string) {
	m.mu.Lock()
	delete(m.ephemeralDirs, dir)
	m.mu.Unlock()
	_ = os.RemoveAll(dir)
}

// chooseEphemeralBase prefers RAM-backed /dev/shm on Linux so decrypted keys never touch disk.
func chooseEphemeralBase() string {
	if runtime.GOOS == "linux" {
		if info, err := os.Stat("/dev/shm"); err == nil && info.IsDir() {
			return "/dev/shm"
		}
	}
	return os.TempDir()
}

// MaterializeEphemeralKey writes decrypted key bytes into a private 0700 dir with 0600 permissions.
func MaterializeEphemeralKey(pemBytes []byte) (string, string, error) {
	base := chooseEphemeralBase()
	dir, err := os.MkdirTemp(base, "gitprot-ssh-*")
	if err != nil {
		return "", "", fmt.Errorf("criar diretório efêmero para SSH: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return "", "", fmt.Errorf("ajustar permissão 0700 do diretório SSH: %w", err)
	}
	keyPath := filepath.Join(dir, "id_key")
	f, err := os.OpenFile(keyPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", "", fmt.Errorf("criar arquivo efêmero de chave: %w", err)
	}
	if _, err := f.Write(pemBytes); err != nil {
		_ = f.Close()
		_ = os.RemoveAll(dir)
		return "", "", fmt.Errorf("gravar chave efêmera: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.RemoveAll(dir)
		return "", "", fmt.Errorf("fechar chave efêmera: %w", err)
	}
	return dir, keyPath, nil
}

// BuildSSHArgs builds shell-free ssh command arguments with validated host/user/port.
func BuildSSHArgs(server model.ServerProfile, ephemeralKeyPath string) ([]string, error) {
	host, err := db.ValidateSSHHost(server.Host)
	if err != nil {
		return nil, err
	}
	user, err := db.ValidateSSHUser(server.User)
	if err != nil {
		return nil, err
	}
	port := server.Port
	if port == 0 {
		port = 22
	}
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("porta SSH inválida: %d", port)
	}

	args := []string{"-p", strconv.Itoa(port)}
	if ephemeralKeyPath != "" {
		args = append(args, "-o", "IdentitiesOnly=yes", "-i", ephemeralKeyPath)
	}
	args = append(args, "--", user+"@"+host)
	return args, nil
}

type terminalSpec struct {
	binary      string
	args        []string
	waitsOnExit bool
}

func resolveTerminalCommand(sshBin string, sshArgs []string) (terminalSpec, error) {
	if runtime.GOOS == "windows" {
		if wt, err := exec.LookPath("wt.exe"); err == nil {
			args := append([]string{"new-tab", "--", sshBin}, sshArgs...)
			return terminalSpec{binary: wt, args: args, waitsOnExit: false}, nil
		}
		return terminalSpec{}, fmt.Errorf("Windows Terminal (wt.exe) não encontrado no PATH")
	}

	candidates := []struct {
		name   string
		prefix []string
		waits  bool
	}{
		{name: "gnome-terminal", prefix: []string{"--wait", "--"}, waits: true},
		{name: "konsole", prefix: []string{"-e"}, waits: true},
		{name: "xfce4-terminal", prefix: []string{"--disable-server", "-x"}, waits: true},
		{name: "kitty", prefix: nil, waits: true},
		{name: "alacritty", prefix: []string{"-e"}, waits: true},
		{name: "wezterm", prefix: []string{"start", "--"}, waits: true},
		{name: "xterm", prefix: []string{"-e"}, waits: true},
	}
	for _, c := range candidates {
		if bin, err := exec.LookPath(c.name); err == nil {
			args := make([]string, 0, len(c.prefix)+1+len(sshArgs))
			args = append(args, c.prefix...)
			args = append(args, sshBin)
			args = append(args, sshArgs...)
			return terminalSpec{binary: bin, args: args, waitsOnExit: c.waits}, nil
		}
	}
	return terminalSpec{}, fmt.Errorf("nenhum emulador de terminal suportado encontrado (gnome-terminal, konsole, xfce4-terminal, kitty, alacritty, wezterm ou xterm)")
}

// OpenSSHInTerminal opens the native OS terminal running ssh with an ephemeral RAM-backed key file when linked.
func (m *Manager) OpenSSHInTerminal(server model.ServerProfile, keyPEM []byte) error {
	sshBin, err := exec.LookPath("ssh")
	if err != nil {
		return fmt.Errorf("binário ssh não encontrado no PATH")
	}

	var dir, keyPath string
	if len(keyPEM) > 0 {
		dir, keyPath, err = MaterializeEphemeralKey(keyPEM)
		if err != nil {
			return err
		}
		m.trackDir(dir)
	}

	sshArgs, err := BuildSSHArgs(server, keyPath)
	if err != nil {
		if dir != "" {
			m.removeDir(dir)
		}
		return err
	}

	spec, err := resolveTerminalCommand(sshBin, sshArgs)
	if err != nil {
		if dir != "" {
			m.removeDir(dir)
		}
		return err
	}

	cmd := exec.Command(spec.binary, spec.args...)
	if err := cmd.Start(); err != nil {
		if dir != "" {
			m.removeDir(dir)
		}
		return fmt.Errorf("abrir terminal SSH (%s): %w", filepath.Base(spec.binary), err)
	}

	if dir != "" {
		go func() {
			if spec.waitsOnExit {
				_ = cmd.Wait()
				m.removeDir(dir)
			} else {
				// Non-blocking terminal launcher: keep briefly for handshake, then remove.
				time.Sleep(60 * time.Second)
				m.removeDir(dir)
			}
		}()
	} else {
		go func() {
			_ = cmd.Wait()
		}()
	}

	return nil
}

// buildAuthMethods constructs in-memory SSH auth methods (never writing keys or passphrases to disk).
func buildAuthMethods(keyPEM []byte, passphrase string) ([]ssh.AuthMethod, func(), error) {
	cleanup := func() {}
	if len(keyPEM) > 0 {
		var signer ssh.Signer
		var err error
		if passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(keyPEM, []byte(passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(keyPEM)
			var missing *ssh.PassphraseMissingError
			if errors.As(err, &missing) {
				return nil, cleanup, fmt.Errorf("a chave vinculada exige passphrase: cadastre a passphrase no Cofre de Chaves")
			}
		}
		if err != nil {
			return nil, cleanup, fmt.Errorf("chave privada ou passphrase inválida para SSH")
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, cleanup, nil
	}

	// Fallback to local SSH agent when no explicit KeyAsset is linked.
	sock := strings.TrimSpace(os.Getenv("SSH_AUTH_SOCK"))
	if sock == "" {
		return nil, cleanup, fmt.Errorf("nenhuma chave vinculada ao servidor e SSH_AUTH_SOCK não disponível")
	}
	conn, err := net.DialTimeout("unix", sock, 3*time.Second)
	if err != nil {
		return nil, cleanup, fmt.Errorf("conectar ao ssh-agent: %w", err)
	}
	agentClient := agent.NewClient(conn)
	return []ssh.AuthMethod{ssh.PublicKeysCallback(agentClient.Signers)}, func() { _ = conn.Close() }, nil
}

func loadKnownHostsCallback() (ssh.HostKeyCallback, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("localizar diretório home para known_hosts: %w", err)
	}
	khPath := filepath.Join(home, ".ssh", "known_hosts")
	if _, err := os.Stat(khPath); err != nil {
		return nil, fmt.Errorf("arquivo ~/.ssh/known_hosts não encontrado; conecte via 'Abrir SSH' primeiro para validar e confiar na impressão digital do host")
	}
	cb, err := knownhosts.New(khPath)
	if err != nil {
		return nil, fmt.Errorf("ler ~/.ssh/known_hosts: %w", err)
	}
	return cb, nil
}

func wrapHostKeyError(err error) error {
	var keyErr *knownhosts.KeyError
	if errors.As(err, &keyErr) {
		if len(keyErr.Want) > 0 {
			return fmt.Errorf("ALERTA DE SEGURANÇA: a chave do servidor mudou em relação ao ~/.ssh/known_hosts. Conexão abortada")
		}
		return fmt.Errorf("host ainda não confiado em ~/.ssh/known_hosts. Clique em 'Abrir SSH' primeiro para confirmar o fingerprint do servidor")
	}
	return err
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// StartDeploy executes server.DeployCmd via in-memory Go SSH client and streams stdout/stderr lines.
// Critical server confirmation is enforced by the caller (app.go) before invoking this method.
func (m *Manager) StartDeploy(
	parentCtx context.Context,
	server model.ServerProfile,
	keyPEM []byte,
	passphrase string,
	emitLog func(model.DeployLogEvent),
	emitDone func(model.DeployDoneEvent),
) (model.DeployStartResult, error) {
	host, err := db.ValidateSSHHost(server.Host)
	if err != nil {
		return model.DeployStartResult{}, err
	}
	user, err := db.ValidateSSHUser(server.User)
	if err != nil {
		return model.DeployStartResult{}, err
	}
	if strings.TrimSpace(server.DeployCmd) == "" {
		return model.DeployStartResult{}, fmt.Errorf("este servidor não possui comando de deploy configurado")
	}
	port := server.Port
	if port == 0 {
		port = 22
	}

	// Copy key bytes so caller can zero its buffer safely while handshake runs.
	keyCopy := make([]byte, len(keyPEM))
	copy(keyCopy, keyPEM)

	authMethods, authCleanup, err := buildAuthMethods(keyCopy, passphrase)
	keyvault.ZeroBytes(keyCopy)
	if err != nil {
		authCleanup()
		return model.DeployStartResult{}, err
	}

	hostKeyCB, err := loadKnownHostsCallback()
	if err != nil {
		authCleanup()
		return model.DeployStartResult{}, err
	}

	runID := uuid.NewString()
	startedAt := nowISO()
	runCtx, cancel := context.WithCancel(parentCtx)
	entry := &activeDeploy{cancel: cancel}

	m.mu.Lock()
	m.deploys[runID] = entry
	m.mu.Unlock()

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		defer func() {
			cancel()
			authCleanup()
			m.mu.Lock()
			delete(m.deploys, runID)
			m.mu.Unlock()
		}()

		addr := net.JoinHostPort(host, strconv.Itoa(port))
		emitLog(model.DeployLogEvent{
			RunID:     runID,
			ServerID:  server.ID,
			Stream:    "system",
			Line:      fmt.Sprintf("Conectando a %s@%s...", user, addr),
			Timestamp: nowISO(),
		})

		dialer := net.Dialer{Timeout: 15 * time.Second}
		rawConn, err := dialer.DialContext(runCtx, "tcp", addr)
		if err != nil {
			status := "failed"
			if m.isCancelled(entry, runCtx) {
				status = "cancelled"
			}
			emitDone(model.DeployDoneEvent{
				RunID:      runID,
				ServerID:   server.ID,
				Status:     status,
				ExitCode:   -1,
				Error:      fmt.Sprintf("falha de conexão TCP: %s", err.Error()),
				FinishedAt: nowISO(),
			})
			return
		}

		m.mu.Lock()
		if entry.cancelled || runCtx.Err() != nil {
			m.mu.Unlock()
			_ = rawConn.Close()
			emitDone(model.DeployDoneEvent{
				RunID:      runID,
				ServerID:   server.ID,
				Status:     "cancelled",
				ExitCode:   -1,
				Error:      "execução cancelada pelo usuário",
				FinishedAt: nowISO(),
			})
			return
		}
		entry.rawConn = rawConn
		m.mu.Unlock()

		sshCfg := &ssh.ClientConfig{
			User:            user,
			Auth:            authMethods,
			HostKeyCallback: hostKeyCB,
			Timeout:         15 * time.Second,
		}

		sshConn, chans, reqs, err := ssh.NewClientConn(rawConn, addr, sshCfg)
		if err != nil {
			_ = rawConn.Close()
			wrapped := wrapHostKeyError(err)
			status := "failed"
			if m.isCancelled(entry, runCtx) {
				status = "cancelled"
			}
			emitDone(model.DeployDoneEvent{
				RunID:      runID,
				ServerID:   server.ID,
				Status:     status,
				ExitCode:   -1,
				Error:      wrapped.Error(),
				FinishedAt: nowISO(),
			})
			return
		}

		client := ssh.NewClient(sshConn, chans, reqs)
		m.mu.Lock()
		if entry.cancelled || runCtx.Err() != nil {
			m.mu.Unlock()
			_ = client.Close()
			emitDone(model.DeployDoneEvent{
				RunID:      runID,
				ServerID:   server.ID,
				Status:     "cancelled",
				ExitCode:   -1,
				Error:      "execução cancelada pelo usuário",
				FinishedAt: nowISO(),
			})
			return
		}
		entry.client = client
		m.mu.Unlock()
		defer client.Close()

		session, err := client.NewSession()
		if err != nil {
			status := "failed"
			errMsg := fmt.Sprintf("abrir sessão SSH: %s", err.Error())
			if m.isCancelled(entry, runCtx) {
				status = "cancelled"
				errMsg = "execução cancelada pelo usuário"
			}
			emitDone(model.DeployDoneEvent{
				RunID:      runID,
				ServerID:   server.ID,
				Status:     status,
				ExitCode:   -1,
				Error:      errMsg,
				FinishedAt: nowISO(),
			})
			return
		}
		m.mu.Lock()
		if entry.cancelled || runCtx.Err() != nil {
			m.mu.Unlock()
			_ = session.Close()
			emitDone(model.DeployDoneEvent{
				RunID:      runID,
				ServerID:   server.ID,
				Status:     "cancelled",
				ExitCode:   -1,
				Error:      "execução cancelada pelo usuário",
				FinishedAt: nowISO(),
			})
			return
		}
		entry.session = session
		m.mu.Unlock()
		defer session.Close()

		stdout, err := session.StdoutPipe()
		if err != nil {
			emitDone(model.DeployDoneEvent{
				RunID:      runID,
				ServerID:   server.ID,
				Status:     "failed",
				ExitCode:   -1,
				Error:      fmt.Sprintf("stdout pipe: %s", err.Error()),
				FinishedAt: nowISO(),
			})
			return
		}
		stderr, err := session.StderrPipe()
		if err != nil {
			emitDone(model.DeployDoneEvent{
				RunID:      runID,
				ServerID:   server.ID,
				Status:     "failed",
				ExitCode:   -1,
				Error:      fmt.Sprintf("stderr pipe: %s", err.Error()),
				FinishedAt: nowISO(),
			})
			return
		}

		if m.isCancelled(entry, runCtx) {
			emitDone(model.DeployDoneEvent{
				RunID:      runID,
				ServerID:   server.ID,
				Status:     "cancelled",
				ExitCode:   -1,
				Error:      "execução cancelada pelo usuário",
				FinishedAt: nowISO(),
			})
			return
		}

		emitLog(model.DeployLogEvent{
			RunID:     runID,
			ServerID:  server.ID,
			Stream:    "system",
			Line:      "$ " + server.DeployCmd,
			Timestamp: nowISO(),
		})

		if err := session.Start(server.DeployCmd); err != nil {
			emitDone(model.DeployDoneEvent{
				RunID:      runID,
				ServerID:   server.ID,
				Status:     "failed",
				ExitCode:   -1,
				Error:      fmt.Sprintf("iniciar comando remoto: %s", err.Error()),
				FinishedAt: nowISO(),
			})
			return
		}

		var wg sync.WaitGroup
		streamReader := func(r io.Reader, name string) {
			defer wg.Done()
			scanner := bufio.NewScanner(r)
			scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
			for scanner.Scan() {
				emitLog(model.DeployLogEvent{
					RunID:     runID,
					ServerID:  server.ID,
					Stream:    name,
					Line:      scanner.Text(),
					Timestamp: nowISO(),
				})
			}
		}
		wg.Add(2)
		go streamReader(stdout, "stdout")
		go streamReader(stderr, "stderr")

		waitErr := session.Wait()
		wg.Wait()

		done := model.DeployDoneEvent{
			RunID:      runID,
			ServerID:   server.ID,
			FinishedAt: nowISO(),
		}
		switch {
		case runCtx.Err() != nil:
			done.Status = "cancelled"
			done.ExitCode = -1
			done.Error = "execução cancelada pelo usuário"
		case waitErr == nil:
			done.Status = "success"
			done.ExitCode = 0
		default:
			done.Status = "failed"
			var exitErr *ssh.ExitError
			if errors.As(waitErr, &exitErr) {
				done.ExitCode = exitErr.ExitStatus()
				done.Error = fmt.Sprintf("processo encerrado com código %d", exitErr.ExitStatus())
			} else {
				done.ExitCode = -1
				done.Error = waitErr.Error()
			}
		}
		emitDone(done)
	}()

	return model.DeployStartResult{
		RunID:      runID,
		ServerID:   server.ID,
		ServerName: server.Name,
		StartedAt:  startedAt,
	}, nil
}
