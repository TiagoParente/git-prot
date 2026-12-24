import { useEffect, useRef, useState } from 'react';
import { Check, Copy, Loader2, Square, Terminal, X } from 'lucide-react';
import type { DeployDoneEvent, DeployLogEvent } from '../types';

export interface DeploySessionView {
  runId: string;
  serverId: string;
  serverName: string;
  envLabel: string;
  status: 'running' | 'success' | 'failed' | 'cancelled';
  exitCode?: number;
  error?: string;
  lines: DeployLogEvent[];
  done?: DeployDoneEvent;
}

interface DeployLogDrawerProps {
  session: DeploySessionView;
  onCancel: (runId: string) => void;
  onClose: () => void;
}

export function DeployLogDrawer({ session, onCancel, onClose }: DeployLogDrawerProps) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const [autoScroll, setAutoScroll] = useState(true);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (autoScroll && scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight;
    }
  }, [autoScroll, session.lines.length]);

  function handleScroll() {
    const el = scrollRef.current;
    if (!el) return;
    const nearBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 28;
    setAutoScroll(nearBottom);
  }

  async function handleCopy() {
    const text = session.lines.map((l) => `[${l.stream}] ${l.line}`).join('\n');
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      // ignore clipboard errors
    }
  }

  return (
    <div className="flex flex-col overflow-hidden rounded-[var(--radius-md)] border border-border-strong bg-surface elevated-panel">
      <header className="flex items-center justify-between gap-3 border-b border-border-subtle bg-sidebar px-3.5 py-2">
        <div className="flex min-w-0 items-center gap-2">
          <Terminal size={14} className="shrink-0 text-text-secondary" />
          <span className="truncate text-[12px] font-semibold text-text-primary">
            Deploy: {session.serverName}
          </span>
          <span className="rounded-full border border-border-subtle bg-elevated px-2 py-0.5 text-[10px] font-medium text-text-secondary">
            {session.envLabel}
          </span>

          {session.status === 'running' && (
            <span className="inline-flex items-center gap-1 rounded-full border border-info-border bg-info-bg px-2 py-0.5 text-[10px] font-semibold text-info-text">
              <Loader2 size={10} className="animate-spin" />
              Executando
            </span>
          )}
          {session.status === 'success' && (
            <span className="rounded-full border border-clean-border bg-clean-bg px-2 py-0.5 text-[10px] font-semibold text-clean-text">
              Exit 0
            </span>
          )}
          {session.status === 'failed' && (
            <span className="rounded-full border border-danger-border bg-danger-bg px-2 py-0.5 text-[10px] font-semibold text-danger-text">
              Falha (Exit {session.exitCode ?? -1})
            </span>
          )}
          {session.status === 'cancelled' && (
            <span className="rounded-full border border-warning-border bg-warning-bg px-2 py-0.5 text-[10px] font-semibold text-warning-text">
              Cancelado
            </span>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          {!autoScroll && (
            <button
              type="button"
              onClick={() => {
                setAutoScroll(true);
                if (scrollRef.current) scrollRef.current.scrollTop = scrollRef.current.scrollHeight;
              }}
              className="rounded-[var(--radius-sm)] border border-border-subtle bg-surface px-2 py-1 text-[10.5px] text-text-secondary hover:bg-hover"
            >
              Seguir saída
            </button>
          )}
          <button
            type="button"
            onClick={() => void handleCopy()}
            className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-border-subtle bg-surface px-2 py-1 text-[11px] text-text-secondary hover:bg-hover hover:text-text-primary"
          >
            {copied ? <Check size={11} className="text-clean-text" /> : <Copy size={11} />}
            {copied ? 'Copiado' : 'Copiar log'}
          </button>
          {session.status === 'running' && (
            <button
              type="button"
              onClick={() => onCancel(session.runId)}
              className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-danger-border bg-danger-bg px-2 py-1 text-[11px] font-medium text-danger-text hover:opacity-90"
            >
              <Square size={10} />
              Cancelar
            </button>
          )}
          <button
            type="button"
            onClick={onClose}
            className="rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-hover hover:text-text-primary"
            aria-label="Fechar painel de deploy"
          >
            <X size={14} />
          </button>
        </div>
      </header>

      <div
        ref={scrollRef}
        onScroll={handleScroll}
        className="tabular-mono max-h-64 min-h-[140px] overflow-y-auto bg-canvas p-3 text-[11.5px] leading-relaxed"
      >
        {session.lines.length === 0 ? (
          <div className="text-text-muted">Aguardando saída do servidor...</div>
        ) : (
          session.lines.map((entry, idx) => (
            <div
              key={`${idx}-${entry.timestamp}`}
              className={`whitespace-pre-wrap break-all ${
                entry.stream === 'stderr'
                  ? 'text-danger-text'
                  : entry.stream === 'system'
                    ? 'text-info-text'
                    : 'text-text-primary'
              }`}
            >
              {entry.line}
            </div>
          ))
        )}
        {session.error && (
          <div className="mt-2 rounded-[var(--radius-sm)] border border-danger-border bg-danger-bg px-2.5 py-1.5 text-danger-text">
            {session.error}
          </div>
        )}
      </div>
    </div>
  );
}
