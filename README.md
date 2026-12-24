<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="frontend/public/logomarca-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="frontend/public/logomarca-light.png">
  <img alt="gitProt" src="frontend/public/logomarca-light.png" width="320">
</picture>

**Workspace desktop local-first e criptografado para organizar múltiplos repositórios Git/GitHub.**<br>
Status em lote, *issues* offline, docs Markdown e cofre de chaves SSH/deploy — sem nuvem, sem conta, sem telemetria.

<p>
  <a href="#instalação"><img alt="Baixar para Linux (.deb)" src="https://img.shields.io/badge/Baixar_para-Linux_(.deb)-6E56CF?style=for-the-badge&logo=linux&logoColor=white"></a>
</p>

<p>
  <img alt="Versão" src="https://img.shields.io/badge/version-0.1.0-6E56CF?style=flat-square">
  <img alt="Licença MIT" src="https://img.shields.io/badge/license-MIT-blue?style=flat-square">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white">
  <img alt="Wails v2" src="https://img.shields.io/badge/Wails-v2-DF0000?style=flat-square">
  <img alt="Local-First" src="https://img.shields.io/badge/data-local--first-2EA043?style=flat-square">
</p>

<sub>
  <strong>v0.1.0</strong> (pacote <code>.deb</code> em preparação) ·
  <a href="#perguntas-frequentes">FAQ</a> ·
  <a href="#compilar-a-partir-do-código-fonte">Compilar do zero</a> ·
  <a href="LICENSE">Licença MIT</a>
</sub>

