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

var (
	// Strict allowlists prevent SSH option injection (leading '-') or whitespace smuggling.
	safeHostRegex = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:\-\[\]]{0,252}$`)
	safeUserRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9._\-]{0,63}$`)
	validKeyTypes = map[string]bool{
		"ssh_ed25519": true,
		"ssh_rsa":     true,
		"pem":         true,
		"other":       true,
	}
)

// ValidateSSHHost checks that host is safe to pass directly to ssh / net.JoinHostPort.
func ValidateSSHHost(host string) (string, error) {
	h := strings.TrimSpace(host)
	if h == "" {
		return "", fmt.Errorf("host é obrigatório")
	}
	if strings.HasPrefix(h, "-") || !safeHostRegex.MatchString(h) {
		return "", fmt.Errorf("host inválido: use hostname ou IP sem espaços nem hífen inicial")
	}
	return h, nil
}

// ValidateSSHUser checks that user is safe to pass directly to ssh.
func ValidateSSHUser(user string) (string, error) {
	u := strings.TrimSpace(user)
	if u == "" {
		return "", fmt.Errorf("usuário SSH é obrigatório")
	}
	if strings.HasPrefix(u, "-") || !safeUserRegex.MatchString(u) {
		return "", fmt.Errorf("usuário SSH inválido")
	}
	return u, nil
}

// KeyAssetRecord carries internal fields (vault_path, passphrase_keyring_ref) kept strictly in Go.
type KeyAssetRecord struct {
	Asset                model.KeyAsset
	VaultPath            string
	PassphraseKeyringRef string
}

// NormalizeKeyType normalizes key asset classification to the supported set.
func NormalizeKeyType(raw string) string {
	k := strings.ToLower(strings.TrimSpace(raw))
	if validKeyTypes[k] {
		return k
	}
	return "other"
}

// CreateKeyAsset persists metadata for an encrypted key file already saved to the vault directory.
func (s *Store) CreateKeyAsset(id, workspaceID string, groupID *string, name, keyType, vaultPath, fingerprint string, hasPassphrase bool, passphraseRef string) (model.KeyAsset, error) {
	wsID := normalizeWorkspaceID(workspaceID)
	cleanName := strings.TrimSpace(name)
	cleanVaultPath := strings.TrimSpace(vaultPath)
	if wsID == "" || cleanName == "" || cleanVaultPath == "" {
		return model.KeyAsset{}, fmt.Errorf("workspace, nome e arquivo cifrado são obrigatórios")
	}
	if strings.Contains(cleanVaultPath, "/") || strings.Contains(cleanVaultPath, "\\") || strings.Contains(cleanVaultPath, "..") {
		return model.KeyAsset{}, fmt.Errorf("vault_path inválido")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.KeyAsset{}, err
	}

	var wsExists int
	if err := s.sql.QueryRow("SELECT COUNT(*) FROM workspaces WHERE id = ?;", wsID).Scan(&wsExists); err != nil || wsExists == 0 {
		return model.KeyAsset{}, fmt.Errorf("workspace não encontrado")
	}

	var gID any
	var normGroupID *string
	if groupID != nil && strings.TrimSpace(*groupID) != "" {
		v := strings.TrimSpace(*groupID)
		var gWs string
		if err := s.sql.QueryRow("SELECT workspace_id FROM system_groups WHERE id = ?;", v).Scan(&gWs); err != nil {
			return model.KeyAsset{}, fmt.Errorf("grupo selecionado não encontrado")
		}
		if gWs != wsID {
			return model.KeyAsset{}, fmt.Errorf("grupo não pertence ao workspace informado")
		}
		gID = v
		normGroupID = &v
	}

	now := time.Now().UTC().Format(time.RFC3339)
	passFlag := 0
	if hasPassphrase {
		passFlag = 1
	}
	kt := NormalizeKeyType(keyType)
	keyID := strings.TrimSpace(id)
	if keyID == "" {
		keyID = uuid.NewString()
	}

	if _, err := s.sql.Exec(`
		INSERT INTO key_assets (id, workspace_id, group_id, name, key_type, vault_path, fingerprint, has_passphrase, passphrase_keyring_ref, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	`, keyID, wsID, gID, cleanName, kt, cleanVaultPath, strings.TrimSpace(fingerprint), passFlag, strings.TrimSpace(passphraseRef), now); err != nil {
		return model.KeyAsset{}, fmt.Errorf("salvar metadados da chave: %w", err)
	}

	return model.KeyAsset{
		ID:            keyID,
		WorkspaceID:   wsID,
		GroupID:       normGroupID,
		Name:          cleanName,
		KeyType:       kt,
		Fingerprint:   strings.TrimSpace(fingerprint),
		HasPassphrase: hasPassphrase,
		CreatedAt:     now,
	}, nil
}

