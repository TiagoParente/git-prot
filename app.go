package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"gitprot/internal/cliops"
	"gitprot/internal/db"
	"gitprot/internal/envcheck"
	"gitprot/internal/github"
	"gitprot/internal/gitops"
	"gitprot/internal/ideops"
	"gitprot/internal/keyvault"
	"gitprot/internal/model"
	"gitprot/internal/scanner"
	"gitprot/internal/sshops"
	"gitprot/internal/updater"
	"gitprot/internal/vault"
)

//go:embed VERSION
var embeddedVersion string

// App exposes Phase 1, Phase 2 & Phase 3 backend operations as typed Wails bindings.
type App struct {
	ctx           context.Context
	vault         *vault.Manager
	ghClient      *github.Client
	ssh           *sshops.Manager
	updater       *updater.Client
	startupErr    error
	updateMu      sync.Mutex
	updating      bool
	sessionMu     sync.Mutex
	sessionEpoch  uint64
	drainingEpoch uint64
	locking       bool
	sessionCtx    context.Context
	sessionCancel context.CancelFunc
	cleanup       func()
	trayMu        sync.Mutex
	trayStop      func()
	trayAvailable bool
	trayShutdown  bool
	trayQuitting  atomic.Bool
}

func (a *App) beginSession() {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.sessionCancel != nil {
		a.sessionCancel()
	}
	base := a.ctx
	if base == nil {
		base = context.Background()
	}
	a.sessionEpoch++
	a.drainingEpoch = 0
	a.locking = false
	a.sessionCtx, a.sessionCancel = context.WithCancel(base)
}

func (a *App) emitIfSessionActive(epoch uint64, eventName string, payload any) {
	a.sessionMu.Lock()
	active := a.ctx != nil && !a.locking && a.sessionEpoch == epoch && a.vault.State() == model.VaultUnlocked
	ctx := a.ctx
	a.sessionMu.Unlock()
	if active && ctx != nil {
		runtime.EventsEmit(ctx, eventName, payload)
	}
}

func (a *App) startup(ctx context.Context) {
	a.sessionMu.Lock()
	a.ctx = ctx
	a.sessionMu.Unlock()
	state, err := a.vault.Startup()
	a.startupErr = err
	if state == model.VaultUnlocked {
		a.beginSession()
	}
	a.startTray()
}

func (a *App) shutdown(_ context.Context) {
	defer a.stopTray()
	a.sessionMu.Lock()
	a.locking = true
	a.drainingEpoch = a.sessionEpoch
	a.sessionEpoch++
	cancel := a.sessionCancel
	a.sessionCancel = nil
	a.sessionMu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.ssh.Cleanup()
	a.ssh.WaitDeploys(1 * time.Second)
	_ = a.vault.Lock()
	if a.cleanup != nil {
		a.cleanup()
	}
	a.sessionMu.Lock()
	a.drainingEpoch = 0
	a.locking = false
	a.sessionMu.Unlock()
}

func (a *App) buildStatus(err error) model.VaultStatus {
	gitReady, gitVer := scanner.CheckGit()
	status := model.VaultStatus{
		State:      a.vault.State(),
		DBPath:     a.vault.DBPath(),
		GitReady:   gitReady,
		GitVersion: gitVer,
		AppVersion: strings.TrimSpace(embeddedVersion),
	}
	if err != nil {
		status.Error = err.Error()
	}
	return status
}

// GetVaultStatus returns the current state of the vault and Git CLI availability.
func (a *App) GetVaultStatus() model.VaultStatus {
	return a.buildStatus(a.startupErr)
}

// InitVault bootstraps the SQLCipher DB, stores the master key in the OS keyring,
// and returns the one-time Recovery Key.
func (a *App) InitVault() (model.InitVaultResult, error) {
	recoveryKey, err := a.vault.Initialize()
	if err != nil {
		return model.InitVaultResult{}, err
	}
	a.startupErr = nil
	a.beginSession()
	return model.InitVaultResult{
		Status:      a.buildStatus(nil),
		RecoveryKey: recoveryKey,
	}, nil
}

// LockVault closes the decrypted DB handle and hides sensitive state behind the lock screen.
func (a *App) LockVault() (model.VaultStatus, error) {
	a.sessionMu.Lock()
	a.locking = true
	a.drainingEpoch = a.sessionEpoch
	a.sessionEpoch++
	cancel := a.sessionCancel
	a.sessionCancel = nil
	a.sessionMu.Unlock()

	if cancel != nil {
		cancel()
	}
	a.ssh.Cleanup()
	a.ssh.WaitDeploys(2 * time.Second)
	err := a.vault.Lock()

	a.sessionMu.Lock()
	a.drainingEpoch = 0
	a.locking = false
	a.sessionMu.Unlock()

	status := a.buildStatus(err)
	if ctx := a.getAppContext(); ctx != nil {
		runtime.EventsEmit(ctx, "vault:locked", status)
	}
	return status, err
}

func (a *App) getUpdater() *updater.Client {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	if a.updater == nil {
		a.updater = updater.NewClient()
	}
	return a.updater
}

// CheckForUpdates checks the public GitHub Releases API for a newer version of gitProt.
// Does not require the local vault to be unlocked.
func (a *App) CheckForUpdates() (model.UpdateInfo, error) {
	ctx := a.getAppContext()
	if ctx == nil {
		ctx = context.Background()
	}
	return a.getUpdater().CheckLatest(ctx, strings.TrimSpace(embeddedVersion))
}

// InstallUpdate downloads, verifies SHA-256, installs the latest Linux .deb via pkexec dpkg -i,
// relaunches gitProt, and closes the running instance.
func (a *App) InstallUpdate() error {
	a.updateMu.Lock()
	if a.updating {
		a.updateMu.Unlock()
		return fmt.Errorf("atualização já está em andamento")
	}
	a.updating = true
	if a.updater == nil {
		a.updater = updater.NewClient()
	}
	upd := a.updater
	a.updateMu.Unlock()
	defer func() {
		a.updateMu.Lock()
		a.updating = false
		a.updateMu.Unlock()
	}()

	emit := func(stage, message string) {
		if ctx := a.getAppContext(); ctx != nil {
			runtime.EventsEmit(ctx, "updater:status", model.UpdateStatusEvent{
				Stage:   stage,
				Message: message,
			})
		}
	}

	ctx := a.getAppContext()
	if ctx == nil {
		ctx = context.Background()
	}

	info, err := upd.CheckLatest(ctx, strings.TrimSpace(embeddedVersion))
	if err != nil {
		emit("error", err.Error())
		return err
	}
	if !info.UpdateAvailable {
		return fmt.Errorf("você já está na versão mais recente (v%s)", info.CurrentVersion)
	}
	if !info.CanAutoInstall {
		err := fmt.Errorf("instalação automática indisponível neste ambiente (use o link da release)")
		emit("error", err.Error())
		return err
	}

	debPath, tmpDir, err := upd.DownloadAndVerify(ctx, info, emit)
	if err != nil {
		emit("error", err.Error())
		return err
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()

	emit("installing", "Solicitando permissão do sistema para instalar…")
	if err := updater.InstallDeb(ctx, debPath); err != nil {
		emit("error", err.Error())
		return err
	}

	emit("restarting", fmt.Sprintf("Atualizado para v%s. Reiniciando…", info.LatestVersion))
	a.trayQuitting.Store(true)
	if err := updater.RelaunchApp(); err != nil {
		a.trayQuitting.Store(false)
		emit("error", fmt.Sprintf("Instalado, mas não foi possível reiniciar automaticamente: %v", err))
		return err
	}
	if c := a.getAppContext(); c != nil {
		go func() {
			time.Sleep(350 * time.Millisecond)
			runtime.Quit(c)
		}()
	}
	return nil
}

// UnlockVaultWithKeyring tries to unlock the vault using the key stored in the OS keyring.
func (a *App) UnlockVaultWithKeyring() (model.VaultStatus, error) {
	err := a.vault.UnlockWithKeyring()
	if err != nil {
		return a.buildStatus(err), err
	}
	a.startupErr = nil
	a.beginSession()
	return a.buildStatus(nil), nil
}

// UnlockVaultWithRecoveryKey unlocks the vault with the user's Recovery Key and restores it to the OS keyring.
func (a *App) UnlockVaultWithRecoveryKey(recoveryKey string) (model.VaultStatus, error) {
	err := a.vault.UnlockWithRecoveryKey(recoveryKey)
	if err != nil {
		return a.buildStatus(err), err
	}
	a.startupErr = nil
	a.beginSession()
	return a.buildStatus(nil), nil
}

// --- Workspaces (multi-GitHub separation) ---

// ListWorkspaces returns all configured workspaces.
func (a *App) ListWorkspaces() ([]model.Workspace, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	return store.ListWorkspaces()
}

// CreateWorkspace creates a new workspace.
func (a *App) CreateWorkspace(input model.WorkspaceInput) (model.Workspace, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.Workspace{}, err
	}
	return store.CreateWorkspace(input)
}

// UpdateWorkspace edits a workspace's name, description, and color.
func (a *App) UpdateWorkspace(id string, input model.WorkspaceInput) (model.Workspace, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.Workspace{}, err
	}
	return store.UpdateWorkspace(id, input)
}

// DeleteWorkspace removes a workspace (migrating its groups/repos to another workspace) and clears its PAT.
func (a *App) DeleteWorkspace(id string) error {
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	if err := store.DeleteWorkspace(id); err != nil {
		return err
	}
	if err := a.vault.DeleteSecret(vault.GitHubPATAccount(id)); err != nil {
		return fmt.Errorf("workspace removido, mas falhou ao excluir o PAT do Keyring: %w", err)
	}
	return nil
}

// --- Scanner & Import ---

// SelectRootDirectory opens a native OS folder picker dialog.
func (a *App) SelectRootDirectory() (string, error) {
	return a.SelectDirectory("")
}

