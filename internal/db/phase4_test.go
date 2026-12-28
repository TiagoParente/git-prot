package db

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"gitprot/internal/model"
)

func TestPhase4PreferencesAndAuditLogs(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test_p4.db")
	key := "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	store, err := OpenEncrypted(dbPath, key)
	if err != nil {
		t.Fatalf("OpenEncrypted: %v", err)
	}
	defer store.Close()

	// Default preferences
	prefs, err := store.GetPreferences()
	if err != nil {
		t.Fatalf("GetPreferences default: %v", err)
	}
	if prefs.AutoLockMinutes != DefaultAutoLockMinutes || prefs.IDECommand != "" || prefs.SyncOnStartup {
		t.Fatalf("unexpected defaults: %+v", prefs)
	}

	// Validation bounds
	if _, err := store.SavePreferences(-1, "", false); err == nil {
		t.Fatalf("expected error for negative auto_lock_minutes")
	}
	if _, err := store.SavePreferences(MaxAutoLockMinutes+1, "", false); err == nil {
		t.Fatalf("expected error for oversized auto_lock_minutes")
	}

	// Save and reload
	if _, err := store.SavePreferences(30, "cursor", true); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}
	prefs, err = store.GetPreferences()
	if err != nil {
		t.Fatalf("GetPreferences reload: %v", err)
	}
	if prefs.AutoLockMinutes != 30 || prefs.IDECommand != "cursor" || prefs.DefaultCloneProtocol != DefaultCloneProtocol || !prefs.SyncOnStartup {
		t.Fatalf("unexpected saved prefs: %+v", prefs)
	}

	// Clone preferences validation and persistence
	if _, err := store.SaveClonePreferences("relative/path", "ssh"); err == nil {
		t.Fatalf("expected error for relative default_clone_dir")
	}
	if _, err := store.SaveClonePreferences("", "ftp"); err == nil {
		t.Fatalf("expected error for invalid clone protocol")
	}
	cloneDir := filepath.Join(t.TempDir(), "repos")
	prefs, err = store.SaveClonePreferences(cloneDir, "https")
	if err != nil {
		t.Fatalf("SaveClonePreferences: %v", err)
	}
	if prefs.DefaultCloneDir != cloneDir || prefs.DefaultCloneProtocol != "https" {
		t.Fatalf("unexpected clone prefs: %+v", prefs)
	}
	// SavePreferences must preserve clone preferences in return value
	prefs, err = store.SavePreferences(15, "code", false)
	if err != nil {
		t.Fatalf("SavePreferences preserve: %v", err)
	}
	if prefs.DefaultCloneDir != cloneDir || prefs.DefaultCloneProtocol != "https" || prefs.SyncOnStartup {
		t.Fatalf("SavePreferences dropped clone prefs or sync_on_startup: %+v", prefs)
	}

	// Default AI CLI validation and persistence
	if err := store.SaveDefaultAICLI("bash"); err == nil {
		t.Fatalf("expected error for invalid default_ai_cli")
	}
	if err := store.SaveDefaultAICLI("AGY"); err != nil {
		t.Fatalf("SaveDefaultAICLI: %v", err)
	}
	prefs, err = store.GetPreferences()
	if err != nil {
		t.Fatalf("GetPreferences after SaveDefaultAICLI: %v", err)
	}
	if prefs.DefaultAICLI != "agy" {
		t.Fatalf("expected default_ai_cli=agy, got %q", prefs.DefaultAICLI)
	}
	// SavePreferences must preserve default_ai_cli
	prefs, err = store.SavePreferences(20, "code", true)
	if err != nil {
		t.Fatalf("SavePreferences preserve ai cli: %v", err)
	}
	if prefs.DefaultAICLI != "agy" || !prefs.SyncOnStartup {
		t.Fatalf("SavePreferences dropped default_ai_cli or sync_on_startup: %+v", prefs)
	}

	// Group creation for audit test
	group, err := store.CreateGroup(model.GroupInput{
		WorkspaceID: "ws-default",
		Name:        "Sistema A",
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	gid := group.ID
	sid := "srv-1"
	code := 0
	if _, err := store.AddAuditLog(AuditInput{
		Action:     "key.import",
		Category:   "key",
		GroupID:    &gid,
		GroupName:  group.Name,
		TargetName: "\u202eprod-ed25519\n",
		Status:     "ok",
		Detail:     "\x1b[31mlinha1\x1b]0;title\x07\u202e\nlinha2\r\t" + strings.Repeat("ç", 600),
	}); err != nil {
		t.Fatalf("AddAuditLog key: %v", err)
	}
	if _, err := store.AddAuditLog(AuditInput{
		Action:     "deploy.success",
		Category:   "deploy",
		GroupID:    &gid,
		GroupName:  group.Name,
		ServerID:   &sid,
		ServerName: "Prod API",
		TargetName: "deploy@example.com:22",
		Status:     "ok",
		ExitCode:   &code,
		Detail:     "env=Produção critical=true",
	}); err != nil {
		t.Fatalf("AddAuditLog deploy: %v", err)
	}

	all, err := store.ListAuditLogs("", "all", 50)
	if err != nil {
		t.Fatalf("ListAuditLogs all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 audit entries, got %d", len(all))
	}
	// Ordered newest first
	if all[0].Action != "deploy.success" || all[0].ExitCode == nil || *all[0].ExitCode != 0 {
		t.Fatalf("unexpected newest entry: %+v", all[0])
	}
	if utf8.RuneCountInString(all[1].Detail) != maxAuditDetailRunes {
		t.Fatalf("expected detail truncated to %d runes, got %d", maxAuditDetailRunes, utf8.RuneCountInString(all[1].Detail))
	}
	if !utf8.ValidString(all[1].Detail) || strings.ContainsAny(all[1].Detail, "\x1b\x07\r\n\t\u202e") || strings.Contains(all[1].Detail, "title") {
		t.Fatalf("detail contains invalid UTF-8, OSC payload, bidi or control chars: %q", all[1].Detail)
	}
	if strings.ContainsAny(all[1].TargetName, "\n\u202e") {
		t.Fatalf("target_name was not sanitized: %q", all[1].TargetName)
	}

	// Category filter
	keysOnly, err := store.ListAuditLogs(gid, "key", 50)
	if err != nil || len(keysOnly) != 1 || keysOnly[0].Action != "key.import" {
		t.Fatalf("unexpected key filter result: %+v (err=%v)", keysOnly, err)
	}

	// Audit history survives deleting the group
	if err := store.DeleteGroup(gid); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}
	afterDelete, err := store.ListAuditLogs("", "all", 50)
	if err != nil || len(afterDelete) != 2 || afterDelete[0].GroupName != "Sistema A" {
		t.Fatalf("audit logs should survive group deletion: %+v (err=%v)", afterDelete, err)
	}
}
