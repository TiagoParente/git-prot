import { useState } from 'react';
import { Loader2, Upload, X } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { KeyAsset } from '../types';

export function ImportKeyModal({
  workspaceId,
  defaultGroupId,
  defaultGroupName,
  onClose,
  onImported,
}: {
  workspaceId: string;
  defaultGroupId?: string | null;
  defaultGroupName?: string | null;
  onClose: () => void;
  onImported: (name: string) => Promise<void>;
}) {
  const [name, setName] = useState('');
  const [sourcePath, setSourcePath] = useState('');
  const [keyType, setKeyType] = useState('');
  // Default to workspace-shared so keys can be reused across projects without friction.
  const [scope, setScope] = useState<'workspace' | 'group'>('workspace');
  const [passphrase, setPassphrase] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handlePickFile() {
    try {
      const picked = await api.selectKeyFile();
      if (picked) {
        setSourcePath(picked);
        if (!name.trim()) {
          const base = picked.split(/[/\\]/).pop() ?? '';
          setName(base.replace(/\.(pem|key)$/i, ''));
        }
      }
    } catch (err) {
      setError(normalizeError(err));
    }
  }

  async function handleSubmit() {
    if (!name.trim() || !sourcePath.trim()) {
      setError('Informe o nome e selecione o arquivo da chave privada.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.importKeyAsset({
        workspace_id: workspaceId,
        group_id: scope === 'group' && defaultGroupId ? defaultGroupId : null,
        name: name.trim(),
        key_type: keyType,
        source_path: sourcePath.trim(),
        passphrase,
      });
      setPassphrase('');
      await onImported(name.trim());
      onClose();
    } catch (err) {
      setError(normalizeError(err));
      setBusy(false);
    }
  }

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 px-6"
      style={{ zIndex: 'var(--z-modal)' }}
      onClick={onClose}
    >
      <div
        className="elevated-panel w-full max-w-md overflow-hidden rounded-[var(--radius-lg)] border border-border-strong bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Importar chave privada"
      >
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3">
          <h2 className="text-[14px] font-semibold text-text-primary">Importar Chave (.pem / SSH)</h2>
          <button type="button" onClick={onClose} className="rounded p-1 text-text-muted hover:bg-hover">
            <X size={14} />
          </button>
        </header>

        <div className="space-y-3 px-5 py-4 text-[12px]">
          <div>
            <label className="mb-1 block text-text-secondary">Arquivo da chave privada</label>
            <div className="flex gap-2">
              <input
                type="text"
                value={sourcePath}
                onChange={(e) => setSourcePath(e.target.value)}
                placeholder="/caminho/para/chave.pem"
                className="tabular-mono min-w-0 flex-1 rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5 text-[11.5px]"
              />
              <button
                type="button"
                onClick={() => void handlePickFile()}
                className="inline-flex shrink-0 items-center gap-1 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-2.5 py-1.5 text-[11.5px] hover:bg-hover"
              >
                <Upload size={12} />
                Escolher...
              </button>
            </div>
          </div>

          <div>
            <label className="mb-1 block text-text-secondary">Nome identificador</label>
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Ex.: prod-aws-api"
              className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5"
            />
          </div>

          <div className={`grid gap-3 ${defaultGroupId ? 'grid-cols-2' : 'grid-cols-1'}`}>
            {defaultGroupId && (
              <div>
                <label className="mb-1 block text-text-secondary">Escopo</label>
                <select
                  value={scope}
                  onChange={(e) => setScope(e.target.value as 'group' | 'workspace')}
                  className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2 py-1.5"
                >
                  <option value="workspace">Compartilhada no workspace</option>
                  <option value="group">Exclusiva ({defaultGroupName || 'grupo atual'})</option>
                </select>
              </div>
            )}
            <div>
              <label className="mb-1 block text-text-secondary">Tipo</label>
              <select
                value={keyType}
                onChange={(e) => setKeyType(e.target.value)}
                className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2 py-1.5"
              >
                <option value="">Detectar automaticamente</option>
                <option value="ssh_ed25519">SSH Ed25519</option>
                <option value="ssh_rsa">SSH RSA</option>
                <option value="pem">PEM</option>
                <option value="other">Outro</option>
              </select>
            </div>
          </div>

          <div>
            <label className="mb-1 block text-text-secondary">Passphrase (opcional — salva só no Keyring)</label>
            <input
              type="password"
              value={passphrase}
              onChange={(e) => setPassphrase(e.target.value)}
              autoComplete="new-password"
              placeholder="Deixe vazio se a chave não tiver senha"
              className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5"
            />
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
            className="rounded-[var(--radius-md)] border border-border-subtle bg-surface px-3 py-1.5 text-[12px] text-text-secondary hover:bg-hover"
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
            Cifrar e Importar
          </button>
        </footer>
      </div>
    </div>
  );
}

export function PassphraseModal({
  keyAsset,
  onClose,
  onSaved,
}: {
  keyAsset: KeyAsset;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [passphrase, setPassphrase] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSave() {
    setBusy(true);
    setError(null);
    try {
      await api.updateKeyPassphrase(keyAsset.id, passphrase);
      setPassphrase('');
      await onSaved();
      onClose();
    } catch (err) {
      setError(normalizeError(err));
      setBusy(false);
    }
  }

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 px-6"
      style={{ zIndex: 'var(--z-modal)' }}
      onClick={onClose}
    >
      <div
        className="elevated-panel w-full max-w-sm overflow-hidden rounded-[var(--radius-lg)] border border-border-strong bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Atualizar passphrase"
      >
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3">
          <h2 className="text-[14px] font-semibold text-text-primary">Passphrase: {keyAsset.name}</h2>
          <button type="button" onClick={onClose} className="rounded p-1 text-text-muted hover:bg-hover">
            <X size={14} />
          </button>
        </header>
        <div className="space-y-3 px-5 py-4 text-[12px]">
          <p className="text-text-secondary">
            A passphrase é validada localmente contra a chave e armazenada exclusivamente no Keyring do SO.
          </p>
          <input
            type="password"
            autoFocus
            value={passphrase}
            onChange={(e) => setPassphrase(e.target.value)}
            autoComplete="new-password"
            placeholder="Nova passphrase (ou vazio para remover)"
            className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5"
          />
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
            className="rounded-[var(--radius-md)] border border-border-subtle bg-surface px-3 py-1.5 text-[12px]"
          >
            Cancelar
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => void handleSave()}
            className="rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-50"
          >
            Salvar no Keyring
          </button>
        </footer>
      </div>
    </div>
  );
}