// SelectDirectory opens a native OS folder picker dialog starting at defaultDir when valid.
func (a *App) SelectDirectory(defaultDir string) (string, error) {
	ctx, _, err := a.activeSessionContext()
	if err != nil {
		return "", err
	}
	return a.openDirectoryDialog(ctx, "Selecionar pasta raiz de repositórios", defaultDir)
}

// ListDirectories returns sorted subdirectories inside rawPath (defaults to user home when empty)
// for the deterministic in-app folder picker.
func (a *App) ListDirectories(rawPath string) (model.DirListResult, error) {
	if _, _, err := a.activeSessionContext(); err != nil {
		return model.DirListResult{}, err
	}
	return listDirectories(rawPath)
}

func listDirectories(rawPath string) (model.DirListResult, error) {
	target := strings.TrimSpace(rawPath)
	if target == "" {
		home, err := os.UserHomeDir()
		if err != nil || strings.TrimSpace(home) == "" {
			return model.DirListResult{}, fmt.Errorf("não foi possível obter a pasta home do usuário")
		}
		target = home
	}
	resolved, err := gitops.ValidateDestRoot(target)
	if err != nil {
		return model.DirListResult{}, err
	}

	entries, err := os.ReadDir(resolved)
	if err != nil {
		return model.DirListResult{}, fmt.Errorf("ler pasta %s: %w", resolved, err)
	}

	dirs := make([]model.DirEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(resolved, name)
		isDir := entry.IsDir()
		if !isDir && entry.Type()&os.ModeSymlink != 0 {
			if info, sErr := os.Stat(full); sErr == nil && info.IsDir() {
				isDir = true
			}
		}
		if !isDir {
			continue
		}
		dirs = append(dirs, model.DirEntry{
			Name: name,
			Path: full,
		})
	}
	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})

	parent := filepath.Dir(resolved)
	if parent == resolved {
		parent = ""
	}
	return model.DirListResult{
		Current: resolved,
		Parent:  parent,
		Dirs:    dirs,
	}, nil
}

// ScanDirectory discovers Git repositories under rootPath and suggests prefix-based groups.
func (a *App) ScanDirectory(rootPath string) (model.ScanResult, error) {
	if _, _, err := a.activeSessionContext(); err != nil {
		return model.ScanResult{}, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.ScanResult{}, err
	}
	resolved, err := gitops.ValidateDestRoot(rootPath)
	if err != nil {
		return model.ScanResult{}, err
	}
	existing, err := store.ListLocalPaths()
	if err != nil {
		return model.ScanResult{}, err
	}
	return scanner.Scan(resolved, existing)
}

// ImportRepositories persists user-confirmed scan entries idempotently.
func (a *App) ImportRepositories(items []model.ImportRepoInput) (model.ImportResult, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.ImportResult{}, err
	}
	return store.ImportRepositories(items)
}

// --- Groups ---

// ListGroups returns SystemGroups inside workspaceID (all when empty).
func (a *App) ListGroups(workspaceID string) ([]model.SystemGroup, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	return store.ListGroups(workspaceID)
}

// CreateGroup creates a new SystemGroup.
func (a *App) CreateGroup(input model.GroupInput) (model.SystemGroup, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.SystemGroup{}, err
	}
	return store.CreateGroup(input)
}

// UpdateGroup renames or updates a SystemGroup.
func (a *App) UpdateGroup(id string, input model.GroupInput) (model.SystemGroup, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.SystemGroup{}, err
	}
	return store.UpdateGroup(id, input)
}

// ReorderGroups persists the new drag-and-drop order of groups in a workspace.
func (a *App) ReorderGroups(workspaceID string, orderedIDs []string) error {
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	return store.ReorderGroups(workspaceID, orderedIDs)
}

// DeleteGroup removes a SystemGroup after enforcing confirmation and exclusive key scope choices in the backend.
// Associated repositories move to "Sem Grupo" (disk untouched); docs and servers are removed in cascade.
func (a *App) DeleteGroup(id, confirmText, keyAction string) error {
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	summary, err := store.DeleteGroupConfirmed(id, confirmText, keyAction)
	if err != nil {
		return err
	}

	var cleanupErrs []error
	for _, rec := range summary.DeletedKeys {
		if err := keyvault.RemoveFile(a.vault.KeysDir(), rec.VaultPath); err != nil {
			cleanupErrs = append(cleanupErrs, fmt.Errorf("falhou ao remover arquivo cifrado de %q: %w", rec.Asset.Name, err))
		}
		if rec.PassphraseKeyringRef != "" {
			if err := a.vault.DeleteSecret(rec.PassphraseKeyringRef); err != nil {
				cleanupErrs = append(cleanupErrs, fmt.Errorf("falhou ao excluir passphrase de %q do Keyring: %w", rec.Asset.Name, err))
			}
		}
	}

	gid := summary.GroupID
	status := "ok"
	if len(cleanupErrs) > 0 {
		status = "partial"
	}
	a.recordAudit(store, db.AuditInput{
		Action:     "group.delete",
		Category:   "settings",
		GroupID:    &gid,
		GroupName:  summary.GroupName,
		TargetName: summary.GroupName,
		Status:     status,
		Detail: fmt.Sprintf(
			"repos=%d docs=%d servers=%d critical_servers=%d exclusive_keys=%d key_action=%s",
			summary.ReposCount,
			summary.DocsCount,
			summary.ServersCount,
			summary.CriticalServersCount,
			summary.ExclusiveKeysCount,
			summary.KeyAction,
		),
	})

	if len(cleanupErrs) > 0 {
		return fmt.Errorf("grupo excluído com erro(s) na limpeza de chaves: %w", errors.Join(cleanupErrs...))
	}
	return nil
}

// --- Repositories ---

// ListRepositories returns tracked repositories inside workspaceID (all when empty).
func (a *App) ListRepositories(workspaceID string) ([]model.Repository, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	return store.ListRepositories(workspaceID)
}

// UpdateRepository updates a repository's group, name, role_label, color, and tags.
func (a *App) UpdateRepository(id string, input model.RepoUpdateInput) (model.Repository, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.Repository{}, err
	}
	return store.UpdateRepository(id, input)
}

// RemoveRepository removes a repository from gitProt without touching files on disk.
func (a *App) RemoveRepository(id string) error {
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	return store.RemoveRepository(id)
}

// --- Phase 2: Git Status & Sync All ---

// RefreshGroupLocalStatus refreshes local branch, ahead/behind, and pending changes offline.
func (a *App) RefreshGroupLocalStatus(groupID string) ([]model.RepoSyncStatus, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	repos, err := store.ListRepositoriesByGroup(groupID)
	if err != nil {
		return nil, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	results := make([]model.RepoSyncStatus, 0, len(repos))
	for _, repo := range repos {
		local, localErr := gitops.GetLocalStatus(ctx, repo.LocalPath)
		st := model.RepoSyncStatus{
			RepoID:        repo.ID,
			RepoName:      repo.Name,
			CurrentBranch: repo.CurrentBranch,
			AheadCount:    repo.AheadCount,
			BehindCount:   repo.BehindCount,
			DirtyCount:    repo.DirtyCount,
			Error:         repo.LastError,
		}
		if localErr != nil {
			msg := gitops.RedactSecrets(strings.TrimSpace(strings.ReplaceAll(localErr.Error(), "\n", " ")))
			if len(msg) > 320 {
				msg = msg[:320] + "..."
			}
			st.Error = msg
		} else {
			st.CurrentBranch = local.CurrentBranch
			st.AheadCount = local.AheadCount
			st.BehindCount = local.BehindCount
			st.DirtyCount = local.DirtyCount
			st.Error = ""
		}
		_ = store.UpdateRepoGitStatus(st, false)
		results = append(results, st)
	}
	return results, nil
}

// SyncRepository runs git fetch --all --prune and updates status for a single repository.
func (a *App) SyncRepository(repoID string) (model.RepoSyncStatus, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.RepoSyncStatus{}, err
	}
	repo, err := store.GetRepository(repoID)
	if err != nil {
		return model.RepoSyncStatus{}, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	st := gitops.FetchAndRefresh(ctx, repo)
	_ = store.UpdateRepoGitStatus(st, st.Error == "")
	return st, nil
}

// SyncGroup runs parallel git fetch --all --prune (max 4 workers) across all repos in a group.
func (a *App) SyncGroup(groupID string) (model.GroupSyncResult, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.GroupSyncResult{}, err
	}
	repos, err := store.ListRepositoriesByGroup(groupID)
	if err != nil {
		return model.GroupSyncResult{}, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	results := gitops.SyncRepositories(ctx, repos, 4)
	out := model.GroupSyncResult{
		GroupID: groupID,
		Total:   len(results),
		Results: results,
	}
	for _, st := range results {
		_ = store.UpdateRepoGitStatus(st, st.Error == "")
		if st.Error != "" {
			out.Failed++
		} else {
			out.Succeeded++
		}
	}
	return out, nil
}

// SyncWorkspace runs parallel git fetch --all --prune (max 4 workers) across all repos in a workspace.
func (a *App) SyncWorkspace(workspaceID string) (model.WorkspaceSyncResult, error) {
	ctx, epoch, err := a.activeSessionContext()
	if err != nil {
		return model.WorkspaceSyncResult{}, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.WorkspaceSyncResult{}, err
	}
	wsID := strings.TrimSpace(workspaceID)
	exists, err := store.WorkspaceExists(wsID)
	if err != nil {
		return model.WorkspaceSyncResult{}, err
	}
	if !exists {
		return model.WorkspaceSyncResult{}, fmt.Errorf("workspace não encontrado")
	}
	repos, err := store.ListRepositories(wsID)
	if err != nil {
		return model.WorkspaceSyncResult{}, err
	}

	results := gitops.SyncRepositories(ctx, repos, 4)
	if !a.isSessionActive(epoch) || ctx.Err() != nil {
		return model.WorkspaceSyncResult{}, fmt.Errorf("sincronização interrompida: cofre bloqueado")
	}
	out := model.WorkspaceSyncResult{
		WorkspaceID: wsID,
		Total:       len(results),
		Results:     results,
	}
	for _, st := range results {
		if !a.isSessionActive(epoch) || ctx.Err() != nil {
			return model.WorkspaceSyncResult{}, fmt.Errorf("sincronização interrompida: cofre bloqueado")
		}
		_ = store.UpdateRepoGitStatus(st, st.Error == "")
		if st.Error != "" {
			out.Failed++
		} else {
			out.Succeeded++
		}
	}
	return out, nil
}

// --- Phase 2: Per-Workspace GitHub PAT & Offline IssueCache ---

// GetGitHubPATStatus reports whether a PAT is saved in the OS keyring for workspaceID.
func (a *App) GetGitHubPATStatus(workspaceID string) (model.GitHubPATStatus, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.GitHubPATStatus{}, err
	}
	wsID := strings.TrimSpace(workspaceID)
	exists, err := store.WorkspaceExists(wsID)
	if err != nil || !exists {
		return model.GitHubPATStatus{}, fmt.Errorf("workspace inválido")
	}
	_, err = a.vault.GetSecret(vault.GitHubPATAccount(wsID))
	if err != nil {
		if vault.IsNotFound(err) {
			return model.GitHubPATStatus{WorkspaceID: wsID, Configured: false}, nil
		}
		return model.GitHubPATStatus{}, err
	}
	return model.GitHubPATStatus{WorkspaceID: wsID, Configured: true}, nil
}

