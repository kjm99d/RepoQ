package api

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	encMarker     = "enc:v1:"
	secretKeyEnv  = "REPOQ_SECRET_KEY"
	secretKeyFile = ".repoq.key"
)

// EncryptString encrypts plain with AES-GCM using the supplied key (any
// length is hashed to 32 bytes). The output is "enc:v1:<base64(nonce||ct)>".
// Empty input returns "" so the migration stays a no-op for blank PATs.
func EncryptString(plain string, key []byte) (string, error) {
	if plain == "" {
		return "", nil
	}
	if strings.HasPrefix(plain, encMarker) {
		return plain, nil
	}
	if len(key) == 0 {
		return "", errors.New("encryption key is empty")
	}
	derived := deriveKey(key)
	block, err := aes.NewCipher(derived[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce, []byte(plain), nil)
	out := append(nonce, ct...)
	return encMarker + base64.StdEncoding.EncodeToString(out), nil
}

// DecryptString reverses EncryptString. If the input lacks the enc:v1: marker
// the value is returned unchanged so legacy plaintext rows still round-trip
// before the migration runs.
func DecryptString(value string, key []byte) (string, error) {
	if value == "" {
		return "", nil
	}
	if !strings.HasPrefix(value, encMarker) {
		return value, nil
	}
	if len(key) == 0 {
		return "", errors.New("encryption key is empty")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, encMarker))
	if err != nil {
		return "", fmt.Errorf("decode encrypted value: %w", err)
	}
	derived := deriveKey(key)
	block, err := aes.NewCipher(derived[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce := raw[:gcm.NonceSize()]
	ct := raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt: %w", err)
	}
	return string(plain), nil
}

func deriveKey(key []byte) [32]byte {
	return sha256.Sum256(key)
}

// LoadOrCreateSecretKey returns the encryption key, preferring the
// REPOQ_SECRET_KEY environment variable. Otherwise it reads (or creates) a
// 32-byte random key at .repoq.key with 0600 permissions.
func LoadOrCreateSecretKey() ([]byte, error) {
	if v := strings.TrimSpace(os.Getenv(secretKeyEnv)); v != "" {
		return []byte(v), nil
	}
	if data, err := os.ReadFile(secretKeyFile); err == nil {
		trimmed := strings.TrimSpace(string(data))
		if trimmed != "" {
			return []byte(trimmed), nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var raw [32]byte
	if _, err := io.ReadFull(rand.Reader, raw[:]); err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(raw[:])
	if err := os.WriteFile(secretKeyFile, []byte(encoded), 0o600); err != nil {
		return nil, err
	}
	return []byte(encoded), nil
}
