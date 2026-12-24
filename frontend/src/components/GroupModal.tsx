import { useState, type FormEvent } from 'react';
import { Trash2, X } from 'lucide-react';
import { normalizeError } from '../api/client';
import type { GroupInput, SystemGroup } from '../types';
import { ColorPicker } from './ColorPicker';

interface GroupModalProps {
  mode: 'create' | 'edit';
  workspaceId: string;
  initial?: SystemGroup;
  onClose: () => void;
  onSave: (input: GroupInput) => Promise<void>;
  onRequestDelete?: (group: SystemGroup) => void;
}

export function GroupModal({ mode, workspaceId, initial, onClose, onSave, onRequestDelete }: GroupModalProps) {
  const [name, setName] = useState(initial?.name ?? '');
  const [description, setDescription] = useState(initial?.description ?? '');
  const [color, setColor] = useState(initial?.color ?? '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!name.trim()) {
      setError('O nome do grupo é obrigatório.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await onSave({
        workspace_id: initial?.workspace_id ?? workspaceId,
        name: name.trim(),
        description: description.trim(),
        color,
        sort_order: initial?.sort_order ?? 0,
      });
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
      aria-labelledby="group-modal-title"
    >
      <div className="elevated-panel w-full max-w-md rounded-[var(--radius-lg)] border border-border-strong bg-surface">
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3.5">
          <h2 id="group-modal-title" className="text-[15px] font-semibold text-text-primary">
            {mode === 'create' ? 'Novo grupo de sistema' : `Editar grupo: ${initial?.name}`}
          </h2>
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar modal"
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
            <label htmlFor="group-name" className="mb-1 block text-[12px] font-medium text-text-secondary">
              Nome do sistema
            </label>
            <input
              id="group-name"
              type="text"
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="ex.: consultapbm"
              className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-2 text-[13px] text-text-primary placeholder:text-text-muted"
            />
          </div>

          <div>
            <label htmlFor="group-desc" className="mb-1 block text-[12px] font-medium text-text-secondary">
              Descrição (opcional)
            </label>
            <textarea
              id="group-desc"
              rows={2}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Contexto rápido do produto ou cliente"
              className="w-full resize-none rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-2 text-[12px] text-text-primary placeholder:text-text-muted"
            />
          </div>

          <ColorPicker value={color} onChange={setColor} label="Cor do grupo" />

          <p className="text-[11px] text-text-muted">
            Dica: arraste e solte os grupos na barra lateral para alterar a ordem.
          </p>

          {mode === 'edit' && initial && onRequestDelete && (
            <div className="border-t border-border-subtle pt-3">
              <button
                type="button"
                disabled={busy}
                onClick={() => onRequestDelete(initial)}
                className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-1.5 text-[12px] font-medium text-danger-text hover:opacity-90 disabled:opacity-45"
              >
                <Trash2 size={13} />
                Excluir grupo
              </button>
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
              {busy ? 'Salvando...' : mode === 'create' ? 'Criar grupo' : 'Salvar alterações'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
