package config

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	appcrypto "github.com/ysnarafat/tenantly/internal/crypto"
	"github.com/ysnarafat/tenantly/internal/secretmanager"

	"github.com/joho/godotenv"
)

// loadEnv attempts to load environment variables from .env files
func loadEnv() error {
	envFiles := []string{
		".env",          // Current directory
		"../../../.env", // Project root
		"../../.env",    // One level up
		filepath.Join(os.Getenv("HOME"), ".tenantly.env"), // Home directory
	}

	var loaded bool
	var lastErr error
	for _, file := range envFiles {
		if err := godotenv.Load(file); err == nil {
			loaded = true
			fmt.Printf("Loaded environment from: %s\n", file)
			break
		} else {
			lastErr = err
		}
	}

	if !loaded && os.Getenv("ENVIRONMENT") != "production" {
		fmt.Println("Warning: .env file not found, using default values")
		return lastErr
	}
	return nil
}

type Config struct {
	DatabaseURL    string
	JWTSecret      string
	JWTExpiration  time.Duration
	SMSProvider    SMSConfig
	EmailProvider  EmailConfig
	Environment    string
	AllowedOrigins []string
	TrustedProxies []string
	CookieDomain   string
	CookieSecure   bool
	NIDProtector   *appcrypto.NIDProtector
	// PublicAppURL is the externally-reachable base URL (e.g.
	// https://app.example.com) used to build links embedded in SMS/email —
	// currently the "download your receipt" link. It must be reachable by
	// the recipient's phone, not just internal services.
	PublicAppURL     string
	InvitationAppURL string
}

type SMSConfig struct {
	Provider string
	APIKey   string
	APIUrl   string
}

type EmailConfig struct {
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	FromEmail    string
}

func Load() (*Config, error) {
	if err := loadEnv(); err != nil && os.Getenv("ENVIRONMENT") != "production" {
		fmt.Printf("Warning: Error loading .env file: %v\n", err)
	}

	// Load and validate JWT secret
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		env := os.Getenv("ENVIRONMENT")
		if env == "production" {
			return nil, fmt.Errorf("CRITICAL: JWT_SECRET environment variable must be set in production")
		}
		// Development: generate secure random value
		fmt.Println("⚠️  WARNING: JWT_SECRET not set. Generating cryptographically secure random value for development.")
		jwtSecret = generateSecureRandom(32)
		fmt.Printf("Generated JWT_SECRET: %s\n", jwtSecret)
	}

	// Validate JWT secret strength
	if len(jwtSecret) < 32 {
		return nil, fmt.Errorf("CRITICAL: JWT_SECRET must be at least 32 characters (current: %d). Use 'openssl rand -base64 32' to generate", len(jwtSecret))
	}

	jwtExpiration, _ := time.ParseDuration(getEnv("JWT_EXPIRATION", "8h"))
	smtpPort, _ := strconv.Atoi(getEnv("SMTP_PORT", "587"))
	environment := getEnv("ENVIRONMENT", "development")
	if environment == "production" {
		invitationURL, err := url.Parse(os.Getenv("INVITATION_APP_URL"))
		if err != nil || invitationURL.Scheme != "https" || invitationURL.Hostname() == "" ||
			strings.EqualFold(invitationURL.Hostname(), "localhost") || invitationURL.User != nil {
			return nil, fmt.Errorf("CRITICAL: INVITATION_APP_URL must be a public HTTPS customer portal URL in production")
		}
	}

	// Load and validate database URL — same no-insecure-default-in-prod pattern as JWT_SECRET.
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		if environment == "production" {
			return nil, fmt.Errorf("CRITICAL: DATABASE_URL environment variable must be set in production")
		}
		fmt.Println("⚠️  WARNING: DATABASE_URL not set. Using local development default.")
		databaseURL = "postgres://postgres:password@localhost:5432/tenantly?sslmode=disable"
	}

	// CORS allowed origins — required in production (no wildcard fallback), a
	// sane localhost default in development.
	var allowedOrigins []string
	if raw := os.Getenv("CORS_ALLOWED_ORIGINS"); raw != "" {
		for _, origin := range strings.Split(raw, ",") {
			if o := strings.TrimSpace(origin); o != "" {
				allowedOrigins = append(allowedOrigins, o)
			}
		}
	}
	if len(allowedOrigins) == 0 {
		if environment == "production" {
			return nil, fmt.Errorf("CRITICAL: CORS_ALLOWED_ORIGINS environment variable must be set in production")
		}
		fmt.Println("⚠️  WARNING: CORS_ALLOWED_ORIGINS not set. Defaulting to localhost frontends for development.")
		allowedOrigins = []string{"http://localhost:4200", "http://localhost:4300"}
	}

	// Trusted proxies for Gin's ClientIP() resolution
	var trustedProxies []string
	if raw := os.Getenv("TRUSTED_PROXIES"); raw != "" {
		for _, proxy := range strings.Split(raw, ",") {
			if p := strings.TrimSpace(proxy); p != "" {
				trustedProxies = append(trustedProxies, p)
			}
		}
	}

	cookieSecure := environment == "production"
	if raw := os.Getenv("COOKIE_SECURE"); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			cookieSecure = parsed
		}
	}

	// Initialize secret manager and NID protector
	secretProvider, nidProtector, err := initSecretManager(environment)
	if err != nil {
		return nil, err
	}
	_ = secretProvider // held by config for potential future use; Close() on shutdown

	config := &Config{
		DatabaseURL:   databaseURL,
		JWTSecret:     jwtSecret,
		JWTExpiration: jwtExpiration,
		SMSProvider: SMSConfig{
			Provider: getEnv("SMS_PROVIDER", "ssl_wireless"),
			APIKey:   getEnv("SMS_API_KEY", ""),
			APIUrl:   getEnv("SMS_API_URL", ""),
		},
		EmailProvider: EmailConfig{
			SMTPHost:     getEnv("SMTP_HOST", "smtp.gmail.com"),
			SMTPPort:     smtpPort,
			SMTPUsername: getEnv("SMTP_USERNAME", ""),
			SMTPPassword: getEnv("SMTP_PASSWORD", ""),
			FromEmail:    getEnv("FROM_EMAIL", "noreply@tenantly.com"),
		},
		Environment:      environment,
		AllowedOrigins:   allowedOrigins,
		TrustedProxies:   trustedProxies,
		CookieDomain:     getEnv("COOKIE_DOMAIN", ""),
		CookieSecure:     cookieSecure,
		NIDProtector:     nidProtector,
		PublicAppURL:     strings.TrimRight(getEnv("PUBLIC_APP_URL", "http://localhost:8080"), "/"),
		InvitationAppURL: strings.TrimRight(getEnv("INVITATION_APP_URL", "http://localhost:4200"), "/"),
	}
	return config, nil
}

