import { useEffect, useState } from 'react';
import { ExternalLink, GitCommitHorizontal, Loader2 } from 'lucide-react';
import { api, normalizeError } from '../api/client';
import type { CachedIssue, CommitInfo } from '../types';

interface CommitListProps {
  repoId: string;
}

function formatCommitDate(iso: string): string {
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) return iso;
  return dt.toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
}

export function CommitList({ repoId }: CommitListProps) {
  const [commits, setCommits] = useState<CommitInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    async function load() {
      setLoading(true);
      setError(null);
      try {
        const list = await api.listRepoCommitsWithIssues(repoId, 20);
        if (alive) setCommits(list);
      } catch (err) {
        if (alive) setError(normalizeError(err));
      } finally {
        if (alive) setLoading(false);
      }
    }
    void load();
    return () => {
      alive = false;
    };
  }, [repoId]);

  async function handleOpen(issue: CachedIssue) {
    if (!issue.html_url) return;
    try {
      await api.openExternalURL(issue.html_url);
    } catch {
      // ignore if browser launcher unavailable
    }
  }

  if (loading) {
    return (
      <div className="flex items-center gap-2 px-4 py-3 text-[12px] text-text-muted">
        <Loader2 size={13} className="animate-spin" />
        Carregando commits recentes...
      </div>
    );
  }

  if (error) {
    return <div className="px-4 py-2.5 text-[12px] text-danger-text">{error}</div>;
  }

  if (commits.length === 0) {
    return <div className="px-4 py-2.5 text-[12px] text-text-muted">Nenhum commit encontrado neste repositório.</div>;
  }

  return (
    <div className="divide-y divide-border-subtle border-t border-border-subtle bg-canvas/70">
      {commits.map((c) => (
        <div key={c.hash} className="flex flex-wrap items-center justify-between gap-2 px-4 py-2 text-[12px]">
          <div className="flex min-w-0 flex-1 items-center gap-2">
            <GitCommitHorizontal size={13} className="shrink-0 text-text-muted" />
            <span className="tabular-mono shrink-0 text-[11px] text-info-text">{c.short_hash}</span>
            <span className="truncate text-text-primary" title={c.subject}>
              {c.subject}
            </span>
            {c.matched_issues.map((issue) => {
              const isOpen = issue.state === 'open';
              const tooltip = `${issue.repo_name} #${issue.number} (${isOpen ? 'Aberta' : 'Fechada'}): ${issue.title}${
                issue.labels.length > 0 ? ` [${issue.labels.join(', ')}]` : ''
              }`;
              return (
                <button
                  key={`${c.hash}-${issue.id}`}
                  type="button"
                  onClick={() => void handleOpen(issue)}
                  title={tooltip}
                  className={`inline-flex shrink-0 items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-semibold transition-opacity hover:opacity-85 ${
                    isOpen
                      ? 'border-clean-border bg-clean-bg text-clean-text'
                      : 'border-border-subtle bg-elevated text-text-muted'
                  }`}
                >
                  #{issue.number}
                  {issue.html_url && <ExternalLink size={9} />}
                </button>
              );
            })}
          </div>
          <div className="tabular-mono shrink-0 text-[11px] text-text-muted">
            {c.author} · {formatCommitDate(c.date)}
          </div>
        </div>
      ))}
    </div>
  );
}
