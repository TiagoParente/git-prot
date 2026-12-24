package vault

import (
	"strings"
	"testing"
)

func TestRecoveryKeyRoundTrip(t *testing.T) {
	hexKey, err := GenerateMasterKeyHex()
	if err != nil {
		t.Fatalf("GenerateMasterKeyHex: %v", err)
	}
	if len(hexKey) != 64 {
		t.Fatalf("expected 64 hex chars, got %d", len(hexKey))
	}

	recovery, err := FormatRecoveryKey(hexKey)
	if err != nil {
		t.Fatalf("FormatRecoveryKey: %v", err)
	}
	if !strings.HasPrefix(recovery, "GP1-") {
		t.Fatalf("expected GP1- prefix, got %q", recovery)
	}

	parsed, err := ParseRecoveryKey(strings.ToLower(strings.ReplaceAll(recovery, "-", " ")))
	if err != nil {
		t.Fatalf("ParseRecoveryKey failed: %v", err)
	}
	if parsed != hexKey {
		t.Fatalf("round-trip mismatch: got %s, want %s", parsed, hexKey)
	}
}

func TestRecoveryKeyDetectsTamper(t *testing.T) {
	hexKey, err := GenerateMasterKeyHex()
	if err != nil {
		t.Fatalf("GenerateMasterKeyHex: %v", err)
	}
	recovery, err := FormatRecoveryKey(hexKey)
	if err != nil {
		t.Fatalf("FormatRecoveryKey: %v", err)
	}

	last := recovery[len(recovery)-1]
	replacement := "0"
	if last == '0' {
		replacement = "1"
	}
	tampered := recovery[:len(recovery)-1] + replacement

	if _, err := ParseRecoveryKey(tampered); err == nil {
		t.Fatalf("expected checksum error for tampered recovery key")
	}
}
