import { useMemo, useState } from 'react';
import {
  ArrowUpRight,
  ChevronDown,
  FolderGit2,
  GitBranch,
  Pencil,
  Search,
  Tag,
  X,
} from 'lucide-react';
import type { Repository, SystemGroup } from '../types';

const NO_TAGS_FILTER = '__no_tags__';
const UNGROUPED_FILTER = '__ungrouped__';
const MAX_TAG_CHIPS_DEFAULT = 12;
const MAX_INLINE_TAGS_PER_REPO = 4;

/** Returns repository tags excluding case-insensitive duplicates of role_label. */
export function getExtraRepoTags(repo: Pick<Repository, 'role_label' | 'tags'>): string[] {
  const roleKey = repo.role_label.trim().toLowerCase();
  const seen = new Set<string>();
  const extra: string[] = [];
  for (const raw of repo.tags) {
    const clean = raw.trim();
    if (!clean) continue;
    const key = clean.toLowerCase();
    if (key === roleKey || seen.has(key)) continue;
    seen.add(key);
    extra.push(clean);
  }
  return extra;
}

interface GlobalReposViewProps {
  repos: Repository[];
  groups: SystemGroup[];
  onEditRepo: (repo: Repository) => void;
  onOpenRepo: (repo: Repository) => void;
}

