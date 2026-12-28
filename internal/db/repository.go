package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitprot/internal/model"
)

var (
	nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)
	scpPassRegex = regexp.MustCompile(`^([^:@/\s]+):[^@/\s]+@([A-Za-z0-9._-]+:.*)$`)
	scpSafeRegex = regexp.MustCompile(`^[^:@/\s]+@[A-Za-z0-9._-]+:[^\s]+$`)
)

func sanitizeRemoteURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if m := scpPassRegex.FindStringSubmatch(trimmed); len(m) == 3 {
		return m[1] + "@" + m[2]
	}
	if scpSafeRegex.MatchString(trimmed) {
		return trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	if u.Scheme == "" || u.User == nil {
		return trimmed
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "git":
		u.User = nil
		return u.String()
	case "ssh":
		if _, hasPass := u.User.Password(); hasPass {
			u.User = url.User(u.User.Username())
			return u.String()
		}
	}
	return trimmed
}

func validateGitPath(localPath string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(localPath))
	if clean == "" || clean == "." || !filepath.IsAbs(clean) {
		return "", fmt.Errorf("caminho local deve ser absoluto: %s", localPath)
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", fmt.Errorf("caminho inacessível (%s): %w", clean, err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("caminho inacessível (%s): %w", resolved, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("caminho não é um diretório: %s", resolved)
	}
	if _, err := os.Stat(filepath.Join(resolved, ".git")); err != nil {
		return "", fmt.Errorf("diretório não contém repositório .git: %s", resolved)
	}
	return filepath.Clean(resolved), nil
}

func marshalTags(tags []string) string {
	clean := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, t := range tags {
		v := strings.TrimSpace(t)
		if v == "" {
			continue
		}
		key := strings.ToLower(v)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		clean = append(clean, v)
	}
	data, _ := json.Marshal(clean)
	return string(data)
}

func unmarshalTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

// Slugify converts a free-form name into a normalized URL-safe slug.
func Slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = nonSlugChars.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "grupo"
	}
	return s
}

func normalizeWorkspaceID(raw string) string {
	return strings.TrimSpace(raw)
}

