package model

// VaultState represents the lifecycle state of the encrypted vault.
type VaultState string

const (
	VaultUninitialized VaultState = "uninitialized"
	VaultLocked        VaultState = "locked"
	VaultUnlocked      VaultState = "unlocked"
)

// VaultStatus is returned to the UI on startup and after lock/unlock actions.
type VaultStatus struct {
	State      VaultState `json:"state"`
	DBPath     string     `json:"db_path"`
	GitReady   bool       `json:"git_ready"`
	GitVersion string     `json:"git_version,omitempty"`
	AppVersion string     `json:"app_version,omitempty"`
	Error      string     `json:"error,omitempty"`
}

// InitVaultResult contains the one-time Recovery Key created during bootstrap.
type InitVaultResult struct {
	Status      VaultStatus `json:"status"`
	RecoveryKey string      `json:"recovery_key"`
}

// Workspace separates independent GitHub contexts (e.g., Pessoal, Empresa).
type Workspace struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Color       string `json:"color"`
	SortOrder   int    `json:"sort_order"`
	GroupCount  int    `json:"group_count"`
	RepoCount   int    `json:"repo_count"`
	CreatedAt   string `json:"created_at"`
}

// WorkspaceInput is used to create or update a Workspace.
type WorkspaceInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
}

// SystemGroup organizes repositories, docs, and server profiles for a product inside a Workspace.
type SystemGroup struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Color       string `json:"color"`
	SortOrder   int    `json:"sort_order"`
	RepoCount   int    `json:"repo_count"`
	CreatedAt   string `json:"created_at"`
}

// Repository represents a tracked local Git repository.
type Repository struct {
	ID             string   `json:"id"`
	WorkspaceID    string   `json:"workspace_id"`
	GroupID        *string  `json:"group_id"`
	Name           string   `json:"name"`
	RoleLabel      string   `json:"role_label"`
	Color          string   `json:"color"`
	Tags           []string `json:"tags"`
	LocalPath      string   `json:"local_path"`
	RemoteURL      string   `json:"remote_url"`
	DefaultBranch  string   `json:"default_branch"`
	CurrentBranch  string   `json:"current_branch"`
	AheadCount     int      `json:"ahead_count"`
	BehindCount    int      `json:"behind_count"`
	DirtyCount     int      `json:"dirty_count"`
	LastError      string   `json:"last_error"`
	LastSyncAt     *string  `json:"last_sync_at"`
	IssuesSyncedAt *string  `json:"issues_synced_at"`
}

// ScannedRepo represents a discovered Git repository before confirmation/import.
type ScannedRepo struct {
	Name              string `json:"name"`
	LocalPath         string `json:"local_path"`
	RemoteURL         string `json:"remote_url"`
	CurrentBranch     string `json:"current_branch"`
	SuggestedGroup    string `json:"suggested_group"`
	SuggestedRole     string `json:"suggested_role"`
	AlreadyRegistered bool   `json:"already_registered"`
}

// ScanResult wraps scanner output and any non-fatal directory read errors.
type ScanResult struct {
	RootPath   string        `json:"root_path"`
	Repos      []ScannedRepo `json:"repos"`
	DurationMs int64         `json:"duration_ms"`
	Warnings   []string      `json:"warnings,omitempty"`
}

// ImportRepoInput defines a user-confirmed repository to persist from scan results.
type ImportRepoInput struct {
	WorkspaceID   string   `json:"workspace_id"`
	LocalPath     string   `json:"local_path"`
	Name          string   `json:"name"`
	GroupName     string   `json:"group_name"`
	RoleLabel     string   `json:"role_label"`
	Color         string   `json:"color"`
	Tags          []string `json:"tags"`
	RemoteURL     string   `json:"remote_url"`
	DefaultBranch string   `json:"default_branch"`
}

// ImportResult summarizes an idempotent scan import batch.
type ImportResult struct {
	GroupsCreated int `json:"groups_created"`
	ReposAdded    int `json:"repos_added"`
	ReposSkipped  int `json:"repos_skipped"`
}

// GroupInput is used to create or update a SystemGroup.
type GroupInput struct {
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	SortOrder   int    `json:"sort_order"`
}

// RepoUpdateInput is used to update a tracked Repository.
type RepoUpdateInput struct {
	GroupID   *string  `json:"group_id"`
	Name      string   `json:"name"`
	RoleLabel string   `json:"role_label"`
	Color     string   `json:"color"`
	Tags      []string `json:"tags"`
}

