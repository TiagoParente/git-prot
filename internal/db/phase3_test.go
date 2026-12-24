package db_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitprot/internal/db"
	"gitprot/internal/model"
)

const testHexKeyPhase3 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func openTestStorePhase3(t *testing.T) *db.Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	store, err := db.OpenEncrypted(dbPath, testHexKeyPhase3)
	if err != nil {
		t.Fatalf("OpenEncrypted: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestNoteDocsCRUDAndFTS5Search(t *testing.T) {
	store := openTestStorePhase3(t)

	ws2, err := store.CreateWorkspace(model.WorkspaceInput{Name: "Pessoal"})
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	g1, err := store.CreateGroup(model.GroupInput{WorkspaceID: db.DefaultWorkspaceID, Name: "consultapbm"})
	if err != nil {
		t.Fatalf("CreateGroup g1: %v", err)
	}
	g2, err := store.CreateGroup(model.GroupInput{WorkspaceID: ws2.ID, Name: "pessoal-app"})
	if err != nil {
		t.Fatalf("CreateGroup g2: %v", err)
	}

	doc, err := store.CreateNoteDoc(model.NoteDocInput{
		GroupID:   g1.ID,
		DocType:   "Runbook",
		Title:     "Deploy Produção API",
		ContentMD: "Reiniciar serviço nginx após migração do banco PostgreSQL.",
		Tags:      []string{"deploy", "nginx"},
	})
	if err != nil {
		t.Fatalf("CreateNoteDoc: %v", err)
	}
	if _, err := store.CreateNoteDoc(model.NoteDocInput{
		GroupID:   g2.ID,
		DocType:   "Lembrete",
		Title:     "Nota privada",
		ContentMD: "Reiniciar serviço nginx no servidor pessoal.",
	}); err != nil {
		t.Fatalf("CreateNoteDoc g2: %v", err)
	}

	// Empty workspaceID must be rejected to guarantee workspace isolation
	if _, err := store.SearchNotes("", "nginx", 10); err == nil {
		t.Fatal("esperado erro para SearchNotes com workspace_id vazio")
	}

	// Diacritics & prefix search + workspace isolation
	hits, err := store.SearchNotes(db.DefaultWorkspaceID, "migracao nginx", 10)
	if err != nil {
		t.Fatalf("SearchNotes: %v", err)
	}
	if len(hits) != 1 || hits[0].ID != doc.ID {
		t.Fatalf("esperado 1 resultado isolado no workspace padrão, obtido: %+v", hits)
	}
	if !strings.Contains(hits[0].Snippet, "«") {
		t.Fatalf("esperado highlight plain-text no snippet, obtido: %q", hits[0].Snippet)
	}

	// Arbitrary FTS5 special chars must not fail with syntax error
	if _, err := store.SearchNotes(db.DefaultWorkspaceID, `"nginx OR -NOT (foo.bar)*`, 10); err != nil {
		t.Fatalf("SearchNotes com caracteres especiais falhou: %v", err)
	}

	// Update reindexes FTS5
	updated, err := store.UpdateNoteDoc(doc.ID, model.NoteDocInput{
		GroupID:   g1.ID,
		DocType:   "Arquitetura",
		Title:     "Arquitetura Redis",
		ContentMD: "Cache distribuído com Sentinel.",
		Tags:      []string{"redis"},
	})
	if err != nil {
		t.Fatalf("UpdateNoteDoc: %v", err)
	}
	if updated.DocType != "Arquitetura" {
		t.Fatalf("doc_type não atualizado: %s", updated.DocType)
	}
	oldHits, _ := store.SearchNotes(db.DefaultWorkspaceID, "PostgreSQL", 10)
	if len(oldHits) != 0 {
		t.Fatalf("termo antigo ainda indexado: %+v", oldHits)
	}
	newHits, _ := store.SearchNotes(db.DefaultWorkspaceID, "sentinel", 10)
	if len(newHits) != 1 || newHits[0].ID != doc.ID {
		t.Fatalf("termo novo não encontrado: %+v", newHits)
	}

	// Delete removes from FTS5
	if err := store.DeleteNoteDoc(doc.ID); err != nil {
		t.Fatalf("DeleteNoteDoc: %v", err)
	}
	afterDel, _ := store.SearchNotes(db.DefaultWorkspaceID, "sentinel", 10)
	if len(afterDel) != 0 {
		t.Fatalf("doc deletado ainda aparece no FTS5: %+v", afterDel)
	}

	// DeleteGroup cleans up FTS5 entries
	if _, err := store.CreateNoteDoc(model.NoteDocInput{
		GroupID:   g1.ID,
		DocType:   "Lembrete",
		Title:     "Nota temporária",
		ContentMD: "Conteúdo único xyzzy987.",
	}); err != nil {
		t.Fatalf("CreateNoteDoc temp: %v", err)
	}
	if err := store.DeleteGroup(g1.ID); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}
	afterGroupDel, _ := store.SearchNotes(db.DefaultWorkspaceID, "xyzzy987", 10)
	if len(afterGroupDel) != 0 {
		t.Fatalf("FTS5 manteve nota de grupo deletado: %+v", afterGroupDel)
	}
}