// SaveGitHubPAT stores a workspace's GitHub Personal Access Token strictly inside the OS keyring.
func (a *App) SaveGitHubPAT(workspaceID, token string) (model.GitHubPATStatus, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.GitHubPATStatus{}, err
	}
	wsID := strings.TrimSpace(workspaceID)
	exists, err := store.WorkspaceExists(wsID)
	if err != nil || !exists {
		return model.GitHubPATStatus{}, fmt.Errorf("workspace inválido")
	}
	clean := strings.TrimSpace(token)
	if clean == "" {
		return model.GitHubPATStatus{}, fmt.Errorf("token não pode ser vazio")
	}
	if err := a.vault.SetSecret(vault.GitHubPATAccount(wsID), clean); err != nil {
		return model.GitHubPATStatus{}, err
	}
	return model.GitHubPATStatus{WorkspaceID: wsID, Configured: true}, nil
}

// DeleteGitHubPAT removes a workspace's GitHub PAT from the OS keyring.
func (a *App) DeleteGitHubPAT(workspaceID string) error {
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	wsID := strings.TrimSpace(workspaceID)
	exists, err := store.WorkspaceExists(wsID)
	if err != nil || !exists {
		return fmt.Errorf("workspace inválido")
	}
	return a.vault.DeleteSecret(vault.GitHubPATAccount(wsID))
}

// SyncGroupIssues fetches GitHub issues (ignoring PRs) for every GitHub repo in groupID using the group's workspace PAT.
func (a *App) SyncGroupIssues(groupID string) (model.IssueSyncResult, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.IssueSyncResult{}, err
	}
	group, err := store.GetGroup(groupID)
	if err != nil {
		return model.IssueSyncResult{}, err
	}
	repos, err := store.ListRepositoriesByGroup(groupID)
	if err != nil {
		return model.IssueSyncResult{}, err
	}
	return a.syncIssuesForRepos(store, group.WorkspaceID, groupID, repos)
}

// SyncWorkspaceIssues fetches GitHub issues (ignoring PRs) for every GitHub repo in workspaceID using the workspace PAT.
func (a *App) SyncWorkspaceIssues(workspaceID string) (model.IssueSyncResult, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.IssueSyncResult{}, err
	}
	wsID := strings.TrimSpace(workspaceID)
	exists, err := store.WorkspaceExists(wsID)
	if err != nil {
		return model.IssueSyncResult{}, err
	}
	if !exists {
		return model.IssueSyncResult{}, fmt.Errorf("workspace não encontrado")
	}
	repos, err := store.ListRepositories(wsID)
	if err != nil {
		return model.IssueSyncResult{}, err
	}
	return a.syncIssuesForRepos(store, wsID, "", repos)
}

func (a *App) syncIssuesForRepos(store *db.Store, wsID, groupID string, repos []model.Repository) (model.IssueSyncResult, error) {
	syncedAt := time.Now().UTC().Format(time.RFC3339)
	res := model.IssueSyncResult{
		WorkspaceID: wsID,
		GroupID:     groupID,
		SyncedAt:    syncedAt,
	}
	if len(repos) == 0 {
		return res, nil
	}

	ctx, epoch, err := a.activeSessionContext()
	if err != nil {
		return model.IssueSyncResult{}, err
	}

	pat, err := a.vault.GetSecret(vault.GitHubPATAccount(wsID))
	if err != nil {
		if vault.IsNotFound(err) {
			return model.IssueSyncResult{}, fmt.Errorf("nenhum PAT do GitHub configurado para este workspace")
		}
		return model.IssueSyncResult{}, err
	}

	for _, repo := range repos {
		if !a.isSessionActive(epoch) || ctx.Err() != nil {
			return res, fmt.Errorf("sincronização interrompida: cofre bloqueado")
		}
		if repo.WorkspaceID != wsID {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: ignorado por pertencer a outro workspace", repo.Name))
			continue
		}
		ref, parseErr := github.ParseGitHubRepo(repo.RemoteURL)
		if parseErr != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %s", repo.Name, parseErr.Error()))
			continue
		}
		issues, fetchErr := a.ghClient.ListIssues(ctx, pat, ref)
		if fetchErr != nil {
			if !a.isSessionActive(epoch) || ctx.Err() != nil {
				return res, fmt.Errorf("sincronização interrompida: cofre bloqueado")
			}
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %s", repo.Name, fetchErr.Error()))
			continue
		}
		if !a.isSessionActive(epoch) || ctx.Err() != nil {
			return res, fmt.Errorf("sincronização interrompida: cofre bloqueado")
		}
		if upsertErr := store.UpsertIssues(repo.GroupID, repo.ID, issues, syncedAt); upsertErr != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %s", repo.Name, upsertErr.Error()))
			continue
		}
		res.ReposSynced++
		res.IssuesSynced += len(issues)
	}
	return res, nil
}

// ListGroupIssues reads offline-cached issues for groupID with optional filters.
func (a *App) ListGroupIssues(groupID, stateFilter, labelFilter, search string) (model.IssueListResult, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.IssueListResult{}, err
	}
	return store.ListGroupIssues(groupID, stateFilter, labelFilter, search)
}

// ListWorkspaceIssues reads offline-cached issues across all repositories in workspaceID with optional filters.
func (a *App) ListWorkspaceIssues(workspaceID, groupFilter, stateFilter, labelFilter, search string) (model.IssueListResult, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.IssueListResult{}, err
	}
	return store.ListWorkspaceIssues(workspaceID, groupFilter, stateFilter, labelFilter, search)
}

// CountWorkspaceOpenIssues returns the number of cached open issues in workspaceID.
func (a *App) CountWorkspaceOpenIssues(workspaceID string) (int, error) {
	store, err := a.vault.Store()
	if err != nil {
		return 0, err
	}
	return store.CountWorkspaceOpenIssues(workspaceID)
}

// GetIssueDetail fetches the body and comments of a single GitHub issue on demand using the repository's workspace PAT.
func (a *App) GetIssueDetail(repoID string, number int) (model.IssueDetail, error) {
	if number <= 0 {
		return model.IssueDetail{}, fmt.Errorf("número de issue inválido")
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.IssueDetail{}, err
	}
	ctx, epoch, err := a.activeSessionContext()
	if err != nil {
		return model.IssueDetail{}, err
	}
	repo, err := store.GetRepository(strings.TrimSpace(repoID))
	if err != nil {
		return model.IssueDetail{}, err
	}
	ref, err := github.ParseGitHubRepo(repo.RemoteURL)
	if err != nil {
		return model.IssueDetail{}, err
	}
	pat, err := a.vault.GetSecret(vault.GitHubPATAccount(repo.WorkspaceID))
	if err != nil {
		if vault.IsNotFound(err) {
			return model.IssueDetail{}, fmt.Errorf("nenhum PAT do GitHub configurado para este workspace")
		}
		return model.IssueDetail{}, err
	}
	raw, err := a.ghClient.GetIssueDetail(ctx, pat, ref, number)
	if err != nil {
		if !a.isSessionActive(epoch) || ctx.Err() != nil {
			return model.IssueDetail{}, fmt.Errorf("consulta interrompida: cofre bloqueado")
		}
		return model.IssueDetail{}, err
	}
	if !a.isSessionActive(epoch) || ctx.Err() != nil {
		return model.IssueDetail{}, fmt.Errorf("consulta interrompida: cofre bloqueado")
	}
	_ = store.MarkIssueCommentsSeen(repo.ID, number, len(raw.Comments))
	comments := make([]model.IssueComment, 0, len(raw.Comments))
	for _, cm := range raw.Comments {
		comments = append(comments, model.IssueComment{
			ID:        cm.ID,
			Author:    cm.Author,
			Body:      cm.Body,
			HTMLURL:   cm.HTMLURL,
			CreatedAt: cm.CreatedAt,
			UpdatedAt: cm.UpdatedAt,
		})
	}
	return model.IssueDetail{
		Number:    raw.Number,
		Title:     raw.Title,
		State:     raw.State,
		Author:    raw.Author,
		Body:      raw.Body,
		Labels:    raw.Labels,
		Assignees: raw.Assignees,
		HTMLURL:   raw.HTMLURL,
		CreatedAt: raw.CreatedAt,
		UpdatedAt: raw.UpdatedAt,
		Comments:  comments,
	}, nil
}

// --- Phase 2: Commits x Issues Cross-Reference ---

