import { useEffect, useRef, useState } from 'react';
import {
  ChevronDown,
  Loader2,
  Lock,
  Moon,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Settings,
  Sun,
} from 'lucide-react';
import type { ThemeMode, Workspace } from '../types';

interface TopBarProps {
  theme: ThemeMode;
  vaultUnlocked: boolean;
  workspaces: Workspace[];
  activeWorkspace: Workspace | null;
  syncingGroup: boolean;
  syncingWorkspace?: boolean;
  canSyncGroup: boolean;
  patConfigured: boolean;
  onSelectWorkspace: (workspaceId: string) => void;
  onCreateWorkspace: () => void;
  onEditWorkspace: (ws: Workspace) => void;
  onOpenPalette: () => void;
  onSyncAll: () => void;
  onLockVault: () => void;
  onToggleTheme: () => void;
  onOpenSettings: () => void;
}

export function TopBar({
  theme,
  vaultUnlocked,
  workspaces,
  activeWorkspace,
  syncingGroup,
  syncingWorkspace = false,
  canSyncGroup,
  patConfigured,
  onSelectWorkspace,
  onCreateWorkspace,
  onEditWorkspace,
  onOpenPalette,
  onSyncAll,
  onLockVault,
  onToggleTheme,
  onOpenSettings,
}: TopBarProps) {
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!menuOpen) return;
    function onClickOutside(e: MouseEvent) {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    }
    window.addEventListener('mousedown', onClickOutside);
    return () => window.removeEventListener('mousedown', onClickOutside);
  }, [menuOpen]);

  return (
    <header className="flex h-[44px] shrink-0 items-center justify-between gap-3 border-b border-border-subtle bg-sidebar px-3">
      <div className="flex min-w-0 items-center gap-2.5">
        <div className="flex shrink-0 items-center">
          <img
            src="/logomarca-dark.png"
            alt="gitProt"
            className="brand-logo-dark h-[22px] w-auto select-none object-contain"
            draggable={false}
          />
          <img
            src="/logomarca-light.png"
            alt="gitProt"
            className="brand-logo-light h-[22px] w-auto select-none object-contain"
            draggable={false}
          />
        </div>

        {/* Workspace Switcher (multi-GitHub) */}
        <div className="relative" ref={menuRef}>
          <button
            type="button"
            onClick={() => setMenuOpen((v) => !v)}
            className="inline-flex h-7 max-w-[200px] items-center gap-1.5 rounded-[var(--radius-md)] border border-border-subtle bg-elevated px-2.5 text-[12px] font-medium text-text-primary transition-colors hover:border-border-strong hover:bg-hover"
            aria-expanded={menuOpen}
            aria-haspopup="menu"
          >
            <span
              className="h-2 w-2 shrink-0 rounded-full"
              style={{ backgroundColor: activeWorkspace?.color || 'var(--accent-primary)' }}
            />
            <span className="truncate">{activeWorkspace?.name ?? 'Workspace'}</span>
            <ChevronDown size={13} className="shrink-0 text-text-muted" />
          </button>

          {menuOpen && (
            <div
              className="elevated-panel absolute top-full left-0 mt-1.5 w-64 rounded-[var(--radius-md)] border border-border-strong bg-surface p-1.5"
              style={{ zIndex: 'var(--z-dropdown)' }}
              role="menu"
            >
              <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-text-muted">
                Workspaces (GitHub)
              </div>
              <div className="space-y-0.5">
                {workspaces.map((ws) => {
                  const selected = activeWorkspace?.id === ws.id;
                  return (
                    <div
                      key={ws.id}
                      className={`flex items-center justify-between rounded-[var(--radius-sm)] px-2 py-1.5 text-[12px] ${
                        selected ? 'bg-selected text-text-primary' : 'text-text-secondary hover:bg-hover hover:text-text-primary'
                      }`}
                    >
                      <button
                        type="button"
                        onClick={() => {
                          onSelectWorkspace(ws.id);
                          setMenuOpen(false);
                        }}
                        className="flex min-w-0 flex-1 items-center gap-2 text-left"
                      >
                        <span
                          className="h-2.5 w-2.5 shrink-0 rounded-full"
                          style={{ backgroundColor: ws.color || 'var(--accent-primary)' }}
                        />
                        <span className="truncate font-medium">{ws.name}</span>
                        <span className="tabular-mono ml-auto text-[10px] text-text-muted">{ws.repo_count}</span>
                      </button>
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          setMenuOpen(false);
                          onEditWorkspace(ws);
                        }}
                        title={`Editar ${ws.name}`}
                        className="ml-1.5 rounded-[var(--radius-sm)] p-1 text-text-muted hover:bg-elevated hover:text-text-primary"
                        aria-label={`Editar workspace ${ws.name}`}
                      >
                        <Pencil size={11} />
                      </button>
                    </div>
                  );
                })}
              </div>
              <div className="mt-1.5 border-t border-border-subtle pt-1.5">
                <button
                  type="button"
                  onClick={() => {
                    setMenuOpen(false);
                    onCreateWorkspace();
                  }}
                  className="flex w-full items-center gap-1.5 rounded-[var(--radius-sm)] px-2 py-1.5 text-[12px] font-medium text-accent hover:bg-hover"
                >
                  <Plus size={13} />
                  Novo workspace
                </button>
              </div>
            </div>
          )}
        </div>
      </div>

      <button
        type="button"
        onClick={onOpenPalette}
        className="flex h-7 w-64 max-w-[34vw] items-center justify-between rounded-[var(--radius-md)] border border-border-subtle bg-canvas px-2.5 text-[12px] text-text-muted transition-colors hover:border-border-strong hover:text-text-secondary"
      >
        <span className="inline-flex items-center gap-1.5 truncate">
          <Search size={13} />
          Buscar sistemas, repos...
        </span>
        <kbd className="tabular-mono rounded-[var(--radius-sm)] border border-border-subtle bg-elevated px-1.5 py-0.5 text-[10px] leading-none text-text-muted">
          Ctrl+K
        </kbd>
      </button>

      <div className="flex shrink-0 items-center gap-1.5">
        {syncingWorkspace && !syncingGroup && (
          <div
            role="status"
            aria-live="polite"
            aria-label={`Atualizando repositórios e issues de ${activeWorkspace?.name ?? 'workspace'}`}
            title={`Atualizando repositórios e issues de ${activeWorkspace?.name ?? 'workspace'}...`}
            className="inline-flex h-7 items-center gap-1.5 rounded-[var(--radius-md)] border border-info-border bg-info-bg px-2 text-[11px] font-medium text-info-text"
          >
            <Loader2 size={12} className="shrink-0 animate-spin" />
            <span className="hidden sm:inline">Atualizando...</span>
          </div>
        )}

        <button
          type="button"
          disabled={!canSyncGroup || syncingGroup}
          onClick={onSyncAll}
          title="Sincronizar branches e issues do grupo atual (Ctrl+Shift+S)"
          className="inline-flex h-7 items-center gap-1.5 rounded-[var(--radius-md)] bg-accent px-2.5 text-[12px] font-medium text-white transition-colors hover:bg-accent-hover disabled:cursor-not-allowed disabled:opacity-45"
        >
          {syncingGroup ? <Loader2 size={13} className="animate-spin" /> : <RefreshCw size={13} />}
          {syncingGroup ? 'Sincronizando...' : 'Sync All'}
        </button>

        <span className="mx-1 h-4 w-px bg-border-subtle" aria-hidden="true" />

        <button
          type="button"
          onClick={onOpenSettings}
          title={patConfigured ? 'GitHub conectado (PAT configurado)' : 'Clique para configurar PAT GitHub'}
          className="inline-flex h-7 items-center gap-1.5 rounded-[var(--radius-md)] border border-border-subtle px-2 text-[11px] font-medium text-text-secondary transition-colors hover:border-border-strong hover:bg-hover hover:text-text-primary"
        >
          <span className={`h-1.5 w-1.5 rounded-full ${patConfigured ? 'bg-clean-text' : 'bg-text-muted'}`} />
          <span>{patConfigured ? 'GitHub' : 'Offline'}</span>
        </button>

        <button
          type="button"
          onClick={onLockVault}
          title={vaultUnlocked ? 'Cofre desbloqueado — bloquear agora (Ctrl+L)' : 'Cofre bloqueado'}
          aria-label={vaultUnlocked ? 'Bloquear cofre' : 'Cofre bloqueado'}
          className="relative inline-flex h-7 w-7 items-center justify-center rounded-[var(--radius-md)] text-text-secondary transition-colors hover:bg-hover hover:text-text-primary"
        >
          <Lock size={14} />
          <span
            className={`absolute top-1 right-1 h-1.5 w-1.5 rounded-full ${
              vaultUnlocked ? 'bg-clean-text' : 'bg-warning-text'
            }`}
          />
        </button>

        <button
          type="button"
          onClick={onToggleTheme}
          title={theme === 'dark' ? 'Alternar para tema claro' : 'Alternar para tema escuro'}
          className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--radius-md)] text-text-secondary transition-colors hover:bg-hover hover:text-text-primary"
          aria-label="Alternar tema"
        >
          {theme === 'dark' ? <Sun size={14} /> : <Moon size={14} />}
        </button>

        <button
          type="button"
          onClick={onOpenSettings}
          title="Configurações e PAT GitHub"
          className="inline-flex h-7 w-7 items-center justify-center rounded-[var(--radius-md)] text-text-secondary transition-colors hover:bg-hover hover:text-text-primary"
          aria-label="Configurações"
        >
          <Settings size={14} />
        </button>
      </div>
    </header>
  );
}
