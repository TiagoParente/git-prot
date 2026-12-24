# Arquitetura e Segurança — gitProt

## 1. Visão Geral dos Componentes

O **gitProt** utiliza **Wails** (backend em Go + frontend em React/TypeScript) para entregar um binário desktop leve, sem servidor HTTP exposto e sem Chromium embutido.

```mermaid
flowchart LR
    UI["Interface Desktop (React + TS)"] --> Core["Backend Local (Go / Wails)"]
    Core --> DB["SQLite + SQLCipher (AES-256)"]
    Core --> Vault["Cofre Local (Chaves SSH / .pem)"]
    Core --> Keyring["Keyring do SO (Chave Master / PAT GitHub)"]
    Core --> Git["Git CLI / SSH Local"]
    Git -. "Sync sob demanda" .-> GH["GitHub (Repos & Issues)"]
```

### Responsabilidades por Camada

- **Frontend (React + TypeScript + Tailwind CSS):**
  - Visualização agrupada por sistema (ex.: `consultapbm`, `evence`, `pharmus`, `rm_platform`, `iERP`).
  - Painel de *branches*, *issues* em cache, editor Markdown e tela de servidores/deploy.
  - Estilização via **Tailwind CSS** com tokens e estilos customizados **centralizados em um único arquivo CSS** (`src/styles/app.css`), evitando folhas de estilo espalhadas por componentes (detalhes em `docs/design-system.md`).
  - Nunca acessa disco, variáveis sensíveis ou `git` diretamente; comunica-se apenas via *bindings* tipados do Wails.
- **Backend Local (Go):**
  - Scanner de diretórios Git na pasta de trabalho configurada.
  - Execução direta do binário `git` (sem *shell interpolation*, evitando *command injection*).
  - Leitura/escrita no banco criptografado (SQLCipher) e no Keyring do SO.
  - Sincronização sob demanda com a API do GitHub (token com escopo mínimo, ex.: `repo:read`).
  - Abertura controlada de sessões SSH e execução de scripts de deploy com confirmação explícita.

---

## 2. Segurança e Criptografia

### Banco de Dados (SQLite + SQLCipher)
- Todo o arquivo do banco local é criptografado com **AES-256** via **SQLCipher**.
- Os dados só são descriptografados em memória durante a execução do app.
- **Build CGO + SQLCipher:** Como o driver SQLCipher em Go exige CGO, a compilação do Wails + SQLCipher no ambiente alvo (Linux/Windows) deve ser validada logo no primeiro marco da Fase 1 antes do avanço da UI.
- **Chave e Recuperação:**
  - No uso diário, a chave do banco é armazenada no **Keyring do SO** (desbloqueada com o login do usuário).
  - Na criação do cofre, o app gera uma **Recovery Key** para o usuário guardar em um gerenciador de senhas (Bitwarden, 1Password, etc.), evitando perda irreversível em caso de troca de máquina.
- **Auto-Lock:** Bloqueio automático da visualização de notas confidenciais e chaves após período de inatividade configurável.

### Chaves de Acesso a Servidores e Deploy (`.pem` / SSH)
- Diferente de certificados cliente `.pfx`, o foco do **gitProt** são chaves privadas de servidor (`id_ed25519`, `id_rsa`, `.pem`).
- As chaves são armazenadas cifradas no cofre local (diretório restrito `0700`).
- **Entrega segura ao terminal SSH nativo:** Ao abrir uma sessão SSH ou disparar deploy, a chave privada **nunca deve ficar persistida em texto claro no disco**. Preferencialmente é carregada em memória via `ssh-agent` efêmero (com TTL curto) ou, quando o fluxo exigir `-i <arquivo>`, gravada em arquivo efêmero com permissão `0600` em memória (`tmpfs`/`/dev/shm`) e removida imediatamente após o handshake/término.
- *Passphrases* ficam no Keyring do SO, nunca em texto claro no SQLite.
- **Separação Dinâmica de Ambientes:** Ambientes são definidos livremente pelo usuário (ex.: `Homologação`, `Pré-Produção`, `Produção`, `Cliente X`), podendo marcar qualquer ambiente como `is_critical = true` para exigir confirmação explícita (com fricção proporcional) e alerta visual antes de comandos de deploy.

---

## 3. Modelo de Dados Conceitual (Dinâmico e Relacional)

O modelo evita *enums* rígidos para que cada usuário organize grupos, papéis, ambientes, documentos e chaves da forma que fizer mais sentido para o projeto:

| Entidade | Campos Principais | Finalidade |
| :--- | :--- | :--- |
| **SystemGroup** | `id`, `name`, `slug`, `description`, `sort_order`, `created_at` | Agrupa livremente repositórios, servidores, chaves e docs de um sistema. |
| **Repository** | `id`, `group_id`, `name`, `role_label` *(livre, ex.: API, App, Issues, Worker)*, `tags_json`, `local_path`, `remote_url`, `default_branch`, `last_sync_at` | Mapeia qualquer quantidade de repositórios no grupo com rótulos customizáveis. |
| **IssueCache** | `id`, `group_id`, `repo_id`, `number`, `title`, `state`, `labels_json`, `assignees_json`, `updated_at` | Cache offline das *issues* sincronizadas do GitHub (de 1 ou mais repos do grupo). |
| **NoteDoc** | `id`, `group_id`, `doc_type` *(livre, ex.: Runbook, Arquitetura, Lembrete)*, `title`, `content_md`, `tags_json`, `updated_at` | N documentos Markdown por grupo, categorizados livremente e indexados via FTS5. |
| **KeyAsset** | `id`, `group_id` *(opcional, permite chave compartilhada ou exclusiva)*, `name`, `key_type` (`ssh_ed25519`, `ssh_rsa`, `pem`, `other`), `vault_path`, `fingerprint`, `passphrase_keyring_ref`, `created_at` | Cofre de chaves/certificados de servidor; pode ser exclusiva de 1 servidor ou reutilizada. |
| **ServerProfile** | `id`, `group_id`, `name`, `environment_label` *(livre, ex.: Homolog, Pré-Prod, Prod)*, `is_critical`, `host`, `port`, `user`, `key_asset_id` *(FK → KeyAsset)*, `deploy_cmd`, `notes` | N perfis de servidor por grupo, cada um apontando para sua chave específica (ou compartilhada). |