// ListKeyAssets returns keys available inside workspaceID.
// When groupID is non-empty, returns shared keys (group_id IS NULL) plus keys bound to groupID.
func (s *Store) ListKeyAssets(workspaceID, groupID string) ([]model.KeyAsset, error) {
	wsID := normalizeWorkspaceID(workspaceID)
	gid := strings.TrimSpace(groupID)
	if wsID == "" {
		return nil, fmt.Errorf("workspace_id é obrigatório")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return nil, err
	}

	var query string
	var args []any
	if gid != "" {
		query = `
			SELECT k.id, k.workspace_id, k.group_id, k.name, k.key_type, k.fingerprint, k.has_passphrase, k.created_at
			FROM key_assets k
			WHERE k.workspace_id = ? AND (k.group_id IS NULL OR k.group_id = ?)
			ORDER BY CASE WHEN k.group_id = ? THEN 0 ELSE 1 END, LOWER(k.name) ASC;
		`
		args = []any{wsID, gid, gid}
	} else {
		query = `
			SELECT k.id, k.workspace_id, k.group_id, k.name, k.key_type, k.fingerprint, k.has_passphrase, k.created_at
			FROM key_assets k
			WHERE k.workspace_id = ?
			ORDER BY LOWER(k.name) ASC;
		`
		args = []any{wsID}
	}

	rows, err := s.sql.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("listar chaves: %w", err)
	}
	defer rows.Close()

	assets := make([]model.KeyAsset, 0)
	byID := make(map[string]int)
	for rows.Next() {
		var a model.KeyAsset
		var g sql.NullString
		var hasPass int
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &g, &a.Name, &a.KeyType, &a.Fingerprint, &hasPass, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler chave: %w", err)
		}
		if g.Valid {
			v := g.String
			a.GroupID = &v
		}
		a.HasPassphrase = hasPass != 0
		byID[a.ID] = len(assets)
		assets = append(assets, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Populate linked server counts and names for UX clarity before deletion.
	srvRows, err := s.sql.Query(`
		SELECT s.key_asset_id, s.name
		FROM server_profiles s
		JOIN key_assets k ON k.id = s.key_asset_id
		WHERE k.workspace_id = ?
		ORDER BY LOWER(s.name) ASC;
	`, wsID)
	if err == nil {
		defer srvRows.Close()
		for srvRows.Next() {
			var kID, sName string
			if scanErr := srvRows.Scan(&kID, &sName); scanErr == nil {
				if idx, ok := byID[kID]; ok {
					assets[idx].LinkedServers++
					assets[idx].ServerNames = append(assets[idx].ServerNames, sName)
				}
			}
		}
	}

	return assets, nil
}

// GetKeyAssetRecord retrieves internal vault path and keyring ref for backend SSH/deploy operations.
func (s *Store) GetKeyAssetRecord(id string) (KeyAssetRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return KeyAssetRecord{}, err
	}

	var rec KeyAssetRecord
	var g sql.NullString
	var hasPass int
	if err := s.sql.QueryRow(`
		SELECT id, workspace_id, group_id, name, key_type, vault_path, fingerprint, has_passphrase, passphrase_keyring_ref, created_at
		FROM key_assets WHERE id = ?;
	`, strings.TrimSpace(id)).Scan(
		&rec.Asset.ID, &rec.Asset.WorkspaceID, &g, &rec.Asset.Name, &rec.Asset.KeyType,
		&rec.VaultPath, &rec.Asset.Fingerprint, &hasPass, &rec.PassphraseKeyringRef, &rec.Asset.CreatedAt,
	); err != nil {
		return KeyAssetRecord{}, fmt.Errorf("chave não encontrada: %w", err)
	}
	if g.Valid {
		v := g.String
		rec.Asset.GroupID = &v
	}
	rec.Asset.HasPassphrase = hasPass != 0
	return rec, nil
}

