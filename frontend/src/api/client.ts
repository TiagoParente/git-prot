import type {
  AppPreferences,
  AuditLogEntry,
  CloneBatchResult,
  CloneRepoInput,
  CommitInfo,
  DeployStartResult,
  DirListResult,
  EnvGroupReport,
  GitHubPATStatus,
  GroupInput,
  GroupSyncResult,
  ImportKeyInput,
  ImportRepoInput,
  ImportResult,
  InitVaultResult,
  InlineKeyInput,
  IssueListResult,
  IssueDetail,
  IssueSyncResult,
  KeyAsset,
  NoteDoc,
  NoteDocInput,
  NoteSearchHit,
  PendingFilesResult,
  RemoteRepo,
  Repository,
  RepoSyncStatus,
  RepoUpdateInput,
  ScanResult,
  ServerProfile,
  ServerProfileInput,
  SystemGroup,
  UpdateInfo,
  VaultStatus,
  Workspace,
  WorkspaceCloneConfig,
  WorkspaceInput,
  WorkspaceSyncResult,
} from '../types';

interface WailsAppBindings {
  GetVaultStatus(): Promise<VaultStatus>;
  CheckForUpdates(): Promise<UpdateInfo>;
  InstallUpdate(): Promise<void>;
  InitVault(): Promise<InitVaultResult>;
  LockVault(): Promise<VaultStatus>;
  UnlockVaultWithKeyring(): Promise<VaultStatus>;
  UnlockVaultWithRecoveryKey(recoveryKey: string): Promise<VaultStatus>;

  ListWorkspaces(): Promise<Workspace[]>;
  CreateWorkspace(input: WorkspaceInput): Promise<Workspace>;
  UpdateWorkspace(id: string, input: WorkspaceInput): Promise<Workspace>;
  DeleteWorkspace(id: string): Promise<void>;

  SelectRootDirectory(): Promise<string>;
  SelectDirectory(defaultDir: string): Promise<string>;
  ListDirectories(rawPath: string): Promise<DirListResult>;
  ScanDirectory(rootPath: string): Promise<ScanResult>;
  ImportRepositories(items: ImportRepoInput[]): Promise<ImportResult>;

  ListGroups(workspaceID: string): Promise<SystemGroup[]>;
  CreateGroup(input: GroupInput): Promise<SystemGroup>;
  UpdateGroup(id: string, input: GroupInput): Promise<SystemGroup>;
  ReorderGroups(workspaceID: string, orderedIDs: string[]): Promise<void>;
  DeleteGroup(id: string, confirmText: string, keyAction: string): Promise<void>;

  ListRepositories(workspaceID: string): Promise<Repository[]>;
  UpdateRepository(id: string, input: RepoUpdateInput): Promise<Repository>;
  RemoveRepository(id: string): Promise<void>;

  RefreshGroupLocalStatus(groupID: string): Promise<RepoSyncStatus[]>;
  SyncRepository(repoID: string): Promise<RepoSyncStatus>;
  SyncGroup(groupID: string): Promise<GroupSyncResult>;
  SyncWorkspace(workspaceID: string): Promise<WorkspaceSyncResult>;

  GetGitHubPATStatus(workspaceID: string): Promise<GitHubPATStatus>;
  SaveGitHubPAT(workspaceID: string, token: string): Promise<GitHubPATStatus>;
  DeleteGitHubPAT(workspaceID: string): Promise<void>;
  SyncGroupIssues(groupID: string): Promise<IssueSyncResult>;
  SyncWorkspaceIssues(workspaceID: string): Promise<IssueSyncResult>;
  ListGroupIssues(groupID: string, stateFilter: string, labelFilter: string, search: string): Promise<IssueListResult>;
  ListWorkspaceIssues(
    workspaceID: string,
    groupFilter: string,
    stateFilter: string,
    labelFilter: string,
    search: string,
  ): Promise<IssueListResult>;
  CountWorkspaceOpenIssues(workspaceID: string): Promise<number>;
  GetIssueDetail(repoID: string, number: number): Promise<IssueDetail>;

  ListRepoPendingFiles(repoID: string): Promise<PendingFilesResult>;
  ListRepoCommitsWithIssues(repoID: string, limit: number): Promise<CommitInfo[]>;
  OpenExternalURL(rawURL: string): Promise<void>;
  OpenDocURL(rawURL: string): Promise<void>;

