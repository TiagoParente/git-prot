import { useEffect, useState, type FormEvent } from 'react';
import { CheckCircle2, History, KeyRound, Lock, TerminalSquare, Trash2, X } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { AppPreferences, VaultStatus, Workspace } from '../types';

interface SettingsModalProps {
  vaultStatus: VaultStatus;
  workspace: Workspace | null;
  patConfigured: boolean;
  preferences: AppPreferences;
  onClose: () => void;
  onPATChanged: (configured: boolean) => void;
  onPreferencesChanged: (prefs: AppPreferences) => void;
  onOpenAudit: () => void;
}

const AUTO_LOCK_PRESETS = [
  { value: 0, label: 'Desativado' },
  { value: 5, label: '5 minutos' },
  { value: 15, label: '15 minutos' },
  { value: 30, label: '30 minutos' },
  { value: 60, label: '1 hora' },
  { value: 120, label: '2 horas' },
];

export function SettingsModal({
  vaultStatus,
  workspace,
  patConfigured,
  preferences,
  onClose,
  onPATChanged,
  onPreferencesChanged,
  onOpenAudit,
}: SettingsModalProps) {
  const [tokenDraft, setTokenDraft] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);

  const [autoLockMinutes, setAutoLockMinutes] = useState<number>(preferences.auto_lock_minutes);
  const [ideCommand, setIdeCommand] = useState<string>(preferences.ide_command);
  const [prefBusy, setPrefBusy] = useState(false);
  const [prefError, setPrefError] = useState<string | null>(null);
  const [prefSuccess, setPrefSuccess] = useState<string | null>(null);

  useEffect(() => {
    setAutoLockMinutes(preferences.auto_lock_minutes);
    setIdeCommand(preferences.ide_command);
  }, [preferences.auto_lock_minutes, preferences.ide_command]);

  async function handleSavePAT(e: FormEvent) {
    e.preventDefault();
    if (!workspace || !tokenDraft.trim()) return;
    setBusy(true);
    setError(null);
    setSuccess(null);
    try {
      const res = await api.saveGitHubPAT(workspace.id, tokenDraft.trim());
      setTokenDraft('');
      onPATChanged(res.configured);
      setSuccess(`PAT salvo no Keyring do SO para "${workspace.name}".`);
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setBusy(false);
    }
  }

  async function handleDeletePAT() {
    if (!workspace) return;
    setBusy(true);
    setError(null);
    setSuccess(null);
    try {
      await api.deleteGitHubPAT(workspace.id);
      setTokenDraft('');
      onPATChanged(false);
      setSuccess(`PAT removido do Keyring para "${workspace.name}".`);
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setBusy(false);
    }
  }

  async function handleSavePreferences(e: FormEvent) {
    e.preventDefault();
    setPrefBusy(true);
    setPrefError(null);
    setPrefSuccess(null);
    try {
      const updated = await api.savePreferences(autoLockMinutes, ideCommand.trim());
      onPreferencesChanged(updated);
      setPrefSuccess('Preferências salvas no cofre criptografado.');
    } catch (err) {
      setPrefError(normalizeError(err));
    } finally {
      setPrefBusy(false);
    }
  }

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 p-6"
      style={{ zIndex: 'var(--z-modal)' }}
      onClick={onClose}
    >
      <div
        className="elevated-panel max-h-[88vh] w-full max-w-lg overflow-y-auto rounded-[var(--radius-lg)] border border-border-strong bg-surface p-5"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Configurações"
      >
        <div className="mb-4 flex items-center justify-between">
          <h2 className="text-[15px] font-semibold text-text-primary">Configurações, Segurança & Integrações</h2>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar"
          >
            <X size={15} />
          </button>
        </div>

        <div className="space-y-4 text-[12px]">
          <section className="space-y-3 rounded-[var(--radius-md)] border border-border-strong bg-canvas p-3.5">
            <div className="flex items-center gap-2">
              <Lock size={15} className="text-accent" />
              <div>
                <div className="font-semibold text-text-primary">Auto-Lock & Editor (IDE)</div>
                <div className="text-[11px] text-text-muted">
                  Bloqueio automático por inatividade e comando usado no botão Abrir IDE.
                </div>
              </div>
            </div>

            {prefError && (
              <div className="rounded-[var(--radius-sm)] border border-danger-border bg-danger-bg px-2.5 py-1.5 text-[11px] text-danger-text">
                {prefError}
              </div>
            )}
            {prefSuccess && (
              <div className="rounded-[var(--radius-sm)] border border-clean-border bg-clean-bg px-2.5 py-1.5 text-[11px] text-clean-text">
                {prefSuccess}
              </div>
            )}

            <form onSubmit={(e) => void handleSavePreferences(e)} className="space-y-3">
              <div>
                <label className="mb-1 block text-[11px] font-semibold text-text-secondary">
                  Auto-Lock por inatividade
                </label>
                <div className="flex items-center gap-2">
                  <select
                    value={AUTO_LOCK_PRESETS.some((p) => p.value === autoLockMinutes) ? autoLockMinutes : -1}
                    onChange={(e) => {
                      const v = Number(e.target.value);
                      if (v >= 0) setAutoLockMinutes(v);
                    }}
                    className="rounded-[var(--radius-md)] border border-border-strong bg-surface px-2.5 py-1.5 text-[12px] text-text-primary"
                  >
                    {AUTO_LOCK_PRESETS.map((p) => (
                      <option key={p.value} value={p.value}>
                        {p.label}
                      </option>
                    ))}
                    {!AUTO_LOCK_PRESETS.some((p) => p.value === autoLockMinutes) && (
                      <option value={-1}>Personalizado</option>
                    )}
                  </select>
                  <input
                    type="number"
                    min={0}
                    max={240}
                    value={autoLockMinutes}
                    onChange={(e) => {
                      const parsed = Number.parseInt(e.target.value, 10);
                      setAutoLockMinutes(Number.isFinite(parsed) ? Math.max(0, Math.min(240, parsed)) : 0);
                    }}
                    className="tabular-mono w-20 rounded-[var(--radius-md)] border border-border-strong bg-surface px-2.5 py-1.5 text-[12px] text-text-primary"
                    aria-label="Minutos para auto-lock"
                  />
                  <span className="text-[11px] text-text-muted">min (0 = off)</span>
                </div>
              </div>

              <div>
                <label className="mb-1 flex items-center gap-1.5 text-[11px] font-semibold text-text-secondary">
                  <TerminalSquare size={12} />
                  Comando da IDE (binário no PATH ou caminho absoluto)
                </label>
                <input
                  type="text"
                  value={ideCommand}
                  onChange={(e) => setIdeCommand(e.target.value)}
                  placeholder={
                    preferences.detected_ide
                      ? `Automático (detectado: ${preferences.detected_ide})`
                      : 'Automático (code, cursor, codium, zed...)'
                  }
                  className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-surface px-3 py-1.5 text-[12px] text-text-primary placeholder:text-text-muted"
                />
                <div className="mt-1 text-[10.5px] text-text-muted">
                  {preferences.detected_ide
                    ? `IDE detectada automaticamente no PATH: ${preferences.detected_ide}. Deixe vazio para usar detecção automática.`
                    : 'Nenhuma IDE padrão detectada no PATH. Informe um executável válido (sem argumentos extras).'}
                </div>
              </div>

              <div className="flex items-center justify-between pt-1">
                <button
                  type="button"
                  onClick={() => {
                    onClose();
                    onOpenAudit();
                  }}
                  className="inline-flex items-center gap-1.5 text-[11.5px] font-medium text-text-secondary hover:text-text-primary"
                >
                  <History size={13} />
                  Ver trilha de auditoria local
                </button>
                <button
                  type="submit"
                  disabled={prefBusy}
                  className="rounded-[var(--radius-md)] bg-accent px-3 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-45"
                >
                  Salvar preferências
                </button>
              </div>
            </form>
          </section>

          {workspace && (
            <section className="space-y-3 rounded-[var(--radius-md)] border border-border-strong bg-canvas p-3.5">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <KeyRound size={15} className="text-accent" />
                  <div>
                    <div className="font-semibold text-text-primary">PAT GitHub — {workspace.name}</div>
                    <div className="text-[11px] text-text-muted">
                      Armazenado apenas no Keyring do SO (nunca no banco SQLite).
                    </div>
                  </div>
                </div>
                <span
                  className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-semibold ${
                    patConfigured
                      ? 'border-clean-border bg-clean-bg text-clean-text'
                      : 'border-border-subtle bg-elevated text-text-muted'
                  }`}
                >
                  {patConfigured && <CheckCircle2 size={11} />}
                  {patConfigured ? 'Configurado' : 'Não configurado'}
                </span>
              </div>

              <p className="text-[11px] text-text-secondary">
                Use um Fine-grained PAT com escopo mínimo de leitura: <span className="tabular-mono">Metadata: Read</span>,{' '}
                <span className="tabular-mono">Issues: Read</span> e <span className="tabular-mono">Contents: Read</span>{' '}
                (para listar branches e clonar privados via HTTPS; ou Classic <span className="tabular-mono">repo</span>).
              </p>

              {error && (
                <div className="rounded-[var(--radius-sm)] border border-danger-border bg-danger-bg px-2.5 py-1.5 text-[11px] text-danger-text">
                  {error}
                </div>
              )}
              {success && (
                <div className="rounded-[var(--radius-sm)] border border-clean-border bg-clean-bg px-2.5 py-1.5 text-[11px] text-clean-text">
                  {success}
                </div>
              )}

              <form onSubmit={(e) => void handleSavePAT(e)} className="flex items-center gap-2">
                <input
                  type="password"
                  autoComplete="off"
                  value={tokenDraft}
                  onChange={(e) => setTokenDraft(e.target.value)}
                  placeholder={patConfigured ? 'Substituir token atual (ghp_... / github_pat_...)' : 'github_pat_... ou ghp_...'}
                  className="tabular-mono flex-1 rounded-[var(--radius-md)] border border-border-strong bg-surface px-3 py-1.5 text-[12px] text-text-primary placeholder:text-text-muted"
                />
                <button
                  type="submit"
                  disabled={busy || !tokenDraft.trim()}
                  className="rounded-[var(--radius-md)] bg-accent px-3 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-45"
                >
                  Salvar
                </button>
              </form>

              {patConfigured && (
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void handleDeletePAT()}
                  className="inline-flex items-center gap-1 text-[11px] text-danger-text hover:underline disabled:opacity-50"
                >
                  <Trash2 size={12} />
                  Remover PAT deste workspace
                </button>
              )}
            </section>
          )}

          <div className="rounded-[var(--radius-md)] border border-border-subtle bg-canvas p-3">
            <div className="mb-1 text-[11px] font-semibold uppercase text-text-muted">Banco SQLCipher</div>
            <div className="tabular-mono break-all text-text-primary">{vaultStatus.db_path}</div>
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="rounded-[var(--radius-md)] border border-border-subtle bg-canvas p-3">
              <div className="mb-1 text-[11px] font-semibold uppercase text-text-muted">Git CLI</div>
              <div className="tabular-mono text-text-primary">
                {vaultStatus.git_ready ? vaultStatus.git_version || 'Disponível' : 'Não encontrado no PATH'}
              </div>
            </div>

            <div className="rounded-[var(--radius-md)] border border-border-subtle bg-canvas p-3">
              <div className="mb-1 text-[11px] font-semibold uppercase text-text-muted">Versão</div>
              <div className="tabular-mono text-text-primary">
                {vaultStatus.app_version ? `v${vaultStatus.app_version}` : '—'}
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