// UpdateKeyAssetPassphraseMeta updates has_passphrase and passphrase_keyring_ref after keyring changes.
func (s *Store) UpdateKeyAssetPassphraseMeta(id string, hasPassphrase bool, keyringRef string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return err
	}
	flag := 0
	if hasPassphrase {
		flag = 1
	}
	res, err := s.sql.Exec(
		"UPDATE key_assets SET has_passphrase = ?, passphrase_keyring_ref = ? WHERE id = ?;",
		flag, strings.TrimSpace(keyringRef), strings.TrimSpace(id),
	)
	if err != nil {
		return fmt.Errorf("atualizar metadados de passphrase: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return fmt.Errorf("chave não encontrada")
	}
	return nil
}

// DeleteKeyAsset refuses deletion if any ServerProfile references the key and returns the removed record for disk/keyring cleanup.
func (s *Store) DeleteKeyAsset(id string) (KeyAssetRecord, error) {
	keyID := strings.TrimSpace(id)

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return KeyAssetRecord{}, err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return KeyAssetRecord{}, err
	}

	var rec KeyAssetRecord
	var g sql.NullString
	var hasPass int
	if err := tx.QueryRow(`
		SELECT id, workspace_id, group_id, name, key_type, vault_path, fingerprint, has_passphrase, passphrase_keyring_ref, created_at
		FROM key_assets WHERE id = ?;
	`, keyID).Scan(
		&rec.Asset.ID, &rec.Asset.WorkspaceID, &g, &rec.Asset.Name, &rec.Asset.KeyType,
		&rec.VaultPath, &rec.Asset.Fingerprint, &hasPass, &rec.PassphraseKeyringRef, &rec.Asset.CreatedAt,
	); err != nil {
		_ = tx.Rollback()
		return KeyAssetRecord{}, fmt.Errorf("chave não encontrada")
	}
	if g.Valid {
		v := g.String
		rec.Asset.GroupID = &v
	}
	rec.Asset.HasPassphrase = hasPass != 0

	rows, err := tx.Query("SELECT name FROM server_profiles WHERE key_asset_id = ? ORDER BY LOWER(name) ASC;", keyID)
	if err != nil {
		_ = tx.Rollback()
		return KeyAssetRecord{}, err
	}
	var linked []string
	for rows.Next() {
		var name string
		if scanErr := rows.Scan(&name); scanErr == nil {
			linked = append(linked, name)
		}
	}
	_ = rows.Close()
	if len(linked) > 0 {
		_ = tx.Rollback()
		return KeyAssetRecord{}, fmt.Errorf("chave vinculada a servidor(es): %s. Desvincule antes de excluir", strings.Join(linked, ", "))
	}

	if _, err := tx.Exec("DELETE FROM key_assets WHERE id = ?;", keyID); err != nil {
		_ = tx.Rollback()
		return KeyAssetRecord{}, fmt.Errorf("excluir chave: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return KeyAssetRecord{}, err
	}
	return rec, nil
}

// --- ServerProfile CRUD ---

func validateServerInput(input model.ServerProfileInput) (model.ServerProfileInput, error) {
	out := input
	out.WorkspaceID = strings.TrimSpace(input.WorkspaceID)
	out.GroupID = strings.TrimSpace(input.GroupID)
	out.Name = strings.TrimSpace(input.Name)
	out.EnvironmentLabel = strings.TrimSpace(input.EnvironmentLabel)
	out.DeployCmd = strings.TrimSpace(input.DeployCmd)
	out.Notes = strings.TrimSpace(input.Notes)

	if out.Name == "" {
		return out, fmt.Errorf("nome do servidor é obrigatório")
	}
	if out.EnvironmentLabel == "" {
		out.EnvironmentLabel = "Desenvolvimento"
	}
	host, err := ValidateSSHHost(input.Host)
	if err != nil {
		return out, err
	}
	out.Host = host

	user, err := ValidateSSHUser(input.User)
	if err != nil {
		return out, err
	}
	out.User = user

	if out.Port == 0 {
		out.Port = 22
	}
	if out.Port < 1 || out.Port > 65535 {
		return out, fmt.Errorf("porta SSH deve estar entre 1 e 65535")
	}
	if out.KeyAssetID != nil {
		v := strings.TrimSpace(*out.KeyAssetID)
		if v == "" {
			out.KeyAssetID = nil
		} else {
			out.KeyAssetID = &v
		}
	}

	seen := make(map[string]struct{}, len(input.GroupIDs))
	cleanedIDs := make([]string, 0, len(input.GroupIDs))
	for _, raw := range input.GroupIDs {
		g := strings.TrimSpace(raw)
		if g == "" {
			continue
		}
		if _, ok := seen[g]; ok {
			continue
		}
		seen[g] = struct{}{}
		cleanedIDs = append(cleanedIDs, g)
	}
	out.GroupIDs = cleanedIDs
	return out, nil
}

