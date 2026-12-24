# Design System — gitProt

Diretrizes visuais, arquitetura de *tokens*, regras de estilização e componentes para a interface desktop do **gitProt** (React + TypeScript + **Tailwind CSS** sobre Wails), com foco em densidade informacional limpa, leitura rápida de *diffs*/status e distinção inequívoca entre ambientes críticos e estados de segurança.

---

## 1. Princípios Visuais

1. **Dark-First Técnico (com suporte completo a Light Mode):** Paleta de alto contraste suave para longas sessões de uso, evitando preto puro (`#000000`) e branco estourado, com alternância via `[data-theme="dark"]` e `[data-theme="light"]`.
2. **Hierarquia por Camadas de Superfície:** Separação clara entre *sidebar* de sistemas, lista de repositórios e área de contexto/detalhe.
3. **Semântica Crítica Visível (Guiada por Dados):** Ações em servidores marcados como `is_critical = true` e estados de **Cofre Bloqueado/Desbloqueado** nunca dependem apenas de texto ou nome fixo de ambiente — usam cor, borda, ícone e fricção dedicados.
4. **Tipografia Funcional:** Sans-serif limpa para navegação e títulos; Monospace obrigatória com `tabular-nums` para *branches*, *hashes* de commit, caminhos de pasta, chaves `.env`, logs de deploy e hosts SSH.

---

## 2. Arquitetura de Estilização (Tailwind CSS + Arquivo Único)

- **Framework de Estilização:** **Tailwind CSS** consumindo os *design tokens* definidos como CSS Variables (via `@theme` / mapeamento de tokens).
- **Primitivos de Acessibilidade:** Recomenda-se o uso de primitivos *headless* (ex.: **Radix UI** para modais, tabs, tooltips e dropdowns; **`cmdk`** para a Command Palette `Ctrl+K`) para garantir *focus trap*, navegação por teclado e ARIA sem reimplementação manual.
- **Regra Obrigatória — CSS Centralizado em Arquivo Único:**
  - Todo CSS customizado do projeto — definição de tokens (`:root`, `[data-theme="dark"]`, `[data-theme="light"]`), diretiva `@theme` do Tailwind, reset/base, estilos de *prose* do Markdown e animações utilitárias — **deve permanecer centralizado em um único arquivo** (ex.: `frontend/src/styles/app.css`).
  - **Não criar arquivos `.css` espalhados por componentes ou pastas** (evitar `Component.css` ou CSS Modules fragmentados).
  - Componentes React devem usar exclusivamente classes utilitárias do Tailwind apoiadas nos tokens centralizados, reduzindo conflitos de cascata, especificidade acidental e bugs visuais difíceis de rastrear.

---

## 3. Design Tokens (Dark & Light Mode)

Todos os tokens abaixo vivem no arquivo único `src/styles/app.css` e são expostos ao Tailwind CSS. Valores semânticos de status sempre incluem trio completo (`-text`, `-bg`, `-border`) para manter contraste em ambos os temas.

