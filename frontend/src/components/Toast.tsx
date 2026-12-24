import { AlertCircle, CheckCircle2, Info, X, AlertTriangle } from 'lucide-react';
import type { ToastItem } from '../types';

interface ToastStackProps {
  items: ToastItem[];
  onDismiss: (id: string) => void;
}

const STYLES: Record<ToastItem['kind'], { bg: string; border: string; text: string; Icon: typeof Info }> = {
  info: {
    bg: 'bg-info-bg',
    border: 'border-info-border',
    text: 'text-info-text',
    Icon: Info,
  },
  success: {
    bg: 'bg-clean-bg',
    border: 'border-clean-border',
    text: 'text-clean-text',
    Icon: CheckCircle2,
  },
  warning: {
    bg: 'bg-warning-bg',
    border: 'border-warning-border',
    text: 'text-warning-text',
    Icon: AlertTriangle,
  },
  error: {
    bg: 'bg-danger-bg',
    border: 'border-danger-border',
    text: 'text-danger-text',
    Icon: AlertCircle,
  },
};

export function ToastStack({ items, onDismiss }: ToastStackProps) {
  if (items.length === 0) return null;

  return (
    <div
      className="fixed right-4 bottom-4 flex w-80 max-w-[calc(100vw-2rem)] flex-col gap-2"
      style={{ zIndex: 'var(--z-toast)' }}
      aria-live="polite"
    >
      {items.map((item) => {
        const s = STYLES[item.kind];
        const Icon = s.Icon;
        return (
          <div
            key={item.id}
            className={`elevated-panel flex items-start gap-2.5 rounded-[var(--radius-md)] border px-3 py-2.5 text-[12px] ${s.bg} ${s.border}`}
          >
            <Icon size={15} strokeWidth={1.75} className={`mt-0.5 shrink-0 ${s.text}`} />
            <span className="flex-1 text-text-primary">{item.message}</span>
            <button
              type="button"
              onClick={() => onDismiss(item.id)}
              className="rounded-[var(--radius-sm)] p-0.5 text-text-muted hover:bg-hover hover:text-text-primary"
              aria-label="Fechar notificação"
            >
              <X size={13} />
            </button>
          </div>
        );
      })}
    </div>
  );
}
