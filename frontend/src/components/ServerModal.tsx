import { useState } from 'react';
import { ChevronDown, ChevronRight, KeyRound, Loader2, ShieldAlert, Upload, X } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { InlineKeyInput, KeyAsset, ServerProfile, SystemGroup } from '../types';

const ENV_SUGGESTIONS = ['Desenvolvimento', 'Homologação', 'Pré-Produção', 'Produção'];

type KeyMode = 'existing' | 'import' | 'agent';

interface ServerModalProps {
  mode: 'create' | 'edit';
  workspaceId: string;
  defaultGroupId?: string | null;
  initial?: ServerProfile;
  keys: KeyAsset[];
  groups: SystemGroup[];
  onClose: () => void;
  onSaved: (name: string) => Promise<void>;
}

export function ServerModal({
  mode,
  workspaceId,
  defaultGroupId,
  initial,
  keys,
  groups,
  onClose,
  onSaved,
}: ServerModalProps) {
  const [name, setName] = useState(initial?.name ?? '');
  const [envLabel, setEnvLabel] = useState(initial?.environment_label ?? 'Homologação');
  const [isCritical, setIsCritical] = useState(initial?.is_critical ?? false);
  const [host, setHost] = useState(initial?.host ?? '');
  const [port, setPort] = useState(String(initial?.port ?? 22));
  const [user, setUser] = useState(initial?.user ?? '');
  const [deployCmd, setDeployCmd] = useState(initial?.default_deploy_cmd ?? initial?.deploy_cmd ?? '');
  const [notes, setNotes] = useState(initial?.notes ?? '');

  // Keep optional deploy/notes collapsed unless editing a server that already has values.
  const [showAdvanced, setShowAdvanced] = useState(
    Boolean(
      (initial?.default_deploy_cmd ?? initial?.deploy_cmd ?? '').trim() ||
        (initial?.notes ?? '').trim(),
    ),
  );

  // Key mode: inline import removes the need to register a key beforehand.
  const [keyMode, setKeyMode] = useState<KeyMode>(() => {
    if (initial?.key_asset_id) return 'existing';
    if (mode === 'create' && keys.length === 0) return 'import';
    return 'existing';
  });
  const [keyAssetId, setKeyAssetId] = useState(initial?.key_asset_id ?? '');
  const [inlineKeyPath, setInlineKeyPath] = useState('');
  const [inlineKeyName, setInlineKeyName] = useState('');
  const [inlinePassphrase, setInlinePassphrase] = useState('');
  const [showKeyExtras, setShowKeyExtras] = useState(false);

  // Linked projects (N:N)
  const [selectedGroupIds, setSelectedGroupIds] = useState<string[]>(() => {
    if (initial?.linked_groups && initial.linked_groups.length > 0) {
      return initial.linked_groups.map((l) => l.group_id);
    }
    if (initial?.group_id) return [initial.group_id];
    if (defaultGroupId) return [defaultGroupId];
    return [];
  });

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  function toggleGroup(gid: string) {
    setSelectedGroupIds((cur) => (cur.includes(gid) ? cur.filter((id) => id !== gid) : [...cur, gid]));
  }

  async function handlePickKeyFile() {
    try {
      const picked = await api.selectKeyFile();
      if (picked) {
        setInlineKeyPath(picked);
        if (!inlineKeyName.trim()) {
          const base = picked.split(/[/\\]/).pop() ?? '';
          setInlineKeyName(base.replace(/\.(pem|key)$/i, ''));
        }
        setShowKeyExtras(true);
      }
    } catch (err) {
      setError(normalizeError(err));
    }
  }

  async function handleSubmit() {
    setBusy(true);
    setError(null);

    const trimmedPort = port.trim();
    const parsedPort = trimmedPort === '' ? 22 : Number.parseInt(trimmedPort, 10);
    if (!Number.isInteger(parsedPort) || parsedPort < 1 || parsedPort > 65535) {
      setError('Porta SSH inválida: informe um número entre 1 e 65535.');
      setBusy(false);
      return;
    }

    let inlineKey: InlineKeyInput | null = null;
    if (keyMode === 'import') {
      if (!inlineKeyPath.trim()) {
        setError('Selecione o arquivo da chave privada (.pem / SSH) ou altere para "ssh-agent".');
        setBusy(false);
        return;
      }
      inlineKey = {
        name: inlineKeyName.trim(),
        key_type: '',
        source_path: inlineKeyPath.trim(),
        passphrase: inlinePassphrase,
        scope: 'workspace',
      };
    }

    const payload = {
      workspace_id: workspaceId,
      group_id: defaultGroupId ?? selectedGroupIds[0] ?? '',
      group_ids: selectedGroupIds,
      sync_groups: true,
      name: name.trim(),
      environment_label: envLabel.trim() || 'Desenvolvimento',
      is_critical: isCritical,
      host: host.trim(),
      port: parsedPort,
      user: user.trim(),
      key_asset_id: keyMode === 'existing' && keyAssetId ? keyAssetId : null,
      deploy_cmd: deployCmd.trim(),
      notes: notes.trim(),
    };

    try {
      await api.saveServerWithOptionalKey(mode === 'edit' && initial ? initial.id : '', payload, inlineKey);
      setInlinePassphrase('');
      await onSaved(payload.name);
      onClose();
    } catch (err) {
      setError(normalizeError(err));
      setBusy(false);
    }
  }

  const revealKeyExtras = showKeyExtras || Boolean(inlineKeyPath.trim());

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 px-6"
      style={{ zIndex: 'var(--z-modal)' }}
      onClick={onClose}
    >
      <div
        className="elevated-panel w-full max-w-[520px] overflow-hidden rounded-[var(--radius-lg)] border border-border-strong bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label={mode === 'create' ? 'Novo servidor' : 'Editar servidor'}
      >
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3">
          <h2 className="text-[14px] font-semibold text-text-primary">
            {mode === 'create' ? 'Novo Servidor' : 'Editar Servidor'}
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Fechar modal"
            className="rounded p-1 text-text-muted hover:bg-hover hover:text-text-primary"
          >
            <X size={14} />
          </button>
        </header>

        <div className="max-h-[78vh] space-y-4 overflow-y-auto px-5 py-4 text-[12px]">
          {/* Identificação e conexão */}
          <div className="space-y-3">
            <div className="grid grid-cols-[1.3fr_1fr] gap-3">
              <div>
                <label className="mb-1 block text-[11.5px] text-text-secondary">Nome</label>
                <input
                  type="text"
                  autoFocus
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="Ex.: VPS Prod 01"
                  className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5"
                />
              </div>
              <div>
                <label className="mb-1 block text-[11.5px] text-text-secondary">Ambiente</label>
                <input
                  type="text"
                  list="env-label-suggestions"
                  value={envLabel}
                  onChange={(e) => setEnvLabel(e.target.value)}
                  placeholder="Ex.: Produção"
                  className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5"
                />
                <datalist id="env-label-suggestions">
                  {ENV_SUGGESTIONS.map((s) => (
                    <option key={s} value={s} />
                  ))}
                </datalist>
              </div>
            </div>

            <div className="grid grid-cols-[1fr_72px_0.85fr] gap-3">
              <div>
                <label className="mb-1 block text-[11.5px] text-text-secondary">Host / IP</label>
                <input
                  type="text"
                  value={host}
                  onChange={(e) => setHost(e.target.value)}
                  placeholder="app.exemplo.com"
                  className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5"
                />
              </div>
              <div>
                <label className="mb-1 block text-[11.5px] text-text-secondary">Porta</label>
                <input
                  type="text"
                  inputMode="numeric"
                  maxLength={5}
                  value={port}
                  onChange={(e) => setPort(e.target.value.replace(/[^\d]/g, ''))}
                  placeholder="22"
                  className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5 text-center"
                />
              </div>
              <div>
                <label className="mb-1 block text-[11.5px] text-text-secondary">Usuário</label>
                <input
                  type="text"
                  value={user}
                  onChange={(e) => setUser(e.target.value)}
                  placeholder="ubuntu"
                  className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5"
                />
              </div>
            </div>

            <label className="inline-flex cursor-pointer items-center gap-2 pt-0.5 text-[11.5px] text-text-secondary hover:text-text-primary">
              <input
                type="checkbox"
                checked={isCritical}
                onChange={(e) => setIsCritical(e.target.checked)}
                className="accent-[var(--status-danger-text)]"
              />
              <ShieldAlert size={13} className={isCritical ? 'text-danger-text' : 'text-text-muted'} />
              <span>Servidor crítico (pede confirmação extra em deploy e exclusão)</span>
            </label>
          </div>

          {/* Chave SSH — sem caixa pesada */}
          <div className="space-y-2.5 border-t border-border-subtle pt-3.5">
            <div className="flex items-center justify-between gap-2">
              <span
                className="inline-flex items-center gap-1.5 text-[11.5px] font-medium text-text-primary"
                title="Chaves importadas são cifradas (AES-256-GCM) no cofre local; passphrases ficam apenas no Keyring do SO."
              >
                <KeyRound size={13} className="text-accent" />
                Chave SSH
              </span>
              <div className="inline-flex rounded-[var(--radius-sm)] bg-canvas p-0.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => setKeyMode('existing')}
                  className={`rounded-[var(--radius-sm)] px-2 py-0.5 transition-colors ${
                    keyMode === 'existing' ? 'bg-elevated font-medium text-text-primary' : 'text-text-muted hover:text-text-secondary'
                  }`}
                >
                  Existente
                </button>
                <button
                  type="button"
                  onClick={() => setKeyMode('import')}
                  className={`rounded-[var(--radius-sm)] px-2 py-0.5 transition-colors ${
                    keyMode === 'import' ? 'bg-elevated font-medium text-text-primary' : 'text-text-muted hover:text-text-secondary'
                  }`}
                >
                  Importar nova
                </button>
                <button
                  type="button"
                  onClick={() => setKeyMode('agent')}
                  className={`rounded-[var(--radius-sm)] px-2 py-0.5 transition-colors ${
                    keyMode === 'agent' ? 'bg-elevated font-medium text-text-primary' : 'text-text-muted hover:text-text-secondary'
                  }`}
                >
                  ssh-agent
                </button>
              </div>
            </div>

            {keyMode === 'existing' && (
              <select
                value={keyAssetId}
                onChange={(e) => setKeyAssetId(e.target.value)}
                className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5"
              >
                <option value="">Usar ssh-agent padrão do SO</option>
                {keys.map((k) => (
                  <option key={k.id} value={k.id}>
                    {k.name} ({k.key_type}) {k.group_id ? '· exclusiva' : '· compartilhada'}
                  </option>
                ))}
              </select>
            )}

            {keyMode === 'import' && (
              <div className="space-y-2">
                <div className="flex gap-2">
                  <input
                    type="text"
                    value={inlineKeyPath}
                    onChange={(e) => setInlineKeyPath(e.target.value)}
                    placeholder="Selecione o arquivo .pem ou id_ed25519"
                    className="tabular-mono min-w-0 flex-1 rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5 text-[11.5px]"
                  />
                  <button
                    type="button"
                    onClick={() => void handlePickKeyFile()}
                    className="inline-flex shrink-0 items-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-1.5 text-[11.5px] hover:bg-hover"
                  >
                    <Upload size={12} />
                    Escolher
                  </button>
                </div>

                {revealKeyExtras ? (
                  <div className="grid grid-cols-2 gap-2">
                    <input
                      type="text"
                      value={inlineKeyName}
                      onChange={(e) => setInlineKeyName(e.target.value)}
                      placeholder="Nome da chave (opcional)"
                      className="rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5 text-[11.5px]"
                    />
                    <input
                      type="password"
                      value={inlinePassphrase}
                      onChange={(e) => setInlinePassphrase(e.target.value)}
                      autoComplete="new-password"
                      placeholder="Passphrase (se houver)"
                      className="rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5 text-[11.5px]"
                    />
                  </div>
                ) : (
                  <button
                    type="button"
                    onClick={() => setShowKeyExtras(true)}
                    className="text-[11px] text-text-muted hover:text-text-primary"
                  >
                    + Nome personalizado ou passphrase
                  </button>
                )}
              </div>
            )}

            {keyMode === 'agent' && (
              <p className="text-[11.5px] text-text-muted">
                Usa o <span className="tabular-mono">ssh-agent</span> ativo no sistema.
              </p>
            )}
          </div>

          {/* Projetos vinculados — chips soltos, sem caixa nem scroll interno */}
          {groups.length > 0 && (
            <div className="space-y-2 border-t border-border-subtle pt-3.5">
              <div className="flex items-center justify-between">
                <span className="text-[11.5px] font-medium text-text-secondary">
                  Projetos vinculados{selectedGroupIds.length > 0 ? ` (${selectedGroupIds.length})` : ''}
                </span>
                {selectedGroupIds.length > 0 && (
                  <button
                    type="button"
                    onClick={() => setSelectedGroupIds([])}
                    className="text-[11px] text-text-muted hover:text-text-primary"
                  >
                    Limpar
                  </button>
                )}
              </div>
              <div className="flex flex-wrap gap-1.5">
                {groups.map((g) => {
                  const checked = selectedGroupIds.includes(g.id);
                  return (
                    <label
                      key={g.id}
                      className={`inline-flex cursor-pointer items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] transition-colors ${
                        checked
                          ? 'border-accent bg-accent-subtle font-medium text-text-primary'
                          : 'border-border-subtle bg-canvas text-text-secondary hover:border-border-strong hover:text-text-primary'
                      }`}
                    >
                      <input
                        type="checkbox"
                        checked={checked}
                        onChange={() => toggleGroup(g.id)}
                        className="sr-only"
                      />
                      <span
                        className="h-2 w-2 shrink-0 rounded-full"
                        style={{ backgroundColor: g.color || 'var(--border-strong)' }}
                      />
                      <span className="truncate">{g.name}</span>
                    </label>
                  );
                })}
              </div>
            </div>
          )}

          {/* Seção opcional recolhível */}
          <div className="border-t border-border-subtle pt-3">
            <button
              type="button"
              onClick={() => setShowAdvanced((v) => !v)}
              className="inline-flex items-center gap-1 text-[11.5px] font-medium text-text-secondary hover:text-text-primary"
            >
              {showAdvanced ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
              Deploy e notas (opcional)
            </button>

            {showAdvanced && (
              <div className="mt-2.5 space-y-2.5">
                <div>
                  <label className="mb-1 block text-[11.5px] text-text-secondary">
                    Comando de deploy padrão
                  </label>
                  <textarea
                    rows={2}
                    value={deployCmd}
                    onChange={(e) => setDeployCmd(e.target.value)}
                    placeholder="Pode ser sobrescrito por projeto vinculado"
                    className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5 text-[11.5px]"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-[11.5px] text-text-secondary">Notas operacionais</label>
                  <input
                    type="text"
                    value={notes}
                    onChange={(e) => setNotes(e.target.value)}
                    placeholder="Ex.: VPN necessária; janela após 18h"
                    className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5"
                  />
                </div>
              </div>
            )}
          </div>

          {error && (
            <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-danger-text">
              {error}
            </div>
          )}
        </div>

        <footer className="flex justify-end gap-2 border-t border-border-subtle bg-sidebar px-5 py-3">
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-md)] border border-border-subtle bg-surface px-3 py-1.5 text-[12px] text-text-secondary hover:bg-hover hover:text-text-primary"
          >
            Cancelar
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => void handleSubmit()}
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-50"
          >
            {busy && <Loader2 size={12} className="animate-spin" />}
            Salvar Servidor
          </button>
        </footer>
      </div>
    </div>
  );
}
