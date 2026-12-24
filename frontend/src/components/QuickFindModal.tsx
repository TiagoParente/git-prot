import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { CloudDownload, FileText, FolderGit2, History, Layers, Lock, Moon, Search, Sun, X } from 'lucide-react';
import { api } from '../api/client';
import type { NoteSearchHit, Repository, SystemGroup, ThemeMode } from '../types';

interface QuickFindModalProps {
  workspaceId: string | null;
  groups: SystemGroup[];
  repos: Repository[];
  theme: ThemeMode;
  onClose: () => void;
  onSelectGroup: (groupId: string) => void;
  onSelectRepo: (repo: Repository) => void;
  onSelectDoc: (hit: NoteSearchHit) => void;
  onOpenScanner: () => void;
  onOpenClone: () => void;
  onOpenAudit: () => void;
  onLockVault: () => void;
  onToggleTheme: () => void;
}

function renderSnippet(snippet: string): ReactNode[] {
  const parts = snippet.split(/(«[^»]*»)/g);
  return parts.map((part, idx) => {
    if (part.startsWith('«') && part.endsWith('»')) {
      return (
        <mark key={idx} className="fts-highlight">
          {part.slice(1, -1)}
        </mark>
      );
    }
    return <span key={idx}>{part}</span>;
  });
}

