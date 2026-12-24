import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import {
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Copy,
  FilePlus2,
  Files,
  FileWarning,
  Loader2,
  MoreHorizontal,
  RefreshCw,
  ShieldCheck,
  TerminalSquare,
  X,
} from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { EnvGroupReport, EnvRepoReport } from '../types';

const COLLAPSE_KEY_LIMIT = 12;

interface EnvCheckPanelProps {
  groupId: string;
  onNotify: (kind: 'info' | 'success' | 'warning' | 'error', message: string) => void;
}

function statusBadge(rep: EnvRepoReport) {
  switch (rep.status) {
    case 'ok':
      return (
        <span className="inline-flex items-center gap-1 rounded-full border border-clean-border bg-clean-bg px-2 py-0.5 text-[10px] font-semibold text-clean-text">
          <CheckCircle2 size={11} />
          OK
        </span>
      );
    case 'missing':
      return (
        <span className="inline-flex items-center gap-1 rounded-full border border-danger-border bg-danger-bg px-2 py-0.5 text-[10px] font-semibold text-danger-text">
          <AlertCircle size={11} />
          {rep.missing_keys.length} ausente{rep.missing_keys.length > 1 ? 's' : ''}
        </span>
      );
    case 'extra':
      return (
        <span className="inline-flex items-center gap-1 rounded-full border border-info-border bg-info-bg px-2 py-0.5 text-[10px] font-semibold text-info-text">
          <AlertTriangle size={11} />
          {rep.extra_keys.length} extra{rep.extra_keys.length > 1 ? 's' : ''}
        </span>
      );
    case 'both':
      return (
        <span className="inline-flex items-center gap-1 rounded-full border border-warning-border bg-warning-bg px-2 py-0.5 text-[10px] font-semibold text-warning-text">
          <AlertTriangle size={11} />
          {rep.missing_keys.length} aus. · {rep.extra_keys.length} ext.
        </span>
      );
    case 'no_env':
      return (
        <span className="inline-flex items-center gap-1 rounded-full border border-danger-border bg-danger-bg px-2 py-0.5 text-[10px] font-semibold text-danger-text">
          <FileWarning size={11} />
          Sem .env
        </span>
      );
    case 'error':
      return (
        <span className="inline-flex items-center gap-1 rounded-full border border-danger-border bg-danger-bg px-2 py-0.5 text-[10px] font-semibold text-danger-text">
          <AlertCircle size={11} />
          Erro
        </span>
      );
    default:
      return (
        <span className="inline-flex items-center gap-1 rounded-full border border-border-subtle bg-elevated px-2 py-0.5 text-[10px] font-semibold text-text-muted">
          Sem .env.example
        </span>
      );
  }
}