<br><br>
<img src="docs/screenshots/overview.png" width="840" alt="Visão geral do gitProt com sistemas agrupados, branches, commits cruzados com issues e Sync All">
<br>
<sub>Workspace <strong>Acme Cloud</strong>: grupos na esquerda, repositórios no centro, commits cruzados com issues (<code>#139</code>, <code>#142</code>) e <strong>Sync All</strong> em lote.</sub>

<!--
Se você gerar um GIF animado depois, basta trocar overview.png acima por docs/screenshots/gitprot-demo.gif.
-->

</div>

> **In English:** **gitProt** is a free, open-source (MIT), local-first desktop workspace for managing multiple Git/GitHub repositories grouped by system. It includes batch `git fetch` (`Sync All`), offline GitHub issues cache, Markdown docs with FTS5 search, an encrypted SQLCipher vault for SSH keys and guarded deploys, and a zero-exposure `.env` checker. No cloud, no account, no telemetry. The rest of this page is in Portuguese.

---

## Por que o gitProt

- **Um sistema, vários repositórios, uma tela só.** Pare de alternar entre janelas para checar `branch`, `ahead/behind` e alterações pendentes de API, App, Worker e Issues.
- **Seus dados não saem da máquina.** Banco SQLite criptografado com **SQLCipher (AES-256)** e segredos protegidos no Keyring do sistema operacional.
- **Offline por padrão.** Consulte *issues* em cache, documentos Markdown e histórico local mesmo sem internet ou VPN.
- **Deploy crítico com freio de mão.** Servidores marcados como críticos exigem confirmação explícita mostrando host, chave e comando antes de executar.
- **Leve e nativo.** Construído em Go + Wails v2 + React — sem Electron.

---

## Recursos

- **Scanner e agrupamento dinâmico:** detecta pastas `.git` localmente e organiza repositórios por sistema com rótulos livres (`API`, `App`, `Worker`, `Issues`).
- **Sync All em paralelo:** executa `git fetch` por grupo com erro isolado por repositório, mantendo *branch*, `↑N ↓M` e status da *worktree* sempre visíveis.
- **Cache offline de Issues (GitHub):** sincroniza sob demanda com PAT no Keyring do SO e cruza referências `#123` direto nos *commits* locais.
- **Docs Markdown + busca <kbd>Ctrl</kbd> + <kbd>K</kbd>:** múltiplos documentos por grupo com preview e busca instantânea via SQLite FTS5.
- **Cofre de chaves SSH & Deploy:** importa chaves `.pem`/OpenSSH com permissões restritas (`0700`/`0600`), abre SSH no terminal nativo e registra trilha de auditoria local.
- **Validador de `.env` (exposição zero):** compara `.env.example` vs `.env` exibindo **apenas os nomes** das variáveis ausentes ou extras — nunca os valores.
- **Auto-lock com <kbd>Ctrl</kbd> + <kbd>L</kbd>:** bloqueia rapidamente notas, servidores e chaves quando você se afasta do computador.

---

## Telas

| Servidores / SSH & Chaves | Issues offline do Workspace |
| :---: | :---: |
| <img src="docs/screenshots/servers-ssh.png" alt="Painel de servidores SSH e chaves vinculadas"> | <img src="docs/screenshots/issues.png" alt="Issues do Workspace em cache offline"> |

| Validador `.env` (Zero Secret Exposure) | Busca rápida (<kbd>Ctrl</kbd> + <kbd>K</kbd>) |
| :---: | :---: |
| <img src="docs/screenshots/env-check.png" alt="Validador de .env mostrando apenas nomes de chaves"> | <img src="docs/screenshots/quick-find.png" alt="Modal de busca rápida Ctrl+K com FTS5"> |

---

## Instalação

### Linux (Ubuntu / Debian)

> O pacote `.deb` oficial será publicado na aba **Releases** na versão `v0.1.0`.

```bash
sudo apt install ./gitprot_0.1.0_amd64.deb
```

O app aparece automaticamente no menu de aplicativos com ícone próprio. Seu banco em `~/.config/gitprot/` é preservado entre atualizações.

---

## Como usar

1. **Inicialize o cofre:** na primeira abertura, o gitProt cria o banco criptografado em `~/.config/gitprot/gitprot.db`, salva a chave master no Keyring do SO e exibe uma **Recovery Key** (`GP1-...`) única — guarde-a em um gerenciador de senhas.
2. **Escaneie seus projetos:** aponte uma pasta raiz e confirme os grupos sugeridos (ou crie grupos do zero).
3. **Trabalhe no fluxo:** use **Sync All** para atualizar um sistema inteiro, <kbd>Ctrl</kbd> + <kbd>K</kbd> para buscar em tudo e <kbd>Ctrl</kbd> + <kbd>L</kbd> para bloquear o cofre.

---

## Privacidade e segurança

O gitProt **não** possui servidor próprio, conta, analytics ou telemetria. Ele só acessa a rede em dois momentos, sempre por ação sua:

- executar operações **Git / SSH** contra os remotes e servidores que você configurou;
- consultar a **API do GitHub** para sincronizar *issues* quando você aciona a sincronização.

Demais proteções:
- **SQLCipher (AES-256)** em `~/.config/gitprot/gitprot.db` (diretório `0700`, arquivo `0600`).
- **Segredos no Keyring do SO** (`GNOME Keyring`, `KWallet`, `Keychain`, `Credential Manager`).
- **Execução sem shell:** `git`, `ssh` e deploys usam `os/exec` diretamente, sem interpolação de shell.
- **`.env` seguro:** valores reais nunca são exibidos nem gravados no banco.

---

## Perguntas frequentes

**Precisa de internet para usar?**<br>
Não. Depois de escanear os projetos e sincronizar *issues* uma vez, você consulta *branches* locais, *issues* em cache, documentos Markdown e o cofre de chaves 100% offline.

**Excluir um grupo apaga meus arquivos ou repositórios do disco?**<br>
Não. O gitProt nunca apaga código local — apenas remove o vínculo/cadastro dentro do app.

**Onde ficam meus dados?**<br>
Em `~/.config/gitprot/gitprot.db` (criptografado com SQLCipher). Ao atualizar o `.deb`, esse arquivo é preservado.

**E se a chave for removida do Keyring do SO?**<br>
Na abertura, o app detecta a ausência da chave e solicita sua **Recovery Key** (`GP1-...`) para recuperar o acesso ao banco.

**O GitHub PAT e as passphrases SSH ficam salvos em texto claro?**<br>
Não. Segredos sensíveis ficam no Keyring do SO; nunca em texto claro no SQLite, em logs ou no frontend.

---

## Compilar a partir do código-fonte

<details>
<summary>Mostrar pré-requisitos, comandos de build, testes e solução de problemas</summary>

### 1. Pré-requisitos (Ubuntu / Debian 24.04+)

- **Node.js** (18+ ou LTS) e **npm**
- **Git** no `PATH`
- **Keyring ativo** (ex.: `gnome-keyring-daemon`)

```bash
sudo apt update && sudo apt install -y \
  build-essential \
  git \
  golang-go \
  pkg-config \
  libssl-dev \
  libgtk-3-dev \
  libwebkit2gtk-4.1-dev \
  libsecret-1-0 \
  libsecret-tools
```

> **Nota sobre Go:** `wails/v2@v2.17.1` requer Go `>= 1.26.0`. Se a versão da distro for mais antiga, o próprio `go` baixa o toolchain compatível na primeira execução.

### 2. Instalar a CLI do Wails

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
grep -q 'go/bin' ~/.bashrc || printf '\n# Go / Wails CLI\nexport PATH="$HOME/go/bin:$PATH"\n' >> ~/.bashrc
source ~/.bashrc
wails doctor
```

> Se usa **Zsh**, substitua `~/.bashrc` por `~/.zshrc`.

### 3. Instalar dependências e rodar em dev

```bash
go mod tidy
cd frontend && npm install && cd ..
wails dev -tags webkit2_41,fts5
```

### 4. Gerar binário de produção

```bash
wails build -tags webkit2_41,fts5
# Saída: build/bin/gitprot
```

### 5. Testes e validações

```bash
# Backend (Go + SQLCipher CGO)
go vet -tags fts5 ./...
go test -tags fts5 -count=1 -v ./...

# Frontend (TypeScript + Vite + CSS único)
cd frontend && npm run build && find src -name '*.css'
```

### Solução rápida de problemas

- **`wails: comando não encontrado`:** confira se `~/go/bin` está no `PATH` e recarregue o terminal.
- **Erro de `webkit2gtk-4.0` no Ubuntu 24.04+:** use sempre `-tags webkit2_41` em `wails dev` / `wails build`.
- **Erro ao salvar chave no Keyring:** verifique se o serviço Secret Service (ex.: `gnome-keyring-daemon`) está ativo na sessão gráfica.
- **Erro de CGO / `openssl`:** confirme que `build-essential`, `pkg-config` e `libssl-dev` estão instalados.

</details>

---

## Contribuindo

1. Faça um *fork* do repositório e crie uma *branch* a partir de `main`.
2. Mantenha os estilos customizados centralizados em `frontend/src/styles/app.css`.
3. Rode `go vet -tags fts5 ./...`, `go test -tags fts5 ./...` e `cd frontend && npm run build` antes de abrir o PR.
4. Nunca inclua segredos, tokens, `.env` ou dados pessoais em commits ou screenshots.

## Documentação

- [Arquitetura e Segurança](docs/architecture.md) — Desenho dos componentes, modelo de dados, criptografia (SQLCipher + Recovery Key) e gestão de chaves SSH/deploy.
- [Funcionalidades e Roadmap](docs/features-and-roadmap.md) — Escopo, funcionalidades adicionais e evolução planejada.
- [Design System](docs/design-system.md) — Paleta *dark-first*, *design tokens*, tipografia e componentes críticos.

## Licença

Distribuído sob a licença **MIT**. Veja o arquivo [LICENSE](LICENSE) para mais detalhes.
