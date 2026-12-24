import { useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  ExternalLink,
  Loader2,
  MessageSquare,
  RefreshCw,
  X,
} from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { CachedIssue, IssueDetail } from '../types';
import { MarkdownPreview } from './MarkdownPreview';

interface IssueDetailDrawerProps {
  issue: CachedIssue;
  patConfigured: boolean;
  onOpenSettings: () => void;
  onLoaded?: (repoId: string, issueNumber: number, commentsCount: number) => void;
  onClose: () => void;
}

function formatDateTime(iso: string): string {
  if (!iso) return '';
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) return iso;
  return dt.toLocaleDateString('pt-BR', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function IssueDetailDrawer({
  issue,
  patConfigured,
  onOpenSettings,
  onLoaded,
  onClose,
}: IssueDetailDrawerProps) {
  const [detail, setDetail] = useState<IssueDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const loadDetail = useCallback(async () => {
    if (!patConfigured) {
      setDetail(null);
      setError(null);
      setLoading(false);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const res = await api.getIssueDetail(issue.repo_id, issue.number);
      if (!mountedRef.current) return;
      setDetail(res);
      onLoaded?.(issue.repo_id, issue.number, res.comments.length);
    } catch (err) {
      if (!mountedRef.current) return;
      setError(normalizeError(err));
    } finally {
      if (mountedRef.current) setLoading(false);
    }
  }, [issue.number, issue.repo_id, onLoaded, patConfigured]);

  useEffect(() => {
    setDetail(null);
    void loadDetail();
  }, [loadDetail]);

  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.stopPropagation();
        onClose();
      }
    }
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [onClose]);

  const activeState = detail?.state ?? issue.state;
  const isOpen = activeState === 'open';
  const activeTitle = detail?.title ?? issue.title;
  const activeLabels = detail?.labels ?? issue.labels;
  const activeAssignees = detail?.assignees ?? issue.assignees;
  const externalURL = detail?.html_url || issue.html_url;

  async function handleOpenExternal(url: string) {
    if (!url) return;
    try {
      await api.openExternalURL(url);
    } catch (err) {
      setError(normalizeError(err));
    }
  }

  return (
    <div
      className="fixed inset-0 flex justify-end bg-black/50"
      style={{ zIndex: 'var(--z-modal)' }}
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
      role="dialog"
      aria-modal="true"
      aria-label={`Detalhes da issue #${issue.number}`}
    >
      <aside className="elevated-panel flex h-full w-full max-w-2xl flex-col border-l border-border-strong bg-canvas shadow-2xl">
        <header className="flex shrink-0 items-start justify-between gap-3 border-b border-border-subtle bg-sidebar px-5 py-4">
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2 text-[11px] text-text-muted">
              <span className="tabular-mono font-medium">{issue.repo_name}</span>
              <span aria-hidden="true">·</span>
              <span className="tabular-mono font-medium">#{issue.number}</span>
              <span
                className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-semibold uppercase ${
                  isOpen
                    ? 'border-clean-border bg-clean-bg text-clean-text'
                    : 'border-border-subtle bg-elevated text-text-muted'
                }`}
              >
                {isOpen ? <AlertCircle size={10} /> : <CheckCircle2 size={10} />}
                {isOpen ? 'Aberta' : 'Fechada'}
              </span>
            </div>
            <h2 className="mt-1.5 text-[16px] font-semibold leading-snug text-text-primary">{activeTitle}</h2>
            {(activeLabels.length > 0 || activeAssignees.length > 0 || detail?.author) && (
              <div className="mt-2 flex flex-wrap items-center gap-1.5 text-[11px] text-text-muted">
                {detail?.author && (
                  <span>
                    por <strong className="font-medium text-text-secondary">{detail.author}</strong>
                    {detail.created_at ? ` · ${formatDateTime(detail.created_at)}` : ''}
                  </span>
                )}
                {activeAssignees.length > 0 && (
                  <span>· resp.: {activeAssignees.join(', ')}</span>
                )}
                {activeLabels.map((lbl) => (
                  <span
                    key={lbl}
                    className="rounded-full border border-border-subtle bg-elevated px-2 py-0.5 text-[10px] text-text-secondary"
                  >
                    {lbl}
                  </span>
                ))}
              </div>
            )}
          </div>

          <div className="flex shrink-0 items-center gap-1">
            {patConfigured && (
              <button
                type="button"
                onClick={() => void loadDetail()}
                disabled={loading}
                title="Recarregar do GitHub"
                aria-label="Recarregar detalhes da issue"
                className="rounded-[var(--radius-sm)] p-1.5 text-text-muted transition-colors hover:bg-hover hover:text-text-primary disabled:opacity-50"
              >
                {loading ? <Loader2 size={15} className="animate-spin" /> : <RefreshCw size={15} />}
              </button>
            )}
            {externalURL && (
              <button
                type="button"
                onClick={() => void handleOpenExternal(externalURL)}
                title="Abrir no GitHub"
                aria-label="Abrir issue no GitHub"
                className="rounded-[var(--radius-sm)] p-1.5 text-text-muted transition-colors hover:bg-hover hover:text-text-primary"
              >
                <ExternalLink size={15} />
              </button>
            )}
            <button
              type="button"
              onClick={onClose}
              title="Fechar (Esc)"
              aria-label="Fechar detalhes da issue"
              className="rounded-[var(--radius-sm)] p-1.5 text-text-muted transition-colors hover:bg-hover hover:text-text-primary"
            >
              <X size={16} />
            </button>
          </div>
        </header>

        <div className="min-h-0 flex-1 space-y-5 overflow-y-auto px-5 py-4">
          {!patConfigured ? (
            <div className="flex flex-col items-center justify-center rounded-[var(--radius-md)] border border-dashed border-border-strong bg-surface/50 px-6 py-10 text-center">
              <AlertCircle size={22} className="mb-2 text-text-muted" />
              <p className="text-[13px] font-medium text-text-primary">GitHub não conectado</p>
              <p className="mt-1 max-w-sm text-[12px] text-text-secondary">
                Configure o PAT do workspace para carregar a descrição e os comentários desta issue.
              </p>
              <button
                type="button"
                onClick={onOpenSettings}
                className="mt-4 rounded-[var(--radius-md)] bg-accent px-4 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover"
              >
                Conectar GitHub
              </button>
            </div>
          ) : loading && !detail ? (
            <div className="flex items-center justify-center gap-2 py-16 text-[12px] text-text-muted">
              <Loader2 size={15} className="animate-spin" />
              Carregando descrição e comentários...
            </div>
          ) : error && !detail ? (
            <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-4 py-3 text-[12px] text-danger-text">
              <p>{error}</p>
              <button
                type="button"
                onClick={() => void loadDetail()}
                className="mt-2.5 rounded-[var(--radius-sm)] border border-danger-border bg-surface px-3 py-1 text-[11px] font-medium text-text-primary hover:bg-hover"
              >
                Tentar novamente
              </button>
            </div>
          ) : detail ? (
            <>
              {error && (
                <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text">
                  {error}
                </div>
              )}

              <section className="rounded-[var(--radius-md)] border border-border-subtle bg-surface px-4 py-3.5">
                {detail.body.trim() ? (
                  <MarkdownPreview content={detail.body} />
                ) : (
                  <p className="text-[12px] italic text-text-muted">Sem descrição.</p>
                )}
              </section>

              <section className="space-y-3">
                <div className="flex items-center gap-1.5 text-[12px] font-semibold text-text-secondary">
                  <MessageSquare size={14} className="text-text-muted" />
                  <span>
                    Comentários ({detail.comments.length})
                  </span>
                </div>

                {detail.comments.length === 0 ? (
                  <p className="rounded-[var(--radius-md)] border border-dashed border-border-subtle px-4 py-6 text-center text-[12px] text-text-muted">
                    Nenhum comentário nesta issue.
                  </p>
                ) : (
                  <div className="space-y-3">
                    {detail.comments.map((cm) => (
                      <article
                        key={cm.id}
                        className="overflow-hidden rounded-[var(--radius-md)] border border-border-subtle bg-surface"
                      >
                        <div className="flex items-center justify-between gap-2 border-b border-border-subtle bg-elevated/60 px-3.5 py-2 text-[11px] text-text-muted">
                          <div className="min-w-0 truncate">
                            <span className="font-semibold text-text-primary">{cm.author || 'usuário'}</span>
                            {cm.created_at && <span className="ml-2">{formatDateTime(cm.created_at)}</span>}
                          </div>
                          {cm.html_url && (
                            <button
                              type="button"
                              onClick={() => void handleOpenExternal(cm.html_url)}
                              title="Abrir comentário no GitHub"
                              aria-label="Abrir comentário no GitHub"
                              className="shrink-0 rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
                            >
                              <ExternalLink size={12} />
                            </button>
                          )}
                        </div>
                        <div className="px-4 py-3">
                          {cm.body.trim() ? (
                            <MarkdownPreview content={cm.body} />
                          ) : (
                            <p className="text-[12px] italic text-text-muted">(comentário vazio)</p>
                          )}
                        </div>
                      </article>
                    ))}
                  </div>
                )}
              </section>
            </>
          ) : null}
        </div>
      </aside>
    </div>
  );
}
