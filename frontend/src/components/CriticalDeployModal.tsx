import { useState } from 'react';
import { ShieldAlert, Terminal, X } from 'lucide-react';
import type { ServerProfile } from '../types';

interface CriticalDeployModalProps {
  groupName: string;
  server: ServerProfile;
  onClose: () => void;
  onConfirm: (confirmText: string) => Promise<void>;
}

export function CriticalDeployModal({ groupName, server, onClose, onConfirm }: CriticalDeployModalProps) {
  const [typed, setTyped] = useState('');
  const [checked, setChecked] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const trimmed = typed.trim();
  const matchesTarget = trimmed === server.name.trim() || trimmed === server.environment_label.trim();
  const canExecute = matchesTarget && checked && !busy;

  async function handleExecute() {
    if (!canExecute) return;
    setBusy(true);
    setError(null);
    try {
      await onConfirm(trimmed);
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
      onClick={onClose}
    >
      <div
        className="elevated-panel w-full max-w-lg overflow-hidden rounded-[var(--radius-lg)] border border-danger-border bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="alertdialog"
        aria-modal="true"
        aria-label="Confirmação crítica de deploy"
      >
        <header className="flex items-start justify-between gap-3 border-b border-danger-border/60 bg-danger-bg px-5 py-3.5">
          <div className="flex items-center gap-2.5 text-danger-text">
            <ShieldAlert size={20} className="shrink-0" />
            <div>
              <h2 className="text-[14px] font-semibold">Deploy em Ambiente Crítico</h2>
              <p className="text-[11.5px] opacity-90">
                Sistema: <strong>{groupName}</strong> · Ambiente: <strong>{server.environment_label}</strong>
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-danger-text hover:bg-black/10"
            aria-label="Fechar modal"
          >
            <X size={15} />
          </button>
        </header>

        <div className="space-y-3.5 px-5 py-4 text-[12.5px]">
          <div className="grid grid-cols-[110px_1fr] gap-y-1.5 rounded-[var(--radius-md)] border border-border-subtle bg-sidebar p-3">
            <span className="text-text-muted">Servidor</span>
            <span className="font-medium text-text-primary">{server.name}</span>

            <span className="text-text-muted">Destino SSH</span>
            <span className="tabular-mono text-text-primary">
              {server.user}@{server.host}:{server.port}
            </span>

            <span className="text-text-muted">Chave</span>
            <span className="tabular-mono truncate text-text-secondary" title={server.key_fingerprint || 'ssh-agent do SO'}>
              {server.key_asset_name ? `${server.key_asset_name} (${server.key_fingerprint || 'sem fp'})` : 'ssh-agent padrão do SO'}
            </span>
          </div>

          <div>
            <div className="mb-1 flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wide text-text-muted">
              <Terminal size={12} />
              Comando exato que será executado
            </div>
            <pre className="tabular-mono max-h-28 overflow-auto rounded-[var(--radius-md)] border border-border-subtle bg-canvas p-3 text-[12px] text-text-primary whitespace-pre-wrap break-all">
              {server.deploy_cmd}
            </pre>
          </div>

          <div>
            <label className="mb-1 block text-[12px] text-text-secondary">
              Para confirmar, digite <code className="tabular-mono font-semibold text-text-primary">{server.name}</code>{' '}
              ou <code className="tabular-mono font-semibold text-text-primary">{server.environment_label}</code>:
            </label>
            <input
              type="text"
              autoFocus
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              placeholder={server.name}
              className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-1.5 text-[12.5px] text-text-primary placeholder:text-text-muted"
            />
          </div>

          <label className="flex cursor-pointer items-start gap-2 text-[12px] text-text-secondary">
            <input
              type="checkbox"
              checked={checked}
              onChange={(e) => setChecked(e.target.checked)}
              className="mt-0.5 accent-[var(--status-danger-text)]"
            />
            <span>Confirmo que revisei o host, a chave e o comando acima para executar neste servidor crítico.</span>
          </label>

          {error && (
            <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text">
              {error}
            </div>
          )}
        </div>

        <footer className="flex items-center justify-end gap-2 border-t border-border-subtle bg-sidebar px-5 py-3">
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-md)] border border-border-subtle bg-surface px-3.5 py-1.5 text-[12px] text-text-secondary hover:bg-hover hover:text-text-primary"
          >
            Cancelar
          </button>
          <button
            type="button"
            disabled={!canExecute}
            onClick={() => void handleExecute()}
            className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-4 py-1.5 text-[12px] font-semibold text-danger-text transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-40"
          >
            {busy ? 'Iniciando...' : `Executar Deploy em ${server.environment_label}`}
          </button>
        </footer>
      </div>
    </div>
  );
}