// ListGroups returns SystemGroups inside workspaceID, ordered by sort_order then name.
func (s *Store) ListGroups(workspaceID string) ([]model.SystemGroup, error) {
	wsID := normalizeWorkspaceID(workspaceID)
	if wsID == "" {
		return nil, fmt.Errorf("workspace_id é obrigatório")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.sql.Query(`
		SELECT g.id, g.workspace_id, g.name, g.slug, g.description, g.color, g.sort_order, g.created_at,
		       COUNT(r.id) AS repo_count
		FROM system_groups g
		LEFT JOIN repositories r ON r.group_id = g.id AND r.workspace_id = g.workspace_id
		WHERE g.workspace_id = ?
		GROUP BY g.id
		ORDER BY g.sort_order ASC, LOWER(g.name) ASC;
	`, wsID)
	if err != nil {
		return nil, fmt.Errorf("listar grupos: %w", err)
	}
	defer rows.Close()

	groups := make([]model.SystemGroup, 0)
	for rows.Next() {
		var g model.SystemGroup
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.Name, &g.Slug, &g.Description, &g.Color, &g.SortOrder, &g.CreatedAt, &g.RepoCount); err != nil {
			return nil, fmt.Errorf("ler grupo: %w", err)
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

// GetGroup fetches a single SystemGroup by ID.
func (s *Store) GetGroup(id string) (model.SystemGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var g model.SystemGroup
	if err := s.sql.QueryRow(`
		SELECT g.id, g.workspace_id, g.name, g.slug, g.description, g.color, g.sort_order, g.created_at,
		       (SELECT COUNT(*) FROM repositories r WHERE r.group_id = g.id AND r.workspace_id = g.workspace_id)
		FROM system_groups g WHERE g.id = ?;
	`, id).Scan(&g.ID, &g.WorkspaceID, &g.Name, &g.Slug, &g.Description, &g.Color, &g.SortOrder, &g.CreatedAt, &g.RepoCount); err != nil {
		return model.SystemGroup{}, fmt.Errorf("grupo não encontrado: %w", err)
	}
	return g, nil
}

func (s *Store) uniqueSlugLocked(tx *sql.Tx, base string, excludeID string) (string, error) {
	slug := base
	for suffix := 2; suffix < 1000; suffix++ {
		var count int
		var err error
		if excludeID != "" {
			err = tx.QueryRow("SELECT COUNT(*) FROM system_groups WHERE slug = ? AND id != ?;", slug, excludeID).Scan(&count)
		} else {
			err = tx.QueryRow("SELECT COUNT(*) FROM system_groups WHERE slug = ?;", slug).Scan(&count)
		}
		if err != nil {
			return "", err
		}
		if count == 0 {
			return slug, nil
		}
		slug = fmt.Sprintf("%s-%d", base, suffix)
	}
	return "", fmt.Errorf("não foi possível gerar slug único para %q", base)
}

// CreateGroup creates a new SystemGroup inside the target workspace.
func (s *Store) CreateGroup(input model.GroupInput) (model.SystemGroup, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return model.SystemGroup{}, fmt.Errorf("nome do grupo é obrigatório")
	}
	wsID := normalizeWorkspaceID(input.WorkspaceID)
	if wsID == "" {
		return model.SystemGroup{}, fmt.Errorf("workspace_id é obrigatório")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.SystemGroup{}, err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return model.SystemGroup{}, err
	}

	var wsExists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM workspaces WHERE id = ?;", wsID).Scan(&wsExists); err != nil || wsExists == 0 {
		_ = tx.Rollback()
		return model.SystemGroup{}, fmt.Errorf("workspace não encontrado")
	}

	slug, err := s.uniqueSlugLocked(tx, Slugify(name), "")
	if err != nil {
		_ = tx.Rollback()
		return model.SystemGroup{}, err
	}

	sortOrder := input.SortOrder
	if sortOrder == 0 {
		var maxOrder int
		_ = tx.QueryRow("SELECT COALESCE(MAX(sort_order), -1) FROM system_groups WHERE workspace_id = ?;", wsID).Scan(&maxOrder)
		sortOrder = maxOrder + 1
	}

	g := model.SystemGroup{
		ID:          uuid.NewString(),
		WorkspaceID: wsID,
		Name:        name,
		Slug:        slug,
		Description: strings.TrimSpace(input.Description),
		Color:       normalizeColor(input.Color),
		SortOrder:   sortOrder,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}

	if _, err := tx.Exec(
		"INSERT INTO system_groups (id, workspace_id, name, slug, description, color, sort_order, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?);",
		g.ID, g.WorkspaceID, g.Name, g.Slug, g.Description, g.Color, g.SortOrder, g.CreatedAt,
	); err != nil {
		_ = tx.Rollback()
		return model.SystemGroup{}, fmt.Errorf("criar grupo: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return model.SystemGroup{}, err
	}
	return g, nil
}

// UpdateGroup renames or updates metadata and color for an existing SystemGroup.
func (s *Store) UpdateGroup(id string, input model.GroupInput) (model.SystemGroup, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return model.SystemGroup{}, fmt.Errorf("nome do grupo é obrigatório")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.SystemGroup{}, err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return model.SystemGroup{}, err
	}

	slug, err := s.uniqueSlugLocked(tx, Slugify(name), id)
	if err != nil {
		_ = tx.Rollback()
		return model.SystemGroup{}, err
	}

	res, err := tx.Exec(
		"UPDATE system_groups SET name = ?, slug = ?, description = ?, color = ?, sort_order = ? WHERE id = ?;",
		name, slug, strings.TrimSpace(input.Description), normalizeColor(input.Color), input.SortOrder, id,
	)
	if err != nil {
		_ = tx.Rollback()
		return model.SystemGroup{}, fmt.Errorf("atualizar grupo: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		_ = tx.Rollback()
		return model.SystemGroup{}, fmt.Errorf("grupo não encontrado")
	}

	var g model.SystemGroup
	if err := tx.QueryRow(`
		SELECT g.id, g.workspace_id, g.name, g.slug, g.description, g.color, g.sort_order, g.created_at,
		       (SELECT COUNT(*) FROM repositories r WHERE r.group_id = g.id AND r.workspace_id = g.workspace_id)
		FROM system_groups g WHERE g.id = ?;
	`, id).Scan(&g.ID, &g.WorkspaceID, &g.Name, &g.Slug, &g.Description, &g.Color, &g.SortOrder, &g.CreatedAt, &g.RepoCount); err != nil {
		_ = tx.Rollback()
		return model.SystemGroup{}, err
	}

	if err := tx.Commit(); err != nil {
		return model.SystemGroup{}, err
	}
	return g, nil
}

// ReorderGroups persists the drag-and-drop ordering of SystemGroups inside a workspace.
func (s *Store) ReorderGroups(workspaceID string, orderedIDs []string) error {
	if len(orderedIDs) == 0 {
		return nil
	}
	wsID := normalizeWorkspaceID(workspaceID)
	if wsID == "" {
		return fmt.Errorf("workspace_id é obrigatório")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return err
	}
	var wsExists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM workspaces WHERE id = ?;", wsID).Scan(&wsExists); err != nil || wsExists == 0 {
		_ = tx.Rollback()
		return fmt.Errorf("workspace não encontrado")
	}
	stmt, err := tx.Prepare("UPDATE system_groups SET sort_order = ? WHERE id = ? AND workspace_id = ?;")
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()

	for idx, id := range orderedIDs {
		if _, err := stmt.Exec(idx, id, wsID); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("reordenar grupos: %w", err)
		}
	}
	return tx.Commit()
}