export function EnvCheckPanel({ groupId, onNotify }: EnvCheckPanelProps) {
  const [report, setReport] = useState<EnvGroupReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [openingRepoId, setOpeningRepoId] = useState<string | null>(null);
  const [copyingRepoId, setCopyingRepoId] = useState<string | null>(null);
  const [openMenuRepoId, setOpenMenuRepoId] = useState<string | null>(null);
  const [expandedSections, setExpandedSections] = useState<Record<string, boolean>>({});
  const [createTarget, setCreateTarget] = useState<EnvRepoReport | null>(null);
  const [cloneSource, setCloneSource] = useState<EnvRepoReport | null>(null);
  const seqRef = useRef(0);

  useEffect(() => {
    if (!openMenuRepoId) return;
    function handlePointerDown(e: MouseEvent) {
      const target = e.target as HTMLElement | null;
      if (target?.closest(`[data-env-menu="${openMenuRepoId}"]`)) return;
      setOpenMenuRepoId(null);
    }
    function handleKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') setOpenMenuRepoId(null);
    }
    document.addEventListener('mousedown', handlePointerDown);
    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('mousedown', handlePointerDown);
      document.removeEventListener('keydown', handleKeyDown);
    };
  }, [openMenuRepoId]);

  function toggleSection(sectionKey: string) {
    setExpandedSections((prev) => ({ ...prev, [sectionKey]: !prev[sectionKey] }));
  }

  async function copySingleKey(key: string) {
    try {
      await navigator.clipboard.writeText(`${key}=`);
      onNotify('success', `${key}= copiada para a área de transferência.`);
    } catch {
      onNotify('error', 'Não foi possível copiar para a área de transferência.');
    }
  }

  const runCheck = useCallback(async () => {
    const seq = ++seqRef.current;
    setLoading(true);
    setError(null);
    try {
      const res = await api.checkGroupEnv(groupId);
      if (seq !== seqRef.current) return;
      setReport(res);
    } catch (err) {
      if (seq !== seqRef.current) return;
      setError(normalizeError(err));
    } finally {
      if (seq === seqRef.current) setLoading(false);
    }
  }, [groupId]);

  useEffect(() => {
    void runCheck();
  }, [runCheck]);

  async function copyMissingTemplate(rep: EnvRepoReport) {
    if (rep.missing_keys.length === 0) return;
    // Only key names with empty values — zero secret exposure.
    const template = rep.missing_keys.map((k) => `${k}=`).join('\n');
    try {
      await navigator.clipboard.writeText(template);
      onNotify('success', `${rep.missing_keys.length} chave(s) ausente(s) copiada(s) como template vazio.`);
    } catch {
      onNotify('error', 'Não foi possível copiar para a área de transferência.');
    }
  }

  async function copyEnvContent(rep: EnvRepoReport) {
    if (copyingRepoId === rep.repo_id) return;
    setCopyingRepoId(rep.repo_id);
    try {
      // Fetched strictly on demand for clipboard copy — never stored in React state or rendered.
      const content = await api.getRepoEnvContent(rep.repo_id, '.env');
      await navigator.clipboard.writeText(content);
      onNotify('success', `Conteúdo de ${rep.repo_name}/.env copiado para a área de transferência.`);
    } catch (err) {
      onNotify('error', normalizeError(err));
    } finally {
      setCopyingRepoId((cur) => (cur === rep.repo_id ? null : cur));
    }
  }

  async function handleOpenRepoIDE(repoId: string, repoName: string) {
    if (openingRepoId === repoId) return;
    setOpeningRepoId(repoId);
    try {
      const ide = await api.openRepoInIDE(repoId);
      onNotify('info', `${repoName} aberto em ${ide}.`);
    } catch (err) {
      onNotify('error', normalizeError(err));
    } finally {
      setOpeningRepoId((cur) => (cur === repoId ? null : cur));
    }
  }

  if (loading && !report) {
    return (
      <div className="flex items-center justify-center gap-2 py-12 text-[13px] text-text-secondary">
        <Loader2 size={16} className="animate-spin text-accent" />
        Comparando nomes das chaves .env...
      </div>
    );
  }

  if (error) {
    return (
      <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg p-4 text-[12px] text-danger-text">
        <div className="font-semibold">Erro ao verificar arquivos .env</div>
        <div className="mt-1">{error}</div>
        <button
          type="button"
          onClick={() => void runCheck()}
          className="mt-3 rounded-[var(--radius-md)] border border-danger-border bg-surface px-3 py-1 text-[11px] font-medium text-text-primary hover:bg-hover"
        >
          Tentar novamente
        </button>
      </div>
    );
  }

  if (!report || report.total_repos === 0) {
    return (
      <div className="flex flex-col items-center justify-center rounded-[var(--radius-lg)] border border-dashed border-border-strong bg-surface/50 px-6 py-12 text-center">
        <ShieldCheck size={26} strokeWidth={1.4} className="mb-2.5 text-text-muted" />
        <h3 className="text-[14px] font-semibold text-text-primary">Nenhum repositório neste grupo</h3>
        <p className="mt-1 max-w-md text-[12px] text-text-secondary">
          Adicione repositórios ao grupo para comparar as chaves de .env.example e .env local.
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--radius-md)] border border-border-subtle bg-surface px-4 py-3">
        <div className="flex flex-wrap items-center gap-4 text-[12px]">
          <div className="flex items-center gap-1.5 text-clean-text">
            <ShieldCheck size={15} />
            <span className="font-semibold">Zero Secret Exposure</span>
          </div>
          <span className="text-text-secondary">
            A comparação lê apenas os <strong className="text-text-primary">nomes das chaves</strong>. Criar, copiar ou clonar ocorre sob demanda com permissão <code className="tabular-mono">0600</code>, sem salvar valores no cofre ou logs.
          </span>
        </div>

        <button
          type="button"
          disabled={loading}
          onClick={() => void runCheck()}
          className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-1.5 text-[12px] font-medium text-text-primary hover:bg-hover disabled:opacity-50"
        >
          {loading ? <Loader2 size={13} className="animate-spin" /> : <RefreshCw size={13} />}
          Reverificar
        </button>
      </div>

      {/* Summary pills */}
      <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
        <SummaryCard label="Repositórios" value={report.total_repos} tone="neutral" />
        <SummaryCard label="OK" value={report.ok_count} tone="clean" />
        <SummaryCard label="Chaves ausentes" value={report.missing_total} tone={report.missing_total > 0 ? 'danger' : 'neutral'} />
        <SummaryCard label="Chaves extras" value={report.extra_total} tone={report.extra_total > 0 ? 'info' : 'neutral'} />
      </div>

      <div className="space-y-2.5">
        {report.repos.map((rep) => {
          const primaryAction: 'create' | 'copy_missing' | 'ide' = !rep.has_env
            ? 'create'
            : rep.missing_keys.length > 0
              ? 'copy_missing'
              : 'ide';
          const menuOpen = openMenuRepoId === rep.repo_id;

          return (
            <section
              key={rep.repo_id}
              className="rounded-[var(--radius-md)] border border-border-subtle bg-surface p-3.5"
            >
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-[13px] font-semibold text-text-primary" title={rep.local_path}>
                      {rep.repo_name}
                    </span>
                    {rep.role_label && (
                      <span className="rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[9.5px] font-semibold uppercase text-text-secondary">
                        {rep.role_label}
                      </span>
                    )}
                    {statusBadge(rep)}
                  </div>
                  <div className="tabular-mono mt-1 flex items-center gap-1.5 text-[11px] text-text-muted">
                    {rep.has_example && (
                      <>
                        <span>
                          {rep.example_file}: {rep.total_example}
                        </span>
                        <span aria-hidden="true">·</span>
                      </>
                    )}
                    <span>.env: {rep.has_env ? rep.total_env : 'ausente'}</span>
                  </div>
                </div>

                <div className="relative flex shrink-0 items-center gap-1.5" data-env-menu={rep.repo_id}>
                  {primaryAction === 'create' && (
                    <button
                      type="button"
                      onClick={() => setCreateTarget(rep)}
                      title="Criar um novo arquivo .env neste repositório"
                      className="inline-flex items-center gap-1.5 rounded-[var(--radius-sm)] border border-border-strong bg-elevated px-2.5 py-1 text-[11px] font-medium text-text-primary hover:bg-hover"
                    >
                      <FilePlus2 size={12} />
                      Novo .env
                    </button>
                  )}

                  {primaryAction === 'copy_missing' && (
                    <button
                      type="button"
                      onClick={() => void copyMissingTemplate(rep)}
                      title="Copiar nomes das chaves ausentes como CHAVE="
                      className="inline-flex items-center gap-1.5 rounded-[var(--radius-sm)] border border-border-strong bg-elevated px-2.5 py-1 text-[11px] font-medium text-text-primary hover:bg-hover"
                    >
                      <Copy size={12} />
                      Copiar ausentes
                    </button>
                  )}

                  {primaryAction === 'ide' && (
                    <button
                      type="button"
                      disabled={openingRepoId === rep.repo_id}
                      onClick={() => void handleOpenRepoIDE(rep.repo_id, rep.repo_name)}
                      title="Abrir este repositório na IDE"
                      className="inline-flex items-center gap-1.5 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2.5 py-1 text-[11px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary disabled:opacity-50"
                    >
                      {openingRepoId === rep.repo_id ? (
                        <Loader2 size={12} className="animate-spin" />
                      ) : (
                        <TerminalSquare size={12} />
                      )}
                      IDE
                    </button>
                  )}

                  <button
                    type="button"
                    aria-label={`Mais ações para ${rep.repo_name}`}
                    aria-expanded={menuOpen}
                    aria-haspopup="menu"
                    onClick={() => setOpenMenuRepoId(menuOpen ? null : rep.repo_id)}
                    className="inline-flex h-[26px] w-[26px] items-center justify-center rounded-[var(--radius-sm)] border border-border-subtle bg-elevated text-text-secondary hover:bg-hover hover:text-text-primary"
                  >
                    <MoreHorizontal size={14} />
                  </button>

                  {menuOpen && (
                    <div
                      role="menu"
                      className="elevated-panel absolute top-full right-0 mt-1 min-w-[168px] rounded-[var(--radius-md)] border border-border-strong bg-elevated p-1"
                      style={{ zIndex: 'var(--z-dropdown, 30)' }}
                    >
                      {primaryAction !== 'create' && (
                        <button
                          type="button"
                          role="menuitem"
                          onClick={() => {
                            setOpenMenuRepoId(null);
                            setCreateTarget(rep);
                          }}
                          className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-left text-[11.5px] text-text-primary hover:bg-hover"
                        >
                          <FilePlus2 size={13} className="text-text-secondary" />
                          Novo .env
                        </button>
                      )}

                      {rep.has_env && (
                        <button
                          type="button"
                          role="menuitem"
                          disabled={copyingRepoId === rep.repo_id}
                          onClick={() => {
                            setOpenMenuRepoId(null);
                            void copyEnvContent(rep);
                          }}
                          className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-left text-[11.5px] text-text-primary hover:bg-hover disabled:opacity-50"
                        >
                          {copyingRepoId === rep.repo_id ? (
                            <Loader2 size={13} className="animate-spin text-text-secondary" />
                          ) : (
                            <Copy size={13} className="text-text-secondary" />
                          )}
                          Copiar .env
                        </button>
                      )}

                      {(rep.has_env || rep.has_example) && (
                        <button
                          type="button"
                          role="menuitem"
                          onClick={() => {
                            setOpenMenuRepoId(null);
                            setCloneSource(rep);
                          }}
                          className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-left text-[11.5px] text-text-primary hover:bg-hover"
                        >
                          <Files size={13} className="text-text-secondary" />
                          Clonar
                        </button>
                      )}

                      {rep.missing_keys.length > 0 && primaryAction !== 'copy_missing' && (
                        <button
                          type="button"
                          role="menuitem"
                          onClick={() => {
                            setOpenMenuRepoId(null);
                            void copyMissingTemplate(rep);
                          }}
                          className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-left text-[11.5px] text-text-primary hover:bg-hover"
                        >
                          <Copy size={13} className="text-text-secondary" />
                          Copiar ausentes
                        </button>
                      )}

                      {primaryAction !== 'ide' && (
                        <button
                          type="button"
                          role="menuitem"
                          disabled={openingRepoId === rep.repo_id}
                          onClick={() => {
                            setOpenMenuRepoId(null);
                            void handleOpenRepoIDE(rep.repo_id, rep.repo_name);
                          }}
                          className="flex w-full items-center gap-2 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-left text-[11.5px] text-text-primary hover:bg-hover disabled:opacity-50"
                        >
                          {openingRepoId === rep.repo_id ? (
                            <Loader2 size={13} className="animate-spin text-text-secondary" />
                          ) : (
                            <TerminalSquare size={13} className="text-text-secondary" />
                          )}
                          Abrir na IDE
                        </button>
                      )}
                    </div>
                  )}
                </div>
              </div>

              {rep.error && (
                <div className="mt-2.5 rounded-[var(--radius-sm)] border border-danger-border bg-danger-bg px-2.5 py-1.5 text-[11px] text-danger-text">
                  {rep.error}
                </div>
              )}

              {rep.missing_keys.length > 0 && (
                <EnvKeyGrid
                  label={`Ausentes (${rep.missing_keys.length})`}
                  keys={rep.missing_keys}
                  tone="danger"
                  expanded={Boolean(expandedSections[`${rep.repo_id}:missing`])}
                  onToggle={() => toggleSection(`${rep.repo_id}:missing`)}
                  onCopyKey={(key) => void copySingleKey(key)}
                />
              )}

              {rep.extra_keys.length > 0 && (
                <EnvKeyGrid
                  label={`Extras (${rep.extra_keys.length})`}
                  tooltip={`Chaves presentes em .env que não constam em ${rep.example_file}`}
                  keys={rep.extra_keys}
                  tone="info"
                  expanded={Boolean(expandedSections[`${rep.repo_id}:extra`])}
                  onToggle={() => toggleSection(`${rep.repo_id}:extra`)}
                  onCopyKey={(key) => void copySingleKey(key)}
                />
              )}

              {rep.duplicate_keys && rep.duplicate_keys.length > 0 && (
                <EnvKeyGrid
                  label={`Duplicadas (${rep.duplicate_keys.length})`}
                  keys={rep.duplicate_keys}
                  tone="warning"
                  expanded={Boolean(expandedSections[`${rep.repo_id}:dup`])}
                  onToggle={() => toggleSection(`${rep.repo_id}:dup`)}
                  onCopyKey={(key) => void copySingleKey(key)}
                />
              )}
            </section>
          );
        })}
      </div>

      {createTarget && (
        <CreateEnvModal
          repo={createTarget}
          onClose={() => setCreateTarget(null)}
          onCreated={(filename) => {
            setCreateTarget(null);
            onNotify('success', `${createTarget.repo_name}/${filename} criado com permissão 0600.`);
            void runCheck();
          }}
        />
      )}

      {cloneSource && (
        <CloneEnvModal
          source={cloneSource}
          repos={report.repos}
          onClose={() => setCloneSource(null)}
          onCloned={(targetRepoName, dstName) => {
            setCloneSource(null);
            onNotify('success', `Clonado para ${targetRepoName}/${dstName} com permissão 0600.`);
            void runCheck();
          }}
        />
      )}
    </div>
  );
}