  ListNoteDocs(groupID: string): Promise<NoteDoc[]>;
  CreateNoteDoc(input: NoteDocInput): Promise<NoteDoc>;
  UpdateNoteDoc(id: string, input: NoteDocInput): Promise<NoteDoc>;
  DeleteNoteDoc(id: string): Promise<void>;
  SearchNotes(workspaceID: string, query: string, limit: number): Promise<NoteSearchHit[]>;

  SelectKeyFile(): Promise<string>;
  ImportKeyAsset(input: ImportKeyInput): Promise<KeyAsset>;
  ListKeyAssets(workspaceID: string, groupID: string): Promise<KeyAsset[]>;
  UpdateKeyPassphrase(keyID: string, passphrase: string): Promise<void>;
  DeleteKeyAsset(keyID: string): Promise<void>;

  ListWorkspaceServers(workspaceID: string): Promise<ServerProfile[]>;
  ListServerProfiles(groupID: string): Promise<ServerProfile[]>;
  CreateServerProfile(input: ServerProfileInput): Promise<ServerProfile>;
  UpdateServerProfile(id: string, input: ServerProfileInput): Promise<ServerProfile>;
  SaveServerWithOptionalKey(
    id: string,
    input: ServerProfileInput,
    inlineKey: InlineKeyInput | null,
  ): Promise<ServerProfile>;
  LinkServerToGroup(serverID: string, groupID: string, deployCmd: string, notes: string): Promise<void>;
  UnlinkServerFromGroup(serverID: string, groupID: string): Promise<void>;
  DeleteServerProfile(id: string, confirmText: string): Promise<void>;

  OpenServerSSH(serverID: string): Promise<void>;
  StartDeploy(serverID: string, confirmText: string): Promise<DeployStartResult>;
  StartDeployForGroup(serverID: string, groupID: string, confirmText: string): Promise<DeployStartResult>;
  CancelDeploy(runID: string): Promise<void>;

  CheckGroupEnv(groupID: string): Promise<EnvGroupReport>;
  GetRepoEnvContent(repoID: string, filename: string): Promise<string>;
  CreateRepoEnvFile(repoID: string, filename: string, content: string, overwrite: boolean): Promise<void>;
  CloneRepoEnvFile(
    srcRepoID: string,
    srcName: string,
    dstRepoID: string,
    dstName: string,
    overwrite: boolean,
  ): Promise<void>;
  OpenGroupInIDE(groupID: string): Promise<string>;
  OpenRepoInIDE(repoID: string): Promise<string>;
  OpenInAICLI(cliID: string, primaryRepoID: string, extraRepoIDs: string[]): Promise<string>;
  GetPreferences(): Promise<AppPreferences>;
  SavePreferences(autoLockMinutes: number, ideCommand: string, syncOnStartup: boolean): Promise<AppPreferences>;
  SaveClonePreferences(defaultDir: string, protocol: string): Promise<AppPreferences>;
  GetWorkspaceCloneConfig(workspaceID: string): Promise<WorkspaceCloneConfig>;
  SaveWorkspaceCloneSSHHost(workspaceID: string, sshHost: string): Promise<void>;
  ListAuditLogs(groupID: string, category: string, limit: number): Promise<AuditLogEntry[]>;
  ListGitHubRepos(workspaceID: string, destRoot: string): Promise<RemoteRepo[]>;
  ListGitHubRepoBranches(workspaceID: string, owner: string, repo: string): Promise<string[]>;
  CloneRepositories(
    workspaceID: string,
    destRoot: string,
    protocol: string,
    items: CloneRepoInput[],
  ): Promise<CloneBatchResult>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsAppBindings;
      };
    };
    runtime?: {
      EventsOn(eventName: string, callback: (...data: unknown[]) => void): () => void;
    };
  }
}

export function onWailsEvent<T>(eventName: string, callback: (payload: T) => void): () => void {
  if (!window.runtime?.EventsOn) {
    return () => {};
  }
  return window.runtime.EventsOn(eventName, (...args: unknown[]) => {
    if (args.length > 0) {
      callback(args[0] as T);
    }
  });
}

export function isWailsRuntime(): boolean {
  return Boolean(window.go?.main?.App);
}

function requireApp(): WailsAppBindings {
  const app = window.go?.main?.App;
  if (!app) {
    throw new Error('Runtime Wails indisponível. Execute o gitProt via `wails dev -tags webkit2_41` ou binário desktop.');
  }
  return app;
}

export function normalizeError(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === 'string') return err;
  return 'Erro inesperado ao executar operação local.';
}