// GroupDeleteSummary captures counts and removed exclusive keys returned by DeleteGroupConfirmed.
type GroupDeleteSummary struct {
	GroupID              string
	GroupName            string
	ReposCount           int
	DocsCount            int
	ServersCount         int
	CriticalServersCount int
	ExclusiveKeysCount   int
	KeyAction            string
	DeletedKeys          []KeyAssetRecord
}

// DeleteGroup deletes a SystemGroup. Associated repositories become ungrouped (group_id = NULL); disk files are untouched.
func (s *Store) DeleteGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return err
	}
	// SQLite ON DELETE CASCADE does not fire triggers, so clean up FTS5 rows explicitly.
	if _, err := tx.Exec("DELETE FROM note_docs_fts WHERE group_id = ?;", id); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("limpar índice FTS do grupo: %w", err)
	}
	res, err := tx.Exec("DELETE FROM system_groups WHERE id = ?;", id)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("excluir grupo: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		_ = tx.Rollback()
		return fmt.Errorf("grupo não encontrado")
	}
	return tx.Commit()
}

// DeleteGroupConfirmed atomically validates confirmation rules and key scoping before deleting a SystemGroup.
// - Groups with repos, docs, servers, or exclusive keys require confirmText to match the exact group name.
// - Groups with exclusive key_assets require keyAction to be "share" or "delete".
// - Repositories become ungrouped (group_id = NULL); disk files are never deleted.
func (s *Store) DeleteGroupConfirmed(id, confirmText, keyAction string) (GroupDeleteSummary, error) {
	groupID := strings.TrimSpace(id)
	if groupID == "" {
		return GroupDeleteSummary{}, fmt.Errorf("id do grupo é obrigatório")
	}
	action := strings.TrimSpace(keyAction)
	if action != "" && action != "share" && action != "delete" {
		return GroupDeleteSummary{}, fmt.Errorf("ação para chaves exclusivas inválida: use \"share\" ou \"delete\"")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return GroupDeleteSummary{}, err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return GroupDeleteSummary{}, err
	}

	var summary GroupDeleteSummary
	summary.GroupID = groupID
	if err := tx.QueryRow("SELECT name FROM system_groups WHERE id = ?;", groupID).Scan(&summary.GroupName); err != nil {
		_ = tx.Rollback()
		return GroupDeleteSummary{}, fmt.Errorf("grupo não encontrado")
	}

	if err := tx.QueryRow("SELECT COUNT(*) FROM repositories WHERE group_id = ?;", groupID).Scan(&summary.ReposCount); err != nil {
		_ = tx.Rollback()
		return GroupDeleteSummary{}, fmt.Errorf("contar repositórios do grupo: %w", err)
	}
	if err := tx.QueryRow("SELECT COUNT(*) FROM note_docs WHERE group_id = ?;", groupID).Scan(&summary.DocsCount); err != nil {
		_ = tx.Rollback()
		return GroupDeleteSummary{}, fmt.Errorf("contar docs do grupo: %w", err)
	}
	if err := tx.QueryRow(`
		SELECT COUNT(*), COALESCE(SUM(CASE WHEN s.is_critical != 0 THEN 1 ELSE 0 END), 0)
		FROM server_group_links l
		JOIN server_profiles s ON s.id = l.server_id
		WHERE l.group_id = ?;
	`, groupID).Scan(&summary.ServersCount, &summary.CriticalServersCount); err != nil {
		_ = tx.Rollback()
		return GroupDeleteSummary{}, fmt.Errorf("contar servidores vinculados ao grupo: %w", err)
	}

	var exclusiveKeys []KeyAssetRecord
	kRows, err := tx.Query(`
		SELECT id, workspace_id, group_id, name, key_type, vault_path, fingerprint, has_passphrase, passphrase_keyring_ref, created_at
		FROM key_assets WHERE group_id = ? ORDER BY LOWER(name) ASC;
	`, groupID)
	if err != nil {
		_ = tx.Rollback()
		return GroupDeleteSummary{}, fmt.Errorf("listar chaves exclusivas do grupo: %w", err)
	}
	for kRows.Next() {
		var rec KeyAssetRecord
		var g sql.NullString
		var hasPass int
		if scanErr := kRows.Scan(
			&rec.Asset.ID, &rec.Asset.WorkspaceID, &g, &rec.Asset.Name, &rec.Asset.KeyType,
			&rec.VaultPath, &rec.Asset.Fingerprint, &hasPass, &rec.PassphraseKeyringRef, &rec.Asset.CreatedAt,
		); scanErr != nil {
			_ = kRows.Close()
			_ = tx.Rollback()
			return GroupDeleteSummary{}, fmt.Errorf("ler chave exclusiva do grupo: %w", scanErr)
		}
		if g.Valid {
			v := g.String
			rec.Asset.GroupID = &v
		}
		rec.Asset.HasPassphrase = hasPass != 0
		exclusiveKeys = append(exclusiveKeys, rec)
	}
	if rowsErr := kRows.Err(); rowsErr != nil {
		_ = kRows.Close()
		_ = tx.Rollback()
		return GroupDeleteSummary{}, fmt.Errorf("iterar chaves exclusivas do grupo: %w", rowsErr)
	}
	_ = kRows.Close()
	summary.ExclusiveKeysCount = len(exclusiveKeys)

	requiresConfirm := summary.ReposCount > 0 || summary.DocsCount > 0 || summary.ServersCount > 0 || summary.ExclusiveKeysCount > 0
	if requiresConfirm && strings.TrimSpace(confirmText) != strings.TrimSpace(summary.GroupName) {
		_ = tx.Rollback()
		return GroupDeleteSummary{}, fmt.Errorf("confirmação obrigatória: digite o nome exato do grupo (%q)", summary.GroupName)
	}

	if summary.ExclusiveKeysCount > 0 {
		if action != "share" && action != "delete" {
			_ = tx.Rollback()
			return GroupDeleteSummary{}, fmt.Errorf("escolha explicitamente o destino das chaves SSH exclusivas do grupo")
		}
		summary.KeyAction = action
	} else {
		summary.KeyAction = "none"
	}

	// SQLite ON DELETE CASCADE does not fire triggers, so clean up FTS5 rows explicitly.
	if _, err := tx.Exec("DELETE FROM note_docs_fts WHERE group_id = ?;", groupID); err != nil {
		_ = tx.Rollback()
		return GroupDeleteSummary{}, fmt.Errorf("limpar índice FTS do grupo: %w", err)
	}
	res, err := tx.Exec("DELETE FROM system_groups WHERE id = ?;", groupID)
	if err != nil {
		_ = tx.Rollback()
		return GroupDeleteSummary{}, fmt.Errorf("excluir grupo: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		_ = tx.Rollback()
		return GroupDeleteSummary{}, fmt.Errorf("grupo não encontrado")
	}

	if summary.ExclusiveKeysCount > 0 && action == "delete" {
		for _, rec := range exclusiveKeys {
			var refs int
			if err := tx.QueryRow(`
				SELECT COUNT(*)
				FROM server_profiles s
				JOIN server_group_links l ON l.server_id = s.id
				WHERE s.key_asset_id = ?;
			`, rec.Asset.ID).Scan(&refs); err != nil {
				_ = tx.Rollback()
				return GroupDeleteSummary{}, fmt.Errorf("verificar referências da chave %q: %w", rec.Asset.Name, err)
			}
			if refs > 0 {
				_ = tx.Rollback()
				return GroupDeleteSummary{}, fmt.Errorf("chave exclusiva %q ainda está vinculada a servidor em outro grupo", rec.Asset.Name)
			}
			// Detach the key from any server that is now unlinked after the group deletion (so ON DELETE RESTRICT succeeds).
			if _, err := tx.Exec(`
				UPDATE server_profiles
				SET key_asset_id = NULL
				WHERE key_asset_id = ?
				  AND NOT EXISTS (SELECT 1 FROM server_group_links l WHERE l.server_id = server_profiles.id);
			`, rec.Asset.ID); err != nil {
				_ = tx.Rollback()
				return GroupDeleteSummary{}, fmt.Errorf("desvincular chave exclusiva %q dos servidores: %w", rec.Asset.Name, err)
			}
			if _, err := tx.Exec("DELETE FROM key_assets WHERE id = ?;", rec.Asset.ID); err != nil {
				_ = tx.Rollback()
				return GroupDeleteSummary{}, fmt.Errorf("excluir chave exclusiva %q: %w", rec.Asset.Name, err)
			}
			summary.DeletedKeys = append(summary.DeletedKeys, rec)
		}
	}

	if err := tx.Commit(); err != nil {
		return GroupDeleteSummary{}, err
	}
	return summary, nil
}

func scanRepository(scanner interface{ Scan(dest ...any) error }) (model.Repository, error) {
	var r model.Repository
	var groupID sql.NullString
	var tagsJSON string
	var lastSync, issuesSynced sql.NullString
	if err := scanner.Scan(
		&r.ID, &r.WorkspaceID, &groupID, &r.Name, &r.RoleLabel, &r.Color, &tagsJSON,
		&r.LocalPath, &r.RemoteURL, &r.DefaultBranch,
		&r.CurrentBranch, &r.AheadCount, &r.BehindCount, &r.DirtyCount, &r.LastError,
		&lastSync, &issuesSynced,
	); err != nil {
		return r, err
	}
	if groupID.Valid {
		v := groupID.String
		r.GroupID = &v
	}
	if lastSync.Valid {
		v := lastSync.String
		r.LastSyncAt = &v
	}
	if issuesSynced.Valid {
		v := issuesSynced.String
		r.IssuesSyncedAt = &v
	}
	r.Tags = unmarshalTags(tagsJSON)
	return r, nil
}

const repoSelectCols = `
	id, workspace_id, group_id, name, role_label, color, tags_json,
	local_path, remote_url, default_branch,
	current_branch, ahead_count, behind_count, dirty_count, last_error,
	last_sync_at, issues_synced_at
`

// ListRepositories returns tracked repositories inside workspaceID.
func (s *Store) ListRepositories(workspaceID string) ([]model.Repository, error) {
	wsID := normalizeWorkspaceID(workspaceID)
	if wsID == "" {
		return nil, fmt.Errorf("workspace_id é obrigatório")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return nil, err
	}

	rows, err := s.sql.Query("SELECT "+repoSelectCols+" FROM repositories WHERE workspace_id = ? ORDER BY LOWER(name) ASC;", wsID)
	if err != nil {
		return nil, fmt.Errorf("listar repositórios: %w", err)
	}
	defer rows.Close()

	repos := make([]model.Repository, 0)
	for rows.Next() {
		r, scanErr := scanRepository(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("ler repositório: %w", scanErr)
		}
		repos = append(repos, r)
	}
	return repos, rows.Err()
}

// GetRepository returns a single tracked repository by ID.
func (s *Store) GetRepository(id string) (model.Repository, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.Repository{}, err
	}

	row := s.sql.QueryRow("SELECT "+repoSelectCols+" FROM repositories WHERE id = ?;", id)
	r, err := scanRepository(row)
	if err != nil {
		return model.Repository{}, fmt.Errorf("repositório não encontrado: %w", err)
	}
	return r, nil
}

