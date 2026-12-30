package security

import (
	"bytes"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"

	"pizzas-ecos/internal/domain"
)

func TestCryptoService_EncryptDecryptAndHMAC(t *testing.T) {
	// Arrange
	encKey := bytes.Repeat([]byte{0x11}, 32)
	hmacKey := bytes.Repeat([]byte{0x22}, 32)
	svc, err := NewCryptoService(encKey, hmacKey)
	if err != nil {
		t.Fatalf("NewCryptoService() error = %v", err)
	}

	// Act
	cipher1, err := svc.Encrypt("María García")
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	cipher2, err := svc.Encrypt("María García")
	if err != nil {
		t.Fatalf("Encrypt() second error = %v", err)
	}
	plain, err := svc.Decrypt(cipher1)
	if err != nil {
		t.Fatalf("Decrypt() error = %v", err)
	}

	// Assert
	if cipher1 == cipher2 {
		t.Error("Encrypt() must use a random nonce per call")
	}
	if plain != "María García" {
		t.Errorf("Decrypt() = %q, want María García", plain)
	}
	hmac1 := svc.HMACField("María García")
	hmac2 := svc.HMACField("María García")
	if hmac1 != hmac2 {
		t.Error("HMACField() must be deterministic")
	}
}

func TestPassword_HashAndVerify(t *testing.T) {
	// Arrange
	raw := "s3cur3P@ss!"

	// Act
	hash, err := HashPassword(raw)

	// Assert
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if !VerifyPassword(hash, raw) {
		t.Error("VerifyPassword() returned false for valid password")
	}
	if VerifyPassword(hash, "wrong") {
		t.Error("VerifyPassword() returned true for wrong password")
	}
	if _, err := HashPassword(string(bytes.Repeat([]byte{'a'}, 80))); err == nil {
		t.Error("HashPassword() expected error for >72 byte password")
	}
}

func TestJWTManager_GenerateParseAndRejectAlgNone(t *testing.T) {
	// Arrange
	mgr, err := NewJWTManager([]byte("my-very-strong-test-secret-key-32b"), "pizzas-ecos", time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager() error = %v", err)
	}

	// Act
	tok, err := mgr.Generate(domain.User{ID: 7, Username: "admin", Rol: "admin"})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	claims, err := mgr.Parse(tok)

	// Assert
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if claims.UserID != 7 || claims.Username != "admin" || claims.Rol != "admin" {
		t.Errorf("unexpected claims: %+v", claims)
	}

	// Algorithm confusion ("none") must be rejected.
	unsigned := jwt.NewWithClaims(jwt.SigningMethodNone, domain.TokenClaims{Username: "admin", Rol: "admin"})
	noneTok, _ := unsigned.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := mgr.Parse(noneTok); err == nil {
		t.Error("Parse() accepted alg=none token")
	}
}
