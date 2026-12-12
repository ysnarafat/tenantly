// Package secretmanager provides secret loading from AWS Secrets Manager.
package secretmanager

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
)

// AWSSecretsManagerProvider reads secrets from AWS Secrets Manager.
// Secrets are cached with a configurable TTL to reduce API calls.
type AWSSecretsManagerProvider struct {
	client   *secretsmanager.Client
	cache    map[string]cachedSecret
	mu       sync.RWMutex
	prefix   string
	cacheTTL time.Duration
	maxCache int
}

// NewAWSSecretsManagerProvider creates a provider for AWS Secrets Manager.
// Options:
//   - "region": AWS region (default: from AWS SDK default chain)
//   - "prefix": Secret name prefix (e.g., "tenantly/" -> "tenantly/NID_ENCRYPTION_KEY")
//   - "cache_ttl": Cache TTL duration string (default: "5m")
//   - "max_cache": Maximum cache entries (default: 1000)
func NewAWSSecretsManagerProvider(opts map[string]interface{}) (SecretsProvider, error) {
	region := ""
	if v, ok := opts["region"].(string); ok && v != "" {
		region = v
	}

	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion(region),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	prefix := "tenantly/"
	if v, ok := opts["prefix"].(string); ok {
		prefix = v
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

	return &AWSSecretsManagerProvider{
		client:   secretsmanager.NewFromConfig(cfg),
		cache:    make(map[string]cachedSecret),
		prefix:   prefix,
		cacheTTL: cacheTTL,
		maxCache: maxCache,
	}, nil
}

// Get retrieves a secret. The key is the secret name suffix; the provider
// prepends the configured prefix. For example, with prefix="tenantly/",
// key="NID_ENCRYPTION_KEY" fetches "tenantly/NID_ENCRYPTION_KEY".
func (p *AWSSecretsManagerProvider) Get(key string) (string, error) {
	// Check cache first
	p.mu.RLock()
	if cached, ok := p.cache[key]; ok && time.Now().Before(cached.expiresAt) {
		p.mu.RUnlock()
		return cached.value, nil
	}
	p.mu.RUnlock()

	// Fetch from AWS
	secretName := p.prefix + key
	ctx := context.Background()

	// First try to get the secret value directly (for plain string secrets)
	out, err := p.client.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{
		SecretId: aws.String(secretName),
	})
	if err != nil {
		return "", fmt.Errorf("failed to get secret %q: %w", secretName, err)
	}

	var value string
	if out.SecretString != nil {
		value = *out.SecretString
	} else if out.SecretBinary != nil {
		value = string(out.SecretBinary)
	} else {
		return "", fmt.Errorf("secret %q has no value", secretName)
	}

	// If the secret is a JSON object, try to extract the key as a field
	// This allows storing multiple keys in one secret (e.g., {"NID_ENCRYPTION_KEY": "...", "NID_HASH_PEPPER": "..."})
	if strings.HasPrefix(strings.TrimSpace(value), "{") {
		var data map[string]string
		if err := json.Unmarshal([]byte(value), &data); err == nil {
			if v, ok := data[key]; ok {
				value = v
			}
		}
	}

	// Cache it
	p.mu.Lock()
	if len(p.cache) >= p.maxCache {
		// Evict oldest (simple approach: clear half)
		p.evictOldest()
	}
	p.cache[key] = cachedSecret{
		value:     value,
		expiresAt: time.Now().Add(p.cacheTTL),
	}
	p.mu.Unlock()

	return value, nil
}

func (p *AWSSecretsManagerProvider) evictOldest() {
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, v := range p.cache {
		if first || v.expiresAt.Before(oldestTime) {
			oldestKey = k
			oldestTime = v.expiresAt
			first = false
		}
	}
	if oldestKey != "" {
		delete(p.cache, oldestKey)
	}
}

// GetAll retrieves multiple secrets. Uses BatchGetSecretValue where available
// (AWS SDK v2 doesn't have a batch get; falls back to individual calls).
func (p *AWSSecretsManagerProvider) GetAll(keys []string) (map[string]string, error) {
	result := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, err := p.Get(k); err == nil {
			result[k] = v
		}
	}
	return result, nil
}

// Close releases the AWS client (no-op for current SDK).
func (p *AWSSecretsManagerProvider) Close() error {
	return nil
}

// Name returns the provider name.
func (p *AWSSecretsManagerProvider) Name() string {
	return "aws-secretsmanager"
}

// ListSecrets returns secrets matching the provider prefix (useful for debugging).
func (p *AWSSecretsManagerProvider) ListSecrets(ctx context.Context, maxResults int32) ([]types.SecretListEntry, error) {
	paginator := secretsmanager.NewListSecretsPaginator(p.client, &secretsmanager.ListSecretsInput{
		MaxResults: aws.Int32(maxResults),
	})
	var results []types.SecretListEntry
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, secret := range page.SecretList {
			if secret.Name != nil && strings.HasPrefix(*secret.Name, p.prefix) {
				results = append(results, secret)
			}
		}
	}
	return results, nil
}
