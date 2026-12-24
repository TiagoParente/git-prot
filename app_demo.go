//go:build demo

package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/zalando/go-keyring"

	"gitprot/internal/db"
	"gitprot/internal/github"
	"gitprot/internal/model"
	"gitprot/internal/sshops"
	"gitprot/internal/vault"
)

// memoryKeyring keeps the ephemeral demo master key and all named secrets
// exclusively in RAM so running with -tags demo never reads or modifies the
// user's real OS Keyring.
type memoryKeyring struct {
	mu      sync.Mutex
	secret  string
	secrets map[string]string
}

func (m *memoryKeyring) Get() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.secret == "" {
		return "", keyring.ErrNotFound
	}
	return m.secret, nil
}

func (m *memoryKeyring) Set(secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secret = secret
	return nil
}

func (m *memoryKeyring) Delete() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secret = ""
	return nil
}

func (m *memoryKeyring) GetSecret(account string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	val, ok := m.secrets[account]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return val, nil
}

func (m *memoryKeyring) SetSecret(account, secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.secrets == nil {
		m.secrets = make(map[string]string)
	}
	m.secrets[account] = secret
	return nil
}

func (m *memoryKeyring) DeleteSecret(account string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.secrets, account)
	return nil
}

// NewApp constructs an isolated demo controller backed by a temp SQLCipher DB
// and an in-memory keyring. It never touches ~/.config/gitprot or OS Keyring.
func NewApp() *App {
	tmpDir, err := os.MkdirTemp("", "gitprot-demo-*")
	if err != nil {
		log.Fatalf("demo: criar diretório temporário: %v", err)
	}
	if err := os.Chmod(tmpDir, 0o700); err != nil {
		_ = os.RemoveAll(tmpDir)
		log.Fatalf("demo: aplicar permissão 0700 em %s: %v", tmpDir, err)
	}

	dbPath := filepath.Join(tmpDir, "gitprot.db")
	vm := vault.NewManager(dbPath, &memoryKeyring{secrets: make(map[string]string)})
	if _, err := vm.Initialize(); err != nil {
		_ = os.RemoveAll(tmpDir)
		log.Fatalf("demo: inicializar cofre temporário: %v", err)
	}
	if err := seedDemoData(vm, tmpDir); err != nil {
		log.Printf("demo: aviso ao popular dados fictícios: %v", err)
	}
	log.Printf("[DEMO] Cofre temporário isolado pronto em %s (Keyring em memória — dados reais intactos)", dbPath)

	return &App{
		vault:    vm,
		ghClient: github.NewClient(),
		ssh:      sshops.NewManager(),
		cleanup: func() {
			_ = os.RemoveAll(tmpDir)
		},
	}
}

