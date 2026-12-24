# AGENTS.md — gitProt

Diretrizes operacionais para agentes trabalhando no repositório **gitProt** (Wails v2 + Go + React/TS + Tailwind CSS v4 + SQLite/SQLCipher).

## Regras Arquiteturais Essenciais

- **Local-First (Zero Cloud):** nenhuma comunicação externa além de Git/GitHub sob demanda do usuário.
- **CSS centralizado:** todo CSS customizado e *design tokens* ficam exclusivamente em `frontend/src/styles/app.css`. Não criar arquivos `.css` adicionais por componente.
- **Execução segura de comandos:** sempre usar `os/exec` passando o binário e argumentos diretamente — nunca `sh -c` nem interpolação de shell.
- **Segredos protegidos:** chave master do SQLCipher, *passphrases* SSH e PAT GitHub nunca ficam em texto claro no disco, logs, SQLite ou estado persistido do frontend.
- **Build Linux (Ubuntu 24.04):** compilações Wails usam `-tags webkit2_41,fts5` e testes Go usam `-tags fts5` (habilita SQLite FTS5 no `go-sqlcipher/v4`).
- **Qualidade de código:** seguir as fatias verticais em `.tasks/gitprot-phases.md`, sem abstrações especulativas e sem apagar arquivos do repositório local do usuário.
- **Usabilidade simples e direta (Low-Click, Low-Clutter):** priorizar fluxos de tela única com poucos cliques, valores padrão memorizados e apenas as informações essenciais visíveis. Evitar wizards longos, textos explicativos extensos, metadados secundários poluindo listas e confirmações desnecessárias em ações reversíveis (reservar fricção explícita apenas para ações destrutivas ou `is_critical = true`).

---

## Protocolo Obrigatório de Verificação Pós-Mudança

Ao final de **toda implementação ou correção que altere código**, antes de encerrar o turno e declarar a tarefa concluída, o agente principal **DEVE** disparar os subagentes aplicáveis abaixo em paralelo (via `define_subagent` + `invoke_subagent`, ou diretamente via `invoke_subagent` com os tipos embutidos indicados): `security-auditor` e `test-verifier` sempre; `ui-reviewer` sempre que a alteração tocar arquivos em `frontend/src/**`.

> **Configuração de Modelos:** ajuste os valores de `Model` abaixo conforme sua preferência. O `invoke_subagent` aceita `inherit`, `flash_lite`, `flash`, `pro` ou nomes específicos disponíveis no ambiente (ex.: `"Gemini Carbon (High)"`, `"Gemini Neon (High)"`, `"Gemini Helium (High)"`).

| Subagente | Tipo base (`TypeName`) | Permissões | Quando disparar | `Model` padrão |
| :--- | :--- | :--- | :--- | :--- |
| **`security-auditor`** | `research` (ou `define_subagent` com `EnableWriteTools: false`) | Somente leitura | Sempre que alterar código | `"pro"` *(altere aqui se desejar modelo específico)* |
| **`test-verifier`** | `self` (ou `define_subagent` com `EnableWriteTools: true`) | Leitura, escrita e execução de comandos | Sempre que alterar código | `"inherit"` *(altere aqui se desejar modelo específico)* |
| **`ui-reviewer`** | `research` (ou `define_subagent` com `EnableWriteTools: false`) | Somente leitura | Sempre que alterar `frontend/src/**` | `"inherit"` *(altere aqui se desejar modelo específico)* |

### 1. Subagente `security-auditor`

- **Role:** `Security Auditor`
- **Model:** `"pro"`
- **Prompt base:**
  > Audite as alterações recentes deste repositório **gitProt** em modo somente leitura, procurando falhas reais de segurança com evidência (`arquivo:linha`). Verifique obrigatoriamente:
  > 1. **Command injection:** uso de `os/exec` sem shell (`sh -c`), sanitização e validação de flags/paths/branch names.
  > 2. **Criptografia e cofre:** uso correto do SQLCipher (`_pragma_key` / ordem de pragmas), permissões restritas (`0700` diretórios, `0600` arquivos sensíveis), geração via `crypto/rand` e ausência de chave master em texto claro no disco ou logs.
  > 3. **Vazamento de segredos:** PAT GitHub, *passphrases*, chaves privadas ou valores de `.env` expostos em logs, SQLite, props React ou mensagens de erro.
  > 4. **Path traversal e sistema de arquivos:** validação de `local_path` e ausência de remoção destrutiva fora do escopo.
  > 5. **Superfície Wails e Frontend:** validação de entradas nos bindings Go, ausência de HTML/script injection (ex.: preview Markdown) e confirmação explícita antes de ações `is_critical = true`.
  >
  > Retorne apenas achados comprovados no formato: `[CRITICAL|HIGH|MEDIUM|LOW] arquivo:linha — descrição — evidência — correção recomendada`. Se não houver falhas, responda explicitamente `NO FINDINGS`. Não invente vulnerabilidades hipotéticas.

