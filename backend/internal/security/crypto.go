package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
)

// CryptoService provides AES-256-GCM encryption and HMAC-SHA256 deterministic indexing.
type CryptoService struct {
	encryptionKey []byte
	hmacKey       []byte
}

// NewCryptoService constructs a CryptoService after validating 32-byte key lengths.
func NewCryptoService(encryptionKey, hmacKey []byte) (*CryptoService, error) {
	if len(encryptionKey) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes, got %d", len(encryptionKey))
	}
	if len(hmacKey) != 32 {
		return nil, fmt.Errorf("hmac key must be 32 bytes, got %d", len(hmacKey))
	}

	encCopy := append([]byte(nil), encryptionKey...)
	hmacCopy := append([]byte(nil), hmacKey...)

	return &CryptoService{
		encryptionKey: encCopy,
		hmacKey:       hmacCopy,
	}, nil
}

// Encrypt encrypts plaintext with AES-256-GCM using a random nonce and returns base64(nonce||ciphertext||tag).
func (c *CryptoService) Encrypt(plaintext string) (string, error) {
	block, err := aes.NewCipher(c.encryptionKey)
	if err != nil {
		return "", fmt.Errorf("creating cipher: %w", err)
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("creating GCM: %w", err)
	}

	nonce := make([]byte, aesGCM.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generating nonce: %w", err)
	}

	ciphertext := aesGCM.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt decrypts a base64 AES-256-GCM ciphertext produced by Encrypt.
func (c *CryptoService) Decrypt(encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("invalid base64: %w", err)
	}

	block, err := aes.NewCipher(c.encryptionKey)
	if err != nil {
		return "", fmt.Errorf("creating cipher: %w", err)
	}

	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("creating GCM: %w", err)
	}

	nonceSize := aesGCM.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertext := data[:nonceSize], data[nonceSize:]
	plaintext, err := aesGCM.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypting ciphertext: %w", err)
	}

	return string(plaintext), nil
}

// HMACField computes the hex-encoded HMAC-SHA256 for exact-match indexing on encrypted columns.
func (c *CryptoService) HMACField(value string) string {
	mac := hmac.New(sha256.New, c.hmacKey)
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}