// ListRepositoriesByGroup returns all repositories belonging to groupID.
func (s *Store) ListRepositoriesByGroup(groupID string) ([]model.Repository, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return nil, err
	}

	rows, err := s.sql.Query("SELECT "+repoSelectCols+" FROM repositories WHERE group_id = ? ORDER BY LOWER(name) ASC;", groupID)
	if err != nil {
		return nil, fmt.Errorf("listar repositórios do grupo: %w", err)
	}
	defer rows.Close()

	repos := make([]model.Repository, 0)
	for rows.Next() {
		r, scanErr := scanRepository(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		repos = append(repos, r)
	}
	return repos, rows.Err()
}

// UpdateRepoGitStatus persists refreshed Git status after a local check or fetch.
func (s *Store) UpdateRepoGitStatus(st model.RepoSyncStatus, updateSyncTime bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return err
	}

	if updateSyncTime && st.SyncedAt != "" {
		_, err := s.sql.Exec(`
			UPDATE repositories
			SET current_branch = ?, ahead_count = ?, behind_count = ?, dirty_count = ?, last_error = ?, last_sync_at = ?
			WHERE id = ?;
		`, st.CurrentBranch, st.AheadCount, st.BehindCount, st.DirtyCount, st.Error, st.SyncedAt, st.RepoID)
		return err
	}
	_, err := s.sql.Exec(`
		UPDATE repositories
		SET current_branch = ?, ahead_count = ?, behind_count = ?, dirty_count = ?, last_error = ?
		WHERE id = ?;
	`, st.CurrentBranch, st.AheadCount, st.BehindCount, st.DirtyCount, st.Error, st.RepoID)
	return err
}

