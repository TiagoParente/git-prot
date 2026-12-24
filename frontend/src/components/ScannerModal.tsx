import { useState } from 'react';
import { ArrowUp, FolderOpen, FolderSearch, GitBranch, Loader2, X } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { ImportRepoInput, ImportResult } from '../types';
import { FolderPickerModal, getParentDir } from './FolderPickerModal';

interface EditableScanRow {
  selected: boolean;
  name: string;
  local_path: string;
  remote_url: string;
  current_branch: string;
  group_name: string;
  role_label: string;
  already_registered: boolean;
}

interface ScannerModalProps {
  workspaceId: string;
  workspaceName: string;
  onClose: () => void;
  onImported: (result: ImportResult) => Promise<void>;
}

export function ScannerModal({ workspaceId, workspaceName, onClose, onImported }: ScannerModalProps) {
  const [rootPath, setRootPath] = useState('');
  const [showFolderPicker, setShowFolderPicker] = useState(false);
  const [scanning, setScanning] = useState(false);
  const [importing, setImporting] = useState(false);
  const [durationMs, setDurationMs] = useState<number | null>(null);
  const [warnings, setWarnings] = useState<string[]>([]);
  const [rows, setRows] = useState<EditableScanRow[]>([]);
  const [error, setError] = useState<string | null>(null);

  const selectedCount = rows.filter((r) => r.selected && !r.already_registered).length;

  function handleBrowse() {
    setError(null);
    setShowFolderPicker(true);
  }

  function handleParentFolder() {
    const parent = getParentDir(rootPath);
    if (!parent || parent === rootPath) return;
    setRootPath(parent);
    void runScan(parent);
  }

  async function runScan(targetPath: string) {
    const clean = targetPath.trim();
    if (!clean) {
      setError('Informe ou selecione uma pasta raiz para escanear.');
      return;
    }
    setScanning(true);
    setError(null);
    setWarnings([]);
    try {
      const res = await api.scanDirectory(clean);
      setRootPath(res.root_path);
      setDurationMs(res.duration_ms);
      setWarnings(res.warnings ?? []);
      setRows(
        res.repos.map((r) => ({
          selected: !r.already_registered,
          name: r.name,
          local_path: r.local_path,
          remote_url: r.remote_url,
          current_branch: r.current_branch,
          group_name: r.suggested_group,
          role_label: r.suggested_role,
          already_registered: r.already_registered,
        })),
      );
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setScanning(false);
    }
  }

  function updateRow(idx: number, patch: Partial<EditableScanRow>) {
    setRows((prev) => prev.map((row, i) => (i === idx ? { ...row, ...patch } : row)));
  }

  function toggleAll(checked: boolean) {
    setRows((prev) => prev.map((row) => (row.already_registered ? row : { ...row, selected: checked })));
  }

  async function handleImport() {
    const payload: ImportRepoInput[] = rows
      .filter((r) => r.selected && !r.already_registered)
      .map((r) => ({
        workspace_id: workspaceId,
        local_path: r.local_path,
        name: r.name.trim() || r.local_path.split('/').pop() || 'repo',
        group_name: r.group_name.trim(),
        role_label: r.role_label.trim(),
        color: '',
        tags: r.role_label.trim() ? [r.role_label.trim()] : [],
        remote_url: r.remote_url,
        default_branch: r.current_branch,
      }));

    if (payload.length === 0) return;

    setImporting(true);
    setError(null);
    try {
      const res = await api.importRepositories(payload);
      await onImported(res);
      onClose();
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setImporting(false);
    }
  }

  const parentDir = getParentDir(rootPath);
  const canGoUp = Boolean(parentDir && parentDir !== rootPath.trim());

  const allSelectableSelected =
    rows.some((r) => !r.already_registered) && rows.every((r) => r.already_registered || r.selected);

  return (
    <div
      className="fixed inset-0 flex items-center justify-center bg-black/55 p-6"
      style={{ zIndex: 'var(--z-modal)' }}
      role="dialog"
      aria-modal="true"
      aria-labelledby="scanner-title"
    >
      <div className="elevated-panel flex max-h-[85vh] w-full max-w-4xl flex-col overflow-hidden rounded-[var(--radius-lg)] border border-border-strong bg-surface">
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3.5">
          <div>
            <h2 id="scanner-title" className="text-[15px] font-semibold text-text-primary">
              Escanear pasta de repositórios
            </h2>
            <p className="text-[12px] text-text-secondary">
              Importando para o workspace <strong className="text-text-primary">{workspaceName}</strong> · detecta{' '}
              <span className="tabular-mono">.git</span> e sugere grupos por prefixo.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1.5 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar scanner"
          >
            <X size={16} />
          </button>
        </header>

        <div className="border-b border-border-subtle bg-sidebar px-5 py-3">
          <div className="flex items-center gap-2">
            <input
              type="text"
              value={rootPath}
              onChange={(e) => setRootPath(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') void runScan(rootPath);
              }}
              placeholder="/home/usuario/projetos/interativa"
              className="tabular-mono flex-1 rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-2 text-[12px] text-text-primary placeholder:text-text-muted"
            />
            <button
              type="button"
              onClick={handleParentFolder}
              disabled={scanning || !canGoUp}
              title={canGoUp ? `Subir para ${parentDir}` : 'Já está na pasta raiz'}
              aria-label="Subir para pasta pai"
              className="inline-flex h-[34px] w-[34px] shrink-0 items-center justify-center rounded-[var(--radius-md)] border border-border-strong bg-elevated text-text-secondary hover:bg-hover hover:text-text-primary disabled:cursor-not-allowed disabled:opacity-40"
            >
              <ArrowUp size={14} />
            </button>
            <button
              type="button"
              onClick={handleBrowse}
              disabled={scanning}
              className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-2 text-[12px] font-medium text-text-primary hover:bg-hover disabled:opacity-50"
            >
              <FolderOpen size={14} />
              Procurar
            </button>
            <button
              type="button"
              onClick={() => void runScan(rootPath)}
              disabled={scanning || !rootPath.trim()}
              className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-3.5 py-2 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-50"
            >
              {scanning ? <Loader2 size={14} className="animate-spin" /> : <FolderSearch size={14} />}
              {scanning ? 'Escaneando...' : 'Escanear'}
            </button>
          </div>
          {error && (
            <div className="mt-2.5 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-2 text-[12px] text-danger-text">
              {error}
            </div>
          )}
          {warnings.length > 0 && (
            <div className="mt-2 rounded-[var(--radius-md)] border border-warning-border bg-warning-bg px-3 py-1.5 text-[11px] text-warning-text">
              {warnings.length} diretório(s) ignorado(s) por permissão ou erro de leitura.
            </div>
          )}
        </div>

        <div className="flex-1 overflow-auto p-5">
          {rows.length === 0 ? (
            <div className="flex flex-col items-center justify-center rounded-[var(--radius-md)] border border-dashed border-border-strong py-12 text-center">
              <FolderSearch size={28} className="mb-2.5 text-text-muted" strokeWidth={1.4} />
              <p className="text-[13px] font-medium text-text-primary">
                {durationMs === null ? 'Selecione uma pasta raiz para iniciar' : 'Nenhum repositório Git encontrado'}
              </p>
              <p className="mt-1 text-[12px] text-text-muted">
                {durationMs === null
                  ? 'Os repositórios encontrados aparecerão aqui para revisão antes de importar.'
                  : `Varredura concluída em ${durationMs} ms.`}
              </p>
            </div>
          ) : (
            <div className="space-y-3">
              <div className="flex items-center justify-between text-[12px] text-text-secondary">
                <span>
                  {rows.length} repositório(s) encontrado(s) em{' '}
                  <span className="tabular-mono text-text-primary">{durationMs} ms</span>
                </span>
                <label className="flex cursor-pointer items-center gap-2 text-text-secondary">
                  <input
                    type="checkbox"
                    checked={allSelectableSelected}
                    onChange={(e) => toggleAll(e.target.checked)}
                    className="h-3.5 w-3.5 accent-[var(--accent-primary)]"
                  />
                  Selecionar todos os novos
                </label>
              </div>

              <div className="overflow-hidden rounded-[var(--radius-md)] border border-border-subtle">
                <table className="w-full border-collapse text-left text-[12px]">
                  <thead className="bg-sidebar text-[11px] font-semibold uppercase tracking-wide text-text-muted">
                    <tr>
                      <th className="w-9 px-3 py-2" />
                      <th className="px-3 py-2">Repositório</th>
                      <th className="px-3 py-2">Grupo sugerido</th>
                      <th className="w-32 px-3 py-2">Papel (livre)</th>
                      <th className="px-3 py-2">Branch</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border-subtle bg-surface">
                    {rows.map((row, idx) => (
                      <tr
                        key={row.local_path}
                        className={row.already_registered ? 'opacity-55' : 'hover:bg-hover'}
                      >
                        <td className="px-3 py-2 align-middle">
                          <input
                            type="checkbox"
                            disabled={row.already_registered}
                            checked={row.selected && !row.already_registered}
                            onChange={(e) => updateRow(idx, { selected: e.target.checked })}
                            className="h-3.5 w-3.5 accent-[var(--accent-primary)]"
                            aria-label={`Selecionar ${row.name}`}
                          />
                        </td>
                        <td className="px-3 py-2">
                          <div className="flex items-center gap-2">
                            <span className="font-medium text-text-primary">{row.name}</span>
                            {row.already_registered && (
                              <span className="rounded-full border border-border-subtle bg-elevated px-2 py-0.5 text-[10px] font-semibold text-text-muted">
                                Já cadastrado
                              </span>
                            )}
                          </div>
                          <div
                            className="tabular-mono max-w-[260px] truncate text-[11px] text-text-muted"
                            title={row.remote_url || row.local_path}
                          >
                            {row.remote_url || row.local_path}
                          </div>
                        </td>
                        <td className="px-3 py-2">
                          <input
                            type="text"
                            disabled={row.already_registered}
                            value={row.group_name}
                            onChange={(e) => updateRow(idx, { group_name: e.target.value })}
                            placeholder="Sem Grupo"
                            className="w-full rounded-[var(--radius-sm)] border border-border-subtle bg-canvas px-2 py-1 text-[12px] text-text-primary disabled:opacity-60"
                          />
                        </td>
                        <td className="px-3 py-2">
                          <input
                            type="text"
                            disabled={row.already_registered}
                            value={row.role_label}
                            onChange={(e) => updateRow(idx, { role_label: e.target.value })}
                            placeholder="API, App..."
                            className="w-full rounded-[var(--radius-sm)] border border-border-subtle bg-canvas px-2 py-1 text-[12px] text-text-primary disabled:opacity-60"
                          />
                        </td>
                        <td className="px-3 py-2">
                          <span className="tabular-mono inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-2 py-0.5 text-[11px] text-text-secondary">
                            <GitBranch size={11} />
                            {row.current_branch || '—'}
                          </span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </div>

        <footer className="flex items-center justify-between border-t border-border-subtle bg-sidebar px-5 py-3">
          <span className="text-[12px] text-text-muted">
            {selectedCount} novo(s) repositório(s) selecionado(s) para importar
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3.5 py-1.5 text-[12px] text-text-secondary hover:bg-hover hover:text-text-primary"
            >
              Cancelar
            </button>
            <button
              type="button"
              disabled={importing || selectedCount === 0}
              onClick={() => void handleImport()}
              className="rounded-[var(--radius-md)] bg-accent px-4 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:cursor-not-allowed disabled:opacity-45"
            >
              {importing ? 'Importando...' : `Confirmar importação (${selectedCount})`}
            </button>
          </div>
        </footer>
      </div>

      {showFolderPicker && (
        <FolderPickerModal
          initialPath={rootPath}
          onClose={() => setShowFolderPicker(false)}
          onSelect={(picked) => {
            setShowFolderPicker(false);
            setRootPath(picked);
            void runScan(picked);
          }}
        />
      )}
    </div>
  );
}
