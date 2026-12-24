# Plano de Implementação em Fases — gitProt

Estruturado em **fatias verticais verificáveis** (*vertical slices*, seguindo a disciplina `tlc-plan`): cada fase entrega comportamento observável ponta a ponta no app desktop (**Wails + Go + React/TS + SQLite/SQLCipher**), sem camadas isoladas sem uso.

---

## Decided (Decisões Irreversíveis / One-Way Doors)

| Decisão | Escolha | Motivo |
| :--- | :--- | :--- |
| **Shell Desktop** | Wails (Go) + React/TS | Binário nativo leve, bindings tipados e facilidade em Go para `git`, SSH e filesystem. |
| **Persistência Criptografada** | SQLite + SQLCipher (AES-256) + FTS5 | Arquivo único cifrado em repouso; exige schema versionado por *migrations* desde a Fase 1. |
| **Guarda de Segredos** | Keyring do SO + Recovery Key | Chave master do SQLCipher e *passphrases*/PAT nunca ficam em texto claro no disco. |
| **Modelo Dinâmico** | Rótulos e ambientes livres (`role_label`, `environment_label`, `doc_type`) + `KeyAsset` desacoplado de `ServerProfile` | Evita migrações destrutivas ao suportar N servidores, N docs e 1 chave por servidor ou compartilhada. |
| **Execução de Git** | `os/exec` direto no binário `git` (sem shell) | Elimina risco de *command injection* em caminhos de pasta ou nomes de *branch*. |

---

## Fases de Implementação (Vertical Slices)

### Fase 1 — Cofre Inicial, Scanner e Agrupamento Dinâmico
**Objetivo:** Abrir o app, inicializar/desbloquear o banco criptografado e organizar repositórios locais em grupos flexíveis.

- **Slice 1.1 — Bootstrap do Cofre & Recovery Key:**
  - *Critério observável:* Na primeira execução, o app cria o arquivo SQLite/SQLCipher, salva a chave no Keyring do SO e exibe uma **Recovery Key** única para cópia; nas execuções seguintes, abre diretamente desbloqueado (ou pede a Recovery Key se a chave do Keyring não existir).
- **Slice 1.2 — Scanner de Pasta & Sugestão de Grupos:**
  - *Critério observável:* Ao selecionar uma pasta raiz (ex.: `/home/tiagoparente/projetos/interativa`), o app lista todos os subdiretórios com `.git` em até 5s, extrai `remote.origin.url` e *branch* atual, e sugere agrupamentos por prefixo para o usuário confirmar ou editar.
- **Slice 1.3 — CRUD Dinâmico de Grupos e Repositórios:**
  - *Critério observável:* O usuário cria, renomeia ou exclui `SystemGroup`, move repositórios entre grupos e define livremente `role_label` e tags (ex.: `API`, `App`, `Worker`, `Issues`), persistindo após reiniciar o app.

**Fora do escopo da Fase 1:** Fetch remoto automático, API do GitHub, SSH e `.env`.

---

### Fase 2 — Operações Git em Lote & Cache Offline de Issues
**Objetivo:** Sincronizar status/branches de todo um sistema com 1 clique e consultar *issues* do GitHub offline.

- **Slice 2.1 — Status Git e "Sync All" por Grupo:**
  - *Critério observável:* Ao clicar em **Sync All** em um grupo, o backend Go executa `git fetch --all` em paralelo (limite de concorrência configurável, ex.: 4) e atualiza cada card com `branch`, `ahead/behind` (`↑N ↓M`) e indicador de *worktree* suja/limpa, exibindo erro por repo individual se um falhar sem travar os demais.
- **Slice 2.2 — Configuração de PAT & Sync Sob Demanda de Issues:**
  - *Critério observável:* Com um Personal Access Token salvo no Keyring (escopo mínimo `repo:read`), clicar em sincronizar *issues* busca as *issues* dos repositórios vinculados do grupo na API do GitHub e grava em `IssueCache`; com a rede desconectada, a aba **Issues** continua listando e filtrando (`open`/`closed`, *labels*) a partir do cache local com timestamp da última sincronização.
- **Slice 2.3 — Cruzamento Commits × Issues:**
  - *Critério observável:* Na listagem de *commits* locais recentes de qualquer repo do grupo, referências `#123` exibem *tooltip*/link com o título e estado da *issue* correspondente em `IssueCache`.

**Fora do escopo da Fase 2:** Criação/edição de *issues* ou abertura de PRs pelo app.

---

### Fase 3 — Documentação Dinâmica & Cofre de Servidores / SSH / Deploy
**Objetivo:** Gerenciar N documentos Markdown por sistema e N servidores/ambientes com chaves específicas e execução segura.

- **Slice 3.1 — Múltiplos Documentos Markdown + Busca FTS5:**
  - *Critério observável:* O usuário cria N documentos (`NoteDoc`) dentro de um grupo com `doc_type` livre (ex.: `Runbook`, `Arquitetura`, `Lembrete`), edita com preview Markdown e encontra qualquer termo via busca global (`Ctrl+K`) em menos de 100ms usando FTS5.
- **Slice 3.2 — Cofre de Chaves (`KeyAsset`) & Perfis de Servidor (`ServerProfile`):**
  - *Critério observável:* O usuário importa arquivos `.pem`/SSH para o cofre (diretório `0700`, arquivo cifrado / `0600`), vincula 1 chave específica a cada servidor (ou reutiliza a mesma em vários) e cadastra N servidores por grupo com `environment_label` livre (ex.: `Homologação`, `Pré-Prod`, `Produção`) e flag `is_critical`.