export function GlobalReposView({
  repos,
  groups,
  onEditRepo,
  onOpenRepo,
}: GlobalReposViewProps) {
  const [search, setSearch] = useState('');
  const [groupFilter, setGroupFilter] = useState<string>('all');
  const [tagFilter, setTagFilter] = useState<string>('all');
  const [showAllTagChips, setShowAllTagChips] = useState(false);

  const groupMap = useMemo(() => {
    const map = new Map<string, SystemGroup>();
    for (const g of groups) map.set(g.id, g);
    return map;
  }, [groups]);

  const hasUngrouped = useMemo(() => repos.some((r) => !r.group_id), [repos]);

  // Unique tags with counts (case-insensitive grouping, preserving first-seen label)
  const tagStats = useMemo(() => {
    const counts = new Map<string, { key: string; label: string; count: number }>();
    let untaggedCount = 0;
    for (const r of repos) {
      const seenInRepo = new Set<string>();
      for (const raw of r.tags) {
        const clean = raw.trim();
        if (!clean) continue;
        const key = clean.toLowerCase();
        if (seenInRepo.has(key)) continue;
        seenInRepo.add(key);
        const existing = counts.get(key);
        if (existing) {
          existing.count += 1;
        } else {
          counts.set(key, { key, label: clean, count: 1 });
        }
      }
      if (seenInRepo.size === 0) untaggedCount += 1;
    }
    const items = Array.from(counts.values()).sort((a, b) => {
      if (b.count !== a.count) return b.count - a.count;
      return a.label.localeCompare(b.label, 'pt-BR');
    });
    return { items, untaggedCount };
  }, [repos]);

  const filteredRepos = useMemo(() => {
    const q = search.trim().toLowerCase();
    return repos
      .filter((r) => {
        if (groupFilter === UNGROUPED_FILTER) {
          if (r.group_id) return false;
        } else if (groupFilter !== 'all' && r.group_id !== groupFilter) {
          return false;
        }

        if (tagFilter === NO_TAGS_FILTER) {
          if (r.tags.some((t) => t.trim().length > 0)) return false;
        } else if (tagFilter !== 'all') {
          const matchesTag = r.tags.some((t) => t.trim().toLowerCase() === tagFilter);
          if (!matchesTag) return false;
        }

        if (!q) return true;
        const groupName = r.group_id ? (groupMap.get(r.group_id)?.name ?? '') : 'sem grupo';
        const branch = r.current_branch || r.default_branch || '';
        return (
          r.name.toLowerCase().includes(q) ||
          r.local_path.toLowerCase().includes(q) ||
          r.role_label.toLowerCase().includes(q) ||
          groupName.toLowerCase().includes(q) ||
          branch.toLowerCase().includes(q) ||
          r.tags.some((t) => t.toLowerCase().includes(q))
        );
      })
      .sort((a, b) => {
        const ga = a.group_id ? (groupMap.get(a.group_id)?.name ?? '') : 'zzz';
        const gb = b.group_id ? (groupMap.get(b.group_id)?.name ?? '') : 'zzz';
        const groupCmp = ga.localeCompare(gb, 'pt-BR');
        if (groupCmp !== 0) return groupCmp;
        return a.name.localeCompare(b.name, 'pt-BR');
      });
  }, [groupFilter, groupMap, repos, search, tagFilter]);

  const hasActiveFilters = search.trim().length > 0 || groupFilter !== 'all' || tagFilter !== 'all';

  function clearFilters() {
    setSearch('');
    setGroupFilter('all');
    setTagFilter('all');
  }

  function toggleTagChip(tagKey: string) {
    setTagFilter((prev) => (prev === tagKey ? 'all' : tagKey));
  }

  const visibleTagChips = showAllTagChips
    ? tagStats.items
    : tagStats.items.slice(0, MAX_TAG_CHIPS_DEFAULT);
  const hiddenTagChipsCount = Math.max(0, tagStats.items.length - MAX_TAG_CHIPS_DEFAULT);

  return (
    <main className="flex min-w-0 flex-1 flex-col bg-canvas">
      {/* Cabeçalho */}
      <div className="flex items-center justify-between gap-3 border-b border-border-subtle px-5 pt-4 pb-3">
        <div className="min-w-0">
          <h1 className="flex items-center gap-2 text-[18px] font-semibold text-text-primary">
            <FolderGit2 size={18} className="shrink-0 text-accent" />
            <span className="truncate">Repositórios & Tags</span>
            <span className="tabular-mono rounded-full border border-border-subtle bg-elevated px-2 py-0.5 text-[11px] font-medium text-text-secondary">
              {hasActiveFilters ? `${filteredRepos.length} / ${repos.length}` : repos.length}
            </span>
          </h1>
          <p className="mt-0.5 text-[12px] text-text-secondary">
            Compare versões, frameworks e etiquetas de todos os projetos em um só lugar.
          </p>
        </div>

        {hasActiveFilters && (
          <button
            type="button"
            onClick={clearFilters}
            className="inline-flex shrink-0 items-center gap-1 rounded-[var(--radius-md)] border border-border-strong bg-elevated px-2.5 py-1.5 text-[12px] text-text-secondary hover:bg-hover hover:text-text-primary"
          >
            <X size={13} />
            Limpar filtros
          </button>
        )}
      </div>

      {/* Filtros */}
      <div className="space-y-2.5 border-b border-border-subtle bg-surface px-5 py-3">
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative min-w-[220px] flex-1">
            <Search size={13} className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-text-muted" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Buscar por nome, grupo, branch ou tag..."
              className="h-8 w-full rounded-[var(--radius-md)] border border-border-strong bg-canvas pr-3 pl-8 text-[12px] text-text-primary placeholder:text-text-muted"
            />
          </div>

          <div className="relative shrink-0">
            <select
              value={groupFilter}
              onChange={(e) => setGroupFilter(e.target.value)}
              aria-label="Filtrar por grupo"
              className="h-8 appearance-none rounded-[var(--radius-md)] border border-border-strong bg-canvas pr-8 pl-2.5 text-[12px] text-text-primary"
            >
              <option value="all">Todos os grupos</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name}
                </option>
              ))}
              {hasUngrouped && <option value={UNGROUPED_FILTER}>Sem Grupo</option>}
            </select>
            <ChevronDown size={13} className="pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2 text-text-muted" />
          </div>

          {tagStats.items.length > MAX_TAG_CHIPS_DEFAULT && (
            <div className="relative shrink-0">
              <select
                value={tagFilter}
                onChange={(e) => setTagFilter(e.target.value)}
                aria-label="Filtrar por tag"
                className="h-8 appearance-none rounded-[var(--radius-md)] border border-border-strong bg-canvas pr-8 pl-2.5 text-[12px] text-text-primary"
              >
                <option value="all">Todas as tags</option>
                {tagStats.untaggedCount > 0 && (
                  <option value={NO_TAGS_FILTER}>Sem tags ({tagStats.untaggedCount})</option>
                )}
                {tagStats.items.map((t) => (
                  <option key={t.key} value={t.key}>
                    {t.label} ({t.count})
                  </option>
                ))}
              </select>
              <ChevronDown size={13} className="pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2 text-text-muted" />
            </div>
          )}
        </div>

        {/* Atalhos de tags */}
        {(tagStats.items.length > 0 || tagStats.untaggedCount > 0) && (
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="mr-0.5 inline-flex h-6 items-center gap-1 text-[10.5px] font-semibold uppercase tracking-wider leading-none text-text-muted">
              <Tag size={11} />
              Tags
            </span>
            {visibleTagChips.map((t) => {
              const active = tagFilter === t.key;
              return (
                <button
                  key={t.key}
                  type="button"
                  onClick={() => toggleTagChip(t.key)}
                  className={`inline-flex h-6 items-center gap-1.5 rounded-full border px-2.5 text-[11px] leading-none transition-colors ${
                    active
                      ? 'border-border-selected bg-selected font-medium text-text-primary'
                      : 'border-border-subtle bg-elevated text-text-secondary hover:bg-hover hover:text-text-primary'
                  }`}
                >
                  <span className="leading-none">{t.label}</span>
                  <span className="tabular-nums text-[11px] leading-none text-text-muted">{t.count}</span>
                </button>
              );
            })}
            {tagStats.untaggedCount > 0 && (
              <button
                type="button"
                onClick={() => toggleTagChip(NO_TAGS_FILTER)}
                className={`inline-flex h-6 items-center gap-1.5 rounded-full border px-2.5 text-[11px] leading-none transition-colors ${
                  tagFilter === NO_TAGS_FILTER
                    ? 'border-border-selected bg-selected font-medium text-text-primary'
                    : 'border-border-subtle bg-elevated text-text-secondary hover:bg-hover hover:text-text-primary'
                }`}
              >
                <span className="leading-none">Sem tags</span>
                <span className="tabular-nums text-[11px] leading-none text-text-muted">{tagStats.untaggedCount}</span>
              </button>
            )}
            {hiddenTagChipsCount > 0 && (
              <button
                type="button"
                onClick={() => setShowAllTagChips((v) => !v)}
                className="inline-flex h-6 items-center rounded-full px-2 text-[11px] leading-none text-text-muted hover:bg-hover hover:text-text-primary"
              >
                {showAllTagChips ? 'Mostrar menos' : `+${hiddenTagChipsCount} tags`}
              </button>
            )}
          </div>
        )}
      </div>

      {/* Tabela */}
      <div className="min-h-0 flex-1 overflow-auto p-5">
        {repos.length === 0 ? (
          <div className="flex flex-col items-center justify-center rounded-[var(--radius-lg)] border border-dashed border-border-strong bg-surface px-6 py-12 text-center">
            <FolderGit2 size={28} className="mb-2 text-text-muted" />
            <p className="text-[13px] font-medium text-text-primary">Nenhum repositório neste workspace</p>
            <p className="mt-1 text-[12px] text-text-muted">
              Use &ldquo;Escanear Pasta&rdquo; ou &ldquo;Clonar do GitHub&rdquo; na barra lateral para adicionar projetos.
            </p>
          </div>
        ) : filteredRepos.length === 0 ? (
          <div className="flex flex-col items-center justify-center rounded-[var(--radius-lg)] border border-dashed border-border-strong bg-surface px-6 py-12 text-center">
            <Search size={24} className="mb-2 text-text-muted" />
            <p className="text-[13px] font-medium text-text-primary">Nenhum repositório encontrado</p>
            <p className="mt-1 text-[12px] text-text-muted">
              Ajuste a busca ou limpe os filtros para ver todos os projetos.
            </p>
          </div>
        ) : (
          <div className="overflow-x-auto rounded-[var(--radius-lg)] border border-border-subtle bg-surface">
            <div className="min-w-[820px]">
            <div className="grid grid-cols-[minmax(160px,1.2fr)_minmax(110px,0.8fr)_minmax(105px,0.7fr)_84px_minmax(210px,2fr)_64px] items-center gap-3 border-b border-border-subtle bg-elevated px-3.5 py-2 text-[10.5px] font-semibold uppercase tracking-wider text-text-muted">
              <span>Repositório</span>
              <span>Grupo</span>
              <span>Branch</span>
              <span>Papel</span>
              <span>Tags</span>
              <span className="text-right">Ações</span>
            </div>

            <div className="divide-y divide-border-subtle">
              {filteredRepos.map((repo) => {
                const group = repo.group_id ? groupMap.get(repo.group_id) : undefined;
                const branch = repo.current_branch || repo.default_branch || '—';
                const extraTags = getExtraRepoTags(repo);
                const visibleTags = extraTags.slice(0, MAX_INLINE_TAGS_PER_REPO);
                const overflowTags = extraTags.slice(MAX_INLINE_TAGS_PER_REPO);

                return (
                  <div
                    key={repo.id}
                    className="grid grid-cols-[minmax(160px,1.2fr)_minmax(110px,0.8fr)_minmax(105px,0.7fr)_84px_minmax(210px,2fr)_64px] items-center gap-3 px-3.5 py-2.5 text-[12px] transition-colors hover:bg-hover"
                  >
                    {/* Repositório */}
                    <button
                      type="button"
                      onClick={() => onOpenRepo(repo)}
                      title={repo.local_path}
                      className="flex min-w-0 items-center gap-2 text-left"
                    >
                      <span
                        className="h-2.5 w-2.5 shrink-0 rounded-full"
                        style={{ backgroundColor: repo.color || group?.color || 'var(--border-strong)' }}
                      />
                      <span className="truncate font-medium text-text-primary hover:underline">{repo.name}</span>
                    </button>

                    {/* Grupo */}
                    <span className="truncate text-text-secondary" title={group?.name ?? 'Sem Grupo'}>
                      {group?.name ?? <span className="text-text-muted">Sem Grupo</span>}
                    </span>

                    {/* Branch */}
                    <span className="tabular-mono flex min-w-0 items-center gap-1 text-[11px] text-text-secondary" title={branch}>
                      <GitBranch size={11} className="shrink-0 text-text-muted" />
                      <span className="truncate">{branch}</span>
                    </span>

                    {/* Papel */}
                    <div className="min-w-0">
                      {repo.role_label ? (
                        <span
                          className="inline-block max-w-full truncate rounded-full border border-border-subtle bg-elevated px-2 py-0.5 text-[10px] font-semibold uppercase text-text-secondary"
                          title={repo.role_label}
                        >
                          {repo.role_label}
                        </span>
                      ) : (
                        <span className="text-text-muted">—</span>
                      )}
                    </div>

                    {/* Tags */}
                    <div className="flex min-w-0 flex-wrap items-center gap-1">
                      {extraTags.length === 0 ? (
                        <span className="text-[11px] text-text-muted">—</span>
                      ) : (
                        <>
                          {visibleTags.map((tag) => {
                            const key = tag.toLowerCase();
                            const active = tagFilter === key;
                            return (
                              <button
                                key={`${repo.id}-${key}`}
                                type="button"
                                onClick={() => toggleTagChip(key)}
                                title={`Filtrar pela tag "${tag}"`}
                                className={`max-w-[140px] truncate rounded-full border px-2 py-0.5 text-[11px] transition-colors ${
                                  active
                                    ? 'border-border-selected bg-selected font-medium text-text-primary'
                                    : 'border-border-subtle bg-canvas text-text-secondary hover:bg-elevated hover:text-text-primary'
                                }`}
                              >
                                {tag}
                              </button>
                            );
                          })}
                          {overflowTags.length > 0 && (
                            <span
                              className="tabular-mono rounded-full border border-border-subtle bg-elevated px-1.5 py-0.5 text-[10px] text-text-muted"
                              title={overflowTags.join(', ')}
                            >
                              +{overflowTags.length}
                            </span>
                          )}
                        </>
                      )}
                    </div>

                    {/* Ações */}
                    <div className="flex items-center justify-end gap-1">
                      <button
                        type="button"
                        onClick={() => onEditRepo(repo)}
                        title="Editar grupo, papel, cor e tags"
                        aria-label={`Editar ${repo.name}`}
                        className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-elevated hover:text-text-primary"
                      >
                        <Pencil size={13} />
                      </button>
                      <button
                        type="button"
                        onClick={() => onOpenRepo(repo)}
                        title="Abrir no grupo"
                        aria-label={`Abrir ${repo.name}`}
                        className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-elevated hover:text-text-primary"
                      >
                        <ArrowUpRight size={13} />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
            </div>
          </div>
        )}
      </div>
    </main>
  );
}
