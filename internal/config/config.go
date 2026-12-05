package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"muse-multi-web/internal/crypto"
)

// Config holds validated runtime configuration loaded from OS environment and optional .env file.
type Config struct {
	Port                int
	AppEnv              string
	DataDir             string
	AdminUsername       string
	AdminPasswordHash   string
	VaultEncryptionKey  string
	SessionSecret       string
	SyncIntervalSeconds int
	CookieSecure        bool
}

// Load reads optional .env (without overwriting existing OS env vars) and validates required settings.
func Load(envPath string) (*Config, error) {
	if envPath != "" {
		if err := loadDotEnv(envPath); err != nil {
			return nil, err
		}
	}

	appEnv := getEnvDefault("APP_ENV", "production")
	port := getEnvInt("APP_PORT", 0)
	if port == 0 {
		port = getEnvInt("PORT", 8080)
	}
	if port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid APP_PORT: %d", port)
	}

	dataDir := getEnvDefault("DATA_DIR", "./data")
	if dataDir == "" {
		dataDir = "./data"
	}

	adminUser := getEnvDefault("ADMIN_USERNAME", "admin")
	if adminUser == "" {
		return nil, errors.New("ADMIN_USERNAME must not be empty")
	}

	rawAdminHash := cleanEnv("ADMIN_PASSWORD_HASH")
	if rawAdminHash == "" {
		rawAdminHash = cleanEnv("ADMIN_PASSWORD_HASH_B64")
	}
	adminHash := crypto.NormalizePasswordHash(rawAdminHash)
	vaultKey := cleanEnv("VAULT_ENCRYPTION_KEY")
	sessionSecret := cleanEnv("SESSION_SECRET")

	if isMissingOrPlaceholder(adminHash) {
		return nil, errors.New("ADMIN_PASSWORD_HASH (or ADMIN_PASSWORD_HASH_B64) is missing or placeholder; generate one with -hash-password-b64")
	}
	if !strings.HasPrefix(adminHash, "$argon2id$") {
		return nil, errors.New("ADMIN_PASSWORD_HASH is malformed (if using Docker Compose/Coolify, enable 'Is Literal?' or use Base64 via -hash-password-b64)")
	}
	if isMissingOrPlaceholder(vaultKey) || len(vaultKey) < 32 {
		return nil, errors.New("VAULT_ENCRYPTION_KEY is missing or shorter than 32 characters")
	}
	if isMissingOrPlaceholder(sessionSecret) || len(sessionSecret) < 32 {
		return nil, errors.New("SESSION_SECRET is missing or shorter than 32 characters")
	}

	syncInterval := getEnvInt("SYNC_INTERVAL_SECONDS", 300)
	if syncInterval < 60 {
		syncInterval = 60
	}
	if syncInterval > 3600 {
		syncInterval = 3600
	}

	cookieSecure := appEnv == "production"
	if rawSecure := cleanEnv("COOKIE_SECURE"); rawSecure != "" {
		parsed, err := strconv.ParseBool(rawSecure)
		if err != nil {
			return nil, fmt.Errorf("invalid COOKIE_SECURE value: %w", err)
		}
		cookieSecure = parsed
	}

	return &Config{
		Port:                port,
		AppEnv:              appEnv,
		DataDir:             dataDir,
		AdminUsername:       adminUser,
		AdminPasswordHash:   adminHash,
		VaultEncryptionKey:  vaultKey,
		SessionSecret:       sessionSecret,
		SyncIntervalSeconds: syncInterval,
		CookieSecure:        cookieSecure,
	}, nil
}

func isMissingOrPlaceholder(val string) bool {
	if val == "" {
		return true
	}
	upper := strings.ToUpper(val)
	return strings.HasPrefix(upper, "CHANGE_ME")
}

func cleanEnv(key string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
		val = strings.TrimSpace(val[1 : len(val)-1])
	}
	return val
}

func getEnvDefault(key, fallback string) string {
	if v := cleanEnv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	raw := cleanEnv(key)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
	return scanner.Err()
}
