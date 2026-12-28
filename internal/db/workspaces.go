package db

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitprot/internal/model"
)

const DefaultWorkspaceID = "ws-default"

var hexColorRegex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func normalizeColor(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if hexColorRegex.MatchString(trimmed) {
		return strings.ToLower(trimmed)
	}
	return ""
}

func (s *Store) uniqueWorkspaceSlugLocked(tx *sql.Tx, base, excludeID string) (string, error) {
	slug := base
	for suffix := 2; suffix < 1000; suffix++ {
		var count int
		var err error
		if excludeID != "" {
			err = tx.QueryRow("SELECT COUNT(*) FROM workspaces WHERE slug = ? AND id != ?;", slug, excludeID).Scan(&count)
		} else {
			err = tx.QueryRow("SELECT COUNT(*) FROM workspaces WHERE slug = ?;", slug).Scan(&count)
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

// ListWorkspaces returns all Workspaces ordered by sort_order then name, including group and repo counts.
func (s *Store) ListWorkspaces() ([]model.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.sql.Query(`
		SELECT w.id, w.name, w.slug, w.description, w.color, w.sort_order, w.created_at,
		       (SELECT COUNT(*) FROM system_groups g WHERE g.workspace_id = w.id) AS group_count,
		       (SELECT COUNT(*) FROM repositories r WHERE r.workspace_id = w.id) AS repo_count
		FROM workspaces w
		ORDER BY w.sort_order ASC, LOWER(w.name) ASC;
	`)
	if err != nil {
		return nil, fmt.Errorf("listar workspaces: %w", err)
	}
	defer rows.Close()

	list := make([]model.Workspace, 0)
	for rows.Next() {
		var w model.Workspace
		if err := rows.Scan(&w.ID, &w.Name, &w.Slug, &w.Description, &w.Color, &w.SortOrder, &w.CreatedAt, &w.GroupCount, &w.RepoCount); err != nil {
			return nil, fmt.Errorf("ler workspace: %w", err)
		}
		list = append(list, w)
	}
	return list, rows.Err()
}

// CreateWorkspace creates a new Workspace (e.g., Pessoal, Empresa).
func (s *Store) CreateWorkspace(input model.WorkspaceInput) (model.Workspace, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return model.Workspace{}, fmt.Errorf("nome do workspace é obrigatório")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.sql.Begin()
	if err != nil {
		return model.Workspace{}, err
	}

	slug, err := s.uniqueWorkspaceSlugLocked(tx, Slugify(name), "")
	if err != nil {
		_ = tx.Rollback()
		return model.Workspace{}, err
	}

	var maxOrder int
	_ = tx.QueryRow("SELECT COALESCE(MAX(sort_order), 0) FROM workspaces;").Scan(&maxOrder)

	w := model.Workspace{
		ID:          uuid.NewString(),
		Name:        name,
		Slug:        slug,
		Description: strings.TrimSpace(input.Description),
		Color:       normalizeColor(input.Color),
		SortOrder:   maxOrder + 1,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}

	if _, err := tx.Exec(
		"INSERT INTO workspaces (id, name, slug, description, color, sort_order, created_at) VALUES (?, ?, ?, ?, ?, ?, ?);",
		w.ID, w.Name, w.Slug, w.Description, w.Color, w.SortOrder, w.CreatedAt,
	); err != nil {
		_ = tx.Rollback()
		return model.Workspace{}, fmt.Errorf("criar workspace: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return model.Workspace{}, err
	}
	return w, nil
}

// UpdateWorkspace updates metadata and color for an existing Workspace.
func (s *Store) UpdateWorkspace(id string, input model.WorkspaceInput) (model.Workspace, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return model.Workspace{}, fmt.Errorf("nome do workspace é obrigatório")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.sql.Begin()
	if err != nil {
		return model.Workspace{}, err
	}

	slug, err := s.uniqueWorkspaceSlugLocked(tx, Slugify(name), id)
	if err != nil {
		_ = tx.Rollback()
		return model.Workspace{}, err
	}

	res, err := tx.Exec(
		"UPDATE workspaces SET name = ?, slug = ?, description = ?, color = ? WHERE id = ?;",
		name, slug, strings.TrimSpace(input.Description), normalizeColor(input.Color), id,
	)
	if err != nil {
		_ = tx.Rollback()
		return model.Workspace{}, fmt.Errorf("atualizar workspace: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		_ = tx.Rollback()
		return model.Workspace{}, fmt.Errorf("workspace não encontrado")
	}

	var w model.Workspace
	if err := tx.QueryRow(`
		SELECT w.id, w.name, w.slug, w.description, w.color, w.sort_order, w.created_at,
		       (SELECT COUNT(*) FROM system_groups g WHERE g.workspace_id = w.id),
		       (SELECT COUNT(*) FROM repositories r WHERE r.workspace_id = w.id)
		FROM workspaces w WHERE w.id = ?;
	`, id).Scan(&w.ID, &w.Name, &w.Slug, &w.Description, &w.Color, &w.SortOrder, &w.CreatedAt, &w.GroupCount, &w.RepoCount); err != nil {
		_ = tx.Rollback()
		return model.Workspace{}, err
	}

	if err := tx.Commit(); err != nil {
		return model.Workspace{}, err
	}
	return w, nil
}

// WorkspaceExists reports whether a workspace with id exists.
func (s *Store) WorkspaceExists(id string) (bool, error) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return false, err
	}
	var count int
	if err := s.sql.QueryRow("SELECT COUNT(*) FROM workspaces WHERE id = ?;", trimmed).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// DeleteWorkspace removes a workspace only if another workspace exists, migrating its groups and repos safely.
func (s *Store) DeleteWorkspace(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return err
	}

	var fallbackID string
	err = tx.QueryRow("SELECT id FROM workspaces WHERE id != ? ORDER BY sort_order ASC, LOWER(name) ASC LIMIT 1;", id).Scan(&fallbackID)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("não é possível excluir o único workspace existente")
	}

	if _, err := tx.Exec("UPDATE system_groups SET workspace_id = ? WHERE workspace_id = ?;", fallbackID, id); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("migrar grupos do workspace: %w", err)
	}
	if _, err := tx.Exec("UPDATE repositories SET workspace_id = ? WHERE workspace_id = ?;", fallbackID, id); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("migrar repositórios do workspace: %w", err)
	}
	if _, err := tx.Exec("UPDATE key_assets SET workspace_id = ? WHERE workspace_id = ?;", fallbackID, id); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("migrar chaves do workspace: %w", err)
	}
	if _, err := tx.Exec("UPDATE server_profiles SET workspace_id = ? WHERE workspace_id = ?;", fallbackID, id); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("migrar servidores do workspace: %w", err)
	}
	if _, err := tx.Exec("DELETE FROM app_settings WHERE key = ?;", "clone_ssh_host:"+id); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("limpar configuração SSH do workspace: %w", err)
	}
	res, err := tx.Exec("DELETE FROM workspaces WHERE id = ?;", id)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("excluir workspace: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		_ = tx.Rollback()
		return fmt.Errorf("workspace não encontrado")
	}

	return tx.Commit()
}