// ListRepoPendingFiles returns local working-tree and index changes for repoID (offline, read-only).
func (a *App) ListRepoPendingFiles(repoID string) (model.PendingFilesResult, error) {
	ctx, epoch, err := a.activeSessionContext()
	if err != nil {
		return model.PendingFilesResult{}, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.PendingFilesResult{}, err
	}
	repo, err := store.GetRepository(repoID)
	if err != nil {
		return model.PendingFilesResult{}, err
	}
	res, err := gitops.ListPendingFiles(ctx, repo.LocalPath)
	if !a.isSessionActive(epoch) {
		return model.PendingFilesResult{}, fmt.Errorf("cofre bloqueado")
	}
	return res, err
}

// ListRepoCommitsWithIssues returns recent local commits annotated with matching cached issues (#123).
func (a *App) ListRepoCommitsWithIssues(repoID string, limit int) ([]model.CommitInfo, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	repo, err := store.GetRepository(repoID)
	if err != nil {
		return nil, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	commits, err := gitops.ListRecentCommits(ctx, repo.LocalPath, limit)
	if err != nil {
		return nil, err
	}

	numSet := make(map[int]struct{})
	numbers := make([]int, 0)
	for _, c := range commits {
		for _, n := range c.IssueRefs {
			if _, ok := numSet[n]; !ok {
				numSet[n] = struct{}{}
				numbers = append(numbers, n)
			}
		}
	}

	resolved, _ := store.ResolveIssuesByNumbers(repo.GroupID, repo.ID, numbers)
	for i := range commits {
		for _, n := range commits[i].IssueRefs {
			if issue, ok := resolved[n]; ok {
				commits[i].MatchedIssues = append(commits[i].MatchedIssues, issue)
			}
		}
	}
	return commits, nil
}

// OpenExternalURL opens a validated https://github.com URL in the user's default browser.
func (a *App) OpenExternalURL(rawURL string) error {
	safeURL, err := github.ValidateGitHubURL(rawURL)
	if err != nil {
		return err
	}
	if a.ctx == nil {
		return fmt.Errorf("contexto da janela não inicializado")
	}
	runtime.BrowserOpenURL(a.ctx, safeURL)
	return nil
}

// OpenDocURL opens a validated http/https URL clicked inside a Markdown document preview.
func (a *App) OpenDocURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.Hostname() == "" {
		return fmt.Errorf("URL inválida ou não permitida")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && scheme != "http" {
		return fmt.Errorf("esquema de URL não permitido: apenas http e https")
	}
	if a.ctx == nil {
		return fmt.Errorf("contexto da janela não inicializado")
	}
	runtime.BrowserOpenURL(a.ctx, parsed.String())
	return nil
}

// --- Phase 3: Dynamic Markdown Docs + FTS5 ---

// ListNoteDocs returns all Markdown documents belonging to groupID.
func (a *App) ListNoteDocs(groupID string) ([]model.NoteDoc, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	return store.ListNoteDocs(groupID)
}

// CreateNoteDoc creates and FTS5-indexes a Markdown document.
func (a *App) CreateNoteDoc(input model.NoteDocInput) (model.NoteDoc, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.NoteDoc{}, err
	}
	return store.CreateNoteDoc(input)
}

// UpdateNoteDoc updates and reindexes a Markdown document.
func (a *App) UpdateNoteDoc(id string, input model.NoteDocInput) (model.NoteDoc, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.NoteDoc{}, err
	}
	return store.UpdateNoteDoc(id, input)
}

// DeleteNoteDoc removes a Markdown document and its FTS5 index entry.
func (a *App) DeleteNoteDoc(id string) error {
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	return store.DeleteNoteDoc(id)
}

// SearchNotes executes a workspace-scoped FTS5 full-text query for the Command Palette (Ctrl+K).
func (a *App) SearchNotes(workspaceID, query string, limit int) ([]model.NoteSearchHit, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	return store.SearchNotes(workspaceID, query, limit)
}

// --- Phase 3: Encrypted Key Vault (KeyAsset) ---

// SelectKeyFile opens a native OS file picker to select an SSH/.pem private key file.
func (a *App) SelectKeyFile() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("contexto da janela não inicializado")
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Selecionar chave privada SSH / .pem",
	})
}

// ImportKeyAsset validates, encrypts (AES-256-GCM), and stores a private key inside the vault (0700/0600).
// Any passphrase is stored strictly in the OS keyring — never in SQLite or logs.
func (a *App) ImportKeyAsset(input model.ImportKeyInput) (model.KeyAsset, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.KeyAsset{}, err
	}
	subkey, err := a.vault.KeySubkey()
	if err != nil {
		return model.KeyAsset{}, err
	}
	defer keyvault.ZeroBytes(subkey)

	pemBytes, err := keyvault.ReadSourceKeyFile(input.SourcePath)
	if err != nil {
		return model.KeyAsset{}, err
	}
	defer keyvault.ZeroBytes(pemBytes)

	meta, err := keyvault.InspectPrivateKey(pemBytes, input.Passphrase)
	if err != nil {
		return model.KeyAsset{}, err
	}

	keyType := strings.TrimSpace(input.KeyType)
	if keyType == "" {
		keyType = meta.DetectedType
	} else {
		keyType = db.NormalizeKeyType(keyType)
	}

	keyID := uuid.NewString()
	// Persist passphrase only when the private key is actually encrypted.
	hasPass := meta.NeedsPassphrase && input.Passphrase != ""
	passRef := ""
	if hasPass {
		passRef = vault.SSHPassphraseAccount(keyID)
		if err := a.vault.SetSecret(passRef, input.Passphrase); err != nil {
			return model.KeyAsset{}, err
		}
	}

	vaultFile, err := keyvault.SaveEncrypted(a.vault.KeysDir(), keyID, subkey, pemBytes)
	if err != nil {
		if passRef != "" {
			_ = a.vault.DeleteSecret(passRef)
		}
		return model.KeyAsset{}, err
	}

	asset, err := store.CreateKeyAsset(
		keyID,
		input.WorkspaceID,
		input.GroupID,
		input.Name,
		keyType,
		vaultFile,
		meta.Fingerprint,
		hasPass,
		passRef,
	)
	if err != nil {
		_ = keyvault.RemoveFile(a.vault.KeysDir(), vaultFile)
		if passRef != "" {
			_ = a.vault.DeleteSecret(passRef)
		}
		return model.KeyAsset{}, err
	}
	a.recordAudit(store, db.AuditInput{
		Action:     "key.import",
		Category:   "key",
		GroupID:    asset.GroupID,
		GroupName:  groupNameForID(store, asset.GroupID),
		TargetName: asset.Name,
		Status:     "ok",
		Detail:     fmt.Sprintf("type=%s fingerprint=%s", asset.KeyType, asset.Fingerprint),
	})
	return asset, nil
}

// ListKeyAssets returns non-secret metadata for keys available in workspaceID (and optionally scoped to groupID).
func (a *App) ListKeyAssets(workspaceID, groupID string) ([]model.KeyAsset, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	return store.ListKeyAssets(workspaceID, groupID)
}

// UpdateKeyPassphrase stores, replaces, or clears the OS-keyring passphrase for an imported key after verifying it.
func (a *App) UpdateKeyPassphrase(keyID, passphrase string) error {
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	subkey, err := a.vault.KeySubkey()
	if err != nil {
		return err
	}
	defer keyvault.ZeroBytes(subkey)

	rec, err := store.GetKeyAssetRecord(keyID)
	if err != nil {
		return err
	}
	pemBytes, err := keyvault.LoadDecrypted(a.vault.KeysDir(), rec.VaultPath, rec.Asset.ID, subkey)
	if err != nil {
		return err
	}
	defer keyvault.ZeroBytes(pemBytes)

	if passphrase == "" {
		if _, err := keyvault.InspectPrivateKey(pemBytes, ""); err != nil {
			return fmt.Errorf("esta chave exige passphrase e não pode ficar sem senha")
		}
		if rec.PassphraseKeyringRef != "" {
			if err := a.vault.DeleteSecret(rec.PassphraseKeyringRef); err != nil {
				return err
			}
		}
		if err := store.UpdateKeyAssetPassphraseMeta(rec.Asset.ID, false, ""); err != nil {
			return err
		}
		a.recordAudit(store, db.AuditInput{
			Action:     "key.passphrase_update",
			Category:   "key",
			GroupID:    rec.Asset.GroupID,
			GroupName:  groupNameForID(store, rec.Asset.GroupID),
			TargetName: rec.Asset.Name,
			Status:     "ok",
			Detail:     "passphrase removida do Keyring",
		})
		return nil
	}

	meta, err := keyvault.InspectPrivateKey(pemBytes, passphrase)
	if err != nil {
		return err
	}
	if !meta.NeedsPassphrase {
		return fmt.Errorf("esta chave não é criptografada; não requer passphrase")
	}
	passRef := vault.SSHPassphraseAccount(rec.Asset.ID)
	if err := a.vault.SetSecret(passRef, passphrase); err != nil {
		return err
	}
	if err := store.UpdateKeyAssetPassphraseMeta(rec.Asset.ID, true, passRef); err != nil {
		return err
	}
	a.recordAudit(store, db.AuditInput{
		Action:     "key.passphrase_update",
		Category:   "key",
		GroupID:    rec.Asset.GroupID,
		GroupName:  groupNameForID(store, rec.Asset.GroupID),
		TargetName: rec.Asset.Name,
		Status:     "ok",
		Detail:     "passphrase atualizada no Keyring",
	})
	return nil
}

// DeleteKeyAsset deletes an unreferenced key asset from SQLite, the encrypted keys directory, and the OS keyring.
func (a *App) DeleteKeyAsset(keyID string) error {
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	rec, err := store.DeleteKeyAsset(keyID)
	if err != nil {
		return err
	}
	var cleanupErrs []error
	if err := keyvault.RemoveFile(a.vault.KeysDir(), rec.VaultPath); err != nil {
		cleanupErrs = append(cleanupErrs, fmt.Errorf("falhou ao remover arquivo cifrado: %w", err))
	}
	if rec.PassphraseKeyringRef != "" {
		if err := a.vault.DeleteSecret(rec.PassphraseKeyringRef); err != nil {
			cleanupErrs = append(cleanupErrs, fmt.Errorf("falhou ao excluir passphrase do Keyring: %w", err))
		}
	}
	a.recordAudit(store, db.AuditInput{
		Action:     "key.delete",
		Category:   "key",
		GroupID:    rec.Asset.GroupID,
		GroupName:  groupNameForID(store, rec.Asset.GroupID),
		TargetName: rec.Asset.Name,
		Status:     "ok",
		Detail:     fmt.Sprintf("fingerprint=%s", rec.Asset.Fingerprint),
	})
	if len(cleanupErrs) > 0 {
		return fmt.Errorf("chave removida do banco com erro(s) de limpeza: %w", errors.Join(cleanupErrs...))
	}
	return nil
}

