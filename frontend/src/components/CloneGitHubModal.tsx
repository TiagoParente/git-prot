import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertCircle,
  ArrowUp,
  Check,
  CloudDownload,
  FolderOpen,
  GitBranch,
  KeyRound,
  Loader2,
  Lock,
  RefreshCw,
  Search,
  X,
} from 'lucide-react';
import { FolderPickerModal, getParentDir } from './FolderPickerModal';
import { api, normalizeError, onWailsEvent } from '../api/client';
import type {
  AppPreferences,
  CloneBatchResult,
  CloneProgressEvent,
  CloneRepoInput,
  RemoteRepo,
} from '../types';

interface CloneGitHubModalProps {
  workspaceId: string;
  workspaceName: string;
  patConfigured: boolean;
  preferences: AppPreferences;
  onClose: () => void;
  onOpenSettings: () => void;
  onPreferencesChanged: (prefs: AppPreferences) => void;
  onCloned: (result: CloneBatchResult, targetGroupNames: string[]) => Promise<void>;
}

interface RepoGroupSection {
  groupName: string;
  repos: RemoteRepo[];
}

export function CloneGitHubModal({
  workspaceId,
  workspaceName,
  patConfigured,
  preferences,
  onClose,
  onOpenSettings,
  onPreferencesChanged,
  onCloned,
}: CloneGitHubModalProps) {
  const [destRoot, setDestRoot] = useState(preferences.default_clone_dir || '');
  const [destInput, setDestInput] = useState(preferences.default_clone_dir || '');
  const destRootRef = useRef(destRoot);
  destRootRef.current = destRoot;
  const [protocol, setProtocol] = useState<'ssh' | 'https'>(
    preferences.default_clone_protocol === 'https' ? 'https' : 'ssh',
  );
  const [sshHost, setSSHHost] = useState('github.com');
  const [availableSSHHosts, setAvailableSSHHosts] = useState<string[]>(['github.com']);
  const [savingSSHHost, setSavingSSHHost] = useState(false);
  const [repos, setRepos] = useState<RemoteRepo[]>([]);
  const [loading, setLoading] = useState(false);
  const [cloning, setCloning] = useState(false);
  const [showFolderPicker, setShowFolderPicker] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState('');

  const [selected, setSelected] = useState<Record<string, boolean>>({});
  const [selectedBranch, setSelectedBranch] = useState<Record<string, string>>({});
  const [branchesMap, setBranchesMap] = useState<Record<string, string[]>>({});
  const [loadingBranches, setLoadingBranches] = useState<Record<string, boolean>>({});
  const [branchErrors, setBranchErrors] = useState<Record<string, string>>({});
  const [progressMap, setProgressMap] = useState<Record<string, CloneProgressEvent>>({});
  const inFlightBranchesRef = useRef<Set<string>>(new Set());
  const loadReposReqRef = useRef(0);

  const loadRepos = useCallback(
    async (rootOverride?: string) => {
      if (!patConfigured) return;
      const reqId = ++loadReposReqRef.current;
      setLoading(true);
      setError(null);
      try {
        const list = await api.listGitHubRepos(workspaceId, rootOverride ?? destRootRef.current);
        if (reqId !== loadReposReqRef.current) return;
        setRepos(list);
        setSelectedBranch((prev) => {
          const next = { ...prev };
          for (const r of list) {
            if (!next[r.full_name]) {
              next[r.full_name] = r.default_branch || 'main';
            }
          }
          return next;
        });
      } catch (err) {
        if (reqId !== loadReposReqRef.current) return;
        setError(normalizeError(err));
      } finally {
        if (reqId === loadReposReqRef.current) {
          setLoading(false);
        }
      }
    },
    [patConfigured, workspaceId],
  );

  useEffect(() => {
    void loadRepos();
    // Load once on open or workspace/PAT change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [workspaceId, patConfigured]);

  useEffect(() => {
    let alive = true;
    api
      .getWorkspaceCloneConfig(workspaceId)
      .then((cfg) => {
        if (!alive) return;
        setSSHHost(cfg.ssh_host || 'github.com');
        setAvailableSSHHosts(cfg.available_hosts?.length ? cfg.available_hosts : ['github.com']);
      })
      .catch(() => {
        // Non-fatal; backend defaults to auto-detected alias or github.com.
      });
    return () => {
      alive = false;
    };
  }, [workspaceId]);

  useEffect(() => {
    const off = onWailsEvent<CloneProgressEvent>('clone:progress', (ev) => {
      setProgressMap((prev) => ({ ...prev, [ev.full_name]: ev }));
    });
    return off;
  }, []);

  async function applyDestRoot(rawDir: string) {
    const clean = rawDir.trim();
    if (!clean) return;
    setError(null);
    try {
      const updated = await api.saveClonePreferences(clean, protocol);
      const savedDir = updated.default_clone_dir || clean;
      setDestRoot(savedDir);
      setDestInput(savedDir);
      onPreferencesChanged(updated);
      if (patConfigured) {
        await loadRepos(savedDir);
      }
    } catch (err) {
      setError(normalizeError(err));
    }
  }

  function handlePickFolder() {
    setError(null);
    setShowFolderPicker(true);
  }

  async function handleParentFolder() {
    const parent = getParentDir(destRoot);
    if (!parent || parent === destRoot) return;
    await applyDestRoot(parent);
  }

  async function handleProtocolChange(nextProto: 'ssh' | 'https') {
    setProtocol(nextProto);
    try {
      const updated = await api.saveClonePreferences(destRoot, nextProto);
      onPreferencesChanged(updated);
    } catch {
      // Non-fatal preference save error; chosen protocol still applies to this run.
    }
  }

  async function handleSSHHostChange(nextHost: string) {
    const prevHost = sshHost;
    if (nextHost === prevHost || savingSSHHost) return;
    setSSHHost(nextHost);
    setSavingSSHHost(true);
    setError(null);
    try {
      await api.saveWorkspaceCloneSSHHost(workspaceId, nextHost);
    } catch (err) {
      setSSHHost(prevHost);
      setError(normalizeError(err));
    } finally {
      setSavingSSHHost(false);
    }
  }

  async function ensureBranchesLoaded(repo: RemoteRepo) {
    const key = repo.full_name;
    if (branchesMap[key] || inFlightBranchesRef.current.has(key)) return;
    inFlightBranchesRef.current.add(key);
    setLoadingBranches((prev) => ({ ...prev, [key]: true }));
    setBranchErrors((prev) => {
      const next = { ...prev };
      delete next[key];
      return next;
    });
    try {
      const list = await api.listGitHubRepoBranches(workspaceId, repo.owner, repo.name);
      const withDefault = list.includes(repo.default_branch)
        ? list
        : [repo.default_branch, ...list].filter(Boolean);
      setBranchesMap((prev) => ({ ...prev, [key]: withDefault }));
    } catch (err) {
      setBranchErrors((prev) => ({ ...prev, [key]: normalizeError(err) }));
    } finally {
      inFlightBranchesRef.current.delete(key);
      setLoadingBranches((prev) => ({ ...prev, [key]: false }));
    }
  }

  const filteredRepos = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return repos;
    return repos.filter(
      (r) =>
        r.name.toLowerCase().includes(q) ||
        r.full_name.toLowerCase().includes(q) ||
        r.suggested_group.toLowerCase().includes(q),
    );
  }, [query, repos]);

  const sections = useMemo<RepoGroupSection[]>(() => {
    const map = new Map<string, RemoteRepo[]>();
    for (const r of filteredRepos) {
      const g = r.suggested_group || r.owner;
      const list = map.get(g);
      if (list) list.push(r);
      else map.set(g, [r]);
    }
    return Array.from(map.entries()).map(([groupName, groupRepos]) => ({
      groupName,
      repos: groupRepos,
    }));
  }, [filteredRepos]);

  const selectedRepos = useMemo(
    () => repos.filter((r) => selected[r.full_name] && !r.already_registered),
    [repos, selected],
  );

  function toggleRepo(fullName: string, checked: boolean) {
    setSelected((prev) => ({ ...prev, [fullName]: checked }));
  }

  function toggleGroup(groupRepos: RemoteRepo[], checked: boolean) {
    setSelected((prev) => {
      const next = { ...prev };
      for (const r of groupRepos) {
        if (!r.already_registered) {
          next[r.full_name] = checked;
        }
      }
      return next;
    });
  }

  async function handleClone() {
    if (selectedRepos.length === 0 || cloning) return;
    if (!destRoot.trim()) {
      setError('Escolha a pasta destino antes de clonar.');
      return;
    }

    const items: CloneRepoInput[] = selectedRepos.map((r) => ({
      owner: r.owner,
      name: r.name,
      branch: selectedBranch[r.full_name] || r.default_branch,
      group_name: r.suggested_group || r.owner,
      role_label: r.suggested_role,
      ssh_url: r.ssh_url,
      clone_url: r.clone_url,
      default_branch: r.default_branch,
      private: r.private,
    }));

    setCloning(true);
    setError(null);
    setProgressMap({});
    try {
      const res = await api.cloneRepositories(workspaceId, destRoot, protocol, items);
      const targetGroups = Array.from(new Set(items.map((i) => i.group_name).filter(Boolean)));
      await onCloned(res, targetGroups);
      if (res.failed === 0) {
        onClose();
      } else {
        await loadRepos(destRoot);
        setSelected((prev) => {
          const next = { ...prev };
          for (const item of res.results) {
            if (item.status === 'cloned' || item.status === 'imported') {
              delete next[item.full_name];
            }
          }
          return next;
        });
      }
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setCloning(false);
    }
  }

  const parentDir = getParentDir(destRoot);
  const canGoUp = Boolean(parentDir && parentDir !== destRoot);

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 p-6"
      style={{ zIndex: 'var(--z-modal)' }}
      role="dialog"
      aria-modal="true"
      aria-labelledby="clone-github-title"
      onClick={() => {
        if (!cloning) onClose();
      }}
    >
      <div
        className="elevated-panel flex max-h-[82vh] w-full max-w-3xl flex-col overflow-hidden rounded-[var(--radius-lg)] border border-border-strong bg-surface"
        onClick={(e) => e.stopPropagation()}
      >
        <header className="flex items-center justify-between gap-3 border-b border-border-subtle px-5 py-3">
          <div className="flex min-w-0 items-center gap-2">
            <CloudDownload size={16} className="shrink-0 text-accent" />
            <h2 id="clone-github-title" className="truncate text-[14px] font-semibold text-text-primary">
              Clonar do GitHub
            </h2>
            <span className="truncate text-[12px] text-text-muted">· {workspaceName}</span>
          </div>

          <div className="flex shrink-0 items-center gap-2">
            {protocol === 'ssh' && availableSSHHosts.length > 1 && (
              <select
                disabled={cloning || savingSSHHost}
                value={sshHost}
                onChange={(e) => void handleSSHHostChange(e.target.value)}
                title="Alias SSH (~/.ssh/config) para este workspace"
                aria-label="Host SSH do GitHub"
                className="tabular-mono rounded-[var(--radius-md)] border border-border-subtle bg-canvas px-2 py-0.5 text-[11px] text-text-primary disabled:opacity-50"
              >
                {availableSSHHosts.map((h) => (
                  <option key={h} value={h}>
                    {h}
                  </option>
                ))}
              </select>
            )}
            <div
              className="inline-flex rounded-[var(--radius-md)] border border-border-subtle bg-canvas p-0.5 text-[11px]"
              role="group"
              aria-label="Protocolo de clone"
            >
              <button
                type="button"
                disabled={cloning}
                onClick={() => void handleProtocolChange('ssh')}
                className={`rounded-[var(--radius-sm)] px-2 py-0.5 font-medium transition-colors ${
                  protocol === 'ssh' ? 'bg-elevated text-text-primary' : 'text-text-muted hover:text-text-primary'
                }`}
              >
                SSH
              </button>
              <button
                type="button"
                disabled={cloning}
                onClick={() => void handleProtocolChange('https')}
                className={`rounded-[var(--radius-sm)] px-2 py-0.5 font-medium transition-colors ${
                  protocol === 'https' ? 'bg-elevated text-text-primary' : 'text-text-muted hover:text-text-primary'
                }`}
              >
                HTTPS
              </button>
            </div>
            <button
              type="button"
              disabled={cloning}
              onClick={onClose}
              className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary disabled:opacity-40"
              aria-label="Fechar"
            >
              <X size={16} />
            </button>
          </div>
        </header>

        <div className="space-y-2 border-b border-border-subtle bg-sidebar px-5 py-2.5">
          <div className="flex items-center gap-2">
            <div className="relative min-w-0 flex-1">
              <Search size={13} className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-text-muted" />
              <input
                type="text"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Filtrar repositório ou grupo..."
                className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas py-1.5 pr-3 pl-8 text-[12px] text-text-primary placeholder:text-text-muted"
              />
            </div>

            <button
              type="button"
              disabled={!patConfigured || loading || cloning}
              onClick={() => void loadRepos()}
              title="Atualizar lista do GitHub"
              className="inline-flex h-[30px] w-[30px] shrink-0 items-center justify-center rounded-[var(--radius-md)] border border-border-strong bg-elevated text-text-secondary hover:bg-hover hover:text-text-primary disabled:opacity-45"
              aria-label="Atualizar lista do GitHub"
            >
              {loading ? <Loader2 size={13} className="animate-spin" /> : <RefreshCw size={13} />}
            </button>
          </div>

          <div className="flex items-center gap-1.5">
            <span className="shrink-0 text-[11px] font-medium text-text-muted">Pasta:</span>
            <input
              type="text"
              disabled={cloning}
              value={destInput}
              onChange={(e) => setDestInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  void applyDestRoot(destInput);
                }
              }}
              onBlur={() => {
                if (destInput.trim() && destInput.trim() !== destRoot) {
                  void applyDestRoot(destInput);
                }
              }}
              placeholder="/home/usuario/projetos"
              aria-label="Pasta destino para clonar"
              className={`tabular-mono min-w-0 flex-1 rounded-[var(--radius-md)] border bg-canvas px-2.5 py-1 text-[11.5px] text-text-primary placeholder:text-text-muted disabled:opacity-50 ${
                destRoot ? 'border-border-strong' : 'border-warning-border'
              }`}
            />
            <button
              type="button"
              disabled={cloning || !canGoUp}
              onClick={() => void handleParentFolder()}
              title={canGoUp ? `Subir para ${parentDir}` : 'Já está na pasta raiz'}
              aria-label="Subir para pasta pai"
              className="inline-flex h-[28px] w-[28px] shrink-0 items-center justify-center rounded-[var(--radius-md)] border border-border-strong bg-elevated text-text-secondary hover:bg-hover hover:text-text-primary disabled:cursor-not-allowed disabled:opacity-40"
            >
              <ArrowUp size={13} />
            </button>
            <button
              type="button"
              disabled={cloning}
              onClick={handlePickFolder}
              title="Abrir seletor de pasta"
              className={`inline-flex h-[28px] shrink-0 items-center gap-1.5 rounded-[var(--radius-md)] border px-2.5 text-[11.5px] font-medium transition-colors disabled:opacity-45 ${
                destRoot
                  ? 'border-border-strong bg-elevated text-text-primary hover:bg-hover'
                  : 'border-warning-border bg-warning-bg text-warning-text hover:opacity-90'
              }`}
            >
              <FolderOpen size={13} className="shrink-0" />
              Procurar
            </button>
          </div>
        </div>

        {error && (
          <div className="mx-5 mt-3 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text">
            {error}
          </div>
        )}

        <div className="flex-1 overflow-y-auto px-5 py-3">
          {!patConfigured ? (
            <div className="flex flex-col items-center justify-center rounded-[var(--radius-md)] border border-dashed border-border-strong py-12 text-center">
              <KeyRound size={26} strokeWidth={1.4} className="mb-2.5 text-text-muted" />
              <p className="text-[13px] font-medium text-text-primary">GitHub não conectado</p>
              <p className="mt-1 text-[12px] text-text-muted">
                Configure um PAT neste workspace para listar e clonar seus repositórios.
              </p>
              <button
                type="button"
                onClick={() => {
                  onClose();
                  onOpenSettings();
                }}
                className="mt-4 rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover"
              >
                Conectar GitHub
              </button>
            </div>
          ) : loading && repos.length === 0 ? (
            <div className="flex items-center justify-center gap-2 py-14 text-[12px] text-text-muted">
              <Loader2 size={15} className="animate-spin text-accent" />
              Carregando repositórios...
            </div>
          ) : sections.length === 0 ? (
            <div className="rounded-[var(--radius-md)] border border-dashed border-border-strong py-10 text-center text-[12px] text-text-muted">
              Nenhum repositório encontrado.
            </div>
          ) : (
            <div className="space-y-2.5">
              {sections.map((section) => {
                const selectable = section.repos.filter((r) => !r.already_registered);
                const selectedInGroup = selectable.filter((r) => selected[r.full_name]).length;
                const allSelected = selectable.length > 0 && selectedInGroup === selectable.length;
                const someSelected = selectedInGroup > 0 && selectedInGroup < selectable.length;

                return (
                  <div
                    key={section.groupName}
                    className="overflow-hidden rounded-[var(--radius-md)] border border-border-subtle bg-canvas/40"
                  >
                    <label className="flex cursor-pointer items-center gap-2 border-b border-border-subtle bg-sidebar px-3 py-1.5 text-[12px]">
                      <input
                        type="checkbox"
                        disabled={selectable.length === 0 || cloning}
                        checked={allSelected}
                        ref={(el) => {
                          if (el) el.indeterminate = someSelected;
                        }}
                        onChange={(e) => toggleGroup(section.repos, e.target.checked)}
                        className="h-3.5 w-3.5 accent-[var(--accent-primary)]"
                      />
                      <span className="font-semibold text-text-primary">{section.groupName}</span>
                      <span className="tabular-mono text-[11px] text-text-muted">({section.repos.length})</span>
                    </label>

                    <div className="divide-y divide-border-subtle bg-surface">
                      {section.repos.map((repo) => {
                        const isSelected = Boolean(selected[repo.full_name]) && !repo.already_registered;
                        const currentBranch = selectedBranch[repo.full_name] || repo.default_branch || 'main';
                        const branchList = branchesMap[repo.full_name] ?? [currentBranch];
                        const isLoadingBranches = Boolean(loadingBranches[repo.full_name]);
                        const branchErr = branchErrors[repo.full_name];
                        const progress = progressMap[repo.full_name];

                        return (
                          <div
                            key={repo.full_name}
                            className={`flex items-center justify-between gap-3 px-3 py-2 text-[12px] ${
                              repo.already_registered ? 'opacity-55' : 'hover:bg-hover'
                            }`}
                          >
                            <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5 pl-4">
                              <input
                                type="checkbox"
                                disabled={repo.already_registered || cloning}
                                checked={isSelected}
                                onChange={(e) => toggleRepo(repo.full_name, e.target.checked)}
                                className="h-3.5 w-3.5 shrink-0 accent-[var(--accent-primary)]"
                                aria-label={`Selecionar ${repo.name}`}
                              />
                              <span className="truncate font-medium text-text-primary" title={repo.full_name}>
                                {repo.name}
                              </span>
                              {repo.private && (
                                <Lock size={11} className="shrink-0 text-text-muted" aria-label="Privado" />
                              )}
                              {repo.already_registered ? (
                                <span className="shrink-0 rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[10px] font-medium text-text-muted">
                                  importado
                                </span>
                              ) : repo.already_cloned_path ? (
                                <span
                                  className="shrink-0 rounded-full border border-info-border bg-info-bg px-1.5 py-0.5 text-[10px] font-medium text-info-text"
                                  title={repo.already_cloned_path}
                                >
                                  no disco
                                </span>
                              ) : null}
                            </label>

                            <div className="flex shrink-0 items-center gap-2">
                              {progress && progress.status === 'cloning' && (
                                <span className="inline-flex items-center gap-1 text-[11px] text-accent">
                                  <Loader2 size={11} className="animate-spin" />
                                  Clonando
                                </span>
                              )}
                              {progress && (progress.status === 'cloned' || progress.status === 'imported') && (
                                <span className="inline-flex items-center gap-1 text-[11px] text-clean-text">
                                  <Check size={12} />
                                  {progress.status === 'imported' ? 'Importado' : 'Pronto'}
                                </span>
                              )}
                              {progress && progress.status === 'error' && (
                                <span
                                  className="inline-flex max-w-[160px] items-center gap-1 truncate text-[11px] text-danger-text"
                                  title={progress.error}
                                >
                                  <AlertCircle size={11} className="shrink-0" />
                                  <span className="truncate">{progress.error || 'Erro'}</span>
                                </span>
                              )}

                              <div className="relative flex items-center">
                                <GitBranch
                                  size={11}
                                  className="pointer-events-none absolute left-2 text-text-muted"
                                />
                                <select
                                  disabled={repo.already_registered || cloning}
                                  value={currentBranch}
                                  onFocus={() => void ensureBranchesLoaded(repo)}
                                  onMouseDown={() => void ensureBranchesLoaded(repo)}
                                  onChange={(e) =>
                                    setSelectedBranch((prev) => ({
                                      ...prev,
                                      [repo.full_name]: e.target.value,
                                    }))
                                  }
                                  title={branchErr || 'Selecionar branch'}
                                  aria-label={`Branch de ${repo.name}`}
                                  className="tabular-mono max-w-[170px] rounded-[var(--radius-sm)] border border-border-subtle bg-canvas py-1 pr-2 pl-6 text-[11px] text-text-primary disabled:opacity-60"
                                >
                                  {branchList.map((b) => (
                                    <option key={b} value={b}>
                                      {b}
                                    </option>
                                  ))}
                                </select>
                                {isLoadingBranches && (
                                  <Loader2
                                    size={10}
                                    className="ml-1 shrink-0 animate-spin text-text-muted"
                                  />
                                )}
                              </div>
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        <footer className="flex items-center justify-between gap-3 border-t border-border-subtle bg-sidebar px-5 py-3">
          <span className="text-[12px] text-text-muted">
            {selectedRepos.length === 0
              ? 'Selecione os projetos para clonar'
              : `${selectedRepos.length} selecionado(s)`}
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              disabled={cloning}
              onClick={onClose}
              className="rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3.5 py-1.5 text-[12px] text-text-secondary hover:bg-hover hover:text-text-primary disabled:opacity-45"
            >
              Cancelar
            </button>
            <button
              type="button"
              disabled={cloning || savingSSHHost || selectedRepos.length === 0 || !destRoot.trim()}
              onClick={() => void handleClone()}
              className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-4 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:cursor-not-allowed disabled:opacity-45"
            >
              {cloning ? <Loader2 size={13} className="animate-spin" /> : <CloudDownload size={13} />}
              {cloning ? 'Clonando...' : `Clonar e importar (${selectedRepos.length})`}
            </button>
          </div>
        </footer>
      </div>

      {showFolderPicker && (
        <FolderPickerModal
          initialPath={destRoot}
          onClose={() => setShowFolderPicker(false)}
          onSelect={(picked) => {
            setShowFolderPicker(false);
            void applyDestRoot(picked);
          }}
        />
      )}
    </div>
  );
}
