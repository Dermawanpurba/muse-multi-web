package crypto

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestVaultEncryptDecryptRoundtrip(t *testing.T) {
	key := strings.Repeat("a1", 32) // 64 hex chars
	vault, err := NewVault(key)
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	secret := `[{"name":"__Secure-next-auth.session-token","value":"super_secret_token_123"}]`
	c1, err := vault.Encrypt(secret)
	if err != nil {
		t.Fatalf("Encrypt 1 failed: %v", err)
	}
	c2, err := vault.Encrypt(secret)
	if err != nil {
		t.Fatalf("Encrypt 2 failed: %v", err)
	}
	if c1 == c2 {
		t.Fatal("expected distinct ciphertexts due to random nonce")
	}

	got, err := vault.Decrypt(c1)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if got != secret {
		t.Fatalf("plaintext mismatch: got %q want %q", got, secret)
	}

	otherVault, err := NewVault(strings.Repeat("b2", 32))
	if err != nil {
		t.Fatalf("NewVault other failed: %v", err)
	}
	if _, err := otherVault.Decrypt(c1); err == nil {
		t.Fatal("expected error decrypting with wrong key")
	}

	tampered := c1[:len(c1)-2] + "XX"
	if _, err := vault.Decrypt(tampered); err == nil {
		t.Fatal("expected error decrypting tampered ciphertext")
	}
}

func TestArgon2PasswordHashAndVerify(t *testing.T) {
	hash1, err := HashPassword("MuseVault#2026")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	hash2, err := HashPassword("MuseVault#2026")
	if err != nil {
		t.Fatalf("HashPassword 2 failed: %v", err)
	}
	if hash1 == hash2 {
		t.Fatal("expected unique salt per hash")
	}

	ok, err := VerifyPassword("MuseVault#2026", hash1)
	if err != nil || !ok {
		t.Fatalf("expected valid password to pass, ok=%v err=%v", ok, err)
	}

	b64Hash := base64.StdEncoding.EncodeToString([]byte(hash1))
	okB64, err := VerifyPassword("MuseVault#2026", b64Hash)
	if err != nil || !okB64 {
		t.Fatalf("expected base64-wrapped Argon2id hash to pass, ok=%v err=%v", okB64, err)
	}

	okWrong, err := VerifyPassword("WrongPassword", hash1)
	if err != nil {
		t.Fatalf("unexpected error on wrong password: %v", err)
	}
	if okWrong {
		t.Fatal("expected wrong password to fail")
	}

	if _, err := VerifyPassword("MuseVault#2026", "$bcrypt$invalid"); err == nil {
		t.Fatal("expected error on malformed hash")
	}
}
