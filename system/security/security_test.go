package security

import (
	"strings"
	"testing"
)

func TestRandomStringLengthAndUniqueness(t *testing.T) {
	first := RandomString(32)
	second := RandomString(32)
	if len(first) != 32 {
		t.Fatalf("expected length 32, got %d", len(first))
	}
	if first == second {
		t.Fatal("expected two different random strings")
	}
	if strings.ContainsAny(first, "+/=") {
		t.Fatal("expected URL-safe characters")
	}
}

func TestEncryptRoundTrip(t *testing.T) {
	key := "base64:MTIzNDU2Nzg5MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTI="
	encrypted, err := Encrypt("hello", key)
	if err != nil {
		t.Fatal(err)
	}
	if encrypted == "hello" {
		t.Fatal("expected ciphertext")
	}
	decrypted, err := Decrypt(encrypted, key)
	if err != nil {
		t.Fatal(err)
	}
	if decrypted != "hello" {
		t.Fatalf("expected hello, got %q", decrypted)
	}
}

func TestHMACAndConstantEquals(t *testing.T) {
	signature := HMACSign("payload", "secret")
	if signature != HMACSign("payload", "secret") {
		t.Fatal("signatures should be deterministic")
	}
	if signature == HMACSign("payload", "other") {
		t.Fatal("different keys should produce different signatures")
	}
	if !ConstantEquals(signature, signature) {
		t.Fatal("ConstantEquals should match equal strings")
	}
}
