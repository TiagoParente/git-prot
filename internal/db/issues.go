package db

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"

	"gitprot/internal/github"
	"gitprot/internal/model"
)

// UpsertIssues idempotently persists fetched GitHub issues for a repository and updates issues_synced_at.
func (s *Store) UpsertIssues(groupID *string, repoID string, issues []github.IssuePayload, syncedAt string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return err
	}

	// Resolve current group_id inside the transaction so a concurrent repo move cannot be reverted.
	var currentGroup sql.NullString
	if err := tx.QueryRow("SELECT group_id FROM repositories WHERE id = ?;", repoID).Scan(&currentGroup); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("repositório não encontrado ao sincronizar issues: %w", err)
	}
	var gID interface{}
	if currentGroup.Valid && strings.TrimSpace(currentGroup.String) != "" {
		gID = strings.TrimSpace(currentGroup.String)
	}

	stmt, err := tx.Prepare(`
		INSERT INTO issues_cache (id, group_id, repo_id, number, title, state, labels_json, assignees_json, comments_count, seen_comments_count, html_url, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(repo_id, number) DO UPDATE SET
			group_id = excluded.group_id,
			title = excluded.title,
			state = excluded.state,
			labels_json = excluded.labels_json,
			assignees_json = excluded.assignees_json,
			comments_count = excluded.comments_count,
			html_url = excluded.html_url,
			updated_at = excluded.updated_at;
	`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()

	for _, item := range issues {
		safeURL := ""
		if validURL, err := github.ValidateGitHubURL(item.HTMLURL); err == nil {
			safeURL = validURL
		}
		commentsCount := item.CommentsCount
		if commentsCount < 0 {
			commentsCount = 0
		}
		if _, err := stmt.Exec(
			uuid.NewString(),
			gID,
			repoID,
			item.Number,
			item.Title,
			strings.ToLower(strings.TrimSpace(item.State)),
			marshalTags(item.Labels),
			marshalTags(item.Assignees),
			commentsCount,
			commentsCount,
			safeURL,
			item.UpdatedAt,
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("gravar issue #%d: %w", item.Number, err)
		}
	}

	if _, err := tx.Exec("UPDATE repositories SET issues_synced_at = ? WHERE id = ?;", syncedAt, repoID); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("atualizar issues_synced_at: %w", err)
	}

	return tx.Commit()
}

// ListGroupIssues returns offline-cached issues for a SystemGroup with optional state/label/search filters.
func (s *Store) ListGroupIssues(groupID, stateFilter, labelFilter, search string) (model.IssueListResult, error) {
	result := model.IssueListResult{
		Issues: make([]model.CachedIssue, 0),
		Labels: make([]string, 0),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return result, err
	}

	var latestSync sql.NullString
	_ = s.sql.QueryRow("SELECT MAX(issues_synced_at) FROM repositories WHERE group_id = ?;", groupID).Scan(&latestSync)
	if latestSync.Valid && latestSync.String != "" {
		v := latestSync.String
		result.LastSyncedAt = &v
	}

	rows, err := s.sql.Query(`
		SELECT i.id, i.group_id, COALESCE(g.name, ''), COALESCE(g.color, ''), i.repo_id, r.name, i.number, i.title, i.state, i.labels_json, i.assignees_json, i.comments_count, i.seen_comments_count, i.html_url, i.updated_at
		FROM issues_cache i
		JOIN repositories r ON r.id = i.repo_id
		LEFT JOIN system_groups g ON g.id = r.group_id
		WHERE i.group_id = ?
		ORDER BY i.updated_at DESC, i.number DESC;
	`, groupID)
	if err != nil {
		return result, fmt.Errorf("listar issues em cache: %w", err)
	}
	defer rows.Close()

	return collectFilteredIssues(rows, result, stateFilter, labelFilter, search)
}

