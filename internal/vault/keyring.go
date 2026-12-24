package vault

import (
	"errors"
	"fmt"
	"strings"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "gitprot"
	keyringUser    = "sqlcipher-master-key"
)

// Keyring abstracts OS secret storage so vault logic stays testable.
type Keyring interface {
	Get() (string, error)
	Set(secret string) error
	Delete() error
}

// SecretStore is an optional extension implemented by Keyring backends to store
// named secrets (such as GitHub PATs and SSH passphrases) without bypassing the
// injected backend.
type SecretStore interface {
	GetSecret(account string) (string, error)
	SetSecret(account, secret string) error
	DeleteSecret(account string) error
}

// OSKeyring stores secrets in GNOME Keyring / KWallet / Keychain / Credential Manager.
type OSKeyring struct{}

// Get returns the master key hex or keyring.ErrNotFound if absent.
func (OSKeyring) Get() (string, error) {
	return GetSecret(keyringUser)
}

// Set saves the master key hex in the OS keyring.
func (OSKeyring) Set(secret string) error {
	return SetSecret(keyringUser, secret)
}

// Delete removes the master key from the OS keyring.
func (OSKeyring) Delete() error {
	return DeleteSecret(keyringUser)
}

// GetSecret retrieves a named secret from the OS keyring.
func (OSKeyring) GetSecret(account string) (string, error) {
	return GetSecret(account)
}

// SetSecret saves a named secret in the OS keyring.
func (OSKeyring) SetSecret(account, secret string) error {
	return SetSecret(account, secret)
}

// DeleteSecret removes a named secret from the OS keyring, ignoring missing entries.
func (OSKeyring) DeleteSecret(account string) error {
	return DeleteSecret(account)
}

// GitHubPATAccount returns the keyring account key scoped to a specific workspace.
func GitHubPATAccount(workspaceID string) string {
	return "github-pat:" + strings.TrimSpace(workspaceID)
}

// SSHPassphraseAccount returns the keyring account key scoped to a specific KeyAsset.
func SSHPassphraseAccount(keyAssetID string) string {
	return "ssh-passphrase:" + strings.TrimSpace(keyAssetID)
}

// GetSecret retrieves a named secret from the OS keyring under the gitprot service.
func GetSecret(account string) (string, error) {
	val, err := keyring.Get(keyringService, account)
	if err != nil {
		return "", err
	}
	return val, nil
}

// SetSecret saves a named secret in the OS keyring under the gitprot service.
func SetSecret(account, secret string) error {
	if err := keyring.Set(keyringService, account, secret); err != nil {
		return fmt.Errorf("salvar segredo no Keyring do SO (verifique se GNOME Keyring/Secret Service está ativo): %w", err)
	}
	return nil
}

// DeleteSecret removes a named secret from the OS keyring, ignoring missing entries.
func DeleteSecret(account string) error {
	err := keyring.Delete(keyringService, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// IsNotFound reports whether the error indicates a missing keyring entry.
func IsNotFound(err error) bool {
	return errors.Is(err, keyring.ErrNotFound)
}