- **Slice 3.3 — Abertura de SSH & Deploy Controlado:**
  - *Critério observável:* Clicar em **Open SSH** abre o terminal do SO conectado ao host/porta/usuário usando a chave vinculada; clicar em **Deploy** em servidor marcado como `is_critical = true` abre modal de confirmação explícita exibindo host, chave e comando exato antes de executar e exibir o log em tempo real.

**Fora do escopo da Fase 3:** Terminal embutido completo (PTY) dentro do app (usa terminal nativo do SO inicialmente).

---

### Fase 4 — Produtividade Extra & Blindagem (Auto-Lock)
**Objetivo:** Fechar lacunas operacionais do dia a dia e reforçar proteção contra acesso local indevido.

- **Slice 4.1 — Validador de `.env` (Zero Secret Exposure):**
  - *Critério observável:* Na aba `.env Check`, o app compara chaves de `.env.example` vs `.env` local de cada repo do grupo e lista apenas os **nomes das chaves** ausentes ou extras, nunca exibindo ou persistindo os valores reais.
- **Slice 4.2 — Abertura Rápida de Contexto & Auto-Lock:**
  - *Critério observável:* Botão **Open in IDE** abre os repositórios do grupo no editor configurado; após *X* minutos de inatividade (ou `Ctrl+L`), o app oculta conteúdo de `NoteDoc` e `KeyAsset`/`ServerProfile` atrás da tela de desbloqueio.
- **Slice 4.3 — Trilha de Auditoria Local:**
  - *Critério observável:* Importação/remoção de chaves e execuções de deploy gravam evento local (timestamp, grupo, servidor, status de saída) consultável em painel de histórico.

---

## Observable (Walk das Superfícies)

| Superfície | Como é tratada no plano |
| :--- | :--- |
| **Telas / Abas (`Branches`, `Issues`, `Docs`, `Servers/SSH`, `.env`)** | Cada aba prevê estado vazio (*empty state* com CTA), *loading* por operação, erro isolado por item e bloqueio quando *Vault* está travado. |
| **Ações destrutivas / Produção** | Modal obrigatório para `is_critical = true` e confirmação ao remover grupo, doc ou chave do cofre. |
| **Comandos externos (`git`, `ssh`, deploy)** | Executados sem shell interpolation; saída `stdout`/`stderr` capturada e código de saída exibido em caso de falha parcial. |
| **Coleções (`SystemGroup`, `Repository`, `ServerProfile`, `NoteDoc`)** | Ordenação customizável, rótulos livres e prevenção de duplicidade por `local_path` (repos) e `host+port+user` (opcional por ambiente). |

---

## Swept (9 Dimensões Não-Escritas)

| Dimensão | Onde aterrissa |
| :--- | :--- |
| **1. Validação** | Paths locais validados antes de salvar (`os.Stat` + presença de `.git`); chaves importadas validadas quanto a formato/permissão. |
| **2. Modos de falha** | Falha em 1 repo durante `Sync All` ou erro de rede na API do GitHub reporta erro no card específico sem abortar o grupo nem apagar cache antigo. |
| **3. Idempotência e Retry** | Re-escanear a pasta raiz não duplica repositórios já cadastrados (chave única por `local_path`); `Sync` de *issues* faz *upsert* por `(repo_id, number)`. |
| **4. Autorização** | Token GitHub com escopo mínimo; *Auto-Lock* protege docs e chaves localmente; servidores `is_critical` exigem confirmação explícita. |
| **5. Concorrência e Ordenação** | `Sync All` limita goroutines concorrentes e serializa escritas no SQLite (WAL mode / fila única de escrita) para evitar `SQLITE_BUSY`. |
| **6. Ciclo de vida dos dados** | Exclusão de grupo remove vínculos ou move repos para "Sem Grupo" (não apaga código do disco!); exclusão de `KeyAsset` verifica se há `ServerProfile` vinculado. |
| **7. Falha de dependência externa** | Sem internet/VPN, app opera 100% sobre `IssueCache` e estado local do Git; sem `git` no PATH, exibe diagnóstico claro na inicialização. |
| **8. Transições de estado** | Cofre: `Uninitialized → Unlocked ↔ Locked`; Sync: `Idle → Syncing → Done | PartialError`. |
| **9. Observabilidade** | Log estruturado local (sem segredos/tokens) + histórico de auditoria para ações de deploy e cofre. |

---

## Unresolved (Decisões em Aberto Antes de Codar)

| Item | Tipo | Opções & Recomendação |
| :--- | :--- | :--- |
| **1. Driver SQLCipher em Go (CGO)** | *open* (técnico) | Usar `go-sqlite3` com SQLCipher (requer CGO no build) vs. criptografia em camada de aplicação + SQLite puro. **Recomendação:** SQLCipher via CGO no Linux/Windows para proteção nativa do arquivo inteiro. |
| **2. Terminal/IDE padrão no "Open SSH / IDE"** | *open* (UX) | Detectar automaticamente (`code`, `cursor`, `gnome-terminal`, `wt.exe`) ou permitir configurar o comando nas preferências globais. **Recomendação:** Detecção automática com campo editável nas preferências. |
