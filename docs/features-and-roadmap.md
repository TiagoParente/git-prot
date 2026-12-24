# Funcionalidades e Roadmap — gitProt

## 1. Funcionalidades Principais (Escopo Inicial)

1. **Agrupamento de Repositórios por Sistema**
   - Escanear uma pasta raiz (ex.: `/home/tiagoparente/projetos/interativa`).
   - Sugerir agrupamentos automáticos por prefixo e permitir ajuste manual (definindo qual repo é `API`, `App`, `Admin`, `Agent` e qual é o repositório exclusivo de `Issues`).
2. **Sincronização de Branches e Status Git**
   - Visualizar em um só painel: *branch* atual, arquivos modificados (*worktree* suja) e quantos *commits* cada repo está à frente/atrás do remoto.
   - Botão **"Sync All"** por sistema para rodar `git fetch --all` em lote.
3. **Visualização de Issues (Offline-First)**
   - Puxar *issues* abertas/fechadas do repositório de *issues* (ou dos repos do grupo) via API do GitHub sob demanda.
   - Salvar em cache local criptografado para consulta offline rápida, com filtros por status e *labels*.
4. **Documentação e Lembretes Locais**
   - Editor Markdown vinculado a cada sistema (ex.: fluxos de deploy, peculiaridades de ambiente, URLs internas, observações de negócio).
   - Busca instantânea (FTS5) em todas as notas.
5. **Gestão de Chaves de Servidor (`.pem` / SSH) e Deploy**
   - Importação e organização de chaves de acesso por sistema e ambiente (`Homologação` vs. `Produção`).
   - Abertura de terminal SSH em 1 clique e execução de scripts de deploy controlado com log em tempo real.

---

## 2. Funcionalidades Adicionais Recomendadas

- **Validador de `.env` (sem expor valores):** Comparar as chaves do `.env.example` com o `.env` local de cada projeto do grupo para alertar variáveis ausentes após um `git pull`.
- **Cruzamento de Commits × Issues:** Detectar referências como `#123` nos *commits* locais de código (API/App) e vinculá-las automaticamente ao título/status da *issue* correspondente no repositório de *issues*.
- **Abertura Rápida de Contexto:** Botão para abrir todos os repositórios de um sistema na IDE/editor ou no terminal com um clique.
- **Auto-Lock e Trilha de Auditoria Local:** Registro local de ações sensíveis (importação de chave, disparo de deploy) e bloqueio automático por inatividade.

---

## 3. Roadmap de Implementação

### Fase 1 — Scanner e Agrupamento Local
- Inicializar projeto **Wails (Go + React + TypeScript)**.
- Implementar scanner de repositórios Git em diretório raiz.
- Criar persistência inicial no **SQLite/SQLCipher** com chave protegida no **Keyring do SO** + geração de **Recovery Key**.
- Interface de listagem e edição de grupos (`SystemGroup` + `Repository`).

### Fase 2 — Git & Issues Offline-First
- Executar `git status` e `git fetch` em lote por grupo via Go.
- Integrar busca de *issues* na API do GitHub sob demanda (PAT com escopo mínimo) e popular `IssueCache`.
- Exibir painel unificado de *branches* e *issues* por sistema.

### Fase 3 — Documentação e Cofre SSH / Deploy
- Implementar editor Markdown por sistema com busca FTS5.
- Criar importador seguro de chaves SSH/`.pem` com perfis de servidor (`Staging`/`Prod`).
- Adicionar ação de abrir SSH no terminal e executor de deploy com confirmação explícita.

### Fase 4 — Produtividade Extra
- Validador de chaves `.env.example` vs `.env`.
- Cruzamento automático de menções `#issue` em *commits* locais.
- Auto-lock por inatividade e log local de ações de deploy.
