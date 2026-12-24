package keyvault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
)

const (
	// Magic header for AES-256-GCM encrypted key asset files.
	fileMagic = "GPK1"
	// Maximum accepted private key file size (256 KiB).
	MaxKeyFileBytes = 256 * 1024
	subkeyDomain    = "gitprot-keyasset-v1"
)

// KeysDir returns the private directory storing encrypted SSH/.pem key files alongside the DB.
func KeysDir(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "keys")
}

// ZeroBytes overwrites a byte slice in place to minimize secret lifetime in memory.
func ZeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// DeriveSubkey derives a 256-bit AES key from the vault's 64-char hex master key via HMAC-SHA256.
// Using the master key ensures encrypted key files remain recoverable via the Recovery Key.
func DeriveSubkey(masterHex string) ([]byte, error) {
	masterRaw, err := hex.DecodeString(strings.TrimSpace(masterHex))
	if err != nil || len(masterRaw) != 32 {
		return nil, fmt.Errorf("chave master inválida para derivação")
	}
	defer ZeroBytes(masterRaw)

	mac := hmac.New(sha256.New, masterRaw)
	_, _ = mac.Write([]byte(subkeyDomain))
	return mac.Sum(nil), nil
}

// EncryptKey encrypts private key bytes using AES-256-GCM with keyID bound as AAD.
func EncryptKey(subkey []byte, keyID string, plaintext []byte) ([]byte, error) {
	if len(subkey) != 32 {
		return nil, fmt.Errorf("subchave AES-256 inválida")
	}
	if strings.TrimSpace(keyID) == "" {
		return nil, fmt.Errorf("keyID obrigatório para autenticação GCM")
	}
	block, err := aes.NewCipher(subkey)
	if err != nil {
		return nil, fmt.Errorf("inicializar AES: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("inicializar GCM: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("gerar nonce: %w", err)
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, []byte(keyID))

	out := make([]byte, 0, len(fileMagic)+len(nonce)+len(ciphertext))
	out = append(out, []byte(fileMagic)...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out, nil
}

// DecryptKey decrypts an AES-256-GCM key file and verifies its keyID AAD.
func DecryptKey(subkey []byte, keyID string, data []byte) ([]byte, error) {
	if len(subkey) != 32 {
		return nil, fmt.Errorf("cofre bloqueado: subchave indisponível")
	}
	if len(data) < len(fileMagic) || string(data[:len(fileMagic)]) != fileMagic {
		return nil, fmt.Errorf("formato de arquivo cifrado inválido")
	}
	block, err := aes.NewCipher(subkey)
	if err != nil {
		return nil, fmt.Errorf("inicializar AES: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("inicializar GCM: %w", err)
	}
	offset := len(fileMagic)
	nonceSize := gcm.NonceSize()
	if len(data) < offset+nonceSize+gcm.Overhead() {
		return nil, fmt.Errorf("arquivo cifrado truncado ou corrompido")
	}
	nonce := data[offset : offset+nonceSize]
	ciphertext := data[offset+nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(keyID))
	if err != nil {
		return nil, fmt.Errorf("falha ao autenticar/descriptografar chave do cofre")
	}
	return plaintext, nil
}

func validateVaultFilename(vaultFile string) (string, error) {
	clean := strings.TrimSpace(vaultFile)
	if clean == "" || clean == "." || clean == ".." || filepath.Base(clean) != clean ||
		strings.Contains(clean, "/") || strings.Contains(clean, "\\") {
		return "", fmt.Errorf("nome de arquivo do cofre inválido")
	}
	return clean, nil
}

// ReadSourceKeyFile validates and reads a user-selected key file from disk using a single fd (no TOCTOU).
func ReadSourceKeyFile(sourcePath string) ([]byte, error) {
	clean := filepath.Clean(strings.TrimSpace(sourcePath))
	if clean == "" || clean == "." || !filepath.IsAbs(clean) {
		return nil, fmt.Errorf("selecione um arquivo de chave com caminho absoluto")
	}
	f, err := os.Open(clean)
	if err != nil {
		return nil, fmt.Errorf("arquivo de chave inacessível: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("inspecionar arquivo de chave: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("o caminho selecionado não é um arquivo regular")
	}
	if info.Size() == 0 {
		return nil, fmt.Errorf("o arquivo de chave está vazio")
	}
	if info.Size() > MaxKeyFileBytes {
		return nil, fmt.Errorf("arquivo de chave excede o limite de %d KB", MaxKeyFileBytes/1024)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxKeyFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("ler arquivo de chave: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("o arquivo de chave está vazio")
	}
	if len(data) > MaxKeyFileBytes {
		return nil, fmt.Errorf("arquivo de chave excede o limite de %d KB", MaxKeyFileBytes/1024)
	}
	return data, nil
}

// KeyMetadata holds non-secret details parsed from a private key file.
type KeyMetadata struct {
	DetectedType    string
	Fingerprint     string
	NeedsPassphrase bool
}

// InspectPrivateKey validates a private key, verifies passphrase when encrypted, and extracts SHA-256 fingerprint.
func InspectPrivateKey(pemBytes []byte, passphrase string) (KeyMetadata, error) {
	meta := KeyMetadata{}
	if len(bytes.TrimSpace(pemBytes)) == 0 {
		return meta, fmt.Errorf("conteúdo da chave vazio")
	}

	signer, err := ssh.ParsePrivateKey(pemBytes)
	if err != nil {
		var missing *ssh.PassphraseMissingError
		if errors.As(err, &missing) {
			meta.NeedsPassphrase = true
			if passphrase == "" {
				return meta, fmt.Errorf("esta chave é protegida por senha: informe a passphrase para importar")
			}
			signer, err = ssh.ParsePrivateKeyWithPassphrase(pemBytes, []byte(passphrase))
			if err != nil {
				return meta, fmt.Errorf("passphrase incorreta ou chave privada inválida")
			}
		} else {
			return meta, fmt.Errorf("arquivo não é uma chave privada SSH/PEM válida")
		}
	}

	pub := signer.PublicKey()
	meta.Fingerprint = ssh.FingerprintSHA256(pub)

	block, _ := pem.Decode(pemBytes)
	switch pub.Type() {
	case ssh.KeyAlgoED25519:
		meta.DetectedType = "ssh_ed25519"
	case ssh.KeyAlgoRSA:
		if block != nil && strings.Contains(block.Type, "RSA PRIVATE KEY") {
			meta.DetectedType = "pem"
		} else {
			meta.DetectedType = "ssh_rsa"
		}
	default:
		if block != nil && strings.Contains(strings.ToUpper(block.Type), "PRIVATE KEY") {
			meta.DetectedType = "pem"
		} else {
			meta.DetectedType = "other"
		}
	}

	return meta, nil
}

// SaveEncrypted atomically writes an encrypted key asset inside keysDir (0700 dir, 0600 file).
func SaveEncrypted(keysDir, keyID string, subkey, plaintext []byte) (string, error) {
	filename, err := validateVaultFilename(keyID + ".gpk")
	if err != nil {
		return "", err
	}
	ciphertext, err := EncryptKey(subkey, keyID, plaintext)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(keysDir, 0o700); err != nil {
		return "", fmt.Errorf("criar diretório do cofre de chaves: %w", err)
	}
	if err := os.Chmod(keysDir, 0o700); err != nil {
		return "", fmt.Errorf("ajustar permissão 0700 do cofre de chaves: %w", err)
	}

	target := filepath.Join(keysDir, filename)
	tmp, err := os.CreateTemp(keysDir, ".tmp-"+keyID+"-*")
	if err != nil {
		return "", fmt.Errorf("criar arquivo temporário cifrado: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("ajustar permissão 0600 do arquivo cifrado: %w", err)
	}
	if _, err := tmp.Write(ciphertext); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("gravar chave cifrada: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("sincronizar arquivo cifrado: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("fechar arquivo cifrado: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return "", fmt.Errorf("mover chave cifrada para o cofre: %w", err)
	}
	cleanupTmp = false
	_ = os.Chmod(target, 0o600)
	return filename, nil
}

// LoadDecrypted reads and decrypts a key asset file from keysDir.
func LoadDecrypted(keysDir, vaultFile, keyID string, subkey []byte) ([]byte, error) {
	filename, err := validateVaultFilename(vaultFile)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(keysDir, filename))
	if err != nil {
		return nil, fmt.Errorf("ler arquivo cifrado da chave: %w", err)
	}
	return DecryptKey(subkey, keyID, data)
}

// RemoveFile deletes an encrypted key file from keysDir, ignoring missing files.
func RemoveFile(keysDir, vaultFile string) error {
	filename, err := validateVaultFilename(vaultFile)
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(keysDir, filename))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