### 2. Subagente `test-verifier`

- **Role:** `Test & Regression Verifier`
- **Model:** `"inherit"`
- **Prompt base:**
  > Valide as alterações recentes deste repositório **gitProt** executando verificações reais e revisando regressões e casos de borda. Execute o que estiver disponível no ambiente:
  > 1. **Frontend:** `cd frontend && npm run build` (`tsc --noEmit && vite build`) e confirme que existe apenas um arquivo CSS (`find frontend/src -name '*.css'`).
  > 2. **Backend Go:** `go vet -tags fts5 ./...` e `go test -tags fts5 -v ./...` (e `wails build -tags webkit2_41,fts5` quando `wails` e `go` estiverem instalados).
  > 3. **Revisão comportamental:** confira estados vazios, isolamento de erros, idempotência, tratamento de *cofre bloqueado* e compatibilidade com os critérios da fase atual em `.tasks/gitprot-phases.md`.
  >
  > Se algum comando não puder rodar por falta de ferramenta/dependência, reporte **`UNVERIFIED`** com o erro exato — nunca simule aprovação. Retorne uma tabela/lista objetiva com `PASS`, `FAIL` ou `UNVERIFIED` por verificação e o resumo das saídas.

### 3. Subagente `ui-reviewer`

- **Role:** `UI & Usability Reviewer`
- **Model:** `"inherit"`
- **Quando disparar:** sempre que houver criação ou alteração de arquivos em `frontend/src/**`.
- **Prompt base:**
  > Revise as alterações recentes em `frontend/src/**` deste repositório **gitProt** em modo somente leitura, avaliando clareza visual, alinhamento e aderência à regra *Low-Click, Low-Clutter* com evidência (`arquivo:linha`). Verifique obrigatoriamente:
  > 1. **Alinhamento e quebra de linha:** `flex-wrap` misturando metadados/contadores com botões no mesmo container, cabeçalhos quebrando em linhas desalinhadas, listas/cards com larguras irregulares difíceis de escanear.
  > 2. **Hierarquia e densidade de ações:** mais de 2–3 botões com o mesmo peso visual (mesma borda, fundo ou ícone) competindo na mesma linha, rótulos parecidos sem diferenciação, ações secundárias que poderiam ir para menu `⋯` ou ícone compacto com tooltip.
  > 3. **Poluição visual e listas longas:** excesso de chips/badges com bordas saturadas, ausência de colapso/limite inicial ou agrupamento em coleções grandes (ex.: > 12 itens), e uso exagerado de cores semânticas fortes simultâneas.
  > 4. **Redundância textual:** mesma informação/contagem repetida no badge, subtítulo e metadados; textos explicativos longos que poderiam ser rótulo curto + tooltip.
  > 5. **Consistência visual e estados:** uso exclusivo dos tokens de `frontend/src/styles/app.css` (sem novos arquivos `.css` nem cores soltas), contraste adequado no tema escuro e estados vazios/erro/carregamento bem resolvidos.
  >
  > Retorne apenas achados concretos no formato: `[HIGH|MEDIUM|LOW] arquivo:linha — problema — evidência — ajuste recomendado`. Marque como `HIGH` o que comprometer seriamente legibilidade, alinhamento ou usabilidade. Se estiver limpo, responda explicitamente `NO FINDINGS`. Não invente preferências subjetivas sem impacto real de uso.

### Regra de Fechamento

- Aguarde o retorno de todos os subagentes disparados antes da resposta final.
- Se `security-auditor` reportar achados `CRITICAL` ou `HIGH`, se `test-verifier` reportar `FAIL`, ou se `ui-reviewer` reportar achados `HIGH`, corrija o problema e reexecute o subagente afetado antes de concluir.
- Se alguma verificação retornar `UNVERIFIED` por dependência ausente, informe isso explicitamente ao usuário na resposta final.
- Para perguntas puramente informativas ou alterações exclusivas em documentação (`.md` fora de código executável), o disparo dos subagentes pode ser dispensado.
