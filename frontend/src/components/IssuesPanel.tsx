import { useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  Check,
  CheckCircle2,
  ChevronDown,
  ExternalLink,
  Loader2,
  MessageSquare,
  RefreshCw,
  Search,
} from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { CachedIssue, SystemGroup } from '../types';
import { IssueDetailDrawer } from './IssueDetailDrawer';

const UNGROUPED_ID = '__ungrouped__';

interface IssuesPanelProps {
  groupId?: string;
  workspaceId?: string;
  groups?: SystemGroup[];
  hasUngrouped?: boolean;
  patConfigured: boolean;
  refreshKey?: number;
  onOpenSettings: () => void;
  onOpenGroupIssues?: (groupId: string) => void;
  onCountChanged?: (count: number) => void;
}

function formatRelative(iso: string | null): string {
  if (!iso) return 'nunca sincronizado';
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) return iso;
  const diffMin = Math.floor((Date.now() - dt.getTime()) / 60000);
  if (diffMin < 1) return 'agora mesmo';
  if (diffMin < 60) return `há ${diffMin} min`;
  const diffH = Math.floor(diffMin / 60);
  if (diffH < 24) return `há ${diffH}h`;
  return dt.toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
}

export function IssuesPanel({
  groupId,
  workspaceId,
  groups = [],
  hasUngrouped = false,
  patConfigured,
  refreshKey = 0,
  onOpenSettings,
  onOpenGroupIssues,
  onCountChanged,
}: IssuesPanelProps) {
  const isWorkspaceScope = Boolean(workspaceId && !groupId);
  const scopeKey = isWorkspaceScope ? `ws:${workspaceId}` : `grp:${groupId ?? ''}`;

  const [issues, setIssues] = useState<CachedIssue[]>([]);
  const [labels, setLabels] = useState<string[]>([]);
  const [lastSyncedAt, setLastSyncedAt] = useState<string | null>(null);
  const [groupFilter, setGroupFilter] = useState('');
  const [groupMenuOpen, setGroupMenuOpen] = useState(false);
  const [stateFilter, setStateFilter] = useState<'all' | 'open' | 'closed'>('open');
  const [labelFilter, setLabelFilter] = useState('');
  const [labelMenuOpen, setLabelMenuOpen] = useState(false);
  const groupMenuRef = useRef<HTMLDivElement>(null);
  const labelMenuRef = useRef<HTMLDivElement>(null);
  const mountedRef = useRef(true);
  const [search, setSearch] = useState('');

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);
  const [loading, setLoading] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [warnings, setWarnings] = useState<string[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [selectedIssue, setSelectedIssue] = useState<CachedIssue | null>(null);

  const handleIssueDetailLoaded = useCallback((repoId: string, issueNumber: number, commentsCount: number) => {
    setIssues((prev) =>
      prev.map((item) => {
        if (item.repo_id !== repoId || item.number !== issueNumber) return item;
        const nextCount = Math.max(item.comments_count, commentsCount);
        return {
          ...item,
          comments_count: nextCount,
          seen_comments_count: Math.max(item.seen_comments_count ?? 0, nextCount),
        };
      }),
    );
  }, []);

  useEffect(() => {
    if (!labelMenuOpen && !groupMenuOpen) return;
    function onClickOutside(e: MouseEvent) {
      const target = e.target as Node;
      if (labelMenuOpen && labelMenuRef.current && !labelMenuRef.current.contains(target)) {
        setLabelMenuOpen(false);
      }
      if (groupMenuOpen && groupMenuRef.current && !groupMenuRef.current.contains(target)) {
        setGroupMenuOpen(false);
      }
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        setLabelMenuOpen(false);
        setGroupMenuOpen(false);
      }
    }
    window.addEventListener('mousedown', onClickOutside);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.removeEventListener('mousedown', onClickOutside);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [groupMenuOpen, labelMenuOpen]);

  const loadCached = useCallback(async (isAlive?: () => boolean) => {
    if (!groupId && !workspaceId) return;
    setLoading(true);
    setError(null);
    try {
      const res = isWorkspaceScope
        ? await api.listWorkspaceIssues(workspaceId!, groupFilter, stateFilter, labelFilter, search)
        : await api.listGroupIssues(groupId!, stateFilter, labelFilter, search);
      if (isAlive && !isAlive()) return;
      setIssues(res.issues);
      setLabels(res.labels);
      setLastSyncedAt(res.last_synced_at);
      if (stateFilter === 'open' && !labelFilter && !search && (!isWorkspaceScope || !groupFilter)) {
        onCountChanged?.(res.issues.length);
      }
    } catch (err) {
      if (isAlive && !isAlive()) return;
      setError(normalizeError(err));
    } finally {
      if (!isAlive || isAlive()) setLoading(false);
    }
  }, [groupFilter, groupId, isWorkspaceScope, labelFilter, onCountChanged, search, stateFilter, workspaceId]);

  useEffect(() => {
    setWarnings([]);
    setError(null);
    setGroupFilter('');
    setGroupMenuOpen(false);
    setLabelFilter('');
    setLabelMenuOpen(false);
    setSearch('');
    setSelectedIssue(null);
  }, [scopeKey]);

  useEffect(() => {
    let alive = true;
    void loadCached(() => alive);
    return () => {
      alive = false;
    };
  }, [loadCached, refreshKey]);

  const selectedGroupLabel = !groupFilter
    ? 'Todos os grupos'
    : groupFilter === UNGROUPED_ID
      ? 'Sem Grupo'
      : groups.find((g) => g.id === groupFilter)?.name ?? 'Grupo';

  const syncSingleSelectedGroup = isWorkspaceScope && Boolean(groupFilter) && groupFilter !== UNGROUPED_ID;
  const syncButtonLabel = syncing
    ? 'Sincronizando...'
    : isWorkspaceScope
      ? syncSingleSelectedGroup
        ? 'Sincronizar grupo'
        : 'Sincronizar tudo'
      : 'Sincronizar Issues';

  async function handleSync() {
    setSyncing(true);
    setError(null);
    setWarnings([]);
    const isAlive = () => mountedRef.current;
    try {
      const res = isWorkspaceScope
        ? syncSingleSelectedGroup
          ? await api.syncGroupIssues(groupFilter)
          : await api.syncWorkspaceIssues(workspaceId!)
        : await api.syncGroupIssues(groupId!);
      if (!isAlive()) return;
      setWarnings(res.warnings ?? []);
      await loadCached(isAlive);
      if (isWorkspaceScope && (groupFilter || stateFilter !== 'open' || labelFilter || search)) {
        const total = await api.countWorkspaceOpenIssues(workspaceId!).catch(() => null);
        if (isAlive() && total !== null) {
          onCountChanged?.(total);
        }
      }
    } catch (err) {
      if (!isAlive()) return;
      setError(normalizeError(err));
    } finally {
      if (isAlive()) setSyncing(false);
    }
  }

  async function openIssue(url: string) {
    if (!url) return;
    try {
      await api.openExternalURL(url);
    } catch (err) {
      setError(normalizeError(err));
    }
  }

  const content = (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <div className="inline-flex rounded-[var(--radius-md)] border border-border-subtle bg-surface p-0.5 text-[11px]">
            {(['open', 'closed', 'all'] as const).map((st) => (
              <button
                key={st}
                type="button"
                onClick={() => setStateFilter(st)}
                className={`rounded-[var(--radius-sm)] px-2.5 py-1 font-medium transition-colors ${
                  stateFilter === st ? 'bg-accent text-white' : 'text-text-secondary hover:text-text-primary'
                }`}
              >
                {st === 'open' ? 'Abertas' : st === 'closed' ? 'Fechadas' : 'Todas'}
              </button>
            ))}
          </div>

          {isWorkspaceScope && (groups.length > 0 || hasUngrouped) && (
            <div className="relative" ref={groupMenuRef}>
              <button
                type="button"
                onClick={() => {
                  setLabelMenuOpen(false);
                  setGroupMenuOpen((v) => !v);
                }}
                aria-expanded={groupMenuOpen}
                aria-haspopup="listbox"
                aria-label="Filtrar por grupo"
                className="inline-flex h-[30px] max-w-[190px] items-center justify-between gap-2 rounded-[var(--radius-md)] border border-border-subtle bg-surface px-2.5 text-[12px] text-text-secondary transition-colors hover:border-border-strong hover:text-text-primary"
              >
                <span className="truncate">{selectedGroupLabel}</span>
                <ChevronDown size={13} className="shrink-0 text-text-muted" />
              </button>

              {groupMenuOpen && (
                <div
                  role="listbox"
                  className="elevated-panel absolute top-full left-0 mt-1 max-h-60 w-52 overflow-y-auto rounded-[var(--radius-md)] border border-border-strong bg-surface p-1"
                  style={{ zIndex: 'var(--z-dropdown)' }}
                >
                  <button
                    type="button"
                    role="option"
                    aria-selected={groupFilter === ''}
                    onClick={() => {
                      setGroupFilter('');
                      setGroupMenuOpen(false);
                    }}
                    className={`flex w-full items-center justify-between gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[12px] transition-colors ${
                      groupFilter === ''
                        ? 'bg-selected font-medium text-text-primary'
                        : 'text-text-secondary hover:bg-hover hover:text-text-primary'
                    }`}
                  >
                    <span className="truncate">Todos os grupos</span>
                    {groupFilter === '' && <Check size={12} className="shrink-0 text-accent" />}
                  </button>
                  {groups.map((g) => {
                    const selected = groupFilter === g.id;
                    return (
                      <button
                        key={g.id}
                        type="button"
                        role="option"
                        aria-selected={selected}
                        onClick={() => {
                          setGroupFilter(g.id);
                          setGroupMenuOpen(false);
                        }}
                        className={`flex w-full items-center justify-between gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[12px] transition-colors ${
                          selected
                            ? 'bg-selected font-medium text-text-primary'
                            : 'text-text-secondary hover:bg-hover hover:text-text-primary'
                        }`}
                      >
                        <span className="flex min-w-0 items-center gap-2">
                          <span
                            className="h-2 w-2 shrink-0 rounded-full"
                            style={{ backgroundColor: g.color || 'var(--border-strong)' }}
                          />
                          <span className="truncate">{g.name}</span>
                        </span>
                        {selected && <Check size={12} className="shrink-0 text-accent" />}
                      </button>
                    );
                  })}
                  {hasUngrouped && (
                    <button
                      type="button"
                      role="option"
                      aria-selected={groupFilter === UNGROUPED_ID}
                      onClick={() => {
                        setGroupFilter(UNGROUPED_ID);
                        setGroupMenuOpen(false);
                      }}
                      className={`flex w-full items-center justify-between gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[12px] transition-colors ${
                        groupFilter === UNGROUPED_ID
                          ? 'bg-selected font-medium text-text-primary'
                          : 'text-text-secondary hover:bg-hover hover:text-text-primary'
                      }`}
                    >
                      <span className="truncate">Sem Grupo</span>
                      {groupFilter === UNGROUPED_ID && <Check size={12} className="shrink-0 text-accent" />}
                    </button>
                  )}
                </div>
              )}
            </div>
          )}

          {labels.length > 0 && (
            <div className="relative" ref={labelMenuRef}>
              <button
                type="button"
                onClick={() => {
                  setGroupMenuOpen(false);
                  setLabelMenuOpen((v) => !v);
                }}
                aria-expanded={labelMenuOpen}
                aria-haspopup="listbox"
                aria-label="Filtrar por label"
                className="inline-flex h-[30px] max-w-[180px] items-center justify-between gap-2 rounded-[var(--radius-md)] border border-border-subtle bg-surface px-2.5 text-[12px] text-text-secondary transition-colors hover:border-border-strong hover:text-text-primary"
              >
                <span className="truncate">{labelFilter || 'Todas as labels'}</span>
                <ChevronDown size={13} className="shrink-0 text-text-muted" />
              </button>

              {labelMenuOpen && (
                <div
                  role="listbox"
                  className="elevated-panel absolute top-full left-0 mt-1 max-h-60 w-48 overflow-y-auto rounded-[var(--radius-md)] border border-border-strong bg-surface p-1"
                  style={{ zIndex: 'var(--z-dropdown)' }}
                >
                  <button
                    type="button"
                    role="option"
                    aria-selected={labelFilter === ''}
                    onClick={() => {
                      setLabelFilter('');
                      setLabelMenuOpen(false);
                    }}
                    className={`flex w-full items-center justify-between gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[12px] transition-colors ${
                      labelFilter === ''
                        ? 'bg-selected font-medium text-text-primary'
                        : 'text-text-secondary hover:bg-hover hover:text-text-primary'
                    }`}
                  >
                    <span className="truncate">Todas as labels</span>
                    {labelFilter === '' && <Check size={12} className="shrink-0 text-accent" />}
                  </button>
                  {labels.map((lbl) => {
                    const selected = labelFilter === lbl;
                    return (
                      <button
                        key={lbl}
                        type="button"
                        role="option"
                        aria-selected={selected}
                        onClick={() => {
                          setLabelFilter(lbl);
                          setLabelMenuOpen(false);
                        }}
                        className={`flex w-full items-center justify-between gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[12px] transition-colors ${
                          selected
                            ? 'bg-selected font-medium text-text-primary'
                            : 'text-text-secondary hover:bg-hover hover:text-text-primary'
                        }`}
                      >
                        <span className="truncate">{lbl}</span>
                        {selected && <Check size={12} className="shrink-0 text-accent" />}
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          )}

          <div className="relative min-w-[160px] max-w-[240px] flex-1">
            <Search size={13} aria-hidden="true" className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-text-muted" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              aria-label="Buscar issues"
              placeholder={isWorkspaceScope ? '#123, título ou grupo...' : '#123 ou título...'}
              className="h-[30px] w-full rounded-[var(--radius-md)] border border-border-subtle bg-surface pr-2.5 pl-8 text-[12px] text-text-primary placeholder:text-text-muted"
            />
          </div>
        </div>

        <div className="ml-auto flex shrink-0 items-center gap-2.5">
          <span className="text-[11px] text-text-muted">
            Em cache · {formatRelative(lastSyncedAt)}
          </span>
          <button
            type="button"
            disabled={syncing || !patConfigured}
            onClick={() => void handleSync()}
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-3 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:cursor-not-allowed disabled:opacity-50"
          >
            {syncing ? <Loader2 size={13} className="animate-spin" /> : <RefreshCw size={13} />}
            {syncButtonLabel}
          </button>
        </div>
      </div>

      {error && (
        <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text">
          {error} (mantendo dados em cache local)
        </div>
      )}

      {warnings.length > 0 && (
        <div className="rounded-[var(--radius-md)] border border-warning-border bg-warning-bg px-3 py-2 text-[11px] text-warning-text">
          <div className="mb-1 font-semibold">Avisos na sincronização (cache anterior preservado):</div>
          <ul className="list-inside list-disc space-y-0.5">
            {warnings.map((w) => (
              <li key={w}>{w}</li>
            ))}
          </ul>
        </div>
      )}

      {loading && issues.length === 0 ? (
        <div className="py-10 text-center text-[12px] text-text-muted">Carregando cache local...</div>
      ) : issues.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-[var(--radius-lg)] border border-dashed border-border-strong bg-surface/50 px-6 py-12 text-center">
          <AlertCircle size={24} strokeWidth={1.4} className="mb-2 text-text-muted" />
          <h3 className="text-[14px] font-semibold text-text-primary">
            {lastSyncedAt ? 'Nenhuma issue corresponde ao filtro' : 'Nenhuma issue em cache ainda'}
          </h3>
          <p className="mt-1 max-w-md text-[12px] text-text-secondary">
            {patConfigured
              ? lastSyncedAt
                ? 'Tente mudar o filtro de status, grupo, label ou busca.'
                : `Clique em "${syncButtonLabel}" para consultar a API do GitHub e salvar offline.`
              : 'Configure o PAT do GitHub deste workspace para habilitar a sincronização.'}
          </p>
          {!patConfigured && (
            <button
              type="button"
              onClick={onOpenSettings}
              className="mt-4 rounded-[var(--radius-md)] bg-accent px-4 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover"
            >
              Conectar GitHub
            </button>
          )}
        </div>
      ) : (
        <div className="overflow-hidden rounded-[var(--radius-md)] border border-border-subtle bg-surface">
          <div className="divide-y divide-border-subtle">
            {issues.map((issue) => {
              const isOpen = issue.state === 'open';
              return (
                <div
                  key={issue.id}
                  role="button"
                  tabIndex={0}
                  onClick={() => setSelectedIssue(issue)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      setSelectedIssue(issue);
                    }
                  }}
                  className="flex cursor-pointer items-start justify-between gap-3 px-3.5 py-2.5 transition-colors hover:bg-hover"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      {isOpen ? (
                        <AlertCircle size={14} className="shrink-0 text-clean-text" aria-label="Aberta" />
                      ) : (
                        <CheckCircle2 size={14} className="shrink-0 text-text-muted" aria-label="Fechada" />
                      )}
                      <span className="tabular-mono text-[12px] font-medium text-text-muted">#{issue.number}</span>
                      <span className="text-[13px] font-medium text-text-primary">{issue.title}</span>
                    </div>
                    <div className="mt-1 flex flex-wrap items-center gap-1.5 pl-6 text-[11px] text-text-muted">
                      {isWorkspaceScope && (
                        <>
                          {issue.group_id && issue.group_name ? (
                            <button
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation();
                                onOpenGroupIssues?.(issue.group_id!);
                              }}
                              title={`Abrir issues de ${issue.group_name}`}
                              className="inline-flex items-center gap-1.5 font-medium text-text-secondary transition-colors hover:text-accent"
                            >
                              <span
                                className="h-2 w-2 shrink-0 rounded-full"
                                style={{ backgroundColor: issue.group_color || 'var(--border-strong)' }}
                              />
                              <span>{issue.group_name}</span>
                            </button>
                          ) : (
                            <span className="text-text-muted">Sem Grupo</span>
                          )}
                          <span aria-hidden="true">·</span>
                        </>
                      )}
                      <span className="tabular-mono">{issue.repo_name}</span>
                      {issue.labels.map((lbl) => (
                        <span
                          key={lbl}
                          className="rounded-full border border-border-subtle bg-elevated px-2 py-0.5 text-[10px] text-text-secondary"
                        >
                          {lbl}
                        </span>
                      ))}
                      {issue.assignees.length > 0 && (
                        <span>· {issue.assignees.join(', ')}</span>
                      )}
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-2">
                    {issue.comments_count > 0 && (() => {
                      const unreadCount = Math.max(0, issue.comments_count - (issue.seen_comments_count ?? issue.comments_count));
                      const hasUnread = unreadCount > 0;
                      const label = hasUnread
                        ? `${issue.comments_count} comentário${issue.comments_count > 1 ? 's' : ''} (${unreadCount} novo${unreadCount > 1 ? 's' : ''})`
                        : `${issue.comments_count} comentário${issue.comments_count > 1 ? 's' : ''}`;
                      return (
                        <span
                          className={`inline-flex items-center gap-1 tabular-mono text-[11px] ${
                            hasUnread ? 'font-semibold text-info-text' : 'text-text-muted'
                          }`}
                          title={label}
                        >
                          <span aria-hidden="true" className="inline-flex items-center gap-1">
                            <MessageSquare size={12} />
                            <span>{issue.comments_count}</span>
                            {hasUnread && (
                              <span className="rounded-full border border-info-border bg-info-bg px-1.5 py-0.5 text-[10px] leading-none font-semibold text-info-text">
                                +{unreadCount}
                              </span>
                            )}
                          </span>
                          <span className="sr-only">{label}</span>
                        </span>
                      );
                    })()}
                    {stateFilter === 'all' && (
                      <span
                        className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold uppercase ${
                          isOpen
                            ? 'border-clean-border bg-clean-bg text-clean-text'
                            : 'border-border-subtle bg-elevated text-text-muted'
                        }`}
                      >
                        {isOpen ? 'Aberta' : 'Fechada'}
                      </span>
                    )}
                    {issue.html_url && (
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          void openIssue(issue.html_url);
                        }}
                        title="Abrir issue no navegador"
                        className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-elevated hover:text-text-primary"
                        aria-label={`Abrir issue #${issue.number} no navegador`}
                      >
                        <ExternalLink size={13} />
                      </button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {selectedIssue && (
        <IssueDetailDrawer
          issue={selectedIssue}
          patConfigured={patConfigured}
          onOpenSettings={onOpenSettings}
          onLoaded={handleIssueDetailLoaded}
          onClose={() => setSelectedIssue(null)}
        />
      )}
    </div>
  );

  if (!isWorkspaceScope) {
    return content;
  }

  return (
    <main className="flex min-w-0 flex-1 flex-col bg-canvas">
      <div className="flex shrink-0 items-center justify-between gap-4 border-b border-border-subtle px-5 pt-4 pb-3">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <AlertCircle size={17} className="shrink-0 text-accent" />
            <h1 className="truncate text-[18px] font-semibold text-text-primary">Issues do Workspace</h1>
          </div>
          <p className="mt-0.5 text-[12px] text-text-secondary">
            Visão consolidada offline de todos os grupos{hasUngrouped ? ' e repositórios sem grupo' : ''}.
          </p>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">{content}</div>
    </main>
  );
}
