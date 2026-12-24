package db

import (
	"fmt"
	"strings"
	"time"
)

type migration struct {
	version int
	name    string
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		name:    "phase1_groups_and_repositories",
		sql: `
CREATE TABLE IF NOT EXISTS system_groups (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	slug TEXT NOT NULL UNIQUE,
	description TEXT NOT NULL DEFAULT '',
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS repositories (
	id TEXT PRIMARY KEY,
	group_id TEXT NULL,
	name TEXT NOT NULL,
	role_label TEXT NOT NULL DEFAULT '',
	tags_json TEXT NOT NULL DEFAULT '[]',
	local_path TEXT NOT NULL UNIQUE,
	remote_url TEXT NOT NULL DEFAULT '',
	default_branch TEXT NOT NULL DEFAULT '',
	last_sync_at TEXT NULL,
	FOREIGN KEY (group_id) REFERENCES system_groups(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_repositories_group_id ON repositories(group_id);
CREATE INDEX IF NOT EXISTS idx_system_groups_sort_order ON system_groups(sort_order, name);
`,
	},
	{
		version: 2,
		name:    "phase2_workspaces_colors_git_status_and_issues_cache",
		sql: `
CREATE TABLE IF NOT EXISTS workspaces (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	slug TEXT NOT NULL UNIQUE,
	description TEXT NOT NULL DEFAULT '',
	color TEXT NOT NULL DEFAULT '',
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);

INSERT OR IGNORE INTO workspaces (id, name, slug, description, color, sort_order, created_at)
VALUES ('ws-default', 'Principal', 'principal', 'Workspace padrão', '#6e56cf', 0, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

ALTER TABLE system_groups ADD COLUMN workspace_id TEXT NOT NULL DEFAULT 'ws-default';
ALTER TABLE system_groups ADD COLUMN color TEXT NOT NULL DEFAULT '';

ALTER TABLE repositories ADD COLUMN workspace_id TEXT NOT NULL DEFAULT 'ws-default';
ALTER TABLE repositories ADD COLUMN color TEXT NOT NULL DEFAULT '';
ALTER TABLE repositories ADD COLUMN current_branch TEXT NOT NULL DEFAULT '';
ALTER TABLE repositories ADD COLUMN ahead_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE repositories ADD COLUMN behind_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE repositories ADD COLUMN dirty_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE repositories ADD COLUMN last_error TEXT NOT NULL DEFAULT '';
ALTER TABLE repositories ADD COLUMN issues_synced_at TEXT NULL;

UPDATE repositories SET current_branch = default_branch WHERE current_branch = '' AND default_branch != '';

CREATE INDEX IF NOT EXISTS idx_system_groups_workspace_id ON system_groups(workspace_id, sort_order);
CREATE INDEX IF NOT EXISTS idx_repositories_workspace_id ON repositories(workspace_id);

CREATE TABLE IF NOT EXISTS issues_cache (
	id TEXT PRIMARY KEY,
	group_id TEXT NULL,
	repo_id TEXT NOT NULL,
	number INTEGER NOT NULL,
	title TEXT NOT NULL,
	state TEXT NOT NULL,
	labels_json TEXT NOT NULL DEFAULT '[]',
	assignees_json TEXT NOT NULL DEFAULT '[]',
	html_url TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL,
	UNIQUE(repo_id, number),
	FOREIGN KEY (group_id) REFERENCES system_groups(id) ON DELETE SET NULL,
	FOREIGN KEY (repo_id) REFERENCES repositories(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_issues_cache_group_state ON issues_cache(group_id, state);
CREATE INDEX IF NOT EXISTS idx_issues_cache_repo_number ON issues_cache(repo_id, number);
`,
	},
	{
		version: 3,
		name:    "phase3_note_docs_fts5_keys_and_servers",
		sql: `
CREATE TABLE IF NOT EXISTS note_docs (
	id TEXT PRIMARY KEY,
	group_id TEXT NOT NULL,
	doc_type TEXT NOT NULL DEFAULT 'Lembrete',
	title TEXT NOT NULL,
	content_md TEXT NOT NULL DEFAULT '',
	tags_json TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	FOREIGN KEY (group_id) REFERENCES system_groups(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_note_docs_group_id ON note_docs(group_id, updated_at DESC);

CREATE VIRTUAL TABLE IF NOT EXISTS note_docs_fts USING fts5(
	note_id UNINDEXED,
	group_id UNINDEXED,
	title,
	doc_type,
	content_md,
	tags,
	tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TABLE IF NOT EXISTS key_assets (
	id TEXT PRIMARY KEY,
	workspace_id TEXT NOT NULL,
	group_id TEXT NULL,
	name TEXT NOT NULL,
	key_type TEXT NOT NULL DEFAULT 'ssh_ed25519',
	vault_path TEXT NOT NULL UNIQUE,
	fingerprint TEXT NOT NULL DEFAULT '',
	has_passphrase INTEGER NOT NULL DEFAULT 0,
	passphrase_keyring_ref TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
	FOREIGN KEY (group_id) REFERENCES system_groups(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_key_assets_workspace_id ON key_assets(workspace_id);
CREATE INDEX IF NOT EXISTS idx_key_assets_group_id ON key_assets(group_id);

CREATE TABLE IF NOT EXISTS server_profiles (
	id TEXT PRIMARY KEY,
	group_id TEXT NOT NULL,
	name TEXT NOT NULL,
	environment_label TEXT NOT NULL DEFAULT 'Desenvolvimento',
	is_critical INTEGER NOT NULL DEFAULT 0,
	host TEXT NOT NULL,
	port INTEGER NOT NULL DEFAULT 22,
	user TEXT NOT NULL,
	key_asset_id TEXT NULL,
	deploy_cmd TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	FOREIGN KEY (group_id) REFERENCES system_groups(id) ON DELETE CASCADE,
	FOREIGN KEY (key_asset_id) REFERENCES key_assets(id) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_server_profiles_group_id ON server_profiles(group_id);
CREATE INDEX IF NOT EXISTS idx_server_profiles_key_asset_id ON server_profiles(key_asset_id);
`,
	},
	{
		version: 4,
		name:    "phase4_preferences_and_audit_logs",
		sql: `
CREATE TABLE IF NOT EXISTS app_settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_logs (
	id TEXT PRIMARY KEY,
	action TEXT NOT NULL,
	category TEXT NOT NULL,
	group_id TEXT NULL,
	group_name TEXT NOT NULL DEFAULT '',
	server_id TEXT NULL,
	server_name TEXT NOT NULL DEFAULT '',
	target_name TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	exit_code INTEGER NULL,
	detail TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_group_id ON audit_logs(group_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_category ON audit_logs(category, created_at DESC);
`,
	},
	{
		version: 5,
		name:    "phase5_workspace_servers_and_group_links",
		sql: `
CREATE TABLE IF NOT EXISTS server_profiles_v5 (
	id TEXT PRIMARY KEY,
	workspace_id TEXT NOT NULL,
	name TEXT NOT NULL,
	environment_label TEXT NOT NULL DEFAULT 'Desenvolvimento',
	is_critical INTEGER NOT NULL DEFAULT 0,
	host TEXT NOT NULL,
	port INTEGER NOT NULL DEFAULT 22,
	user TEXT NOT NULL,
	key_asset_id TEXT NULL,
	deploy_cmd TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
	FOREIGN KEY (key_asset_id) REFERENCES key_assets(id) ON DELETE RESTRICT
);

INSERT INTO server_profiles_v5 (
	id, workspace_id, name, environment_label, is_critical, host, port, user,
	key_asset_id, deploy_cmd, notes, created_at, updated_at
)
SELECT
	s.id, g.workspace_id, s.name, s.environment_label, s.is_critical, s.host, s.port, s.user,
	s.key_asset_id, s.deploy_cmd, s.notes, s.created_at, s.updated_at
FROM server_profiles s
JOIN system_groups g ON g.id = s.group_id;

CREATE TABLE IF NOT EXISTS server_group_links_tmp (
	server_id TEXT NOT NULL,
	group_id TEXT NOT NULL,
	deploy_cmd TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

INSERT INTO server_group_links_tmp (server_id, group_id, deploy_cmd, notes, created_at)
SELECT s.id, s.group_id, s.deploy_cmd, s.notes, s.created_at
FROM server_profiles s;

DROP TABLE server_profiles;
ALTER TABLE server_profiles_v5 RENAME TO server_profiles;

CREATE TABLE IF NOT EXISTS server_group_links (
	server_id TEXT NOT NULL,
	group_id TEXT NOT NULL,
	deploy_cmd TEXT NOT NULL DEFAULT '',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	PRIMARY KEY (server_id, group_id),
	FOREIGN KEY (server_id) REFERENCES server_profiles(id) ON DELETE CASCADE,
	FOREIGN KEY (group_id) REFERENCES system_groups(id) ON DELETE CASCADE
);

INSERT OR IGNORE INTO server_group_links (server_id, group_id, deploy_cmd, notes, created_at)
SELECT server_id, group_id, deploy_cmd, notes, created_at FROM server_group_links_tmp;

DROP TABLE server_group_links_tmp;

CREATE INDEX IF NOT EXISTS idx_server_profiles_workspace_id ON server_profiles(workspace_id);
CREATE INDEX IF NOT EXISTS idx_server_profiles_key_asset_id ON server_profiles(key_asset_id);
CREATE INDEX IF NOT EXISTS idx_server_group_links_group_id ON server_group_links(group_id);
`,
	},
	{
		version: 6,
		name:    "issues_comments_count",
		sql: `
ALTER TABLE issues_cache ADD COLUMN comments_count INTEGER NOT NULL DEFAULT 0;
`,
	},
	{
		version: 7,
		name:    "issues_seen_comments_count",
		sql: `
ALTER TABLE issues_cache ADD COLUMN seen_comments_count INTEGER NOT NULL DEFAULT 0;
UPDATE issues_cache SET seen_comments_count = comments_count;
`,
	},
}