// ListLocalPaths returns a set of already registered normalized local_path values.
func (s *Store) ListLocalPaths() (map[string]struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.sql.Query("SELECT local_path FROM repositories;")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	paths := make(map[string]struct{})
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths[filepath.Clean(p)] = struct{}{}
	}
	return paths, rows.Err()
}

// UpdateRepository updates group assignment, name, role_label, color, and tags for a Repository.
// It enforces that target group_id belongs to the same workspace and keeps issues_cache.group_id in sync.
func (s *Store) UpdateRepository(id string, input model.RepoUpdateInput) (model.Repository, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return model.Repository{}, fmt.Errorf("nome do repositório é obrigatório")
	}

	var groupID interface{}
	trimmedGroup := ""
	if input.GroupID != nil && strings.TrimSpace(*input.GroupID) != "" {
		trimmedGroup = strings.TrimSpace(*input.GroupID)
		groupID = trimmedGroup
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.Repository{}, err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return model.Repository{}, err
	}

	var repoWS string
	if err := tx.QueryRow("SELECT workspace_id FROM repositories WHERE id = ?;", id).Scan(&repoWS); err != nil {
		_ = tx.Rollback()
		return model.Repository{}, fmt.Errorf("repositório não encontrado")
	}

	if trimmedGroup != "" {
		var groupWS string
		if err := tx.QueryRow("SELECT workspace_id FROM system_groups WHERE id = ?;", trimmedGroup).Scan(&groupWS); err != nil {
			_ = tx.Rollback()
			return model.Repository{}, fmt.Errorf("grupo de destino não encontrado")
		}
		if groupWS != repoWS {
			_ = tx.Rollback()
			return model.Repository{}, fmt.Errorf("não é permitido mover repositório para grupo de outro workspace")
		}
	}

	if _, err := tx.Exec(
		"UPDATE repositories SET group_id = ?, name = ?, role_label = ?, color = ?, tags_json = ? WHERE id = ?;",
		groupID, name, strings.TrimSpace(input.RoleLabel), normalizeColor(input.Color), marshalTags(input.Tags), id,
	); err != nil {
		_ = tx.Rollback()
		return model.Repository{}, fmt.Errorf("atualizar repositório: %w", err)
	}

	// Keep offline cached issues aligned with the repository's current group.
	if _, err := tx.Exec("UPDATE issues_cache SET group_id = ? WHERE repo_id = ?;", groupID, id); err != nil {
		_ = tx.Rollback()
		return model.Repository{}, fmt.Errorf("atualizar grupo das issues em cache: %w", err)
	}

	row := tx.QueryRow("SELECT "+repoSelectCols+" FROM repositories WHERE id = ?;", id)
	updated, err := scanRepository(row)
	if err != nil {
		_ = tx.Rollback()
		return model.Repository{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Repository{}, err
	}
	return updated, nil
}

