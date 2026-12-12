// Package secretmanager provides an abstraction for loading secrets from different
// backends (environment variables, AWS Secrets Manager, HashiCorp Vault, etc.).
// The provider is selected at startup via configuration; application code depends
// only on the SecretsProvider interface.
package secretmanager

import "time"

// cachedSecret holds a cached secret value with its expiration time.
// Shared by both AWS and Vault providers.
type cachedSecret struct {
	value     string
	expiresAt time.Time
}

// SecretsProvider defines the contract for fetching secret values.
// Implementations are stateless and safe for concurrent use.
type SecretsProvider interface {
	// Get returns the secret value for the given key, or an error if not found.
	// The key format is provider-specific (e.g., "NID_ENCRYPTION_KEY" for env,
	// "secret/nid/encryption_key" for Vault, "tenantly/nid/encryption_key" for AWS).
	Get(key string) (string, error)

	// GetAll retrieves multiple secrets in a single call where possible
	// (e.g., batch fetch from AWS Secrets Manager). Fallback to individual
	// Get calls if the provider doesn't support batch.
	GetAll(keys []string) (map[string]string, error)

	// Close releases any resources (connections, sessions, etc.).
	Close() error

	// Name returns a human-readable identifier for logging/debugging.
	Name() string
}

// Config holds provider-agnostic configuration. Provider-specific config is
// passed via Options map during construction.
type Config struct {
	Provider string                 // "env" | "aws-secretsmanager" | "vault"
	Options  map[string]interface{} // provider-specific options
}

// NewProvider constructs a SecretsProvider from Config. Unknown provider
// returns an error.
func NewProvider(cfg Config) (SecretsProvider, error) {
	switch cfg.Provider {
	case "env", "":
		return NewEnvProvider(cfg.Options)
	case "aws-secretsmanager":
		return NewAWSSecretsManagerProvider(cfg.Options)
	case "vault":
		return NewVaultProvider(cfg.Options)
	default:
		return nil, ErrUnknownProvider(cfg.Provider)
	}
}

// ErrUnknownProvider signals an unsupported provider name.
type ErrUnknownProvider string

func (e ErrUnknownProvider) Error() string {
	return "secretmanager: unknown provider " + string(e)
}
