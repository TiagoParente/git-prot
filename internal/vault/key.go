package vault

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const (
	masterKeyBytes    = 32
	recoveryPrefix    = "GP1"
	recoveryCheckSize = 2
)

// ErrInvalidRecoveryKey is returned when a recovery key fails format or checksum checks.
var ErrInvalidRecoveryKey = errors.New("recovery key inválida ou com dígito verificador incorreto")

// GenerateMasterKeyHex creates a cryptographically random 256-bit key encoded as 64 lowercase hex chars.
func GenerateMasterKeyHex() (string, error) {
	raw := make([]byte, masterKeyBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("gerar chave master: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// FormatRecoveryKey formats a 256-bit hex master key into a checksummed, copy-friendly Recovery Key.
// Format: GP1-XXXX-XXXX-... (64 hex chars + 4 checksum hex chars = 17 groups of 4).
func FormatRecoveryKey(masterKeyHex string) (string, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(masterKeyHex))
	if err != nil || len(raw) != masterKeyBytes {
		return "", fmt.Errorf("chave master inválida")
	}

	sum := sha256.Sum256(raw)
	payload := append(raw, sum[:recoveryCheckSize]...)
	upper := strings.ToUpper(hex.EncodeToString(payload))

	groups := make([]string, 0, len(upper)/4+1)
	groups = append(groups, recoveryPrefix)
	for i := 0; i < len(upper); i += 4 {
		end := i + 4
		if end > len(upper) {
			end = len(upper)
		}
		groups = append(groups, upper[i:end])
	}
	return strings.Join(groups, "-"), nil
}

// ParseRecoveryKey validates the prefix and checksum of a Recovery Key and returns the 64-char lowercase hex key.
func ParseRecoveryKey(input string) (string, error) {
	cleaned := strings.ToUpper(strings.TrimSpace(input))
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")

	if strings.HasPrefix(cleaned, recoveryPrefix) {
		cleaned = strings.TrimPrefix(cleaned, recoveryPrefix)
	}

	expectedHexLen := (masterKeyBytes + recoveryCheckSize) * 2
	if len(cleaned) != expectedHexLen {
		return "", ErrInvalidRecoveryKey
	}

	payload, err := hex.DecodeString(cleaned)
	if err != nil || len(payload) != masterKeyBytes+recoveryCheckSize {
		return "", ErrInvalidRecoveryKey
	}

	raw := payload[:masterKeyBytes]
	checksum := payload[masterKeyBytes:]
	expected := sha256.Sum256(raw)
	for i := 0; i < recoveryCheckSize; i++ {
		if checksum[i] != expected[i] {
			return "", ErrInvalidRecoveryKey
		}
	}

	return hex.EncodeToString(raw), nil
}
