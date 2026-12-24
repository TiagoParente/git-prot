import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  FileKey2,
  History,
  KeyRound,
  Link2,
  Loader2,
  Pencil,
  Play,
  Plus,
  Server,
  ShieldAlert,
  TerminalSquare,
  Trash2,
  Unlink,
  Upload,
  X,
} from 'lucide-react';
import { api, normalizeError, onWailsEvent } from '../api/client';
import type {
  DeployDoneEvent,
  DeployLogEvent,
  KeyAsset,
  ServerProfile,
  SystemGroup,
} from '../types';
import { CriticalDeployModal } from './CriticalDeployModal';
import { DeployLogDrawer, type DeploySessionView } from './DeployLogDrawer';
import { ImportKeyModal, PassphraseModal } from './KeyModals';
import { ServerModal } from './ServerModal';

interface ServersPanelProps {
  workspaceId: string;
  groupId: string;
  groupName: string;
  groups: SystemGroup[];
  onOpenAudit: () => void;
  onOpenGlobalServers: () => void;
  onNotify: (kind: 'info' | 'success' | 'warning' | 'error', message: string) => void;
}

export function ServersPanel({
  workspaceId,
  groupId,
  groupName,
  groups,
  onOpenAudit,
  onOpenGlobalServers,
  onNotify,
}: ServersPanelProps) {
  const [servers, setServers] = useState<ServerProfile[]>([]);
  const [allWorkspaceServers, setAllWorkspaceServers] = useState<ServerProfile[]>([]);
  const [keys, setKeys] = useState<KeyAsset[]>([]);
  const [loading, setLoading] = useState(true);

  const [showKeyModal, setShowKeyModal] = useState(false);
  const [showLinkModal, setShowLinkModal] = useState(false);
  const [editingLinkServer, setEditingLinkServer] = useState<ServerProfile | null>(null);
  const [serverModal, setServerModal] = useState<{ mode: 'create' | 'edit'; server?: ServerProfile } | null>(null);
  const [passphraseModalKey, setPassphraseModalKey] = useState<KeyAsset | null>(null);
  const [criticalDeployServer, setCriticalDeployServer] = useState<ServerProfile | null>(null);
  const [confirmDeleteKeyId, setConfirmDeleteKeyId] = useState<string | null>(null);
  const [openingSSHId, setOpeningSSHId] = useState<string | null>(null);
  const [deploySession, setDeploySession] = useState<DeploySessionView | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const [srvList, wsSrvList, keyList] = await Promise.all([
        api.listServerProfiles(groupId),
        api.listWorkspaceServers(workspaceId),
        api.listKeyAssets(workspaceId, groupId),
      ]);
      setServers(srvList);
      setAllWorkspaceServers(wsSrvList);
      setKeys(keyList);
    } catch (err) {
      onNotify('error', normalizeError(err));
    } finally {
      setLoading(false);
    }
  }, [groupId, onNotify, workspaceId]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  // Listen to real-time deploy log & completion events emitted by Go backend.
  useEffect(() => {
    const offLog = onWailsEvent<DeployLogEvent>('deploy:log', (ev) => {
      setDeploySession((cur) => {
        if (!cur || cur.runId !== ev.run_id) return cur;
        const nextLines = cur.lines.length >= 2000 ? [...cur.lines.slice(-1999), ev] : [...cur.lines, ev];
        return { ...cur, lines: nextLines };
      });
    });

    const offDone = onWailsEvent<DeployDoneEvent>('deploy:done', (ev) => {
      setDeploySession((cur) => {
        if (!cur || cur.runId !== ev.run_id) return cur;
        const mappedStatus =
          ev.status === 'success' ? 'success' : ev.status === 'cancelled' ? 'cancelled' : 'failed';
        return {
          ...cur,
          status: mappedStatus,
          exitCode: ev.exit_code,
          error: ev.error,
          done: ev,
        };
      });
      if (ev.status === 'success') {
        onNotify('success', 'Deploy finalizado com sucesso (Exit 0).');
      } else if (ev.status === 'cancelled') {
        onNotify('warning', 'Deploy cancelado.');
      } else {
        onNotify('error', ev.error || `Deploy falhou (Exit ${ev.exit_code}).`);
      }
    });

    return () => {
      offLog();
      offDone();
    };
  }, [onNotify]);

  const unlinkedServers = useMemo(() => {
    const linkedSet = new Set(servers.map((s) => s.id));
    return allWorkspaceServers.filter((s) => !linkedSet.has(s.id));
  }, [allWorkspaceServers, servers]);

  async function handleOpenSSH(server: ServerProfile) {
    setOpeningSSHId(server.id);
    try {
      await api.openServerSSH(server.id);
      onNotify('info', `Terminal SSH aberto para ${server.user}@${server.host}.`);
    } catch (err) {
      onNotify('error', normalizeError(err));
    } finally {
      setOpeningSSHId(null);
    }
  }

  async function launchDeploy(server: ServerProfile, confirmText: string) {
    const res = await api.startDeployForGroup(server.id, groupId, confirmText);
    setDeploySession({
      runId: res.run_id,
      serverId: server.id,
      serverName: server.name,
      envLabel: server.environment_label,
      status: 'running',
      lines: [],
    });
  }

  async function handleClickDeploy(server: ServerProfile) {
    if (!server.deploy_cmd.trim()) {
      onNotify('warning', 'Configure um comando de deploy neste servidor ou vínculo antes de executar.');
      return;
    }
    if (server.is_critical) {
      setCriticalDeployServer(server);
      return;
    }
    try {
      await launchDeploy(server, '');
    } catch (err) {
      onNotify('error', normalizeError(err));
    }
  }

  async function handleCancelDeploy(runId: string) {
    try {
      await api.cancelDeploy(runId);
    } catch (err) {
      onNotify('error', normalizeError(err));
    }
  }

  async function handleDeleteKey(k: KeyAsset) {
    try {
      await api.deleteKeyAsset(k.id);
      setConfirmDeleteKeyId(null);
      await loadData();
      onNotify('info', `Chave "${k.name}" removida do cofre.`);
    } catch (err) {
      onNotify('error', normalizeError(err));
    }
  }

  async function handleUnlinkServer(s: ServerProfile) {
    try {
      await api.unlinkServerFromGroup(s.id, groupId);
      await loadData();
      onNotify('info', `"${s.name}" desvinculado de ${groupName} (servidor mantido em Servidores).`);
    } catch (err) {
      onNotify('error', normalizeError(err));
    }
  }

  const keyMap = useMemo(() => new Map(keys.map((k) => [k.id, k])), [keys]);

  if (loading) {
    return (
      <div className="flex items-center gap-2 py-10 text-[12px] text-text-muted">
        <Loader2 size={14} className="animate-spin" />
        Carregando servidores e chaves do cofre...
      </div>
    );
  }

  return (
    <div className="space-y-5">
      {/* Cabeçalho de ações */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-[14px] font-semibold text-text-primary">Servidores & SSH de {groupName}</h2>
          <p className="text-[12px] text-text-secondary">
            Vincule servidores compartilhados ou cadastre um novo importando a chave SSH no mesmo passo.{' '}
            <button
              type="button"
              onClick={onOpenGlobalServers}
              className="font-medium text-accent hover:underline"
            >
              Ver todos os servidores
            </button>
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={onOpenAudit}
            title="Abrir trilha de auditoria local"
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-subtle bg-elevated px-3 py-1.5 text-[12px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary"
          >
            <History size={13} />
            Auditoria
          </button>
          <button
            type="button"
            onClick={() => setShowKeyModal(true)}
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-subtle bg-elevated px-3 py-1.5 text-[12px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary"
          >
            <Upload size={13} />
            Importar Chave
          </button>
          {unlinkedServers.length > 0 && (
            <button
              type="button"
              onClick={() => setShowLinkModal(true)}
              className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-1.5 text-[12px] font-medium text-text-primary hover:bg-hover"
            >
              <Link2 size={13} />
              Vincular Existente
            </button>
          )}
          <button
            type="button"
            onClick={() => setServerModal({ mode: 'create' })}
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-3 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover"
          >
            <Plus size={13} />
            Novo Servidor
          </button>
        </div>
      </div>

      {/* Painel de Deploy em Tempo Real */}
      {deploySession && (
        <DeployLogDrawer
          session={deploySession}
          onCancel={(runId) => void handleCancelDeploy(runId)}
          onClose={() => setDeploySession(null)}
        />
      )}

      {/* Lista de Servidores */}
      <section className="space-y-2.5">
        <h3 className="text-[11px] font-semibold uppercase tracking-wider text-text-muted">
          Servidores Vinculados ({servers.length})
        </h3>

        {servers.length === 0 ? (
          <div className="flex flex-col items-center justify-center rounded-[var(--radius-lg)] border border-dashed border-border-strong bg-surface/50 px-6 py-10 text-center">
            <Server size={24} strokeWidth={1.4} className="mb-2 text-text-muted" />
            <p className="text-[13px] font-semibold text-text-primary">Nenhum servidor vinculado a {groupName}</p>
            <p className="mt-1 max-w-md text-[12px] text-text-secondary">
              {unlinkedServers.length > 0
                ? 'Vincule um servidor já cadastrado no workspace ou crie um novo importando a chave direto no formulário.'
                : 'Cadastre seu servidor e importe a chave privada (.pem / SSH) no mesmo passo.'}
            </p>
            <div className="mt-3 flex items-center gap-2">
              {unlinkedServers.length > 0 && (
                <button
                  type="button"
                  onClick={() => setShowLinkModal(true)}
                  className="rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3.5 py-1.5 text-[12px] font-medium text-text-primary hover:bg-hover"
                >
                  Vincular existente
                </button>
              )}
              <button
                type="button"
                onClick={() => setServerModal({ mode: 'create' })}
                className="rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover"
              >
                Novo servidor
              </button>
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
            {servers.map((srv) => {
              const linkedKey = srv.key_asset_id ? keyMap.get(srv.key_asset_id) : undefined;
              const isOpening = openingSSHId === srv.id;
              const isShared = (srv.linked_groups?.length ?? 0) > 1;
              return (
                <div
                  key={srv.id}
                  className={`flex flex-col justify-between rounded-[var(--radius-md)] border bg-surface p-4 ${
                    srv.is_critical ? 'border-danger-border' : 'border-border-subtle'
                  }`}
                >
                  <div>
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="truncate text-[14px] font-semibold text-text-primary">{srv.name}</span>
                          {srv.is_critical ? (
                            <span className="inline-flex items-center gap-1 rounded-full border border-danger-border bg-danger-bg px-2 py-0.5 text-[10px] font-semibold text-danger-text">
                              <ShieldAlert size={11} />
                              {srv.environment_label}
                            </span>
                          ) : (
                            <span className="rounded-full border border-warning-border bg-warning-bg px-2 py-0.5 text-[10px] font-semibold text-warning-text">
                              {srv.environment_label}
                            </span>
                          )}
                          {isShared && (
                            <span
                              className="rounded-full border border-border-subtle bg-elevated px-2 py-0.5 text-[10px] text-text-muted"
                              title={`Compartilhado com: ${(srv.linked_groups ?? []).map((g) => g.group_name).join(', ')}`}
                            >
                              {srv.linked_groups.length} projetos
                            </span>
                          )}
                        </div>
                        <p className="tabular-mono mt-1 truncate text-[12px] text-text-secondary">
                          {srv.user}@{srv.host}:{srv.port}
                        </p>
                      </div>

                      <div className="flex shrink-0 items-center gap-1">
                        <button
                          type="button"
                          onClick={() => setServerModal({ mode: 'edit', server: srv })}
                          title="Editar servidor"
                          className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
                        >
                          <Pencil size={13} />
                        </button>
                        <button
                          type="button"
                          onClick={() => void handleUnlinkServer(srv)}
                          title={`Desvincular de ${groupName} (não apaga o servidor)`}
                          className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-warning-text"
                        >
                          <Unlink size={13} />
                        </button>
                      </div>
                    </div>

                    <div className="mt-2.5 flex items-center gap-1.5 text-[11.5px] text-text-muted">
                      <KeyRound size={12} className="shrink-0" />
                      {linkedKey ? (
                        <span className="truncate" title={linkedKey.fingerprint}>
                          {linkedKey.name} · <span className="tabular-mono">{linkedKey.fingerprint.slice(0, 22)}...</span>
                        </span>
                      ) : (
                        <span>ssh-agent padrão do SO</span>
                      )}
                    </div>

                    {srv.deploy_cmd ? (
                      <div className="mt-2.5 flex items-center gap-1.5">
                        <pre className="tabular-mono min-w-0 flex-1 truncate rounded-[var(--radius-sm)] border border-border-subtle bg-canvas px-2.5 py-1.5 text-[11px] text-text-secondary">
                          $ {srv.deploy_cmd}
                        </pre>
                        <button
                          type="button"
                          onClick={() => setEditingLinkServer(srv)}
                          title="Editar comando de deploy deste projeto"
                          className="shrink-0 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2 py-1.5 text-[10.5px] text-text-muted hover:text-text-primary"
                        >
                          Ajustar
                        </button>
                      </div>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setEditingLinkServer(srv)}
                        className="mt-2.5 text-[11px] text-accent hover:underline"
                      >
                        + Definir comando de deploy para {groupName}
                      </button>
                    )}

                    {srv.notes && <p className="mt-2 line-clamp-2 text-[11.5px] text-text-muted">{srv.notes}</p>}
                  </div>

                  <div className="mt-3.5 flex items-center justify-end gap-2 border-t border-border-subtle pt-3">
                    <button
                      type="button"
                      disabled={isOpening}
                      onClick={() => void handleOpenSSH(srv)}
                      className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-1.5 text-[11.5px] font-medium text-text-primary hover:bg-hover disabled:opacity-50"
                    >
                      {isOpening ? <Loader2 size={12} className="animate-spin" /> : <TerminalSquare size={12} />}
                      Abrir SSH
                    </button>
                    <button
                      type="button"
                      disabled={!srv.deploy_cmd.trim()}
                      title={srv.deploy_cmd.trim() ? 'Executar comando de deploy' : 'Defina um comando de deploy para este projeto'}
                      onClick={() => void handleClickDeploy(srv)}
                      className={`inline-flex items-center gap-1.5 rounded-[var(--radius-md)] px-3 py-1.5 text-[11.5px] font-semibold transition-opacity disabled:cursor-not-allowed disabled:opacity-45 ${
                        srv.is_critical
                          ? 'border border-danger-border bg-danger-bg text-danger-text hover:opacity-90'
                          : 'bg-accent text-white hover:bg-accent-hover'
                      }`}
                    >
                      <Play size={12} />
                      Deploy
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* Cofre de Chaves (.pem / SSH) */}
      <section className="space-y-2.5">
        <h3 className="text-[11px] font-semibold uppercase tracking-wider text-text-muted">
          Cofre de Chaves ({keys.length})
        </h3>

        {keys.length === 0 ? (
          <div className="rounded-[var(--radius-md)] border border-dashed border-border-subtle bg-surface/50 px-4 py-6 text-center text-[12px] text-text-muted">
            Nenhuma chave privada importada neste sistema/workspace.
          </div>
        ) : (
          <div className="overflow-x-auto rounded-[var(--radius-md)] border border-border-subtle bg-surface">
            <div className="divide-y divide-border-subtle">
              {keys.map((k) => (
                <div key={k.id} className="flex flex-wrap items-center justify-between gap-3 px-3.5 py-2.5 text-[12px]">
                  <div className="flex min-w-0 items-center gap-2.5">
                    <FileKey2 size={16} className="shrink-0 text-accent" />
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-medium text-text-primary">{k.name}</span>
                        <span className="rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[9.5px] font-semibold uppercase text-text-secondary">
                          {k.key_type}
                        </span>
                        <span className="rounded-full border border-border-subtle bg-canvas px-1.5 py-0.5 text-[9.5px] text-text-muted">
                          {k.group_id ? 'Exclusiva deste grupo' : 'Compartilhada'}
                        </span>
                        {k.has_passphrase && (
                          <span className="rounded-full border border-clean-border bg-clean-bg px-1.5 py-0.5 text-[9.5px] font-medium text-clean-text">
                            Passphrase no Keyring
                          </span>
                        )}
                      </div>
                      <div className="tabular-mono mt-0.5 truncate text-[11px] text-text-muted">
                        {k.fingerprint}
                        {k.linked_servers > 0 && ` · ${k.linked_servers} servidor(es): ${(k.server_names ?? []).join(', ')}`}
                      </div>
                    </div>
                  </div>

                  <div className="flex shrink-0 items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => setPassphraseModalKey(k)}
                      className="rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2 py-1 text-[11px] text-text-secondary hover:bg-hover hover:text-text-primary"
                    >
                      Passphrase
                    </button>
                    {confirmDeleteKeyId === k.id ? (
                      <div className="flex items-center gap-1">
                        <button
                          type="button"
                          onClick={() => void handleDeleteKey(k)}
                          className="rounded-[var(--radius-sm)] border border-danger-border bg-danger-bg px-2 py-1 text-[11px] font-medium text-danger-text"
                        >
                          Confirmar
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmDeleteKeyId(null)}
                          className="rounded-[var(--radius-sm)] border border-border-subtle px-2 py-1 text-[11px] text-text-muted"
                        >
                          Cancelar
                        </button>
                      </div>
                    ) : (
                      <button
                        type="button"
                        disabled={k.linked_servers > 0}
                        title={
                          k.linked_servers > 0
                            ? `Vinculada a: ${(k.server_names ?? []).join(', ')}. Desvincule antes de excluir.`
                            : 'Excluir chave do cofre'
                        }
                        onClick={() => setConfirmDeleteKeyId(k.id)}
                        className="rounded-[var(--radius-sm)] border border-border-subtle bg-elevated p-1 text-text-muted hover:border-danger-border hover:text-danger-text disabled:cursor-not-allowed disabled:opacity-40"
                      >
                        <Trash2 size={13} />
                      </button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </section>

      {showKeyModal && (
        <ImportKeyModal
          workspaceId={workspaceId}
          defaultGroupId={groupId}
          defaultGroupName={groupName}
          onClose={() => setShowKeyModal(false)}
          onImported={async (name) => {
            await loadData();
            onNotify('success', `Chave "${name}" cifrada e salva no cofre.`);
          }}
        />
      )}

      {showLinkModal && (
        <LinkExistingServerModal
          groupId={groupId}
          groupName={groupName}
          candidates={unlinkedServers}
          onClose={() => setShowLinkModal(false)}
          onLinked={async (name) => {
            await loadData();
            onNotify('success', `Servidor "${name}" vinculado a ${groupName}.`);
          }}
        />
      )}

      {editingLinkServer && (
        <EditLinkCommandModal
          server={editingLinkServer}
          groupId={groupId}
          groupName={groupName}
          onClose={() => setEditingLinkServer(null)}
          onSaved={async () => {
            await loadData();
            onNotify('success', `Comando de ${groupName} atualizado.`);
          }}
        />
      )}

      {serverModal && (
        <ServerModal
          mode={serverModal.mode}
          workspaceId={workspaceId}
          defaultGroupId={groupId}
          initial={serverModal.server}
          keys={keys}
          groups={groups}
          onClose={() => setServerModal(null)}
          onSaved={async (name) => {
            await loadData();
            onNotify('success', `Servidor "${name}" salvo.`);
          }}
        />
      )}

      {passphraseModalKey && (
        <PassphraseModal
          keyAsset={passphraseModalKey}
          onClose={() => setPassphraseModalKey(null)}
          onSaved={async () => {
            await loadData();
            onNotify('success', 'Passphrase atualizada no Keyring do SO.');
          }}
        />
      )}

      {criticalDeployServer && (
        <CriticalDeployModal
          groupName={groupName}
          server={criticalDeployServer}
          onClose={() => setCriticalDeployServer(null)}
          onConfirm={(confirmText) => launchDeploy(criticalDeployServer, confirmText)}
        />
      )}
    </div>
  );
}

function LinkExistingServerModal({
  groupId,
  groupName,
  candidates,
  onClose,
  onLinked,
}: {
  groupId: string;
  groupName: string;
  candidates: ServerProfile[];
  onClose: () => void;
  onLinked: (name: string) => Promise<void>;
}) {
  const [selectedId, setSelectedId] = useState(candidates[0]?.id ?? '');
  const [deployCmd, setDeployCmd] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleLink() {
    if (!selectedId) return;
    setBusy(true);
    setError(null);
    try {
      await api.linkServerToGroup(selectedId, groupId, deployCmd.trim(), '');
      const srv = candidates.find((c) => c.id === selectedId);
      await onLinked(srv?.name ?? 'servidor');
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
        aria-label="Vincular servidor existente"
      >
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3">
          <h2 className="text-[14px] font-semibold text-text-primary">Vincular Servidor a {groupName}</h2>
          <button type="button" onClick={onClose} className="rounded p-1 text-text-muted hover:bg-hover">
            <X size={14} />
          </button>
        </header>

        <div className="space-y-3 px-5 py-4 text-[12px]">
          <div>
            <label className="mb-1 block text-text-secondary">Servidor</label>
            <select
              value={selectedId}
              onChange={(e) => setSelectedId(e.target.value)}
              className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5"
            >
              {candidates.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name} ({s.environment_label}) · {s.user}@{s.host}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="mb-1 block text-text-secondary">
              Comando de deploy específico para {groupName} (opcional)
            </label>
            <textarea
              rows={2}
              value={deployCmd}
              onChange={(e) => setDeployCmd(e.target.value)}
              placeholder="Deixe vazio para usar o comando padrão do servidor"
              className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5 text-[11.5px]"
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
            className="rounded-[var(--radius-md)] border border-border-subtle bg-surface px-3 py-1.5 text-[12px]"
          >
            Cancelar
          </button>
          <button
            type="button"
            disabled={busy || !selectedId}
            onClick={() => void handleLink()}
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-50"
          >
            {busy && <Loader2 size={12} className="animate-spin" />}
            Vincular
          </button>
        </footer>
      </div>
    </div>
  );
}

function EditLinkCommandModal({
  server,
  groupId,
  groupName,
  onClose,
  onSaved,
}: {
  server: ServerProfile;
  groupId: string;
  groupName: string;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const link = (server.linked_groups ?? []).find((l) => l.group_id === groupId);
  const [deployCmd, setDeployCmd] = useState(link?.deploy_cmd ?? server.link_deploy_cmd ?? '');
  const [notes, setNotes] = useState(link?.notes ?? '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSave() {
    setBusy(true);
    setError(null);
    try {
      await api.linkServerToGroup(server.id, groupId, deployCmd.trim(), notes.trim());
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
        className="elevated-panel w-full max-w-md overflow-hidden rounded-[var(--radius-lg)] border border-border-strong bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Comando de deploy do projeto"
      >
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3">
          <h2 className="text-[14px] font-semibold text-text-primary">
            Deploy de {groupName} em {server.name}
          </h2>
          <button type="button" onClick={onClose} className="rounded p-1 text-text-muted hover:bg-hover">
            <X size={14} />
          </button>
        </header>

        <div className="space-y-3 px-5 py-4 text-[12px]">
          <div>
            <label className="mb-1 block text-text-secondary">Comando de deploy deste projeto</label>
            <textarea
              rows={3}
              autoFocus
              value={deployCmd}
              onChange={(e) => setDeployCmd(e.target.value)}
              placeholder={server.default_deploy_cmd || 'cd /var/www/app && docker compose up -d --build'}
              className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-2.5 py-1.5 text-[11.5px]"
            />
          </div>
          <div>
            <label className="mb-1 block text-text-secondary">Notas específicas (opcional)</label>
            <input
              type="text"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              placeholder="Ex.: Porta interna 3001"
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
            Salvar
          </button>
        </footer>
      </div>
    </div>
  );
}
