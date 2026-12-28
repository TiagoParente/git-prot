package db

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"gitprot/internal/model"
)

var (
	// Strips CSI (7-bit & 8-bit), OSC, DCS/APC/PM/SOS, and 2-byte ESC sequences.
	ansiEscapeRegex = regexp.MustCompile(`(?:\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x9d[^\x07\x9c]*(?:\x07|\x9c)|\x1b[P_^X][^\x1b]*\x1b\\|(?:\x1b\[|\x9b)[0-9;?]*[ -/]*[@-~]|\x1b[@-Z\\-_])`)
)

const (
	maxAuditDetailRunes = 500
	maxAuditFieldRunes  = 200
)

func sanitizeAuditText(raw string, maxRunes int) string {
	cleaned := ansiEscapeRegex.ReplaceAllString(raw, "")
	var b strings.Builder
	b.Grow(len(cleaned))
	lastSpace := false
	for _, r := range cleaned {
		if r == '\r' || r == '\n' || r == '\t' || r == '\u2028' || r == '\u2029' {
			if !lastSpace && b.Len() > 0 {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			continue
		}
		if r == ' ' {
			if lastSpace {
				continue
			}
			lastSpace = true
		} else {
			lastSpace = false
		}
		b.WriteRune(r)
	}
	res := strings.TrimSpace(b.String())
	if utf8.RuneCountInString(res) > maxRunes {
		runes := []rune(res)
		res = string(runes[:maxRunes])
	}
	return res
}

func sanitizeAuditDetail(raw string) string {
	return sanitizeAuditText(raw, maxAuditDetailRunes)
}

const (
	SettingAutoLockMinutes      = "auto_lock_minutes"
	SettingIDECommand           = "ide_command"
	SettingDefaultAICLI         = "default_ai_cli"
	SettingDefaultCloneDir      = "default_clone_dir"
	SettingDefaultCloneProtocol = "default_clone_protocol"
	SettingSyncOnStartup        = "sync_on_startup"

	DefaultAutoLockMinutes = 15
	MaxAutoLockMinutes     = 240
	DefaultCloneProtocol   = "ssh"
)

// AuditInput captures a structured local security/operational event.
// Callers must never put secrets, passphrases, tokens, key material, or .env values in Detail.
type AuditInput struct {
	Action     string
	Category   string
	GroupID    *string
	GroupName  string
	ServerID   *string
	ServerName string
	TargetName string
	Status     string
	ExitCode   *int
	Detail     string
}

// GetSetting returns the stored string value for key, or empty string if absent.
func (s *Store) GetSetting(key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return "", err
	}
	var val string
	err := s.sql.QueryRow("SELECT value FROM app_settings WHERE key = ?;", key).Scan(&val)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("ler preferência %q: %w", key, err)
	}
	return val, nil
}

// SetSetting upserts a non-secret preference inside the encrypted DB.
func (s *Store) SetSetting(key, value string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("chave de preferência inválida")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.sql.Exec(`
		INSERT INTO app_settings (key, value, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at;
	`, key, value, now)
	if err != nil {
		return fmt.Errorf("salvar preferência %q: %w", key, err)
	}
	return nil
}

// GetPreferences returns persisted non-secret app preferences atomically with safe defaults.
func (s *Store) GetPreferences() (model.AppPreferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.AppPreferences{}, err
	}
	return s.getPreferencesUnlocked()
}

// SaveDefaultAICLI persists the user's last-used AI CLI identifier ("", "claude", "agy", or "codex").
func (s *Store) SaveDefaultAICLI(cliID string) error {
	norm := strings.ToLower(strings.TrimSpace(cliID))
	switch norm {
	case "", "claude", "agy", "codex":
	default:
		return fmt.Errorf("CLI de IA inválido: %s", cliID)
	}
	return s.SetSetting(SettingDefaultAICLI, norm)
}

