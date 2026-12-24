import { useState, type FormEvent } from 'react';
import { Trash2, X } from 'lucide-react';
import { normalizeError } from '../api/client';
import type { Workspace, WorkspaceInput } from '../types';
import { ColorPicker } from './ColorPicker';

interface WorkspaceModalProps {
  mode: 'create' | 'edit';
  initial?: Workspace;
  canDelete?: boolean;
  onClose: () => void;
  onSave: (input: WorkspaceInput) => Promise<void>;
  onDelete?: (ws: Workspace) => Promise<void>;
}

export function WorkspaceModal({ mode, initial, canDelete = true, onClose, onSave, onDelete }: WorkspaceModalProps) {
  const [name, setName] = useState(initial?.name ?? '');
  const [description, setDescription] = useState(initial?.description ?? '');
  const [color, setColor] = useState(initial?.color ?? '#6e56cf');
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!name.trim()) {
      setError('O nome do workspace é obrigatório.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await onSave({
        name: name.trim(),
        description: description.trim(),
        color,
      });
      onClose();
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setBusy(false);
    }
  }

  async function handleDelete() {
    if (!initial || !onDelete) return;
    setBusy(true);
    setError(null);
    try {
      await onDelete(initial);
      onClose();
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
      aria-labelledby="ws-modal-title"
    >
      <div className="elevated-panel w-full max-w-md rounded-[var(--radius-lg)] border border-border-strong bg-surface">
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3.5">
          <div>
            <h2 id="ws-modal-title" className="text-[15px] font-semibold text-text-primary">
              {mode === 'create' ? 'Novo workspace GitHub' : `Editar workspace: ${initial?.name}`}
            </h2>
            <p className="text-[11px] text-text-muted">
              Separa contas/organizações (ex.: Pessoal vs Empresa) e seus respectivos PATs.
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
            <label htmlFor="ws-name" className="mb-1 block text-[12px] font-medium text-text-secondary">
              Nome do workspace
            </label>
            <input
              id="ws-name"
              type="text"
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="ex.: Pessoal, Interativa"
              className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-2 text-[13px] text-text-primary placeholder:text-text-muted"
            />
          </div>

          <div>
            <label htmlFor="ws-desc" className="mb-1 block text-[12px] font-medium text-text-secondary">
              Descrição (opcional)
            </label>
            <input
              id="ws-desc"
              type="text"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="ex.: Projetos pessoais no GitHub"
              className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-2 text-[12px] text-text-primary placeholder:text-text-muted"
            />
          </div>

          <ColorPicker value={color} onChange={setColor} label="Cor do workspace" />

          {mode === 'edit' && initial && onDelete && canDelete && (
            <div className="border-t border-border-subtle pt-3">
              {!confirmDelete ? (
                <button
                  type="button"
                  onClick={() => setConfirmDelete(true)}
                  className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-1.5 text-[12px] font-medium text-danger-text hover:opacity-90"
                >
                  <Trash2 size={13} />
                  Excluir workspace
                </button>
              ) : (
                <div className="space-y-2 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg p-3 text-[12px]">
                  <p className="text-text-primary">
                    Os grupos e repositórios deste workspace serão movidos para outro workspace existente e o PAT salvo
                    será removido do Keyring.
                  </p>
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => void handleDelete()}
                      className="rounded-[var(--radius-sm)] bg-[#cf222e] px-3 py-1 font-medium text-white hover:opacity-90 disabled:opacity-50"
                    >
                      Confirmar exclusão
                    </button>
                    <button
                      type="button"
                      onClick={() => setConfirmDelete(false)}
                      className="rounded-[var(--radius-sm)] border border-border-strong bg-surface px-3 py-1 text-text-secondary hover:bg-hover"
                    >
                      Cancelar
                    </button>
                  </div>
                </div>
              )}
            </div>
          )}

          <div className="flex items-center justify-end gap-2 border-t border-border-subtle pt-3">
            <button
              type="button"
              onClick={onClose}
              className="rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3.5 py-1.5 text-[12px] text-text-secondary hover:bg-hover hover:text-text-primary"
            >
              Cancelar
            </button>
            <button
              type="submit"
              disabled={busy || !name.trim()}
              className="rounded-[var(--radius-md)] bg-accent px-4 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-45"
            >
              {busy ? 'Salvando...' : mode === 'create' ? 'Criar workspace' : 'Salvar alterações'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
