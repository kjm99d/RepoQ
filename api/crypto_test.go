package api

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncryptStringRoundTrip(t *testing.T) {
	key := []byte("test-secret-key")
	enc, err := EncryptString("supersecret", key)
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	if !strings.HasPrefix(enc, encMarker) {
		t.Fatalf("expected enc:v1: prefix, got %q", enc)
	}
	if strings.Contains(enc, "supersecret") {
		t.Fatalf("ciphertext leaked plaintext: %s", enc)
	}
	out, err := DecryptString(enc, key)
	if err != nil {
		t.Fatalf("DecryptString: %v", err)
	}
	if out != "supersecret" {
		t.Fatalf("decrypt round-trip = %q, want supersecret", out)
	}
}

func TestEncryptStringIsIdempotentForMarkedValues(t *testing.T) {
	key := []byte("k")
	first, err := EncryptString("hello", key)
	if err != nil {
		t.Fatalf("first encrypt: %v", err)
	}
	second, err := EncryptString(first, key)
	if err != nil {
		t.Fatalf("second encrypt: %v", err)
	}
	if first != second {
		t.Fatalf("re-encrypting an enc:v1: value should be a no-op")
	}
}

func TestDecryptStringPassesThroughLegacyPlaintext(t *testing.T) {
	out, err := DecryptString("legacy-plain", []byte("k"))
	if err != nil {
		t.Fatalf("DecryptString: %v", err)
	}
	if out != "legacy-plain" {
		t.Fatalf("expected pass-through, got %q", out)
	}
}

func TestStorePATEncryptionRoundTrip(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "enc.db"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	s.SetSecretKey([]byte("unit-test-key"))

	if err := s.UpsertProviderConnection(context.Background(), "azure", "myorg", "plain-pat-1"); err != nil {
		t.Fatalf("UpsertProviderConnection: %v", err)
	}

	var rows []DBAzureConnection
	if err := s.gdb.Find(&rows).Error; err != nil {
		t.Fatalf("read rows: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if !strings.HasPrefix(rows[0].PATSecret, encMarker) {
		t.Fatalf("expected stored PAT to start with enc:v1:, got %q", rows[0].PATSecret)
	}
	if strings.Contains(rows[0].PATSecret, "plain-pat-1") {
		t.Fatalf("plaintext PAT leaked into storage: %q", rows[0].PATSecret)
	}

	conn, ok, err := s.GetConnection(context.Background())
	if err != nil {
		t.Fatalf("GetConnection: %v", err)
	}
	if !ok || conn.PATSecret != "plain-pat-1" {
		t.Fatalf("expected decrypted PAT plain-pat-1, got %q (ok=%v)", conn.PATSecret, ok)
	}
}

func TestEncryptExistingPATsMigratesPlaintextRows(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "mig.db"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	if err := s.UpsertProviderConnection(context.Background(), "azure", "org", "legacy-plain-pat"); err != nil {
		t.Fatalf("UpsertProviderConnection: %v", err)
	}
	var before []DBAzureConnection
	if err := s.gdb.Find(&before).Error; err != nil {
		t.Fatalf("read before: %v", err)
	}
	if len(before) != 1 || before[0].PATSecret != "legacy-plain-pat" {
		t.Fatalf("expected legacy plaintext row, got %#v", before)
	}

	s.SetSecretKey([]byte("post-rollout-key"))
	if err := s.EncryptExistingPATs(context.Background()); err != nil {
		t.Fatalf("EncryptExistingPATs: %v", err)
	}

	var after []DBAzureConnection
	if err := s.gdb.Find(&after).Error; err != nil {
		t.Fatalf("read after: %v", err)
	}
	if !strings.HasPrefix(after[0].PATSecret, encMarker) {
		t.Fatalf("expected enc:v1: prefix, got %q", after[0].PATSecret)
	}

	if err := s.EncryptExistingPATs(context.Background()); err != nil {
		t.Fatalf("idempotent EncryptExistingPATs: %v", err)
	}
	var second []DBAzureConnection
	if err := s.gdb.Find(&second).Error; err != nil {
		t.Fatalf("read second: %v", err)
	}
	if second[0].PATSecret != after[0].PATSecret {
		t.Fatalf("second migration mutated already-encrypted row")
	}
}
