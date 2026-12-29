package security

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

const maxBcryptPasswordBytes = 72

// HashPassword hashes a plaintext password with bcrypt after enforcing the 72-byte bcrypt limit.
func HashPassword(password string) (string, error) {
	if len([]byte(password)) > maxBcryptPasswordBytes {
		return "", fmt.Errorf("password exceeds maximum length of %d bytes", maxBcryptPasswordBytes)
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

// VerifyPassword compares a plaintext password against a bcrypt hash.
func VerifyPassword(hash, password string) bool {
	if len([]byte(password)) > maxBcryptPasswordBytes {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