func verifyKeyForWorkspaceAndGroupsTx(tx *sql.Tx, keyID *string, workspaceID string, groupIDs []string) error {
	if keyID == nil {
		return nil
	}
	var kWs string
	var kGroup sql.NullString
	if err := tx.QueryRow("SELECT workspace_id, group_id FROM key_assets WHERE id = ?;", *keyID).Scan(&kWs, &kGroup); err != nil {
		return fmt.Errorf("chave vinculada não encontrada")
	}
	if kWs != workspaceID {
		return fmt.Errorf("a chave selecionada pertence a outro workspace")
	}
	if kGroup.Valid {
		// An exclusive key can only be bound when all linked groups match that exclusive group.
		if len(groupIDs) == 0 {
			return fmt.Errorf("esta chave é exclusiva de um grupo específico; importe ou escolha uma chave compartilhada no workspace")
		}
		for _, gid := range groupIDs {
			if gid != kGroup.String {
				return fmt.Errorf("esta chave é exclusiva de outro sistema; use uma chave compartilhada no workspace para servidores multi-projeto")
			}
		}
	}
	return nil
}

func verifyGroupsBelongToWorkspaceTx(tx *sql.Tx, workspaceID string, groupIDs []string) error {
	for _, gid := range groupIDs {
		var gWs string
		if err := tx.QueryRow("SELECT workspace_id FROM system_groups WHERE id = ?;", gid).Scan(&gWs); err != nil {
			return fmt.Errorf("grupo selecionado não encontrado")
		}
		if gWs != workspaceID {
			return fmt.Errorf("grupo selecionado não pertence ao workspace informado")
		}
	}
	return nil
}

func (s *Store) loadServerLinksLocked(serverIDs []string) (map[string][]model.ServerGroupLink, error) {
	result := make(map[string][]model.ServerGroupLink, len(serverIDs))
	if len(serverIDs) == 0 {
		return result, nil
	}
	placeholders := make([]string, len(serverIDs))
	args := make([]any, len(serverIDs))
	for i, id := range serverIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	query := fmt.Sprintf(`
		SELECT l.server_id, l.group_id, g.name, COALESCE(g.color, ''), l.deploy_cmd, l.notes, l.created_at
		FROM server_group_links l
		JOIN system_groups g ON g.id = l.group_id
		WHERE l.server_id IN (%s)
		ORDER BY LOWER(g.name) ASC;
	`, strings.Join(placeholders, ","))
	rows, err := s.sql.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("carregar vínculos de servidor: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var lnk model.ServerGroupLink
		if err := rows.Scan(&lnk.ServerID, &lnk.GroupID, &lnk.GroupName, &lnk.GroupColor, &lnk.DeployCmd, &lnk.Notes, &lnk.CreatedAt); err != nil {
			return nil, fmt.Errorf("ler vínculo de servidor: %w", err)
		}
		result[lnk.ServerID] = append(result[lnk.ServerID], lnk)
	}
	return result, rows.Err()
}