// --- Phase 3/5: Server Profiles (Workspace N:N), SSH & Controlled Deploy ---

// ListWorkspaceServers returns all server profiles in workspaceID with their linked SystemGroups.
func (a *App) ListWorkspaceServers(workspaceID string) ([]model.ServerProfile, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	return store.ListWorkspaceServers(workspaceID)
}

// ListServerProfiles returns all server profiles linked to groupID.
func (a *App) ListServerProfiles(groupID string) ([]model.ServerProfile, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	return store.ListServerProfiles(groupID)
}

// CreateServerProfile creates a new ServerProfile inside a workspace and links any specified groups.
func (a *App) CreateServerProfile(input model.ServerProfileInput) (model.ServerProfile, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.ServerProfile{}, err
	}
	return store.CreateServerProfile(input)
}

// UpdateServerProfile updates an existing ServerProfile and optionally syncs its group links.
func (a *App) UpdateServerProfile(id string, input model.ServerProfileInput) (model.ServerProfile, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.ServerProfile{}, err
	}
	return store.UpdateServerProfile(id, input)
}

// SaveServerWithOptionalKey imports an inline SSH/.pem key (defaulting to workspace-shared scope)
// and creates or updates the ServerProfile in a single UX step.
// If saving the server fails, the newly imported key is rolled back from SQLite, disk, and OS keyring.
func (a *App) SaveServerWithOptionalKey(id string, input model.ServerProfileInput, inlineKey *model.InlineKeyInput) (model.ServerProfile, error) {
	if _, _, err := a.activeSessionContext(); err != nil {
		return model.ServerProfile{}, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.ServerProfile{}, err
	}

	var createdKeyID string
	if inlineKey != nil && strings.TrimSpace(inlineKey.SourcePath) != "" {
		wsID := strings.TrimSpace(input.WorkspaceID)
		if wsID == "" && strings.TrimSpace(input.GroupID) != "" {
			if g, gErr := store.GetGroup(input.GroupID); gErr == nil {
				wsID = g.WorkspaceID
			}
		}
		if wsID == "" && strings.TrimSpace(id) != "" {
			if existing, sErr := store.GetServerProfile(id); sErr == nil {
				wsID = existing.WorkspaceID
			}
		}
		if wsID == "" {
			return model.ServerProfile{}, fmt.Errorf("workspace_id é obrigatório para importar chave inline")
		}
		keyName := strings.TrimSpace(inlineKey.Name)
		if keyName == "" {
			base := filepath.Base(strings.TrimSpace(inlineKey.SourcePath))
			keyName = strings.TrimSuffix(strings.TrimSuffix(base, ".pem"), ".key")
			if keyName == "" {
				keyName = strings.TrimSpace(input.Name) + "-key"
			}
		}

		var keyGroupID *string
		if strings.EqualFold(strings.TrimSpace(inlineKey.Scope), "group") && strings.TrimSpace(input.GroupID) != "" {
			gID := strings.TrimSpace(input.GroupID)
			keyGroupID = &gID
		}

		asset, importErr := a.ImportKeyAsset(model.ImportKeyInput{
			WorkspaceID: wsID,
			GroupID:     keyGroupID,
			Name:        keyName,
			KeyType:     inlineKey.KeyType,
			SourcePath:  inlineKey.SourcePath,
			Passphrase:  inlineKey.Passphrase,
		})
		if importErr != nil {
			return model.ServerProfile{}, importErr
		}
		createdKeyID = asset.ID
		input.KeyAssetID = &createdKeyID
		if input.WorkspaceID == "" {
			input.WorkspaceID = wsID
		}
	}

	var saved model.ServerProfile
	var saveErr error
	if strings.TrimSpace(id) == "" {
		saved, saveErr = store.CreateServerProfile(input)
	} else {
		saved, saveErr = store.UpdateServerProfile(id, input)
	}
	if saveErr != nil {
		if createdKeyID != "" {
			if rbErr := a.DeleteKeyAsset(createdKeyID); rbErr != nil {
				return model.ServerProfile{}, fmt.Errorf("%w (falha ao reverter chave importada: %v)", saveErr, rbErr)
			}
		}
		return model.ServerProfile{}, saveErr
	}
	return saved, nil
}

// LinkServerToGroup links an existing server profile to a group with optional deploy_cmd and notes overrides.
func (a *App) LinkServerToGroup(serverID, groupID, deployCmd, notes string) error {
	if _, _, err := a.activeSessionContext(); err != nil {
		return err
	}
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	return store.LinkServerToGroup(serverID, groupID, deployCmd, notes)
}

// UnlinkServerFromGroup removes only the group link without deleting the ServerProfile.
func (a *App) UnlinkServerFromGroup(serverID, groupID string) error {
	if _, _, err := a.activeSessionContext(); err != nil {
		return err
	}
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	return store.UnlinkServerFromGroup(serverID, groupID)
}

// DeleteServerProfile deletes a ServerProfile and all its group links, requiring confirmation for critical servers.
func (a *App) DeleteServerProfile(id, confirmText string) error {
	if _, _, err := a.activeSessionContext(); err != nil {
		return err
	}
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	srv, err := store.DeleteServerProfileConfirmed(id, confirmText)
	if err != nil {
		return err
	}
	sid := srv.ID
	var gid *string
	if srv.GroupID != "" {
		g := srv.GroupID
		gid = &g
	}
	a.recordAudit(store, db.AuditInput{
		Action:     "server.delete",
		Category:   "ssh",
		GroupID:    gid,
		GroupName:  groupNameForID(store, gid),
		ServerID:   &sid,
		ServerName: srv.Name,
		TargetName: fmt.Sprintf("%s@%s:%d", srv.User, srv.Host, srv.Port),
		Status:     "ok",
		Detail:     fmt.Sprintf("env=%s critical=%t linked_groups=%d", srv.EnvironmentLabel, srv.IsCritical, len(srv.LinkedGroups)),
	})
	return nil
}

func (a *App) loadServerKeyMaterial(store *db.Store, server model.ServerProfile) ([]byte, string, error) {
	if server.KeyAssetID == nil || strings.TrimSpace(*server.KeyAssetID) == "" {
		return nil, "", nil
	}
	subkey, err := a.vault.KeySubkey()
	if err != nil {
		return nil, "", err
	}
	defer keyvault.ZeroBytes(subkey)

	rec, err := store.GetKeyAssetRecord(*server.KeyAssetID)
	if err != nil {
		return nil, "", err
	}
	pemBytes, err := keyvault.LoadDecrypted(a.vault.KeysDir(), rec.VaultPath, rec.Asset.ID, subkey)
	if err != nil {
		return nil, "", err
	}
	var passphrase string
	if rec.Asset.HasPassphrase && rec.PassphraseKeyringRef != "" {
		passphrase, err = a.vault.GetSecret(rec.PassphraseKeyringRef)
		if err != nil {
			keyvault.ZeroBytes(pemBytes)
			if vault.IsNotFound(err) {
				return nil, "", fmt.Errorf("passphrase da chave não encontrada no Keyring do SO; cadastre-a novamente")
			}
			return nil, "", err
		}
	}
	return pemBytes, passphrase, nil
}

// OpenServerSSH opens the native OS terminal connected to serverID using an ephemeral RAM-backed key.
func (a *App) OpenServerSSH(serverID string) error {
	if _, _, err := a.activeSessionContext(); err != nil {
		return err
	}
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	server, err := store.GetServerProfile(serverID)
	if err != nil {
		return err
	}
	pemBytes, _, err := a.loadServerKeyMaterial(store, server)
	if err != nil {
		return err
	}
	if len(pemBytes) > 0 {
		defer keyvault.ZeroBytes(pemBytes)
	}
	if err := a.ssh.OpenSSHInTerminal(server, pemBytes); err != nil {
		return err
	}
	gid := server.GroupID
	sid := server.ID
	a.recordAudit(store, db.AuditInput{
		Action:     "ssh.open",
		Category:   "ssh",
		GroupID:    &gid,
		GroupName:  groupNameForID(store, &gid),
		ServerID:   &sid,
		ServerName: server.Name,
		TargetName: fmt.Sprintf("%s@%s:%d", server.User, server.Host, server.Port),
		Status:     "ok",
		Detail:     fmt.Sprintf("env=%s", server.EnvironmentLabel),
	})
	return nil
}

// StartDeploy runs server.DeployCmd via in-memory Go SSH client and emits real-time log/done events.
// Critical servers require confirmText to match the exact server name or environment label.
func (a *App) StartDeploy(serverID, confirmText string) (model.DeployStartResult, error) {
	return a.StartDeployForGroup(serverID, "", confirmText)
}