function CreateEnvModal({
  repo,
  onClose,
  onCreated,
}: {
  repo: EnvRepoReport;
  onClose: () => void;
  onCreated: (filename: string) => void;
}) {
  const [filename, setFilename] = useState(repo.has_env ? '.env.local' : '.env');
  const [content, setContent] = useState('');
  const [overwrite, setOverwrite] = useState(false);
  const [busy, setBusy] = useState(false);
  const [loadingExample, setLoadingExample] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleFillFromExample() {
    if (!repo.example_file) return;
    setLoadingExample(true);
    setError(null);
    try {
      const exampleContent = await api.getRepoEnvContent(repo.repo_id, repo.example_file);
      setContent(exampleContent);
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setLoadingExample(false);
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const targetName = filename.trim();
    if (!targetName) {
      setError('Informe o nome do arquivo.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.createRepoEnvFile(repo.repo_id, targetName, content, overwrite);
      onCreated(targetName);
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 p-6"
      style={{ zIndex: 'var(--z-modal)' }}
      role="dialog"
      aria-modal="true"
      aria-labelledby="create-env-title"
    >
      <div className="elevated-panel w-full max-w-lg rounded-[var(--radius-lg)] border border-border-strong bg-surface">
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3.5">
          <div>
            <h2 id="create-env-title" className="text-[15px] font-semibold text-text-primary">
              Novo .env — {repo.repo_name}
            </h2>
            <p className="text-[11px] text-text-muted">
              Gravado diretamente no repositório local com permissão restrita <code className="tabular-mono">0600</code>.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar"
          >
            <X size={16} />
          </button>
        </header>

        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4 p-5">
          {error && (
            <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text">
              {error}
            </div>
          )}

          <div>
            <label htmlFor="env-create-filename" className="mb-1 block text-[12px] font-medium text-text-primary">
              Nome do arquivo
            </label>
            <input
              id="env-create-filename"
              type="text"
              value={filename}
              onChange={(e) => setFilename(e.target.value)}
              placeholder=".env"
              autoComplete="off"
              spellCheck={false}
              className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-2 text-[12.5px] text-text-primary focus:border-accent focus:outline-none"
            />
          </div>

          <div>
            <div className="mb-1 flex items-center justify-between gap-2">
              <label htmlFor="env-create-content" className="text-[12px] font-medium text-text-primary">
                Conteúdo
              </label>
              {repo.has_example && (
                <button
                  type="button"
                  disabled={loadingExample}
                  onClick={() => void handleFillFromExample()}
                  className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2 py-0.5 text-[10.5px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary disabled:opacity-50"
                >
                  {loadingExample ? <Loader2 size={10} className="animate-spin" /> : <Copy size={10} />}
                  Usar {repo.example_file}
                </button>
              )}
            </div>
            <textarea
              id="env-create-content"
              rows={8}
              value={content}
              onChange={(e) => setContent(e.target.value)}
              placeholder={'PORT=3000\nDATABASE_URL='}
              autoComplete="off"
              spellCheck={false}
              className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-2 text-[12px] text-text-primary focus:border-accent focus:outline-none"
            />
          </div>

          <label className="flex items-center gap-2 text-[12px] text-text-secondary">
            <input
              type="checkbox"
              checked={overwrite}
              onChange={(e) => setOverwrite(e.target.checked)}
              className="h-3.5 w-3.5 rounded border-border-strong accent-[var(--color-accent)]"
            />
            Sobrescrever se o arquivo já existir
          </label>

          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={onClose}
              className="rounded-[var(--radius-md)] border border-border-subtle bg-elevated px-3.5 py-1.5 text-[12px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary"
            >
              Cancelar
            </button>
            <button
              type="submit"
              disabled={busy}
              className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-semibold text-white hover:opacity-90 disabled:opacity-50"
            >
              {busy && <Loader2 size={13} className="animate-spin" />}
              Criar arquivo
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}

function CloneEnvModal({
  source,
  repos,
  onClose,
  onCloned,
}: {
  source: EnvRepoReport;
  repos: EnvRepoReport[];
  onClose: () => void;
  onCloned: (targetRepoName: string, dstName: string) => void;
}) {
  const sourceFiles: string[] = [];
  if (source.has_env) sourceFiles.push('.env');
  if (source.has_example && source.example_file) sourceFiles.push(source.example_file);

  const initialSrc = sourceFiles[0] ?? '.env';
  const [srcName, setSrcName] = useState(initialSrc);
  const [dstRepoId, setDstRepoId] = useState(source.repo_id);
  const [dstName, setDstName] = useState(initialSrc === '.env' ? '.env.local' : '.env');
  const [overwrite, setOverwrite] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  function handleTargetRepoChange(nextRepoId: string) {
    setDstRepoId(nextRepoId);
    if (nextRepoId !== source.repo_id && dstName === '.env.local') {
      setDstName('.env');
    } else if (nextRepoId === source.repo_id && srcName === '.env' && dstName === '.env') {
      setDstName('.env.local');
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const targetName = dstName.trim();
    if (!targetName) {
      setError('Informe o nome do arquivo de destino.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.cloneRepoEnvFile(source.repo_id, srcName, dstRepoId, targetName, overwrite);
      const targetRepo = repos.find((r) => r.repo_id === dstRepoId);
      onCloned(targetRepo?.repo_name ?? dstRepoId, targetName);
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 p-6"
      style={{ zIndex: 'var(--z-modal)' }}
      role="dialog"
      aria-modal="true"
      aria-labelledby="clone-env-title"
    >
      <div className="elevated-panel w-full max-w-md rounded-[var(--radius-lg)] border border-border-strong bg-surface">
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3.5">
          <div>
            <h2 id="clone-env-title" className="text-[15px] font-semibold text-text-primary">
              Clonar .env — {source.repo_name}
            </h2>
            <p className="text-[11px] text-text-muted">
              Copia o arquivo para o mesmo ou outro repositório do grupo com permissão <code className="tabular-mono">0600</code>.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar"
          >
            <X size={16} />
          </button>
        </header>

        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4 p-5">
          {error && (
            <div className="rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text">
              {error}
            </div>
          )}

          <div>
            <label htmlFor="env-clone-src" className="mb-1 block text-[12px] font-medium text-text-primary">
              Arquivo de origem
            </label>
            <select
              id="env-clone-src"
              value={srcName}
              onChange={(e) => {
                const next = e.target.value;
                setSrcName(next);
                if (dstRepoId === source.repo_id && next === '.env' && dstName === '.env') {
                  setDstName('.env.local');
                } else if (next !== '.env' && dstName === '.env.local') {
                  setDstName('.env');
                }
              }}
              className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-2 text-[12.5px] text-text-primary focus:border-accent focus:outline-none"
            >
              {sourceFiles.map((f) => (
                <option key={f} value={f}>
                  {source.repo_name}/{f}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label htmlFor="env-clone-dst-repo" className="mb-1 block text-[12px] font-medium text-text-primary">
              Repositório de destino
            </label>
            <select
              id="env-clone-dst-repo"
              value={dstRepoId}
              onChange={(e) => handleTargetRepoChange(e.target.value)}
              className="w-full rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-2 text-[12.5px] text-text-primary focus:border-accent focus:outline-none"
            >
              {repos.map((r) => (
                <option key={r.repo_id} value={r.repo_id}>
                  {r.repo_name}
                  {r.repo_id === source.repo_id ? ' (mesmo repo)' : ''}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label htmlFor="env-clone-dst-name" className="mb-1 block text-[12px] font-medium text-text-primary">
              Nome do arquivo de destino
            </label>
            <input
              id="env-clone-dst-name"
              type="text"
              value={dstName}
              onChange={(e) => setDstName(e.target.value)}
              placeholder=".env.local"
              autoComplete="off"
              spellCheck={false}
              className="tabular-mono w-full rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-2 text-[12.5px] text-text-primary focus:border-accent focus:outline-none"
            />
          </div>

          <label className="flex items-center gap-2 text-[12px] text-text-secondary">
            <input
              type="checkbox"
              checked={overwrite}
              onChange={(e) => setOverwrite(e.target.checked)}
              className="h-3.5 w-3.5 rounded border-border-strong accent-[var(--color-accent)]"
            />
            Sobrescrever se o arquivo já existir
          </label>

          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={onClose}
              className="rounded-[var(--radius-md)] border border-border-subtle bg-elevated px-3.5 py-1.5 text-[12px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary"
            >
              Cancelar
            </button>
            <button
              type="submit"
              disabled={busy}
              className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-3.5 py-1.5 text-[12px] font-semibold text-white hover:opacity-90 disabled:opacity-50"
            >
              {busy && <Loader2 size={13} className="animate-spin" />}
              Clonar
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}

function EnvKeyGrid({
  label,
  tooltip,
  keys,
  tone,
  expanded,
  onToggle,
  onCopyKey,
}: {
  label: string;
  tooltip?: string;
  keys: string[];
  tone: 'danger' | 'info' | 'warning';
  expanded: boolean;
  onToggle: () => void;
  onCopyKey: (key: string) => void;
}) {
  const hasMore = keys.length > COLLAPSE_KEY_LIMIT;
  const visibleKeys = hasMore && !expanded ? keys.slice(0, COLLAPSE_KEY_LIMIT) : keys;

  const labelClass =
    tone === 'danger' ? 'text-danger-text' : tone === 'info' ? 'text-info-text' : 'text-warning-text';
  const dotClass =
    tone === 'danger' ? 'bg-danger-text' : tone === 'info' ? 'bg-info-text' : 'bg-warning-text';

  return (
    <div className="mt-3 border-t border-border-subtle pt-2.5">
      <div className="mb-1.5 flex items-center justify-between gap-2">
        <span className={`text-[11px] font-semibold ${labelClass}`} title={tooltip}>
          {label}
        </span>
        {hasMore && (
          <button
            type="button"
            onClick={onToggle}
            className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] px-1.5 py-0.5 text-[11px] font-medium text-text-secondary hover:bg-hover hover:text-text-primary"
          >
            {expanded ? (
              <>
                Mostrar menos
                <ChevronUp size={12} />
              </>
            ) : (
              <>
                Mostrar todas ({keys.length})
                <ChevronDown size={12} />
              </>
            )}
          </button>
        )}
      </div>

      <div className="grid grid-cols-1 gap-x-3 gap-y-0.5 sm:grid-cols-2 lg:grid-cols-3">
        {visibleKeys.map((key) => (
          <button
            key={key}
            type="button"
            onClick={() => onCopyKey(key)}
            title={`Clique para copiar ${key}=`}
            className="tabular-mono group flex min-w-0 items-center gap-2 rounded-[var(--radius-sm)] px-1.5 py-1 text-left text-[11.5px] text-text-secondary hover:bg-hover hover:text-text-primary"
          >
            <span className={`h-1.5 w-1.5 shrink-0 rounded-full opacity-80 ${dotClass}`} aria-hidden="true" />
            <span className="truncate">{key}</span>
          </button>
        ))}
      </div>
    </div>
  );
}

function SummaryCard({
  label,
  value,
  tone,
}: {
  label: string;
  value: number;
  tone: 'neutral' | 'clean' | 'danger' | 'info';
}) {
  const colorClass =
    tone === 'clean'
      ? 'text-clean-text'
      : tone === 'danger'
        ? 'text-danger-text'
        : tone === 'info'
          ? 'text-info-text'
          : 'text-text-primary';

  return (
    <div className="rounded-[var(--radius-md)] border border-border-subtle bg-surface px-3 py-2.5">
      <div className="text-[10.5px] font-semibold uppercase tracking-wide text-text-muted">{label}</div>
      <div className={`tabular-mono mt-0.5 text-[18px] font-semibold ${colorClass}`}>{value}</div>
    </div>
  );
}
