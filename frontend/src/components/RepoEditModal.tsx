import { useState, type FormEvent } from 'react';
import { Plus, Trash2, X } from 'lucide-react';
import { normalizeError } from '../api/client';
import type { Repository, RepoUpdateInput, SystemGroup } from '../types';
import { ColorPicker } from './ColorPicker';

interface RepoEditModalProps {
  repo: Repository;
  groups: SystemGroup[];
  onClose: () => void;
  onSave: (id: string, input: RepoUpdateInput) => Promise<void>;
  onRemove: (id: string) => Promise<void>;
}

export function RepoEditModal({ repo, groups, onClose, onSave, onRemove }: RepoEditModalProps) {
  const [name, setName] = useState(repo.name);
  const [groupId, setGroupId] = useState<string>(repo.group_id ?? '');
  const [roleLabel, setRoleLabel] = useState(repo.role_label);
  const [color, setColor] = useState(repo.color);
  const [tags, setTags] = useState<string[]>(repo.tags);
  const [tagDraft, setTagDraft] = useState('');
  const [confirmRemove, setConfirmRemove] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  function addTag() {
    const val = tagDraft.trim();
    if (!val) return;
    if (tags.some((t) => t.toLowerCase() === val.toLowerCase())) {
      setTagDraft('');
      return;
    }
    setTags((prev) => [...prev, val]);
    setTagDraft('');
  }

  function removeTag(target: string) {
    setTags((prev) => prev.filter((t) => t !== target));
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!name.trim()) {
      setError('O nome do repositório é obrigatório.');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await onSave(repo.id, {
        group_id: groupId ? groupId : null,
        name: name.trim(),
        role_label: roleLabel.trim(),
        color,
        tags,
      });
      onClose();
    } catch (err) {
      setError(normalizeError(err));
    } finally {
      setBusy(false);
    }
  }

  async function handleRemove() {
    setBusy(true);
    setError(null);
    try {
      await onRemove(repo.id);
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
      aria-labelledby="repo-modal-title"
    >
      <div className="elevated-panel w-full max-w-lg rounded-[var(--radius-lg)] border border-border-strong bg-surface">
        <header className="flex items-center justify-between border-b border-border-subtle px-5 py-3.5">
          <div className="min-w-0">
            <h2 id="repo-modal-title" className="truncate text-[15px] font-semibold text-text-primary">
              Configurar repositório
            </h2>
            <p className="tabular-mono truncate text-[11px] text-text-muted" title={repo.local_path}>
              {repo.local_path}
            </p>
          </div>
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

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label htmlFor="repo-name" className="mb-1 block text-[12px] font-medium text-text-secondary">
                Nome exibido
              </label>
              <input
                id="repo-name"
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-1.5 text-[12px] text-text-primary"
              />
            </div>

            <div>
              <label htmlFor="repo-role" className="mb-1 block text-[12px] font-medium text-text-secondary">
                Papel (rótulo livre)
              </label>
              <input
                id="repo-role"
                type="text"
                value={roleLabel}
                onChange={(e) => setRoleLabel(e.target.value)}
                placeholder="API, App, Worker, Issues..."
                className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-1.5 text-[12px] text-text-primary placeholder:text-text-muted"
              />
            </div>
          </div>

          <div>
            <label htmlFor="repo-group" className="mb-1 block text-[12px] font-medium text-text-secondary">
              Grupo de sistema
            </label>
            <select
              id="repo-group"
              value={groupId}
              onChange={(e) => setGroupId(e.target.value)}
              className="w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-1.5 text-[12px] text-text-primary"
            >
              <option value="">Sem Grupo</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name}
                </option>
              ))}
            </select>
          </div>

          <ColorPicker value={color} onChange={setColor} label="Cor do repositório" />

          <div>
            <label htmlFor="repo-tag-input" className="mb-1 block text-[12px] font-medium text-text-secondary">
              Tags livres
            </label>
            <div className="mb-2 flex flex-wrap gap-1.5">
              {tags.length === 0 && <span className="text-[11px] text-text-muted">Nenhuma tag adicionada.</span>}
              {tags.map((t) => (
                <span
                  key={t}
                  className="inline-flex items-center gap-1 rounded-full border border-border-subtle bg-elevated px-2.5 py-0.5 text-[11px] text-text-secondary"
                >
                  {t}
                  <button
                    type="button"
                    onClick={() => removeTag(t)}
                    className="rounded-full text-text-muted hover:text-text-primary"
                    aria-label={`Remover tag ${t}`}
                  >
                    <X size={11} />
                  </button>
                </span>
              ))}
            </div>
            <div className="flex gap-2">
              <input
                id="repo-tag-input"
                type="text"
                value={tagDraft}
                onChange={(e) => setTagDraft(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    addTag();
                  }
                }}
                placeholder="ex.: Backend, Legado, Issues"
                className="flex-1 rounded-[var(--radius-md)] border border-border-strong bg-canvas px-3 py-1.5 text-[12px] text-text-primary placeholder:text-text-muted"
              />
              <button
                type="button"
                onClick={addTag}
                className="inline-flex items-center gap-1 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-3 py-1.5 text-[12px] text-text-secondary hover:bg-hover hover:text-text-primary"
              >
                <Plus size={13} />
                Adicionar
              </button>
            </div>
          </div>

          <div className="border-t border-border-subtle pt-3">
            {!confirmRemove ? (
              <button
                type="button"
                onClick={() => setConfirmRemove(true)}
                className="inline-flex items-center gap-1.5 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg px-3 py-1.5 text-[12px] font-medium text-danger-text hover:opacity-90"
              >
                <Trash2 size={13} />
                Remover do gitProt
              </button>
            ) : (
              <div className="space-y-2 rounded-[var(--radius-md)] border border-danger-border bg-danger-bg p-3 text-[12px]">
                <p className="text-text-primary">
                  Remove apenas o registro do gitProt. A pasta local e o código no disco permanecerão intactos.
                </p>
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => void handleRemove()}
                    className="rounded-[var(--radius-sm)] bg-[#cf222e] px-3 py-1 font-medium text-white hover:opacity-90 disabled:opacity-50"
                  >
                    Confirmar remoção
                  </button>
                  <button
                    type="button"
                    onClick={() => setConfirmRemove(false)}
                    className="rounded-[var(--radius-sm)] border border-border-strong bg-surface px-3 py-1 text-text-secondary hover:bg-hover"
                  >
                    Cancelar
                  </button>
                </div>
              </div>
            )}
          </div>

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
              {busy ? 'Salvando...' : 'Salvar repositório'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
