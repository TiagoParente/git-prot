import { useEffect, useRef, useState } from 'react';
import { AlertTriangle, FileText, FolderGit2, KeyRound, Loader2, Server, ShieldAlert, Trash2, X } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { KeyAsset, Repository, ServerProfile, SystemGroup } from '../types';

export type ExclusiveKeyDeleteAction = 'share' | 'delete';

interface DeleteGroupModalProps {
  group: SystemGroup;
  repos: Repository[];
  onClose: () => void;
  onConfirm: (group: SystemGroup, confirmText: string, keyAction: ExclusiveKeyDeleteAction | '') => Promise<void>;
}

const MAX_ITEM_PREVIEW = 5;

export function DeleteGroupModal({ group, repos, onClose, onConfirm }: DeleteGroupModalProps) {
  const [typed, setTyped] = useState('');
  const [keyAction, setKeyAction] = useState<ExclusiveKeyDeleteAction | ''>('');
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const [loadingImpact, setLoadingImpact] = useState(true);
  const [docsCount, setDocsCount] = useState<number | null>(null);
  const [servers, setServers] = useState<ServerProfile[] | null>(null);
  const [exclusiveKeys, setExclusiveKeys] = useState<KeyAsset[] | null>(null);
  const [impactFailed, setImpactFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setLoadingImpact(true);
    setImpactFailed(false);

    Promise.all([
      api.listNoteDocs(group.id),
      api.listServerProfiles(group.id),
      api.listKeyAssets(group.workspace_id, group.id),
    ])
      .then(([docs, serverList, keyList]) => {
        if (cancelled) return;
        setDocsCount(docs.length);
        setServers(serverList);
        setExclusiveKeys(keyList.filter((k) => k.group_id === group.id));
      })
      .catch(() => {
        if (cancelled) return;
        setDocsCount(null);
        setServers(null);
        setExclusiveKeys(null);
        setImpactFailed(true);
      })
      .finally(() => {
        if (!cancelled) setLoadingImpact(false);
      });

    return () => {
      cancelled = true;
    };
  }, [group.id, group.workspace_id]);

  useEffect(() => {
    function handleKeyDown(e: KeyboardEvent) {
      if (e.key !== 'Escape') return;
      e.preventDefault();
      e.stopPropagation();
      if (!busyRef.current) {
        onClose();
      }
    }
    window.addEventListener('keydown', handleKeyDown, true);
    return () => window.removeEventListener('keydown', handleKeyDown, true);
  }, [onClose]);

  const repoCount = Math.max(group.repo_count, repos.length);
  const hasRepos = repoCount > 0;
  const hasDocs = (docsCount ?? 0) > 0;
  const serverList = servers ?? [];
  const criticalServers = serverList.filter((s) => s.is_critical);
  const hasServers = serverList.length > 0;
  const keyList = exclusiveKeys ?? [];
  const hasExclusiveKeys = keyList.length > 0;

  const hasCascadeData = hasDocs || hasServers || hasExclusiveKeys || impactFailed;
  const requiresTypedConfirmation = hasRepos || hasCascadeData;
  const requiresKeyChoice = hasExclusiveKeys;

  const trimmed = typed.trim();
  const nameMatches = trimmed === group.name.trim();
  const keyChoiceReady = !requiresKeyChoice || keyAction === 'share' || keyAction === 'delete';
  const canConfirm = !busy && !loadingImpact && keyChoiceReady && (!requiresTypedConfirmation || nameMatches);

  const previewRepos = repos.slice(0, MAX_ITEM_PREVIEW);
  const remainingRepos = Math.max(0, repoCount - previewRepos.length);
  const previewKeys = keyList.slice(0, MAX_ITEM_PREVIEW);
  const remainingKeys = Math.max(0, keyList.length - previewKeys.length);

  async function handleConfirm() {
    if (!canConfirm || busyRef.current) return;
    busyRef.current = true;
    setBusy(true);
    setError(null);
    try {
      await onConfirm(group, trimmed, hasExclusiveKeys ? keyAction : '');
      onClose();
    } catch (err) {
      setError(normalizeError(err));
      busyRef.current = false;
      setBusy(false);
    }
  }

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/65 px-6"
      style={{ zIndex: 'var(--z-modal)' }}
      onClick={() => {
        if (!busyRef.current) onClose();
      }}
    >
      <div
        className="elevated-panel flex max-h-[85vh] w-full max-w-md flex-col overflow-hidden rounded-[var(--radius-lg)] border border-danger-border bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="delete-group-modal-title"
      >
        <header className="flex shrink-0 items-start justify-between gap-3 border-b border-danger-border/60 bg-danger-bg px-5 py-3.5">
          <div className="flex items-center gap-2.5 text-danger-text">
            <AlertTriangle size={19} className="shrink-0" />
            <div className="min-w-0">
              <h2 id="delete-group-modal-title" className="text-[14px] font-semibold">
                {hasRepos ? 'Excluir grupo com repositórios' : 'Excluir grupo'}
              </h2>
              <p className="flex items-center gap-1.5 truncate text-[11.5px] opacity-90">
                <span
                  className="h-2 w-2 shrink-0 rounded-full"
                  style={{ backgroundColor: group.color || 'var(--border-strong)' }}
                />
                <span className="truncate font-medium">{group.name}</span>
              </p>
            </div>
          </div>
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-danger-text hover:bg-black/10 disabled:opacity-40"
            aria-label="Fechar modal"
          >
            <X size={15} />
          </button>
        </header>

        <div className="space-y-3.5 overflow-y-auto px-5 py-4 text-[12.5px]">
          <p className="text-text-secondary">
            Você está prestes a excluir o grupo <strong className="text-text-primary">{group.name}</strong>.{' '}
            <span className="text-text-muted">Nenhum arquivo ou pasta do disco será apagado.</span>
          </p>

          {loadingImpact && (
            <div className="flex items-center gap-2 rounded-[var(--radius-md)] border border-border-subtle bg-sidebar px-3 py-2 text-[12px] text-text-muted">
              <Loader2 size={13} className="animate-spin" />
              Verificando itens vinculados ao grupo...
            </div>
          )}

          {hasRepos && (
            <div className="space-y-2 rounded-[var(--radius-md)] border border-warning-border bg-warning-bg p-3 text-[12px]">
              <div className="flex items-center gap-1.5 font-semibold text-warning-text">
                <FolderGit2 size={14} className="shrink-0" />
                <span>
                  {repoCount === 1
                    ? '1 repositório será movido para Sem Grupo'
                    : `${repoCount} repositórios serão movidos para Sem Grupo`}
                </span>
              </div>
              {previewRepos.length > 0 && (
                <ul className="space-y-1 pl-5 text-[11.5px] text-text-primary">
                  {previewRepos.map((repo) => (
                    <li key={repo.id} className="list-disc truncate">
                      {repo.name}
                    </li>
                  ))}
                  {remainingRepos > 0 && (
                    <li className="list-none text-text-muted">
                      e mais {remainingRepos} {remainingRepos === 1 ? 'repositório' : 'repositórios'}...
                    </li>
                  )}
                </ul>
              )}
            </div>
          )}

          {!loadingImpact && (hasDocs || hasServers) && (
            <div className="space-y-1.5 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg p-3 text-[12px] text-danger-text">
              <p className="font-semibold">Itens excluídos permanentemente do cofre:</p>
              <ul className="space-y-1 text-[11.5px] text-text-primary">
                {hasDocs && (
                  <li className="flex items-center gap-1.5">
                    <FileText size={12} className="shrink-0 text-danger-text" />
                    <span>
                      <strong>{docsCount}</strong> {docsCount === 1 ? 'doc/runbook' : 'docs/runbooks'}
                    </span>
                  </li>
                )}
                {hasServers && (
                  <li className="flex items-center gap-1.5">
                    <Server size={12} className="shrink-0 text-warning-text" />
                    <span>
                      <strong>{serverList.length}</strong>{' '}
                      {serverList.length === 1
                        ? 'servidor será apenas desvinculado (mantido em Servidores)'
                        : 'servidores serão apenas desvinculados (mantidos em Servidores)'}
                    </span>
                  </li>
                )}
              </ul>
              {criticalServers.length > 0 && (
                <div className="mt-1.5 space-y-1 rounded-[var(--radius-sm)] border border-danger-border/70 bg-surface/60 p-2 text-[11.5px]">
                  <p className="flex items-center gap-1 font-semibold text-danger-text">
                    <ShieldAlert size={13} className="shrink-0" />
                    Inclui {criticalServers.length === 1 ? 'servidor crítico' : `${criticalServers.length} servidores críticos`}:
                  </p>
                  <ul className="space-y-0.5 pl-4 text-text-primary">
                    {criticalServers.map((srv) => (
                      <li key={srv.id} className="list-disc truncate">
                        <strong>{srv.name}</strong> ({srv.environment_label})
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          )}

          {!loadingImpact && hasExclusiveKeys && (
            <div className="space-y-2 rounded-[var(--radius-md)] border border-warning-border bg-warning-bg p-3 text-[12px]">
              <div className="flex items-center gap-1.5 font-semibold text-warning-text">
                <KeyRound size={14} className="shrink-0" />
                <span>
                  {keyList.length === 1
                    ? '1 chave SSH exclusiva deste grupo'
                    : `${keyList.length} chaves SSH exclusivas deste grupo`}
                </span>
              </div>
              <ul className="space-y-0.5 pl-5 text-[11.5px] text-text-primary">
                {previewKeys.map((key) => (
                  <li key={key.id} className="list-disc truncate">
                    {key.name}
                  </li>
                ))}
                {remainingKeys > 0 && (
                  <li className="list-none text-text-muted">
                    e mais {remainingKeys} {remainingKeys === 1 ? 'chave' : 'chaves'}...
                  </li>
                )}
              </ul>
              <fieldset className="space-y-1.5 pt-1 text-[11.5px] text-text-primary">
                <legend className="mb-1 font-medium text-text-secondary">
                  Escolha o destino das chaves exclusivas:
                </legend>
                <label className="flex cursor-pointer items-start gap-2 rounded-[var(--radius-sm)] border border-border-subtle bg-surface/80 px-2.5 py-2 hover:bg-hover">
                  <input
                    type="radio"
                    name="delete-group-key-action"
                    value="share"
                    disabled={busy}
                    checked={keyAction === 'share'}
                    onChange={() => setKeyAction('share')}
                    className="mt-0.5"
                  />
                  <span>
                    <strong className="block">Manter como compartilhada no workspace</strong>
                    <span className="text-text-muted">
                      Qualquer outro grupo deste workspace poderá vincular esta(s) chave(s).
                    </span>
                  </span>
                </label>
                <label className="flex cursor-pointer items-start gap-2 rounded-[var(--radius-sm)] border border-danger-border/60 bg-surface/80 px-2.5 py-2 hover:bg-hover">
                  <input
                    type="radio"
                    name="delete-group-key-action"
                    value="delete"
                    disabled={busy}
                    checked={keyAction === 'delete'}
                    onChange={() => setKeyAction('delete')}
                    className="mt-0.5"
                  />
                  <span>
                    <strong className="block text-danger-text">Excluir do cofre e do Keyring</strong>
                    <span className="text-text-muted">
                      Remove permanentemente o arquivo cifrado (.gpk) e a passphrase salva.
                    </span>
                  </span>
                </label>
              </fieldset>
            </div>
          )}

          {!loadingImpact && impactFailed && (
            <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text">
              Não foi possível consultar a contagem exata. Docs/runbooks, perfis de servidor e chaves exclusivas
              vinculados a este grupo podem ser afetados permanentemente.
            </div>
          )}

          {!loadingImpact && requiresTypedConfirmation && (
            <div>
              <label htmlFor="delete-group-confirm-input" className="mb-1 block text-[12px] text-text-secondary">
                Para confirmar, digite{' '}
                <code className="tabular-mono rounded-[var(--radius-sm)] bg-elevated px-1 py-0.5 font-semibold text-text-primary">
                  {group.name}
                </code>
                :
              </label>
              <input
                id="delete-group-confirm-input"
                type="text"
                autoFocus
                disabled={busy}
                value={typed}
                onChange={(e) => setTyped(e.target.value)}
                placeholder={group.name}
                className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-1.5 text-[12.5px] text-text-primary placeholder:text-text-muted disabled:opacity-50"
              />
            </div>
          )}

          {error && (
            <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text">
              {error}
            </div>
          )}
        </div>

        <footer className="flex shrink-0 items-center justify-end gap-2 border-t border-border-subtle bg-sidebar px-5 py-3">
          <button
            type="button"
            disabled={busy}
            onClick={onClose}
            className="rounded-[var(--radius-md)] border border-border-subtle bg-surface px-3.5 py-1.5 text-[12px] text-text-secondary hover:bg-hover hover:text-text-primary disabled:opacity-40"
          >
            Cancelar
          </button>
          <button
            type="button"
            disabled={!canConfirm}
            onClick={() => void handleConfirm()}
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-4 py-1.5 text-[12px] font-semibold text-danger-text transition-opacity hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-40"
          >
            {busy ? <Loader2 size={13} className="animate-spin" /> : <Trash2 size={13} />}
            {busy ? 'Excluindo...' : 'Excluir grupo'}
          </button>
        </footer>
      </div>
    </div>
  );
}