// StartDeployForGroup runs the effective deploy command (group override when linked, else server default).
// Critical servers require confirmText to match the exact server name or environment label.
func (a *App) StartDeployForGroup(serverID, groupID, confirmText string) (model.DeployStartResult, error) {
	store, err := a.vault.Store()
	if err != nil {
		return model.DeployStartResult{}, err
	}
	server, err := store.GetServerProfileForGroup(serverID, groupID)
	if err != nil {
		return model.DeployStartResult{}, err
	}
	if server.IsCritical {
		typed := strings.TrimSpace(confirmText)
		if typed == "" || (typed != strings.TrimSpace(server.Name) && typed != strings.TrimSpace(server.EnvironmentLabel)) {
			return model.DeployStartResult{}, fmt.Errorf("confirmação crítica obrigatória: digite o nome do servidor (%q) ou ambiente (%q)", server.Name, server.EnvironmentLabel)
		}
	}

	pemBytes, passphrase, err := a.loadServerKeyMaterial(store, server)
	if err != nil {
		return model.DeployStartResult{}, err
	}
	if len(pemBytes) > 0 {
		defer keyvault.ZeroBytes(pemBytes)
	}

	a.sessionMu.Lock()
	if a.locking || a.vault.State() != model.VaultUnlocked {
		a.sessionMu.Unlock()
		return model.DeployStartResult{}, fmt.Errorf("cofre bloqueado")
	}
	if a.sessionCtx == nil {
		base := a.ctx
		if base == nil {
			base = context.Background()
		}
		a.sessionEpoch++
		a.sessionCtx, a.sessionCancel = context.WithCancel(base)
	}
	deployEpoch := a.sessionEpoch
	ctx := a.sessionCtx
	a.sessionMu.Unlock()

	gid := server.GroupID
	gname := groupNameForID(store, &gid)
	sid := server.ID
	sname := server.Name
	envLabel := server.EnvironmentLabel
	isCritical := server.IsCritical
	targetLabel := fmt.Sprintf("%s@%s:%d", server.User, server.Host, server.Port)

	canAuditEpoch := func() bool {
		a.sessionMu.Lock()
		defer a.sessionMu.Unlock()
		return a.sessionEpoch == deployEpoch || (a.locking && a.drainingEpoch == deployEpoch)
	}

	var startAuditOnce sync.Once
	recordStart := func(runID string) {
		startAuditOnce.Do(func() {
			if !canAuditEpoch() {
				return
			}
			if activeStore, storeErr := a.vault.Store(); storeErr == nil {
				a.recordAudit(activeStore, db.AuditInput{
					Action:     "deploy.start",
					Category:   "deploy",
					GroupID:    &gid,
					GroupName:  gname,
					ServerID:   &sid,
					ServerName: sname,
					TargetName: targetLabel,
					Status:     "started",
					Detail:     fmt.Sprintf("env=%s critical=%t run=%s", envLabel, isCritical, runID),
				})
			}
		})
	}

	emitLog := func(ev model.DeployLogEvent) {
		recordStart(ev.RunID)
		if ev.Line != "" {
			ev.Line = gitops.RedactSecrets(ev.Line)
		}
		a.emitIfSessionActive(deployEpoch, "deploy:log", ev)
	}
	emitDone := func(ev model.DeployDoneEvent) {
		recordStart(ev.RunID)
		if ev.Error != "" {
			ev.Error = gitops.RedactSecrets(ev.Error)
		}
		if canAuditEpoch() {
			if activeStore, storeErr := a.vault.Store(); storeErr == nil {
				exitCode := ev.ExitCode
				action := "deploy.failed"
				status := "error"
				switch ev.Status {
				case "success":
					action = "deploy.success"
					status = "ok"
				case "cancelled":
					action = "deploy.cancelled"
					status = "cancelled"
				}
				detail := fmt.Sprintf("env=%s critical=%t", envLabel, isCritical)
				if ev.Error != "" {
					detail = detail + " err=" + ev.Error
				}
				a.recordAudit(activeStore, db.AuditInput{
					Action:     action,
					Category:   "deploy",
					GroupID:    &gid,
					GroupName:  gname,
					ServerID:   &sid,
					ServerName: sname,
					TargetName: targetLabel,
					Status:     status,
					ExitCode:   &exitCode,
					Detail:     detail,
				})
			}
		}
		a.emitIfSessionActive(deployEpoch, "deploy:done", ev)
	}

	res, err := a.ssh.StartDeploy(ctx, server, pemBytes, passphrase, emitLog, emitDone)
	if err != nil {
		return model.DeployStartResult{}, err
	}
	recordStart(res.RunID)
	return res, nil
}

// CancelDeploy cancels an active streaming deploy run.
func (a *App) CancelDeploy(runID string) error {
	return a.ssh.CancelDeploy(runID)
}

// --- Phase 4: .env Validator, IDE Context Opener, Auto-Lock Preferences & Local Audit Trail ---

func groupNameForID(store *db.Store, groupID *string) string {
	if store == nil || groupID == nil || strings.TrimSpace(*groupID) == "" {
		return ""
	}
	g, err := store.GetGroup(*groupID)
	if err != nil {
		return ""
	}
	return g.Name
}

func (a *App) recordAudit(store *db.Store, in db.AuditInput) {
	if store == nil {
		return
	}
	// Audit logging is best-effort after the primary operation completes; never fail or log secrets.
	_, _ = store.AddAuditLog(in)
}

// CheckGroupEnv compares .env.example vs .env for every repository in groupID.
// Returns ONLY variable key names — values are never read into structs, returned, or persisted.
func (a *App) CheckGroupEnv(groupID string) (model.EnvGroupReport, error) {
	if _, _, err := a.activeSessionContext(); err != nil {
		return model.EnvGroupReport{}, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.EnvGroupReport{}, err
	}
	repos, err := store.ListRepositoriesByGroup(groupID)
	if err != nil {
		return model.EnvGroupReport{}, err
	}
	return envcheck.CheckGroup(groupID, repos), nil
}

// GetRepoEnvContent reads a validated .env* file strictly on demand (e.g., clipboard copy or example fill).
// Content is never logged, audited, or persisted in SQLite.
func (a *App) GetRepoEnvContent(repoID, filename string) (string, error) {
	_, epoch, err := a.activeSessionContext()
	if err != nil {
		return "", err
	}
	store, err := a.vault.Store()
	if err != nil {
		return "", err
	}
	repo, err := store.GetRepository(repoID)
	if err != nil {
		return "", err
	}
	content, err := envcheck.ReadEnvContent(repo, filename)
	if err != nil {
		return "", err
	}
	if !a.isSessionActive(epoch) {
		return "", fmt.Errorf("cofre bloqueado durante a leitura")
	}
	gid := repo.GroupID
	a.recordAudit(store, db.AuditInput{
		Action:     "env.copied",
		Category:   "env",
		GroupID:    gid,
		GroupName:  groupNameForID(store, gid),
		TargetName: repo.Name + "/" + strings.TrimSpace(filename),
		Status:     "ok",
		Detail:     fmt.Sprintf("bytes=%d", len(content)),
	})
	return content, nil
}

// CreateRepoEnvFile creates (or explicitly overwrites) a .env* file inside repo.LocalPath with 0600 permissions.
// File content is never logged, audited, or persisted in SQLite.
func (a *App) CreateRepoEnvFile(repoID, filename, content string, overwrite bool) error {
	if _, _, err := a.activeSessionContext(); err != nil {
		return err
	}
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	repo, err := store.GetRepository(repoID)
	if err != nil {
		return err
	}
	if err := envcheck.CreateEnvFile(repo, filename, content, overwrite); err != nil {
		return err
	}
	gid := repo.GroupID
	a.recordAudit(store, db.AuditInput{
		Action:     "env.created",
		Category:   "env",
		GroupID:    gid,
		GroupName:  groupNameForID(store, gid),
		TargetName: repo.Name + "/" + strings.TrimSpace(filename),
		Status:     "ok",
		Detail:     fmt.Sprintf("overwrite=%t bytes=%d", overwrite, len(content)),
	})
	return nil
}

// CloneRepoEnvFile clones a validated .env* file from srcRepoID to dstRepoID with 0600 permissions.
// File content is never logged, audited, or persisted in SQLite.
func (a *App) CloneRepoEnvFile(srcRepoID, srcName, dstRepoID, dstName string, overwrite bool) error {
	if _, _, err := a.activeSessionContext(); err != nil {
		return err
	}
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	srcRepo, err := store.GetRepository(srcRepoID)
	if err != nil {
		return err
	}
	dstRepo, err := store.GetRepository(dstRepoID)
	if err != nil {
		return err
	}
	if srcRepo.WorkspaceID != dstRepo.WorkspaceID {
		return fmt.Errorf("não é permitido clonar .env entre workspaces diferentes")
	}
	if srcRepo.ID != dstRepo.ID && (srcRepo.GroupID == nil || dstRepo.GroupID == nil || *srcRepo.GroupID != *dstRepo.GroupID) {
		return fmt.Errorf("não é permitido clonar .env entre grupos diferentes")
	}
	if err := envcheck.CloneEnvFile(srcRepo, srcName, dstRepo, dstName, overwrite); err != nil {
		return err
	}
	gid := dstRepo.GroupID
	a.recordAudit(store, db.AuditInput{
		Action:     "env.cloned",
		Category:   "env",
		GroupID:    gid,
		GroupName:  groupNameForID(store, gid),
		TargetName: dstRepo.Name + "/" + strings.TrimSpace(dstName),
		Status:     "ok",
		Detail:     fmt.Sprintf("src=%s/%s overwrite=%t", srcRepo.Name, strings.TrimSpace(srcName), overwrite),
	})
	return nil
}

// OpenGroupInIDE opens all repositories of groupID in the configured (or auto-detected) IDE.
func (a *App) OpenGroupInIDE(groupID string) (string, error) {
	store, err := a.vault.Store()
	if err != nil {
		return "", err
	}
	prefs, err := store.GetPreferences()
	if err != nil {
		return "", err
	}
	repos, err := store.ListRepositoriesByGroup(groupID)
	if err != nil {
		return "", err
	}
	if len(repos) == 0 {
		return "", fmt.Errorf("nenhum repositório vinculado a este grupo")
	}
	paths := make([]string, 0, len(repos))
	for _, r := range repos {
		paths = append(paths, r.LocalPath)
	}
	return ideops.OpenPaths(prefs.IDECommand, paths)
}