// ListWorkspaceIssues returns offline-cached issues across all repositories in a workspace
// (including ungrouped repos) with optional group/state/label/search filters.
func (s *Store) ListWorkspaceIssues(workspaceID, groupFilter, stateFilter, labelFilter, search string) (model.IssueListResult, error) {
	result := model.IssueListResult{
		Issues: make([]model.CachedIssue, 0),
		Labels: make([]string, 0),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return result, err
	}

	gf := strings.TrimSpace(groupFilter)
	syncQuery := "SELECT MAX(issues_synced_at) FROM repositories WHERE workspace_id = ?"
	syncArgs := []any{workspaceID}
	listQuery := `
		SELECT i.id, r.group_id, COALESCE(g.name, ''), COALESCE(g.color, ''), i.repo_id, r.name, i.number, i.title, i.state, i.labels_json, i.assignees_json, i.comments_count, i.seen_comments_count, i.html_url, i.updated_at
		FROM issues_cache i
		JOIN repositories r ON r.id = i.repo_id
		LEFT JOIN system_groups g ON g.id = r.group_id
		WHERE r.workspace_id = ?`
	listArgs := []any{workspaceID}

	if gf == "__ungrouped__" {
		syncQuery += " AND group_id IS NULL"
		listQuery += " AND r.group_id IS NULL"
	} else if gf != "" && strings.ToLower(gf) != "all" {
		syncQuery += " AND group_id = ?"
		syncArgs = append(syncArgs, gf)
		listQuery += " AND r.group_id = ?"
		listArgs = append(listArgs, gf)
	}
	listQuery += " ORDER BY i.updated_at DESC, i.number DESC;"

	var latestSync sql.NullString
	_ = s.sql.QueryRow(syncQuery+";", syncArgs...).Scan(&latestSync)
	if latestSync.Valid && latestSync.String != "" {
		v := latestSync.String
		result.LastSyncedAt = &v
	}

	rows, err := s.sql.Query(listQuery, listArgs...)
	if err != nil {
		return result, fmt.Errorf("listar issues do workspace: %w", err)
	}
	defer rows.Close()

	return collectFilteredIssues(rows, result, stateFilter, labelFilter, search)
}

// MarkIssueCommentsSeen records that the user viewed all comments currently on an issue.
func (s *Store) MarkIssueCommentsSeen(repoID string, number, commentsCount int) error {
	if commentsCount < 0 {
		commentsCount = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return err
	}
	_, err := s.sql.Exec(`
		UPDATE issues_cache
		SET comments_count = MAX(comments_count, ?),
		    seen_comments_count = MAX(seen_comments_count, comments_count, ?)
		WHERE repo_id = ? AND number = ?;
	`, commentsCount, commentsCount, repoID, number)
	if err != nil {
		return fmt.Errorf("marcar comentários da issue #%d como lidos: %w", number, err)
	}
	return nil
}

// CountWorkspaceOpenIssues returns the number of cached open issues across all repositories in workspaceID.
func (s *Store) CountWorkspaceOpenIssues(workspaceID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return 0, err
	}

	var count int
	err := s.sql.QueryRow(`
		SELECT COUNT(*)
		FROM issues_cache i
		JOIN repositories r ON r.id = i.repo_id
		WHERE r.workspace_id = ? AND LOWER(i.state) = 'open';
	`, workspaceID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("contar issues abertas do workspace: %w", err)
	}
	return count, nil
}