// ListWorkspaceServers returns every ServerProfile in workspaceID along with its linked SystemGroups.
func (s *Store) ListWorkspaceServers(workspaceID string) ([]model.ServerProfile, error) {
	wsID := normalizeWorkspaceID(workspaceID)
	if wsID == "" {
		return []model.ServerProfile{}, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return nil, err
	}

	rows, err := s.sql.Query(`
		SELECT s.id, s.workspace_id, s.name, s.environment_label, s.is_critical, s.host, s.port, s.user,
		       s.key_asset_id, COALESCE(k.name, ''), COALESCE(k.fingerprint, ''), s.deploy_cmd, s.notes,
		       s.created_at, s.updated_at
		FROM server_profiles s
		LEFT JOIN key_assets k ON k.id = s.key_asset_id
		WHERE s.workspace_id = ?
		ORDER BY s.is_critical DESC, LOWER(s.environment_label) ASC, LOWER(s.name) ASC;
	`, wsID)
	if err != nil {
		return nil, fmt.Errorf("listar servidores do workspace: %w", err)
	}
	defer rows.Close()

	list := make([]model.ServerProfile, 0)
	ids := make([]string, 0)
	for rows.Next() {
		var sp model.ServerProfile
		var crit int
		var kID sql.NullString
		if err := rows.Scan(
			&sp.ID, &sp.WorkspaceID, &sp.Name, &sp.EnvironmentLabel, &crit, &sp.Host, &sp.Port, &sp.User,
			&kID, &sp.KeyAssetName, &sp.KeyFingerprint, &sp.DeployCmd, &sp.Notes,
			&sp.CreatedAt, &sp.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler servidor: %w", err)
		}
		sp.IsCritical = crit != 0
		sp.DefaultDeployCmd = sp.DeployCmd
		sp.LinkedGroups = []model.ServerGroupLink{}
		if kID.Valid {
			v := kID.String
			sp.KeyAssetID = &v
		}
		list = append(list, sp)
		ids = append(ids, sp.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	linksByServer, err := s.loadServerLinksLocked(ids)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if links := linksByServer[list[i].ID]; len(links) > 0 {
			list[i].LinkedGroups = links
			list[i].GroupID = links[0].GroupID
		}
	}
	return list, nil
}

// ListServerProfiles returns all ServerProfiles linked to a SystemGroup, joining key metadata and link overrides.
func (s *Store) ListServerProfiles(groupID string) ([]model.ServerProfile, error) {
	gid := strings.TrimSpace(groupID)
	if gid == "" {
		return []model.ServerProfile{}, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return nil, err
	}

	rows, err := s.sql.Query(`
		SELECT s.id, s.workspace_id, l.group_id, s.name, s.environment_label, s.is_critical, s.host, s.port, s.user,
		       s.key_asset_id, COALESCE(k.name, ''), COALESCE(k.fingerprint, ''),
		       s.deploy_cmd, l.deploy_cmd, s.notes, l.notes,
		       s.created_at, s.updated_at
		FROM server_profiles s
		JOIN server_group_links l ON l.server_id = s.id AND l.group_id = ?
		LEFT JOIN key_assets k ON k.id = s.key_asset_id
		ORDER BY s.is_critical ASC, LOWER(s.environment_label) ASC, LOWER(s.name) ASC;
	`, gid)
	if err != nil {
		return nil, fmt.Errorf("listar servidores: %w", err)
	}
	defer rows.Close()

	list := make([]model.ServerProfile, 0)
	ids := make([]string, 0)
	for rows.Next() {
		var sp model.ServerProfile
		var crit int
		var kID sql.NullString
		var defaultCmd, linkCmd, defaultNotes, linkNotes string
		if err := rows.Scan(
			&sp.ID, &sp.WorkspaceID, &sp.GroupID, &sp.Name, &sp.EnvironmentLabel, &crit, &sp.Host, &sp.Port, &sp.User,
			&kID, &sp.KeyAssetName, &sp.KeyFingerprint,
			&defaultCmd, &linkCmd, &defaultNotes, &linkNotes,
			&sp.CreatedAt, &sp.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("ler servidor: %w", err)
		}
		sp.IsCritical = crit != 0
		sp.DefaultDeployCmd = defaultCmd
		sp.LinkDeployCmd = linkCmd
		if strings.TrimSpace(linkCmd) != "" {
			sp.DeployCmd = linkCmd
		} else {
			sp.DeployCmd = defaultCmd
		}
		if strings.TrimSpace(linkNotes) != "" {
			sp.Notes = linkNotes
		} else {
			sp.Notes = defaultNotes
		}
		sp.LinkedGroups = []model.ServerGroupLink{}
		if kID.Valid {
			v := kID.String
			sp.KeyAssetID = &v
		}
		list = append(list, sp)
		ids = append(ids, sp.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	linksByServer, err := s.loadServerLinksLocked(ids)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if links := linksByServer[list[i].ID]; len(links) > 0 {
			list[i].LinkedGroups = links
		}
	}
	return list, nil
}

// getServerProfileLocked must be called while holding s.mu.
func (s *Store) getServerProfileLocked(id string) (model.ServerProfile, error) {
	var sp model.ServerProfile
	var crit int
	var kID sql.NullString
	if err := s.sql.QueryRow(`
		SELECT s.id, s.workspace_id, s.name, s.environment_label, s.is_critical, s.host, s.port, s.user,
		       s.key_asset_id, COALESCE(k.name, ''), COALESCE(k.fingerprint, ''), s.deploy_cmd, s.notes,
		       s.created_at, s.updated_at
		FROM server_profiles s
		LEFT JOIN key_assets k ON k.id = s.key_asset_id
		WHERE s.id = ?;
	`, strings.TrimSpace(id)).Scan(
		&sp.ID, &sp.WorkspaceID, &sp.Name, &sp.EnvironmentLabel, &crit, &sp.Host, &sp.Port, &sp.User,
		&kID, &sp.KeyAssetName, &sp.KeyFingerprint, &sp.DeployCmd, &sp.Notes,
		&sp.CreatedAt, &sp.UpdatedAt,
	); err != nil {
		return model.ServerProfile{}, fmt.Errorf("servidor não encontrado: %w", err)
	}
	sp.IsCritical = crit != 0
	sp.DefaultDeployCmd = sp.DeployCmd
	sp.LinkedGroups = []model.ServerGroupLink{}
	if kID.Valid {
		v := kID.String
		sp.KeyAssetID = &v
	}
	linksByServer, err := s.loadServerLinksLocked([]string{sp.ID})
	if err != nil {
		return model.ServerProfile{}, err
	}
	if links := linksByServer[sp.ID]; len(links) > 0 {
		sp.LinkedGroups = links
		sp.GroupID = links[0].GroupID
	}
	return sp, nil
}

// GetServerProfile returns a single ServerProfile with linked key metadata and linked groups.
func (s *Store) GetServerProfile(id string) (model.ServerProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.ServerProfile{}, err
	}
	return s.getServerProfileLocked(id)
}

// GetServerProfileForGroup returns a ServerProfile resolving project-specific deploy_cmd/notes when groupID is linked.
func (s *Store) GetServerProfileForGroup(serverID, groupID string) (model.ServerProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.ServerProfile{}, err
	}
	sp, err := s.getServerProfileLocked(serverID)
	if err != nil {
		return model.ServerProfile{}, err
	}
	gid := strings.TrimSpace(groupID)
	if gid != "" {
		found := false
		for _, lnk := range sp.LinkedGroups {
			if lnk.GroupID == gid {
				found = true
				sp.GroupID = gid
				sp.LinkDeployCmd = lnk.DeployCmd
				if strings.TrimSpace(lnk.DeployCmd) != "" {
					sp.DeployCmd = lnk.DeployCmd
				}
				if strings.TrimSpace(lnk.Notes) != "" {
					sp.Notes = lnk.Notes
				}
				break
			}
		}
		if !found {
			return model.ServerProfile{}, fmt.Errorf("servidor não está vinculado ao grupo informado")
		}
	}
	return sp, nil
}

