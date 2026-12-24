import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ArrowUp, ChevronRight, Folder, FolderOpen, Loader2, X } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { DirEntry } from '../types';

interface FolderPickerModalProps {
  initialPath: string;
  onSelect: (path: string) => void;
  onClose: () => void;
}

interface BreadcrumbPart {
  label: string;
  path: string;
}

export function getParentDir(rawPath: string): string {
  const trimmed = rawPath.trim();
  if (!trimmed.startsWith('/')) return '';
  const stack: string[] = [];
  for (const part of trimmed.split('/')) {
    if (!part || part === '.') continue;
    if (part === '..') {
      stack.pop();
      continue;
    }
    stack.push(part);
  }
  if (stack.length === 0) return '/';
  stack.pop();
  return stack.length === 0 ? '/' : '/' + stack.join('/');
}

function buildBreadcrumbs(absPath: string): BreadcrumbPart[] {
  if (!absPath) return [];
  const clean = absPath.replace(/\/+$/, '') || '/';
  if (clean === '/') return [{ label: '/', path: '/' }];
  const segments = clean.split('/').filter(Boolean);
  const crumbs: BreadcrumbPart[] = [{ label: '/', path: '/' }];
  let acc = '';
  for (const seg of segments) {
    acc += '/' + seg;
    crumbs.push({ label: seg, path: acc });
  }
  return crumbs;
}

export function FolderPickerModal({ initialPath, onSelect, onClose }: FolderPickerModalProps) {
  const [current, setCurrent] = useState('');
  const [parent, setParent] = useState('');
  const [dirs, setDirs] = useState<DirEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const reqRef = useRef(0);

  const navigate = useCallback(async (targetPath: string, fallbackHomeOnError = false) => {
    const reqId = ++reqRef.current;
    setLoading(true);
    setError(null);
    setNotice(null);
    try {
      const res = await api.listDirectories(targetPath);
      if (reqId !== reqRef.current) return;
      setCurrent(res.current);
      setParent(res.parent);
      setDirs(res.dirs);
    } catch (err) {
      if (reqId !== reqRef.current) return;
      if (fallbackHomeOnError && targetPath.trim() !== '') {
        try {
          const homeRes = await api.listDirectories('');
          if (reqId !== reqRef.current) return;
          setCurrent(homeRes.current);
          setParent(homeRes.parent);
          setDirs(homeRes.dirs);
          setNotice(`Pasta anterior inacessível — abrindo ${homeRes.current}.`);
          return;
        } catch {
          // Fall through to showing the original error.
        }
      }
      setError(normalizeError(err));
    } finally {
      if (reqId === reqRef.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void navigate(initialPath || '', true);
  }, [initialPath, navigate]);

  // Capture Escape so only the folder picker closes, keeping the parent modal open.
  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation();
        onClose();
      }
    }
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [onClose]);

  const crumbs = useMemo(() => buildBreadcrumbs(current), [current]);
  const currentName = useMemo(() => {
    if (!current || current === '/') return '/';
    const parts = current.split('/').filter(Boolean);
    return parts[parts.length - 1] || current;
  }, [current]);

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 p-6"
      style={{ zIndex: 'calc(var(--z-modal) + 10)' }}
      role="dialog"
      aria-modal="true"
      aria-labelledby="folder-picker-title"
      onClick={(e) => {
        e.stopPropagation();
        onClose();
      }}
    >
      <div
        className="elevated-panel flex max-h-[72vh] w-full max-w-lg flex-col overflow-hidden rounded-[var(--radius-lg)] border border-border-strong bg-surface"
        onClick={(e) => e.stopPropagation()}
      >
        <header className="flex items-center justify-between gap-2 border-b border-border-subtle px-4 py-2.5">
          <div className="flex items-center gap-2">
            <FolderOpen size={15} className="text-accent" />
            <h3 id="folder-picker-title" className="text-[13.5px] font-semibold text-text-primary">
              Selecionar pasta
            </h3>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar seletor de pasta"
          >
            <X size={15} />
          </button>
        </header>

        <div className="flex items-center gap-1.5 border-b border-border-subtle bg-sidebar px-3 py-2">
          <button
            type="button"
            disabled={!parent || loading}
            onClick={() => void navigate(parent)}
            title={parent ? `Subir para ${parent}` : 'Pasta raiz'}
            aria-label="Subir pasta"
            className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[var(--radius-sm)] border border-border-strong bg-elevated text-text-secondary hover:bg-hover hover:text-text-primary disabled:opacity-40"
          >
            <ArrowUp size={13} />
          </button>

          <nav
            aria-label="Caminho atual"
            className="tabular-mono flex min-w-0 flex-1 items-center gap-0.5 overflow-x-auto rounded-[var(--radius-sm)] border border-border-subtle bg-canvas px-2 py-1 text-[11.5px]"
          >
            {crumbs.map((c, idx) => {
              const isLast = idx === crumbs.length - 1;
              return (
                <span key={c.path} className="flex shrink-0 items-center gap-0.5">
                  {idx > 0 && <ChevronRight size={11} className="text-text-muted" />}
                  <button
                    type="button"
                    onClick={() => void navigate(c.path)}
                    className={`rounded-[var(--radius-sm)] px-1 py-0.5 transition-colors hover:bg-hover ${
                      isLast ? 'font-semibold text-text-primary' : 'text-text-secondary hover:text-text-primary'
                    }`}
                  >
                    {c.label}
                  </button>
                </span>
              );
            })}
          </nav>
        </div>

        {notice && (
          <div className="mx-3 mt-2.5 rounded-[var(--radius-sm)] border border-warning-border bg-warning-bg px-3 py-1.5 text-[11.5px] text-warning-text">
            {notice}
          </div>
        )}

        {error && (
          <div className="mx-3 mt-2.5 rounded-[var(--radius-sm)] border border-danger-border bg-danger-bg px-3 py-1.5 text-[11.5px] text-danger-text">
            {error}
          </div>
        )}

        <div className="flex-1 overflow-y-auto p-2">
          {loading ? (
            <div className="flex items-center justify-center gap-2 py-10 text-[12px] text-text-muted">
              <Loader2 size={14} className="animate-spin text-accent" />
              Carregando pastas...
            </div>
          ) : dirs.length === 0 ? (
            <div className="py-10 text-center text-[12px] text-text-muted">
              Nenhuma subpasta aqui.
            </div>
          ) : (
            <div className="space-y-0.5">
              {dirs.map((d) => (
                <button
                  key={d.path}
                  type="button"
                  onClick={() => void navigate(d.path)}
                  className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-left text-[12px] text-text-primary hover:bg-hover"
                >
                  <Folder size={14} className="shrink-0 text-accent" />
                  <span className="truncate">{d.name}</span>
                </button>
              ))}
            </div>
          )}
        </div>

        <footer className="flex items-center justify-between gap-2 border-t border-border-subtle bg-sidebar px-4 py-2.5">
          <span className="tabular-mono min-w-0 truncate text-[11px] text-text-muted" title={current}>
            {current || '—'}
          </span>
          <div className="flex shrink-0 items-center gap-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-1.5 text-[12px] text-text-secondary hover:bg-hover hover:text-text-primary"
            >
              Cancelar
            </button>
            <button
              type="button"
              disabled={!current || loading || Boolean(error)}
              onClick={() => onSelect(current)}
              className="rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-45"
            >
              Selecionar &ldquo;{currentName}&rdquo;
            </button>
          </div>
        </footer>
      </div>
    </div>
  );
}