// initSecretManager constructs the secret provider and NID protector.
func initSecretManager(environment string) (secretmanager.SecretsProvider, *appcrypto.NIDProtector, error) {
	providerName := getEnv("SECRET_PROVIDER", "env")

	var opts map[string]interface{}
	switch providerName {
	case "aws-secretsmanager":
		opts = map[string]interface{}{
			"region":    getEnv("AWS_REGION", "us-east-1"),
			"prefix":    getEnv("SECRET_PREFIX", "tenantly/"),
			"cache_ttl": getEnv("SECRET_CACHE_TTL", "5m"),
		}
	case "vault":
		opts = map[string]interface{}{
			"address":    getEnv("VAULT_ADDR", "http://localhost:8200"),
			"token":      getEnv("VAULT_TOKEN", ""),
			"mount_path": getEnv("VAULT_MOUNT_PATH", "secret"),
			"cache_ttl":  getEnv("SECRET_CACHE_TTL", "5m"),
		}
	}

	cfg := secretmanager.Config{
		Provider: providerName,
		Options:  opts,
	}

	provider, err := secretmanager.NewProvider(cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to initialize secret provider %q: %w", providerName, err)
	}

	fmt.Printf("Secret manager initialized: %s\n", provider.Name())

	// Load encryption keys from the provider
	nidKey, nidPepper, err := loadNIDSecrets(provider, environment)
	if err != nil {
		_ = provider.Close()
		return nil, nil, err
	}

	nidProtector, err := appcrypto.NewNIDProtector(nidKey, nidPepper)
	if err != nil {
		_ = provider.Close()
		return nil, nil, fmt.Errorf("CRITICAL: failed to initialize NID protector: %w", err)
	}

	return provider, nidProtector, nil
}

// loadNIDSecrets resolves the AES-256 key and HMAC pepper from the secret provider.
// In production both must be available. In development, missing values are derived
// from fixed dev material so ciphertext remains decryptable across restarts.
func loadNIDSecrets(provider secretmanager.SecretsProvider, environment string) (key, pepper []byte, err error) {
	rawKey, _ := provider.Get("NID_ENCRYPTION_KEY")
	rawPepper, _ := provider.Get("NID_HASH_PEPPER")

	if rawKey == "" || rawPepper == "" {
		if environment == "production" {
			return nil, nil, fmt.Errorf("CRITICAL: NID_ENCRYPTION_KEY and NID_HASH_PEPPER must be available via secret provider in production")
		}
		fmt.Println("⚠️  WARNING: NID_ENCRYPTION_KEY/NID_HASH_PEPPER not found. Deriving stable development keys (NOT for production).")
	}

	if rawKey != "" {
		decoded, decErr := base64.StdEncoding.DecodeString(rawKey)
		if decErr != nil {
			return nil, nil, fmt.Errorf("CRITICAL: NID_ENCRYPTION_KEY must be base64-encoded: %w", decErr)
		}
		if len(decoded) != 32 {
			return nil, nil, fmt.Errorf("CRITICAL: NID_ENCRYPTION_KEY must decode to 32 bytes (got %d). Use 'openssl rand -base64 32'", len(decoded))
		}
		key = decoded
	}

	if rawKey == "" {
		devKey := sha256.Sum256([]byte("tenantly-dev-nid-encryption-key"))
		key = devKey[:]
	}

	if rawPepper != "" {
		pepper = []byte(rawPepper)
	}

	if rawPepper == "" {
		pepper = []byte("tenantly-dev-nid-hash-pepper")
	}

	return key, pepper, nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	if os.Getenv("ENVIRONMENT") != "production" {
		fmt.Printf("Config: using default value for %s\n", key)
	}

	return defaultValue
}

// generateSecureRandom creates a cryptographically secure random string
func generateSecureRandom(length int) string {
	b := make([]byte, length)
	_, err := rand.Read(b)
	if err != nil {
		panic(fmt.Sprintf("failed to generate random bytes: %v", err))
	}
	return base64.StdEncoding.EncodeToString(b)
}
