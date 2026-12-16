// Package filestorage isolates attachment storage from business logic.
package filestorage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var ErrUnavailable = errors.New("attachment storage unavailable")

type Store interface {
	Put(context.Context, string, io.Reader, int64, string) error
	Open(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

type Location struct {
	Endpoint     string `json:"endpoint"`
	Region       string `json:"region"`
	Bucket       string `json:"bucket"`
	AccessKeyEnv string `json:"access_key_env"`
	SecretKeyEnv string `json:"secret_key_env"`
	PathStyle    bool   `json:"path_style"`
}

type Registry struct {
	Active string
	Stores map[string]Store
}

// Load reads non-secret location configuration. Credentials are resolved from named environment variables.
func Load(ctx context.Context) (*Registry, error) {
	r := &Registry{Active: os.Getenv("ATTACHMENT_STORAGE_ACTIVE"), Stores: map[string]Store{}}
	raw := os.Getenv("ATTACHMENT_STORAGE_LOCATIONS")
	if raw == "" && r.Active == "" {
		return r, nil
	}
	var locations map[string]Location
	if err := json.Unmarshal([]byte(raw), &locations); err != nil {
		return nil, fmt.Errorf("attachment locations: %w", err)
	}
	for id, location := range locations {
		if id == "" || location.Bucket == "" || location.Region == "" {
			return nil, fmt.Errorf("attachment location %q requires bucket and region", id)
		}
		if location.Endpoint != "" {
			u, err := url.Parse(location.Endpoint)
			if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
				return nil, fmt.Errorf("invalid attachment endpoint for %q", id)
			}
			if os.Getenv("ENVIRONMENT") == "production" && u.Scheme != "https" {
				return nil, fmt.Errorf("attachment location %q requires HTTPS", id)
			}
		}
		options := []func(*config.LoadOptions) error{config.WithRegion(location.Region)}
		if location.AccessKeyEnv != "" || location.SecretKeyEnv != "" {
			key, secret := os.Getenv(location.AccessKeyEnv), os.Getenv(location.SecretKeyEnv)
			if key == "" || secret == "" {
				return nil, fmt.Errorf("missing attachment credentials for %q", id)
			}
			options = append(options, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(key, secret, "")))
		}
		cfg, err := config.LoadDefaultConfig(ctx, options...)
		if err != nil {
			return nil, fmt.Errorf("configure attachment location %q: %w", id, err)
		}
		client := s3.NewFromConfig(cfg, func(o *s3.Options) {
			o.UsePathStyle = location.PathStyle
			if location.Endpoint != "" {
				o.BaseEndpoint = aws.String(location.Endpoint)
			}
			o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
			o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
		})
		r.Stores[id] = &S3{client: client, bucket: location.Bucket}
	}
	if r.Active == "" || r.Stores[r.Active] == nil {
		return nil, fmt.Errorf("ATTACHMENT_STORAGE_ACTIVE must identify a configured location")
	}
	return r, nil
}

func (r *Registry) Resolve(location string) (Store, error) {
	if r == nil || r.Stores[location] == nil {
		return nil, fmt.Errorf("%w: location %q", ErrUnavailable, location)
	}
	return r.Stores[location], nil
}

type S3 struct {
	client *s3.Client
	bucket string
}

func (s *S3) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), Body: body, ContentLength: aws.Int64(size), ContentType: aws.String(contentType)})
	return err
}
func (s *S3) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	result, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, err
	}
	return result.Body, nil
}
func (s *S3) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	return err
}
