package filestorage

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestS3StorageContract(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256") {
			http.Error(w, "missing signature", http.StatusForbidden)
			return
		}
		switch r.Method {
		case http.MethodPut:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			objects[r.URL.Path] = data
		case http.MethodGet:
			data, ok := objects[r.URL.Path]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(data)
		case http.MethodDelete:
			delete(objects, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected operation", 405)
		}
	}))
	defer server.Close()
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("TEST_OBJECT_ACCESS_KEY", "test-key")
	t.Setenv("TEST_OBJECT_SECRET_KEY", "test-secret")
	locations, err := json.Marshal(map[string]Location{"local": {Endpoint: server.URL, Region: "us-east-1", Bucket: "private-files", AccessKeyEnv: "TEST_OBJECT_ACCESS_KEY", SecretKeyEnv: "TEST_OBJECT_SECRET_KEY", PathStyle: true}})
	require.NoError(t, err)
	t.Setenv("ATTACHMENT_STORAGE_LOCATIONS", string(locations))
	t.Setenv("ATTACHMENT_STORAGE_ACTIVE", "local")
	registry, err := Load(context.Background())
	require.NoError(t, err)
	store, err := registry.Resolve("local")
	require.NoError(t, err)
	data := []byte("%PDF-1.4\nprivate document")
	require.NoError(t, store.Put(context.Background(), "files/document", bytes.NewReader(data), int64(len(data)), "application/pdf"))
	require.Contains(t, objects, "/private-files/files/document")
	body, err := store.Open(context.Background(), "files/document")
	require.NoError(t, err)
	actual, err := io.ReadAll(body)
	body.Close()
	require.NoError(t, err)
	require.Equal(t, data, actual)
	require.NoError(t, store.Delete(context.Background(), "files/document"))
	require.NoError(t, store.Delete(context.Background(), "files/document"))
	require.Empty(t, objects)
	_, err = registry.Resolve("missing")
	require.Error(t, err)
}

func TestStorageConfigurationValidation(t *testing.T) {
	t.Setenv("ATTACHMENT_STORAGE_ACTIVE", "missing")
	t.Setenv("ATTACHMENT_STORAGE_LOCATIONS", "{}")
	_, err := Load(context.Background())
	require.Error(t, err)
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("ATTACHMENT_STORAGE_ACTIVE", "local")
	t.Setenv("ATTACHMENT_STORAGE_LOCATIONS", `{"local":{"endpoint":"http://localhost:9000","region":"auto","bucket":"files"}}`)
	_, err = Load(context.Background())
	require.Error(t, err)
}