func TestKeyAssetsAndServerProfilesGuards(t *testing.T) {
	store := openTestStorePhase3(t)

	g1, err := store.CreateGroup(model.GroupInput{WorkspaceID: db.DefaultWorkspaceID, Name: "evence"})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	ws2, err := store.CreateWorkspace(model.WorkspaceInput{Name: "Outro"})
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	key, err := store.CreateKeyAsset("k-1", db.DefaultWorkspaceID, &g1.ID, "evence-prod", "ssh_ed25519", "k-1.gpk", "SHA256:abc", false, "")
	if err != nil {
		t.Fatalf("CreateKeyAsset: %v", err)
	}
	// Path traversal in vault_path rejected
	if _, err := store.CreateKeyAsset("k-bad", db.DefaultWorkspaceID, nil, "bad", "pem", "../evil.gpk", "SHA256:x", false, ""); err == nil {
		t.Fatal("esperado erro para vault_path com traversal")
	}
	// Key in wrong workspace rejected
	if _, err := store.CreateKeyAsset("k-ws2", ws2.ID, &g1.ID, "mismatch", "pem", "k-ws2.gpk", "SHA256:y", false, ""); err == nil {
		t.Fatal("esperado erro ao vincular chave de workspace diferente")
	}

	// Host/user option injection rejected
	if _, err := store.CreateServerProfile(model.ServerProfileInput{
		GroupID: g1.ID, Name: "BadHost", Host: "-oProxyCommand=id", User: "ubuntu", Port: 22,
	}); err == nil {
		t.Fatal("esperado erro para host iniciando com '-'")
	}
	if _, err := store.CreateServerProfile(model.ServerProfileInput{
		GroupID: g1.ID, Name: "BadUser", Host: "10.0.0.1", User: "-root", Port: 22,
	}); err == nil {
		t.Fatal("esperado erro para user iniciando com '-'")
	}
	if _, err := store.CreateServerProfile(model.ServerProfileInput{
		GroupID: g1.ID, Name: "BadPort", Host: "10.0.0.1", User: "ubuntu", Port: 70000,
	}); err == nil {
		t.Fatal("esperado erro para porta fora do intervalo")
	}

	srv, err := store.CreateServerProfile(model.ServerProfileInput{
		GroupID:          g1.ID,
		Name:             "Prod API",
		EnvironmentLabel: "Produção",
		IsCritical:       true,
		Host:             "prod.exemplo.com",
		Port:             2222,
		User:             "deploy",
		KeyAssetID:       &key.ID,
		DeployCmd:        "echo ok",
	})
	if err != nil {
		t.Fatalf("CreateServerProfile: %v", err)
	}
	if !srv.IsCritical || srv.KeyAssetName != "evence-prod" {
		t.Fatalf("servidor retornado inesperado: %+v", srv)
	}

	// Cannot delete key while linked to a server
	if _, err := store.DeleteKeyAsset(key.ID); err == nil {
		t.Fatal("esperado erro ao excluir chave vinculada a servidor")
	}

	// Update server to unlink key, then delete succeeds
	if _, err := store.UpdateServerProfile(srv.ID, model.ServerProfileInput{
		GroupID:          g1.ID,
		Name:             srv.Name,
		EnvironmentLabel: srv.EnvironmentLabel,
		IsCritical:       true,
		Host:             srv.Host,
		Port:             srv.Port,
		User:             srv.User,
		KeyAssetID:       nil,
		DeployCmd:        srv.DeployCmd,
	}); err != nil {
		t.Fatalf("UpdateServerProfile: %v", err)
	}

	removed, err := store.DeleteKeyAsset(key.ID)
	if err != nil {
		t.Fatalf("DeleteKeyAsset após desvincular falhou: %v", err)
	}
	if removed.VaultPath != "k-1.gpk" {
		t.Fatalf("vault_path retornado inesperado: %s", removed.VaultPath)
	}
}

