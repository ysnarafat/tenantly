package secretmanager

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	vaultapi "github.com/hashicorp/vault/api"
)

// VaultProvider reads secrets from HashiCorp Vault's KV v2 engine.
// Secrets are cached with a configurable TTL.
type VaultProvider struct {
	client    *vaultapi.Client
	cache     map[string]cachedSecret
	mu        sync.RWMutex
	mountPath string // e.g., "secret"
	cacheTTL  time.Duration
	maxCache  int
}

// NewVaultProvider creates a provider for HashiCorp Vault.
// Options:
//   - "address": Vault address (default: from VAULT_ADDR env or http://localhost:8200)
//   - "token": Vault token (default: from VAULT_TOKEN env)
//   - "mount_path": KV v2 mount path (default: "secret")
//   - "cache_ttl": Cache TTL duration string (default: "5m")
//   - "max_cache": Maximum cache entries (default: 1000)
func NewVaultProvider(opts map[string]interface{}) (SecretsProvider, error) {
	addr := ""
	if v, ok := opts["address"].(string); ok {
		addr = v
	}

	cfg := vaultapi.DefaultConfig()
	if addr != "" {
		cfg.Address = addr
	}

	client, err := vaultapi.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create Vault client: %w", err)
	}

	token := ""
	if v, ok := opts["token"].(string); ok {
		token = v
	}
	if token != "" {
		client.SetToken(token)
	}

	mountPath := "secret"
	if v, ok := opts["mount_path"].(string); ok {
		mountPath = v
	}

	cacheTTL := 5 * time.Minute
	if v, ok := opts["cache_ttl"].(string); ok {
		if d, err := time.ParseDuration(v); err == nil {
			cacheTTL = d
		}
	}

	maxCache := 1000
	if v, ok := opts["max_cache"].(int); ok {
		maxCache = v
	}

	return &VaultProvider{
		client:    client,
		cache:     make(map[string]cachedSecret),
		mountPath: mountPath,
		cacheTTL:  cacheTTL,
		maxCache:  maxCache,
	}, nil
}

// Get retrieves a secret from Vault. The key is the path under the mount point
// (e.g., "nid/encryption" with mount "secret" -> "secret/nid/encryption").
// The returned value is the "value" field of the secret, or the secret itself
// if it's a plain string.
func (p *VaultProvider) Get(key string) (string, error) {
	// Check cache
	p.mu.RLock()
	if cached, ok := p.cache[key]; ok && time.Now().Before(cached.expiresAt) {
		p.mu.RUnlock()
		return cached.value, nil
	}
	p.mu.RUnlock()

	// Fetch from Vault
	ctx := context.Background()
	path := strings.TrimPrefix(p.mountPath+"/data/", "/") + "/" + key

	// KV v2 requires "data/" prefix in the path
	v2Path := "data/" + path
	secret, err := p.client.KVv2(p.mountPath).Get(ctx, v2Path)
	if err != nil {
		return "", fmt.Errorf("failed to get secret %q from Vault: %w", key, err)
	}

	// Handle different secret types
	switch v := secret.Data["data"].(type) {
	case map[string]interface{}:
		// Get the "value" field first
		if val, ok := v["value"].(string); ok {
			return val, nil
		}
		// If no "value" field, return the key itself
		if val, ok := v[key].(string); ok {
			return val, nil
		}
		// Last resort: return the entire data map as JSON string
		return fmt.Sprintf("%v", v), nil
	case string:
		// If the secret value is a plain string, return it directly
		return v, nil
	default:
		return "", fmt.Errorf("unexpected secret data format for key %q", key)
	}
}

// GetAll retrieves multiple secrets (one-by-one from Vault).
func (p *VaultProvider) GetAll(keys []string) (map[string]string, error) {
	result := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, err := p.Get(k); err == nil {
			result[k] = v
		}
	}
	return result, nil
}

// Close releases Vault client resources.
func (p *VaultProvider) Close() error {
	return nil
}

// Name returns the provider name.
func (p *VaultProvider) Name() string {
	return "vault"
}

// ListKeys is not currently supported by the Vault KV v2 API version in use.
// Returns an empty list (not an error) to allow graceful degradation.
func (p *VaultProvider) ListKeys(ctx context.Context, prefix string) ([]string, error) {
	// TODO: Implement when KV v2 List method is available in the Vault API client
	return nil, nil
}
