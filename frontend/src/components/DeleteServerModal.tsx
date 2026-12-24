import { useState } from 'react';
import { AlertTriangle, Loader2, ShieldAlert, Trash2, X } from 'lucide-react';
import type { ServerProfile } from '../types';

interface DeleteServerModalProps {
  server: ServerProfile;
  onClose: () => void;
  onConfirm: (server: ServerProfile, confirmText: string) => Promise<void>;
}

export function DeleteServerModal({ server, onClose, onConfirm }: DeleteServerModalProps) {
  const [typed, setTyped] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const linked = server.linked_groups ?? [];
  const requiresTyped = server.is_critical;
  const canConfirm = !busy && (!requiresTyped || typed.trim() === server.name.trim());

  async function handleConfirm() {
    if (!canConfirm) return;
    setBusy(true);
    setError(null);
    try {
      await onConfirm(server, typed.trim());
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setBusy(false);
    }
  }

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/65 px-6"
      style={{ zIndex: 'var(--z-modal)' }}
      onClick={() => !busy && onClose()}
    >
      <div
        className="elevated-panel w-full max-w-md overflow-hidden rounded-[var(--radius-lg)] border border-danger-border bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="alertdialog"
        aria-modal="true"
        aria-label="Excluir servidor"
      >
        <header className="flex items-start justify-between gap-3 border-b border-danger-border/60 bg-danger-bg px-5 py-3.5">
          <div className="flex items-center gap-2 text-danger-text">
            {server.is_critical ? <ShieldAlert size={18} /> : <AlertTriangle size={18} />}
            <h2 className="text-[14px] font-semibold">Excluir servidor</h2>
          </div>
          <button type="button" disabled={busy} onClick={onClose} className="rounded p-1 text-danger-text hover:bg-black/10">
            <X size={14} />
          </button>
        </header>

        <div className="space-y-3 px-5 py-4 text-[12px]">
          <p className="text-text-secondary">
            Excluir permanentemente <strong className="text-text-primary">{server.name}</strong> (
            <span className="tabular-mono">
              {server.user}@{server.host}:{server.port}
            </span>
            )?
          </p>

          {linked.length > 0 && (
            <div className="space-y-2 rounded-[var(--radius-md)] border border-warning-border bg-warning-bg p-3">
              <p className="font-semibold text-warning-text">
                {linked.length === 1
                  ? '1 projeto vinculado será desvinculado:'
                  : `${linked.length} projetos vinculados serão desvinculados:`}
              </p>
              <div className="flex flex-wrap gap-1.5">
                {linked.map((lnk) => (
                  <span
                    key={lnk.group_id}
                    className="inline-flex items-center gap-1.5 rounded-full border border-border-subtle bg-surface px-2 py-0.5 text-[11px] text-text-primary"
                  >
                    <span
                      className="h-2 w-2 rounded-full"
                      style={{ backgroundColor: lnk.group_color || 'var(--border-strong)' }}
                    />
                    {lnk.group_name}
                  </span>
                ))}
              </div>
              <p className="text-[11px] text-text-muted">A chave SSH do cofre não será apagada.</p>
            </div>
          )}

          {requiresTyped && (
            <div>
              <label htmlFor="delete-server-confirm" className="mb-1 block text-text-secondary">
                Servidor crítico ({server.environment_label}). Digite{' '}
                <code className="tabular-mono rounded bg-elevated px-1 py-0.5 font-semibold text-text-primary">
                  {server.name}
                </code>{' '}
                para confirmar:
              </label>
              <input
                id="delete-server-confirm"
                type="text"
                autoFocus
                disabled={busy}
                value={typed}
                onChange={(e) => setTyped(e.target.value)}
                placeholder={server.name}
                className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-1.5"
              />
            </div>
          )}

          {error && (
            <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-danger-text">
              {error}
            </div>
          )}
        </div>

        <footer className="flex justify-end gap-2 border-t border-border-subtle bg-sidebar px-5 py-3">
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="rounded-[var(--radius-md)] border border-border-subtle bg-surface px-3 py-1.5 text-[12px]"
          >
            Cancelar
          </button>
          <button
            type="button"
            disabled={!canConfirm}
            onClick={() => void handleConfirm()}
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3.5 py-1.5 text-[12px] font-semibold text-danger-text disabled:cursor-not-allowed disabled:opacity-40"
          >
            {busy ? <Loader2 size={12} className="animate-spin" /> : <Trash2 size={12} />}
            Excluir servidor
          </button>
        </footer>
      </div>
    </div>
  );
}
