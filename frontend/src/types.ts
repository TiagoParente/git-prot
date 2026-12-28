export type VaultState = 'uninitialized' | 'locked' | 'unlocked';

export interface VaultStatus {
  state: VaultState;
  db_path: string;
  git_ready: boolean;
  git_version?: string;
  app_version?: string;
  error?: string;
}

export interface InitVaultResult {
  status: VaultStatus;
  recovery_key: string;
}

export interface Workspace {
  id: string;
  name: string;
  slug: string;
  description: string;
  color: string;
  sort_order: number;
  group_count: number;
  repo_count: number;
  created_at: string;
}

export interface WorkspaceInput {
  name: string;
  description: string;
  color: string;
}

export interface SystemGroup {
  id: string;
  workspace_id: string;
  name: string;
  slug: string;
  description: string;
  color: string;
  sort_order: number;
  repo_count: number;
  created_at: string;
}

export interface Repository {
  id: string;
  workspace_id: string;
  group_id: string | null;
  name: string;
  role_label: string;
  color: string;
  tags: string[];
  local_path: string;
  remote_url: string;
  default_branch: string;
  current_branch: string;
  ahead_count: number;
  behind_count: number;
  dirty_count: number;
  last_error: string;
  last_sync_at: string | null;
  issues_synced_at: string | null;
}

export interface ScannedRepo {
  name: string;
  local_path: string;
  remote_url: string;
  current_branch: string;
  suggested_group: string;
  suggested_role: string;
  already_registered: boolean;
}

export interface ScanResult {
  root_path: string;
  repos: ScannedRepo[];
  duration_ms: number;
  warnings?: string[];
}

export interface ImportRepoInput {
  workspace_id: string;
  local_path: string;
  name: string;
  group_name: string;
  role_label: string;
  color: string;
  tags: string[];
  remote_url: string;
  default_branch: string;
}

export interface ImportResult {
  groups_created: number;
  repos_added: number;
  repos_skipped: number;
}

export interface GroupInput {
  workspace_id: string;
  name: string;
  description: string;
  color: string;
  sort_order: number;
}

export interface RepoUpdateInput {
  group_id: string | null;
  name: string;
  role_label: string;
  color: string;
  tags: string[];
}

export interface RepoSyncStatus {
  repo_id: string;
  repo_name: string;
  current_branch: string;
  ahead_count: number;
  behind_count: number;
  dirty_count: number;
  error?: string;
  synced_at?: string;
}

export interface GroupSyncResult {
  group_id: string;
  total: number;
  succeeded: number;
  failed: number;
  results: RepoSyncStatus[];
}

export interface WorkspaceSyncResult {
  workspace_id: string;
  total: number;
  succeeded: number;
  failed: number;
  results: RepoSyncStatus[];
}

export interface GitHubPATStatus {
  workspace_id: string;
  configured: boolean;
}

export interface CachedIssue {
  id: string;
  group_id: string | null;
  group_name?: string;
  group_color?: string;
  repo_id: string;
  repo_name: string;
  number: number;
  title: string;
  state: 'open' | 'closed' | string;
  labels: string[];
  assignees: string[];
  comments_count: number;
  seen_comments_count: number;
  html_url: string;
  updated_at: string;
}

export interface IssueSyncResult {
  workspace_id?: string;
  group_id: string;
  repos_synced: number;
  issues_synced: number;
  warnings?: string[];
  synced_at: string;
}

export interface IssueListResult {
  issues: CachedIssue[];
  labels: string[];
  last_synced_at: string | null;
}

export interface IssueComment {
  id: number;
  author: string;
  body: string;
  html_url: string;
  created_at: string;
  updated_at: string;
}

export interface IssueDetail {
  number: number;
  title: string;
  state: 'open' | 'closed' | string;
  author: string;
  body: string;
  labels: string[];
  assignees: string[];
  html_url: string;
  created_at: string;
  updated_at: string;
  comments: IssueComment[];
}

export interface PendingFile {
  path: string;
  original_path?: string;
  status: 'modified' | 'added' | 'deleted' | 'renamed' | 'copied' | 'untracked' | 'conflicted' | string;
  code: string;
  staged: boolean;
  unstaged: boolean;
}

export interface PendingFilesResult {
  files: PendingFile[];
  total: number;
  truncated: boolean;
}

export interface CommitInfo {
  hash: string;
  short_hash: string;
  author: string;
  date: string;
  subject: string;
  issue_refs: number[];
  matched_issues: CachedIssue[];
}

export type ThemeMode = 'dark' | 'light';
export type ContextTab = 'branches' | 'issues' | 'docs' | 'servers' | 'env';

export interface NoteDoc {
  id: string;
  group_id: string;
  doc_type: string;
  title: string;
  content_md: string;
  tags: string[];
  created_at: string;
  updated_at: string;
}

export interface NoteDocInput {
  group_id: string;
  doc_type: string;
  title: string;
  content_md: string;
  tags: string[];
}

export interface NoteSearchHit {
  id: string;
  group_id: string;
  group_name: string;
  doc_type: string;
  title: string;
  snippet: string;
  updated_at: string;
}

export interface KeyAsset {
  id: string;
  workspace_id: string;
  group_id: string | null;
  name: string;
  key_type: 'ssh_ed25519' | 'ssh_rsa' | 'pem' | 'other' | string;
  fingerprint: string;
  has_passphrase: boolean;
  linked_servers: number;
  server_names?: string[];
  created_at: string;
}