// RepoSyncStatus captures Git status refreshed locally or after fetch.
type RepoSyncStatus struct {
	RepoID        string `json:"repo_id"`
	RepoName      string `json:"repo_name"`
	CurrentBranch string `json:"current_branch"`
	AheadCount    int    `json:"ahead_count"`
	BehindCount   int    `json:"behind_count"`
	DirtyCount    int    `json:"dirty_count"`
	Error         string `json:"error,omitempty"`
	SyncedAt      string `json:"synced_at,omitempty"`
}

// GroupSyncResult summarizes a parallel Sync All operation.
type GroupSyncResult struct {
	GroupID   string           `json:"group_id"`
	Total     int              `json:"total"`
	Succeeded int              `json:"succeeded"`
	Failed    int              `json:"failed"`
	Results   []RepoSyncStatus `json:"results"`
}

// WorkspaceSyncResult summarizes a parallel git fetch across all repos in a workspace.
type WorkspaceSyncResult struct {
	WorkspaceID string           `json:"workspace_id"`
	Total       int              `json:"total"`
	Succeeded   int              `json:"succeeded"`
	Failed      int              `json:"failed"`
	Results     []RepoSyncStatus `json:"results"`
}

// GitHubPATStatus exposes whether a workspace has a GitHub PAT saved in the OS keyring without leaking its value.
type GitHubPATStatus struct {
	WorkspaceID string `json:"workspace_id"`
	Configured  bool   `json:"configured"`
}

// CachedIssue represents a GitHub issue persisted offline in SQLCipher.
type CachedIssue struct {
	ID         string   `json:"id"`
	GroupID    *string  `json:"group_id"`
	GroupName  string   `json:"group_name,omitempty"`
	GroupColor string   `json:"group_color,omitempty"`
	RepoID     string   `json:"repo_id"`
	RepoName   string   `json:"repo_name"`
	Number     int      `json:"number"`
	Title      string   `json:"title"`
	State      string   `json:"state"`
	Labels        []string `json:"labels"`
	Assignees     []string `json:"assignees"`
	CommentsCount     int      `json:"comments_count"`
	SeenCommentsCount int      `json:"seen_comments_count"`
	HTMLURL           string   `json:"html_url"`
	UpdatedAt  string   `json:"updated_at"`
}

// IssueSyncResult summarizes a GitHub issue sync across repositories in a group or workspace.
type IssueSyncResult struct {
	WorkspaceID  string   `json:"workspace_id,omitempty"`
	GroupID      string   `json:"group_id"`
	ReposSynced  int      `json:"repos_synced"`
	IssuesSynced int      `json:"issues_synced"`
	Warnings     []string `json:"warnings,omitempty"`
	SyncedAt     string   `json:"synced_at"`
}

// IssueListResult returns offline-cached issues alongside the latest sync timestamp and available labels.
type IssueListResult struct {
	Issues       []CachedIssue `json:"issues"`
	Labels       []string      `json:"labels"`
	LastSyncedAt *string       `json:"last_synced_at"`
}