func TestDeleteGroupConfirmedGuards(t *testing.T) {
	store := openTestStorePhase3(t)

	// Empty id rejected
	if _, err := store.DeleteGroupConfirmed("   ", "", ""); err == nil {
		t.Fatal("esperado erro para id vazio")
	}

	// Completely empty group can be deleted without confirmText
	emptyGroup, err := store.CreateGroup(model.GroupInput{WorkspaceID: db.DefaultWorkspaceID, Name: "Vazio"})
	if err != nil {
		t.Fatalf("CreateGroup vazio: %v", err)
	}
	summary, err := store.DeleteGroupConfirmed(emptyGroup.ID, "", "")
	if err != nil {
		t.Fatalf("DeleteGroupConfirmed vazio falhou: %v", err)
	}
	if summary.KeyAction != "none" || summary.ReposCount != 0 || summary.ExclusiveKeysCount != 0 {
		t.Fatalf("resumo inesperado para grupo vazio: %+v", summary)
	}

	// Group with repo, doc, critical server and exclusive key
	gShare, err := store.CreateGroup(model.GroupInput{WorkspaceID: db.DefaultWorkspaceID, Name: "Alpha"})
	if err != nil {
		t.Fatalf("CreateGroup Alpha: %v", err)
	}
	repoAlphaDir := filepath.Join(t.TempDir(), "repo-alpha")
	if err := os.MkdirAll(filepath.Join(repoAlphaDir, ".git"), 0o755); err != nil {
		t.Fatalf("MkdirAll repo-alpha/.git: %v", err)
	}
	if _, err := store.ImportRepositories([]model.ImportRepoInput{{
		WorkspaceID: db.DefaultWorkspaceID,
		LocalPath:   repoAlphaDir,
		Name:        "repo-alpha",
		GroupName:   "Alpha",
	}}); err != nil {
		t.Fatalf("ImportRepositories: %v", err)
	}
	if _, err := store.CreateNoteDoc(model.NoteDocInput{
		GroupID:   gShare.ID,
		DocType:   "Runbook",
		Title:     "Runbook Alpha",
		ContentMD: "tokenftsalpha123",
	}); err != nil {
		t.Fatalf("CreateNoteDoc: %v", err)
	}
	keyShare, err := store.CreateKeyAsset("k-alpha", db.DefaultWorkspaceID, &gShare.ID, "alpha-key", "ssh_ed25519", "k-alpha.gpk", "SHA256:alpha", false, "")
	if err != nil {
		t.Fatalf("CreateKeyAsset alpha: %v", err)
	}
	if _, err := store.CreateServerProfile(model.ServerProfileInput{
		GroupID:          gShare.ID,
		Name:             "Alpha Prod",
		EnvironmentLabel: "Produção",
		IsCritical:       true,
		Host:             "alpha.example.com",
		Port:             22,
		User:             "deploy",
		KeyAssetID:       &keyShare.ID,
		DeployCmd:        "echo ok",
	}); err != nil {
		t.Fatalf("CreateServerProfile alpha: %v", err)
	}

	// Wrong confirmation text rejected
	if _, err := store.DeleteGroupConfirmed(gShare.ID, "Errado", "share"); err == nil {
		t.Fatal("esperado erro para confirmText incorreto")
	}
	// Missing keyAction rejected when exclusive keys exist
	if _, err := store.DeleteGroupConfirmed(gShare.ID, "Alpha", ""); err == nil {
		t.Fatal("esperado erro quando exclusive key existe sem keyAction")
	}
	// Invalid keyAction rejected
	if _, err := store.DeleteGroupConfirmed(gShare.ID, "Alpha", "invalid"); err == nil {
		t.Fatal("esperado erro para keyAction inválido")
	}

	// Confirm with keyAction=share -> key becomes shared (group_id == nil), repo ungrouped, FTS cleaned
	resShare, err := store.DeleteGroupConfirmed(gShare.ID, "Alpha", "share")
	if err != nil {
		t.Fatalf("DeleteGroupConfirmed share falhou: %v", err)
	}
	if resShare.ReposCount != 1 || resShare.DocsCount != 1 || resShare.ServersCount != 1 || resShare.CriticalServersCount != 1 || resShare.ExclusiveKeysCount != 1 {
		t.Fatalf("contagens inesperadas: %+v", resShare)
	}
	if len(resShare.DeletedKeys) != 0 || resShare.KeyAction != "share" {
		t.Fatalf("esperado manter chave compartilhada, obtido: %+v", resShare)
	}
	keysAfterShare, err := store.ListKeyAssets(db.DefaultWorkspaceID, "")
	if err != nil || len(keysAfterShare) != 1 || keysAfterShare[0].GroupID != nil {
		t.Fatalf("esperado chave compartilhada após share, obtido: %+v (err=%v)", keysAfterShare, err)
	}
	hits, _ := store.SearchNotes(db.DefaultWorkspaceID, "tokenftsalpha123", 10)
	if len(hits) != 0 {
		t.Fatalf("FTS5 manteve doc de grupo deletado: %+v", hits)
	}

	// Confirm with keyAction=delete -> exclusive key is removed and returned for cleanup
	gDel, err := store.CreateGroup(model.GroupInput{WorkspaceID: db.DefaultWorkspaceID, Name: "Beta"})
	if err != nil {
		t.Fatalf("CreateGroup Beta: %v", err)
	}
	keyDel, err := store.CreateKeyAsset("k-beta", db.DefaultWorkspaceID, &gDel.ID, "beta-key", "ssh_ed25519", "k-beta.gpk", "SHA256:beta", true, "ref-beta")
	if err != nil {
		t.Fatalf("CreateKeyAsset beta: %v", err)
	}
	if _, err := store.CreateServerProfile(model.ServerProfileInput{
		GroupID:          gDel.ID,
		Name:             "Beta Prod",
		EnvironmentLabel: "Produção",
		IsCritical:       true,
		Host:             "beta.example.com",
		Port:             22,
		User:             "deploy",
		KeyAssetID:       &keyDel.ID,
		DeployCmd:        "echo ok",
	}); err != nil {
		t.Fatalf("CreateServerProfile beta: %v", err)
	}
	resDel, err := store.DeleteGroupConfirmed(gDel.ID, "Beta", "delete")
	if err != nil {
		t.Fatalf("DeleteGroupConfirmed delete falhou: %v", err)
	}
	if len(resDel.DeletedKeys) != 1 || resDel.DeletedKeys[0].VaultPath != "k-beta.gpk" || resDel.DeletedKeys[0].PassphraseKeyringRef != "ref-beta" {
		t.Fatalf("DeletedKeys inesperado: %+v", resDel.DeletedKeys)
	}
	if _, err := store.GetKeyAssetRecord(keyDel.ID); err == nil {
		t.Fatal("esperado chave beta removida do banco após keyAction=delete")
	}
}

