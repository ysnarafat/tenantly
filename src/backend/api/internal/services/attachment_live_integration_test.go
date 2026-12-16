package services_test

import (
	"bytes"
	"context"
	"fmt"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/filestorage"
	"github.com/ysnarafat/tenantly/internal/repositories"
	"github.com/ysnarafat/tenantly/internal/services"
	"github.com/ysnarafat/tenantly/internal/testutil"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Opt-in drill using loopback S3 storage and isolated PostgreSQL schemas only.
func TestSharedAttachmentLiveStorageAndRestore(t *testing.T) {
	endpoint := os.Getenv("ATTACHMENT_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("set ATTACHMENT_TEST_S3_ENDPOINT for the live storage/restore drill")
	}
	parsed, err := url.Parse(endpoint)
	require.NoError(t, err)
	require.Contains(t, []string{"localhost", "127.0.0.1", "::1"}, parsed.Hostname())
	container := os.Getenv("ATTACHMENT_TEST_POSTGRES_CONTAINER")
	require.NotEmpty(t, container)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion("us-east-1"), config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("tenantly-test", "tenantly-isolated-test-secret", "")))
	require.NoError(t, err)
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	source := fmt.Sprintf("tenantly-drill-%d", time.Now().UnixNano())
	recovery := source + "-recovery"
	for _, bucket := range []string{source, recovery} {
		_, err = client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)})
		require.NoError(t, err)
		defer func(bucket string) {
			cleanupCtx, done := context.WithTimeout(context.Background(), 15*time.Second)
			defer done()
			result, err := client.ListObjectsV2(cleanupCtx, &s3.ListObjectsV2Input{Bucket: aws.String(bucket)})
			if err == nil {
				for _, object := range result.Contents {
					_, _ = client.DeleteObject(cleanupCtx, &s3.DeleteObjectInput{Bucket: aws.String(bucket), Key: object.Key})
				}
			}
			_, _ = client.DeleteBucket(cleanupCtx, &s3.DeleteBucketInput{Bucket: aws.String(bucket)})
		}(bucket)
	}
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("ATTACHMENT_STORAGE_ACTIVE", "local")
	t.Setenv("DRILL_ACCESS_KEY", "tenantly-test")
	t.Setenv("DRILL_SECRET_KEY", "tenantly-isolated-test-secret")
	configure := func(bucket string) *filestorage.Registry {
		t.Setenv("ATTACHMENT_STORAGE_LOCATIONS", fmt.Sprintf(`{"local":{"endpoint":%q,"region":"us-east-1","bucket":%q,"access_key_env":"DRILL_ACCESS_KEY","secret_key_env":"DRILL_SECRET_KEY","path_style":true}}`, endpoint, bucket))
		registry, err := filestorage.Load(ctx)
		require.NoError(t, err)
		return registry
	}
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	org := testutil.CreateTestOrganization(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	service := services.NewAttachmentService(repositories.NewSharedAttachmentRepository(db), configure(source))
	data := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("restore drill\n"), 10000)...)
	a, err := service.Upload(ctx, "tenant", tenant, "restore.pdf", data, 0)
	require.NoError(t, err)
	body, _, err := service.Open(ctx, "tenant", tenant, int(a.ID), org)
	require.NoError(t, err)
	actual, err := io.ReadAll(body)
	body.Close()
	require.NoError(t, err)
	require.Equal(t, data, actual)
	stored, err := repositories.NewSharedAttachmentRepository(db).Stored(ctx, a.StorageID)
	require.NoError(t, err)
	_, err = client.CopyObject(ctx, &s3.CopyObjectInput{Bucket: aws.String(recovery), Key: stored.Key, CopySource: aws.String(source + "/" + *stored.Key)})
	require.NoError(t, err)
	var schema string
	require.NoError(t, db.GetContext(ctx, &schema, `SELECT current_schema()`))
	dsn, err := url.Parse(testutil.DefaultTestDatabaseURL())
	require.NoError(t, err)
	dump, err := exec.CommandContext(ctx, "docker", "exec", container, "pg_dump", "-U", dsn.User.Username(), "-d", strings.TrimPrefix(dsn.Path, "/"), "--schema="+schema, "--inserts", "--no-owner", "--no-privileges").CombinedOutput()
	require.NoError(t, err, "pg_dump: %s", dump)
	restoredSchema := schema + "_restore"
	defer db.Exec(`DROP SCHEMA IF EXISTS ` + restoredSchema + ` CASCADE`)
	var lines []string
	for _, line := range strings.Split(string(dump), "\n") {
		if !strings.HasPrefix(line, "\\") {
			lines = append(lines, line)
		}
	}
	restoreSQL := strings.ReplaceAll(strings.Join(lines, "\n"), schema, restoredSchema)
	restoreConn, err := sqlx.Open("postgres", testutil.DefaultTestDatabaseURL())
	require.NoError(t, err)
	_, err = restoreConn.ExecContext(ctx, restoreSQL)
	restoreConn.Close()
	require.NoError(t, err)
	query := dsn.Query()
	query.Set("search_path", restoredSchema)
	dsn.RawQuery = query.Encode()
	restoredDB, err := sqlx.Open("postgres", dsn.String())
	require.NoError(t, err)
	defer restoredDB.Close()
	// Remove the source: recovery must read the separate backup bucket.
	_, err = client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(source), Key: stored.Key})
	require.NoError(t, err)
	recovered := services.NewAttachmentService(repositories.NewSharedAttachmentRepository(restoredDB), configure(recovery))
	body, _, err = recovered.Open(ctx, "tenant", tenant, int(a.ID), org)
	require.NoError(t, err)
	actual, err = io.ReadAll(body)
	body.Close()
	require.NoError(t, err)
	require.Equal(t, data, actual)
	restored, err := repositories.NewSharedAttachmentRepository(restoredDB).Stored(ctx, a.StorageID)
	require.NoError(t, err)
	require.Equal(t, stored.SHA256, restored.SHA256)
}