// IssueComment represents a single GitHub issue comment loaded on demand.
type IssueComment struct {
	ID        int64  `json:"id"`
	Author    string `json:"author"`
	Body      string `json:"body"`
	HTMLURL   string `json:"html_url"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// IssueDetail represents full GitHub issue content and comments loaded on demand.
type IssueDetail struct {
	Number    int            `json:"number"`
	Title     string         `json:"title"`
	State     string         `json:"state"`
	Author    string         `json:"author"`
	Body      string         `json:"body"`
	Labels    []string       `json:"labels"`
	Assignees []string       `json:"assignees"`
	HTMLURL   string         `json:"html_url"`
	CreatedAt string         `json:"created_at"`
	UpdatedAt string         `json:"updated_at"`
	Comments  []IssueComment `json:"comments"`
}

// PendingFile describes a single working-tree or index change reported by `git status --porcelain=v2`.
type PendingFile struct {
	Path         string `json:"path"`
	OriginalPath string `json:"original_path,omitempty"`
	Status       string `json:"status"` // modified | added | deleted | renamed | copied | untracked | conflicted
	Code         string `json:"code"`   // M | A | D | R | C | T | U | ?
	Staged       bool   `json:"staged"`
	Unstaged     bool   `json:"unstaged"`
}

// PendingFilesResult returns pending file entries for a repository along with the total count.
type PendingFilesResult struct {
	Files     []PendingFile `json:"files"`
	Total     int           `json:"total"`
	Truncated bool          `json:"truncated"`
}

// CommitInfo holds a local Git commit and any matched cached issues referenced via #123.
type CommitInfo struct {
	Hash          string        `json:"hash"`
	ShortHash     string        `json:"short_hash"`
	Author        string        `json:"author"`
	Date          string        `json:"date"`
	Subject       string        `json:"subject"`
	IssueRefs     []int         `json:"issue_refs"`
	MatchedIssues []CachedIssue `json:"matched_issues"`
}

// --- Phase 3: Dynamic Markdown Docs + FTS5 ---

// NoteDoc represents a Markdown document belonging to a SystemGroup.
type NoteDoc struct {
	ID        string   `json:"id"`
	GroupID   string   `json:"group_id"`
	DocType   string   `json:"doc_type"`
	Title     string   `json:"title"`
	ContentMD string   `json:"content_md"`
	Tags      []string `json:"tags"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

// NoteDocInput is used to create or update a NoteDoc.
type NoteDocInput struct {
	GroupID   string   `json:"group_id"`
	DocType   string   `json:"doc_type"`
	Title     string   `json:"title"`
	ContentMD string   `json:"content_md"`
	Tags      []string `json:"tags"`
}

// NoteSearchHit represents an FTS5 search match returned to the Command Palette (Ctrl+K).
type NoteSearchHit struct {
	ID        string `json:"id"`
	GroupID   string `json:"group_id"`
	GroupName string `json:"group_name"`
	DocType   string `json:"doc_type"`
	Title     string `json:"title"`
	Snippet   string `json:"snippet"`
	UpdatedAt string `json:"updated_at"`
}

// --- Phase 3: Key Vault & Server Profiles / SSH / Deploy ---

// KeyAsset holds metadata for an encrypted SSH/.pem private key inside the local vault.
// Secret key material and passphrases are never exposed in this struct.
type KeyAsset struct {
	ID            string   `json:"id"`
	WorkspaceID   string   `json:"workspace_id"`
	GroupID       *string  `json:"group_id"`
	Name          string   `json:"name"`
	KeyType       string   `json:"key_type"`
	Fingerprint   string   `json:"fingerprint"`
	HasPassphrase bool     `json:"has_passphrase"`
	LinkedServers int      `json:"linked_servers"`
	ServerNames   []string `json:"server_names,omitempty"`
	CreatedAt     string   `json:"created_at"`
}

// ImportKeyInput captures parameters for importing a private key file into the encrypted vault.
type ImportKeyInput struct {
	WorkspaceID string  `json:"workspace_id"`
	GroupID     *string `json:"group_id"`
	Name        string  `json:"name"`
	KeyType     string  `json:"key_type"`
	SourcePath  string  `json:"source_path"`
	Passphrase  string  `json:"passphrase"`
}

// ServerGroupLink represents an N:N link between a ServerProfile and a SystemGroup,
// optionally carrying project-specific deploy_cmd and notes overrides.
type ServerGroupLink struct {
	ServerID   string `json:"server_id"`
	GroupID    string `json:"group_id"`
	GroupName  string `json:"group_name"`
	GroupColor string `json:"group_color"`
	DeployCmd  string `json:"deploy_cmd"`
	Notes      string `json:"notes"`
	CreatedAt  string `json:"created_at"`
}

// InlineKeyInput allows importing a private key inside the same flow as saving a ServerProfile.
type InlineKeyInput struct {
	Name       string `json:"name"`
	KeyType    string `json:"key_type"`
	SourcePath string `json:"source_path"`
	Passphrase string `json:"passphrase"`
	Scope      string `json:"scope"` // "workspace" (default) | "group"
}

// ServerProfile defines a reusable target SSH/deploy host scoped to a Workspace
// and optionally linked to N SystemGroups via server_group_links.
type ServerProfile struct {
	ID               string            `json:"id"`
	WorkspaceID      string            `json:"workspace_id"`
	GroupID          string            `json:"group_id"`
	Name             string            `json:"name"`
	EnvironmentLabel string            `json:"environment_label"`
	IsCritical       bool              `json:"is_critical"`
	Host             string            `json:"host"`
	Port             int               `json:"port"`
	User             string            `json:"user"`
	KeyAssetID       *string           `json:"key_asset_id"`
	KeyAssetName     string            `json:"key_asset_name,omitempty"`
	KeyFingerprint   string            `json:"key_fingerprint,omitempty"`
	DeployCmd        string            `json:"deploy_cmd"`
	DefaultDeployCmd string            `json:"default_deploy_cmd,omitempty"`
	LinkDeployCmd    string            `json:"link_deploy_cmd,omitempty"`
	Notes            string            `json:"notes"`
	LinkedGroups     []ServerGroupLink `json:"linked_groups"`
	CreatedAt        string            `json:"created_at"`
	UpdatedAt        string            `json:"updated_at"`
}

// ServerProfileInput is used to create or update a ServerProfile.
type ServerProfileInput struct {
	WorkspaceID      string   `json:"workspace_id"`
	GroupID          string   `json:"group_id"`
	GroupIDs         []string `json:"group_ids,omitempty"`
	SyncGroups       bool     `json:"sync_groups,omitempty"`
	Name             string   `json:"name"`
	EnvironmentLabel string   `json:"environment_label"`
	IsCritical       bool     `json:"is_critical"`
	Host             string   `json:"host"`
	Port             int      `json:"port"`
	User             string   `json:"user"`
	KeyAssetID       *string  `json:"key_asset_id"`
	DeployCmd        string   `json:"deploy_cmd"`
	Notes            string   `json:"notes"`
}

// DeployStartResult is returned immediately when a streaming deploy execution begins.
type DeployStartResult struct {
	RunID      string `json:"run_id"`
	ServerID   string `json:"server_id"`
	ServerName string `json:"server_name"`
	StartedAt  string `json:"started_at"`
}

// DeployLogEvent is emitted over Wails events ("deploy:log") for real-time output streaming.
type DeployLogEvent struct {
	RunID     string `json:"run_id"`
	ServerID  string `json:"server_id"`
	Stream    string `json:"stream"` // stdout | stderr | system
	Line      string `json:"line"`
	Timestamp string `json:"timestamp"`
}

// DeployDoneEvent is emitted over Wails events ("deploy:done") when a deploy finishes.
type DeployDoneEvent struct {
	RunID      string `json:"run_id"`
	ServerID   string `json:"server_id"`
	Status     string `json:"status"` // success | failed | cancelled
	ExitCode   int    `json:"exit_code"`
	Error      string `json:"error,omitempty"`
	FinishedAt string `json:"finished_at"`
}

// --- Phase 4: .env Validator (Zero Secret Exposure), Preferences & Local Audit Trail ---

// EnvRepoReport holds only variable KEY NAMES comparing .env.example vs .env for one repository.
// Values are NEVER read into structs, returned to the UI, logged, or persisted.
type EnvRepoReport struct {
	RepoID         string   `json:"repo_id"`
	RepoName       string   `json:"repo_name"`
	LocalPath      string   `json:"local_path"`
	RoleLabel      string   `json:"role_label"`
	HasExample     bool     `json:"has_example"`
	HasEnv         bool     `json:"has_env"`
	ExampleFile    string   `json:"example_file"`
	EnvFile        string   `json:"env_file"`
	TotalExample   int      `json:"total_example"`
	TotalEnv       int      `json:"total_env"`
	MissingKeys    []string `json:"missing_keys"`
	ExtraKeys      []string `json:"extra_keys"`
	DuplicateKeys  []string `json:"duplicate_keys,omitempty"`
	Error          string   `json:"error,omitempty"`
	Status         string   `json:"status"` // ok | missing | extra | both | no_example | no_env | error
}

// EnvGroupReport aggregates .env comparison results across all repositories in a SystemGroup.
type EnvGroupReport struct {
	GroupID      string          `json:"group_id"`
	TotalRepos   int             `json:"total_repos"`
	OkCount      int             `json:"ok_count"`
	IssueCount   int             `json:"issue_count"`
	MissingTotal int             `json:"missing_total"`
	ExtraTotal   int             `json:"extra_total"`
	Repos        []EnvRepoReport `json:"repos"`
	CheckedAt    string          `json:"checked_at"`
}

// AICLITool describes a supported AI coding CLI and whether its binary is available in PATH.
type AICLITool struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Binary    string `json:"binary"`
	Available bool   `json:"available"`
}