func TestWorkspaceSharedServersAndGroupLinks(t *testing.T) {
	store := openTestStorePhase3(t)

	g1, err := store.CreateGroup(model.GroupInput{WorkspaceID: db.DefaultWorkspaceID, Name: "CRM"})
	if err != nil {
		t.Fatalf("CreateGroup CRM: %v", err)
	}
	g2, err := store.CreateGroup(model.GroupInput{WorkspaceID: db.DefaultWorkspaceID, Name: "Portal"})
	if err != nil {
		t.Fatalf("CreateGroup Portal: %v", err)
	}

	sharedKey, err := store.CreateKeyAsset("k-shared", db.DefaultWorkspaceID, nil, "vps-shared", "ssh_ed25519", "k-shared.gpk", "SHA256:shared", false, "")
	if err != nil {
		t.Fatalf("CreateKeyAsset shared: %v", err)
	}
	exclKey, err := store.CreateKeyAsset("k-excl", db.DefaultWorkspaceID, &g1.ID, "crm-only", "ssh_ed25519", "k-excl.gpk", "SHA256:excl", false, "")
	if err != nil {
		t.Fatalf("CreateKeyAsset excl: %v", err)
	}

	// Reject binding exclusive key from g1 to a server linked to both g1 and g2
	if _, err := store.CreateServerProfile(model.ServerProfileInput{
		WorkspaceID:      db.DefaultWorkspaceID,
		GroupIDs:         []string{g1.ID, g2.ID},
		Name:             "Bad Multi",
		EnvironmentLabel: "Produção",
		Host:             "vps.example.com",
		Port:             22,
		User:             "deploy",
		KeyAssetID:       &exclKey.ID,
	}); err == nil {
		t.Fatal("esperado erro ao vincular chave exclusiva de um grupo em servidor multi-projeto")
	}

	// Create shared server linked to g1 and g2
	srv, err := store.CreateServerProfile(model.ServerProfileInput{
		WorkspaceID:      db.DefaultWorkspaceID,
		GroupIDs:         []string{g1.ID, g2.ID},
		Name:             "VPS Prod 01",
		EnvironmentLabel: "Produção",
		IsCritical:       true,
		Host:             "vps.example.com",
		Port:             22,
		User:             "deploy",
		KeyAssetID:       &sharedKey.ID,
		DeployCmd:        "echo default",
	})
	if err != nil {
		t.Fatalf("CreateServerProfile shared: %v", err)
	}
	if len(srv.LinkedGroups) != 2 {
		t.Fatalf("esperado 2 grupos vinculados, obtido: %+v", srv.LinkedGroups)
	}

	// Override deploy command per group
	if err := store.LinkServerToGroup(srv.ID, g1.ID, "cd /var/www/crm && docker compose up -d", "porta 3001"); err != nil {
		t.Fatalf("LinkServerToGroup g1: %v", err)
	}
	if err := store.LinkServerToGroup(srv.ID, g2.ID, "cd /var/www/portal && docker compose up -d", "porta 3002"); err != nil {
		t.Fatalf("LinkServerToGroup g2: %v", err)
	}

	g1Servers, err := store.ListServerProfiles(g1.ID)
	if err != nil || len(g1Servers) != 1 || g1Servers[0].DeployCmd != "cd /var/www/crm && docker compose up -d" {
		t.Fatalf("ListServerProfiles g1 inesperado: %+v (err=%v)", g1Servers, err)
	}
	g2Servers, err := store.ListServerProfiles(g2.ID)
	if err != nil || len(g2Servers) != 1 || g2Servers[0].DeployCmd != "cd /var/www/portal && docker compose up -d" {
		t.Fatalf("ListServerProfiles g2 inesperado: %+v (err=%v)", g2Servers, err)
	}

	// Effective deploy command lookup for group
	resolved, err := store.GetServerProfileForGroup(srv.ID, g1.ID)
	if err != nil || resolved.DeployCmd != "cd /var/www/crm && docker compose up -d" || resolved.GroupID != g1.ID {
		t.Fatalf("GetServerProfileForGroup g1 inesperado: %+v (err=%v)", resolved, err)
	}

	// Deleting g1 removes only the link — shared server stays alive for g2!
	if _, err := store.DeleteGroupConfirmed(g1.ID, "CRM", "share"); err != nil {
		t.Fatalf("DeleteGroupConfirmed g1: %v", err)
	}
	wsServers, err := store.ListWorkspaceServers(db.DefaultWorkspaceID)
	if err != nil || len(wsServers) != 1 || len(wsServers[0].LinkedGroups) != 1 || wsServers[0].LinkedGroups[0].GroupID != g2.ID {
		t.Fatalf("esperado servidor preservado apenas com vínculo g2, obtido: %+v (err=%v)", wsServers, err)
	}

	// Effective deploy command lookup fails closed when group is not linked
	if _, err := store.GetServerProfileForGroup(srv.ID, "grupo-inexistente"); err == nil {
		t.Fatal("esperado erro ao consultar servidor para grupo não vinculado")
	}

	// Deleting a critical server requires exact name confirmation
	if _, err := store.DeleteServerProfileConfirmed(srv.ID, "Errado"); err == nil {
		t.Fatal("esperado erro ao excluir servidor crítico sem confirmação exata")
	}

	// Deleting workspace migrates server_profiles instead of cascade-deleting them
	ws2, err := store.CreateWorkspace(model.WorkspaceInput{Name: "Secundario"})
	if err != nil {
		t.Fatalf("CreateWorkspace Secundario: %v", err)
	}
	if err := store.DeleteWorkspace(db.DefaultWorkspaceID); err != nil {
		t.Fatalf("DeleteWorkspace default: %v", err)
	}
	migrated, err := store.ListWorkspaceServers(ws2.ID)
	if err != nil || len(migrated) != 1 || migrated[0].ID != srv.ID {
		t.Fatalf("esperado servidor migrado para ws2 após DeleteWorkspace, obtido: %+v (err=%v)", migrated, err)
	}

	// Confirmed delete removes critical server
	if _, err := store.DeleteServerProfileConfirmed(srv.ID, srv.Name); err != nil {
		t.Fatalf("DeleteServerProfileConfirmed com nome exato falhou: %v", err)
	}
}
