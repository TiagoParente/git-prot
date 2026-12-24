package db

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitprot/internal/model"
)

var ftsTokenRegex = regexp.MustCompile(`[\p{L}\p{N}_]+`)

// BuildFTSQuery converts arbitrary user input into a safe FTS5 prefix MATCH expression.
func BuildFTSQuery(raw string) string {
	tokens := ftsTokenRegex.FindAllString(strings.TrimSpace(raw), 8)
	if len(tokens) == 0 {
		return ""
	}
	parts := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		escaped := strings.ReplaceAll(tok, `"`, "")
		if escaped == "" {
			continue
		}
		parts = append(parts, `"`+escaped+`"*`)
	}
	return strings.Join(parts, " ")
}

func tagsForFTS(tags []string) string {
	clean := make([]string, 0, len(tags))
	for _, t := range tags {
		v := strings.TrimSpace(t)
		if v != "" {
			clean = append(clean, v)
		}
	}
	return strings.Join(clean, " ")
}

// ListNoteDocs returns all NoteDocs for a SystemGroup ordered by most recently updated.
func (s *Store) ListNoteDocs(groupID string) ([]model.NoteDoc, error) {
	gid := strings.TrimSpace(groupID)
	if gid == "" {
		return []model.NoteDoc{}, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return nil, err
	}

	rows, err := s.sql.Query(`
		SELECT id, group_id, doc_type, title, content_md, tags_json, created_at, updated_at
		FROM note_docs
		WHERE group_id = ?
		ORDER BY updated_at DESC, LOWER(title) ASC;
	`, gid)
	if err != nil {
		return nil, fmt.Errorf("listar documentos: %w", err)
	}
	defer rows.Close()

	docs := make([]model.NoteDoc, 0)
	for rows.Next() {
		var d model.NoteDoc
		var tagsJSON string
		if err := rows.Scan(&d.ID, &d.GroupID, &d.DocType, &d.Title, &d.ContentMD, &tagsJSON, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, fmt.Errorf("ler documento: %w", err)
		}
		d.Tags = unmarshalTags(tagsJSON)
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

// GetNoteDoc fetches a single NoteDoc by ID.
func (s *Store) GetNoteDoc(id string) (model.NoteDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.NoteDoc{}, err
	}

	var d model.NoteDoc
	var tagsJSON string
	if err := s.sql.QueryRow(`
		SELECT id, group_id, doc_type, title, content_md, tags_json, created_at, updated_at
		FROM note_docs WHERE id = ?;
	`, strings.TrimSpace(id)).Scan(&d.ID, &d.GroupID, &d.DocType, &d.Title, &d.ContentMD, &tagsJSON, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return model.NoteDoc{}, fmt.Errorf("documento não encontrado: %w", err)
	}
	d.Tags = unmarshalTags(tagsJSON)
	return d, nil
}

// CreateNoteDoc persists a new Markdown document and indexes it in FTS5 atomically.
func (s *Store) CreateNoteDoc(input model.NoteDocInput) (model.NoteDoc, error) {
	gid := strings.TrimSpace(input.GroupID)
	title := strings.TrimSpace(input.Title)
	docType := strings.TrimSpace(input.DocType)
	if gid == "" {
		return model.NoteDoc{}, fmt.Errorf("group_id é obrigatório")
	}
	if title == "" {
		return model.NoteDoc{}, fmt.Errorf("título do documento é obrigatório")
	}
	if docType == "" {
		docType = "Lembrete"
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.NoteDoc{}, err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return model.NoteDoc{}, err
	}

	var exists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM system_groups WHERE id = ?;", gid).Scan(&exists); err != nil || exists == 0 {
		_ = tx.Rollback()
		return model.NoteDoc{}, fmt.Errorf("grupo não encontrado")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	tagsJSON := marshalTags(input.Tags)
	cleanTags := unmarshalTags(tagsJSON)

	d := model.NoteDoc{
		ID:        uuid.NewString(),
		GroupID:   gid,
		DocType:   docType,
		Title:     title,
		ContentMD: input.ContentMD,
		Tags:      cleanTags,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if _, err := tx.Exec(`
		INSERT INTO note_docs (id, group_id, doc_type, title, content_md, tags_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?);
	`, d.ID, d.GroupID, d.DocType, d.Title, d.ContentMD, tagsJSON, d.CreatedAt, d.UpdatedAt); err != nil {
		_ = tx.Rollback()
		return model.NoteDoc{}, fmt.Errorf("criar documento: %w", err)
	}

	if _, err := tx.Exec(`
		INSERT INTO note_docs_fts (note_id, group_id, title, doc_type, content_md, tags)
		VALUES (?, ?, ?, ?, ?, ?);
	`, d.ID, d.GroupID, d.Title, d.DocType, d.ContentMD, tagsForFTS(cleanTags)); err != nil {
		_ = tx.Rollback()
		return model.NoteDoc{}, fmt.Errorf("indexar documento no FTS5: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return model.NoteDoc{}, err
	}
	return d, nil
}

// UpdateNoteDoc updates an existing NoteDoc and refreshes its FTS5 entry atomically.
func (s *Store) UpdateNoteDoc(id string, input model.NoteDocInput) (model.NoteDoc, error) {
	noteID := strings.TrimSpace(id)
	title := strings.TrimSpace(input.Title)
	docType := strings.TrimSpace(input.DocType)
	if noteID == "" {
		return model.NoteDoc{}, fmt.Errorf("id do documento é obrigatório")
	}
	if title == "" {
		return model.NoteDoc{}, fmt.Errorf("título do documento é obrigatório")
	}
	if docType == "" {
		docType = "Lembrete"
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.NoteDoc{}, err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return model.NoteDoc{}, err
	}

	var existingGroupID, createdAt string
	if err := tx.QueryRow("SELECT group_id, created_at FROM note_docs WHERE id = ?;", noteID).Scan(&existingGroupID, &createdAt); err != nil {
		_ = tx.Rollback()
		return model.NoteDoc{}, fmt.Errorf("documento não encontrado")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	tagsJSON := marshalTags(input.Tags)
	cleanTags := unmarshalTags(tagsJSON)

	if _, err := tx.Exec(`
		UPDATE note_docs
		SET doc_type = ?, title = ?, content_md = ?, tags_json = ?, updated_at = ?
		WHERE id = ?;
	`, docType, title, input.ContentMD, tagsJSON, now, noteID); err != nil {
		_ = tx.Rollback()
		return model.NoteDoc{}, fmt.Errorf("atualizar documento: %w", err)
	}

	if _, err := tx.Exec("DELETE FROM note_docs_fts WHERE note_id = ?;", noteID); err != nil {
		_ = tx.Rollback()
		return model.NoteDoc{}, fmt.Errorf("atualizar índice FTS5: %w", err)
	}
	if _, err := tx.Exec(`
		INSERT INTO note_docs_fts (note_id, group_id, title, doc_type, content_md, tags)
		VALUES (?, ?, ?, ?, ?, ?);
	`, noteID, existingGroupID, title, docType, input.ContentMD, tagsForFTS(cleanTags)); err != nil {
		_ = tx.Rollback()
		return model.NoteDoc{}, fmt.Errorf("reindexar documento no FTS5: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return model.NoteDoc{}, err
	}

	return model.NoteDoc{
		ID:        noteID,
		GroupID:   existingGroupID,
		DocType:   docType,
		Title:     title,
		ContentMD: input.ContentMD,
		Tags:      cleanTags,
		CreatedAt: createdAt,
		UpdatedAt: now,
	}, nil
}

// DeleteNoteDoc removes a NoteDoc and its FTS5 index row atomically.
func (s *Store) DeleteNoteDoc(id string) error {
	noteID := strings.TrimSpace(id)
	if noteID == "" {
		return fmt.Errorf("id do documento é obrigatório")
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
	if _, err := tx.Exec("DELETE FROM note_docs_fts WHERE note_id = ?;", noteID); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("remover do índice FTS5: %w", err)
	}
	res, err := tx.Exec("DELETE FROM note_docs WHERE id = ?;", noteID)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("excluir documento: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		_ = tx.Rollback()
		return fmt.Errorf("documento não encontrado")
	}
	return tx.Commit()
}

// SearchNotes performs a workspace-scoped FTS5 full-text search across NoteDocs.
// Highlight delimiters « and » are plain-text markers rendered safely as <mark> in React.
func (s *Store) SearchNotes(workspaceID, rawQuery string, limit int) ([]model.NoteSearchHit, error) {
	wsID := normalizeWorkspaceID(workspaceID)
	if wsID == "" {
		return nil, fmt.Errorf("workspace_id é obrigatório para busca FTS5")
	}
	ftsQuery := BuildFTSQuery(rawQuery)
	if ftsQuery == "" {
		return []model.NoteSearchHit{}, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return nil, err
	}

	rows, err := s.sql.Query(`
		SELECT d.id, d.group_id, g.name, d.doc_type, d.title,
		       snippet(note_docs_fts, 4, '«', '»', '…', 18),
		       d.updated_at
		FROM note_docs_fts
		INNER JOIN note_docs d ON d.id = note_docs_fts.note_id
		INNER JOIN system_groups g ON g.id = d.group_id
		WHERE note_docs_fts MATCH ? AND g.workspace_id = ?
		ORDER BY bm25(note_docs_fts, 0.0, 0.0, 4.0, 2.0, 1.0, 2.5), d.updated_at DESC
		LIMIT ?;
	`, ftsQuery, wsID, limit)
	if err != nil {
		return nil, fmt.Errorf("buscar documentos (FTS5): %w", err)
	}
	defer rows.Close()

	hits := make([]model.NoteSearchHit, 0)
	for rows.Next() {
		var h model.NoteSearchHit
		if err := rows.Scan(&h.ID, &h.GroupID, &h.GroupName, &h.DocType, &h.Title, &h.Snippet, &h.UpdatedAt); err != nil {
			return nil, fmt.Errorf("ler resultado FTS5: %w", err)
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}
