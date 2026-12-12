package testutil

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"sync/atomic"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// TestDBConfig holds test database configuration
type TestDBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
}

// DefaultTestDBConfig returns default test database configuration
func DefaultTestDBConfig() *TestDBConfig {
	return &TestDBConfig{
		Host:     "localhost",
		Port:     "5432",
		User:     "user",
		Password: "p@ssw0rd",
		DBName:   "tenantly_test",
	}
}

// URL renders the config as a libpq connection string.
func (c *TestDBConfig) URL() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		c.User, c.Password, c.Host, c.Port, c.DBName)
}

// DefaultTestDatabaseURL returns the configured test database URL. DATABASE_URL
// is deliberately ignored so tests cannot silently target the app database.
func DefaultTestDatabaseURL() string {
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}
	return DefaultTestDBConfig().URL()
}

// EnsureTestDatabase creates dbName if it does not exist yet and returns its DSN. TEST_DATABASE_URL overrides both — it names a specific database, so the caller's name is ignored and nothing is created.
func EnsureTestDatabase(dbName string) (string, error) {
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url, nil
	}

	config := DefaultTestDBConfig()
	config.DBName = dbName
	if err := ensureDatabase(config); err != nil {
		return "", err
	}
	return config.URL(), nil
}

// ensureDatabase creates config.DBName if it does not exist yet, connecting to the server's default maintenance database to do so. CREATE DATABASE cannot run inside a transaction or be written as IF NOT EXISTS, hence the explicit catalog check.
func ensureDatabase(config *TestDBConfig) error {
	maintenance := *config
	maintenance.DBName = "postgres"

	db, err := sqlx.Connect("postgres", maintenance.URL())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	var exists bool
	if err := db.Get(&exists, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", config.DBName); err != nil {
		return err
	}
	if exists {
		return nil
	}

	if _, err := db.Exec(fmt.Sprintf("CREATE DATABASE %s", pq.QuoteIdentifier(config.DBName))); err != nil {
		// A parallel test binary may have won the race between the check and the create; that is not an error for our purposes.
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "42P04" {
			return nil
		}
		return err
	}

	return nil
}

// RunMigrations applies every migration to the database behind connStr. It exists so tests outside this package can migrate a database they opened themselves: database.RunMigrations resolves "file://migrations" against the process working directory, which is the package directory under `go test`, not the module root.
func RunMigrations(connStr string) error {
	m, err := newMigrate(connStr)
	if err != nil {
		return fmt.Errorf("failed to create migrate instance: %w", err)
	}
	defer func() { _, _ = m.Close() }()

	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	return nil
}

// newMigrate owns a separate connection so closing it does not close the test DB.
func newMigrate(connStr string) (*migrate.Migrate, error) {
	return migrate.New("file://../../migrations", connStr)
}

// SetupTestDBWithConfig allows custom configuration
func SetupTestDBWithConfig(t *testing.T, config *TestDBConfig) (*sqlx.DB, func()) {
	return setupTestDBURL(t, isolatedTestSchema(t, config.URL()))
}

// IsolatedTestDatabase creates a unique schema in the configured test database.
// Only the generated schema is removed; the supplied database is never reset.
func IsolatedTestDatabase(t *testing.T, dbName string) string {
	t.Helper()
	connStr, err := EnsureTestDatabase(dbName)
	if err != nil {
		unavailable(t, err)
	}
	return isolatedTestSchema(t, connStr)
}

func unavailable(t *testing.T, err error) {
	t.Helper()
	if os.Getenv("CI") != "" || os.Getenv("TEST_DATABASE_URL") != "" {
		t.Fatalf("PostgreSQL test database unavailable: %v", err)
	}
	t.Skipf("PostgreSQL test database unavailable: %v", err)
}

func isolatedTestSchema(t *testing.T, connStr string) string {
	t.Helper()
	parsed, err := url.Parse(connStr)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") || parsed.Host == "" {
		t.Fatalf("TEST_DATABASE_URL must be a PostgreSQL URL")
	}
	admin, err := sqlx.Connect("postgres", connStr)
	if err != nil {
		unavailable(t, err)
	}
	var suffix [12]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		_ = admin.Close()
		t.Fatal(err)
	}
	schema := "tenantly_test_" + hex.EncodeToString(suffix[:])
	if _, err := admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		_ = admin.Close()
		t.Fatalf("create isolated test schema: %v", err)
	}
	t.Cleanup(func() {
		defer func() { _ = admin.Close() }()
		if _, err := admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE"); err != nil {
			t.Errorf("drop isolated test schema: %v", err)
		}
	})
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func setupTestDBURL(t *testing.T, connStr string) (*sqlx.DB, func()) {
	t.Helper()
	db, err := sqlx.Connect("postgres", connStr)
	if err != nil {
		unavailable(t, err)
		return nil, nil
	}

	if err := RunMigrations(connStr); err != nil {
		_ = db.Close()
		t.Fatalf("Failed to run migrations: %v", err)
	}

	cleanup := func() {
		_ = db.Close()
	}

	return db, cleanup
}

