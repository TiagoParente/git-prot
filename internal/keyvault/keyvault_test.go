package keyvault_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"gitprot/internal/keyvault"
)

func generateTestEd25519PEM(t *testing.T, passphrase string) []byte {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	var block *pem.Block
	if passphrase != "" {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "test", []byte(passphrase))
	} else {
		block, err = ssh.MarshalPrivateKey(priv, "test")
	}
	if err != nil {
		t.Fatalf("MarshalPrivateKey: %v", err)
	}
	return pem.EncodeToMemory(block)
}

func TestEncryptDecryptAndPermissions(t *testing.T) {
	masterHex := "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	subkey, err := keyvault.DeriveSubkey(masterHex)
	if err != nil {
		t.Fatalf("DeriveSubkey: %v", err)
	}
	defer keyvault.ZeroBytes(subkey)

	privPEM := generateTestEd25519PEM(t, "")
	dir := filepath.Join(t.TempDir(), "keys")

	file, err := keyvault.SaveEncrypted(dir, "key-123", subkey, privPEM)
	if err != nil {
		t.Fatalf("SaveEncrypted: %v", err)
	}

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("esperado dir 0700, obtido %o", dirInfo.Mode().Perm())
	}
	fileInfo, err := os.Stat(filepath.Join(dir, file))
	if err != nil {
		t.Fatalf("stat file: %v", err)
	}
	if fileInfo.Mode().Perm() != 0o600 {
		t.Fatalf("esperado arquivo 0600, obtido %o", fileInfo.Mode().Perm())
	}

	// Ensure plaintext never hits disk
	onDisk, _ := os.ReadFile(filepath.Join(dir, file))
	if bytes.Contains(onDisk, []byte("PRIVATE KEY")) {
		t.Fatal("arquivo no disco contém texto claro da chave privada")
	}

	plain, err := keyvault.LoadDecrypted(dir, file, "key-123", subkey)
	if err != nil {
		t.Fatalf("LoadDecrypted: %v", err)
	}
	if !bytes.Equal(plain, privPEM) {
		t.Fatal("conteúdo descriptografado difere do original")
	}

	// Wrong AAD (keyID swap) must fail
	if _, err := keyvault.LoadDecrypted(dir, file, "other-key", subkey); err == nil {
		t.Fatal("esperado erro de autenticação GCM com keyID trocado")
	}

	// Path traversal rejected
	if _, err := keyvault.LoadDecrypted(dir, "../secret", "key-123", subkey); err == nil {
		t.Fatal("esperado erro para path traversal")
	}
	if err := keyvault.RemoveFile(dir, "../secret"); err == nil {
		t.Fatal("esperado erro para RemoveFile com traversal")
	}

	if err := keyvault.RemoveFile(dir, file); err != nil {
		t.Fatalf("RemoveFile: %v", err)
	}
}

func TestInspectPrivateKeyWithAndWithoutPassphrase(t *testing.T) {
	plain := generateTestEd25519PEM(t, "")
	meta, err := keyvault.InspectPrivateKey(plain, "")
	if err != nil {
		t.Fatalf("InspectPrivateKey plain: %v", err)
	}
	if meta.DetectedType != "ssh_ed25519" || !strings.HasPrefix(meta.Fingerprint, "SHA256:") {
		t.Fatalf("metadados inesperados: %+v", meta)
	}

	enc := generateTestEd25519PEM(t, "s3cr3t-pass")
	if _, err := keyvault.InspectPrivateKey(enc, ""); err == nil {
		t.Fatal("esperado erro quando passphrase está faltando")
	}
	if _, err := keyvault.InspectPrivateKey(enc, "wrong"); err == nil {
		t.Fatal("esperado erro com passphrase incorreta")
	}
	encMeta, err := keyvault.InspectPrivateKey(enc, "s3cr3t-pass")
	if err != nil {
		t.Fatalf("InspectPrivateKey encrypted: %v", err)
	}
	if !encMeta.NeedsPassphrase || encMeta.DetectedType != "ssh_ed25519" {
		t.Fatalf("metadados criptografados inesperados: %+v", encMeta)
	}
}
