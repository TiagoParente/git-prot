import { useState } from 'react';
import { Check, Copy, Eye, EyeOff, KeyRound, ShieldCheck } from 'lucide-react';

interface OnboardingModalProps {
  dbPath: string;
  runtimeAvailable: boolean;
  recoveryKey: string | null;
  busy: boolean;
  error: string | null;
  onInitialize: () => Promise<void>;
  onConfirmSaved: () => void;
}

export function OnboardingModal({
  dbPath,
  runtimeAvailable,
  recoveryKey,
  busy,
  error,
  onInitialize,
  onConfirmSaved,
}: OnboardingModalProps) {
  const [revealed, setRevealed] = useState(false);
  const [copied, setCopied] = useState(false);
  const [confirmed, setConfirmed] = useState(false);

  const maskedKey = recoveryKey
    ? recoveryKey
        .split('-')
        .map((chunk, i) => (i === 0 ? chunk : '••••'))
        .join('-')
    : '';

  async function handleCopy() {
    if (!recoveryKey) return;
    try {
      await navigator.clipboard.writeText(recoveryKey);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setRevealed(true);
    }
  }

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-canvas p-6"
      style={{ zIndex: 'var(--z-lockscreen)' }}
    >
      <div className="elevated-panel w-full max-w-xl rounded-[var(--radius-lg)] border border-border-strong bg-surface p-6">
        <div className="mb-5">
          <img
            src="/logomarca-dark.png"
            alt="gitProt"
            className="brand-logo-dark mb-4 h-9 w-auto select-none object-contain"
            draggable={false}
          />
          <img
            src="/logomarca-light.png"
            alt="gitProt"
            className="brand-logo-light mb-4 h-9 w-auto select-none object-contain"
            draggable={false}
          />
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[var(--radius-md)] border border-border-selected bg-accent-subtle text-accent">
              {recoveryKey ? <KeyRound size={18} strokeWidth={1.6} /> : <ShieldCheck size={18} strokeWidth={1.6} />}
            </div>
            <div>
              <h1 className="text-[17px] font-semibold text-text-primary">
                {recoveryKey ? 'Guarde sua Recovery Key' : 'Configurar cofre local'}
              </h1>
              <p className="text-[12px] text-text-secondary">
                Banco criptografado com SQLCipher (AES-256) e chave protegida no Keyring do SO.
              </p>
            </div>
          </div>
        </div>

        {!recoveryKey ? (
          <div className="space-y-4">
            <div className="rounded-[var(--radius-md)] border border-border-subtle bg-canvas p-3.5 text-[12px] text-text-secondary">
              <p className="mb-1.5 font-medium text-text-primary">Local do banco criptografado:</p>
              <p className="tabular-mono break-all text-text-muted">{dbPath || '~/.config/gitprot/gitprot.db'}</p>
            </div>

            {!runtimeAvailable && (
              <div className="rounded-[var(--radius-md)] border border-warning-border bg-warning-bg px-3.5 py-2.5 text-[12px] text-warning-text">
                Interface aberta fora do runtime Wails. Compile e execute via{' '}
                <span className="tabular-mono">wails dev -tags webkit2_41</span> para criar o cofre SQLCipher real.
              </div>
            )}

            {error && (
              <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3.5 py-2.5 text-[12px] text-danger-text">
                {error}
              </div>
            )}

            <button
              type="button"
              disabled={busy || !runtimeAvailable}
              onClick={() => void onInitialize()}
              className="flex w-full items-center justify-center gap-2 rounded-[var(--radius-md)] bg-accent px-4 py-2.5 text-[13px] font-medium text-white transition-colors hover:bg-accent-hover disabled:cursor-not-allowed disabled:opacity-50"
            >
              <ShieldCheck size={16} />
              {busy ? 'Inicializando cofre...' : 'Criar cofre criptografado e gerar Recovery Key'}
            </button>
          </div>
        ) : (
          <div className="space-y-4">
            <p className="text-[13px] text-text-secondary">
              Esta chave permite recuperar seu banco local caso o Keyring do sistema operacional seja apagado ou você
              troque de máquina. Ela será exibida <strong className="text-text-primary">apenas uma vez</strong>.
            </p>

            <div className="rounded-[var(--radius-md)] border border-border-strong bg-canvas p-3.5">
              <div className="mb-2 flex items-center justify-between">
                <span className="text-[11px] font-semibold uppercase tracking-wide text-text-muted">
                  Recovery Key (Única)
                </span>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => setRevealed((v) => !v)}
                    className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2 py-1 text-[11px] text-text-secondary hover:bg-hover hover:text-text-primary"
                  >
                    {revealed ? <EyeOff size={13} /> : <Eye size={13} />}
                    {revealed ? 'Ocultar' : 'Mostrar'}
                  </button>
                  <button
                    type="button"
                    onClick={() => void handleCopy()}
                    className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2 py-1 text-[11px] text-text-secondary hover:bg-hover hover:text-text-primary"
                  >
                    {copied ? <Check size={13} className="text-clean-text" /> : <Copy size={13} />}
                    {copied ? 'Copiado' : 'Copiar'}
                  </button>
                </div>
              </div>
              <pre className="tabular-mono m-0 break-all whitespace-pre-wrap text-[12px] text-text-primary">
                {revealed ? recoveryKey : maskedKey}
              </pre>
            </div>

            <label className="flex cursor-pointer items-center gap-2.5 rounded-[var(--radius-md)] border border-border-subtle bg-elevated px-3.5 py-2.5 text-[12px] text-text-secondary">
              <input
                type="checkbox"
                checked={confirmed}
                onChange={(e) => setConfirmed(e.target.checked)}
                className="h-4 w-4 accent-[var(--accent-primary)]"
              />
              <span>Guardei minha Recovery Key em local seguro (gerenciador de senhas).</span>
            </label>

            <button
              type="button"
              disabled={!confirmed}
              onClick={onConfirmSaved}
              className="flex w-full items-center justify-center gap-2 rounded-[var(--radius-md)] bg-accent px-4 py-2.5 text-[13px] font-medium text-white transition-colors hover:bg-accent-hover disabled:cursor-not-allowed disabled:opacity-45"
            >
              Entrar no gitProt
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
