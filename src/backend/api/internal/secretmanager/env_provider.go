// Package secretmanager provides secret loading from environment variables.
package secretmanager

import (
	"fmt"
	"os"
	"sync"
)

// EnvProvider reads secrets from process environment variables (including
// .env files loaded via godotenv). It is a no-op for Close().
type EnvProvider struct {
	mu        sync.RWMutex
	overrides map[string]string // for testing / forced values
}

// NewEnvProvider creates an EnvProvider. Options are ignored.
func NewEnvProvider(_ map[string]interface{}) (SecretsProvider, error) {
	return &EnvProvider{
		overrides: make(map[string]string),
	}, nil
}

// Get retrieves a secret from the environment. Keys are looked up directly
// (e.g., "NID_ENCRYPTION_KEY"). An optional prefix can be prepended by
// the caller if desired.
func (p *EnvProvider) Get(key string) (string, error) {
	p.mu.RLock()
	if v, ok := p.overrides[key]; ok {
		p.mu.RUnlock()
		return v, nil
	}
	p.mu.RUnlock()

	if v := os.Getenv(key); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("secret %q not found in environment", key)
}

// GetAll retrieves multiple secrets. Missing keys are omitted from the result.
func (p *EnvProvider) GetAll(keys []string) (map[string]string, error) {
	result := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, err := p.Get(k); err == nil {
			result[k] = v
		}
	}
	return result, nil
}

// Close is a no-op for EnvProvider (implements SecretsProvider).
func (p *EnvProvider) Close() error {
	return nil
}

// Name returns the provider name.
func (p *EnvProvider) Name() string {
	return "env"
}

// SetOverride allows tests to inject a value without modifying the environment.
func (p *EnvProvider) SetOverride(key, value string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.overrides[key] = value
}