// CreateServerProfile creates a new ServerProfile scoped to a workspace and links it to any specified groups.
func (s *Store) CreateServerProfile(input model.ServerProfileInput) (model.ServerProfile, error) {
	clean, err := validateServerInput(input)
	if err != nil {
		return model.ServerProfile{}, err
	}

	groupIDs := clean.GroupIDs
	if len(groupIDs) == 0 && clean.GroupID != "" {
		groupIDs = []string{clean.GroupID}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.ServerProfile{}, err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return model.ServerProfile{}, err
	}

	wsID := clean.WorkspaceID
	if wsID == "" && len(groupIDs) > 0 {
		if err := tx.QueryRow("SELECT workspace_id FROM system_groups WHERE id = ?;", groupIDs[0]).Scan(&wsID); err != nil {
			_ = tx.Rollback()
			return model.ServerProfile{}, fmt.Errorf("grupo não encontrado")
		}
	}
	if wsID == "" {
		_ = tx.Rollback()
		return model.ServerProfile{}, fmt.Errorf("workspace_id ou group_id é obrigatório")
	}

	var wsExists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM workspaces WHERE id = ?;", wsID).Scan(&wsExists); err != nil || wsExists == 0 {
		_ = tx.Rollback()
		return model.ServerProfile{}, fmt.Errorf("workspace não encontrado")
	}
	if err := verifyGroupsBelongToWorkspaceTx(tx, wsID, groupIDs); err != nil {
		_ = tx.Rollback()
		return model.ServerProfile{}, err
	}
	if err := verifyKeyForWorkspaceAndGroupsTx(tx, clean.KeyAssetID, wsID, groupIDs); err != nil {
		_ = tx.Rollback()
		return model.ServerProfile{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	id := uuid.NewString()
	crit := 0
	if clean.IsCritical {
		crit = 1
	}
	var kID any
	if clean.KeyAssetID != nil {
		kID = *clean.KeyAssetID
	}

	if _, err := tx.Exec(`
		INSERT INTO server_profiles (id, workspace_id, name, environment_label, is_critical, host, port, user, key_asset_id, deploy_cmd, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	`, id, wsID, clean.Name, clean.EnvironmentLabel, crit, clean.Host, clean.Port, clean.User, kID, clean.DeployCmd, clean.Notes, now, now); err != nil {
		_ = tx.Rollback()
		return model.ServerProfile{}, fmt.Errorf("criar servidor: %w", err)
	}

	for _, gid := range groupIDs {
		linkCmd := ""
		linkNotes := ""
		if len(groupIDs) == 1 && clean.GroupID == gid {
			linkCmd = clean.DeployCmd
			linkNotes = clean.Notes
		}
		if _, err := tx.Exec(`
			INSERT INTO server_group_links (server_id, group_id, deploy_cmd, notes, created_at)
			VALUES (?, ?, ?, ?, ?);
		`, id, gid, linkCmd, linkNotes, now); err != nil {
			_ = tx.Rollback()
			return model.ServerProfile{}, fmt.Errorf("vincular servidor ao grupo: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return model.ServerProfile{}, err
	}
	return s.getServerProfileLocked(id)
}

// UpdateServerProfile updates an existing ServerProfile and optionally synchronizes its linked groups.
func (s *Store) UpdateServerProfile(id string, input model.ServerProfileInput) (model.ServerProfile, error) {
	srvID := strings.TrimSpace(id)
	clean, err := validateServerInput(input)
	if err != nil {
		return model.ServerProfile{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.ServerProfile{}, err
	}

	tx, err := s.sql.Begin()
	if err != nil {
		return model.ServerProfile{}, err
	}

	var existingWsID string
	if err := tx.QueryRow("SELECT workspace_id FROM server_profiles WHERE id = ?;", srvID).Scan(&existingWsID); err != nil {
		_ = tx.Rollback()
		return model.ServerProfile{}, fmt.Errorf("servidor não encontrado")
	}

	targetGroups := make([]string, 0)
	if clean.SyncGroups {
		targetGroups = clean.GroupIDs
		if err := verifyGroupsBelongToWorkspaceTx(tx, existingWsID, targetGroups); err != nil {
			_ = tx.Rollback()
			return model.ServerProfile{}, err
		}
	} else {
		rows, qErr := tx.Query("SELECT group_id FROM server_group_links WHERE server_id = ?;", srvID)
		if qErr != nil {
			_ = tx.Rollback()
			return model.ServerProfile{}, qErr
		}
		for rows.Next() {
			var gid string
			if scanErr := rows.Scan(&gid); scanErr == nil {
				targetGroups = append(targetGroups, gid)
			}
		}
		_ = rows.Close()
	}

	if err := verifyKeyForWorkspaceAndGroupsTx(tx, clean.KeyAssetID, existingWsID, targetGroups); err != nil {
		_ = tx.Rollback()
		return model.ServerProfile{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	crit := 0
	if clean.IsCritical {
		crit = 1
	}
	var kID any
	if clean.KeyAssetID != nil {
		kID = *clean.KeyAssetID
	}

	if _, err := tx.Exec(`
		UPDATE server_profiles
		SET name = ?, environment_label = ?, is_critical = ?, host = ?, port = ?, user = ?,
		    key_asset_id = ?, deploy_cmd = ?, notes = ?, updated_at = ?
		WHERE id = ?;
	`, clean.Name, clean.EnvironmentLabel, crit, clean.Host, clean.Port, clean.User, kID, clean.DeployCmd, clean.Notes, now, srvID); err != nil {
		_ = tx.Rollback()
		return model.ServerProfile{}, fmt.Errorf("atualizar servidor: %w", err)
	}

	if clean.SyncGroups {
		wanted := make(map[string]struct{}, len(targetGroups))
		for _, gid := range targetGroups {
			wanted[gid] = struct{}{}
		}
		existingRows, qErr := tx.Query("SELECT group_id FROM server_group_links WHERE server_id = ?;", srvID)
		if qErr != nil {
			_ = tx.Rollback()
			return model.ServerProfile{}, qErr
		}
		var toRemove []string
		existingSet := make(map[string]struct{})
		for existingRows.Next() {
			var gid string
			if scanErr := existingRows.Scan(&gid); scanErr == nil {
				existingSet[gid] = struct{}{}
				if _, keep := wanted[gid]; !keep {
					toRemove = append(toRemove, gid)
				}
			}
		}
		_ = existingRows.Close()

		for _, gid := range toRemove {
			if _, err := tx.Exec("DELETE FROM server_group_links WHERE server_id = ? AND group_id = ?;", srvID, gid); err != nil {
				_ = tx.Rollback()
				return model.ServerProfile{}, err
			}
		}
		for _, gid := range targetGroups {
			if _, exists := existingSet[gid]; exists {
				continue
			}
			if _, err := tx.Exec(`
				INSERT INTO server_group_links (server_id, group_id, deploy_cmd, notes, created_at)
				VALUES (?, ?, '', '', ?);
			`, srvID, gid, now); err != nil {
				_ = tx.Rollback()
				return model.ServerProfile{}, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return model.ServerProfile{}, err
	}
	return s.getServerProfileLocked(srvID)
}

// LinkServerToGroup creates or updates an N:N link between a server and a group with optional deploy overrides.
func (s *Store) LinkServerToGroup(serverID, groupID, deployCmd, notes string) error {
	sid := strings.TrimSpace(serverID)
	gid := strings.TrimSpace(groupID)
	if sid == "" || gid == "" {
		return fmt.Errorf("servidor e grupo são obrigatórios")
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

	var srvWs string
	var kID sql.NullString
	if err := tx.QueryRow("SELECT workspace_id, key_asset_id FROM server_profiles WHERE id = ?;", sid).Scan(&srvWs, &kID); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("servidor não encontrado")
	}
	var grpWs string
	if err := tx.QueryRow("SELECT workspace_id FROM system_groups WHERE id = ?;", gid).Scan(&grpWs); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("grupo não encontrado")
	}
	if srvWs != grpWs {
		_ = tx.Rollback()
		return fmt.Errorf("não é possível vincular servidor e grupo de workspaces diferentes")
	}

	if kID.Valid {
		keyPtr := kID.String
		if err := verifyKeyForWorkspaceAndGroupsTx(tx, &keyPtr, srvWs, []string{gid}); err != nil {
			_ = tx.Rollback()
			return err
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`
		INSERT INTO server_group_links (server_id, group_id, deploy_cmd, notes, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(server_id, group_id) DO UPDATE SET
			deploy_cmd = excluded.deploy_cmd,
			notes = excluded.notes;
	`, sid, gid, strings.TrimSpace(deployCmd), strings.TrimSpace(notes), now); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("vincular servidor ao grupo: %w", err)
	}
	return tx.Commit()
}

// UnlinkServerFromGroup removes only the link between server and group without deleting the server profile.
func (s *Store) UnlinkServerFromGroup(serverID, groupID string) error {
	sid := strings.TrimSpace(serverID)
	gid := strings.TrimSpace(groupID)
	if sid == "" || gid == "" {
		return fmt.Errorf("servidor e grupo são obrigatórios")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return err
	}

	if _, err := s.sql.Exec("DELETE FROM server_group_links WHERE server_id = ? AND group_id = ?;", sid, gid); err != nil {
		return fmt.Errorf("desvincular servidor: %w", err)
	}
	return nil
}

// DeleteServerProfileConfirmed removes a ServerProfile and all its group links,
// requiring confirmText to match the exact server name when is_critical is true.
func (s *Store) DeleteServerProfileConfirmed(id, confirmText string) (model.ServerProfile, error) {
	srvID := strings.TrimSpace(id)
	if srvID == "" {
		return model.ServerProfile{}, fmt.Errorf("id do servidor é obrigatório")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureOpenLocked(); err != nil {
		return model.ServerProfile{}, err
	}

	srv, err := s.getServerProfileLocked(srvID)
	if err != nil {
		return model.ServerProfile{}, err
	}
	if srv.IsCritical && strings.TrimSpace(confirmText) != strings.TrimSpace(srv.Name) {
		return model.ServerProfile{}, fmt.Errorf("confirmação crítica obrigatória: digite o nome exato do servidor (%q)", srv.Name)
	}

	res, err := s.sql.Exec("DELETE FROM server_profiles WHERE id = ?;", srvID)
	if err != nil {
		return model.ServerProfile{}, fmt.Errorf("excluir servidor: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return model.ServerProfile{}, fmt.Errorf("servidor não encontrado")
	}
	return srv, nil
}