export interface ImportKeyInput {
  workspace_id: string;
  group_id: string | null;
  name: string;
  key_type: string;
  source_path: string;
  passphrase: string;
}

export interface ServerGroupLink {
  server_id: string;
  group_id: string;
  group_name: string;
  group_color: string;
  deploy_cmd: string;
  notes: string;
  created_at: string;
}

export interface InlineKeyInput {
  name: string;
  key_type: string;
  source_path: string;
  passphrase: string;
  scope?: 'workspace' | 'group' | string;
}

export interface ServerProfile {
  id: string;
  workspace_id: string;
  group_id: string;
  name: string;
  environment_label: string;
  is_critical: boolean;
  host: string;
  port: number;
  user: string;
  key_asset_id: string | null;
  key_asset_name?: string;
  key_fingerprint?: string;
  deploy_cmd: string;
  default_deploy_cmd?: string;
  link_deploy_cmd?: string;
  notes: string;
  linked_groups: ServerGroupLink[];
  created_at: string;
  updated_at: string;
}

export interface ServerProfileInput {
  workspace_id: string;
  group_id: string;
  group_ids?: string[];
  sync_groups?: boolean;
  name: string;
  environment_label: string;
  is_critical: boolean;
  host: string;
  port: number;
  user: string;
  key_asset_id: string | null;
  deploy_cmd: string;
  notes: string;
}

export interface DeployStartResult {
  run_id: string;
  server_id: string;
  server_name: string;
  started_at: string;
}

export interface DeployLogEvent {
  run_id: string;
  server_id: string;
  stream: 'stdout' | 'stderr' | 'system' | string;
  line: string;
  timestamp: string;
}

export interface DeployDoneEvent {
  run_id: string;
  server_id: string;
  status: 'success' | 'failed' | 'cancelled' | string;
  exit_code: number;
  error?: string;
  finished_at: string;
}

export interface EnvRepoReport {
  repo_id: string;
  repo_name: string;
  local_path: string;
  role_label: string;
  has_example: boolean;
  has_env: boolean;
  example_file: string;
  env_file: string;
  total_example: number;
  total_env: number;
  missing_keys: string[];
  extra_keys: string[];
  duplicate_keys?: string[];
  error?: string;
  status: 'ok' | 'missing' | 'extra' | 'both' | 'no_example' | 'no_env' | 'error' | string;
}

export interface EnvGroupReport {
  group_id: string;
  total_repos: number;
  ok_count: number;
  issue_count: number;
  missing_total: number;
  extra_total: number;
  repos: EnvRepoReport[];
  checked_at: string;
}

export interface AICLITool {
  id: string;
  label: string;
  binary: string;
  available: boolean;
}

export interface AppPreferences {
  auto_lock_minutes: number;
  ide_command: string;
  detected_ide: string;
  default_ai_cli: string;
  detected_ai_clis: AICLITool[];
  default_clone_dir: string;
  default_clone_protocol: 'ssh' | 'https' | string;
  sync_on_startup: boolean;
}

export interface UpdateInfo {
  current_version: string;
  latest_version: string;
  update_available: boolean;
  release_url: string;
  asset_name: string;
  asset_url: string;
  checksums_url: string;
  can_auto_install: boolean;
  release_notes?: string;
}

export interface UpdateStatusEvent {
  stage: 'downloading' | 'verifying' | 'installing' | 'restarting' | 'error' | string;
  message: string;
}

export interface RemoteRepo {
  id: number;
  owner: string;
  name: string;
  full_name: string;
  private: boolean;
  default_branch: string;
  ssh_url: string;
  clone_url: string;
  suggested_group: string;
  suggested_role: string;
  already_registered: boolean;
  already_cloned_path?: string;
}

export interface CloneRepoInput {
  owner: string;
  name: string;
  branch: string;
  group_name: string;
  role_label: string;
  ssh_url: string;
  clone_url: string;
  default_branch: string;
  private: boolean;
}

export interface CloneRepoResult {
  full_name: string;
  name: string;
  branch: string;
  local_path?: string;
  status: 'cloned' | 'imported' | 'skipped' | 'error' | string;
  error?: string;
}

export interface CloneProgressEvent {
  run_id: string;
  full_name: string;
  name: string;
  branch: string;
  status: 'cloning' | 'cloned' | 'imported' | 'skipped' | 'error' | string;
  local_path?: string;
  error?: string;
}

export interface CloneBatchResult {
  run_id: string;
  dest_root: string;
  total: number;
  cloned: number;
  imported: number;
  skipped: number;
  failed: number;
  groups_created: number;
  results: CloneRepoResult[];
}

export interface DirEntry {
  name: string;
  path: string;
}

export interface DirListResult {
  current: string;
  parent: string;
  dirs: DirEntry[];
}

export interface WorkspaceCloneConfig {
  ssh_host: string;
  available_hosts: string[];
}

export interface AuditLogEntry {
  id: string;
  action: string;
  category: 'key' | 'ssh' | 'deploy' | string;
  group_id: string | null;
  group_name: string;
  server_id: string | null;
  server_name: string;
  target_name: string;
  status: 'ok' | 'error' | 'cancelled' | 'started' | string;
  exit_code: number | null;
  detail: string;
  created_at: string;
}

export interface ToastItem {
  id: string;
  kind: 'info' | 'success' | 'warning' | 'error';
  message: string;
}
