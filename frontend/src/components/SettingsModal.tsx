import { useEffect, useState, type FormEvent } from 'react';
import {
  Check,
  CheckCircle2,
  Copy,
  History,
  KeyRound,
  Lock,
  Monitor,
  Trash2,
  X,
} from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { AppPreferences, VaultStatus, Workspace } from '../types';

type SettingsTab = 'general' | 'github' | 'system';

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
  const [activeTab, setActiveTab] = useState<SettingsTab>('general');

  const [tokenDraft, setTokenDraft] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);

  const [autoLockMinutes, setAutoLockMinutes] = useState<number>(preferences.auto_lock_minutes);
  const [customAutoLock, setCustomAutoLock] = useState<boolean>(
    !AUTO_LOCK_PRESETS.some((p) => p.value === preferences.auto_lock_minutes),
  );
  const [customAutoLockDraft, setCustomAutoLockDraft] = useState<string>(
    preferences.auto_lock_minutes > 0 ? String(preferences.auto_lock_minutes) : '',
  );
  const [ideCommand, setIdeCommand] = useState<string>(preferences.ide_command);
  const [syncOnStartup, setSyncOnStartup] = useState<boolean>(preferences.sync_on_startup);
  const [prefBusy, setPrefBusy] = useState(false);
  const [prefError, setPrefError] = useState<string | null>(null);
  const [prefSuccess, setPrefSuccess] = useState<string | null>(null);
  const [copiedPath, setCopiedPath] = useState(false);

  useEffect(() => {
    setAutoLockMinutes(preferences.auto_lock_minutes);
    setCustomAutoLock(!AUTO_LOCK_PRESETS.some((p) => p.value === preferences.auto_lock_minutes));
    setCustomAutoLockDraft(preferences.auto_lock_minutes > 0 ? String(preferences.auto_lock_minutes) : '');
    setIdeCommand(preferences.ide_command);
    setSyncOnStartup(preferences.sync_on_startup);
  }, [preferences.auto_lock_minutes, preferences.ide_command, preferences.sync_on_startup]);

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
      setSuccess(`PAT salvo no Keyring para "${workspace.name}".`);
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
      setSuccess(`PAT removido de "${workspace.name}".`);
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setBusy(false);
    }
  }

  async function handleSavePreferences(e: FormEvent) {
    e.preventDefault();
    setPrefError(null);
    setPrefSuccess(null);

    let effectiveMinutes = autoLockMinutes;
    if (customAutoLock) {
      const trimmed = customAutoLockDraft.trim();
      const parsed = /^\d+$/.test(trimmed) ? Number.parseInt(trimmed, 10) : Number.NaN;
      if (!Number.isFinite(parsed) || parsed < 1 || parsed > 240) {
        setPrefError('Informe um valor entre 1 e 240 minutos (ou selecione "Desativado").');
        return;
      }
      effectiveMinutes = parsed;
      setAutoLockMinutes(parsed);
    }

    setPrefBusy(true);
    try {
      const updated = await api.savePreferences(effectiveMinutes, ideCommand.trim(), syncOnStartup);
      onPreferencesChanged(updated);
      setPrefSuccess('Preferências salvas.');
    } catch (err) {
      setPrefError(normalizeError(err));
    } finally {
      setPrefBusy(false);
    }
  }

  async function handleCopyDBPath() {
    try {
      await navigator.clipboard.writeText(vaultStatus.db_path);
      setCopiedPath(true);
      window.setTimeout(() => setCopiedPath(false), 1800);
    } catch {
      // Clipboard may be unavailable in restricted contexts.
    }
  }

  const tabs: Array<{ id: SettingsTab; label: string; icon: typeof Lock; dot?: boolean }> = [
    { id: 'general', label: 'Geral', icon: Lock },
    { id: 'github', label: 'GitHub', icon: KeyRound, dot: Boolean(workspace) },
    { id: 'system', label: 'Sistema', icon: Monitor },
  ];

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 p-6"
      style={{ zIndex: 'var(--z-modal)' }}
      onClick={onClose}
    >
      <div
        className="elevated-panel max-h-[88vh] w-full max-w-md overflow-y-auto rounded-[var(--radius-lg)] border border-border-strong bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Configurações"
      >
        <div className="flex items-center justify-between px-5 pt-4 pb-3">
          <h2 className="text-[15px] font-semibold text-text-primary">Configurações</h2>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar"
          >
            <X size={15} />
          </button>
        </div>

        <div className="flex gap-1 border-b border-border-subtle px-5" role="tablist" aria-label="Seções de configuração">
          {tabs.map((tab) => {
            const Icon = tab.icon;
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setActiveTab(tab.id)}
                className={`relative inline-flex items-center gap-1.5 border-b-2 px-3 py-2 text-[12px] font-medium transition-colors ${
                  active
                    ? 'border-accent text-text-primary'
                    : 'border-transparent text-text-muted hover:text-text-secondary'
                }`}
              >
                <Icon size={13} />
                <span>{tab.label}</span>
                {tab.dot && (
                  <span
                    className={`h-1.5 w-1.5 rounded-full ${patConfigured ? 'bg-clean-text' : 'bg-warning-text'}`}
                    aria-hidden="true"
                  />
                )}
              </button>
            );
          })}
        </div>

        <div className="p-5 text-[12px]">
          {activeTab === 'general' && (
            <form onSubmit={(e) => void handleSavePreferences(e)} className="space-y-4">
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

              <div>
                <label className="mb-1.5 block text-[11.5px] font-medium text-text-secondary">
                  Auto-Lock por inatividade
                </label>
                <div className="flex items-center gap-2">
                  <select
                    value={customAutoLock ? -1 : autoLockMinutes}
                    onChange={(e) => {
                      const v = Number(e.target.value);
                      if (v === -1) {
                        setCustomAutoLock(true);
                        setCustomAutoLockDraft(autoLockMinutes > 0 ? String(autoLockMinutes) : '');
                      } else {
                        setCustomAutoLock(false);
                        setAutoLockMinutes(v);
                        setCustomAutoLockDraft(v > 0 ? String(v) : '');
                      }
                    }}
                    className="flex-1 rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5 text-[12px] text-text-primary"
                  >
                    {AUTO_LOCK_PRESETS.map((p) => (
                      <option key={p.value} value={p.value}>
                        {p.label}
                      </option>
                    ))}
                    <option value={-1}>Personalizado</option>
                  </select>

                  {customAutoLock && (
                    <div className="flex items-center gap-1.5">
                      <input
                        type="number"
                        min={1}
                        max={240}
                        value={customAutoLockDraft}
                        onChange={(e) => setCustomAutoLockDraft(e.target.value)}
                        placeholder="1–240"
                        className="tabular-mono w-20 rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5 text-[12px] text-text-primary placeholder:text-text-muted"
                        aria-label="Minutos para auto-lock"
                      />
                      <span className="text-[11px] text-text-muted">min</span>
                    </div>
                  )}
                </div>
              </div>

              <div>
                <label className="mb-1.5 block text-[11.5px] font-medium text-text-secondary">
                  Editor (IDE)
                </label>
                <input
                  type="text"
                  value={ideCommand}
                  onChange={(e) => setIdeCommand(e.target.value)}
                  placeholder={
                    preferences.detected_ide
                      ? `Automático (${preferences.detected_ide})`
                      : 'Automático (code, cursor, codium, zed...)'
                  }
                  className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-1.5 text-[12px] text-text-primary placeholder:text-text-muted"
                />
              </div>

              <label className="flex cursor-pointer items-center justify-between gap-3 rounded-[var(--radius-md)] border border-border-subtle bg-canvas px-3 py-2.5">
                <div className="min-w-0">
                  <div className="text-[12px] font-medium text-text-primary">
                    Sincronizar workspace ao abrir
                  </div>
                  <div className="text-[11px] text-text-muted">
                    Fetch Git e issues ao abrir ou trocar de workspace.
                  </div>
                </div>
                <input
                  type="checkbox"
                  checked={syncOnStartup}
                  onChange={(e) => setSyncOnStartup(e.target.checked)}
                  className="h-4 w-4 shrink-0 accent-[var(--accent-primary)]"
                />
              </label>

              <div className="flex justify-end pt-1">
                <button
                  type="submit"
                  disabled={prefBusy}
                  className="rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-45"
                >
                  Salvar
                </button>
              </div>
            </form>
          )}

          {activeTab === 'github' && (
            <div className="space-y-4">
              {!workspace ? (
                <div className="rounded-[var(--radius-md)] border border-border-subtle bg-canvas px-3.5 py-6 text-center text-[12px] text-text-muted">
                  Selecione um workspace para configurar o PAT do GitHub.
                </div>
              ) : (
                <>
                  <div className="flex items-center justify-between gap-2">
                    <div className="min-w-0">
                      <div className="truncate font-semibold text-text-primary">{workspace.name}</div>
                      <div className="text-[11px] text-text-muted">
                        Armazenado no Keyring do SO.
                      </div>
                    </div>
                    <span
                      className={`inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-semibold ${
                        patConfigured
                          ? 'border-clean-border bg-clean-bg text-clean-text'
                          : 'border-warning-border bg-warning-bg text-warning-text'
                      }`}
                    >
                      {patConfigured && <CheckCircle2 size={11} />}
                      {patConfigured ? 'Configurado' : 'Pendente'}
                    </span>
                  </div>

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
                      placeholder={patConfigured ? 'Substituir token atual...' : 'github_pat_... ou ghp_...'}
                      className="tabular-mono flex-1 rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-1.5 text-[12px] text-text-primary placeholder:text-text-muted"
                    />
                    <button
                      type="submit"
                      disabled={busy || !tokenDraft.trim()}
                      className="rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-45"
                    >
                      Salvar
                    </button>
                  </form>

                  <div className="flex items-center justify-between gap-2 pt-1 text-[11px]">
                    {!patConfigured ? (
                      <span className="text-text-muted">
                        Escopos: <span className="tabular-mono">Metadata</span>,{' '}
                        <span className="tabular-mono">Issues</span>,{' '}
                        <span className="tabular-mono">Contents</span> (Read)
                      </span>
                    ) : (
                      <span
                        className="text-text-muted"
                        title="Fine-grained PAT: Metadata, Issues e Contents (Read) ou Classic repo."
                      >
                        Escopos: leitura de issues e conteúdo
                      </span>
                    )}

                    {patConfigured && (
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => void handleDeletePAT()}
                        className="inline-flex shrink-0 items-center gap-1 text-danger-text hover:underline disabled:opacity-50"
                      >
                        <Trash2 size={12} />
                        Remover
                      </button>
                    )}
                  </div>
                </>
              )}
            </div>
          )}

          {activeTab === 'system' && (
            <div className="space-y-3">
              <div className="divide-y divide-border-subtle rounded-[var(--radius-md)] border border-border-subtle bg-canvas">
                <div className="flex items-start justify-between gap-3 px-3 py-2.5">
                  <div className="min-w-0 flex-1">
                    <div className="text-[11px] font-medium text-text-muted">Banco SQLCipher</div>
                    <div className="tabular-mono mt-0.5 break-all text-[11.5px] text-text-primary">
                      {vaultStatus.db_path}
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => void handleCopyDBPath()}
                    title="Copiar caminho"
                    aria-label="Copiar caminho do banco"
                    className="shrink-0 rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
                  >
                    {copiedPath ? <Check size={13} className="text-clean-text" /> : <Copy size={13} />}
                  </button>
                </div>

                <div className="flex items-center justify-between gap-3 px-3 py-2.5">
                  <span className="text-[11px] font-medium text-text-muted">Git CLI</span>
                  <span className="tabular-mono text-[11.5px] text-text-primary">
                    {vaultStatus.git_ready ? vaultStatus.git_version || 'Disponível' : 'Não encontrado'}
                  </span>
                </div>

                <div className="flex items-center justify-between gap-3 px-3 py-2.5">
                  <span className="text-[11px] font-medium text-text-muted">Versão</span>
                  <span className="tabular-mono text-[11.5px] text-text-primary">
                    {vaultStatus.app_version ? `v${vaultStatus.app_version}` : '—'}
                  </span>
                </div>
              </div>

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
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