func collectFilteredIssues(rows *sql.Rows, result model.IssueListResult, stateFilter, labelFilter, search string) (model.IssueListResult, error) {
	stateNorm := strings.ToLower(strings.TrimSpace(stateFilter))
	labelNorm := strings.ToLower(strings.TrimSpace(labelFilter))
	searchNorm := strings.ToLower(strings.TrimSpace(search))

	labelSet := make(map[string]string)

	for rows.Next() {
		var issue model.CachedIssue
		var gID sql.NullString
		var labelsJSON, assigneesJSON string
		if err := rows.Scan(
			&issue.ID, &gID, &issue.GroupName, &issue.GroupColor, &issue.RepoID, &issue.RepoName,
			&issue.Number, &issue.Title, &issue.State,
			&labelsJSON, &assigneesJSON, &issue.CommentsCount, &issue.SeenCommentsCount, &issue.HTMLURL, &issue.UpdatedAt,
		); err != nil {
			return result, fmt.Errorf("ler issue em cache: %w", err)
		}
		if gID.Valid {
			v := gID.String
			issue.GroupID = &v
		}
		issue.Labels = unmarshalTags(labelsJSON)
		issue.Assignees = unmarshalTags(assigneesJSON)

		for _, lbl := range issue.Labels {
			labelSet[strings.ToLower(lbl)] = lbl
		}

		if stateNorm != "" && stateNorm != "all" && strings.ToLower(issue.State) != stateNorm {
			continue
		}
		if labelNorm != "" {
			hasLabel := false
			for _, lbl := range issue.Labels {
				if strings.ToLower(lbl) == labelNorm {
					hasLabel = true
					break
				}
			}
			if !hasLabel {
				continue
			}
		}
		if searchNorm != "" {
			numStr := fmt.Sprintf("#%d", issue.Number)
			if !strings.Contains(strings.ToLower(issue.Title), searchNorm) &&
				!strings.Contains(numStr, searchNorm) &&
				!strings.Contains(strings.ToLower(issue.RepoName), searchNorm) &&
				!strings.Contains(strings.ToLower(issue.GroupName), searchNorm) {
				continue
			}
		}
		result.Issues = append(result.Issues, issue)
	}

	for _, lbl := range labelSet {
		result.Labels = append(result.Labels, lbl)
	}
	sort.Slice(result.Labels, func(i, j int) bool {
		return strings.ToLower(result.Labels[i]) < strings.ToLower(result.Labels[j])
	})

	return result, rows.Err()
}

// ResolveIssuesByNumbers resolves #N references prioritizing repoID and falling back to sibling repos in groupID.
func (s *Store) ResolveIssuesByNumbers(groupID *string, repoID string, numbers []int) (map[int]model.CachedIssue, error) {
	resolved := make(map[int]model.CachedIssue)
	if len(numbers) == 0 {
		return resolved, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return resolved, err
	}

	placeholders := strings.Repeat("?,", len(numbers))
	placeholders = strings.TrimSuffix(placeholders, ",")

	args := make([]any, 0, len(numbers)+2)
	var query string
	if groupID != nil && strings.TrimSpace(*groupID) != "" {
		query = fmt.Sprintf(`
			SELECT i.id, i.group_id, i.repo_id, r.name, i.number, i.title, i.state, i.labels_json, i.assignees_json, i.html_url, i.updated_at
			FROM issues_cache i
			JOIN repositories r ON r.id = i.repo_id
			WHERE i.group_id = ? AND i.number IN (%s)
			ORDER BY CASE WHEN i.repo_id = ? THEN 0 ELSE 1 END, i.updated_at DESC;
		`, placeholders)
		args = append(args, strings.TrimSpace(*groupID))
		for _, n := range numbers {
			args = append(args, n)
		}
		args = append(args, repoID)
	} else {
		query = fmt.Sprintf(`
			SELECT i.id, i.group_id, i.repo_id, r.name, i.number, i.title, i.state, i.labels_json, i.assignees_json, i.html_url, i.updated_at
			FROM issues_cache i
			JOIN repositories r ON r.id = i.repo_id
			WHERE i.repo_id = ? AND i.number IN (%s)
			ORDER BY i.updated_at DESC;
		`, placeholders)
		args = append(args, repoID)
		for _, n := range numbers {
			args = append(args, n)
		}
	}

	rows, err := s.sql.Query(query, args...)
	if err != nil {
		return resolved, fmt.Errorf("cruzar issues por número: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var issue model.CachedIssue
		var gID sql.NullString
		var labelsJSON, assigneesJSON string
		if err := rows.Scan(
			&issue.ID, &gID, &issue.RepoID, &issue.RepoName,
			&issue.Number, &issue.Title, &issue.State,
			&labelsJSON, &assigneesJSON, &issue.HTMLURL, &issue.UpdatedAt,
		); err != nil {
			return resolved, err
		}
		if gID.Valid {
			v := gID.String
			issue.GroupID = &v
		}
		issue.Labels = unmarshalTags(labelsJSON)
		issue.Assignees = unmarshalTags(assigneesJSON)

		// First row wins due to ORDER BY prioritizing current repoID.
		if _, exists := resolved[issue.Number]; !exists {
			resolved[issue.Number] = issue
		}
	}
	return resolved, rows.Err()
}
