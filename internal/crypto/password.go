package crypto

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory  uint32 = 64 * 1024
	argonTime    uint32 = 3
	argonThreads uint8  = 2
	argonKeyLen  uint32 = 32
	saltLen             = 16
)

// HashPassword hashes a plaintext password with Argon2id and a 16-byte CSPRNG salt.
func HashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", errors.New("password must be at least 8 characters")
	}
	salt := make([]byte, saltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", fmt.Errorf("salt generation: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	saltB64 := base64.RawStdEncoding.EncodeToString(salt)
	hashB64 := base64.RawStdEncoding.EncodeToString(hash)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads, saltB64, hashB64), nil
}

// NormalizePasswordHash decodes a Base64-encoded Argon2id PHC string if needed
// (prevents Docker Compose `$` variable interpolation issues).
func NormalizePasswordHash(encoded string) string {
	trimmed := strings.TrimSpace(encoded)
	if strings.HasPrefix(trimmed, "$argon2id$") || trimmed == "" {
		return trimmed
	}
	for _, dec := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding} {
		if raw, err := dec.DecodeString(trimmed); err == nil {
			decoded := strings.TrimSpace(string(raw))
			if strings.HasPrefix(decoded, "$argon2id$") {
				return decoded
			}
		}
	}
	return trimmed
}

// VerifyPassword verifies a plaintext password against a PHC-formatted (or Base64-wrapped) Argon2id hash in constant time.
func VerifyPassword(password, encodedHash string) (bool, error) {
	normalized := NormalizePasswordHash(encodedHash)
	parts := strings.Split(normalized, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("unsupported or malformed password hash format")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("unsupported argon2 version")
	}

	var memory, iterations uint32
	var threads uint8
	paramParts := strings.Split(parts[3], ",")
	if len(paramParts) != 3 {
		return false, errors.New("invalid argon2 parameters")
	}
	for _, p := range paramParts {
		kv := strings.SplitN(p, "=", 2)
		if len(kv) != 2 {
			return false, errors.New("invalid argon2 parameter pair")
		}
		val, err := strconv.ParseUint(kv[1], 10, 32)
		if err != nil {
			return false, errors.New("invalid argon2 parameter number")
		}
		switch kv[0] {
		case "m":
			memory = uint32(val)
		case "t":
			iterations = uint32(val)
		case "p":
			threads = uint8(val)
		}
	}
	if memory == 0 || iterations == 0 || threads == 0 {
		return false, errors.New("zero argon2 parameter")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("decode salt: %w", err)
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expectedHash) == 0 {
		return false, errors.New("decode hash failed")
	}

	computed := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(expectedHash)))
	match := subtle.ConstantTimeCompare(computed, expectedHash) == 1
	return match, nil
}
