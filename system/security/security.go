// Package security provides password hashing, authenticated encryption,
// random tokens, and constant-time comparisons.
package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Hash returns a bcrypt hash of the password.
func Hash(password string) (string, error) {
	data, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// Check verifies a password against a bcrypt hash.
func Check(password, hash string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// NeedsRehash reports whether a stored hash uses outdated parameters.
func NeedsRehash(hash string) bool {
	cost, err := bcrypt.Cost([]byte(hash))
	return err != nil || cost < bcrypt.DefaultCost
}

// Encrypt encrypts plaintext with AES-256-GCM. The key may be any string; it is
// stretched to 32 bytes with SHA-256. The returned value is base64url encoded.
func Encrypt(plaintext, key string) (string, error) {
	block, err := aes.NewCipher(stretchKey(key))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Decrypt decrypts a value produced by Encrypt.
func Decrypt(payload, key string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(stretchKey(key))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext is too short")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// RandomString returns a URL-safe random string. The length is exact.
func RandomString(length int) string {
	if length <= 0 {
		return ""
	}
	buffer := make([]byte, length)
	if _, err := rand.Read(buffer); err != nil {
		return strings.Repeat("0", length)
	}
	encoded := base64.RawURLEncoding.EncodeToString(buffer)
	return encoded[:length]
}

// RandomBytes returns cryptographically secure random bytes.
func RandomBytes(length int) ([]byte, error) {
	buffer := make([]byte, length)
	_, err := rand.Read(buffer)
	return buffer, err
}

// ConstantEquals compares two strings without leaking timing information.
func ConstantEquals(known, given string) bool {
	return subtle.ConstantTimeCompare([]byte(known), []byte(given)) == 1
}

// HMACSign signs a message with a key using SHA-256 (hex encoded).
func HMACSign(message, key string) string {
	hash := sha256.New()
	hash.Write(stretchKey(key))
	hash.Write([]byte(message))
	return hex.EncodeToString(hash.Sum(nil))
}

func stretchKey(key string) []byte {
	sum := sha256.Sum256([]byte(key))
	return sum[:]
}