// OpenRepoInIDE opens a single tracked repository folder in the configured (or auto-detected) IDE.
func (a *App) OpenRepoInIDE(repoID string) (string, error) {
	store, err := a.vault.Store()
	if err != nil {
		return "", err
	}
	prefs, err := store.GetPreferences()
	if err != nil {
		return "", err
	}
	repo, err := store.GetRepository(repoID)
	if err != nil {
		return "", err
	}
	return ideops.OpenPaths(prefs.IDECommand, []string{repo.LocalPath})
}

// OpenInAICLI opens the native OS terminal running the chosen AI CLI (claude, agy, or codex)
// rooted at primaryRepoID with extraRepoIDs passed via --add-dir.
func (a *App) OpenInAICLI(cliID, primaryRepoID string, extraRepoIDs []string) (string, error) {
	if _, _, err := a.activeSessionContext(); err != nil {
		return "", err
	}
	store, err := a.vault.Store()
	if err != nil {
		return "", err
	}
	validCLI, err := cliops.ValidateCLIID(cliID, false)
	if err != nil {
		return "", err
	}
	primaryRepoID = strings.TrimSpace(primaryRepoID)
	if primaryRepoID == "" {
		return "", fmt.Errorf("selecione o repositório principal")
	}
	primaryRepo, err := store.GetRepository(primaryRepoID)
	if err != nil {
		return "", err
	}

	seenIDs := map[string]struct{}{primaryRepo.ID: {}}
	extraPaths := make([]string, 0, len(extraRepoIDs))
	for _, rawID := range extraRepoIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if _, dup := seenIDs[id]; dup {
			continue
		}
		seenIDs[id] = struct{}{}
		if len(extraPaths) >= cliops.MaxExtraDirs {
			return "", fmt.Errorf("limite máximo de %d repositórios extras excedido", cliops.MaxExtraDirs)
		}
		repo, repoErr := store.GetRepository(id)
		if repoErr != nil {
			return "", repoErr
		}
		if repo.WorkspaceID != primaryRepo.WorkspaceID {
			return "", fmt.Errorf("todos os repositórios da sessão devem pertencer ao mesmo workspace")
		}
		extraPaths = append(extraPaths, repo.LocalPath)
	}

	label, err := cliops.Launch(validCLI, primaryRepo.LocalPath, extraPaths)
	if err != nil {
		return "", err
	}
	_ = store.SaveDefaultAICLI(validCLI)

	groupName := ""
	if primaryRepo.GroupID != nil && *primaryRepo.GroupID != "" {
		if g, gErr := store.GetGroup(*primaryRepo.GroupID); gErr == nil {
			groupName = g.Name
		}
	}
	a.recordAudit(store, db.AuditInput{
		Action:     "cli.open",
		Category:   "ai_cli",
		GroupID:    primaryRepo.GroupID,
		GroupName:  groupName,
		TargetName: primaryRepo.Name,
		Status:     "ok",
		Detail:     fmt.Sprintf("cli=%s extra_repos=%d", validCLI, len(extraPaths)),
	})
	return label, nil
}

// GetPreferences returns non-secret app preferences (Auto-Lock minutes, IDE & AI CLI defaults) plus auto-detected tools.
func (a *App) GetPreferences() (model.AppPreferences, error) {
	if _, _, err := a.activeSessionContext(); err != nil {
		return model.AppPreferences{}, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.AppPreferences{}, err
	}
	prefs, err := store.GetPreferences()
	if err != nil {
		return model.AppPreferences{}, err
	}
	prefs.DetectedIDE = ideops.DetectIDE()
	prefs.DetectedAICLIs = cliops.DetectTools()
	return prefs, nil
}

// SavePreferences validates and persists Auto-Lock minutes, IDE binary command, and auto-sync toggle in encrypted SQLite.
func (a *App) SavePreferences(autoLockMinutes int, ideCommand string, syncOnStartup bool) (model.AppPreferences, error) {
	if _, _, err := a.activeSessionContext(); err != nil {
		return model.AppPreferences{}, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.AppPreferences{}, err
	}
	if _, err := ideops.ValidateIDECommand(ideCommand); err != nil {
		return model.AppPreferences{}, err
	}
	prefs, err := store.SavePreferences(autoLockMinutes, ideCommand, syncOnStartup)
	if err != nil {
		return model.AppPreferences{}, err
	}
	ideLabel := prefs.IDECommand
	if ideLabel == "" {
		ideLabel = "auto"
	}
	a.recordAudit(store, db.AuditInput{
		Action:     "prefs.update",
		Category:   "settings",
		TargetName: "preferencias",
		Status:     "ok",
		Detail:     fmt.Sprintf("auto_lock_min=%d ide=%s sync_on_startup=%t", prefs.AutoLockMinutes, ideLabel, prefs.SyncOnStartup),
	})
	prefs.DetectedIDE = ideops.DetectIDE()
	prefs.DetectedAICLIs = cliops.DetectTools()
	return prefs, nil
}

// ListAuditLogs returns recent local security/operational audit entries (no secrets stored).
func (a *App) ListAuditLogs(groupID, category string, limit int) ([]model.AuditLogEntry, error) {
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	return store.ListAuditLogs(groupID, category, limit)
}

// --- GitHub Quick Clone ---

func (a *App) activeSessionContext() (context.Context, uint64, error) {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.locking || a.vault.State() != model.VaultUnlocked {
		return nil, 0, fmt.Errorf("cofre bloqueado")
	}
	if a.sessionCtx == nil {
		base := a.ctx
		if base == nil {
			base = context.Background()
		}
		a.sessionEpoch++
		a.sessionCtx, a.sessionCancel = context.WithCancel(base)
	}
	return a.sessionCtx, a.sessionEpoch, nil
}

func (a *App) isSessionActive(epoch uint64) bool {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	return !a.locking && a.sessionEpoch == epoch && a.vault.State() == model.VaultUnlocked
}