// SaveClonePreferences validates and persists default clone directory and protocol ("ssh" | "https").
func (s *Store) SaveClonePreferences(defaultDir, protocol string) (model.AppPreferences, error) {
	dir := strings.TrimSpace(defaultDir)
	if dir != "" {
		dir = filepath.Clean(dir)
		if !filepath.IsAbs(dir) {
			return model.AppPreferences{}, fmt.Errorf("pasta padrão de clone deve ser um caminho absoluto")
		}
		if len(dir) > 1024 {
			return model.AppPreferences{}, fmt.Errorf("caminho da pasta padrão de clone muito longo")
		}
	}

	proto := strings.ToLower(strings.TrimSpace(protocol))
	if proto == "" {
		proto = DefaultCloneProtocol
	}
	if proto != "ssh" && proto != "https" {
		return model.AppPreferences{}, fmt.Errorf("protocolo de clone inválido (use ssh ou https)")
	}

	s.mu.Lock()
	if err := s.ensureOpenLocked(); err != nil {
		s.mu.Unlock()
		return model.AppPreferences{}, err
	}
	tx, err := s.sql.Begin()
	if err != nil {
		s.mu.Unlock()
		return model.AppPreferences{}, fmt.Errorf("iniciar transação de preferências de clone: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	upsert := `
		INSERT INTO app_settings (key, value, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at;
	`
	if _, err := tx.Exec(upsert, SettingDefaultCloneDir, dir, now); err != nil {
		_ = tx.Rollback()
		s.mu.Unlock()
		return model.AppPreferences{}, fmt.Errorf("salvar pasta padrão de clone: %w", err)
	}
	if _, err := tx.Exec(upsert, SettingDefaultCloneProtocol, proto, now); err != nil {
		_ = tx.Rollback()
		s.mu.Unlock()
		return model.AppPreferences{}, fmt.Errorf("salvar protocolo padrão de clone: %w", err)
	}
	if err := tx.Commit(); err != nil {
		s.mu.Unlock()
		return model.AppPreferences{}, fmt.Errorf("commit preferências de clone: %w", err)
	}
	s.mu.Unlock()
	return s.GetPreferences()
}

// SavePreferences validates and persists non-secret app preferences atomically.
func (s *Store) SavePreferences(autoLockMinutes int, ideCommand string, syncOnStartup bool) (model.AppPreferences, error) {
	if autoLockMinutes < 0 || autoLockMinutes > MaxAutoLockMinutes {
		return model.AppPreferences{}, fmt.Errorf("tempo de auto-lock inválido (use 0 para desativar ou entre 1 e %d minutos)", MaxAutoLockMinutes)
	}
	ideCommand = strings.TrimSpace(ideCommand)
	if len(ideCommand) > 256 {
		return model.AppPreferences{}, fmt.Errorf("comando da IDE muito longo")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.AppPreferences{}, err
	}
	tx, err := s.sql.Begin()
	if err != nil {
		return model.AppPreferences{}, fmt.Errorf("iniciar transação de preferências: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	upsert := `
		INSERT INTO app_settings (key, value, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at;
	`
	if _, err := tx.Exec(upsert, SettingAutoLockMinutes, strconv.Itoa(autoLockMinutes), now); err != nil {
		_ = tx.Rollback()
		return model.AppPreferences{}, fmt.Errorf("salvar auto-lock: %w", err)
	}
	if _, err := tx.Exec(upsert, SettingIDECommand, ideCommand, now); err != nil {
		_ = tx.Rollback()
		return model.AppPreferences{}, fmt.Errorf("salvar comando IDE: %w", err)
	}
	if _, err := tx.Exec(upsert, SettingSyncOnStartup, strconv.FormatBool(syncOnStartup), now); err != nil {
		_ = tx.Rollback()
		return model.AppPreferences{}, fmt.Errorf("salvar sincronização ao abrir: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return model.AppPreferences{}, fmt.Errorf("commit preferências: %w", err)
	}
	return s.getPreferencesUnlocked()
}

func (s *Store) getPreferencesUnlocked() (model.AppPreferences, error) {
	rows, err := s.sql.Query(
		"SELECT key, value FROM app_settings WHERE key IN (?, ?, ?, ?, ?, ?);",
		SettingAutoLockMinutes,
		SettingIDECommand,
		SettingDefaultAICLI,
		SettingDefaultCloneDir,
		SettingDefaultCloneProtocol,
		SettingSyncOnStartup,
	)
	if err != nil {
		return model.AppPreferences{}, fmt.Errorf("ler preferências: %w", err)
	}
	defer rows.Close()

	autoLock := DefaultAutoLockMinutes
	ideCmd := ""
	defaultAICLI := ""
	cloneDir := ""
	cloneProto := DefaultCloneProtocol
	syncOnStartup := false
	for rows.Next() {
		var k, v string
		if scanErr := rows.Scan(&k, &v); scanErr != nil {
			return model.AppPreferences{}, fmt.Errorf("ler linha de preferência: %w", scanErr)
		}
		switch k {
		case SettingAutoLockMinutes:
			if strings.TrimSpace(v) != "" {
				parsed, parseErr := strconv.Atoi(strings.TrimSpace(v))
				if parseErr == nil && parsed >= 0 && parsed <= MaxAutoLockMinutes {
					autoLock = parsed
				}
			}
		case SettingIDECommand:
			ideCmd = strings.TrimSpace(v)
		case SettingDefaultAICLI:
			norm := strings.ToLower(strings.TrimSpace(v))
			if norm == "claude" || norm == "agy" || norm == "codex" {
				defaultAICLI = norm
			}
		case SettingDefaultCloneDir:
			cloneDir = strings.TrimSpace(v)
		case SettingDefaultCloneProtocol:
			p := strings.ToLower(strings.TrimSpace(v))
			if p == "ssh" || p == "https" {
				cloneProto = p
			}
		case SettingSyncOnStartup:
			syncOnStartup = strings.EqualFold(strings.TrimSpace(v), "true")
		}
	}
	if err := rows.Err(); err != nil {
		return model.AppPreferences{}, fmt.Errorf("iterar preferências: %w", err)
	}

	return model.AppPreferences{
		AutoLockMinutes:      autoLock,
		IDECommand:           ideCmd,
		DefaultAICLI:         defaultAICLI,
		DefaultCloneDir:      cloneDir,
		DefaultCloneProtocol: cloneProto,
		SyncOnStartup:        syncOnStartup,
	}, nil
}

// AddAuditLog inserts an immutable local audit entry.
func (s *Store) AddAuditLog(in AuditInput) (model.AuditLogEntry, error) {
	action := strings.TrimSpace(in.Action)
	category := strings.TrimSpace(in.Category)
	status := strings.TrimSpace(in.Status)
	if action == "" || category == "" || status == "" {
		return model.AuditLogEntry{}, fmt.Errorf("evento de auditoria inválido")
	}
	detail := sanitizeAuditDetail(in.Detail)
	groupName := sanitizeAuditText(in.GroupName, maxAuditFieldRunes)
	serverName := sanitizeAuditText(in.ServerName, maxAuditFieldRunes)
	targetName := sanitizeAuditText(in.TargetName, maxAuditFieldRunes)

	id := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)

	var gID sql.NullString
	if in.GroupID != nil && strings.TrimSpace(*in.GroupID) != "" {
		gID = sql.NullString{String: strings.TrimSpace(*in.GroupID), Valid: true}
	}
	var sID sql.NullString
	if in.ServerID != nil && strings.TrimSpace(*in.ServerID) != "" {
		sID = sql.NullString{String: strings.TrimSpace(*in.ServerID), Valid: true}
	}
	var exitCode sql.NullInt64
	if in.ExitCode != nil {
		exitCode = sql.NullInt64{Int64: int64(*in.ExitCode), Valid: true}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.AuditLogEntry{}, err
	}

	_, err := s.sql.Exec(`
		INSERT INTO audit_logs (
			id, action, category, group_id, group_name, server_id, server_name,
			target_name, status, exit_code, detail, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	`,
		id,
		action,
		category,
		gID,
		groupName,
		sID,
		serverName,
		targetName,
		status,
		exitCode,
		detail,
		now,
	)
	if err != nil {
		return model.AuditLogEntry{}, fmt.Errorf("gravar evento de auditoria: %w", err)
	}

	entry := model.AuditLogEntry{
		ID:         id,
		Action:     action,
		Category:   category,
		GroupName:  groupName,
		ServerName: serverName,
		TargetName: targetName,
		Status:     status,
		Detail:     detail,
		CreatedAt:  now,
	}
	if gID.Valid {
		v := gID.String
		entry.GroupID = &v
	}
	if sID.Valid {
		v := sID.String
		entry.ServerID = &v
	}
	if exitCode.Valid {
		v := int(exitCode.Int64)
		entry.ExitCode = &v
	}
	return entry, nil
}

// ListAuditLogs returns recent audit events, optionally filtered by groupID and category ("key" | "ssh" | "deploy").
func (s *Store) ListAuditLogs(groupID, category string, limit int) ([]model.AuditLogEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	clauses := make([]string, 0, 2)
	args := make([]any, 0, 3)

	if gid := strings.TrimSpace(groupID); gid != "" {
		clauses = append(clauses, "group_id = ?")
		args = append(args, gid)
	}
	if cat := strings.TrimSpace(category); cat != "" && cat != "all" {
		clauses = append(clauses, "category = ?")
		args = append(args, cat)
	}

	query := `
		SELECT id, action, category, group_id, group_name, server_id, server_name,
		       target_name, status, exit_code, detail, created_at
		FROM audit_logs
	`
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY created_at DESC, rowid DESC LIMIT ?;"
	args = append(args, limit)

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return nil, err
	}

	rows, err := s.sql.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("listar auditoria local: %w", err)
	}
	defer rows.Close()

	out := make([]model.AuditLogEntry, 0)
	for rows.Next() {
		var e model.AuditLogEntry
		var gID, sID sql.NullString
		var exitCode sql.NullInt64
		if err := rows.Scan(
			&e.ID,
			&e.Action,
			&e.Category,
			&gID,
			&e.GroupName,
			&sID,
			&e.ServerName,
			&e.TargetName,
			&e.Status,
			&exitCode,
			&e.Detail,
			&e.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler evento de auditoria: %w", err)
		}
		if gID.Valid {
			v := gID.String
			e.GroupID = &v
		}
		if sID.Valid {
			v := sID.String
			e.ServerID = &v
		}
		if exitCode.Valid {
			v := int(exitCode.Int64)
			e.ExitCode = &v
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