```css
/* ==========================================================================
   TOKENS GLOBAIS (Invariantes entre temas)
   ========================================================================== */
:root {
  /* Tipografia */
  --font-sans: "Inter", -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
  --font-mono: "JetBrains Mono", "Fira Code", ui-monospace, monospace;

  /* Escala de Espaçamento (base 4px) */
  --space-1: 4px;
  --space-2: 8px;
  --space-3: 12px;
  --space-4: 16px;
  --space-5: 20px;
  --space-6: 24px;
  --space-8: 32px;

  /* Raios */
  --radius-sm: 4px;
  --radius-md: 6px;
  --radius-lg: 10px;

  /* Camadas (z-index) — Lockscreen sempre no topo absoluto */
  --z-base: 0;
  --z-sticky: 10;
  --z-dropdown: 30;
  --z-modal: 50;
  --z-toast: 70;
  --z-lockscreen: 100;

  /* Foco & Acessibilidade */
  --focus-ring-width: 2px;
  --focus-ring-offset: 2px;
}

/* ==========================================================================
   DARK THEME (Padrão)
   ========================================================================== */
:root,
[data-theme="dark"] {
  /* Superfícies */
  --bg-canvas: #0d1117;
  --bg-sidebar: #11161d;
  --bg-surface: #161b22;
  --bg-elevated: #1c222b;

  /* Estados Interativos */
  --bg-hover: rgba(230, 237, 243, 0.05);
  --bg-active: rgba(230, 237, 243, 0.09);
  --bg-selected: rgba(110, 86, 207, 0.14);

  /* Bordas */
  --border-subtle: #262c36;
  --border-strong: #374151;
  --border-selected: #6e56cf;

  /* Texto (WCAG AA >= 4.5:1 garantido sobre canvas, surface e elevated) */
  --text-primary: #e6edf3;
  --text-secondary: #a8b2bd;
  --text-muted: #8b949e;

  /* Marca & Ação Principal */
  --accent-primary: #6e56cf;
  --accent-hover: #7c66dc;
  --accent-subtle: rgba(110, 86, 207, 0.16);
  --focus-ring: #8b76e5;

  /* Semântica Git, Issues, Cofre & Ambientes */
  --status-clean-text: #3fb950;
  --status-clean-bg: rgba(46, 160, 67, 0.15);
  --status-clean-border: rgba(46, 160, 67, 0.4);

  --status-warning-text: #e3b341;
  --status-warning-bg: rgba(210, 153, 34, 0.15);
  --status-warning-border: rgba(210, 153, 34, 0.4);

  --status-danger-text: #ff7b72;
  --status-danger-bg: rgba(248, 81, 73, 0.15);
  --status-danger-border: rgba(248, 81, 73, 0.45);

  --status-info-text: #58a6ff;
  --status-info-bg: rgba(88, 166, 255, 0.14);
  --status-info-border: rgba(88, 166, 255, 0.4);

  /* Elevação */
  --shadow-elevated: 0 8px 24px rgba(0, 0, 0, 0.45);
}

/* ==========================================================================
   LIGHT THEME
   ========================================================================== */
[data-theme="light"] {
  /* Superfícies */
  --bg-canvas: #f6f8fa;
  --bg-sidebar: #eef1f5;
  --bg-surface: #ffffff;
  --bg-elevated: #ffffff;

  /* Estados Interativos */
  --bg-hover: rgba(15, 23, 42, 0.04);
  --bg-active: rgba(15, 23, 42, 0.08);
  --bg-selected: rgba(101, 78, 198, 0.10);

  /* Bordas */
  --border-subtle: #d8dee4;
  --border-strong: #afb8c1;
  --border-selected: #654ec6;

  /* Texto (WCAG AA >= 4.5:1) */
  --text-primary: #1f2328;
  --text-secondary: #4b5563;
  --text-muted: #59636e;

  /* Marca & Ação Principal */
  --accent-primary: #654ec6;
  --accent-hover: #563eb8;
  --accent-subtle: rgba(101, 78, 198, 0.10);
  --focus-ring: #654ec6;

  /* Semântica Git, Issues, Cofre & Ambientes */
  --status-clean-text: #1a7f37;
  --status-clean-bg: #dafbe1;
  --status-clean-border: rgba(26, 127, 55, 0.35);

  --status-warning-text: #9a6700;
  --status-warning-bg: #fff8c5;
  --status-warning-border: rgba(154, 103, 0, 0.35);

  --status-danger-text: #cf222e;
  --status-danger-bg: #ffebe9;
  --status-danger-border: rgba(207, 34, 46, 0.35);

  --status-info-text: #0969da;
  --status-info-bg: #ddf4ff;
  --status-info-border: rgba(9, 105, 218, 0.35);

  /* Elevação */
  --shadow-elevated: 0 8px 24px rgba(31, 35, 40, 0.12);
}
```

---

## 4. Tipografia

| Uso | Fonte | Tamanho | Peso | Observação |
| :--- | :--- | :--- | :--- | :--- |
| **Título de Sistema** | `--font-sans` | `18px` | `600` | Ex.: `consultapbm`, `evence` |
| **Cabeçalho de Seção** | `--font-sans` | `13px` | `600` | Uppercase opcional com *tracking* leve |
| **Corpo / Notas** | `--font-sans` | `13px–14px` | `400` | Leitura confortável em painéis e Markdown (`max-w-[70ch]`) |
| **Branches / Commits / Paths / Logs** | `--font-mono` | `12px` | `500` | Sempre em `tabular-nums` para alinhamento |
| **Badges / Contadores** | `--font-sans` | `11px` | `600` | Ex.: `+3`, `-1`, rótulos livres com `truncate` |

---

## 5. Layout Estrutural e Regra de Navegação (Shell Desktop)

![Interface real do gitProt](screenshots/overview.png)

> **Nota sobre o Mockup:** O mockup acima serve como referência visual de paleta e proporção. Na implementação final, o avatar de usuário no canto superior direito é substituído por **Configurações** + indicador discreto de status do **PAT GitHub** (conectado/offline), mantendo coerência com o princípio *Local-First (Zero Cloud)*.