// SetupTestDB creates a test database connection and runs migrations
// Returns the database connection and a cleanup function
func SetupTestDB(t *testing.T) (*sqlx.DB, func()) {
	return setupTestDBURL(t, IsolatedTestDatabase(t, "tenantly_test"))
}

// SetupTestDBNamed creates a fresh schema in the named test database.
func SetupTestDBNamed(t *testing.T, dbName string) (*sqlx.DB, func()) {
	return setupTestDBURL(t, IsolatedTestDatabase(t, dbName))
}

// CreateTestProperty is a helper to create a test property for repository tests
func CreateTestProperty(t *testing.T, db *sqlx.DB) int {
	var propertyID int
	err := db.QueryRow(`
		INSERT INTO properties (property_name, property_code, address, property_type, organization_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`,
		"Test Property", "TEST001", "123 Test Street", "Commercial", 1).Scan(&propertyID)
	if err != nil {
		t.Fatalf("Failed to create test property: %v", err)
	}
	return propertyID
}

// CreateTestBuilding is a helper to create a test building for repository tests
func CreateTestBuilding(t *testing.T, db *sqlx.DB, propertyID int, orgID int) int {
	n := testEntityCounter.Add(1)

	var buildingID int
	err := db.QueryRow(`
		INSERT INTO buildings (property_id, building_name, building_code, building_type, organization_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`,
		propertyID, "Test Building", fmt.Sprintf("BLD%03d", n), "Commercial", orgID).Scan(&buildingID)
	if err != nil {
		t.Fatalf("Failed to create test building: %v", err)
	}
	return buildingID
}

// CreateTestUnit is a helper to create a test unit for repository tests.
// property_id is derived from the building rather than taken as a param — a unit's property must always match its building's, so this can't drift out of sync the way a separately-passed value could.
func CreateTestUnit(t *testing.T, db *sqlx.DB, buildingID int, orgID int) int {
	var propertyID int
	if err := db.QueryRow(`SELECT property_id FROM buildings WHERE id = $1`, buildingID).Scan(&propertyID); err != nil {
		t.Fatalf("Failed to look up property for test building: %v", err)
	}

	n := testEntityCounter.Add(1)

	var unitID int
	err := db.QueryRow(`
		INSERT INTO units (building_id, property_id, unit_number, unit_type, floor, organization_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		buildingID, propertyID, fmt.Sprintf("UNIT%03d", n), "Office", 1, orgID).Scan(&unitID)
	if err != nil {
		t.Fatalf("Failed to create test unit: %v", err)
	}
	return unitID
}

// CreateTestTenant is a helper to create a test tenant for repository tests
func CreateTestTenant(t *testing.T, db *sqlx.DB, orgID int) int {
	var tenantID int
	err := db.QueryRow(`
		INSERT INTO tenants (name, tenant_type, address, active, organization_id)
		VALUES ($1, $2, $3, true, $4)
		RETURNING id`,
		"Test Tenant", "Individual", "123 Test Street", orgID).Scan(&tenantID)
	if err != nil {
		t.Fatalf("Failed to create test tenant: %v", err)
	}

	// Insert tenant PII
	nidHash := "test_nid_hash"
	phoneHash := "test_phone_hash"
	emailHash := "test_email_hash"
	keyVersion := 1
	_, err = db.Exec(`
		INSERT INTO tenant_pii (tenant_id, phone_number, phone_encrypted, phone_hash, email, email_encrypted, email_hash, nid_number, nid_encrypted, nid_last_four, nid_hash, key_version)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		tenantID, "+8801234567890", "encrypted_phone", phoneHash, "test@example.com", "encrypted_email", emailHash,
		"7890", "encrypted_nid", "7890", nidHash, keyVersion)
	if err != nil {
		t.Fatalf("Failed to create test tenant pii: %v", err)
	}
	return tenantID
}

// CreateTestUser is a helper to create a test user for repository tests
func CreateTestUser(t *testing.T, db *sqlx.DB) int {
	var userID int
	n := testEntityCounter.Add(1)
	err := db.QueryRow(`
		INSERT INTO users (username, email, password_hash, first_name, last_name, role)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		fmt.Sprintf("testuser%d", n), fmt.Sprintf("test%d@example.com", n), "hashedpassword", "Test", "User", "Admin").Scan(&userID)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}
	return userID
}

// CreateTestOrganization is a helper to create a test organization for repository tests
func CreateTestOrganization(t *testing.T, db *sqlx.DB) int {
	var orgID int
	n := testEntityCounter.Add(1)
	err := db.QueryRow(`
		INSERT INTO organizations (name, slug, subscription_tier)
		VALUES ($1, $2, $3)
		RETURNING id`,
		"Test Organization", fmt.Sprintf("test-org-%d", n), "basic").Scan(&orgID)
	if err != nil {
		t.Fatalf("Failed to create test organization: %v", err)
	}
	return orgID
}

// testEntityCounter gives each test-created row that needs a unique value
// (e.g. a slug or email with a UNIQUE constraint) a distinct suffix — some tests create more than one of these within the same database.
var testEntityCounter atomic.Int64
