package db

import (
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "github.com/mutecomm/go-sqlcipher/v4"
)

// Store wraps an encrypted SQLCipher database with serialized write access.
type Store struct {
	sql *sql.DB
	mu  sync.Mutex
}

// OpenEncrypted opens (or creates) a SQLCipher database using a 64-char hex master key.
// It verifies decryption immediately by querying sqlite_master and applies WAL + FK pragmas.
func OpenEncrypted(dbPath, hexKey string) (*Store, error) {
	rawKey, err := hex.DecodeString(strings.TrimSpace(hexKey))
	if err != nil || len(rawKey) != 32 {
		return nil, fmt.Errorf("chave de criptografia inválida")
	}
	normalizedHexKey := hex.EncodeToString(rawKey)

	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("criar diretório do banco: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, fmt.Errorf("ajustar permissão 0700 do diretório do banco: %w", err)
	}

	// Pre-create the DB file with 0600 to avoid TOCTOU exposure before SQLite opens it.
	f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("preparar arquivo do banco: %w", err)
	}
	_ = f.Close()
	if err := os.Chmod(dbPath, 0o600); err != nil {
		return nil, fmt.Errorf("ajustar permissão 0600 do banco: %w", err)
	}
	for _, sidecar := range []string{dbPath + "-wal", dbPath + "-shm"} {
		if _, statErr := os.Stat(sidecar); statErr == nil {
			_ = os.Chmod(sidecar, 0o600)
		}
	}

	escapedPath := url.PathEscape(dbPath)
	// Replace encoded slashes so file: URI remains valid on POSIX paths.
	escapedPath = strings.ReplaceAll(escapedPath, "%2F", "/")
	dsn := fmt.Sprintf(
		"file:%s?_pragma_key=x'%s'&_pragma_cipher_page_size=4096&_busy_timeout=5000&_foreign_keys=on",
		escapedPath,
		normalizedHexKey,
	)

	conn, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir banco SQLCipher: %w", err)
	}

	// Single connection pool avoids SQLITE_BUSY under concurrent reads/writes and ensures pragmas apply cleanly.
	conn.SetMaxOpenConns(1)

	var count int
	if err := conn.QueryRow("SELECT count(*) FROM sqlite_master;").Scan(&count); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("falha ao desbloquear banco criptografado: %w", err)
	}

	if _, err := conn.Exec("PRAGMA journal_mode = WAL; PRAGMA foreign_keys = ON; PRAGMA busy_timeout = 5000;"); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("configurar pragmas SQLite: %w", err)
	}
	// Re-apply 0600 on WAL/SHM sidecars created by PRAGMA journal_mode = WAL.
	for _, sidecar := range []string{dbPath + "-wal", dbPath + "-shm"} {
		if _, statErr := os.Stat(sidecar); statErr == nil {
			_ = os.Chmod(sidecar, 0o600)
		}
	}

	store := &Store{sql: conn}
	if err := store.migrate(); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return store, nil
}

// ensureOpenLocked must be called while holding s.mu; prevents nil-pointer panics if Lock() runs concurrently.
func (s *Store) ensureOpenLocked() error {
	if s.sql == nil {
		return fmt.Errorf("cofre bloqueado")
	}
	return nil
}

// Close closes the underlying database handle.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sql == nil {
		return nil
	}
	err := s.sql.Close()
	s.sql = nil
	return err
}
