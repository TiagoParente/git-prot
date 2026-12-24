import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  FileKey2,
  History,
  KeyRound,
  Link2,
  Loader2,
  Pencil,
  Plus,
  Search,
  Server,
  ShieldAlert,
  TerminalSquare,
  Trash2,
  Upload,
} from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { KeyAsset, ServerProfile, SystemGroup } from '../types';
import { DeleteServerModal } from './DeleteServerModal';
import { ImportKeyModal, PassphraseModal } from './KeyModals';
import { ServerModal } from './ServerModal';

interface GlobalServersViewProps {
  workspaceId: string;
  groups: SystemGroup[];
  onOpenGroupServers: (groupId: string) => void;
  onOpenAudit: () => void;
  onServersCountChange?: (count: number) => void;
  onNotify: (kind: 'info' | 'success' | 'warning' | 'error', message: string) => void;
}

export function GlobalServersView({
  workspaceId,
  groups,
  onOpenGroupServers,
  onOpenAudit,
  onServersCountChange,
  onNotify,
}: GlobalServersViewProps) {
  const [servers, setServers] = useState<ServerProfile[]>([]);
  const [keys, setKeys] = useState<KeyAsset[]>([]);
  const [loading, setLoading] = useState(true);
  const [subTab, setSubTab] = useState<'servers' | 'keys'>('servers');

  const [search, setSearch] = useState('');
  const [envFilter, setEnvFilter] = useState<string>('all');
  const [onlyCritical, setOnlyCritical] = useState(false);
  const [onlyUnlinked, setOnlyUnlinked] = useState(false);

  const [showKeyModal, setShowKeyModal] = useState(false);
  const [serverModal, setServerModal] = useState<{ mode: 'create' | 'edit'; server?: ServerProfile } | null>(null);
  const [passphraseModalKey, setPassphraseModalKey] = useState<KeyAsset | null>(null);
  const [deletingServer, setDeletingServer] = useState<ServerProfile | null>(null);
  const [confirmDeleteKeyId, setConfirmDeleteKeyId] = useState<string | null>(null);
  const [linkingServerId, setLinkingServerId] = useState<string | null>(null);
  const [openingSSHId, setOpeningSSHId] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    try {
      const [srvList, keyList] = await Promise.all([
        api.listWorkspaceServers(workspaceId),
        api.listKeyAssets(workspaceId, ''),
      ]);
      setServers(srvList);
      setKeys(keyList);
      onServersCountChange?.(srvList.length);
    } catch (err) {
      onNotify('error', normalizeError(err));
    } finally {
      setLoading(false);
    }
  }, [onNotify, onServersCountChange, workspaceId]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const envOptions = useMemo(() => {
    const set = new Set<string>();
    for (const s of servers) {
      if (s.environment_label) set.add(s.environment_label);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b, 'pt-BR'));
  }, [servers]);

  const filteredServers = useMemo(() => {
    const q = search.trim().toLowerCase();
    return servers.filter((s) => {
      if (envFilter !== 'all' && s.environment_label !== envFilter) return false;
      if (onlyCritical && !s.is_critical) return false;
      if (onlyUnlinked && (s.linked_groups?.length ?? 0) > 0) return false;
      if (!q) return true;
      const inGroups = (s.linked_groups ?? []).some((g) => g.group_name.toLowerCase().includes(q));
      return (
        s.name.toLowerCase().includes(q) ||
        s.host.toLowerCase().includes(q) ||
        s.user.toLowerCase().includes(q) ||
        s.environment_label.toLowerCase().includes(q) ||
        inGroups
      );
    });
  }, [envFilter, onlyCritical, onlyUnlinked, search, servers]);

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

  async function handleQuickLink(serverId: string, groupId: string) {
    try {
      await api.linkServerToGroup(serverId, groupId, '', '');
      setLinkingServerId(null);
      await loadData();
      const gName = groups.find((g) => g.id === groupId)?.name ?? 'grupo';
      onNotify('success', `Servidor vinculado a "${gName}".`);
    } catch (err) {
      onNotify('error', normalizeError(err));
    }
  }

  async function handleDeleteServer(srv: ServerProfile, confirmText: string) {
    await api.deleteServerProfile(srv.id, confirmText);
    await loadData();
    onNotify('info', `Servidor "${srv.name}" excluído.`);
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

  return (
    <main className="flex min-w-0 flex-1 flex-col bg-canvas">
      {/* Cabeçalho */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border-subtle px-5 pt-4 pb-3">
        <div>
          <h1 className="flex items-center gap-2 text-[18px] font-semibold text-text-primary">
            <Server size={18} className="text-accent" />
            Servidores & SSH
          </h1>
          <p className="mt-0.5 text-[12px] text-text-secondary">
            Gerencie servidores compartilhados, veja projetos vinculados e importe chaves direto no cadastro.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={onOpenAudit}
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-subtle bg-elevated px-3 py-1.5 text-[12px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary"
          >
            <History size={13} />
            Auditoria
          </button>
          <button
            type="button"
            onClick={() => setShowKeyModal(true)}
            className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-1.5 text-[12px] font-medium text-text-primary hover:bg-hover"
          >
            <Upload size={13} />
            Importar Chave
          </button>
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

      {/* Sub-abas */}
      <div className="flex items-center gap-1 border-b border-border-subtle px-5">
        <button
          type="button"
          onClick={() => setSubTab('servers')}
          className={`-mb-px border-b-2 px-3 py-2.5 text-[12px] font-medium transition-colors ${
            subTab === 'servers' ? 'border-accent text-text-primary' : 'border-transparent text-text-secondary hover:text-text-primary'
          }`}
        >
          Servidores ({servers.length})
        </button>
        <button
          type="button"
          onClick={() => setSubTab('keys')}
          className={`-mb-px border-b-2 px-3 py-2.5 text-[12px] font-medium transition-colors ${
            subTab === 'keys' ? 'border-accent text-text-primary' : 'border-transparent text-text-secondary hover:text-text-primary'
          }`}
        >
          Chaves SSH ({keys.length})
        </button>
      </div>

      <div className="flex-1 overflow-y-auto p-5">
        {loading ? (
          <div className="flex items-center gap-2 py-10 text-[12px] text-text-muted">
            <Loader2 size={14} className="animate-spin" />
            Carregando servidores e chaves...
          </div>
        ) : subTab === 'servers' ? (
          <div className="space-y-4">
            {/* Barra de filtros */}
            <div className="flex flex-wrap items-center gap-2">
              <div className="relative min-w-[220px] flex-1 max-w-sm">
                <Search size={13} className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-text-muted" />
                <input
                  type="text"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Filtrar por nome, host, usuário ou projeto..."
                  className="w-full rounded-[var(--radius-md)] border border-border-subtle bg-surface py-1.5 pr-3 pl-8 text-[12px] text-text-primary placeholder:text-text-muted focus:border-border-strong"
                />
              </div>

              <div className="flex flex-wrap items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => setEnvFilter('all')}
                  className={`rounded-full border px-2.5 py-1 text-[11px] font-medium ${
                    envFilter === 'all'
                      ? 'border-accent bg-accent-subtle text-text-primary'
                      : 'border-border-subtle bg-surface text-text-secondary hover:bg-hover'
                  }`}
                >
                  Todos
                </button>
                {envOptions.map((env) => (
                  <button
                    key={env}
                    type="button"
                    onClick={() => setEnvFilter((cur) => (cur === env ? 'all' : env))}
                    className={`rounded-full border px-2.5 py-1 text-[11px] font-medium ${
                      envFilter === env
                        ? 'border-accent bg-accent-subtle text-text-primary'
                        : 'border-border-subtle bg-surface text-text-secondary hover:bg-hover'
                    }`}
                  >
                    {env}
                  </button>
                ))}
                <button
                  type="button"
                  onClick={() => setOnlyCritical((v) => !v)}
                  className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-[11px] font-medium ${
                    onlyCritical
                      ? 'border-danger-border bg-danger-bg text-danger-text'
                      : 'border-border-subtle bg-surface text-text-secondary hover:bg-hover'
                  }`}
                >
                  <ShieldAlert size={11} />
                  Críticos
                </button>
                <button
                  type="button"
                  onClick={() => setOnlyUnlinked((v) => !v)}
                  className={`rounded-full border px-2.5 py-1 text-[11px] font-medium ${
                    onlyUnlinked
                      ? 'border-warning-border bg-warning-bg text-warning-text'
                      : 'border-border-subtle bg-surface text-text-secondary hover:bg-hover'
                  }`}
                >
                  Sem vínculo
                </button>
              </div>
            </div>

            {filteredServers.length === 0 ? (
              <div className="flex flex-col items-center justify-center rounded-[var(--radius-lg)] border border-dashed border-border-strong bg-surface/50 px-6 py-12 text-center">
                <Server size={24} strokeWidth={1.4} className="mb-2 text-text-muted" />
                <p className="text-[13px] font-semibold text-text-primary">
                  {servers.length === 0 ? 'Nenhum servidor cadastrado neste workspace' : 'Nenhum servidor corresponde ao filtro'}
                </p>
                <p className="mt-1 max-w-md text-[12px] text-text-secondary">
                  {servers.length === 0
                    ? 'Cadastre um servidor uma única vez e vincule a quantos projetos precisar.'
                    : 'Ajuste os filtros ou a busca acima.'}
                </p>
                {servers.length === 0 && (
                  <button
                    type="button"
                    onClick={() => setServerModal({ mode: 'create' })}
                    className="mt-3 rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover"
                  >
                    Cadastrar primeiro servidor
                  </button>
                )}
              </div>
            ) : (
              <div className="overflow-x-auto rounded-[var(--radius-md)] border border-border-subtle bg-surface">
                <div className="divide-y divide-border-subtle">
                  {filteredServers.map((srv) => {
                    const linked = srv.linked_groups ?? [];
                    const availableGroups = groups.filter((g) => !linked.some((l) => l.group_id === g.id));
                    const isOpening = openingSSHId === srv.id;

                    return (
                      <div key={srv.id} className="flex flex-col gap-2.5 px-4 py-3.5 hover:bg-hover/40">
                        <div className="flex flex-wrap items-start justify-between gap-3">
                          <div className="min-w-0 space-y-1">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="text-[14px] font-semibold text-text-primary">{srv.name}</span>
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
                            </div>

                            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11.5px] text-text-secondary">
                              <span className="tabular-mono">
                                {srv.user}@{srv.host}:{srv.port}
                              </span>
                              <span className="inline-flex items-center gap-1 text-text-muted">
                                <KeyRound size={11} />
                                {srv.key_asset_name || 'ssh-agent'}
                              </span>
                            </div>
                          </div>

                          <div className="flex shrink-0 items-center gap-1.5">
                            <button
                              type="button"
                              disabled={isOpening}
                              onClick={() => void handleOpenSSH(srv)}
                              className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-2.5 py-1.5 text-[11.5px] font-medium text-text-primary hover:bg-hover disabled:opacity-50"
                            >
                              {isOpening ? <Loader2 size={12} className="animate-spin" /> : <TerminalSquare size={12} />}
                              Abrir SSH
                            </button>
                            <button
                              type="button"
                              onClick={() => setServerModal({ mode: 'edit', server: srv })}
                              title="Editar servidor e vínculos"
                              className="rounded-[var(--radius-md)] border border-border-subtle bg-elevated p-1.5 text-text-muted hover:bg-hover hover:text-text-primary"
                            >
                              <Pencil size={13} />
                            </button>
                            <button
                              type="button"
                              onClick={() => setDeletingServer(srv)}
                              title="Excluir servidor"
                              className="rounded-[var(--radius-md)] border border-border-subtle bg-elevated p-1.5 text-text-muted hover:border-danger-border hover:text-danger-text"
                            >
                              <Trash2 size={13} />
                            </button>
                          </div>
                        </div>

                        {/* Projetos vinculados */}
                        <div className="flex flex-wrap items-center gap-1.5">
                          {linked.length === 0 ? (
                            <span className="text-[11px] text-text-muted">Nenhum projeto vinculado</span>
                          ) : (
                            linked.map((lnk) => (
                              <button
                                key={lnk.group_id}
                                type="button"
                                onClick={() => onOpenGroupServers(lnk.group_id)}
                                title={`Abrir servidores de ${lnk.group_name}`}
                                className="inline-flex items-center gap-1.5 rounded-full border border-border-subtle bg-canvas px-2.5 py-0.5 text-[11px] text-text-primary hover:border-accent"
                              >
                                <span
                                  className="h-2 w-2 rounded-full"
                                  style={{ backgroundColor: lnk.group_color || 'var(--border-strong)' }}
                                />
                                {lnk.group_name}
                              </button>
                            ))
                          )}

                          {availableGroups.length > 0 &&
                            (linkingServerId === srv.id ? (
                              <select
                                autoFocus
                                defaultValue=""
                                onBlur={() => setLinkingServerId(null)}
                                onChange={(e) => {
                                  if (e.target.value) void handleQuickLink(srv.id, e.target.value);
                                }}
                                className="rounded-full border border-accent bg-canvas px-2 py-0.5 text-[11px]"
                              >
                                <option value="" disabled>
                                  Escolher projeto...
                                </option>
                                {availableGroups.map((g) => (
                                  <option key={g.id} value={g.id}>
                                    {g.name}
                                  </option>
                                ))}
                              </select>
                            ) : (
                              <button
                                type="button"
                                onClick={() => setLinkingServerId(srv.id)}
                                className="inline-flex items-center gap-1 rounded-full border border-dashed border-border-strong px-2 py-0.5 text-[10.5px] text-text-muted hover:border-accent hover:text-text-primary"
                              >
                                <Link2 size={10} />
                                Vincular projeto
                              </button>
                            ))}
                        </div>
                      </div>
                    );
                  })}
                </div>
              </div>
            )}
          </div>
        ) : (
          /* Sub-aba Chaves SSH */
          <div className="space-y-3">
            {keys.length === 0 ? (
              <div className="rounded-[var(--radius-md)] border border-dashed border-border-subtle bg-surface/50 px-4 py-10 text-center text-[12px] text-text-muted">
                Nenhuma chave privada importada neste workspace.
              </div>
            ) : (
              <div className="overflow-x-auto rounded-[var(--radius-md)] border border-border-subtle bg-surface">
                <div className="divide-y divide-border-subtle">
                  {keys.map((k) => (
                    <div key={k.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-[12px]">
                      <div className="flex min-w-0 items-center gap-2.5">
                        <FileKey2 size={16} className="shrink-0 text-accent" />
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="font-medium text-text-primary">{k.name}</span>
                            <span className="rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[9.5px] font-semibold uppercase text-text-secondary">
                              {k.key_type}
                            </span>
                            <span className="rounded-full border border-border-subtle bg-canvas px-1.5 py-0.5 text-[9.5px] text-text-muted">
                              {k.group_id ? 'Exclusiva de grupo' : 'Compartilhada'}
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
          </div>
        )}
      </div>

      {showKeyModal && (
        <ImportKeyModal
          workspaceId={workspaceId}
          onClose={() => setShowKeyModal(false)}
          onImported={async (name) => {
            await loadData();
            onNotify('success', `Chave "${name}" cifrada e salva no cofre.`);
          }}
        />
      )}

      {serverModal && (
        <ServerModal
          mode={serverModal.mode}
          workspaceId={workspaceId}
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

      {deletingServer && (
        <DeleteServerModal
          server={deletingServer}
          onClose={() => setDeletingServer(null)}
          onConfirm={handleDeleteServer}
        />
      )}
    </main>
  );
}