export function QuickFindModal({
  workspaceId,
  groups,
  repos,
  theme,
  onClose,
  onSelectGroup,
  onSelectRepo,
  onSelectDoc,
  onOpenScanner,
  onOpenClone,
  onOpenAudit,
  onLockVault,
  onToggleTheme,
}: QuickFindModalProps) {
  const [query, setQuery] = useState('');
  const [docHits, setDocHits] = useState<NoteSearchHit[]>([]);
  const q = query.trim().toLowerCase();

  useEffect(() => {
    if (!workspaceId || query.trim().length < 2) {
      setDocHits([]);
      return;
    }
    let alive = true;
    const timer = window.setTimeout(async () => {
      try {
        const hits = await api.searchNotes(workspaceId, query, 10);
        if (alive) setDocHits(hits);
      } catch {
        if (alive) setDocHits([]);
      }
    }, 80);
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [query, workspaceId]);

  const matchedGroups = useMemo(
    () => groups.filter((g) => !q || g.name.toLowerCase().includes(q) || g.description.toLowerCase().includes(q)),
    [groups, q],
  );

  const matchedRepos = useMemo(
    () =>
      repos.filter(
        (r) =>
          !q ||
          r.name.toLowerCase().includes(q) ||
          r.role_label.toLowerCase().includes(q) ||
          (r.current_branch || r.default_branch).toLowerCase().includes(q) ||
          r.tags.some((t) => t.toLowerCase().includes(q)),
      ),
    [repos, q],
  );

  return (
    <div
      className="fixed inset-0 flex items-start justify-center bg-black/55 px-6 pt-[12vh]"
      style={{ zIndex: 'var(--z-modal)' }}
      onClick={onClose}
    >
      <div
        className="elevated-panel w-full max-w-xl overflow-hidden rounded-[var(--radius-lg)] border border-border-strong bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Busca rápida"
      >
        <div className="flex items-center gap-2.5 border-b border-border-subtle px-4 py-3">
          <Search size={15} className="text-text-muted" />
          <input
            type="text"
            autoFocus
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Buscar sistemas, repositórios, docs (FTS5) ou ações..."
            className="flex-1 bg-transparent text-[13px] text-text-primary placeholder:text-text-muted focus:outline-none"
          />
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar busca"
          >
            <X size={14} />
          </button>
        </div>

        <div className="max-h-[55vh] overflow-auto p-2">
          {docHits.length > 0 && (
            <div className="mb-2">
              <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-text-muted">
                Docs (FTS5)
              </div>
              {docHits.map((hit) => (
                <button
                  key={hit.id}
                  type="button"
                  onClick={() => {
                    onSelectDoc(hit);
                    onClose();
                  }}
                  className="flex w-full flex-col gap-0.5 rounded-[var(--radius-md)] px-2.5 py-2 text-left text-[12px] hover:bg-hover"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="flex min-w-0 items-center gap-2 text-text-primary font-medium">
                      <FileText size={14} className="shrink-0 text-accent" />
                      <span className="truncate">{hit.title}</span>
                      <span className="shrink-0 rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[9.5px] text-text-secondary">
                        {hit.doc_type}
                      </span>
                    </span>
                    <span className="shrink-0 text-[10.5px] text-text-muted">{hit.group_name}</span>
                  </div>
                  {hit.snippet && (
                    <span className="line-clamp-2 pl-6 text-[11px] text-text-secondary">
                      {renderSnippet(hit.snippet)}
                    </span>
                  )}
                </button>
              ))}
            </div>
          )}

          {matchedGroups.length > 0 && (
            <div className="mb-2">
              <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-text-muted">
                Sistemas
              </div>
              {matchedGroups.map((g) => (
                <button
                  key={g.id}
                  type="button"
                  onClick={() => {
                    onSelectGroup(g.id);
                    onClose();
                  }}
                  className="flex w-full items-center justify-between rounded-[var(--radius-md)] px-2.5 py-2 text-left text-[12px] hover:bg-hover"
                >
                  <span className="flex items-center gap-2 text-text-primary">
                    <Layers size={14} className="text-accent" />
                    {g.name}
                  </span>
                  <span className="tabular-mono text-[11px] text-text-muted">{g.repo_count} repos</span>
                </button>
              ))}
            </div>
          )}

          {matchedRepos.length > 0 && (
            <div className="mb-2">
              <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-text-muted">
                Repositórios
              </div>
              {matchedRepos.slice(0, 12).map((r) => (
                <button
                  key={r.id}
                  type="button"
                  onClick={() => {
                    onSelectRepo(r);
                    onClose();
                  }}
                  className="flex w-full items-center justify-between rounded-[var(--radius-md)] px-2.5 py-2 text-left text-[12px] hover:bg-hover"
                >
                  <span className="flex items-center gap-2 text-text-primary">
                    <FolderGit2 size={14} className="text-text-secondary" />
                    {r.name}
                    {r.role_label && (
                      <span className="rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[10px] text-text-secondary">
                        {r.role_label}
                      </span>
                    )}
                  </span>
                  <span className="tabular-mono text-[11px] text-text-muted">{r.default_branch || '—'}</span>
                </button>
              ))}
            </div>
          )}

          <div className="border-t border-border-subtle pt-2">
            <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-text-muted">
              Ações rápidas
            </div>
            <button
              type="button"
              onClick={() => {
                onClose();
                onOpenScanner();
              }}
              className="flex w-full items-center gap-2 rounded-[var(--radius-md)] px-2.5 py-2 text-left text-[12px] text-text-primary hover:bg-hover"
            >
              <FolderGit2 size={14} className="text-accent" />
              Escanear pasta de repositórios
            </button>
            <button
              type="button"
              onClick={() => {
                onClose();
                onOpenClone();
              }}
              className="flex w-full items-center gap-2 rounded-[var(--radius-md)] px-2.5 py-2 text-left text-[12px] text-text-primary hover:bg-hover"
            >
              <CloudDownload size={14} className="text-accent" />
              Clonar do GitHub
            </button>
            <button
              type="button"
              onClick={() => {
                onClose();
                onOpenAudit();
              }}
              className="flex w-full items-center gap-2 rounded-[var(--radius-md)] px-2.5 py-2 text-left text-[12px] text-text-primary hover:bg-hover"
            >
              <History size={14} className="text-info-text" />
              Ver trilha de auditoria local
            </button>
            <button
              type="button"
              onClick={() => {
                onToggleTheme();
                onClose();
              }}
              className="flex w-full items-center gap-2 rounded-[var(--radius-md)] px-2.5 py-2 text-left text-[12px] text-text-primary hover:bg-hover"
            >
              {theme === 'dark' ? <Sun size={14} /> : <Moon size={14} />}
              Alternar para tema {theme === 'dark' ? 'claro' : 'escuro'}
            </button>
            <button
              type="button"
              onClick={() => {
                onClose();
                onLockVault();
              }}
              className="flex w-full items-center gap-2 rounded-[var(--radius-md)] px-2.5 py-2 text-left text-[12px] text-text-primary hover:bg-hover"
            >
              <Lock size={14} className="text-warning-text" />
              Bloquear cofre agora (Ctrl+L)
            </button>
          </div>
        </div>

        <footer className="border-t border-border-subtle bg-sidebar px-4 py-2 text-[11px] text-text-muted">
          Busca full-text (FTS5) ativa nos documentos Markdown deste workspace.
        </footer>
      </div>
    </div>
  );
}