export const api = {
  getVaultStatus: () => requireApp().GetVaultStatus(),
  checkForUpdates: () => requireApp().CheckForUpdates(),
  installUpdate: () => requireApp().InstallUpdate(),
  initVault: () => requireApp().InitVault(),
  lockVault: () => requireApp().LockVault(),
  unlockVaultWithKeyring: () => requireApp().UnlockVaultWithKeyring(),
  unlockVaultWithRecoveryKey: (key: string) => requireApp().UnlockVaultWithRecoveryKey(key),

  listWorkspaces: () => requireApp().ListWorkspaces(),
  createWorkspace: (input: WorkspaceInput) => requireApp().CreateWorkspace(input),
  updateWorkspace: (id: string, input: WorkspaceInput) => requireApp().UpdateWorkspace(id, input),
  deleteWorkspace: (id: string) => requireApp().DeleteWorkspace(id),

  selectRootDirectory: () => requireApp().SelectRootDirectory(),
  selectDirectory: (defaultDir = '') => requireApp().SelectDirectory(defaultDir),
  listDirectories: (rawPath = '') => requireApp().ListDirectories(rawPath),
  scanDirectory: (rootPath: string) => requireApp().ScanDirectory(rootPath),
  importRepositories: (items: ImportRepoInput[]) => requireApp().ImportRepositories(items),

  listGroups: (workspaceID: string) => requireApp().ListGroups(workspaceID),
  createGroup: (input: GroupInput) => requireApp().CreateGroup(input),
  updateGroup: (id: string, input: GroupInput) => requireApp().UpdateGroup(id, input),
  reorderGroups: (workspaceID: string, orderedIDs: string[]) => requireApp().ReorderGroups(workspaceID, orderedIDs),
  deleteGroup: (id: string, confirmText: string, keyAction: string) =>
    requireApp().DeleteGroup(id, confirmText, keyAction),

  listRepositories: (workspaceID: string) => requireApp().ListRepositories(workspaceID),
  updateRepository: (id: string, input: RepoUpdateInput) => requireApp().UpdateRepository(id, input),
  removeRepository: (id: string) => requireApp().RemoveRepository(id),

  refreshGroupLocalStatus: (groupID: string) => requireApp().RefreshGroupLocalStatus(groupID),
  syncRepository: (repoID: string) => requireApp().SyncRepository(repoID),
  syncGroup: (groupID: string) => requireApp().SyncGroup(groupID),
  syncWorkspace: (workspaceID: string) => requireApp().SyncWorkspace(workspaceID),

  getGitHubPATStatus: (workspaceID: string) => requireApp().GetGitHubPATStatus(workspaceID),
  saveGitHubPAT: (workspaceID: string, token: string) => requireApp().SaveGitHubPAT(workspaceID, token),
  deleteGitHubPAT: (workspaceID: string) => requireApp().DeleteGitHubPAT(workspaceID),
  syncGroupIssues: (groupID: string) => requireApp().SyncGroupIssues(groupID),
  syncWorkspaceIssues: (workspaceID: string) => requireApp().SyncWorkspaceIssues(workspaceID),
  listGroupIssues: (groupID: string, stateFilter: string, labelFilter: string, search: string) =>
    requireApp().ListGroupIssues(groupID, stateFilter, labelFilter, search),
  listWorkspaceIssues: (
    workspaceID: string,
    groupFilter: string,
    stateFilter: string,
    labelFilter: string,
    search: string,
  ) => requireApp().ListWorkspaceIssues(workspaceID, groupFilter, stateFilter, labelFilter, search),
  countWorkspaceOpenIssues: (workspaceID: string) => requireApp().CountWorkspaceOpenIssues(workspaceID),
  getIssueDetail: (repoID: string, number: number) => requireApp().GetIssueDetail(repoID, number),

  listRepoPendingFiles: (repoID: string) => requireApp().ListRepoPendingFiles(repoID),
  listRepoCommitsWithIssues: (repoID: string, limit = 30) => requireApp().ListRepoCommitsWithIssues(repoID, limit),
  openExternalURL: (rawURL: string) => requireApp().OpenExternalURL(rawURL),
  openDocURL: (rawURL: string) => requireApp().OpenDocURL(rawURL),

  listNoteDocs: (groupID: string) => requireApp().ListNoteDocs(groupID),
  createNoteDoc: (input: NoteDocInput) => requireApp().CreateNoteDoc(input),
  updateNoteDoc: (id: string, input: NoteDocInput) => requireApp().UpdateNoteDoc(id, input),
  deleteNoteDoc: (id: string) => requireApp().DeleteNoteDoc(id),
  searchNotes: (workspaceID: string, query: string, limit = 15) => requireApp().SearchNotes(workspaceID, query, limit),

  selectKeyFile: () => requireApp().SelectKeyFile(),
  importKeyAsset: (input: ImportKeyInput) => requireApp().ImportKeyAsset(input),
  listKeyAssets: (workspaceID: string, groupID = '') => requireApp().ListKeyAssets(workspaceID, groupID),
  updateKeyPassphrase: (keyID: string, passphrase: string) => requireApp().UpdateKeyPassphrase(keyID, passphrase),
  deleteKeyAsset: (keyID: string) => requireApp().DeleteKeyAsset(keyID),

  listWorkspaceServers: (workspaceID: string) => requireApp().ListWorkspaceServers(workspaceID),
  listServerProfiles: (groupID: string) => requireApp().ListServerProfiles(groupID),
  createServerProfile: (input: ServerProfileInput) => requireApp().CreateServerProfile(input),
  updateServerProfile: (id: string, input: ServerProfileInput) => requireApp().UpdateServerProfile(id, input),
  saveServerWithOptionalKey: (id: string, input: ServerProfileInput, inlineKey: InlineKeyInput | null = null) =>
    requireApp().SaveServerWithOptionalKey(id, input, inlineKey),
  linkServerToGroup: (serverID: string, groupID: string, deployCmd: string, notes: string) =>
    requireApp().LinkServerToGroup(serverID, groupID, deployCmd, notes),
  unlinkServerFromGroup: (serverID: string, groupID: string) =>
    requireApp().UnlinkServerFromGroup(serverID, groupID),
  deleteServerProfile: (id: string, confirmText = '') => requireApp().DeleteServerProfile(id, confirmText),

  openServerSSH: (serverID: string) => requireApp().OpenServerSSH(serverID),
  startDeploy: (serverID: string, confirmText: string) => requireApp().StartDeploy(serverID, confirmText),
  startDeployForGroup: (serverID: string, groupID: string, confirmText: string) =>
    requireApp().StartDeployForGroup(serverID, groupID, confirmText),
  cancelDeploy: (runID: string) => requireApp().CancelDeploy(runID),

  checkGroupEnv: (groupID: string) => requireApp().CheckGroupEnv(groupID),
  getRepoEnvContent: (repoID: string, filename: string) => requireApp().GetRepoEnvContent(repoID, filename),
  createRepoEnvFile: (repoID: string, filename: string, content: string, overwrite: boolean) =>
    requireApp().CreateRepoEnvFile(repoID, filename, content, overwrite),
  cloneRepoEnvFile: (srcRepoID: string, srcName: string, dstRepoID: string, dstName: string, overwrite: boolean) =>
    requireApp().CloneRepoEnvFile(srcRepoID, srcName, dstRepoID, dstName, overwrite),
  openGroupInIDE: (groupID: string) => requireApp().OpenGroupInIDE(groupID),
  openRepoInIDE: (repoID: string) => requireApp().OpenRepoInIDE(repoID),
  openInAICLI: (cliID: string, primaryRepoID: string, extraRepoIDs: string[]) =>
    requireApp().OpenInAICLI(cliID, primaryRepoID, extraRepoIDs),
  getPreferences: () => requireApp().GetPreferences(),
  savePreferences: (autoLockMinutes: number, ideCommand: string, syncOnStartup: boolean) =>
    requireApp().SavePreferences(autoLockMinutes, ideCommand, syncOnStartup),
  saveClonePreferences: (defaultDir: string, protocol: string) =>
    requireApp().SaveClonePreferences(defaultDir, protocol),
  getWorkspaceCloneConfig: (workspaceID: string) =>
    requireApp().GetWorkspaceCloneConfig(workspaceID),
  saveWorkspaceCloneSSHHost: (workspaceID: string, sshHost: string) =>
    requireApp().SaveWorkspaceCloneSSHHost(workspaceID, sshHost),
  listAuditLogs: (groupID = '', category = 'all', limit = 100) =>
    requireApp().ListAuditLogs(groupID, category, limit),
  listGitHubRepos: (workspaceID: string, destRoot = '') =>
    requireApp().ListGitHubRepos(workspaceID, destRoot),
  listGitHubRepoBranches: (workspaceID: string, owner: string, repo: string) =>
    requireApp().ListGitHubRepoBranches(workspaceID, owner, repo),
  cloneRepositories: (workspaceID: string, destRoot: string, protocol: string, items: CloneRepoInput[]) =>
    requireApp().CloneRepositories(workspaceID, destRoot, protocol, items),
};