Interface em **3 colunas redimensionáveis**:

```text
+-----------------------------------------------------------------------------+
| [gitProt]  Buscar (Ctrl+K)        [Sync All] [Cofre: Desbloq.] [GH PAT] [⚙] |
+----------------+-----------------------+------------------------------------+
| SISTEMAS       | REPOSITÓRIOS (3)      | CONTEXTO DO SISTEMA                |
|                |                       |                                    |
| > consultapbm  | [API] consultapbm-api | Abas:                              |
|   evence       |   main  • clean       | [Branches] [Issues] [Docs]         |
|   pharmus      |                       | [Servidores / SSH] [.env Check]    |
|   rm_platform  | [APP] consultapbm-app |                                    |
|   iERP         |   feat/x • ↑2 ↓0      | (Se repo selecionado: pill de      |
|                |                       |  filtro ativo nas abas de repo)    |
| + Novo Grupo   | [ISSUES] ...-issues   |                                    |
|                |   12 abertas          | Conteúdo da aba selecionada        |
+----------------+-----------------------+------------------------------------+
```

### Regra Explícita de Escopo (Sistema × Repositório)
- **Coluna 1 — Sistemas (`220px`, min `180px` / max `300px`, colapsável):** Define o `SystemGroup` ativo. Exibe indicador de atenção (ponto `--status-warning-text` se algum repo tem pendência; `--status-danger-text` se há erro de sync ou alerta crítico).
- **Coluna 2 — Repositórios (`280px`, min `220px` / max `360px`, colapsável):** Lista os repositórios do `SystemGroup` ativo. Clicar em um repositório **não troca o cabeçalho do sistema**, mas aplica um **foco/filtro** nas abas de escopo de repositório (`Branches` e `.env Check`), exibindo uma *pill* removível no topo da aba (ex.: `Filtro: consultapbm-api [×]`).
- **Coluna 3 — Contexto do Sistema (`flex-1`, min `480px`):**
  - **Abas de escopo de Sistema:** `Issues`, `Docs`, `Servidores / SSH` (sempre mostram dados do `SystemGroup` inteiro).
  - **Abas de escopo de Repositório (filtráveis pela Coluna 2):** `Branches` (visão consolidada ou focada no repo selecionado) e `.env Check`.
- **Top Bar (`44px`):** Logo discreto, gatilho da Command Palette (`Ctrl+K`), botão **Sync All** do grupo atual, botão clicável do **Cofre** (`Bloqueado` / `Desbloqueado` com ícone de cadeado — clique trava imediatamente), status discreto do **PAT GitHub** e botão de **Configurações** (`⚙`).
- **Ergonomia Desktop (Wails):**
  - Largura/altura mínima da janela: **`1024×640`**.
  - Larguras das colunas 1 e 2 persistidas localmente.
  - **Window Chrome:** usar **barra de título nativa do SO** por padrão para evitar inconsistências de drag/botões entre Linux (GNOME/KDE) e Windows.

---

## 6. Componentes Essenciais

### 6.1 Badges Dinâmicos (Papel e Ambiente)
- **Papel do Repositório (`role_label` livre):** Pill neutra (`--bg-elevated` + `--border-subtle` + `--text-secondary`), com `max-w-[96px] truncate` e tooltip no hover quando truncado.
- **Ambiente do Servidor (`environment_label` livre + `is_critical`):**
  - Estilização guiada por **`is_critical: boolean`**, nunca por nomes fixos de texto:
    - `is_critical = true`: `--status-danger-bg`, `--status-danger-text`, `--status-danger-border` e ícone obrigatório de escudo/alerta (`ShieldAlert`).
    - `is_critical = false`: `--status-warning-bg`, `--status-warning-text`, `--status-warning-border` (ou estilo neutro para ambientes de dev/local).

### 6.2 Cards de Status Git & Erro Parcial
- Exibe: nome do repo, `role_label`, *branch* atual em `--font-mono`, contagem `↑ ahead / ↓ behind`, indicador de *worktree* limpa/suja e ações rápidas (`Fetch`, `Abrir Terminal`, `Abrir IDE`).
- **Estado `PartialError`:** Quando um repositório falha durante o `Sync All`, o card exibe alerta inline (`--status-danger-*`) com resumo do erro e botão **Tentar novamente** individual, sem bloquear os demais cards do grupo.

