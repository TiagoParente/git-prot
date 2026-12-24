import { useCallback, useEffect, useRef, useState } from 'react';
import { Loader2, RefreshCw, X } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { PendingFile, PendingFilesResult } from '../types';

interface PendingFilesListProps {
  repoId: string;
  refreshToken?: string | null;
  onCountLoaded?: (repoId: string, total: number) => void;
  onClose?: () => void;
}

const STATUS_META: Record<string, { label: string; className: string }> = {
  modified: {
    label: 'Modificado',
    className: 'border-warning-border bg-warning-bg text-warning-text',
  },
  added: {
    label: 'Adicionado',
    className: 'border-clean-border bg-clean-bg text-clean-text',
  },
  deleted: {
    label: 'Removido',
    className: 'border-danger-border bg-danger-bg text-danger-text',
  },
  renamed: {
    label: 'Renomeado',
    className: 'border-info-border bg-info-bg text-info-text',
  },
  copied: {
    label: 'Copiado',
    className: 'border-info-border bg-info-bg text-info-text',
  },
  conflicted: {
    label: 'Conflito',
    className: 'border-danger-border bg-danger-bg text-danger-text',
  },
  untracked: {
    label: 'Não rastreado',
    className: 'border-border-subtle bg-elevated text-text-secondary',
  },
};

function getStatusMeta(file: PendingFile) {
  return STATUS_META[file.status] ?? STATUS_META.modified;
}

export function PendingFilesList({ repoId, refreshToken, onCountLoaded, onClose }: PendingFilesListProps) {
  const [result, setResult] = useState<PendingFilesResult | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const mountedRef = useRef(true);
  const requestIdRef = useRef(0);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const fetchPending = useCallback(
    async (isManualRefresh: boolean) => {
      const reqId = ++requestIdRef.current;
      if (isManualRefresh) {
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      setError(null);
      try {
        const res = await api.listRepoPendingFiles(repoId);
        if (!mountedRef.current || reqId !== requestIdRef.current) return;
        setResult(res);
        onCountLoaded?.(repoId, res.total);
      } catch (err) {
        if (!mountedRef.current || reqId !== requestIdRef.current) return;
        setError(normalizeError(err));
      } finally {
        if (mountedRef.current && reqId === requestIdRef.current) {
          setLoading(false);
          setRefreshing(false);
        }
      }
    },
    [onCountLoaded, repoId],
  );

  useEffect(() => {
    void fetchPending(false);
  }, [fetchPending, refreshToken]);

  function handleRefresh() {
    void fetchPending(true);
  }

  if (loading && !result) {
    return (
      <div className="flex items-center gap-2 border-t border-border-subtle bg-canvas/70 px-4 py-3 text-[12px] text-text-muted">
        <Loader2 size={13} className="animate-spin" />
        Carregando arquivos pendentes...
      </div>
    );
  }

  const busy = loading || refreshing;

  if (error) {
    return (
      <div className="flex items-center justify-between gap-2 border-t border-border-subtle bg-canvas/70 px-4 py-2.5 text-[12px] text-danger-text">
        <span className="truncate" title={error}>
          {error}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          <button
            type="button"
            disabled={busy}
            onClick={() => handleRefresh()}
            className="inline-flex shrink-0 items-center gap-1 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2 py-0.5 text-[10px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary disabled:opacity-50"
          >
            <RefreshCw size={10} className={busy ? 'animate-spin' : ''} />
            Atualizar
          </button>
          {onClose && (
            <button
              type="button"
              onClick={onClose}
              title="Fechar lista"
              aria-label="Fechar lista de arquivos pendentes"
              className="rounded-[var(--radius-sm)] p-0.5 text-text-muted hover:bg-elevated hover:text-text-primary"
            >
              <X size={12} />
            </button>
          )}
        </div>
      </div>
    );
  }

  const files = result?.files ?? [];
  const total = result?.total ?? 0;

  return (
    <div className="border-t border-border-subtle bg-canvas/70">
      <div className="flex items-center justify-between gap-2 border-b border-border-subtle/70 px-4 py-1.5 text-[11px] text-text-muted">
        <span>
          {total === 0
            ? 'Nenhuma alteração pendente'
            : `${total} arquivo${total > 1 ? 's' : ''} pendente${total > 1 ? 's' : ''}`}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          <button
            type="button"
            disabled={busy}
            onClick={() => handleRefresh()}
            className="inline-flex shrink-0 items-center gap-1 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2 py-0.5 text-[10px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary disabled:opacity-50"
          >
            <RefreshCw size={10} className={busy ? 'animate-spin' : ''} />
            Atualizar
          </button>
          {onClose && (
            <button
              type="button"
              onClick={onClose}
              title="Fechar lista"
              aria-label="Fechar lista de arquivos pendentes"
              className="rounded-[var(--radius-sm)] p-0.5 text-text-muted hover:bg-elevated hover:text-text-primary"
            >
              <X size={12} />
            </button>
          )}
        </div>
      </div>

      {files.length > 0 && (
        <div className="max-h-56 divide-y divide-border-subtle/70 overflow-y-auto">
          {files.map((file) => {
            const meta = getStatusMeta(file);
            const displayPath = file.original_path ? `${file.original_path} → ${file.path}` : file.path;
            const key = `${file.code}:${file.original_path ?? ''}:${file.path}`;
            return (
              <div key={key} className="flex items-center justify-between gap-2 px-4 py-1.5 text-[12px]">
                <div className="flex min-w-0 flex-1 items-center gap-2">
                  <span
                    title={meta.label}
                    className={`tabular-mono inline-flex w-5 shrink-0 items-center justify-center rounded-[var(--radius-sm)] border py-0.5 text-[10px] font-semibold leading-none ${meta.className}`}
                  >
                    {file.code}
                  </span>
                  <span className="tabular-mono truncate text-[11px] text-text-primary" title={displayPath}>
                    {displayPath}
                  </span>
                </div>
                {file.status === 'conflicted' ? (
                  <span className="shrink-0 text-[10px] font-medium text-danger-text">conflito</span>
                ) : file.staged ? (
                  <span className="shrink-0 text-[10px] text-text-muted">
                    {file.unstaged ? 'staged + local' : 'staged'}
                  </span>
                ) : null}
              </div>
            );
          })}
        </div>
      )}

      {result?.truncated && (
        <div className="border-t border-border-subtle/70 px-4 py-1.5 text-[10px] text-text-muted">
          Mostrando {files.length} de {total} alterações.
        </div>
      )}
    </div>
  );
}
