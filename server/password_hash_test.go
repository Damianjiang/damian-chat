package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestPasswordArgon2idHashAndVerify(t *testing.T) {
	hash := HashPassword("StrongPass123")
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if PasswordNeedsRehash(hash) {
		t.Fatal("fresh Argon2id hash should not need rehash")
	}
	if !VerifyPassword("StrongPass123", hash) {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword("StrongPass124", hash) {
		t.Fatal("wrong password accepted")
	}
	if hash2 := HashPassword("StrongPass123"); hash2 == hash {
		t.Fatal("hashes must use independent random salts")
	}
}

func TestPasswordLegacyPBKDF2VerifyAndRehashFlag(t *testing.T) {
	salt := []byte("0123456789abcdef")
	key := pbkdf2SHA256([]byte("LegacyPass123"), salt, pbkdf2Iterations, pbkdf2KeySize)
	legacy := pbkdf2Prefix + "100000$" + base64.StdEncoding.EncodeToString(salt) + "$" + base64.StdEncoding.EncodeToString(key)
	if !VerifyPassword("LegacyPass123", legacy) {
		t.Fatal("legacy PBKDF2 password rejected")
	}
	if VerifyPassword("LegacyPass124", legacy) {
		t.Fatal("wrong legacy password accepted")
	}
	if !PasswordNeedsRehash(legacy) {
		t.Fatal("legacy PBKDF2 hash must be marked for upgrade")
	}
}

func TestPasswordRejectsTamperedArgon2Parameters(t *testing.T) {
	cases := []string{
		"",
		"$argon2id$v=19$m=999999999,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=65536,t=0,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=18$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaA",
		"PBKDF2$broken",
	}
	for _, stored := range cases {
		if VerifyPassword("anything", stored) {
			t.Fatalf("tampered hash accepted: %q", stored)
		}
		if !PasswordNeedsRehash(stored) {
			t.Fatalf("tampered hash should need reset: %q", stored)
		}
	}
}
