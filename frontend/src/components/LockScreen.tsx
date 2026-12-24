import { useEffect, useState, type FormEvent } from 'react';
import {
  ChevronDown,
  ChevronUp,
  KeyRound,
  Loader2,
  Lock,
  ShieldCheck,
  Unlock,
} from 'lucide-react';

interface LockScreenProps {
  dbPath: string;
  busy: boolean;
  error: string | null;
  onUnlockWithKeyring: () => Promise<void>;
  onUnlockWithRecoveryKey: (key: string) => Promise<void>;
}

function formatDisplayPath(fullPath: string): string {
  return fullPath.replace(/^\/(home|Users)\/[^/]+/, '~');
}

export function LockScreen({
  dbPath,
  busy,
  error,
  onUnlockWithKeyring,
  onUnlockWithRecoveryKey,
}: LockScreenProps) {
  const [recoveryKey, setRecoveryKey] = useState('');
  const [showRecoveryForm, setShowRecoveryForm] = useState(false);
  const [activeAction, setActiveAction] = useState<'keyring' | 'recovery' | null>(null);

  useEffect(() => {
    if (!busy) {
      setActiveAction(null);
    }
  }, [busy]);

  const displayPath = formatDisplayPath(dbPath);
  const keyringBusy = busy && activeAction === 'keyring';
  const recoveryBusy = busy && activeAction === 'recovery';

  function toggleRecoveryForm() {
    setShowRecoveryForm((prev) => {
      if (prev) setRecoveryKey('');
      return !prev;
    });
  }

  async function handleKeyringUnlock() {
    if (busy) return;
    setActiveAction('keyring');
    await onUnlockWithKeyring();
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!recoveryKey.trim() || busy) return;
    setActiveAction('recovery');
    await onUnlockWithRecoveryKey(recoveryKey.trim());
  }

  return (
    <div
      className="lockscreen-backdrop fixed inset-0 flex overflow-y-auto p-6"
      style={{ zIndex: 'var(--z-lockscreen)' }}
    >
      <div className="elevated-panel m-auto w-full max-w-[420px] rounded-[var(--radius-lg)] border border-border-strong bg-surface p-7">
        <div className="mb-6 flex flex-col items-center text-center">
          <img
            src="/logomarca-dark.png"
            alt="gitProt"
            className="brand-logo-dark mb-5 h-9 w-auto select-none object-contain"
            draggable={false}
          />
          <img
            src="/logomarca-light.png"
            alt="gitProt"
            className="brand-logo-light mb-5 h-9 w-auto select-none object-contain"
            draggable={false}
          />
          <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-[var(--radius-md)] border border-border-selected bg-accent-subtle text-text-primary">
            <Lock size={18} strokeWidth={1.75} />
          </div>
          <h1 className="text-[18px] font-semibold text-text-primary">Cofre bloqueado</h1>
          <p className="mt-1 text-[12px] text-text-secondary">
            Desbloqueie para continuar.
          </p>
        </div>

        {error && (
          <div
            role="alert"
            className="mb-4 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text"
          >
            {error}
          </div>
        )}

        <div className="space-y-3">
          <button
            type="button"
            autoFocus={!showRecoveryForm}
            disabled={busy}
            onClick={() => void handleKeyringUnlock()}
            className="flex w-full items-center justify-center gap-2 rounded-[var(--radius-md)] bg-accent px-4 py-2.5 text-[13px] font-medium text-white transition-colors hover:bg-accent-hover disabled:opacity-50"
          >
            {keyringBusy ? <Loader2 size={15} className="animate-spin" /> : <Unlock size={15} />}
            {keyringBusy ? 'Desbloqueando...' : 'Desbloquear com Keyring'}
          </button>

          <div className="flex justify-center">
            <button
              type="button"
              disabled={busy}
              aria-expanded={showRecoveryForm}
              onClick={toggleRecoveryForm}
              className="inline-flex items-center gap-1.5 rounded-[var(--radius-sm)] px-2 py-1 text-[12px] text-text-muted transition-colors hover:bg-hover hover:text-text-primary disabled:opacity-50"
            >
              <KeyRound size={13} />
              {showRecoveryForm ? 'Ocultar Recovery Key' : 'Usar Recovery Key'}
              {showRecoveryForm ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
            </button>
          </div>

          {showRecoveryForm && (
            <form onSubmit={(e) => void handleSubmit(e)} className="space-y-2.5 border-t border-border-subtle pt-3">
              <label className="block text-[12px] font-medium text-text-secondary" htmlFor="recovery-input">
                Recovery Key
              </label>
              <textarea
                id="recovery-input"
                rows={3}
                autoFocus
                disabled={busy}
                autoComplete="off"
                spellCheck={false}
                autoCorrect="off"
                autoCapitalize="off"
                value={recoveryKey}
                onChange={(e) => setRecoveryKey(e.target.value)}
                placeholder="GP1-XXXX-XXXX-..."
                className="tabular-mono w-full resize-none rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-2 text-[12px] text-text-primary placeholder:text-text-muted disabled:opacity-50"
              />
              <button
                type="submit"
                disabled={busy || !recoveryKey.trim()}
                className="flex w-full items-center justify-center gap-2 rounded-[var(--radius-md)] border border-border-selected bg-accent-subtle px-4 py-2 text-[12px] font-medium text-text-primary transition-colors hover:bg-selected disabled:opacity-45"
              >
                {recoveryBusy ? <Loader2 size={14} className="animate-spin" /> : <KeyRound size={14} />}
                {recoveryBusy ? 'Validando...' : 'Validar e restaurar no Keyring'}
              </button>
            </form>
          )}
        </div>

        <div className="mt-6 border-t border-border-subtle pt-3.5 text-center">
          <p className="inline-flex items-center justify-center gap-1.5 text-[11px] text-text-muted">
            <ShieldCheck size={12} className="shrink-0" />
            <span>Local-first · SQLCipher AES-256</span>
          </p>
          <p
            className="tabular-mono mt-1 truncate text-[11px] text-text-muted"
            title={dbPath}
          >
            {displayPath}
          </p>
        </div>
      </div>
    </div>
  );
}
