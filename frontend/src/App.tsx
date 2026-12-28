import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type DragEvent, type MouseEvent as ReactMouseEvent } from 'react';
import {
  AlertCircle,
  ArrowUpCircle,
  ChevronDown,
  ChevronRight,
  CloudDownload,
  FolderGit2,
  FolderSearch,
  GitBranch,
  GripVertical,
  Inbox,
  KeyRound,
  Layers,
  Loader2,
  Pencil,
  Plus,
  RefreshCw,
  Server,
  Sparkles,
  TerminalSquare,
  Trash2,
  X,
} from 'lucide-react';
import { api, isWailsRuntime, normalizeError, onWailsEvent } from './api/client';
import { AICLIModal } from './components/AICLIModal';
import { AuditLogModal } from './components/AuditLogModal';
import { CloneGitHubModal } from './components/CloneGitHubModal';
import { CommitList } from './components/CommitList';
import { PendingFilesList } from './components/PendingFilesList';
import { DeleteGroupModal, type ExclusiveKeyDeleteAction } from './components/DeleteGroupModal';
import { DocsPanel } from './components/DocsPanel';
import { EnvCheckPanel } from './components/EnvCheckPanel';
import { GlobalReposView, getExtraRepoTags } from './components/GlobalReposView';
import { GlobalServersView } from './components/GlobalServersView';
import { GroupModal } from './components/GroupModal';
import { IssuesPanel } from './components/IssuesPanel';
import { LockScreen } from './components/LockScreen';
import { OnboardingModal } from './components/OnboardingModal';
import { QuickFindModal } from './components/QuickFindModal';
import { RepoEditModal } from './components/RepoEditModal';
import { ScannerModal } from './components/ScannerModal';
import { ServersPanel } from './components/ServersPanel';
import { SettingsModal } from './components/SettingsModal';
import { ToastStack } from './components/Toast';
import { TopBar } from './components/TopBar';
import { WorkspaceModal } from './components/WorkspaceModal';
import type {
  AppPreferences,
  CloneBatchResult,
  ContextTab,
  GroupInput,
  ImportResult,
  Repository,
  RepoUpdateInput,
  SystemGroup,
  ThemeMode,
  ToastItem,
  UpdateInfo,
  UpdateStatusEvent,
  VaultStatus,
  Workspace,
  WorkspaceInput,
} from './types';

const UNGROUPED_ID = '__ungrouped__';
const DND_GROUP_MIME = 'application/x-gitprot-group';
const DND_REPO_MIME = 'application/x-gitprot-repo';
const LS_THEME = 'gitprot.theme';
const LS_COL1 = 'gitprot.col1Width';
const LS_COL2 = 'gitprot.col2Width';
const LS_WORKSPACE = 'gitprot.activeWorkspaceId';
const LS_INFRA_COLLAPSED = 'gitprot.infraCollapsed';

function readStoredNumber(key: string, fallback: number, min: number, max: number): number {
  const raw = window.localStorage.getItem(key);
  const parsed = raw ? Number.parseInt(raw, 10) : fallback;
  if (!Number.isFinite(parsed)) return fallback;
  return Math.min(max, Math.max(min, parsed));
}

function formatSyncTime(iso: string | null): string {
  if (!iso) return 'nunca';
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) return iso;
  const diffMin = Math.floor((Date.now() - dt.getTime()) / 60000);
  if (diffMin < 1) return 'agora';
  if (diffMin < 60) return `há ${diffMin}m`;
  const diffH = Math.floor(diffMin / 60);
  if (diffH < 24) return `há ${diffH}h`;
  return dt.toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit' });
}