func matchesExistingGitHubRepo(ctx context.Context, localPath, owner, name string) bool {
	origin := gitops.GetRemoteOriginURL(ctx, localPath)
	if origin == "" {
		return false
	}
	ref, err := github.ParseGitHubRepo(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(ref.Owner, owner) && strings.EqualFold(ref.Repo, name)
}

func workspaceSSHHostKey(workspaceID string) string {
	return "clone_ssh_host:" + strings.TrimSpace(workspaceID)
}

func resolveWorkspaceSSHHost(store *db.Store, workspaceID string) string {
	if saved, err := store.GetSetting(workspaceSSHHostKey(workspaceID)); err == nil {
		host := strings.TrimSpace(saved)
		if host != "" && github.IsGitHubSSHHost(host) {
			return host
		}
	}
	// Auto-detect the most common GitHub SSH alias already used by tracked repos in this workspace.
	if repos, err := store.ListRepositories(workspaceID); err == nil {
		counts := make(map[string]int)
		bestHost := ""
		bestCount := 0
		for _, r := range repos {
			alias := github.ExtractSSHHostAlias(r.RemoteURL)
			if alias == "" {
				continue
			}
			counts[alias]++
			if counts[alias] > bestCount {
				bestCount = counts[alias]
				bestHost = alias
			}
		}
		if bestHost != "" {
			return bestHost
		}
	}
	return "github.com"
}

// GetWorkspaceCloneConfig returns the effective GitHub SSH host alias for workspaceID
// (saved preference or auto-detected from tracked repos) and all GitHub aliases in ~/.ssh/config.
func (a *App) GetWorkspaceCloneConfig(workspaceID string) (model.WorkspaceCloneConfig, error) {
	if _, _, err := a.activeSessionContext(); err != nil {
		return model.WorkspaceCloneConfig{}, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.WorkspaceCloneConfig{}, err
	}
	wsID := strings.TrimSpace(workspaceID)
	exists, err := store.WorkspaceExists(wsID)
	if err != nil || !exists {
		return model.WorkspaceCloneConfig{}, fmt.Errorf("workspace inválido")
	}
	available := github.ListGitHubSSHAliases()
	active := resolveWorkspaceSSHHost(store, wsID)
	found := false
	for _, h := range available {
		if strings.EqualFold(h, active) {
			active = h
			found = true
			break
		}
	}
	if !found && active != "" {
		available = append(available, active)
	}
	return model.WorkspaceCloneConfig{
		SSHHost:        active,
		AvailableHosts: available,
	}, nil
}

// SaveWorkspaceCloneSSHHost saves a validated GitHub SSH host alias for workspaceID.
func (a *App) SaveWorkspaceCloneSSHHost(workspaceID, sshHost string) error {
	if _, _, err := a.activeSessionContext(); err != nil {
		return err
	}
	store, err := a.vault.Store()
	if err != nil {
		return err
	}
	wsID := strings.TrimSpace(workspaceID)
	exists, err := store.WorkspaceExists(wsID)
	if err != nil || !exists {
		return fmt.Errorf("workspace inválido")
	}
	clean := strings.TrimSpace(sshHost)
	if clean == "" {
		clean = "github.com"
	}
	if !github.IsGitHubSSHHost(clean) {
		return fmt.Errorf("alias SSH inválido ou não aponta para github.com: %q", clean)
	}
	return store.SetSetting(workspaceSSHHostKey(wsID), clean)
}

// SaveClonePreferences persists the remembered destination folder and protocol ("ssh" | "https").
func (a *App) SaveClonePreferences(defaultDir, protocol string) (model.AppPreferences, error) {
	if _, _, err := a.activeSessionContext(); err != nil {
		return model.AppPreferences{}, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.AppPreferences{}, err
	}
	cleanDir := strings.TrimSpace(defaultDir)
	if cleanDir != "" {
		resolved, err := gitops.ValidateDestRoot(cleanDir)
		if err != nil {
			return model.AppPreferences{}, err
		}
		cleanDir = resolved
	}
	prefs, err := store.SaveClonePreferences(cleanDir, protocol)
	if err != nil {
		return model.AppPreferences{}, err
	}
	prefs.DetectedIDE = ideops.DetectIDE()
	prefs.DetectedAICLIs = cliops.DetectTools()
	return prefs, nil
}

// ListGitHubRepos lists repositories accessible via the workspace PAT, grouped by naming prefix.
func (a *App) ListGitHubRepos(workspaceID, destRoot string) ([]model.RemoteRepo, error) {
	ctx, _, err := a.activeSessionContext()
	if err != nil {
		return nil, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(workspaceID)
	exists, err := store.WorkspaceExists(wsID)
	if err != nil || !exists {
		return nil, fmt.Errorf("workspace inválido")
	}
	pat, err := a.vault.GetSecret(vault.GitHubPATAccount(wsID))
	if err != nil {
		if vault.IsNotFound(err) {
			return nil, fmt.Errorf("nenhum PAT do GitHub configurado para este workspace")
		}
		return nil, err
	}

	remoteRepos, err := a.ghClient.ListUserRepos(ctx, pat)
	if err != nil {
		return nil, err
	}

	tracked, err := store.ListRepositories(wsID)
	if err != nil {
		return nil, err
	}
	trackedByFullName := make(map[string]string, len(tracked))
	trackedByPath := make(map[string]struct{}, len(tracked))
	for _, r := range tracked {
		trackedByPath[filepath.Clean(r.LocalPath)] = struct{}{}
		if ref, pErr := github.ParseGitHubRepo(r.RemoteURL); pErr == nil {
			trackedByFullName[strings.ToLower(ref.Owner+"/"+ref.Repo)] = r.LocalPath
		}
	}

	checkRoot := strings.TrimSpace(destRoot)
	if checkRoot == "" {
		if prefs, pErr := store.GetPreferences(); pErr == nil {
			checkRoot = strings.TrimSpace(prefs.DefaultCloneDir)
		}
	}
	resolvedRoot := ""
	if checkRoot != "" {
		if r, rErr := gitops.ValidateDestRoot(checkRoot); rErr == nil {
			resolvedRoot = r
		}
	}

	names := make([]string, len(remoteRepos))
	for i, r := range remoteRepos {
		names[i] = r.Name
	}
	groupSuggestions := scanner.SuggestGroups(names)

	out := make([]model.RemoteRepo, 0, len(remoteRepos))
	for i, r := range remoteRepos {
		key := strings.ToLower(r.FullName)
		alreadyPath, registered := trackedByFullName[key]
		if !registered && resolvedRoot != "" {
			if candidate, cErr := gitops.SafeCloneDestPath(resolvedRoot, r.Name); cErr == nil {
				if info, lErr := os.Lstat(candidate); lErr == nil && info.IsDir() {
					if _, statErr := os.Stat(filepath.Join(candidate, ".git")); statErr == nil &&
						matchesExistingGitHubRepo(ctx, candidate, r.Owner, r.Name) {
						alreadyPath = candidate
						if _, inDB := trackedByPath[filepath.Clean(candidate)]; inDB {
							registered = true
						}
					}
				}
			}
		}
		out = append(out, model.RemoteRepo{
			ID:                r.ID,
			Owner:             r.Owner,
			Name:              r.Name,
			FullName:          r.FullName,
			Private:           r.Private,
			DefaultBranch:     r.DefaultBranch,
			SSHURL:            r.SSHURL,
			CloneURL:          r.CloneURL,
			SuggestedGroup:    groupSuggestions[i],
			SuggestedRole:     scanner.SuggestRole(r.Name),
			AlreadyRegistered: registered,
			AlreadyClonedPath: alreadyPath,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		gi := strings.ToLower(out[i].SuggestedGroup)
		gj := strings.ToLower(out[j].SuggestedGroup)
		if gi != gj {
			return gi < gj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})

	return out, nil
}

// ListGitHubRepoBranches fetches available branch names for a single GitHub repository on demand.
func (a *App) ListGitHubRepoBranches(workspaceID, owner, repo string) ([]string, error) {
	ctx, _, err := a.activeSessionContext()
	if err != nil {
		return nil, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return nil, err
	}
	wsID := strings.TrimSpace(workspaceID)
	exists, err := store.WorkspaceExists(wsID)
	if err != nil || !exists {
		return nil, fmt.Errorf("workspace inválido")
	}
	pat, err := a.vault.GetSecret(vault.GitHubPATAccount(wsID))
	if err != nil {
		if vault.IsNotFound(err) {
			return nil, fmt.Errorf("nenhum PAT do GitHub configurado para este workspace")
		}
		return nil, err
	}
	branches, err := a.ghClient.ListRepoBranches(ctx, pat, github.RepoRef{
		Owner: strings.TrimSpace(owner),
		Repo:  strings.TrimSpace(repo),
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(branches, func(i, j int) bool {
		return strings.ToLower(branches[i]) < strings.ToLower(branches[j])
	})
	return branches, nil
}

// CloneRepositories clones selected GitHub repositories in parallel (max 3 workers) and registers them in the DB.
func (a *App) CloneRepositories(workspaceID, destRoot, protocol string, items []model.CloneRepoInput) (model.CloneBatchResult, error) {
	ctx, cloneEpoch, err := a.activeSessionContext()
	if err != nil {
		return model.CloneBatchResult{}, err
	}
	store, err := a.vault.Store()
	if err != nil {
		return model.CloneBatchResult{}, err
	}
	wsID := strings.TrimSpace(workspaceID)
	exists, err := store.WorkspaceExists(wsID)
	if err != nil || !exists {
		return model.CloneBatchResult{}, fmt.Errorf("workspace inválido")
	}
	if len(items) == 0 {
		return model.CloneBatchResult{}, fmt.Errorf("selecione ao menos um repositório para clonar")
	}

	resolvedRoot, err := gitops.ValidateDestRoot(destRoot)
	if err != nil {
		return model.CloneBatchResult{}, err
	}

	proto := strings.ToLower(strings.TrimSpace(protocol))
	if proto == "" {
		proto = db.DefaultCloneProtocol
	}
	if proto != "ssh" && proto != "https" {
		return model.CloneBatchResult{}, fmt.Errorf("protocolo de clone inválido (use ssh ou https)")
	}

	// Remember destination folder and protocol for future one-click use.
	_, _ = store.SaveClonePreferences(resolvedRoot, proto)

	sshHost := "github.com"
	httpsPAT := ""
	if proto == "ssh" {
		sshHost = resolveWorkspaceSSHHost(store, wsID)
	} else if proto == "https" {
		if token, tErr := a.vault.GetSecret(vault.GitHubPATAccount(wsID)); tErr == nil {
			httpsPAT = token
		}
	}

	runID := uuid.NewString()
	results, err := gitops.CloneRepositories(ctx, gitops.CloneRequest{
		RunID:       runID,
		DestRoot:    resolvedRoot,
		Protocol:    proto,
		SSHHost:     sshHost,
		HTTPSPAT:    httpsPAT,
		Items:       items,
		Concurrency: 3,
		MatchExistingRepo: func(localPath, owner, name string) bool {
			return matchesExistingGitHubRepo(ctx, localPath, owner, name)
		},
		OnProgress: func(ev model.CloneProgressEvent) {
			a.emitIfSessionActive(cloneEpoch, "clone:progress", ev)
		},
	})
	if err != nil {
		return model.CloneBatchResult{}, err
	}

	batch := model.CloneBatchResult{
		RunID:    runID,
		DestRoot: resolvedRoot,
		Total:    len(results),
		Results:  results,
	}

	imports := make([]model.ImportRepoInput, 0, len(results))
	for i, res := range results {
		switch res.Status {
		case "cloned":
			batch.Cloned++
		case "imported":
			batch.Imported++
		case "skipped":
			batch.Skipped++
		case "error":
			batch.Failed++
		}
		if res.Status != "cloned" && res.Status != "imported" {
			continue
		}
		item := items[i]
		remoteURL, _ := gitops.BuildGitHubCloneURLWithHost(strings.TrimSpace(item.Owner), strings.TrimSpace(item.Name), proto, sshHost)
		branch := res.Branch
		if res.Status == "imported" {
			if existingOrigin := gitops.GetRemoteOriginURL(ctx, res.LocalPath); existingOrigin != "" {
				remoteURL = scanner.SanitizeRemoteURL(existingOrigin)
			}
			if st, stErr := gitops.GetLocalStatus(ctx, res.LocalPath); stErr == nil && st.CurrentBranch != "" {
				branch = st.CurrentBranch
			}
		}
		role := strings.TrimSpace(item.RoleLabel)
		if role == "" {
			role = scanner.SuggestRole(item.Name)
		}
		tags := []string{}
		if role != "" {
			tags = []string{role}
		}
		imports = append(imports, model.ImportRepoInput{
			WorkspaceID:   wsID,
			LocalPath:     res.LocalPath,
			Name:          strings.TrimSpace(item.Name),
			GroupName:     strings.TrimSpace(item.GroupName),
			RoleLabel:     role,
			Tags:          tags,
			RemoteURL:     remoteURL,
			DefaultBranch: branch,
		})
	}

	if len(imports) > 0 && a.isSessionActive(cloneEpoch) {
		if activeStore, sErr := a.vault.Store(); sErr == nil {
			if impRes, impErr := activeStore.ImportRepositories(imports); impErr == nil {
				batch.GroupsCreated = impRes.GroupsCreated
			} else if a.isSessionActive(cloneEpoch) {
				return batch, fmt.Errorf("repositórios clonados, mas falhou ao registrar no banco: %w", impErr)
			}
		}
	}

	status := "ok"
	if batch.Failed > 0 && batch.Cloned == 0 && batch.Imported == 0 {
		status = "error"
	} else if batch.Failed > 0 {
		status = "partial"
	}
	if a.isSessionActive(cloneEpoch) {
		if activeStore, sErr := a.vault.Store(); sErr == nil {
			a.recordAudit(activeStore, db.AuditInput{
				Action:     "repo.clone",
				Category:   "git",
				TargetName: resolvedRoot,
				Status:     status,
				Detail: fmt.Sprintf(
					"proto=%s total=%d cloned=%d imported=%d failed=%d",
					proto, batch.Total, batch.Cloned, batch.Imported, batch.Failed,
				),
			})
		}
	}

	return batch, nil
}
