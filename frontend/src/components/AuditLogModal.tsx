import { useCallback, useEffect, useState } from 'react';
import { CloudDownload, History, KeyRound, Loader2, RefreshCw, Rocket, Settings, Sparkles, TerminalSquare, X } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { AuditLogEntry } from '../types';

interface AuditLogModalProps {
  groupId?: string | null;
  groupName?: string | null;
  defaultOnlyCurrentGroup?: boolean;
  onClose: () => void;
}

const ACTION_LABELS: Record<string, string> = {
  'group.delete': 'Grupo excluído',
  'cli.open': 'CLI de IA aberto',
  'key.import': 'Chave importada',
  'key.delete': 'Chave removida',
  'key.passphrase_update': 'Passphrase atualizada',
  'prefs.update': 'Preferências atualizadas',
  'repo.clone': 'Clone do GitHub',
  'ssh.open': 'Sessão SSH aberta',
  'deploy.start': 'Deploy iniciado',
  'deploy.success': 'Deploy concluído',
  'deploy.failed': 'Deploy falhou',
  'deploy.cancelled': 'Deploy cancelado',
};

function formatDateTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('pt-BR', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

function statusBadge(status: string, exitCode: number | null) {
  if (status === 'ok') {
    return (
      <span className="tabular-mono rounded-full border border-clean-border bg-clean-bg px-2 py-0.5 text-[10px] font-semibold text-clean-text">
        {exitCode !== null ? `OK (${exitCode})` : 'OK'}
      </span>
    );
  }
  if (status === 'partial') {
    return (
      <span className="tabular-mono rounded-full border border-warning-border bg-warning-bg px-2 py-0.5 text-[10px] font-semibold text-warning-text">
        Parcial
      </span>
    );
  }
  if (status === 'cancelled') {
    return (
      <span className="tabular-mono rounded-full border border-warning-border bg-warning-bg px-2 py-0.5 text-[10px] font-semibold text-warning-text">
        Cancelado
      </span>
    );
  }
  if (status === 'started') {
    return (
      <span className="tabular-mono rounded-full border border-info-border bg-info-bg px-2 py-0.5 text-[10px] font-semibold text-info-text">
        Iniciado
      </span>
    );
  }
  return (
    <span className="tabular-mono rounded-full border border-danger-border bg-danger-bg px-2 py-0.5 text-[10px] font-semibold text-danger-text">
      {exitCode !== null ? `Erro (${exitCode})` : 'Erro'}
    </span>
  );
}

function CategoryIcon({ category }: { category: string }) {
  if (category === 'key') return <KeyRound size={13} className="text-warning-text" />;
  if (category === 'ssh') return <TerminalSquare size={13} className="text-info-text" />;
  if (category === 'ai_cli') return <Sparkles size={13} className="text-accent" />;
  if (category === 'git') return <CloudDownload size={13} className="text-clean-text" />;
  if (category === 'settings') return <Settings size={13} className="text-text-secondary" />;
  return <Rocket size={13} className="text-accent" />;
}

export function AuditLogModal({ groupId, groupName, defaultOnlyCurrentGroup = true, onClose }: AuditLogModalProps) {
  const [category, setCategory] = useState<'all' | 'key' | 'ssh' | 'deploy' | 'git' | 'ai_cli' | 'settings'>('all');
  const [onlyCurrentGroup, setOnlyCurrentGroup] = useState(Boolean(groupId) && defaultOnlyCurrentGroup);
  const [entries, setEntries] = useState<AuditLogEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const loadLogs = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const targetGroup = onlyCurrentGroup && groupId ? groupId : '';
      const list = await api.listAuditLogs(targetGroup, category, 200);
      setEntries(list);
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setLoading(false);
    }
  }, [category, groupId, onlyCurrentGroup]);

  useEffect(() => {
    void loadLogs();
  }, [loadLogs]);

  const filters: { id: 'all' | 'key' | 'ssh' | 'deploy' | 'git' | 'ai_cli' | 'settings'; label: string }[] = [
    { id: 'all', label: 'Todos' },
    { id: 'deploy', label: 'Deploy' },
    { id: 'git', label: 'Git' },
    { id: 'ai_cli', label: 'IA CLI' },
    { id: 'ssh', label: 'SSH' },
    { id: 'key', label: 'Chaves' },
    { id: 'settings', label: 'Configurações' },
  ];

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/60 p-6"
      style={{ zIndex: 'var(--z-modal)' }}
      onClick={onClose}
    >
      <div
        className="elevated-panel flex max-h-[82vh] w-full max-w-4xl flex-col rounded-[var(--radius-lg)] border border-border-strong bg-surface"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Trilha de auditoria local"
      >
        <div className="flex items-center justify-between border-b border-border-subtle px-5 py-3.5">
          <div className="flex items-center gap-2">
            <History size={16} className="text-accent" />
            <div>
              <h2 className="text-[15px] font-semibold text-text-primary">Trilha de Auditoria Local</h2>
              <p className="text-[11px] text-text-muted">
                Histórico criptografado no SQLCipher (sem senhas, chaves ou tokens).
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar auditoria"
          >
            <X size={16} />
          </button>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border-subtle bg-sidebar px-5 py-2.5">
          <div className="flex items-center gap-1">
            {filters.map((f) => (
              <button
                key={f.id}
                type="button"
                onClick={() => setCategory(f.id)}
                className={`rounded-[var(--radius-sm)] px-2.5 py-1 text-[11.5px] font-medium transition-colors ${
                  category === f.id
                    ? 'bg-selected text-text-primary border border-border-selected'
                    : 'border border-transparent text-text-secondary hover:bg-hover hover:text-text-primary'
                }`}
              >
                {f.label}
              </button>
            ))}
          </div>

          <div className="flex items-center gap-3">
            {groupId && (
              <label className="flex cursor-pointer items-center gap-1.5 text-[11.5px] text-text-secondary">
                <input
                  type="checkbox"
                  checked={onlyCurrentGroup}
                  onChange={(e) => setOnlyCurrentGroup(e.target.checked)}
                />
                Apenas {groupName || 'grupo atual'}
              </label>
            )}
            <button
              type="button"
              disabled={loading}
              onClick={() => void loadLogs()}
              className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2.5 py-1 text-[11px] text-text-secondary hover:bg-hover hover:text-text-primary disabled:opacity-50"
            >
              {loading ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
              Atualizar
            </button>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-4">
          {error && (
            <div className="mb-3 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text">
              {error}
            </div>
          )}

          {loading && entries.length === 0 ? (
            <div className="flex items-center justify-center gap-2 py-12 text-[12px] text-text-muted">
              <Loader2 size={15} className="animate-spin" />
              Carregando histórico...
            </div>
          ) : entries.length === 0 ? (
            <div className="rounded-[var(--radius-md)] border border-dashed border-border-subtle py-12 text-center text-[12px] text-text-muted">
              Nenhum evento registrado para este filtro ainda.
            </div>
          ) : (
            <div className="overflow-x-auto rounded-[var(--radius-md)] border border-border-subtle bg-canvas">
              <table className="w-full text-left text-[12px]">
                <thead className="border-b border-border-subtle bg-sidebar text-[10.5px] font-semibold uppercase tracking-wide text-text-muted">
                  <tr>
                    <th className="px-3 py-2">Data/Hora</th>
                    <th className="px-3 py-2">Ação</th>
                    <th className="px-3 py-2">Grupo</th>
                    <th className="px-3 py-2">Alvo / Servidor</th>
                    <th className="px-3 py-2">Status</th>
                    <th className="px-3 py-2">Detalhe</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border-subtle">
                  {entries.map((entry) => (
                    <tr key={entry.id} className="hover:bg-hover">
                      <td className="tabular-mono whitespace-nowrap px-3 py-2 text-[11px] text-text-muted">
                        {formatDateTime(entry.created_at)}
                      </td>
                      <td className="whitespace-nowrap px-3 py-2">
                        <span className="inline-flex items-center gap-1.5 font-medium text-text-primary">
                          <CategoryIcon category={entry.category} />
                          {ACTION_LABELS[entry.action] || entry.action}
                        </span>
                      </td>
                      <td className="whitespace-nowrap px-3 py-2 text-text-secondary">
                        {entry.group_name || '—'}
                      </td>
                      <td className="px-3 py-2 text-text-primary">
                        <div className="font-medium">{entry.server_name || entry.target_name || '—'}</div>
                        {entry.server_name && entry.target_name && (
                          <div className="tabular-mono text-[10.5px] text-text-muted">{entry.target_name}</div>
                        )}
                      </td>
                      <td className="whitespace-nowrap px-3 py-2">
                        {statusBadge(entry.status, entry.exit_code)}
                      </td>
                      <td className="tabular-mono max-w-[260px] truncate px-3 py-2 text-[11px] text-text-muted" title={entry.detail}>
                        {entry.detail || '—'}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