// AppPreferences stores non-secret workspace/app preferences inside encrypted SQLite.
type AppPreferences struct {
	AutoLockMinutes      int         `json:"auto_lock_minutes"`      // 0 = disabled, otherwise minutes (1..240)
	IDECommand           string      `json:"ide_command"`            // empty = auto-detect (code, cursor, etc.)
	DetectedIDE          string      `json:"detected_ide"`           // read-only detected binary name/path
	DefaultAICLI         string      `json:"default_ai_cli"`         // "" | "claude" | "agy" | "codex"
	DetectedAICLIs       []AICLITool `json:"detected_ai_clis"`       // read-only list populated at runtime
	DefaultCloneDir      string      `json:"default_clone_dir"`      // remembered destination folder for GitHub clones
	DefaultCloneProtocol string      `json:"default_clone_protocol"` // "ssh" (default) | "https"
	SyncOnStartup        bool        `json:"sync_on_startup"`        // auto-sync active workspace on open and switch
}

// UpdateInfo describes the latest public GitHub release compared to the running version.
type UpdateInfo struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	UpdateAvailable bool   `json:"update_available"`
	ReleaseURL      string `json:"release_url"`
	AssetName       string `json:"asset_name"`
	AssetURL        string `json:"asset_url"`
	ChecksumsURL    string `json:"checksums_url"`
	CanAutoInstall  bool   `json:"can_auto_install"`
	ReleaseNotes    string `json:"release_notes,omitempty"`
}