func (s *Store) migrate() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.sql.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TEXT NOT NULL
		);
	`); err != nil {
		return fmt.Errorf("criar tabela schema_migrations: %w", err)
	}

	for _, m := range migrations {
		var exists int
		if err := s.sql.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE version = ?;", m.version).Scan(&exists); err != nil {
			return fmt.Errorf("verificar migration %d: %w", m.version, err)
		}
		if exists > 0 {
			continue
		}

		tx, err := s.sql.Begin()
		if err != nil {
			return fmt.Errorf("iniciar transação migration %d: %w", m.version, err)
		}

		if _, err := tx.Exec(m.sql); err != nil {
			_ = tx.Rollback()
			if strings.Contains(strings.ToLower(err.Error()), "no such module: fts5") {
				return fmt.Errorf("FTS5 não habilitado neste binário (migration %d): reinicie com `wails dev -tags webkit2_41,fts5` (ou `wails build -tags webkit2_41,fts5` / `go test -tags fts5`)", m.version)
			}
			return fmt.Errorf("aplicar migration %d (%s): %w", m.version, m.name, err)
		}

		if _, err := tx.Exec(
			"INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?);",
			m.version,
			m.name,
			time.Now().UTC().Format(time.RFC3339),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("registrar migration %d: %w", m.version, err)
		}

		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
	}

	return nil
}