export function App() {
  const runtimeAvailable = isWailsRuntime();

  const [theme, setTheme] = useState<ThemeMode>(() => {
    const saved = window.localStorage.getItem(LS_THEME);
    return saved === 'light' ? 'light' : 'dark';
  });

  const [col1Width, setCol1Width] = useState(() => readStoredNumber(LS_COL1, 224, 180, 300));
  const [col2Width, setCol2Width] = useState(() => readStoredNumber(LS_COL2, 268, 220, 360));
  const [draggingCol, setDraggingCol] = useState<1 | 2 | null>(null);
  const dragStartRef = useRef<{ x: number; w: number }>({ x: 0, w: 0 });

  const [vaultStatus, setVaultStatus] = useState<VaultStatus>({
    state: 'uninitialized',
    db_path: '',
    git_ready: true,
  });
  const [loadingBoot, setLoadingBoot] = useState(true);
  const [authBusy, setAuthBusy] = useState(false);
  const [authError, setAuthError] = useState<string | null>(null);
  const [pendingRecoveryKey, setPendingRecoveryKey] = useState<string | null>(null);

  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [activeWorkspaceId, setActiveWorkspaceId] = useState<string | null>(() =>
    window.localStorage.getItem(LS_WORKSPACE),
  );
  const [patConfigured, setPatConfigured] = useState(false);
  const [patLoaded, setPatLoaded] = useState(false);

  const [groups, setGroups] = useState<SystemGroup[]>([]);
  const [repos, setRepos] = useState<Repository[]>([]);
  const [activeGroupId, setActiveGroupId] = useState<string | null>(null);
  const [focusedRepoId, setFocusedRepoId] = useState<string | null>(null);
  const [expandedPanel, setExpandedPanel] = useState<{ repoId: string; kind: 'commits' | 'pending' } | null>(null);
  const [activeTab, setActiveTab] = useState<ContextTab>('branches');
  const [mainView, setMainView] = useState<'systems' | 'repos' | 'servers' | 'issues'>('systems');
  const [workspaceServersCount, setWorkspaceServersCount] = useState<number>(0);
  const [workspaceOpenIssuesCount, setWorkspaceOpenIssuesCount] = useState<number>(0);
  const [infraCollapsed, setInfraCollapsed] = useState<boolean>(() =>
    window.localStorage.getItem(LS_INFRA_COLLAPSED) === 'true',
  );
  const [selectedDocId, setSelectedDocId] = useState<string | null>(null);
  const [openIssuesCount, setOpenIssuesCount] = useState<number | null>(null);
  const [issuesRefreshKey, setIssuesRefreshKey] = useState(0);

  const [syncingGroup, setSyncingGroup] = useState(false);
  const [syncingWorkspace, setSyncingWorkspace] = useState(false);
  const [syncingRepoIds, setSyncingRepoIds] = useState<Record<string, boolean>>({});

  // Drag & drop group reordering and repo-to-group move state
  const [draggedGroupId, setDraggedGroupId] = useState<string | null>(null);
  const [dragOverGroupId, setDragOverGroupId] = useState<string | null>(null);
  const [draggedRepoId, setDraggedRepoId] = useState<string | null>(null);
  const [dragOverRepoGroupId, setDragOverRepoGroupId] = useState<string | null>(null);

  const [showScanner, setShowScanner] = useState(false);
  const [showClone, setShowClone] = useState(false);
  const [showPalette, setShowPalette] = useState(false);
  const [showSettings, setShowSettings] = useState(false);
  const [showAudit, setShowAudit] = useState(false);
  const [auditDefaultCurrentGroup, setAuditDefaultCurrentGroup] = useState(true);
  const [openingIDE, setOpeningIDE] = useState(false);
  const [aiCLIModal, setAiCLIModal] = useState<{ repoIds: string[]; epoch: number } | null>(null);
  const [preferences, setPreferences] = useState<AppPreferences>({
    auto_lock_minutes: 15,
    ide_command: '',
    detected_ide: '',
    default_ai_cli: '',
    detected_ai_clis: [],
    default_clone_dir: '',
    default_clone_protocol: 'ssh',
    sync_on_startup: false,
  });
  const [workspaceModal, setWorkspaceModal] = useState<{ mode: 'create' | 'edit'; workspace?: Workspace } | null>(null);
  const [groupModal, setGroupModal] = useState<{ mode: 'create' | 'edit'; group?: SystemGroup } | null>(null);
  const [groupContextMenu, setGroupContextMenu] = useState<{
    group: SystemGroup;
    x: number;
    y: number;
  } | null>(null);
  const [menuPosition, setMenuPosition] = useState<{ left: number; top: number } | null>(null);
  const groupContextMenuRef = useRef<HTMLDivElement | null>(null);
  const [deletingGroup, setDeletingGroup] = useState<SystemGroup | null>(null);
  const [editingRepo, setEditingRepo] = useState<Repository | null>(null);

  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const [updateInfo, setUpdateInfo] = useState<UpdateInfo | null>(null);
  const [updateStatus, setUpdateStatus] = useState<UpdateStatusEvent | null>(null);
  const [installingUpdate, setInstallingUpdate] = useState(false);
  const [updateDismissed, setUpdateDismissed] = useState(false);
  const vaultEpochRef = useRef(0);
  const workspaceEpochRef = useRef(0);
  const activeGroupIdRef = useRef<string | null>(null);
  activeGroupIdRef.current = activeGroupId;
  const activeWorkspaceIdRef = useRef<string | null>(null);
  activeWorkspaceIdRef.current = activeWorkspaceId;
  const lastAutoSyncedWsRef = useRef<string | null>(null);

  const pushToast = useCallback((kind: ToastItem['kind'], message: string) => {
    const id = `${Date.now()}-${Math.random().toString(16).slice(2, 6)}`;
    setToasts((prev) => [...prev, { id, kind, message }]);
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 4500);
  }, []);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    window.localStorage.setItem(LS_THEME, theme);
  }, [theme]);

  useEffect(() => {
    window.localStorage.setItem(LS_COL1, String(col1Width));
  }, [col1Width]);

  useEffect(() => {
    window.localStorage.setItem(LS_COL2, String(col2Width));
  }, [col2Width]);

  useEffect(() => {
    if (activeWorkspaceId) {
      window.localStorage.setItem(LS_WORKSPACE, activeWorkspaceId);
    }
  }, [activeWorkspaceId]);

  useEffect(() => {
    window.localStorage.setItem(LS_INFRA_COLLAPSED, String(infraCollapsed));
  }, [infraCollapsed]);

  const loadWorkspaceData = useCallback(async (wsId: string) => {
    const epoch = vaultEpochRef.current;
    const wsEpoch = ++workspaceEpochRef.current;
    const [gList, rList, pat, srvList, openCount] = await Promise.all([
      api.listGroups(wsId),
      api.listRepositories(wsId),
      api.getGitHubPATStatus(wsId).catch(() => null),
      api.listWorkspaceServers(wsId).catch(() => []),
      api.countWorkspaceOpenIssues(wsId).catch(() => 0),
    ]);
    if (epoch !== vaultEpochRef.current || wsEpoch !== workspaceEpochRef.current) return;
    setGroups(gList);
    setRepos(rList);
    setWorkspaceServersCount(srvList.length);
    setWorkspaceOpenIssuesCount(openCount);
    if (pat !== null) {
      setPatConfigured(pat.configured);
      setPatLoaded(true);
    } else {
      setPatConfigured(false);
      setPatLoaded(false);
    }
    setActiveGroupId((current) => {
      if (current === UNGROUPED_ID && rList.some((r) => !r.group_id)) return UNGROUPED_ID;
      if (current && gList.some((g) => g.id === current)) return current;
      if (gList.length > 0) return gList[0].id;
      if (rList.some((r) => !r.group_id)) return UNGROUPED_ID;
      return null;
    });
  }, []);

  const loadAll = useCallback(
    async (preferredWsId?: string | null) => {
      const epoch = vaultEpochRef.current;
      const [wsList, prefs] = await Promise.all([
        api.listWorkspaces(),
        api.getPreferences().catch(() => null),
      ]);
      if (epoch !== vaultEpochRef.current) return;
      if (prefs) setPreferences(prefs);
      setWorkspaces(wsList);
      if (wsList.length === 0) {
        workspaceEpochRef.current += 1;
        setActiveWorkspaceId(null);
        setGroups([]);
        setRepos([]);
        setPatConfigured(false);
        setPatLoaded(false);
        return;
      }
      const candidate = preferredWsId ?? activeWorkspaceId;
      const chosen = wsList.find((w) => w.id === candidate)?.id ?? wsList[0].id;
      if (chosen !== activeWorkspaceId) {
        setPatConfigured(false);
        setPatLoaded(false);
      }
      setActiveWorkspaceId(chosen);
      await loadWorkspaceData(chosen);
    },
    [activeWorkspaceId, loadWorkspaceData],
  );

  useEffect(() => {
    let alive = true;
    async function boot() {
      if (!runtimeAvailable) {
        setLoadingBoot(false);
        return;
      }
      try {
        const status = await api.getVaultStatus();
        if (!alive) return;
        setVaultStatus(status);
        if (status.error) setAuthError(status.error);
        if (status.state === 'unlocked') {
          await loadAll();
        }
      } catch (err) {
        if (alive) setAuthError(normalizeError(err));
      } finally {
        if (alive) setLoadingBoot(false);
      }
    }
    void boot();
    return () => {
      alive = false;
    };
    // Run only once on mount.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [runtimeAvailable]);

  useEffect(() => {
    if (!runtimeAvailable) return;
    let alive = true;
    api
      .checkForUpdates()
      .then((info) => {
        if (alive && info.update_available) {
          setUpdateInfo(info);
        }
      })
      .catch(() => {
        // Offline or rate-limited; keep startup silent.
      });
    const unsubscribe = onWailsEvent<UpdateStatusEvent>('updater:status', (evt) => {
      if (!alive) return;
      setUpdateStatus(evt);
      if (evt.stage === 'error') {
        setInstallingUpdate(false);
        pushToast('error', evt.message);
      }
    });
    return () => {
      alive = false;
      unsubscribe();
    };
  }, [pushToast, runtimeAvailable]);

  const handleInstallUpdate = useCallback(async () => {
    if (!updateInfo || installingUpdate) return;
    setInstallingUpdate(true);
    setUpdateStatus({ stage: 'downloading', message: `Preparando atualização v${updateInfo.latest_version}…` });
    try {
      await api.installUpdate();
    } catch (err) {
      const msg = normalizeError(err);
      setUpdateStatus(null);
      setInstallingUpdate(false);
      pushToast('error', msg);
    }
  }, [installingUpdate, pushToast, updateInfo]);

  // Refresh local Git status offline when switching groups.
  useEffect(() => {
    if (vaultStatus.state !== 'unlocked' || !activeGroupId || activeGroupId === UNGROUPED_ID) {
      setOpenIssuesCount(null);
      setIssuesRefreshKey(0);
      return;
    }
    let alive = true;
    async function refreshLocal() {
      try {
        const [statuses, issueRes] = await Promise.all([
          api.refreshGroupLocalStatus(activeGroupId!),
          api.listGroupIssues(activeGroupId!, 'open', '', ''),
        ]);
        if (!alive) return;
        const map = new Map(statuses.map((s) => [s.repo_id, s]));
        setRepos((prev) =>
          prev.map((r) => {
            const s = map.get(r.id);
            if (!s) return r;
            return {
              ...r,
              current_branch: s.current_branch,
              ahead_count: s.ahead_count,
              behind_count: s.behind_count,
              dirty_count: s.dirty_count,
              last_error: s.error ?? '',
            };
          }),
        );
        setOpenIssuesCount(issueRes.issues.length);
      } catch {
        // Ignore non-fatal local status refresh errors on tab switch.
      }
    }
    void refreshLocal();
    return () => {
      alive = false;
    };
  }, [activeGroupId, vaultStatus.state]);

  // Column resize pointer handlers
  useEffect(() => {
    if (!draggingCol) return;
    function onMove(e: MouseEvent) {
      const delta = e.clientX - dragStartRef.current.x;
      if (draggingCol === 1) {
        setCol1Width(Math.min(300, Math.max(180, dragStartRef.current.w + delta)));
      } else {
        setCol2Width(Math.min(360, Math.max(220, dragStartRef.current.w + delta)));
      }
    }
    function onUp() {
      setDraggingCol(null);
    }
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    return () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
  }, [draggingCol]);

  const clearLockedUIState = useCallback(() => {
    vaultEpochRef.current += 1;
    workspaceEpochRef.current += 1;
    setPendingRecoveryKey(null);
    setWorkspaces([]);
    setGroups([]);
    setRepos([]);
    setPatConfigured(false);
    setPatLoaded(false);
    setActiveGroupId(null);
    setFocusedRepoId(null);
    setExpandedPanel(null);
    setOpenIssuesCount(null);
    setIssuesRefreshKey(0);
    setSyncingGroup(false);
    setSyncingWorkspace(false);
    setSyncingRepoIds({});
    lastAutoSyncedWsRef.current = null;
    setDraggedGroupId(null);
    setDragOverGroupId(null);
    setDraggedRepoId(null);
    setDragOverRepoGroupId(null);
    setSelectedDocId(null);
    setActiveTab('branches');
    setMainView('systems');
    setWorkspaceServersCount(0);
    setWorkspaceOpenIssuesCount(0);
    setToasts([]);
    setAuthError(null);
    setShowScanner(false);
    setShowClone(false);
    setShowPalette(false);
    setShowSettings(false);
    setShowAudit(false);
    setOpeningIDE(false);
    setAiCLIModal(null);
    setWorkspaceModal(null);
    setGroupModal(null);
    setGroupContextMenu(null);
    setDeletingGroup(null);
    setEditingRepo(null);
  }, []);

  const handleLockVault = useCallback(async () => {
    if (!runtimeAvailable) return;
    clearLockedUIState();
    setVaultStatus((prev) => ({ ...prev, state: 'locked' }));
    try {
      const status = await api.lockVault();
      setVaultStatus(status);
    } catch (err) {
      setVaultStatus((prev) => ({ ...prev, state: 'locked' }));
      setAuthError(normalizeError(err));
    }
  }, [clearLockedUIState, runtimeAvailable]);

  useEffect(() => {
    if (!runtimeAvailable) return;
    return onWailsEvent<VaultStatus>('vault:locked', (status) => {
      clearLockedUIState();
      setVaultStatus((prev) => ({ ...prev, ...status, state: 'locked' }));
    });
  }, [clearLockedUIState, runtimeAvailable]);

  const handleSyncGroup = useCallback(async () => {
    if (!activeGroupId || activeGroupId === UNGROUPED_ID || syncingGroup) return;
    const epoch = vaultEpochRef.current;
    const targetGroupId = activeGroupId;
    const shouldSyncIssues = patConfigured;
    setSyncingGroup(true);
    try {
      const [gitOutcome, issuesOutcome] = await Promise.allSettled([
        api.syncGroup(targetGroupId),
        shouldSyncIssues ? api.syncGroupIssues(targetGroupId) : Promise.resolve(null),
      ]);
      if (epoch !== vaultEpochRef.current) return;

      const summaryParts: string[] = [];
      let hasWarning = false;

      if (gitOutcome.status === 'fulfilled') {
        const res = gitOutcome.value;
        const map = new Map(res.results.map((s) => [s.repo_id, s]));
        setRepos((prev) =>
          prev.map((r) => {
            const s = map.get(r.id);
            if (!s) return r;
            return {
              ...r,
              current_branch: s.current_branch,
              ahead_count: s.ahead_count,
              behind_count: s.behind_count,
              dirty_count: s.dirty_count,
              last_error: s.error ?? '',
              last_sync_at: s.synced_at || r.last_sync_at,
            };
          }),
        );
        if (res.failed > 0) {
          hasWarning = true;
          summaryParts.push(`${res.succeeded}/${res.total} repo(s) Git (${res.failed} com erro)`);
        } else {
          summaryParts.push(`${res.succeeded} repo(s) Git`);
        }
      } else {
        hasWarning = true;
        summaryParts.push(`Git falhou: ${normalizeError(gitOutcome.reason)}`);
      }

      if (shouldSyncIssues) {
        if (issuesOutcome.status === 'fulfilled' && issuesOutcome.value) {
          const iRes = issuesOutcome.value;
          if (activeGroupIdRef.current === targetGroupId) {
            setIssuesRefreshKey((k) => k + 1);
            const openRes = await api.listGroupIssues(targetGroupId, 'open', '', '').catch(() => null);
            if (epoch !== vaultEpochRef.current) return;
            if (openRes && activeGroupIdRef.current === targetGroupId) {
              setOpenIssuesCount(openRes.issues.length);
            }
          }
          if (activeWorkspaceId) {
            const wsOpenCount = await api.countWorkspaceOpenIssues(activeWorkspaceId).catch(() => null);
            if (epoch !== vaultEpochRef.current) return;
            if (wsOpenCount !== null) {
              setWorkspaceOpenIssuesCount(wsOpenCount);
            }
          }

          if (iRes.warnings && iRes.warnings.length > 0) {
            hasWarning = true;
            summaryParts.push(`${iRes.issues_synced} issue(s) (${iRes.warnings.length} aviso(s))`);
          } else {
            summaryParts.push(`${iRes.issues_synced} issue(s)`);
          }
        } else if (issuesOutcome.status === 'rejected') {
          hasWarning = true;
          summaryParts.push(`Issues falhou: ${normalizeError(issuesOutcome.reason)}`);
        }
      }

      pushToast(hasWarning ? 'warning' : 'success', `Sync ${hasWarning ? 'parcial' : 'concluído'}: ${summaryParts.join(' · ')}.`);
    } catch (err) {
      if (epoch !== vaultEpochRef.current) return;
      pushToast('error', normalizeError(err));
    } finally {
      if (epoch === vaultEpochRef.current) setSyncingGroup(false);
    }
  }, [activeGroupId, patConfigured, pushToast, syncingGroup]);

  const runWorkspaceAutoSync = useCallback(
    async (wsId: string, shouldSyncIssues: boolean) => {
      const epoch = vaultEpochRef.current;
      const wsEpoch = workspaceEpochRef.current;
      setSyncingWorkspace(true);
      try {
        const [gitOutcome, issuesOutcome] = await Promise.allSettled([
          api.syncWorkspace(wsId),
          shouldSyncIssues ? api.syncWorkspaceIssues(wsId) : Promise.resolve(null),
        ]);
        if (epoch !== vaultEpochRef.current || wsEpoch !== workspaceEpochRef.current) return;

        const summaryParts: string[] = [];
        let hasWarning = false;

        if (gitOutcome.status === 'fulfilled') {
          const res = gitOutcome.value;
          const map = new Map(res.results.map((s) => [s.repo_id, s]));
          setRepos((prev) =>
            prev.map((r) => {
              const s = map.get(r.id);
              if (!s) return r;
              return {
                ...r,
                current_branch: s.current_branch,
                ahead_count: s.ahead_count,
                behind_count: s.behind_count,
                dirty_count: s.dirty_count,
                last_error: s.error ?? '',
                last_sync_at: s.synced_at || r.last_sync_at,
              };
            }),
          );
          if (res.total > 0) {
            if (res.failed > 0) {
              hasWarning = true;
              summaryParts.push(`${res.succeeded}/${res.total} repo(s) Git (${res.failed} com erro)`);
            } else {
              summaryParts.push(`${res.succeeded} repo(s) Git`);
            }
          }
        } else {
          hasWarning = true;
          summaryParts.push(`Git falhou: ${normalizeError(gitOutcome.reason)}`);
        }

        if (shouldSyncIssues) {
          if (issuesOutcome.status === 'fulfilled' && issuesOutcome.value) {
            const iRes = issuesOutcome.value;
            setIssuesRefreshKey((k) => k + 1);
            const currentGroupId = activeGroupIdRef.current;
            const [wsOpenCount, groupOpenRes] = await Promise.all([
              api.countWorkspaceOpenIssues(wsId).catch(() => null),
              currentGroupId && currentGroupId !== UNGROUPED_ID
                ? api.listGroupIssues(currentGroupId, 'open', '', '').catch(() => null)
                : Promise.resolve(null),
            ]);
            if (epoch !== vaultEpochRef.current || wsEpoch !== workspaceEpochRef.current) return;
            if (wsOpenCount !== null) setWorkspaceOpenIssuesCount(wsOpenCount);
            if (groupOpenRes && activeGroupIdRef.current === currentGroupId) {
              setOpenIssuesCount(groupOpenRes.issues.length);
            }
            if (iRes.warnings && iRes.warnings.length > 0) {
              hasWarning = true;
              summaryParts.push(`${iRes.issues_synced} issue(s) (${iRes.warnings.length} aviso(s))`);
            } else if (iRes.repos_synced > 0 || iRes.issues_synced > 0) {
              summaryParts.push(`${iRes.issues_synced} issue(s)`);
            }
          } else if (issuesOutcome.status === 'rejected') {
            hasWarning = true;
            summaryParts.push(`Issues falhou: ${normalizeError(issuesOutcome.reason)}`);
          }
        }

        if (summaryParts.length > 0) {
          pushToast(
            hasWarning ? 'warning' : 'success',
            `Workspace atualizado${hasWarning ? ' (parcial)' : ''}: ${summaryParts.join(' · ')}.`,
          );
        }
      } catch (err) {
        if (epoch !== vaultEpochRef.current || wsEpoch !== workspaceEpochRef.current) return;
        pushToast('error', normalizeError(err));
      } finally {
        if (epoch === vaultEpochRef.current && wsEpoch === workspaceEpochRef.current) {
          setSyncingWorkspace(false);
        }
      }
    },
    [pushToast],
  );

  useEffect(() => {
    if (
      vaultStatus.state !== 'unlocked' ||
      !preferences.sync_on_startup ||
      !activeWorkspaceId ||
      !patLoaded
    ) {
      return;
    }
    if (lastAutoSyncedWsRef.current === activeWorkspaceId) return;
    lastAutoSyncedWsRef.current = activeWorkspaceId;
    void runWorkspaceAutoSync(activeWorkspaceId, patConfigured);
  }, [
    vaultStatus.state,
    preferences.sync_on_startup,
    activeWorkspaceId,
    patLoaded,
    patConfigured,
    runWorkspaceAutoSync,
  ]);

  const handleSyncSingleRepo = useCallback(
    async (repoId: string) => {
      const epoch = vaultEpochRef.current;
      setSyncingRepoIds((prev) => ({ ...prev, [repoId]: true }));
      try {
        const s = await api.syncRepository(repoId);
        if (epoch !== vaultEpochRef.current) return;
        setRepos((prev) =>
          prev.map((r) =>
            r.id === repoId
              ? {
                  ...r,
                  current_branch: s.current_branch,
                  ahead_count: s.ahead_count,
                  behind_count: s.behind_count,
                  dirty_count: s.dirty_count,
                  last_error: s.error ?? '',
                  last_sync_at: s.synced_at || r.last_sync_at,
                }
              : r,
          ),
        );
        if (s.error) {
          pushToast('error', `${s.repo_name}: ${s.error}`);
        } else {
          pushToast('success', `${s.repo_name} sincronizado.`);
        }
      } catch (err) {
        if (epoch !== vaultEpochRef.current) return;
        pushToast('error', normalizeError(err));
      } finally {
        if (epoch === vaultEpochRef.current) {
          setSyncingRepoIds((prev) => ({ ...prev, [repoId]: false }));
        }
      }
    },
    [pushToast],
  );

  // Auto-Lock por inatividade (usa deadline absoluto; focus/visibilitychange apenas verificam expiração)
  const lastActivityRef = useRef<number>(Date.now());
  useEffect(() => {
    if (vaultStatus.state !== 'unlocked' || pendingRecoveryKey || preferences.auto_lock_minutes <= 0) {
      return;
    }
    const timeoutMs = preferences.auto_lock_minutes * 60 * 1000;
    lastActivityRef.current = Date.now();

    let lockedTriggered = false;
    const checkExpired = (): boolean => {
      if (lockedTriggered) return true;
      if (Date.now() - lastActivityRef.current >= timeoutMs) {
        lockedTriggered = true;
        void handleLockVault();
        return true;
      }
      return false;
    };

    let lastRecorded = lastActivityRef.current;
    const markActivity = () => {
      if (checkExpired()) return;
      const now = Date.now();
      if (now - lastRecorded > 1000) {
        lastRecorded = now;
        lastActivityRef.current = now;
      }
    };

    const onVisibilityOrFocus = () => {
      checkExpired();
    };

    const events: (keyof WindowEventMap)[] = ['mousemove', 'mousedown', 'keydown', 'wheel', 'touchstart'];
    for (const ev of events) {
      window.addEventListener(ev, markActivity, { passive: true });
    }
    window.addEventListener('focus', onVisibilityOrFocus);
    document.addEventListener('visibilitychange', onVisibilityOrFocus);

    const intervalId = window.setInterval(checkExpired, 10000);

    return () => {
      for (const ev of events) {
        window.removeEventListener(ev, markActivity);
      }
      window.removeEventListener('focus', onVisibilityOrFocus);
      document.removeEventListener('visibilitychange', onVisibilityOrFocus);
      window.clearInterval(intervalId);
    };
  }, [handleLockVault, pendingRecoveryKey, preferences.auto_lock_minutes, vaultStatus.state]);

  const handleOpenGroupIDE = useCallback(async () => {
    if (!activeGroupId || activeGroupId === UNGROUPED_ID || openingIDE) return;
    const epoch = vaultEpochRef.current;
    setOpeningIDE(true);
    try {
      const ide = await api.openGroupInIDE(activeGroupId);
      if (epoch !== vaultEpochRef.current) return;
      pushToast('info', `Repositórios abertos em ${ide}.`);
    } catch (err) {
      if (epoch !== vaultEpochRef.current) return;
      pushToast('error', normalizeError(err));
    } finally {
      if (epoch === vaultEpochRef.current) setOpeningIDE(false);
    }
  }, [activeGroupId, openingIDE, pushToast]);

  // Global keyboard shortcuts (Ctrl+K, Ctrl+L, Ctrl+Shift+S, Esc)
  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      const mod = e.ctrlKey || e.metaKey;
      if (mod && e.key.toLowerCase() === 'k' && vaultStatus.state === 'unlocked' && !pendingRecoveryKey) {
        e.preventDefault();
        setShowPalette((v) => !v);
      } else if (mod && e.key.toLowerCase() === 'l' && vaultStatus.state === 'unlocked' && !pendingRecoveryKey) {
        e.preventDefault();
        void handleLockVault();
      } else if (mod && e.shiftKey && e.key.toLowerCase() === 's' && vaultStatus.state === 'unlocked' && !pendingRecoveryKey) {
        e.preventDefault();
        void handleSyncGroup();
      } else if (e.key === 'Escape') {
        if (groupContextMenu) setGroupContextMenu(null);
        else if (deletingGroup) setDeletingGroup(null);
        else if (aiCLIModal !== null) setAiCLIModal(null);
        else if (showAudit) setShowAudit(false);
        else if (showPalette) setShowPalette(false);
        else if (showSettings) setShowSettings(false);
        else if (workspaceModal) setWorkspaceModal(null);
        else if (groupModal) setGroupModal(null);
        else if (editingRepo) setEditingRepo(null);
        else if (showClone) setShowClone(false);
        else if (showScanner) setShowScanner(false);
        else if (focusedRepoId) setFocusedRepoId(null);
      }
    }
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [
    aiCLIModal,
    deletingGroup,
    editingRepo,
    focusedRepoId,
    groupContextMenu,
    groupModal,
    handleLockVault,
    handleSyncGroup,
    pendingRecoveryKey,
    showAudit,
    showClone,
    showPalette,
    showScanner,
    showSettings,
    vaultStatus.state,
    workspaceModal,
  ]);

  async function handleSelectWorkspace(wsId: string) {
    if (wsId === activeWorkspaceId) return;
    setActiveWorkspaceId(wsId);
    setPatConfigured(false);
    setPatLoaded(false);
    setSyncingWorkspace(false);
    setFocusedRepoId(null);
    setExpandedPanel(null);
    setActiveGroupId(null);
    setAiCLIModal(null);
    setDraggedGroupId(null);
    setDragOverGroupId(null);
    setDraggedRepoId(null);
    setDragOverRepoGroupId(null);
    try {
      await loadWorkspaceData(wsId);
    } catch (err) {
      pushToast('error', normalizeError(err));
    }
  }

  async function handleSaveWorkspace(input: WorkspaceInput) {
    if (workspaceModal?.mode === 'edit' && workspaceModal.workspace) {
      await api.updateWorkspace(workspaceModal.workspace.id, input);
      await loadAll(workspaceModal.workspace.id);
      pushToast('success', `Workspace "${input.name}" atualizado.`);
    } else {
      const created = await api.createWorkspace(input);
      await loadAll(created.id);
      pushToast('success', `Workspace "${created.name}" criado.`);
    }
  }

  async function handleDeleteWorkspace(ws: Workspace) {
    await api.deleteWorkspace(ws.id);
    await loadAll(null);
    pushToast('info', `Workspace "${ws.name}" excluído. Grupos e repos foram migrados.`);
  }

  async function handleInitVault() {
    setAuthBusy(true);
    setAuthError(null);
    try {
      const res = await api.initVault();
      setVaultStatus(res.status);
      setPendingRecoveryKey(res.recovery_key);
      await loadAll();
    } catch (err) {
      setAuthError(normalizeError(err));
    } finally {
      setAuthBusy(false);
    }
  }

  async function handleUnlockKeyring() {
    setAuthBusy(true);
    setAuthError(null);
    try {
      const status = await api.unlockVaultWithKeyring();
      setVaultStatus(status);
      await loadAll();
    } catch (err) {
      setAuthError(normalizeError(err));
    } finally {
      setAuthBusy(false);
    }
  }

  async function handleUnlockRecovery(key: string) {
    setAuthBusy(true);
    setAuthError(null);
    try {
      const status = await api.unlockVaultWithRecoveryKey(key);
      setVaultStatus(status);
      await loadAll();
      pushToast('success', 'Cofre desbloqueado e chave restaurada no Keyring do SO.');
    } catch (err) {
      setAuthError(normalizeError(err));
    } finally {
      setAuthBusy(false);
    }
  }

  async function handleImported(result: ImportResult) {
    await loadAll(activeWorkspaceId);
    pushToast(
      'success',
      `Importação concluída: ${result.repos_added} repo(s), ${result.groups_created} grupo(s) novo(s), ${result.repos_skipped} ignorado(s).`,
    );
  }

  async function handleCloned(result: CloneBatchResult, targetGroupNames: string[]) {
    const epoch = vaultEpochRef.current;
    await loadAll(activeWorkspaceId);
    if (epoch !== vaultEpochRef.current) return;
    if (activeWorkspaceId && targetGroupNames.length === 1 && (result.cloned > 0 || result.imported > 0)) {
      const updatedGroups = await api.listGroups(activeWorkspaceId).catch(() => []);
      if (epoch !== vaultEpochRef.current) return;
      const match = updatedGroups.find(
        (g) => g.name.toLowerCase() === targetGroupNames[0].toLowerCase(),
      );
      if (match) {
        setActiveGroupId(match.id);
        setFocusedRepoId(null);
        setActiveTab('branches');
      }
    }
    const parts: string[] = [];
    if (result.cloned > 0) parts.push(`${result.cloned} clonado(s)`);
    if (result.imported > 0) parts.push(`${result.imported} importado(s)`);
    if (result.failed > 0) parts.push(`${result.failed} com erro`);
    pushToast(
      result.failed > 0 ? 'warning' : 'success',
      `GitHub: ${parts.join(' · ') || 'nenhuma alteração'}.`,
    );
  }

  async function handleSaveGroup(input: GroupInput) {
    if (groupModal?.mode === 'edit' && groupModal.group) {
      await api.updateGroup(groupModal.group.id, input);
      pushToast('success', `Grupo "${input.name}" atualizado.`);
    } else {
      const created = await api.createGroup(input);
      setActiveGroupId(created.id);
      setFocusedRepoId(null);
      pushToast('success', `Grupo "${created.name}" criado.`);
    }
    await loadAll(activeWorkspaceId);
  }

  async function handleDeleteGroup(
    group: SystemGroup,
    confirmText: string,
    keyAction: ExclusiveKeyDeleteAction | '',
  ) {
    const epoch = vaultEpochRef.current;
    const hadRepos = group.repo_count > 0 || repos.some((r) => r.group_id === group.id);
    await api.deleteGroup(group.id, confirmText, keyAction);
    if (epoch !== vaultEpochRef.current) return;
    if (activeGroupId === group.id) {
      setActiveGroupId(null);
      setFocusedRepoId(null);
      setExpandedPanel(null);
      setSelectedDocId(null);
    }
    await loadAll(activeWorkspaceId);
    if (epoch !== vaultEpochRef.current) return;
    pushToast(
      'info',
      hadRepos
        ? `Grupo "${group.name}" excluído. Repositórios movidos para Sem Grupo.`
        : `Grupo "${group.name}" excluído.`,
    );
  }

  function handleGroupContextMenu(e: ReactMouseEvent, group: SystemGroup) {
    e.preventDefault();
    e.stopPropagation();
    setGroupContextMenu({ group, x: e.clientX, y: e.clientY });
  }

  useLayoutEffect(() => {
    if (!groupContextMenu) {
      setMenuPosition(null);
      return;
    }
    const margin = 8;
    const rect = groupContextMenuRef.current?.getBoundingClientRect();
    const width = rect?.width ?? 196;
    const height = rect?.height ?? 116;
    const left = Math.min(Math.max(margin, groupContextMenu.x), Math.max(margin, window.innerWidth - width - margin));
    const top = Math.min(Math.max(margin, groupContextMenu.y), Math.max(margin, window.innerHeight - height - margin));
    setMenuPosition({ left, top });
  }, [groupContextMenu]);

  useEffect(() => {
    if (!groupContextMenu) return;
    function handlePointerDown(e: MouseEvent) {
      if (groupContextMenuRef.current && groupContextMenuRef.current.contains(e.target as Node)) {
        return;
      }
      setGroupContextMenu(null);
    }
    function handleResize() {
      setGroupContextMenu(null);
    }
    window.addEventListener('mousedown', handlePointerDown);
    window.addEventListener('resize', handleResize);
    return () => {
      window.removeEventListener('mousedown', handlePointerDown);
      window.removeEventListener('resize', handleResize);
    };
  }, [groupContextMenu]);

  useEffect(() => {
    setGroupContextMenu(null);
  }, [activeWorkspaceId]);

  async function handleUpdateRepo(id: string, input: RepoUpdateInput) {
    await api.updateRepository(id, input);
    await loadAll(activeWorkspaceId);
    pushToast('success', `Repositório "${input.name}" atualizado.`);
  }

  const handlePendingCountLoaded = useCallback((repoId: string, total: number) => {
    setRepos((prev) => prev.map((r) => (r.id === repoId && r.dirty_count !== total ? { ...r, dirty_count: total } : r)));
  }, []);

  async function handleRemoveRepo(id: string) {
    await api.removeRepository(id);
    if (focusedRepoId === id) setFocusedRepoId(null);
    if (expandedPanel?.repoId === id) setExpandedPanel(null);
    await loadAll(activeWorkspaceId);
    pushToast('info', 'Repositório removido do rastreamento (pasta no disco intacta).');
  }

  // Drag & Drop handlers for reordering SystemGroups and moving Repositories between groups
  function handleGroupDragStart(e: DragEvent, groupId: string) {
    setDraggedRepoId(null);
    setDragOverRepoGroupId(null);
    setDraggedGroupId(groupId);
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData(DND_GROUP_MIME, groupId);
    e.dataTransfer.setData('text/plain', groupId);
  }

  function handleRepoDragStart(e: DragEvent, repoId: string) {
    setDraggedGroupId(null);
    setDragOverGroupId(null);
    setDraggedRepoId(repoId);
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData(DND_REPO_MIME, repoId);
    e.dataTransfer.setData('text/plain', repoId);
  }

  function handleRepoDragEnd() {
    setDraggedRepoId(null);
    setDragOverRepoGroupId(null);
  }

  function handleGroupDragOver(e: DragEvent, targetId: string) {
    if (draggedRepoId) {
      const repo = repos.find((r) => r.id === draggedRepoId);
      const currentGroup = repo?.group_id ?? UNGROUPED_ID;
      if (!repo || currentGroup === targetId) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = 'move';
      setDragOverRepoGroupId(targetId);
      return;
    }
    if (!draggedGroupId || targetId === UNGROUPED_ID || draggedGroupId === targetId) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    setDragOverGroupId(targetId);
  }

  function handleGroupDragLeave(e: DragEvent, targetId: string) {
    if (e.currentTarget.contains(e.relatedTarget as Node | null)) return;
    setDragOverGroupId((cur) => (cur === targetId ? null : cur));
    setDragOverRepoGroupId((cur) => (cur === targetId ? null : cur));
  }

  async function moveRepoToGroup(repoId: string, targetId: string) {
    const repo = repos.find((r) => r.id === repoId);
    if (!repo) return;
    const nextGroupId = targetId === UNGROUPED_ID ? null : targetId;
    if ((repo.group_id ?? null) === nextGroupId) return;
    if (nextGroupId !== null && !groups.some((g) => g.id === nextGroupId)) return;

    const targetLabel =
      nextGroupId === null ? 'Sem Grupo' : groups.find((g) => g.id === nextGroupId)?.name ?? 'grupo';
    const epoch = vaultEpochRef.current;
    const wsEpoch = workspaceEpochRef.current;
    const sourceWsId = activeWorkspaceId;
    const sourceActiveGroupId = activeGroupId;
    try {
      await api.updateRepository(repo.id, {
        group_id: nextGroupId,
        name: repo.name,
        role_label: repo.role_label,
        color: repo.color,
        tags: repo.tags,
      });
      if (epoch !== vaultEpochRef.current || wsEpoch !== workspaceEpochRef.current) return;
      setFocusedRepoId((cur) => (cur === repo.id ? null : cur));
      setExpandedPanel((cur) => (cur?.repoId === repo.id ? null : cur));
      await loadAll(sourceWsId);
      if (epoch !== vaultEpochRef.current || wsEpoch !== workspaceEpochRef.current) return;
      if (sourceActiveGroupId && sourceActiveGroupId !== UNGROUPED_ID && activeGroupIdRef.current === sourceActiveGroupId) {
        setIssuesRefreshKey((k) => k + 1);
        const openRes = await api.listGroupIssues(sourceActiveGroupId, 'open', '', '').catch(() => null);
        if (epoch !== vaultEpochRef.current || wsEpoch !== workspaceEpochRef.current) return;
        if (openRes && activeGroupIdRef.current === sourceActiveGroupId) {
          setOpenIssuesCount(openRes.issues.length);
        }
      }
      pushToast('success', `"${repo.name}" movido para "${targetLabel}".`);
    } catch (err) {
      if (epoch !== vaultEpochRef.current || wsEpoch !== workspaceEpochRef.current) return;
      pushToast('error', normalizeError(err));
    }
  }

  async function handleGroupDrop(e: DragEvent, targetId: string) {
    e.preventDefault();
    const droppedRepoId = e.dataTransfer.getData(DND_REPO_MIME) || draggedRepoId;
    if (droppedRepoId) {
      setDraggedRepoId(null);
      setDragOverRepoGroupId(null);
      setDragOverGroupId(null);
      await moveRepoToGroup(droppedRepoId, targetId);
      return;
    }

    const sourceId = e.dataTransfer.getData(DND_GROUP_MIME) || draggedGroupId;
    setDraggedGroupId(null);
    setDragOverGroupId(null);
    setDragOverRepoGroupId(null);
    if (targetId === UNGROUPED_ID || !sourceId || sourceId === targetId || !activeWorkspaceId) return;

    const fromIdx = groups.findIndex((g) => g.id === sourceId);
    const toIdx = groups.findIndex((g) => g.id === targetId);
    if (fromIdx < 0 || toIdx < 0) return;

    const next = [...groups];
    const [moved] = next.splice(fromIdx, 1);
    next.splice(toIdx, 0, moved);
    setGroups(next);

    const epoch = vaultEpochRef.current;
    const wsEpoch = workspaceEpochRef.current;
    const targetWsId = activeWorkspaceId;
    try {
      await api.reorderGroups(
        targetWsId,
        next.map((g) => g.id),
      );
    } catch (err) {
      if (epoch !== vaultEpochRef.current || wsEpoch !== workspaceEpochRef.current) return;
      pushToast('error', normalizeError(err));
      await loadWorkspaceData(targetWsId);
    }
  }

  const activeWorkspace = useMemo(
    () => workspaces.find((w) => w.id === activeWorkspaceId) ?? null,
    [activeWorkspaceId, workspaces],
  );
  const ungroupedRepos = useMemo(() => repos.filter((r) => !r.group_id), [repos]);
  const activeGroup = useMemo(
    () => (activeGroupId && activeGroupId !== UNGROUPED_ID ? groups.find((g) => g.id === activeGroupId) ?? null : null),
    [activeGroupId, groups],
  );
  const groupRepos = useMemo(() => {
    if (activeGroupId === UNGROUPED_ID) return ungroupedRepos;
    if (!activeGroupId) return [];
    return repos.filter((r) => r.group_id === activeGroupId);
  }, [activeGroupId, repos, ungroupedRepos]);

  const focusedRepo = useMemo(
    () => (focusedRepoId ? groupRepos.find((r) => r.id === focusedRepoId) ?? null : null),
    [focusedRepoId, groupRepos],
  );

  const visibleBranchRepos = useMemo(
    () => (focusedRepo ? [focusedRepo] : groupRepos),
    [focusedRepo, groupRepos],
  );

  if (loadingBoot) {
    return (
      <div className="flex h-full items-center justify-center bg-canvas text-[13px] text-text-secondary">
        Inicializando gitProt...
      </div>
    );
  }

  if (vaultStatus.state === 'uninitialized' || pendingRecoveryKey) {
    return (
      <>
        <OnboardingModal
          dbPath={vaultStatus.db_path}
          runtimeAvailable={runtimeAvailable}
          recoveryKey={pendingRecoveryKey}
          busy={authBusy}
          error={authError}
          onInitialize={handleInitVault}
          onConfirmSaved={() => setPendingRecoveryKey(null)}
        />
        <ToastStack items={toasts} onDismiss={(id) => setToasts((p) => p.filter((t) => t.id !== id))} />
      </>
    );
  }

  if (vaultStatus.state === 'locked') {
    return (
      <>
        <LockScreen
          dbPath={vaultStatus.db_path}
          busy={authBusy}
          error={authError}
          onUnlockWithKeyring={handleUnlockKeyring}
          onUnlockWithRecoveryKey={handleUnlockRecovery}
        />
        <ToastStack items={toasts} onDismiss={(id) => setToasts((p) => p.filter((t) => t.id !== id))} />
      </>
    );
  }

  const tabs: { id: ContextTab; label: string }[] = [
    { id: 'branches', label: 'Branches' },
    { id: 'issues', label: openIssuesCount !== null ? `Issues (${openIssuesCount})` : 'Issues' },
    { id: 'docs', label: 'Docs' },
    { id: 'servers', label: 'Servidores / SSH' },
    { id: 'env', label: '.env Check' },
  ];

  return (
    <div className="flex h-full flex-col bg-canvas text-text-primary">
      <TopBar
        theme={theme}
        vaultUnlocked={vaultStatus.state === 'unlocked'}
        workspaces={workspaces}
        activeWorkspace={activeWorkspace}
        syncingGroup={syncingGroup}
        syncingWorkspace={syncingWorkspace}
        canSyncGroup={Boolean(activeGroup && groupRepos.length > 0)}
        patConfigured={patConfigured}
        onSelectWorkspace={(id) => void handleSelectWorkspace(id)}
        onCreateWorkspace={() => setWorkspaceModal({ mode: 'create' })}
        onEditWorkspace={(ws) => setWorkspaceModal({ mode: 'edit', workspace: ws })}
        onOpenPalette={() => setShowPalette(true)}
        onSyncAll={() => void handleSyncGroup()}
        onLockVault={() => void handleLockVault()}
        onToggleTheme={() => setTheme((t) => (t === 'dark' ? 'light' : 'dark'))}
        onOpenSettings={() => setShowSettings(true)}
      />

      {updateInfo?.update_available && !updateDismissed && (
        <div
          role="status"
          className="flex shrink-0 items-center justify-between gap-3 border-b border-info-border bg-info-bg px-4 py-1.5 text-[12px] text-info-text"
        >
          <span className="inline-flex min-w-0 items-center gap-2">
            {installingUpdate ? (
              <Loader2 size={13} className="shrink-0 animate-spin" />
            ) : (
              <ArrowUpCircle size={13} className="shrink-0" />
            )}
            <span className="truncate">
              {installingUpdate && updateStatus?.message ? (
                updateStatus.message
              ) : (
                <>
                  Nova versão <strong className="tabular-mono font-semibold">v{updateInfo.latest_version}</strong>{' '}
                  disponível (atual: <span className="tabular-mono">v{updateInfo.current_version}</span>).
                </>
              )}
            </span>
          </span>
          <div className="flex shrink-0 items-center gap-2">
            {!installingUpdate && updateInfo.can_auto_install && (
              <button
                type="button"
                onClick={() => void handleInstallUpdate()}
                className="rounded-[var(--radius-sm)] bg-accent px-2.5 py-1 text-[11px] font-medium text-white hover:bg-accent-hover"
              >
                Atualizar agora
              </button>
            )}
            {!installingUpdate && !updateInfo.can_auto_install && updateInfo.release_url && (
              <button
                type="button"
                onClick={() =>
                  void api.openExternalURL(updateInfo.release_url).catch((err) => {
                    pushToast('error', normalizeError(err));
                  })
                }
                className="rounded-[var(--radius-sm)] border border-info-border bg-surface px-2.5 py-1 text-[11px] font-medium text-text-primary hover:bg-hover"
              >
                Ver release
              </button>
            )}
            {!installingUpdate && (
              <button
                type="button"
                onClick={() => setUpdateDismissed(true)}
                aria-label="Dispensar aviso de atualização"
                className="rounded-[var(--radius-sm)] p-0.5 text-info-text/80 hover:bg-hover hover:text-text-primary"
              >
                <X size={13} />
              </button>
            )}
          </div>
        </div>
      )}

      {!vaultStatus.git_ready && (
        <div className="border-b border-danger-border bg-danger-bg px-4 py-1.5 text-[12px] text-danger-text">
          Binário <span className="tabular-mono">git</span> não encontrado no PATH. Instale o Git para sincronizar
          branches e remotes.
        </div>
      )}

      {activeWorkspace && patLoaded && !patConfigured && (
        <div
          role="alert"
          className="flex shrink-0 items-center justify-between gap-3 border-b border-warning-border bg-warning-bg px-4 py-1.5 text-[12px] text-warning-text"
        >
          <span className="inline-flex min-w-0 items-center gap-2">
            <KeyRound size={14} className="shrink-0" />
            <span className="truncate">
              GitHub não conectado no workspace <strong className="font-semibold">{activeWorkspace.name}</strong>.
              Configure seu PAT para sincronizar issues.
            </span>
          </span>
          <button
            type="button"
            onClick={() => setShowSettings(true)}
            className="shrink-0 rounded-[var(--radius-sm)] border border-warning-border bg-surface px-2.5 py-1 text-[11px] font-medium text-text-primary transition-colors hover:bg-hover"
          >
            Conectar GitHub
          </button>
        </div>
      )}

      <div className="flex min-h-0 flex-1 overflow-hidden">
        {/* Coluna 1: Sistemas (com Drag & Drop e cor) */}
        <aside
          style={{ width: col1Width }}
          className="flex shrink-0 flex-col border-r border-border-subtle bg-sidebar"
        >
          <div className="flex items-center justify-between px-3 py-2.5">
            <span className="text-[11px] font-semibold uppercase tracking-wider text-text-muted">Sistemas</span>
            <div className="flex items-center gap-0.5">
              <button
                type="button"
                onClick={() => setShowClone(true)}
                title="Clonar do GitHub"
                className="rounded-[var(--radius-sm)] p-1 text-text-secondary hover:bg-hover hover:text-text-primary"
                aria-label="Clonar do GitHub"
              >
                <CloudDownload size={14} />
              </button>
              <button
                type="button"
                onClick={() => setShowScanner(true)}
                title="Escanear pasta de repositórios"
                className="rounded-[var(--radius-sm)] p-1 text-text-secondary hover:bg-hover hover:text-text-primary"
                aria-label="Escanear pasta"
              >
                <FolderSearch size={14} />
              </button>
            </div>
          </div>

          <nav
            className="flex-1 space-y-0.5 overflow-y-auto px-2 pb-2"
            onScroll={() => {
              if (groupContextMenu) setGroupContextMenu(null);
            }}
          >
            {groups.map((g) => {
              const selected = mainView === 'systems' && activeGroupId === g.id;
              const contextMenuOpen = groupContextMenu?.group.id === g.id;
              const isDropTarget = dragOverGroupId === g.id && draggedGroupId !== g.id;
              const isRepoDropTarget = dragOverRepoGroupId === g.id;
              const groupReposList = repos.filter((r) => r.group_id === g.id);
              const hasError = groupReposList.some((r) => Boolean(r.last_error));
              const hasPending = groupReposList.some((r) => r.dirty_count > 0 || r.behind_count > 0);
              return (
                <div
                  key={g.id}
                  draggable
                  onContextMenu={(e) => handleGroupContextMenu(e, g)}
                  onDragStart={(e) => {
                    setGroupContextMenu(null);
                    handleGroupDragStart(e, g.id);
                  }}
                  onDragOver={(e) => handleGroupDragOver(e, g.id)}
                  onDragLeave={(e) => handleGroupDragLeave(e, g.id)}
                  onDrop={(e) => void handleGroupDrop(e, g.id)}
                  onDragEnd={() => {
                    setDraggedGroupId(null);
                    setDragOverGroupId(null);
                    setDragOverRepoGroupId(null);
                  }}
                  className={`group flex items-center rounded-[var(--radius-md)] border transition-colors ${
                    isRepoDropTarget
                      ? 'border-accent bg-accent-subtle ring-1 ring-accent/40'
                      : isDropTarget
                        ? 'border-t-2 border-t-accent border-r-transparent border-b-transparent border-l-transparent bg-hover'
                        : contextMenuOpen
                          ? 'border-border-strong bg-hover'
                          : selected
                            ? 'border-border-selected bg-selected'
                            : 'border-transparent hover:bg-hover'
                  } ${draggedGroupId === g.id ? 'opacity-50' : ''}`}
                >
                  <span
                    title="Arraste para reordenar"
                    className="cursor-grab pl-1.5 text-text-muted opacity-0 transition-opacity group-hover:opacity-75 active:cursor-grabbing"
                  >
                    <GripVertical size={12} />
                  </span>
                  <button
                    type="button"
                    onClick={() => {
                      setMainView('systems');
                      setActiveGroupId(g.id);
                      setFocusedRepoId(null);
                      setExpandedPanel(null);
                    }}
                    className={`flex min-w-0 flex-1 items-center justify-between py-2 pr-2.5 pl-1 text-left text-[13px] ${
                      selected ? 'font-medium text-text-primary' : 'text-text-secondary hover:text-text-primary'
                    }`}
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <span
                        className="h-2 w-2 shrink-0 rounded-full"
                        style={{ backgroundColor: g.color || 'var(--border-strong)' }}
                      />
                      <span className="truncate">{g.name}</span>
                    </span>
                    <span className="ml-2 flex shrink-0 items-center gap-1.5">
                      {hasError ? (
                        <span className="h-1.5 w-1.5 rounded-full bg-danger-text" title="Erro em repositório" />
                      ) : hasPending ? (
                        <span className="h-1.5 w-1.5 rounded-full bg-warning-text" title="Alterações pendentes ou atrasado" />
                      ) : null}
                      <span className="tabular-mono text-[11px] text-text-muted">{g.repo_count}</span>
                    </span>
                  </button>
                </div>
              );
            })}

            {ungroupedRepos.length > 0 && (
              <button
                type="button"
                onClick={() => {
                  setMainView('systems');
                  setActiveGroupId(UNGROUPED_ID);
                  setFocusedRepoId(null);
                  setExpandedPanel(null);
                }}
                onDragOver={(e) => handleGroupDragOver(e, UNGROUPED_ID)}
                onDragLeave={(e) => handleGroupDragLeave(e, UNGROUPED_ID)}
                onDrop={(e) => void handleGroupDrop(e, UNGROUPED_ID)}
                className={`flex w-full items-center justify-between rounded-[var(--radius-md)] border px-2.5 py-2 text-left text-[13px] transition-colors ${
                  dragOverRepoGroupId === UNGROUPED_ID
                    ? 'border-accent bg-accent-subtle ring-1 ring-accent/40 text-text-primary'
                    : mainView === 'systems' && activeGroupId === UNGROUPED_ID
                      ? 'border-border-selected bg-selected font-medium text-text-primary'
                      : 'border-transparent text-text-muted hover:bg-hover hover:text-text-primary'
                }`}
              >
                <span className="flex items-center gap-1.5 truncate">
                  <Inbox size={13} />
                  Sem Grupo
                </span>
                <span className="tabular-mono text-[11px]">{ungroupedRepos.length}</span>
              </button>
            )}

            {groups.length === 0 && ungroupedRepos.length === 0 && (
              <div className="px-2 py-6 text-center text-[12px] text-text-muted">
                Nenhum sistema neste workspace.
              </div>
            )}

            <div className="mt-2 border-t border-border-subtle pt-2">
              <button
                type="button"
                onClick={() => setInfraCollapsed((v) => !v)}
                aria-expanded={!infraCollapsed}
                className="flex w-full items-center justify-between rounded-[var(--radius-sm)] px-2 py-1 text-[10.5px] font-semibold uppercase tracking-wider text-text-muted transition-colors hover:bg-hover hover:text-text-secondary"
              >
                <span>Visão Geral</span>
                {infraCollapsed ? <ChevronRight size={12} /> : <ChevronDown size={12} />}
              </button>
              {!infraCollapsed && (
                <div className="mt-1 space-y-0.5">
                  <button
                    type="button"
                    onClick={() => setMainView('repos')}
                    className={`flex w-full items-center justify-between rounded-[var(--radius-md)] border px-2.5 py-2 text-left text-[13px] transition-colors ${
                      mainView === 'repos'
                        ? 'border-border-selected bg-selected font-medium text-text-primary'
                        : 'border-transparent text-text-secondary hover:bg-hover hover:text-text-primary'
                    }`}
                  >
                    <span className="flex items-center gap-2 truncate">
                      <FolderGit2 size={14} className={mainView === 'repos' ? 'text-accent' : 'text-text-muted'} />
                      Repositórios
                    </span>
                    <span className="tabular-mono text-[11px] text-text-muted">{repos.length}</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => setMainView('servers')}
                    className={`flex w-full items-center justify-between rounded-[var(--radius-md)] border px-2.5 py-2 text-left text-[13px] transition-colors ${
                      mainView === 'servers'
                        ? 'border-border-selected bg-selected font-medium text-text-primary'
                        : 'border-transparent text-text-secondary hover:bg-hover hover:text-text-primary'
                    }`}
                  >
                    <span className="flex items-center gap-2 truncate">
                      <Server size={14} className={mainView === 'servers' ? 'text-accent' : 'text-text-muted'} />
                      Servidores / SSH
                    </span>
                    <span className="tabular-mono text-[11px] text-text-muted">{workspaceServersCount}</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => setMainView('issues')}
                    className={`flex w-full items-center justify-between rounded-[var(--radius-md)] border px-2.5 py-2 text-left text-[13px] transition-colors ${
                      mainView === 'issues'
                        ? 'border-border-selected bg-selected font-medium text-text-primary'
                        : 'border-transparent text-text-secondary hover:bg-hover hover:text-text-primary'
                    }`}
                  >
                    <span className="flex items-center gap-2 truncate">
                      <AlertCircle size={14} className={mainView === 'issues' ? 'text-accent' : 'text-text-muted'} />
                      Issues
                    </span>
                    <span className="tabular-mono text-[11px] text-text-muted">{workspaceOpenIssuesCount}</span>
                  </button>
                </div>
              )}
            </div>
          </nav>

          <div className="space-y-1.5 border-t border-border-subtle p-2.5">
            <button
              type="button"
              onClick={() => setGroupModal({ mode: 'create' })}
              className="flex w-full items-center justify-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-2.5 py-1.5 text-[12px] font-medium text-text-primary hover:bg-hover"
            >
              <Plus size={14} />
              Novo Grupo
            </button>
            <button
              type="button"
              onClick={() => setShowScanner(true)}
              className="flex w-full items-center justify-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-2.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover"
            >
              <FolderSearch size={14} />
              Escanear Pasta
            </button>
            <button
              type="button"
              onClick={() => setShowClone(true)}
              className="flex w-full items-center justify-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-2.5 py-1.5 text-[12px] font-medium text-text-primary hover:bg-hover"
            >
              <CloudDownload size={14} />
              Clonar do GitHub
            </button>
          </div>
        </aside>

        <div
          className="col-resizer"
          data-dragging={draggingCol === 1}
          onMouseDown={(e) => {
            dragStartRef.current = { x: e.clientX, w: col1Width };
            setDraggingCol(1);
          }}
        />

        {mainView === 'repos' && activeWorkspace ? (
          <GlobalReposView
            repos={repos}
            groups={groups}
            onEditRepo={(repo) => setEditingRepo(repo)}
            onOpenRepo={(repo) => {
              setMainView('systems');
              setActiveGroupId(repo.group_id ?? UNGROUPED_ID);
              setFocusedRepoId(repo.id);
              setExpandedPanel(null);
              setActiveTab('branches');
            }}
          />
        ) : mainView === 'servers' && activeWorkspace ? (
          <GlobalServersView
            workspaceId={activeWorkspace.id}
            groups={groups}
            onServersCountChange={setWorkspaceServersCount}
            onOpenGroupServers={(gid) => {
              setMainView('systems');
              setActiveGroupId(gid);
              setFocusedRepoId(null);
              setActiveTab('servers');
            }}
            onOpenAudit={() => {
              setAuditDefaultCurrentGroup(false);
              setShowAudit(true);
            }}
            onNotify={pushToast}
          />
        ) : mainView === 'issues' && activeWorkspace ? (
          <IssuesPanel
            key={`ws-issues-${activeWorkspace.id}`}
            workspaceId={activeWorkspace.id}
            groups={groups}
            hasUngrouped={ungroupedRepos.length > 0}
            patConfigured={patConfigured}
            refreshKey={issuesRefreshKey}
            onOpenSettings={() => setShowSettings(true)}
            onOpenGroupIssues={(gid) => {
              setMainView('systems');
              setActiveGroupId(gid);
              setFocusedRepoId(null);
              setActiveTab('issues');
            }}
            onCountChanged={setWorkspaceOpenIssuesCount}
          />
        ) : (
        <>
        {/* Coluna 2: Repositórios (compacto com cor e status) */}
        <section
          style={{ width: col2Width }}
          className="flex shrink-0 flex-col border-r border-border-subtle bg-canvas"
        >
          <div className="flex items-center justify-between px-3 py-2.5">
            <span className="text-[11px] font-semibold uppercase tracking-wider text-text-muted">
              Repositórios ({groupRepos.length})
            </span>
          </div>

          <div className="flex-1 space-y-1 overflow-y-auto px-2 pb-3">
            {groupRepos.length === 0 ? (
              <div className="rounded-[var(--radius-md)] border border-dashed border-border-subtle px-3 py-8 text-center text-[12px] text-text-muted">
                {activeGroup ? 'Nenhum repositório neste grupo.' : 'Selecione ou crie um grupo.'}
              </div>
            ) : (
              groupRepos.map((repo) => {
                const isFocused = focusedRepoId === repo.id;
                const branch = repo.current_branch || repo.default_branch || '—';
                return (
                  <div
                    key={repo.id}
                    draggable
                    onDragStart={(e) => handleRepoDragStart(e, repo.id)}
                    onDragEnd={handleRepoDragEnd}
                    role="button"
                    tabIndex={0}
                    title="Arraste para mover para outro grupo"
                    onClick={() => setFocusedRepoId((cur) => (cur === repo.id ? null : repo.id))}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' || e.key === ' ') {
                        e.preventDefault();
                        setFocusedRepoId((cur) => (cur === repo.id ? null : repo.id));
                      }
                    }}
                    className={`cursor-grab rounded-[var(--radius-md)] border px-2.5 py-2 transition-colors active:cursor-grabbing ${
                      isFocused
                        ? 'border-border-selected bg-selected'
                        : 'border-border-subtle bg-surface hover:border-border-strong hover:bg-elevated'
                    } ${draggedRepoId === repo.id ? 'opacity-50' : ''}`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="flex min-w-0 items-center gap-1.5">
                        <span
                          className="h-2 w-2 shrink-0 rounded-full"
                          style={{ backgroundColor: repo.color || activeGroup?.color || 'var(--border-strong)' }}
                        />
                        <span className="truncate text-[13px] font-medium text-text-primary">{repo.name}</span>
                      </span>
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          setEditingRepo(repo);
                        }}
                        title="Editar grupo, papel, cor e tags"
                        className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
                        aria-label={`Editar ${repo.name}`}
                      >
                        <Pencil size={11} />
                      </button>
                    </div>
                    <div className="mt-1 flex items-center justify-between gap-2 pl-3.5 text-[11px]">
                      <span className="tabular-mono flex min-w-0 items-center gap-1 text-text-muted">
                        <GitBranch size={11} className="shrink-0" />
                        <span className="truncate">{branch}</span>
                      </span>
                      <span className="flex shrink-0 items-center gap-1">
                        {(() => {
                          const extraTags = getExtraRepoTags(repo);
                          const allTagsTitle = repo.tags.map((t) => t.trim()).filter(Boolean).join(', ');
                          return repo.role_label ? (
                            <span
                              className="max-w-[52px] truncate rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[9px] font-semibold uppercase text-text-secondary"
                              title={allTagsTitle || repo.role_label}
                            >
                              {repo.role_label}
                            </span>
                          ) : extraTags.length > 0 ? (
                            <span
                              className="max-w-[52px] truncate rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[9px] font-medium text-text-secondary"
                              title={allTagsTitle}
                            >
                              {extraTags[0]}
                            </span>
                          ) : null;
                        })()}
                        {repo.last_error ? (
                          <span className="h-2 w-2 rounded-full bg-danger-text" title={repo.last_error} />
                        ) : repo.dirty_count > 0 ? (
                          <span
                            className="tabular-mono text-[10px] font-medium text-warning-text"
                            title={`${repo.dirty_count} arquivo(s) com alterações pendentes`}
                          >
                            {repo.dirty_count} mod
                          </span>
                        ) : (
                          <span className="h-1.5 w-1.5 rounded-full bg-clean-text" title="Sem alterações pendentes" />
                        )}
                      </span>
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </section>

        <div
          className="col-resizer"
          data-dragging={draggingCol === 2}
          onMouseDown={(e) => {
            dragStartRef.current = { x: e.clientX, w: col2Width };
            setDraggingCol(2);
          }}
        />

        {/* Coluna 3: Contexto do Sistema */}
        <main className="flex min-w-0 flex-1 flex-col bg-canvas">
          {!activeGroupId ? (
            <div className="flex flex-1 flex-col items-center justify-center p-8 text-center">
              <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-[var(--radius-lg)] border border-border-strong bg-surface text-accent">
                <FolderSearch size={24} strokeWidth={1.5} />
              </div>
              <h1 className="text-[18px] font-semibold text-text-primary">
                {activeWorkspace ? activeWorkspace.name : 'gitProt'}
              </h1>
              <p className="mt-1.5 max-w-md text-[13px] text-text-secondary">
                Escaneie uma pasta para descobrir repositórios Git e agrupá-los automaticamente neste workspace, ou crie
                um grupo manualmente.
              </p>
              <div className="mt-5 flex items-center gap-2.5">
                <button
                  type="button"
                  onClick={() => setShowScanner(true)}
                  className="inline-flex items-center gap-2 rounded-[var(--radius-md)] bg-accent px-4 py-2 text-[13px] font-medium text-white hover:bg-accent-hover"
                >
                  <FolderSearch size={15} />
                  Escanear pasta
                </button>
                <button
                  type="button"
                  onClick={() => setGroupModal({ mode: 'create' })}
                  className="inline-flex items-center gap-2 rounded-[var(--radius-md)] border border-border-strong bg-surface px-4 py-2 text-[13px] font-medium text-text-primary hover:bg-hover"
                >
                  <Plus size={15} />
                  Novo grupo
                </button>
              </div>
            </div>
          ) : (
            <>
              <div className="flex items-start justify-between gap-4 border-b border-border-subtle px-5 pt-4 pb-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-2.5">
                    {activeGroup && (
                      <span
                        className="h-3 w-3 shrink-0 rounded-full"
                        style={{ backgroundColor: activeGroup.color || 'var(--border-strong)' }}
                      />
                    )}
                    <h1 className="truncate text-[18px] font-semibold text-text-primary">
                      {activeGroup ? activeGroup.name : 'Sem Grupo'}
                    </h1>
                    {activeGroup && (
                      <button
                        type="button"
                        onClick={() => setGroupModal({ mode: 'edit', group: activeGroup })}
                        className="rounded-[var(--radius-sm)] border border-border-subtle bg-surface p-1 text-text-muted hover:bg-hover hover:text-text-primary"
                        title="Editar cor, nome ou excluir grupo"
                        aria-label="Editar grupo"
                      >
                        <Pencil size={13} />
                      </button>
                    )}
                  </div>
                  <p className="mt-0.5 text-[12px] text-text-secondary">
                    {activeGroup?.description ||
                      (activeGroup
                        ? `${activeWorkspace?.name ?? ''} · ${groupRepos.length} repositório(s)`
                        : 'Repositórios sem sistema atribuído. Edite um item para movê-lo.')}
                  </p>
                </div>

                <div className="flex shrink-0 items-center gap-2">
                  <button
                    type="button"
                    disabled={groupRepos.length === 0}
                    onClick={() =>
                      setAiCLIModal({
                        repoIds: focusedRepo ? [focusedRepo.id] : groupRepos.map((r) => r.id),
                        epoch: vaultEpochRef.current,
                      })
                    }
                    title="Abrir CLI de IA (Claude Code, Antigravity ou Codex) com os projetos selecionados"
                    className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-1.5 text-[12px] font-medium text-text-primary hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    <Sparkles size={13} className="text-accent" />
                    Abrir IA
                  </button>
                  <button
                    type="button"
                    disabled={!activeGroup || groupRepos.length === 0 || openingIDE}
                    onClick={() => void handleOpenGroupIDE()}
                    title={
                      preferences.ide_command
                        ? `Abrir todos os repositórios do grupo em ${preferences.ide_command}`
                        : preferences.detected_ide
                          ? `Abrir todos os repositórios do grupo em ${preferences.detected_ide}`
                          : 'Abrir todos os repositórios do grupo na IDE configurada'
                    }
                    className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-1.5 text-[12px] font-medium text-text-primary hover:bg-hover disabled:cursor-not-allowed disabled:opacity-50"
                  >
                    {openingIDE ? <Loader2 size={13} className="animate-spin" /> : <TerminalSquare size={13} />}
                    Abrir IDE
                  </button>
                </div>
              </div>

              {/* Tabs */}
              <div className="flex items-center gap-1 border-b border-border-subtle px-5">
                {tabs.map((tab) => {
                  const active = activeTab === tab.id;
                  return (
                    <button
                      key={tab.id}
                      type="button"
                      onClick={() => setActiveTab(tab.id)}
                      className={`-mb-px border-b-2 px-3 py-2.5 text-[12px] font-medium transition-colors ${
                        active
                          ? 'border-accent text-text-primary'
                          : 'border-transparent text-text-secondary hover:text-text-primary'
                      }`}
                    >
                      {tab.label}
                    </button>
                  );
                })}
              </div>

              <div className="flex-1 overflow-y-auto p-5">
                {activeTab === 'branches' && (
                  <div className="space-y-3">
                    {focusedRepo && (
                      <div className="flex items-center gap-2">
                        <span className="inline-flex items-center gap-1.5 rounded-full border border-border-selected bg-selected px-3 py-1 text-[11px] font-medium text-text-primary">
                          Filtro: {focusedRepo.name}
                          <button
                            type="button"
                            onClick={() => setFocusedRepoId(null)}
                            className="rounded-full text-text-secondary hover:text-text-primary"
                            aria-label="Limpar filtro"
                          >
                            <X size={12} />
                          </button>
                        </span>
                      </div>
                    )}

                    {visibleBranchRepos.length === 0 ? (
                      <EmptyState
                        Icon={FolderGit2}
                        title="Nenhum repositório vinculado"
                        description="Escaneie uma pasta para adicionar repositórios a este sistema ou mova um repo existente."
                        ctaLabel="Escanear pasta"
                        onCta={() => setShowScanner(true)}
                      />
                    ) : (
                      <div className="overflow-x-auto rounded-[var(--radius-md)] border border-border-subtle bg-surface">
                        <div className="min-w-[684px]">
                          {/* Cabeçalho compacto em modo listagem */}
                          <div className="grid grid-cols-[minmax(160px,1.8fr)_minmax(72px,0.75fr)_58px_116px_54px_156px] items-center gap-2 border-b border-border-subtle bg-sidebar px-3 py-2 text-[11px] font-semibold uppercase tracking-wide text-text-muted">
                            <span>Repositório</span>
                            <span>Branch</span>
                            <span>Remoto</span>
                            <span>Alterações</span>
                            <span>Sync</span>
                            <span className="text-right">Ações</span>
                          </div>

                          <div className="divide-y divide-border-subtle">
                            {visibleBranchRepos.map((repo) => {
                              const branch = repo.current_branch || repo.default_branch || '—';
                              const isSyncing = Boolean(syncingRepoIds[repo.id]) || syncingGroup;
                              const isCommitsOpen = expandedPanel?.repoId === repo.id && expandedPanel.kind === 'commits';
                              const isPendingOpen = expandedPanel?.repoId === repo.id && expandedPanel.kind === 'pending';
                              return (
                                <div key={repo.id}>
                                  <div className="grid grid-cols-[minmax(160px,1.8fr)_minmax(72px,0.75fr)_58px_116px_54px_156px] items-center gap-2 px-3 py-2.5 text-[12px] transition-colors hover:bg-hover">
                                    {/* Repositório + cor + role */}
                                    <div className="flex min-w-0 items-center gap-1.5">
                                      <button
                                        type="button"
                                        onClick={() =>
                                          setExpandedPanel((cur) =>
                                            cur?.repoId === repo.id && cur.kind === 'commits'
                                              ? null
                                              : { repoId: repo.id, kind: 'commits' },
                                          )
                                        }
                                        title={isCommitsOpen ? 'Ocultar commits recentes' : 'Mostrar commits recentes'}
                                        className="shrink-0 rounded-[var(--radius-sm)] p-0.5 text-text-muted hover:bg-elevated hover:text-text-primary"
                                        aria-label={`Alternar commits de ${repo.name}`}
                                      >
                                        {isCommitsOpen ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                                      </button>
                                      <span
                                        className="h-2.5 w-2.5 shrink-0 rounded-full"
                                        style={{ backgroundColor: repo.color || activeGroup?.color || 'var(--border-strong)' }}
                                      />
                                      <div className="min-w-0 flex-1">
                                        <div className="flex min-w-0 items-center gap-1.5 overflow-hidden">
                                          <span className="min-w-[80px] truncate font-medium text-text-primary" title={repo.local_path}>
                                            {repo.name}
                                          </span>
                                          {repo.role_label && (
                                            <span
                                              className="max-w-[64px] shrink truncate rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[9px] font-semibold uppercase text-text-secondary"
                                              title={repo.role_label}
                                            >
                                              {repo.role_label}
                                            </span>
                                          )}
                                          {(() => {
                                            const extraTags = getExtraRepoTags(repo);
                                            if (extraTags.length === 0) return null;
                                            const hiddenCount = extraTags.length - 1;
                                            return (
                                              <>
                                                <span
                                                  className="max-w-[84px] shrink truncate rounded-full border border-border-subtle bg-canvas px-1.5 py-0.5 text-[9px] font-medium text-text-secondary"
                                                  title={extraTags.join(', ')}
                                                >
                                                  {extraTags[0]}
                                                </span>
                                                {hiddenCount > 0 && (
                                                  <span
                                                    className="tabular-mono shrink-0 rounded-full border border-border-subtle bg-elevated px-1 py-0.5 text-[9px] text-text-muted"
                                                    title={extraTags.slice(1).join(', ')}
                                                  >
                                                    +{hiddenCount}
                                                  </span>
                                                )}
                                              </>
                                            );
                                          })()}
                                        </div>
                                      </div>
                                    </div>

                                    {/* Branch */}
                                    <div className="tabular-mono flex min-w-0 items-center gap-1 text-text-primary" title={branch}>
                                      <GitBranch size={12} className="shrink-0 text-text-muted" />
                                      <span className="truncate">{branch}</span>
                                    </div>

                                    {/* Ahead / Behind */}
                                    <div className="tabular-mono text-[11px]">
                                      {repo.ahead_count === 0 && repo.behind_count === 0 ? (
                                        <span className="text-text-muted">↑0 ↓0</span>
                                      ) : (
                                        <span className="inline-flex items-center gap-1">
                                          <span className={repo.ahead_count > 0 ? 'text-info-text' : 'text-text-muted'}>
                                            ↑{repo.ahead_count}
                                          </span>
                                          <span className={repo.behind_count > 0 ? 'text-warning-text' : 'text-text-muted'}>
                                            ↓{repo.behind_count}
                                          </span>
                                        </span>
                                      )}
                                    </div>

                                    {/* Status amigável */}
                                    <div>
                                      {repo.last_error ? (
                                        <span
                                          title={repo.last_error}
                                          className="inline-flex items-center gap-1 rounded-full border border-danger-border bg-danger-bg px-2 py-0.5 text-[10px] font-semibold text-danger-text"
                                        >
                                          <AlertCircle size={11} />
                                          Erro
                                        </span>
                                      ) : repo.dirty_count > 0 ? (
                                        <button
                                          type="button"
                                          onClick={() =>
                                            setExpandedPanel((cur) =>
                                              cur?.repoId === repo.id && cur.kind === 'pending'
                                                ? null
                                                : { repoId: repo.id, kind: 'pending' },
                                            )
                                          }
                                          aria-expanded={isPendingOpen}
                                          aria-label={`Ver arquivos pendentes de ${repo.name}`}
                                          title={isPendingOpen ? 'Ocultar arquivos pendentes' : 'Clique para ver os arquivos pendentes'}
                                          className="inline-flex cursor-pointer items-center gap-1 rounded-full border border-warning-border bg-warning-bg px-2 py-0.5 text-[10px] font-semibold text-warning-text transition-opacity hover:opacity-85"
                                        >
                                          {repo.dirty_count} pendente{repo.dirty_count > 1 ? 's' : ''}
                                          {isPendingOpen ? <ChevronDown size={10} /> : <ChevronRight size={10} />}
                                        </button>
                                      ) : (
                                        <span className="inline-flex items-center rounded-full border border-clean-border bg-clean-bg px-2 py-0.5 text-[10px] font-semibold text-clean-text">
                                          Sem alterações
                                        </span>
                                      )}
                                    </div>

                                    {/* Último sync */}
                                    <span className="tabular-mono truncate text-[11px] text-text-muted" title={repo.last_sync_at ?? 'Nunca sincronizado'}>
                                      {formatSyncTime(repo.last_sync_at)}
                                    </span>

                                    {/* Ações */}
                                    <div className="flex shrink-0 items-center justify-end gap-1">
                                      <button
                                        type="button"
                                        onClick={() =>
                                          setAiCLIModal({ repoIds: [repo.id], epoch: vaultEpochRef.current })
                                        }
                                        title={`Abrir ${repo.name} no CLI de IA`}
                                        aria-label={`Abrir ${repo.name} no CLI de IA`}
                                        className="inline-flex shrink-0 items-center justify-center rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-1.5 py-1 text-[11px] text-accent hover:bg-hover"
                                      >
                                        <Sparkles size={11} />
                                      </button>
                                      <button
                                        type="button"
                                        disabled={isSyncing}
                                        onClick={() => void handleSyncSingleRepo(repo.id)}
                                        title="Executar git fetch neste repositório"
                                        className="inline-flex shrink-0 items-center gap-1 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2 py-1 text-[11px] text-text-secondary hover:bg-hover hover:text-text-primary disabled:opacity-50"
                                      >
                                        {isSyncing ? <Loader2 size={11} className="animate-spin" /> : <RefreshCw size={11} />}
                                        Fetch
                                      </button>
                                      <button
                                        type="button"
                                        onClick={() => setEditingRepo(repo)}
                                        className="shrink-0 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2 py-1 text-[11px] text-text-secondary hover:bg-hover hover:text-text-primary"
                                      >
                                        Editar
                                      </button>
                                    </div>
                                  </div>

                                  {repo.last_error && (
                                    <div className="flex items-center justify-between gap-2 border-t border-danger-border/40 bg-danger-bg px-4 py-1.5 text-[11px] text-danger-text">
                                      <span className="tabular-mono truncate" title={repo.last_error}>
                                        {repo.last_error}
                                      </span>
                                      <button
                                        type="button"
                                        disabled={isSyncing}
                                        onClick={() => void handleSyncSingleRepo(repo.id)}
                                        className="shrink-0 rounded-[var(--radius-sm)] border border-danger-border bg-surface px-2 py-0.5 text-[10px] font-medium text-text-primary hover:bg-hover"
                                      >
                                        Tentar novamente
                                      </button>
                                    </div>
                                  )}

                                  {isCommitsOpen && <CommitList repoId={repo.id} />}
                                  {isPendingOpen && (
                                    <PendingFilesList
                                      repoId={repo.id}
                                      refreshToken={repo.last_sync_at}
                                      onCountLoaded={handlePendingCountLoaded}
                                      onClose={() => setExpandedPanel(null)}
                                    />
                                  )}
                                </div>
                              );
                            })}
                          </div>
                        </div>
                      </div>
                    )}
                  </div>
                )}

                {activeTab === 'issues' && (
                  activeGroup ? (
                    <IssuesPanel
                      key={activeGroup.id}
                      groupId={activeGroup.id}
                      patConfigured={patConfigured}
                      refreshKey={issuesRefreshKey}
                      onOpenSettings={() => setShowSettings(true)}
                      onCountChanged={setOpenIssuesCount}
                    />
                  ) : (
                    <EmptyState
                      Icon={Layers}
                      title="Selecione um grupo"
                      description="As issues sincronizadas ficam vinculadas a um grupo de sistema."
                    />
                  )
                )}

                {activeTab === 'docs' && (
                  activeGroup ? (
                    <DocsPanel
                      key={activeGroup.id}
                      groupId={activeGroup.id}
                      selectedDocId={selectedDocId}
                      onDocSelected={setSelectedDocId}
                      onNotify={pushToast}
                    />
                  ) : (
                    <EmptyState
                      Icon={Layers}
                      title="Selecione um grupo"
                      description="Os documentos Markdown ficam organizados por sistema."
                    />
                  )
                )}

                {activeTab === 'servers' && (
                  activeGroup && activeWorkspace ? (
                    <ServersPanel
                      key={activeGroup.id}
                      workspaceId={activeWorkspace.id}
                      groupId={activeGroup.id}
                      groupName={activeGroup.name}
                      groups={groups}
                      onOpenGlobalServers={() => setMainView('servers')}
                      onOpenAudit={() => {
                        setAuditDefaultCurrentGroup(true);
                        setShowAudit(true);
                      }}
                      onNotify={pushToast}
                    />
                  ) : (
                    <EmptyState
                      Icon={Layers}
                      title="Selecione um grupo"
                      description="Os perfis de servidor e chaves do cofre ficam organizados por sistema."
                    />
                  )
                )}

                {activeTab === 'env' && (
                  activeGroup ? (
                    <EnvCheckPanel
                      key={activeGroup.id}
                      groupId={activeGroup.id}
                      onNotify={pushToast}
                    />
                  ) : (
                    <EmptyState
                      Icon={Layers}
                      title="Selecione um grupo"
                      description="A comparação de variáveis .env funciona sobre os repositórios de um grupo de sistema."
                    />
                  )
                )}
              </div>
            </>
          )}
        </main>
        </>
        )}
      </div>

      {showScanner && activeWorkspace && (
        <ScannerModal
          workspaceId={activeWorkspace.id}
          workspaceName={activeWorkspace.name}
          onClose={() => setShowScanner(false)}
          onImported={handleImported}
        />
      )}

      {showClone && activeWorkspace && (
        <CloneGitHubModal
          workspaceId={activeWorkspace.id}
          workspaceName={activeWorkspace.name}
          patConfigured={patConfigured}
          preferences={preferences}
          onClose={() => setShowClone(false)}
          onOpenSettings={() => setShowSettings(true)}
          onPreferencesChanged={setPreferences}
          onCloned={handleCloned}
        />
      )}

      {workspaceModal && (
        <WorkspaceModal
          mode={workspaceModal.mode}
          initial={workspaceModal.workspace}
          canDelete={workspaces.length > 1}
          onClose={() => setWorkspaceModal(null)}
          onSave={handleSaveWorkspace}
          onDelete={workspaceModal.mode === 'edit' ? handleDeleteWorkspace : undefined}
        />
      )}

      {groupModal && activeWorkspace && (
        <GroupModal
          mode={groupModal.mode}
          workspaceId={activeWorkspace.id}
          initial={groupModal.group}
          onClose={() => setGroupModal(null)}
          onSave={handleSaveGroup}
          onRequestDelete={
            groupModal.mode === 'edit'
              ? (group) => {
                  setGroupModal(null);
                  setDeletingGroup(group);
                }
              : undefined
          }
        />
      )}

      {groupContextMenu && (
        <div
          ref={groupContextMenuRef}
          role="menu"
          aria-label={`Ações do grupo ${groupContextMenu.group.name}`}
          style={{
            zIndex: 'var(--z-dropdown)',
            left: menuPosition?.left ?? groupContextMenu.x,
            top: menuPosition?.top ?? groupContextMenu.y,
            visibility: menuPosition ? 'visible' : 'hidden',
          }}
          className="elevated-panel fixed w-48 overflow-hidden rounded-[var(--radius-md)] border border-border-strong bg-elevated py-1 text-[12px]"
          onContextMenu={(e) => e.preventDefault()}
        >
          <div className="flex items-center gap-1.5 border-b border-border-subtle px-2.5 py-1.5 text-[11px] text-text-muted">
            <span
              className="h-2 w-2 shrink-0 rounded-full"
              style={{ backgroundColor: groupContextMenu.group.color || 'var(--border-strong)' }}
            />
            <span className="truncate font-medium text-text-secondary">{groupContextMenu.group.name}</span>
          </div>
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              const target = groupContextMenu.group;
              setGroupContextMenu(null);
              setGroupModal({ mode: 'edit', group: target });
            }}
            className="flex w-full items-center gap-2 px-2.5 py-1.5 text-left text-text-primary hover:bg-hover"
          >
            <Pencil size={13} className="shrink-0 text-text-muted" />
            Editar grupo
          </button>
          <div className="my-1 border-t border-border-subtle" />
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              const target = groupContextMenu.group;
              setGroupContextMenu(null);
              setDeletingGroup(target);
            }}
            className="flex w-full items-center gap-2 px-2.5 py-1.5 text-left text-danger-text hover:bg-danger-bg"
          >
            <Trash2 size={13} className="shrink-0" />
            Excluir grupo
          </button>
        </div>
      )}

      {deletingGroup && (
        <DeleteGroupModal
          group={deletingGroup}
          repos={repos.filter((r) => r.group_id === deletingGroup.id)}
          onClose={() => setDeletingGroup(null)}
          onConfirm={handleDeleteGroup}
        />
      )}

      {editingRepo && (
        <RepoEditModal
          repo={editingRepo}
          groups={groups}
          onClose={() => setEditingRepo(null)}
          onSave={handleUpdateRepo}
          onRemove={handleRemoveRepo}
        />
      )}

      {showPalette && (
        <QuickFindModal
          workspaceId={activeWorkspaceId}
          groups={groups}
          repos={repos}
          theme={theme}
          onClose={() => setShowPalette(false)}
          onSelectGroup={(id) => {
            setActiveGroupId(id);
            setFocusedRepoId(null);
            setSelectedDocId(null);
          }}
          onSelectRepo={(repo) => {
            setActiveGroupId(repo.group_id ?? UNGROUPED_ID);
            setFocusedRepoId(repo.id);
            setActiveTab('branches');
          }}
          onSelectDoc={(hit) => {
            setActiveGroupId(hit.group_id);
            setFocusedRepoId(null);
            setSelectedDocId(hit.id);
            setActiveTab('docs');
          }}
          onOpenScanner={() => setShowScanner(true)}
          onOpenClone={() => setShowClone(true)}
          onOpenAudit={() => {
            setAuditDefaultCurrentGroup(false);
            setShowAudit(true);
          }}
          onLockVault={() => void handleLockVault()}
          onToggleTheme={() => setTheme((t) => (t === 'dark' ? 'light' : 'dark'))}
        />
      )}

      {showSettings && (
        <SettingsModal
          vaultStatus={vaultStatus}
          workspace={activeWorkspace}
          patConfigured={patConfigured}
          preferences={preferences}
          onClose={() => setShowSettings(false)}
          onPATChanged={setPatConfigured}
          onPreferencesChanged={setPreferences}
          onOpenAudit={() => {
            setAuditDefaultCurrentGroup(false);
            setShowAudit(true);
          }}
        />
      )}

      {aiCLIModal !== null && (
        <AICLIModal
          groupRepos={groupRepos}
          allRepos={repos}
          groups={groups}
          activeGroupName={activeGroup?.name ?? 'Sem grupo'}
          initialRepoIds={aiCLIModal.repoIds}
          defaultCLI={preferences.default_ai_cli}
          detectedTools={preferences.detected_ai_clis}
          onClose={() => setAiCLIModal(null)}
          onLaunched={(cliID, cliLabel, totalRepos) => {
            if (aiCLIModal.epoch !== vaultEpochRef.current) return;
            setAiCLIModal(null);
            setPreferences((prev) => ({ ...prev, default_ai_cli: cliID }));
            pushToast(
              'info',
              totalRepos > 1
                ? `${cliLabel} aberto com ${totalRepos} projetos.`
                : `${cliLabel} aberto no projeto selecionado.`,
            );
          }}
        />
      )}

      {showAudit && (
        <AuditLogModal
          groupId={activeGroup?.id ?? null}
          groupName={activeGroup?.name ?? null}
          defaultOnlyCurrentGroup={auditDefaultCurrentGroup}
          onClose={() => setShowAudit(false)}
        />
      )}

      <footer className="flex h-[24px] shrink-0 items-center justify-between gap-3 border-t border-border-subtle bg-sidebar px-3 text-[10.5px] text-text-muted">
        <span className="tabular-mono truncate whitespace-nowrap">
          {vaultStatus.app_version ? `gitProt v${vaultStatus.app_version}` : 'gitProt'}
        </span>
        {updateInfo?.update_available &&
          updateDismissed &&
          (updateInfo.can_auto_install || Boolean(updateInfo.release_url)) && (
            <button
              type="button"
              disabled={installingUpdate}
              onClick={() => {
                setUpdateDismissed(false);
                if (updateInfo.can_auto_install) {
                  void handleInstallUpdate();
                } else if (updateInfo.release_url) {
                  void api.openExternalURL(updateInfo.release_url).catch((err) => {
                    pushToast('error', normalizeError(err));
                  });
                }
              }}
              className="inline-flex shrink-0 items-center gap-1 whitespace-nowrap font-medium text-info-text hover:underline disabled:opacity-50"
            >
              <ArrowUpCircle size={11} />
              <span className="tabular-mono">
                {installingUpdate ? 'Atualizando…' : `Atualizar para v${updateInfo.latest_version}`}
              </span>
            </button>
          )}
      </footer>

      <ToastStack items={toasts} onDismiss={(id) => setToasts((p) => p.filter((t) => t.id !== id))} />
    </div>
  );
}

interface EmptyStateProps {
  Icon: typeof Layers;
  title: string;
  description: string;
  ctaLabel?: string;
  onCta?: () => void;
}

function EmptyState({ Icon, title, description, ctaLabel, onCta }: EmptyStateProps) {
  return (
    <div className="flex flex-col items-center justify-center rounded-[var(--radius-lg)] border border-dashed border-border-strong bg-surface/50 px-6 py-12 text-center">
      <Icon size={26} strokeWidth={1.4} className="mb-2.5 text-text-muted" />
      <h3 className="text-[14px] font-semibold text-text-primary">{title}</h3>
      <p className="mt-1 max-w-md text-[12px] text-text-secondary">{description}</p>
      {ctaLabel && onCta && (
        <button
          type="button"
          onClick={onCta}
          className="mt-4 rounded-[var(--radius-md)] bg-accent px-4 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover"
        >
          {ctaLabel}
        </button>
      )}
    </div>
  );
}