// UpdateStatusEvent reports live progress while downloading, verifying, and installing an update.
type UpdateStatusEvent struct {
	Stage   string `json:"stage"` // downloading | verifying | installing | restarting | error
	Message string `json:"message"`
}

// --- GitHub Quick Clone ---

// RemoteRepo represents a GitHub repository available to clone from the workspace PAT.
type RemoteRepo struct {
	ID                int64  `json:"id"`
	Owner             string `json:"owner"`
	Name              string `json:"name"`
	FullName          string `json:"full_name"`
	Private           bool   `json:"private"`
	DefaultBranch     string `json:"default_branch"`
	SSHURL            string `json:"ssh_url"`
	CloneURL          string `json:"clone_url"`
	SuggestedGroup    string `json:"suggested_group"`
	SuggestedRole     string `json:"suggested_role"`
	AlreadyRegistered bool   `json:"already_registered"`
	AlreadyClonedPath string `json:"already_cloned_path,omitempty"`
}

// CloneRepoInput describes a user-selected GitHub repository and target branch to clone and register.
type CloneRepoInput struct {
	Owner         string `json:"owner"`
	Name          string `json:"name"`
	Branch        string `json:"branch"`
	GroupName     string `json:"group_name"`
	RoleLabel     string `json:"role_label"`
	SSHURL        string `json:"ssh_url"`
	CloneURL      string `json:"clone_url"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
}

// CloneRepoResult captures the final outcome for a single repository in a batch clone operation.
type CloneRepoResult struct {
	FullName  string `json:"full_name"`
	Name      string `json:"name"`
	Branch    string `json:"branch"`
	LocalPath string `json:"local_path,omitempty"`
	Status    string `json:"status"` // cloned | imported | skipped | error
	Error     string `json:"error,omitempty"`
}

// CloneProgressEvent is emitted over Wails events ("clone:progress") as each repo transitions state.
type CloneProgressEvent struct {
	RunID     string `json:"run_id"`
	FullName  string `json:"full_name"`
	Name      string `json:"name"`
	Branch    string `json:"branch"`
	Status    string `json:"status"` // cloning | cloned | imported | skipped | error
	LocalPath string `json:"local_path,omitempty"`
	Error     string `json:"error,omitempty"`
}

// CloneBatchResult summarizes a batch clone-and-import run.
type CloneBatchResult struct {
	RunID         string            `json:"run_id"`
	DestRoot      string            `json:"dest_root"`
	Total         int               `json:"total"`
	Cloned        int               `json:"cloned"`
	Imported      int               `json:"imported"`
	Skipped       int               `json:"skipped"`
	Failed        int               `json:"failed"`
	GroupsCreated int               `json:"groups_created"`
	Results       []CloneRepoResult `json:"results"`
}

// DirEntry represents a single child subdirectory for the in-app folder picker.
type DirEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// DirListResult holds the current directory, its parent path, and sorted subdirectories.
type DirListResult struct {
	Current string     `json:"current"`
	Parent  string     `json:"parent"`
	Dirs    []DirEntry `json:"dirs"`
}

// WorkspaceCloneConfig exposes the active GitHub SSH host alias (e.g. github.com or ~/.ssh/config alias)
// and available GitHub aliases detected on the machine.
type WorkspaceCloneConfig struct {
	SSHHost        string   `json:"ssh_host"`
	AvailableHosts []string `json:"available_hosts"`
}

// AuditLogEntry records a sensitive local security/operational event without any secret values.
type AuditLogEntry struct {
	ID         string  `json:"id"`
	Action     string  `json:"action"`   // key.import | key.delete | key.passphrase_update | ssh.open | deploy.start | deploy.success | deploy.failed | deploy.cancelled
	Category   string  `json:"category"` // key | ssh | deploy
	GroupID    *string `json:"group_id"`
	GroupName  string  `json:"group_name"`
	ServerID   *string `json:"server_id"`
	ServerName string  `json:"server_name"`
	TargetName string  `json:"target_name"`
	Status     string  `json:"status"` // ok | error | cancelled | started
	ExitCode   *int    `json:"exit_code"`
	Detail     string  `json:"detail"`
	CreatedAt  string  `json:"created_at"`
}
