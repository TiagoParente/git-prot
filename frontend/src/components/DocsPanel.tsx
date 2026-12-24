import { useCallback, useEffect, useMemo, useState } from 'react';
import { Columns2, Eye, FileText, Loader2, Pencil, Plus, Save, Tag, Trash2 } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { NoteDoc } from '../types';
import { MarkdownPreview } from './MarkdownPreview';

interface DocsPanelProps {
  groupId: string;
  selectedDocId?: string | null;
  onDocSelected?: (docId: string | null) => void;
  onNotify: (kind: 'info' | 'success' | 'warning' | 'error', message: string) => void;
}

type EditorMode = 'edit' | 'split' | 'preview';

const DOC_TYPE_SUGGESTIONS = ['Runbook', 'Arquitetura', 'Lembrete', 'Deploy', 'Credenciais (Ref)'];

function formatUpdatedAt(iso: string): string {
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) return iso;
  return dt.toLocaleString('pt-BR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
}

export function DocsPanel({ groupId, selectedDocId, onDocSelected, onNotify }: DocsPanelProps) {
  const [docs, setDocs] = useState<NoteDoc[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [mode, setMode] = useState<EditorMode>('split');
  const [typeFilter, setTypeFilter] = useState<string>('');
  const [activeId, setActiveId] = useState<string | null>(selectedDocId ?? null);
  const [isCreating, setIsCreating] = useState(false);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);

  const [title, setTitle] = useState('');
  const [docType, setDocType] = useState('Runbook');
  const [tagsRaw, setTagsRaw] = useState('');
  const [contentMd, setContentMd] = useState('');
  const [dirty, setDirty] = useState(false);

  const loadDocs = useCallback(async () => {
    setLoading(true);
    try {
      const list = await api.listNoteDocs(groupId);
      setDocs(list);
      setActiveId((cur) => {
        if (cur && list.some((d) => d.id === cur)) return cur;
        return list[0]?.id ?? null;
      });
    } catch (err) {
      onNotify('error', normalizeError(err));
    } finally {
      setLoading(false);
    }
  }, [groupId, onNotify]);

  useEffect(() => {
    void loadDocs();
  }, [loadDocs]);

  useEffect(() => {
    if (selectedDocId && docs.some((d) => d.id === selectedDocId)) {
      setIsCreating(false);
      setActiveId(selectedDocId);
    }
  }, [docs, selectedDocId]);

  const activeDoc = useMemo(
    () => (isCreating ? null : docs.find((d) => d.id === activeId) ?? null),
    [activeId, docs, isCreating],
  );

  useEffect(() => {
    if (isCreating) return;
    if (activeDoc) {
      setTitle(activeDoc.title);
      setDocType(activeDoc.doc_type);
      setTagsRaw(activeDoc.tags.join(', '));
      setContentMd(activeDoc.content_md);
      setDirty(false);
    } else {
      setTitle('');
      setDocType('Runbook');
      setTagsRaw('');
      setContentMd('');
      setDirty(false);
    }
  }, [activeDoc, isCreating]);

  const docTypes = useMemo(() => {
    const map = new Map<string, string>();
    for (const d of docs) {
      map.set(d.doc_type.toLowerCase(), d.doc_type);
    }
    return Array.from(map.values()).sort((a, b) => a.localeCompare(b));
  }, [docs]);

  const visibleDocs = useMemo(
    () => (typeFilter ? docs.filter((d) => d.doc_type.toLowerCase() === typeFilter.toLowerCase()) : docs),
    [docs, typeFilter],
  );

  const handleStartNew = () => {
    setIsCreating(true);
    setActiveId(null);
    onDocSelected?.(null);
    setTitle('');
    setDocType(typeFilter || 'Runbook');
    setTagsRaw('');
    setContentMd('');
    setDirty(true);
    setMode('split');
    setConfirmDeleteId(null);
  };

  const handleSave = useCallback(async () => {
    const cleanTitle = title.trim();
    if (!cleanTitle) {
      onNotify('warning', 'Informe um título antes de salvar o documento.');
      return;
    }
    const tags = tagsRaw
      .split(',')
      .map((t) => t.trim())
      .filter(Boolean);

    setSaving(true);
    try {
      if (isCreating || !activeDoc) {
        const created = await api.createNoteDoc({
          group_id: groupId,
          doc_type: docType.trim() || 'Lembrete',
          title: cleanTitle,
          content_md: contentMd,
          tags,
        });
        setDocs((prev) => [created, ...prev]);
        setIsCreating(false);
        setActiveId(created.id);
        onDocSelected?.(created.id);
        setDirty(false);
        onNotify('success', `Documento "${created.title}" criado e indexado no FTS5.`);
      } else {
        const updated = await api.updateNoteDoc(activeDoc.id, {
          group_id: groupId,
          doc_type: docType.trim() || 'Lembrete',
          title: cleanTitle,
          content_md: contentMd,
          tags,
        });
        setDocs((prev) =>
          [updated, ...prev.filter((d) => d.id !== updated.id)].sort((a, b) => b.updated_at.localeCompare(a.updated_at)),
        );
        setDirty(false);
        onNotify('success', `Documento "${updated.title}" salvo.`);
      }
    } catch (err) {
      onNotify('error', normalizeError(err));
    } finally {
      setSaving(false);
    }
  }, [activeDoc, contentMd, docType, groupId, isCreating, onDocSelected, onNotify, tagsRaw, title]);

  // Ctrl+S inside Docs saves the active document when there are unsaved changes.
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's' && !e.shiftKey) {
        if ((isCreating || activeDoc) && dirty) {
          e.preventDefault();
          void handleSave();
        }
      }
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [activeDoc, dirty, handleSave, isCreating]);

  async function handleDelete(doc: NoteDoc) {
    try {
      await api.deleteNoteDoc(doc.id);
      const remaining = docs.filter((d) => d.id !== doc.id);
      setDocs(remaining);
      setConfirmDeleteId(null);
      if (activeId === doc.id) {
        const nextId = remaining[0]?.id ?? null;
        setActiveId(nextId);
        onDocSelected?.(nextId);
      }
      onNotify('info', `Documento "${doc.title}" excluído.`);
    } catch (err) {
      onNotify('error', normalizeError(err));
    }
  }

  if (loading) {
    return (
      <div className="flex items-center gap-2 py-10 text-[12px] text-text-muted">
        <Loader2 size={14} className="animate-spin" />
        Carregando documentos...
      </div>
    );
  }

  if (docs.length === 0 && !isCreating) {
    return (
      <div className="flex flex-col items-center justify-center rounded-[var(--radius-lg)] border border-dashed border-border-strong bg-surface/50 px-6 py-12 text-center">
        <FileText size={26} strokeWidth={1.4} className="mb-2.5 text-text-muted" />
        <h3 className="text-[14px] font-semibold text-text-primary">Nenhum documento neste sistema</h3>
        <p className="mt-1 max-w-md text-[12px] text-text-secondary">
          Crie runbooks, notas de arquitetura ou lembretes em Markdown. Todo conteúdo é indexado no SQLCipher via FTS5
          para busca instantânea (<span className="tabular-mono">Ctrl+K</span>).
        </p>
        <button
          type="button"
          onClick={handleStartNew}
          className="mt-4 inline-flex items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-4 py-1.5 text-[12px] font-medium text-white hover:bg-accent-hover"
        >
          <Plus size={14} />
          Criar primeiro documento
        </button>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-[460px] gap-4">
      {/* Lista de documentos do grupo */}
      <aside className="flex w-60 shrink-0 flex-col overflow-hidden rounded-[var(--radius-md)] border border-border-subtle bg-surface">
        <div className="flex items-center justify-between border-b border-border-subtle px-3 py-2">
          <span className="text-[11px] font-semibold uppercase tracking-wide text-text-muted">
            Docs ({visibleDocs.length})
          </span>
          <button
            type="button"
            onClick={handleStartNew}
            className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] bg-accent px-2 py-1 text-[11px] font-medium text-white hover:bg-accent-hover"
          >
            <Plus size={12} />
            Novo
          </button>
        </div>

        {docTypes.length > 1 && (
          <div className="flex flex-wrap gap-1 border-b border-border-subtle px-2.5 py-2">
            <button
              type="button"
              onClick={() => setTypeFilter('')}
              className={`rounded-full px-2 py-0.5 text-[10px] font-medium transition-colors ${
                !typeFilter ? 'bg-accent text-white' : 'bg-elevated text-text-secondary hover:bg-hover'
              }`}
            >
              Todos
            </button>
            {docTypes.map((dt) => (
              <button
                key={dt}
                type="button"
                onClick={() => setTypeFilter((cur) => (cur === dt ? '' : dt))}
                className={`rounded-full px-2 py-0.5 text-[10px] font-medium transition-colors ${
                  typeFilter === dt ? 'bg-accent text-white' : 'bg-elevated text-text-secondary hover:bg-hover'
                }`}
              >
                {dt}
              </button>
            ))}
          </div>
        )}

        <div className="flex-1 space-y-1 overflow-y-auto p-2">
          {visibleDocs.length === 0 && typeFilter ? (
            <div className="px-2 py-6 text-center text-[11.5px] text-text-muted">
              <p>Nenhum doc em "{typeFilter}".</p>
              <button
                type="button"
                onClick={() => setTypeFilter('')}
                className="mt-2 rounded-[var(--radius-sm)] border border-border-subtle px-2 py-1 text-[11px] text-text-secondary hover:bg-hover hover:text-text-primary"
              >
                Limpar filtro
              </button>
            </div>
          ) : (
            visibleDocs.map((doc) => {
            const selected = !isCreating && activeId === doc.id;
            return (
              <button
                key={doc.id}
                type="button"
                onClick={() => {
                  setIsCreating(false);
                  setActiveId(doc.id);
                  onDocSelected?.(doc.id);
                  setConfirmDeleteId(null);
                }}
                className={`w-full rounded-[var(--radius-md)] border px-2.5 py-2 text-left transition-colors ${
                  selected
                    ? 'border-border-selected bg-selected'
                    : 'border-transparent hover:bg-hover'
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate text-[12.5px] font-medium text-text-primary">{doc.title}</span>
                </div>
                <div className="mt-1 flex items-center justify-between gap-2">
                  <span className="max-w-[110px] truncate rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[9.5px] font-semibold text-text-secondary">
                    {doc.doc_type}
                  </span>
                  <span className="tabular-mono text-[10px] text-text-muted">{formatUpdatedAt(doc.updated_at)}</span>
                </div>
              </button>
            );
          })
          )}
        </div>
      </aside>

      {/* Editor + Preview */}
      <section className="flex min-w-0 flex-1 flex-col overflow-hidden rounded-[var(--radius-md)] border border-border-subtle bg-surface">
        {/* Toolbar superior */}
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border-subtle bg-sidebar px-3 py-2">
          <div className="flex min-w-0 flex-1 items-center gap-2">
            <input
              type="text"
              value={title}
              onChange={(e) => {
                setTitle(e.target.value);
                setDirty(true);
              }}
              placeholder="Título do documento..."
              className="min-w-[140px] flex-1 rounded-[var(--radius-sm)] border border-border-subtle bg-surface px-2.5 py-1 text-[13px] font-semibold text-text-primary placeholder:text-text-muted"
            />
            <input
              type="text"
              list="doc-type-suggestions"
              value={docType}
              onChange={(e) => {
                setDocType(e.target.value);
                setDirty(true);
              }}
              placeholder="Tipo (ex.: Runbook)"
              className="w-32 rounded-[var(--radius-sm)] border border-border-subtle bg-surface px-2 py-1 text-[11.5px] text-text-secondary placeholder:text-text-muted"
            />
            <datalist id="doc-type-suggestions">
              {DOC_TYPE_SUGGESTIONS.map((s) => (
                <option key={s} value={s} />
              ))}
            </datalist>
          </div>

          <div className="flex items-center gap-1.5">
            <div className="flex overflow-hidden rounded-[var(--radius-sm)] border border-border-subtle bg-surface">
              <button
                type="button"
                onClick={() => setMode('edit')}
                title="Apenas editor"
                className={`px-2 py-1 text-[11px] ${mode === 'edit' ? 'bg-accent text-white' : 'text-text-secondary hover:bg-hover'}`}
              >
                <Pencil size={12} />
              </button>
              <button
                type="button"
                onClick={() => setMode('split')}
                title="Editor + Preview lado a lado"
                className={`px-2 py-1 text-[11px] ${mode === 'split' ? 'bg-accent text-white' : 'text-text-secondary hover:bg-hover'}`}
              >
                <Columns2 size={12} />
              </button>
              <button
                type="button"
                onClick={() => setMode('preview')}
                title="Apenas preview"
                className={`px-2 py-1 text-[11px] ${mode === 'preview' ? 'bg-accent text-white' : 'text-text-secondary hover:bg-hover'}`}
              >
                <Eye size={12} />
              </button>
            </div>

            {activeDoc && !isCreating && (
              confirmDeleteId === activeDoc.id ? (
                <div className="flex items-center gap-1">
                  <button
                    type="button"
                    onClick={() => void handleDelete(activeDoc)}
                    className="rounded-[var(--radius-sm)] border border-danger-border bg-danger-bg px-2 py-1 text-[11px] font-medium text-danger-text hover:opacity-90"
                  >
                    Confirmar
                  </button>
                  <button
                    type="button"
                    onClick={() => setConfirmDeleteId(null)}
                    className="rounded-[var(--radius-sm)] border border-border-subtle px-2 py-1 text-[11px] text-text-muted hover:bg-hover"
                  >
                    Cancelar
                  </button>
                </div>
              ) : (
                <button
                  type="button"
                  onClick={() => setConfirmDeleteId(activeDoc.id)}
                  title="Excluir documento"
                  className="rounded-[var(--radius-sm)] border border-border-subtle bg-surface p-1.5 text-text-muted hover:border-danger-border hover:text-danger-text"
                >
                  <Trash2 size={13} />
                </button>
              )
            )}

            <button
              type="button"
              disabled={saving || (!dirty && !isCreating)}
              onClick={() => void handleSave()}
              className="inline-flex items-center gap-1.5 rounded-[var(--radius-sm)] bg-accent px-3 py-1 text-[12px] font-medium text-white hover:bg-accent-hover disabled:opacity-50"
            >
              {saving ? <Loader2 size={12} className="animate-spin" /> : <Save size={12} />}
              {dirty ? 'Salvar*' : 'Salvo'}
            </button>
          </div>
        </div>

        {/* Tags */}
        <div className="flex items-center gap-2 border-b border-border-subtle px-3 py-1.5 text-[11.5px]">
          <Tag size={12} className="shrink-0 text-text-muted" />
          <input
            type="text"
            value={tagsRaw}
            onChange={(e) => {
              setTagsRaw(e.target.value);
              setDirty(true);
            }}
            placeholder="Tags separadas por vírgula (ex.: deploy, banco, nginx)..."
            className="flex-1 bg-transparent text-text-secondary placeholder:text-text-muted focus:outline-none"
          />
          <span className="text-[10px] text-text-muted">Ctrl+S para salvar · Markdown</span>
        </div>

        {/* Área Editor / Preview */}
        <div className="flex min-h-0 flex-1 overflow-hidden">
          {(mode === 'edit' || mode === 'split') && (
            <textarea
              value={contentMd}
              onChange={(e) => {
                setContentMd(e.target.value);
                setDirty(true);
              }}
              placeholder="# Título&#10;&#10;Escreva documentação técnica, runbooks, URLs internas ou comandos..."
              className={`tabular-mono min-h-0 flex-1 resize-none bg-canvas p-4 text-[12.5px] leading-relaxed text-text-primary placeholder:text-text-muted focus:outline-none ${
                mode === 'split' ? 'border-r border-border-subtle' : ''
              }`}
            />
          )}

          {(mode === 'preview' || mode === 'split') && (
            <div className="min-h-0 flex-1 overflow-y-auto bg-surface p-5">
              <MarkdownPreview content={contentMd} />
            </div>
          )}
        </div>
      </section>
    </div>
  );
}
