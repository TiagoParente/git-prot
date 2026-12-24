import { useMemo, useState, type FormEvent } from 'react';
import { Check, Loader2, Sparkles, TerminalSquare, X } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { AICLITool, Repository, SystemGroup } from '../types';

const FALLBACK_TOOLS: AICLITool[] = [
  { id: 'claude', label: 'Claude Code', binary: 'claude', available: false },
  { id: 'agy', label: 'Antigravity CLI', binary: 'agy', available: false },
  { id: 'codex', label: 'Codex', binary: 'codex', available: false },
];

const MAX_EXTRA_REPOS = 20;

interface AICLIModalProps {
  groupRepos: Repository[];
  allRepos: Repository[];
  groups: SystemGroup[];
  activeGroupName: string;
  initialRepoIds: string[];
  defaultCLI: string;
  detectedTools: AICLITool[];
  onClose: () => void;
  onLaunched: (cliID: string, cliLabel: string, totalRepos: number) => void;
}

export function AICLIModal({
  groupRepos,
  allRepos,
  groups,
  activeGroupName,
  initialRepoIds,
  defaultCLI,
  detectedTools,
  onClose,
  onLaunched,
}: AICLIModalProps) {
  const tools = detectedTools.length > 0 ? detectedTools : FALLBACK_TOOLS;

  const initialToolId = useMemo(() => {
    const preferred = tools.find((t) => t.id === defaultCLI && t.available);
    if (preferred) return preferred.id;
    const firstAvailable = tools.find((t) => t.available);
    return firstAvailable?.id ?? tools[0]?.id ?? 'claude';
  }, [defaultCLI, tools]);

  const [selectedCLI, setSelectedCLI] = useState<string>(initialToolId);
  const [showOtherGroups, setShowOtherGroups] = useState(false);

  const sanitizedInitialIds = useMemo(() => {
    const validIds = new Set(allRepos.map((r) => r.id));
    const seen = new Set<string>();
    const out: string[] = [];
    for (const id of initialRepoIds) {
      if (validIds.has(id) && !seen.has(id)) {
        seen.add(id);
        out.push(id);
      }
    }
    return out;
  }, [allRepos, initialRepoIds]);

  const [selectedIds, setSelectedIds] = useState<string[]>(sanitizedInitialIds);
  const [primaryId, setPrimaryId] = useState<string | null>(sanitizedInitialIds[0] ?? null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const groupNameById = useMemo(() => {
    const map = new Map<string, string>();
    for (const g of groups) map.set(g.id, g.name);
    return map;
  }, [groups]);

  const groupRepoIdSet = useMemo(() => new Set(groupRepos.map((r) => r.id)), [groupRepos]);

  const otherRepos = useMemo(
    () => allRepos.filter((r) => !groupRepoIdSet.has(r.id)),
    [allRepos, groupRepoIdSet],
  );

  const selectedSet = useMemo(() => new Set(selectedIds), [selectedIds]);
  const visibleRepos = useMemo(
    () =>
      showOtherGroups
        ? allRepos
        : allRepos.filter((r) => groupRepoIdSet.has(r.id) || selectedSet.has(r.id)),
    [allRepos, groupRepoIdSet, selectedSet, showOtherGroups],
  );
  const selectedTool = tools.find((t) => t.id === selectedCLI) ?? null;
  const repoById = useMemo(() => new Map(allRepos.map((r) => [r.id, r])), [allRepos]);

  const primaryRepo = primaryId ? repoById.get(primaryId) ?? null : null;
  const extraRepos = useMemo(
    () =>
      selectedIds
        .filter((id) => id !== primaryId)
        .map((id) => repoById.get(id))
        .filter((r): r is Repository => Boolean(r)),
    [primaryId, repoById, selectedIds],
  );

  const commandPreview = useMemo(() => {
    if (!selectedTool || !primaryRepo) return '';
    const parts = [selectedTool.binary];
    if (selectedTool.id === 'codex') {
      parts.push('-C', primaryRepo.name);
    }
    for (const extra of extraRepos) {
      parts.push('--add-dir', extra.name);
    }
    return parts.join(' ');
  }, [extraRepos, primaryRepo, selectedTool]);

  function toggleRepo(repoId: string) {
    setError(null);
    if (selectedSet.has(repoId)) {
      const next = selectedIds.filter((id) => id !== repoId);
      setSelectedIds(next);
      if (primaryId === repoId) {
        setPrimaryId(next[0] ?? null);
      }
      return;
    }
    if (selectedIds.length >= MAX_EXTRA_REPOS + 1) {
      setError(`Limite máximo de ${MAX_EXTRA_REPOS + 1} repositórios por sessão.`);
      return;
    }
    const next = [...selectedIds, repoId];
    setSelectedIds(next);
    if (!primaryId) {
      setPrimaryId(repoId);
    }
  }

  function handleSelectAllVisible() {
    setError(null);
    const capped = visibleRepos.slice(0, MAX_EXTRA_REPOS + 1).map((r) => r.id);
    if (visibleRepos.length > MAX_EXTRA_REPOS + 1) {
      setError(`Selecionados os primeiros ${MAX_EXTRA_REPOS + 1} repositórios (limite da sessão).`);
    }
    setSelectedIds(capped);
    setPrimaryId((cur) => (cur && capped.includes(cur) ? cur : capped[0] ?? null));
  }

  function handleClearSelection() {
    setError(null);
    setSelectedIds([]);
    setPrimaryId(null);
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (busy || !selectedTool?.available || !primaryRepo) return;
    setBusy(true);
    setError(null);
    try {
      const extraIds = extraRepos.map((r) => r.id);
      const label = await api.openInAICLI(selectedTool.id, primaryRepo.id, extraIds);
      onLaunched(selectedTool.id, label, 1 + extraIds.length);
    } catch (err) {
      setError(normalizeError(err));
      setBusy(false);
    }
  }

  const anyAvailable = tools.some((t) => t.available);
  const canLaunch = !busy && Boolean(selectedTool?.available) && Boolean(primaryRepo);

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 p-6"
      style={{ zIndex: 'var(--z-modal)' }}
      onClick={onClose}
    >
      <form
        onSubmit={(e) => void handleSubmit(e)}
        className="elevated-panel flex max-h-[86vh] w-full max-w-lg flex-col overflow-hidden rounded-[var(--radius-lg)] border border-border-strong bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Abrir no CLI de IA"
      >
        <div className="flex items-center justify-between border-b border-border-subtle px-5 py-3.5">
          <div className="flex items-center gap-2">
            <Sparkles size={16} className="text-accent" />
            <h2 className="text-[14.5px] font-semibold text-text-primary">Abrir no CLI de IA</h2>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar"
          >
            <X size={15} />
          </button>
        </div>

        <div className="flex-1 space-y-4 overflow-y-auto px-5 py-4 text-[12px]">
          {error && (
            <div className="rounded-[var(--radius-sm)] border border-danger-border bg-danger-bg px-3 py-2 text-[11.5px] text-danger-text">
              {error}
            </div>
          )}

          {/* CLI selector */}
          <div>
            <div className="mb-1.5 text-[11px] font-semibold uppercase tracking-wide text-text-muted">
              CLI
            </div>
            <div className="grid grid-cols-3 gap-2">
              {tools.map((tool) => {
                const active = selectedCLI === tool.id && tool.available;
                return (
                  <button
                    key={tool.id}
                    type="button"
                    disabled={!tool.available}
                    onClick={() => setSelectedCLI(tool.id)}
                    title={
                      tool.available
                        ? `${tool.label} (${tool.binary})`
                        : `"${tool.binary}" não encontrado no PATH`
                    }
                    className={`flex flex-col items-start rounded-[var(--radius-md)] border px-3 py-2 text-left transition-colors ${
                      active
                        ? 'border-border-selected bg-selected text-text-primary'
                        : tool.available
                          ? 'border-border-subtle bg-canvas text-text-secondary hover:bg-hover hover:text-text-primary'
                          : 'cursor-not-allowed border-border-subtle bg-canvas/50 text-text-muted opacity-55'
                    }`}
                  >
                    <span className="truncate text-[12px] font-semibold">{tool.label}</span>
                    <span className="tabular-mono mt-0.5 text-[10px] text-text-muted">
                      {tool.available ? tool.binary : `${tool.binary} · ausente`}
                    </span>
                  </button>
                );
              })}
            </div>
            {!anyAvailable && (
              <div className="mt-2 text-[11px] text-warning-text">
                Nenhum CLI (claude, agy ou codex) foi encontrado no PATH.
              </div>
            )}
          </div>

          {/* Repositories checklist */}
          <div>
            <div className="mb-1.5 flex items-center justify-between gap-2">
              <div className="text-[11px] font-semibold uppercase tracking-wide text-text-muted">
                Projetos ({selectedIds.length})
              </div>
              <div className="flex items-center gap-2 text-[11px]">
                {visibleRepos.length > 1 && (
                  <>
                    <button
                      type="button"
                      onClick={handleSelectAllVisible}
                      className="text-text-secondary hover:text-text-primary"
                    >
                      Todos
                    </button>
                    <span className="text-border-strong">·</span>
                    <button
                      type="button"
                      onClick={handleClearSelection}
                      className="text-text-secondary hover:text-text-primary"
                    >
                      Nenhum
                    </button>
                  </>
                )}
                {otherRepos.length > 0 && (
                  <>
                    {visibleRepos.length > 1 && <span className="text-border-strong">·</span>}
                    <button
                      type="button"
                      onClick={() => setShowOtherGroups((v) => !v)}
                      className="text-accent hover:text-accent-hover"
                    >
                      {showOtherGroups ? `Só ${activeGroupName}` : 'Outros grupos'}
                    </button>
                  </>
                )}
              </div>
            </div>

            {visibleRepos.length === 0 ? (
              <div className="rounded-[var(--radius-md)] border border-dashed border-border-strong px-3 py-5 text-center text-[11.5px] text-text-muted">
                Nenhum repositório disponível nesta visualização.
              </div>
            ) : (
              <div className="max-h-56 divide-y divide-border-subtle overflow-y-auto rounded-[var(--radius-md)] border border-border-subtle bg-canvas">
                {visibleRepos.map((repo) => {
                  const checked = selectedSet.has(repo.id);
                  const isPrimary = primaryId === repo.id;
                  const repoGroupName = repo.group_id ? groupNameById.get(repo.group_id) : 'Sem grupo';
                  return (
                    <div
                      key={repo.id}
                      className={`flex items-center justify-between gap-2 px-3 py-2 transition-colors ${
                        checked ? 'bg-selected/50' : 'hover:bg-hover'
                      }`}
                    >
                      <button
                        type="button"
                        onClick={() => toggleRepo(repo.id)}
                        className="flex min-w-0 flex-1 items-center gap-2.5 text-left"
                      >
                        <span
                          className={`flex h-4 w-4 shrink-0 items-center justify-center rounded-[var(--radius-sm)] border ${
                            checked
                              ? 'border-accent bg-accent text-white'
                              : 'border-border-strong bg-surface'
                          }`}
                        >
                          {checked && <Check size={11} strokeWidth={3} />}
                        </span>
                        <div className="min-w-0 flex-1">
                          <div className="flex min-w-0 items-center gap-1.5">
                            <span className="truncate font-medium text-text-primary" title={repo.local_path}>
                              {repo.name}
                            </span>
                            {(showOtherGroups || !groupRepoIdSet.has(repo.id)) && repoGroupName && (
                              <span className="max-w-[110px] shrink-0 truncate rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[9.5px] text-text-muted">
                                {repoGroupName}
                              </span>
                            )}
                          </div>
                        </div>
                      </button>

                      {checked && (
                        <button
                          type="button"
                          onClick={() => setPrimaryId(repo.id)}
                          title={
                            isPrimary
                              ? 'Diretório principal da sessão (cwd)'
                              : 'Definir como diretório principal (cwd)'
                          }
                          className={`shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-semibold transition-colors ${
                            isPrimary
                              ? 'border-border-selected bg-accent-subtle text-text-primary'
                              : 'border-border-subtle bg-surface text-text-muted hover:border-border-strong hover:text-text-primary'
                          }`}
                        >
                          {isPrimary ? 'Principal' : '--add-dir'}
                        </button>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* Command preview */}
          {commandPreview && (
            <div className="flex items-center gap-2 rounded-[var(--radius-md)] border border-border-subtle bg-canvas px-3 py-2">
              <TerminalSquare size={13} className="shrink-0 text-text-muted" />
              <code className="tabular-mono truncate text-[11px] text-text-secondary" title={commandPreview}>
                {commandPreview}
              </code>
            </div>
          )}
        </div>

        <div className="flex items-center justify-end gap-2 border-t border-border-subtle bg-sidebar/50 px-5 py-3">
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-md)] border border-border-subtle bg-elevated px-3 py-1.5 text-[12px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary"
          >
            Cancelar
          </button>
          <button
            type="submit"
            disabled={!canLaunch}
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:cursor-not-allowed disabled:opacity-45"
          >
            {busy ? <Loader2 size={13} className="animate-spin" /> : <Sparkles size={13} />}
            Abrir {selectedTool?.label ?? 'CLI'}
          </button>
        </div>
      </form>
    </div>
  );
}
