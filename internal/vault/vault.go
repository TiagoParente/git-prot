package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gitprot/internal/db"
	"gitprot/internal/keyvault"
	"gitprot/internal/model"
)

// Manager owns the vault lifecycle (Uninitialized -> Unlocked <-> Locked).
type Manager struct {
	mu        sync.Mutex
	dbPath    string
	keyring   Keyring
	store     *db.Store
	keySubkey []byte
	state     model.VaultState
}

// DefaultDBPath returns ~/.config/gitprot/gitprot.db (or OS equivalent via UserConfigDir).
func DefaultDBPath() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("localizar diretório de configuração: %w", err)
	}
	return filepath.Join(cfgDir, "gitprot", "gitprot.db"), nil
}

// NewManager creates a Manager using the provided database path and keyring backend.
func NewManager(dbPath string, keyring Keyring) *Manager {
	return &Manager{
		dbPath:  dbPath,
		keyring: keyring,
		state:   model.VaultUninitialized,
	}
}

// DBPath returns the encrypted database file path.
func (m *Manager) DBPath() string {
	return m.dbPath
}

// GetSecret retrieves a named secret using the injected keyring backend when it
// implements SecretStore, preventing test or demo managers from touching the OS keyring.
func (m *Manager) GetSecret(account string) (string, error) {
	if ss, ok := m.keyring.(SecretStore); ok {
		return ss.GetSecret(account)
	}
	return GetSecret(account)
}

// SetSecret stores a named secret using the injected keyring backend when it
// implements SecretStore.
func (m *Manager) SetSecret(account, secret string) error {
	if ss, ok := m.keyring.(SecretStore); ok {
		return ss.SetSecret(account, secret)
	}
	return SetSecret(account, secret)
}

// DeleteSecret removes a named secret using the injected keyring backend when it
// implements SecretStore.
func (m *Manager) DeleteSecret(account string) error {
	if ss, ok := m.keyring.(SecretStore); ok {
		return ss.DeleteSecret(account)
	}
	return DeleteSecret(account)
}

// KeysDir returns the directory storing encrypted SSH/.pem key files.
func (m *Manager) KeysDir() string {
	return keyvault.KeysDir(m.dbPath)
}

// KeySubkey returns a copy of the AES-256 subkey derived from the vault master key.
// Callers must zero the returned slice after use.
func (m *Manager) KeySubkey() ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != model.VaultUnlocked || len(m.keySubkey) != 32 {
		return nil, fmt.Errorf("cofre bloqueado")
	}
	cp := make([]byte, len(m.keySubkey))
	copy(cp, m.keySubkey)
	return cp, nil
}

// Startup inspects disk & OS keyring to determine initial vault state and auto-unlocks when possible.
func (m *Manager) Startup() (model.VaultState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, err := os.Stat(m.dbPath); os.IsNotExist(err) {
		m.state = model.VaultUninitialized
		return m.state, nil
	} else if err != nil {
		m.state = model.VaultLocked
		return m.state, fmt.Errorf("acessar arquivo do cofre: %w", err)
	}

	hexKey, err := m.keyring.Get()
	if err != nil {
		m.state = model.VaultLocked
		if IsNotFound(err) {
			return m.state, nil
		}
		return m.state, fmt.Errorf("ler chave do Keyring: %w", err)
	}

	subkey, err := keyvault.DeriveSubkey(hexKey)
	if err != nil {
		m.state = model.VaultLocked
		return m.state, err
	}

	store, err := db.OpenEncrypted(m.dbPath, hexKey)
	if err != nil {
		keyvault.ZeroBytes(subkey)
		m.state = model.VaultLocked
		return m.state, err
	}

	m.store = store
	m.keySubkey = subkey
	m.state = model.VaultUnlocked
	return m.state, nil
}