// RemoveRepository unregisters a repository from gitProt without deleting files on disk.
func (s *Store) RemoveRepository(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.sql.Exec("DELETE FROM repositories WHERE id = ?;", id)
	if err != nil {
		return fmt.Errorf("remover repositório: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return fmt.Errorf("repositório não encontrado")
	}
	return nil
}

// ImportRepositories idempotently persists confirmed scanned repositories and creates missing groups in the workspace.
func (s *Store) ImportRepositories(items []model.ImportRepoInput) (model.ImportResult, error) {
	var result model.ImportResult
	if len(items) == 0 {
		return result, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return result, err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return result, err
	}

	groupIDByKey := make(map[string]string)
	rows, err := tx.Query("SELECT id, workspace_id, name FROM system_groups;")
	if err != nil {
		_ = tx.Rollback()
		return result, err
	}
	for rows.Next() {
		var id, wsID, gName string
		if err := rows.Scan(&id, &wsID, &gName); err != nil {
			_ = rows.Close()
			_ = tx.Rollback()
			return result, err
		}
		groupIDByKey[wsID+":"+Slugify(gName)] = id
	}
	_ = rows.Close()

	validWS := make(map[string]bool)

	for _, item := range items {
		cleanPath, err := validateGitPath(item.LocalPath)
		if err != nil {
			_ = tx.Rollback()
			return result, err
		}

		wsID := normalizeWorkspaceID(item.WorkspaceID)
		if wsID == "" {
			_ = tx.Rollback()
			return result, fmt.Errorf("workspace_id é obrigatório para importar")
		}
		if !validWS[wsID] {
			var wsCount int
			if err := tx.QueryRow("SELECT COUNT(*) FROM workspaces WHERE id = ?;", wsID).Scan(&wsCount); err != nil || wsCount == 0 {
				_ = tx.Rollback()
				return result, fmt.Errorf("workspace não encontrado")
			}
			validWS[wsID] = true
		}

		var exists int
		if err := tx.QueryRow("SELECT COUNT(*) FROM repositories WHERE local_path = ?;", cleanPath).Scan(&exists); err != nil {
			_ = tx.Rollback()
			return result, err
		}
		if exists > 0 {
			result.ReposSkipped++
			continue
		}

		var groupID interface{}
		groupName := strings.TrimSpace(item.GroupName)
		if groupName != "" {
			baseSlug := Slugify(groupName)
			lookupKey := wsID + ":" + baseSlug
			existingID, ok := groupIDByKey[lookupKey]
			if !ok {
				uniqueSlug, err := s.uniqueSlugLocked(tx, baseSlug, "")
				if err != nil {
					_ = tx.Rollback()
					return result, err
				}
				var maxOrder int
				_ = tx.QueryRow("SELECT COALESCE(MAX(sort_order), -1) FROM system_groups WHERE workspace_id = ?;", wsID).Scan(&maxOrder)
				existingID = uuid.NewString()
				if _, err := tx.Exec(
					"INSERT INTO system_groups (id, workspace_id, name, slug, description, color, sort_order, created_at) VALUES (?, ?, ?, ?, '', '', ?, ?);",
					existingID, wsID, groupName, uniqueSlug, maxOrder+1, time.Now().UTC().Format(time.RFC3339),
				); err != nil {
					_ = tx.Rollback()
					return result, fmt.Errorf("criar grupo %q: %w", groupName, err)
				}
				groupIDByKey[lookupKey] = existingID
				result.GroupsCreated++
			}
			groupID = existingID
		}

		repoName := strings.TrimSpace(item.Name)
		if repoName == "" {
			repoName = filepath.Base(cleanPath)
		}
		branch := strings.TrimSpace(item.DefaultBranch)

		if _, err := tx.Exec(`
			INSERT INTO repositories (id, workspace_id, group_id, name, role_label, color, tags_json, local_path, remote_url, default_branch, current_branch, last_sync_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL);
		`,
			uuid.NewString(),
			wsID,
			groupID,
			repoName,
			strings.TrimSpace(item.RoleLabel),
			normalizeColor(item.Color),
			marshalTags(item.Tags),
			cleanPath,
			sanitizeRemoteURL(item.RemoteURL),
			branch,
			branch,
		); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				result.ReposSkipped++
				continue
			}
			_ = tx.Rollback()
			return result, fmt.Errorf("inserir repositório %q: %w", repoName, err)
		}
		result.ReposAdded++
	}

	if err := tx.Commit(); err != nil {
		return result, err
	}
	return result, nil
}