### 6.3 Modal de Confirmação Crítica (Deploy em `is_critical = true`)
- Obrigatório antes de executar scripts em qualquer servidor com `is_critical = true`:
  - Exibe nome do sistema, `environment_label`, host/porta/usuário, nome/fingerprint da chave utilizada e o comando exato em bloco `--font-mono`.
  - **Fricção proporcional (anti-Enter acidental):** exige que o usuário digite o nome do servidor/ambiente (ou marque checkbox explícito de confirmação) para habilitar o botão de ação em `--status-danger-bg` / `--status-danger-text` com verbo explícito (ex.: *"Executar Deploy em Produção"*), nunca apenas *"OK"*.

### 6.4 Deploy Log Viewer (Saída em Tempo Real)
- Painel/drawer inferior ou lateral somente-leitura para acompanhar execuções de deploy:
  - Fundo `--bg-canvas`, fonte `--font-mono` (`12px`), auto-scroll travável ao rolar para cima, badge de status (`Executando`, `Exit 0`, `Falha (Exit N)`) e botão **Copiar log**.

### 6.5 Command Palette (`Ctrl+K`)
- Modal centralizado (`--z-modal`) alimentado pelo índice FTS5 e estado em memória:
  - Resultados agrupados por categoria: **Sistemas**, **Repositórios**, **Issues em Cache**, **Docs** e **Ações Rápidas** (*Sync All*, *Bloquear Cofre*, *Alternar Tema*).
  - Destaque visual do trecho encontrado (*highlight* com `--accent-subtle`) e navegação 100% por setas + `Enter`.

### 6.6 Onboarding do Cofre & Recovery Key
- Tela dedicada na primeira inicialização (Slice 1.1):
  - Exibe a **Recovery Key** em bloco `--font-mono` com máscara toggleável (oculto/visível), botão **Copiar** com feedback temporário e checkbox obrigatório (*"Guardei minha Recovery Key em local seguro"*) antes de liberar o acesso ao app.

### 6.7 Estado de Cofre Bloqueado (Auto-Lock)
- Renderizado em `--z-lockscreen` (`100`), garantindo cobertura absoluta sobre modais, dropdowns e toasts.
- Oculta conteúdo de `Docs` e `Servidores / SSH` sem perder a aba ou contexto aberto; permite desbloqueio rápido via Keyring/Recovery Key.

### 6.8 Estados de Rede, Offline, Toasts e Empty States
- **Indicador de Cache Offline:** Na aba `Issues`, exibir sempre a data/hora da última sincronização (ex.: *"Em cache · sincronizado há 2h"*) e badge discreto quando sem conexão, sem apagar dados em cache.
- **Empty States:** Toda aba (`Branches`, `Issues`, `Docs`, `Servidores / SSH`, `.env Check`) deve exibir estado vazio orientado a ação (ícone + descrição curta + CTA principal, ex.: *"Escanear pasta"*, *"Configurar PAT GitHub"*, *"Criar primeiro documento"*).
- **Toasts (`--z-toast`):** Feedback não-bloqueante para eventos globais (sync concluído, chave copiada, erro de rede).

### 6.9 Editor Markdown (`Docs`) e `.env Check`
- **Docs:** Tipografia *prose* centralizada no `app.css` com largura máxima de leitura `65–75ch`, alternância *Editar / Split / Preview* e blocos de código sobre `--bg-canvas` com `--font-mono`.
- **`.env Check` (Zero Secret Exposure):** Tabela/diff de nomes de chaves (`Presente`, `Ausente no .env`, `Extra no .env`) com aviso discreto no cabeçalho reforçando que apenas os **nomes das variáveis** são comparados — valores nunca são exibidos ou salvos.

---

## 7. Ícones, Atalhos e Acessibilidade

- **Biblioteca de ícones:** `lucide-react` (traço consistente `1.5px`, leve e alinhada ao estilo técnico).
- **Atalhos de teclado prioritários:**
  - `Ctrl+K` — Command Palette (busca global FTS5 + ações).
  - `Ctrl+Shift+S` — Sincronizar grupo atual (`git fetch` + *issues*).
  - `Ctrl+L` — Bloquear cofre imediatamente (*Lock*).
  - `Esc` — Fechar modal, Command Palette ou limpar filtro de repositório.
- **Contraste e Foco:**
  - Mínimo **WCAG AA (`4.5:1`)** para todos os textos em Dark e Light Mode (incluindo `--text-muted`).
  - Todos os elementos interativos devem exibir `:focus-visible` usando `--focus-ring` (`2px solid var(--focus-ring)`, `outline-offset: 2px`).