// Initialize creates a new encrypted SQLCipher database, stores the key in the OS keyring,
// and returns the one-time Recovery Key for the user to store securely.
func (m *Manager) Initialize() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, err := os.Stat(m.dbPath); err == nil {
		return "", fmt.Errorf("cofre já inicializado em %s", m.dbPath)
	}

	hexKey, err := GenerateMasterKeyHex()
	if err != nil {
		return "", err
	}

	recoveryKey, err := FormatRecoveryKey(hexKey)
	if err != nil {
		return "", err
	}

	subkey, err := keyvault.DeriveSubkey(hexKey)
	if err != nil {
		return "", err
	}

	if err := m.keyring.Set(hexKey); err != nil {
		keyvault.ZeroBytes(subkey)
		return "", err
	}

	store, err := db.OpenEncrypted(m.dbPath, hexKey)
	if err != nil {
		keyvault.ZeroBytes(subkey)
		_ = m.keyring.Delete()
		return "", err
	}

	m.store = store
	m.keySubkey = subkey
	m.state = model.VaultUnlocked
	return recoveryKey, nil
}

// UnlockWithKeyring attempts to unlock an existing vault using the OS keyring.
func (m *Manager) UnlockWithKeyring() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state == model.VaultUnlocked && m.store != nil {
		return nil
	}

	hexKey, err := m.keyring.Get()
	if err != nil {
		if IsNotFound(err) {
			return fmt.Errorf("chave não encontrada no Keyring do SO; use a Recovery Key")
		}
		return fmt.Errorf("ler Keyring do SO: %w", err)
	}

	subkey, err := keyvault.DeriveSubkey(hexKey)
	if err != nil {
		return err
	}

	store, err := db.OpenEncrypted(m.dbPath, hexKey)
	if err != nil {
		keyvault.ZeroBytes(subkey)
		return err
	}

	m.store = store
	m.keySubkey = subkey
	m.state = model.VaultUnlocked
	return nil
}

// UnlockWithRecoveryKey validates the Recovery Key, unlocks the SQLCipher DB, and restores the key to the OS keyring.
func (m *Manager) UnlockWithRecoveryKey(recoveryKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state == model.VaultUnlocked && m.store != nil {
		return nil
	}
	if _, err := os.Stat(m.dbPath); os.IsNotExist(err) {
		return fmt.Errorf("cofre ainda não foi inicializado")
	} else if err != nil {
		return fmt.Errorf("acessar arquivo do cofre: %w", err)
	}

	hexKey, err := ParseRecoveryKey(recoveryKey)
	if err != nil {
		return err
	}

	subkey, err := keyvault.DeriveSubkey(hexKey)
	if err != nil {
		return err
	}

	store, err := db.OpenEncrypted(m.dbPath, hexKey)
	if err != nil {
		keyvault.ZeroBytes(subkey)
		if strings.Contains(err.Error(), "falha ao desbloquear banco criptografado") {
			return fmt.Errorf("Recovery Key não conseguiu abrir o banco: %w", err)
		}
		return err
	}

	// Best-effort restore into OS keyring so future launches unlock seamlessly.
	_ = m.keyring.Set(hexKey)

	m.store = store
	m.keySubkey = subkey
	m.state = model.VaultUnlocked
	return nil
}

// Lock closes the decrypted database handle, zeroes derived keys, and transitions the vault to Locked.
func (m *Manager) Lock() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.keySubkey) > 0 {
		keyvault.ZeroBytes(m.keySubkey)
		m.keySubkey = nil
	}
	var closeErr error
	if m.store != nil {
		closeErr = m.store.Close()
		m.store = nil
	}
	if _, err := os.Stat(m.dbPath); err == nil {
		m.state = model.VaultLocked
	} else {
		m.state = model.VaultUninitialized
	}
	return closeErr
}

// State returns the current vault lifecycle state.
func (m *Manager) State() model.VaultState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Store returns the open encrypted Store or an error when the vault is locked/uninitialized.
func (m *Manager) Store() (*db.Store, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != model.VaultUnlocked || m.store == nil {
		return nil, fmt.Errorf("cofre bloqueado")
	}
	return m.store, nil
}