func seedDemoData(vm *vault.Manager, tmpDir string) error {
	store, err := vm.Store()
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	ts := func(d time.Duration) string {
		return now.Add(d).Format(time.RFC3339)
	}

	// Rename the default ws-default ("Principal") to "Acme Cloud" so the app
	// opens directly on populated demo data without an empty workspace.
	existingWS, err := store.ListWorkspaces()
	if err != nil {
		return err
	}
	var wsAcme model.Workspace
	if len(existingWS) > 0 {
		wsAcme, err = store.UpdateWorkspace(existingWS[0].ID, model.WorkspaceInput{
			Name:        "Acme Cloud",
			Description: "Produtos principais da Acme (ambiente de demonstração)",
			Color:       "#6E56CF",
		})
	} else {
		wsAcme, err = store.CreateWorkspace(model.WorkspaceInput{
			Name:        "Acme Cloud",
			Description: "Produtos principais da Acme (ambiente de demonstração)",
			Color:       "#6E56CF",
		})
	}
	if err != nil {
		return err
	}
	wsOpen, err := store.CreateWorkspace(model.WorkspaceInput{
		Name:        "Open Labs",
		Description: "Ferramentas open source e experimentos",
		Color:       "#2EA043",
	})
	if err != nil {
		return err
	}

	// Set a placeholder PAT strictly in the in-memory demo keyring so the
	// "GitHub não conectado" banner stays hidden for clean screenshots.
	if err := vm.SetSecret(vault.GitHubPATAccount(wsAcme.ID), "demo-not-a-real-token"); err != nil {
		return fmt.Errorf("configurar PAT fictício no keyring demo: %w", err)
	}

	// Helper to run git commands directly (no shell) inside a temp demo repo.
	runGit := func(dir string, args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Ana Souza",
			"GIT_AUTHOR_EMAIL=ana@example.test",
			"GIT_COMMITTER_NAME=Ana Souza",
			"GIT_COMMITTER_EMAIL=ana@example.test",
		)
		_ = cmd.Run()
	}

	// Helper to create a real tiny local git repo inside tmpDir so git status,
	// branch badges, commits (#123 cross-links), and .env Check all render cleanly.
	reposRoot := filepath.Join(tmpDir, "repos")
	makeRepoDir := func(name, branch, envExample, envLocal string, commits []string, makeDirty bool) string {
		dir := filepath.Join(reposRoot, name)
		_ = os.MkdirAll(dir, 0o700)
		_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+name+"\n\nRepositório fictício de demonstração.\n"), 0o600)
		if envExample != "" {
			_ = os.WriteFile(filepath.Join(dir, ".env.example"), []byte(envExample), 0o600)
		}
		if envLocal != "" {
			_ = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".env\n"), 0o600)
			_ = os.WriteFile(filepath.Join(dir, ".env"), []byte(envLocal), 0o600)
		}

		runGit(dir, "init", "-b", branch)
		runGit(dir, "config", "user.name", "Ana Souza")
		runGit(dir, "config", "user.email", "ana@example.test")
		runGit(dir, "add", ".")
		if len(commits) == 0 {
			commits = []string{"chore: estrutura inicial do projeto"}
		}
		runGit(dir, "commit", "-m", commits[0])
		for i := 1; i < len(commits); i++ {
			_ = os.WriteFile(
				filepath.Join(dir, "README.md"),
				[]byte(fmt.Sprintf("# %s\n\nRepositório fictício de demonstração (rev %d).\n", name, i+1)),
				0o600,
			)
			runGit(dir, "add", "README.md")
			runGit(dir, "commit", "-m", commits[i])
		}
		if makeDirty {
			_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+name+"\n\nAlteração pendente (demo).\n"), 0o600)
			_ = os.WriteFile(filepath.Join(dir, "NOTES.md"), []byte("Rascunho local de tarefa.\n"), 0o600)
		}
		return dir
	}

	apiEnvEx := "APP_ENV=development\nPORT=8080\nDATABASE_URL=\nREDIS_URL=\nJWT_SECRET=\nSTRIPE_WEBHOOK_SECRET=\n"
	apiEnvLocal := "APP_ENV=development\nPORT=8080\nDATABASE_URL=postgres://demo\nREDIS_URL=redis://localhost:6379\nDEBUG_SQL=true\n"
	webEnvEx := "VITE_API_URL=https://api.example.test\nVITE_APP_NAME=Acme\nVITE_SENTRY_DSN=\n"
	webEnvLocal := "VITE_API_URL=https://api.example.test\nVITE_APP_NAME=Acme\nVITE_SENTRY_DSN=placeholder\n"

	imports := []model.ImportRepoInput{
		{
			WorkspaceID: wsAcme.ID,
			LocalPath: makeRepoDir("acme-api", "main", apiEnvEx, apiEnvLocal, []string{
				"feat: estrutura inicial da API",
				"fix: renovar sessão automaticamente no checkout (#142)",
				"perf: otimizar timeout de conciliação (#139)",
			}, false),
			Name:          "acme-api",
			GroupName:     "acme-platform",
			RoleLabel:     "API",
			Color:         "#6E56CF",
			Tags:          []string{"go", "rest"},
			RemoteURL:     "git@github.com:acme-demo/acme-api.git",
			DefaultBranch: "main",
		},
		{
			WorkspaceID: wsAcme.ID,
			LocalPath: makeRepoDir("acme-web", "feat/checkout-v2", webEnvEx, webEnvLocal, []string{
				"feat: interface base em React",
				"feat: novo fluxo de checkout v2 (#142)",
			}, false),
			Name:          "acme-web",
			GroupName:     "acme-platform",
			RoleLabel:     "Web",
			Color:         "#3B82F6",
			Tags:          []string{"react", "ts"},
			RemoteURL:     "git@github.com:acme-demo/acme-web.git",
			DefaultBranch: "main",
		},
		{
			WorkspaceID: wsAcme.ID,
			LocalPath: makeRepoDir("acme-worker", "main", "QUEUE_URL=\nCONCURRENCY=4\n", "QUEUE_URL=amqp://demo\nCONCURRENCY=4\n", []string{
				"feat: fila assíncrona inicial (#121)",
				"chore: ajustar script de deploy e rollback (#135)",
			}, true),
			Name:          "acme-worker",
			GroupName:     "acme-platform",
			RoleLabel:     "Worker",
			Color:         "#F59E0B",
			Tags:          []string{"queue", "jobs"},
			RemoteURL:     "git@github.com:acme-demo/acme-worker.git",
			DefaultBranch: "main",
		},
		{
			WorkspaceID: wsAcme.ID,
			LocalPath: makeRepoDir("acme-issues", "main", "", "", []string{
				"docs: templates de issues e backlog",
			}, false),
			Name:          "acme-issues",
			GroupName:     "acme-platform",
			RoleLabel:     "Issues",
			Color:         "#10B981",
			Tags:          []string{"backlog"},
			RemoteURL:     "git@github.com:acme-demo/acme-issues.git",
			DefaultBranch: "main",
		},
		{
			WorkspaceID: wsAcme.ID,
			LocalPath: makeRepoDir("finops-engine", "develop", "BILLING_MODE=mock\n", "BILLING_MODE=mock\n", []string{
				"feat: motor de cálculo inicial",
			}, true),
			Name:          "finops-engine",
			GroupName:     "finops-core",
			RoleLabel:     "Core",
			Color:         "#8B5CF6",
			Tags:          []string{"rust", "billing"},
			RemoteURL:     "git@github.com:acme-demo/finops-engine.git",
			DefaultBranch: "main",
		},
		{
			WorkspaceID: wsAcme.ID,
			LocalPath: makeRepoDir("finops-dashboard", "main", "", "", []string{
				"feat: painel inicial de custos",
			}, false),
			Name:          "finops-dashboard",
			GroupName:     "finops-core",
			RoleLabel:     "App",
			Color:         "#06B6D4",
			Tags:          []string{"react"},
			RemoteURL:     "git@github.com:acme-demo/finops-dashboard.git",
			DefaultBranch: "main",
		},
		{
			WorkspaceID: wsAcme.ID,
			LocalPath: makeRepoDir("mobile-app", "release/2.4", "", "", []string{
				"feat: aplicativo mobile v2.4",
			}, false),
			Name:          "mobile-app",
			GroupName:     "mobile-suite",
			RoleLabel:     "Mobile",
			Color:         "#EC4899",
			Tags:          []string{"expo", "ios", "android"},
			RemoteURL:     "git@github.com:acme-demo/mobile-app.git",
			DefaultBranch: "main",
		},
		{
			WorkspaceID: wsOpen.ID,
			LocalPath: makeRepoDir("nova-cli", "main", "", "", []string{
				"feat: CLI inicial open source",
			}, false),
			Name:          "nova-cli",
			GroupName:     "nova-cli",
			RoleLabel:     "CLI",
			Color:         "#2EA043",
			Tags:          []string{"oss", "go"},
			RemoteURL:     "git@github.com:open-labs-demo/nova-cli.git",
			DefaultBranch: "main",
		},
	}

	if _, err := store.ImportRepositories(imports); err != nil {
		return err
	}

	groups, err := store.ListGroups(wsAcme.ID)
	if err != nil {
		return err
	}
	groupByName := map[string]model.SystemGroup{}
	for _, g := range groups {
		groupByName[g.Name] = g
	}
	acmeGroup := groupByName["acme-platform"]

	// Update realistic Git statuses
	repos, err := store.ListRepositories(wsAcme.ID)
	if err != nil {
		return err
	}
	repoByName := map[string]model.Repository{}
	for _, r := range repos {
		repoByName[r.Name] = r
	}

	statuses := []model.RepoSyncStatus{
		{RepoID: repoByName["acme-api"].ID, RepoName: "acme-api", CurrentBranch: "main", AheadCount: 0, BehindCount: 0, DirtyCount: 0, SyncedAt: ts(-4 * time.Minute)},
		{RepoID: repoByName["acme-web"].ID, RepoName: "acme-web", CurrentBranch: "feat/checkout-v2", AheadCount: 2, BehindCount: 0, DirtyCount: 0, SyncedAt: ts(-4 * time.Minute)},
		{RepoID: repoByName["acme-worker"].ID, RepoName: "acme-worker", CurrentBranch: "main", AheadCount: 0, BehindCount: 1, DirtyCount: 3, SyncedAt: ts(-4 * time.Minute)},
		{RepoID: repoByName["acme-issues"].ID, RepoName: "acme-issues", CurrentBranch: "main", AheadCount: 0, BehindCount: 0, DirtyCount: 0, SyncedAt: ts(-4 * time.Minute)},
		{RepoID: repoByName["finops-engine"].ID, RepoName: "finops-engine", CurrentBranch: "develop", AheadCount: 1, BehindCount: 2, DirtyCount: 1, SyncedAt: ts(-18 * time.Minute)},
		{RepoID: repoByName["finops-dashboard"].ID, RepoName: "finops-dashboard", CurrentBranch: "main", AheadCount: 0, BehindCount: 0, DirtyCount: 0, SyncedAt: ts(-18 * time.Minute)},
		{RepoID: repoByName["mobile-app"].ID, RepoName: "mobile-app", CurrentBranch: "release/2.4", AheadCount: 4, BehindCount: 0, DirtyCount: 0, SyncedAt: ts(-42 * time.Minute)},
	}
	for _, st := range statuses {
		if st.RepoID == "" {
			continue
		}
		if err := store.UpdateRepoGitStatus(st, true); err != nil {
			return fmt.Errorf("atualizar status demo %s: %w", st.RepoName, err)
		}
	}

	// Seed cached GitHub issues
	issuesRepo := repoByName["acme-issues"]
	if issuesRepo.ID != "" && acmeGroup.ID != "" {
		gid := acmeGroup.ID
		if err := store.UpsertIssues(&gid, issuesRepo.ID, []github.IssuePayload{
			{
				Number:        142,
				Title:         "Corrigir renovação automática de sessão no checkout",
				State:         "open",
				Labels:        []string{"bug", "prioridade-alta"},
				Assignees:     []string{"ana.souza"},
				CommentsCount: 4,
				HTMLURL:       "https://github.com/acme-demo/acme-issues/issues/142",
				UpdatedAt:     ts(-2 * time.Hour),
			},
			{
				Number:        139,
				Title:         "Timeout intermitente no endpoint de conciliação",
				State:         "open",
				Labels:        []string{"backend", "bug"},
				Assignees:     []string{"lucas.dev"},
				CommentsCount: 2,
				HTMLURL:       "https://github.com/acme-demo/acme-issues/issues/139",
				UpdatedAt:     ts(-6 * time.Hour),
			},
			{
				Number:        135,
				Title:         "Atualizar script de deploy com rollback automático",
				State:         "open",
				Labels:        []string{"devops", "enhancement"},
				Assignees:     []string{"tiago"},
				CommentsCount: 1,
				HTMLURL:       "https://github.com/acme-demo/acme-issues/issues/135",
				UpdatedAt:     ts(-20 * time.Hour),
			},
			{
				Number:        128,
				Title:         "Adicionar rate limiting por IP na API pública",
				State:         "open",
				Labels:        []string{"security"},
				Assignees:     []string{"marina.sec"},
				CommentsCount: 6,
				HTMLURL:       "https://github.com/acme-demo/acme-issues/issues/128",
				UpdatedAt:     ts(-36 * time.Hour),
			},
			{
				Number:        121,
				Title:         "Migrar fila de notificações para worker dedicado",
				State:         "closed",
				Labels:        []string{"backend"},
				Assignees:     []string{"lucas.dev"},
				CommentsCount: 3,
				HTMLURL:       "https://github.com/acme-demo/acme-issues/issues/121",
				UpdatedAt:     ts(-72 * time.Hour),
			},
		}, ts(-12*time.Minute)); err != nil {
			return fmt.Errorf("inserir issues demo: %w", err)
		}
	}

	// Seed Markdown Docs
	if acmeGroup.ID != "" {
		if _, err := store.CreateNoteDoc(model.NoteDocInput{
			GroupID: acmeGroup.ID,
			DocType: "Runbook",
			Title:   "Runbook de Deploy — Produção",
			Tags:    []string{"deploy", "producao"},
			ContentMD: "# Runbook de Deploy — acme-platform\n\n" +
				"## Checklist pré-deploy\n" +
				"- [x] CI verde na branch `main`\n" +
				"- [x] Variáveis conferidas na aba **.env Check**\n" +
				"- [x] Backup recente validado\n\n" +
				"## Comando padrão\n" +
				"```bash\n" +
				"cd /srv/acme-api && docker compose pull && docker compose up -d --remove-orphans\n" +
				"```\n\n" +
				"## Rollback rápido\n" +
				"Se o healthcheck `/healthz` não responder em 30s, retorne para a tag anterior e notifique o canal `#ops-demo`.",
		}); err != nil {
			return fmt.Errorf("criar doc runbook demo: %w", err)
		}
		if _, err := store.CreateNoteDoc(model.NoteDocInput{
			GroupID: acmeGroup.ID,
			DocType: "Arquitetura",
			Title:   "Visão geral da arquitetura",
			Tags:    []string{"arquitetura", "api"},
			ContentMD: "# Arquitetura — acme-platform\n\n" +
				"| Serviço | Papel | Stack |\n" +
				"| :--- | :--- | :--- |\n" +
				"| **acme-api** | API REST principal | Go + PostgreSQL |\n" +
				"| **acme-web** | Interface do cliente | React + TypeScript |\n" +
				"| **acme-worker** | Filas assíncronas | Go + Redis |\n\n" +
				"> Todos os dados exibidos neste ambiente são 100% fictícios para demonstração.",
		}); err != nil {
			return fmt.Errorf("criar doc arquitetura demo: %w", err)
		}
	}

	// Seed dummy KeyAssets (non-secret placeholder files in temp dir with 0600 perms)
	keysDir := vm.KeysDir()
	if err := os.MkdirAll(keysDir, 0o700); err != nil {
		return fmt.Errorf("criar diretório de chaves demo: %w", err)
	}
	makeFakeKey := func(filename string) (string, error) {
		p := filepath.Join(keysDir, filename)
		if err := os.WriteFile(p, []byte("DEMO PLACEHOLDER - NOT A REAL KEY\n"), 0o600); err != nil {
			return "", err
		}
		return filename, nil
	}

	if acmeGroup.ID != "" {
		gid := acmeGroup.ID
		stgKeyFile, err := makeFakeKey("acme-staging.pem.demo")
		if err != nil {
			return fmt.Errorf("criar chave staging demo: %w", err)
		}
		prodKeyFile, err := makeFakeKey("acme-prod.pem.demo")
		if err != nil {
			return fmt.Errorf("criar chave prod demo: %w", err)
		}

		stgKey, err := store.CreateKeyAsset(
			uuid.NewString(), wsAcme.ID, &gid,
			"acme-staging.pem", "PEM", stgKeyFile,
			"SHA256:demoStagingKeyPlaceholder00000000000001", false, "",
		)
		if err != nil {
			return fmt.Errorf("registrar chave staging demo: %w", err)
		}
		prodKey, err := store.CreateKeyAsset(
			uuid.NewString(), wsAcme.ID, &gid,
			"acme-prod.pem", "PEM", prodKeyFile,
			"SHA256:demoProductionKeyPlaceholder000000000002", true, "",
		)
		if err != nil {
			return fmt.Errorf("registrar chave prod demo: %w", err)
		}

		stgKeyID := stgKey.ID
		prodKeyID := prodKey.ID

		stgSrv, err := store.CreateServerProfile(model.ServerProfileInput{
			WorkspaceID:      wsAcme.ID,
			GroupID:          acmeGroup.ID,
			Name:             "Staging API Server",
			EnvironmentLabel: "Staging",
			IsCritical:       false,
			Host:             "192.0.2.22",
			Port:             22,
			User:             "ubuntu",
			KeyAssetID:       &stgKeyID,
			DeployCmd:        "cd /srv/acme-api && ./scripts/deploy.sh staging",
			Notes:            "Ambiente de homologação para QA (host fictício).",
		})
		if err != nil {
			return fmt.Errorf("criar servidor staging demo: %w", err)
		}
		prodSrv, err := store.CreateServerProfile(model.ServerProfileInput{
			WorkspaceID:      wsAcme.ID,
			GroupID:          acmeGroup.ID,
			Name:             "Production API Server",
			EnvironmentLabel: "Produção",
			IsCritical:       true,
			Host:             "198.51.100.10",
			Port:             22,
			User:             "deploy",
			KeyAssetID:       &prodKeyID,
			DeployCmd:        "cd /srv/acme-api && docker compose pull && docker compose up -d",
			Notes:            "Servidor crítico de produção — exige confirmação explícita (host fictício).",
		})
		if err != nil {
			return fmt.Errorf("criar servidor prod demo: %w", err)
		}
		if _, err := store.CreateServerProfile(model.ServerProfileInput{
			WorkspaceID:      wsAcme.ID,
			GroupID:          acmeGroup.ID,
			Name:             "Async Worker Node",
			EnvironmentLabel: "Produção",
			IsCritical:       true,
			Host:             "198.51.100.24",
			Port:             22,
			User:             "deploy",
			KeyAssetID:       &prodKeyID,
			DeployCmd:        "cd /srv/acme-worker && systemctl restart acme-worker",
			Notes:            "Processamento de filas e webhooks (host fictício).",
		}); err != nil {
			return fmt.Errorf("criar servidor worker demo: %w", err)
		}

		exitZero := 0
		stgSrvID := stgSrv.ID
		prodSrvID := prodSrv.ID
		if _, err := store.AddAuditLog(db.AuditInput{
			Action:     "key.import",
			Category:   "key",
			GroupID:    &gid,
			GroupName:  acmeGroup.Name,
			TargetName: "acme-prod.pem",
			Status:     "success",
			Detail:     "Chave fictícia registrada no modo demo",
		}); err != nil {
			return fmt.Errorf("registrar audit key demo: %w", err)
		}
		if _, err := store.AddAuditLog(db.AuditInput{
			Action:     "deploy.run",
			Category:   "deploy",
			GroupID:    &gid,
			GroupName:  acmeGroup.Name,
			ServerID:   &stgSrvID,
			ServerName: stgSrv.Name,
			TargetName: stgSrv.Host,
			Status:     "success",
			ExitCode:   &exitZero,
			Detail:     "Deploy concluído com sucesso em staging (demo)",
		}); err != nil {
			return fmt.Errorf("registrar audit deploy staging demo: %w", err)
		}
		if _, err := store.AddAuditLog(db.AuditInput{
			Action:     "deploy.confirm",
			Category:   "deploy",
			GroupID:    &gid,
			GroupName:  acmeGroup.Name,
			ServerID:   &prodSrvID,
			ServerName: prodSrv.Name,
			TargetName: prodSrv.Host,
			Status:     "cancelled",
			Detail:     "Confirmação crítica cancelada pelo usuário (demo)",
		}); err != nil {
			return fmt.Errorf("registrar audit deploy prod demo: %w", err)
		}
	}

	return nil
}
