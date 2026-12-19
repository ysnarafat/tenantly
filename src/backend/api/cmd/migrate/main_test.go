package main

import (
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/testutil"
	"os"
	"os/exec"
	"testing"
)

func TestMigrateDownOnlyRollsBackOneMigration(t *testing.T) {
	if os.Getenv("TENANTLY_MIGRATE_TEST_HELPER") == "1" {
		os.Args = []string{"migrate", "down"}
		main()
		return
	}
	// Run the real CLI against a generated schema in a dedicated test database.
	dsn := testutil.IsolatedTestDatabase(t, "tenantly_test")
	require.NoError(t, testutil.RunMigrations(dsn))
	db, err := sqlx.Connect("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Exec(`INSERT INTO properties(property_name,property_code,address,property_type,organization_id)
 VALUES('Preserved Property','PRESERVE','Dhaka','Residential',1)`)
	require.NoError(t, err)
	binary, err := os.Executable()
	require.NoError(t, err)
	command := exec.Command(binary, "-test.run=^TestMigrateDownOnlyRollsBackOneMigration$")
	command.Dir = "../.."
	command.Env = append(os.Environ(), "TENANTLY_MIGRATE_TEST_HELPER=1", "DATABASE_URL="+dsn,
		"ENVIRONMENT=development", "JWT_SECRET=migration-cli-regression-test-secret", "SECRET_PROVIDER=env", "NID_ENCRYPTION_KEY=", "NID_HASH_PEPPER=")
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	var version uint
	require.NoError(t, db.Get(&version, "SELECT version FROM schema_migrations"))
	require.Equal(t, uint(9), version)
	var count int
	require.NoError(t, db.Get(&count, "SELECT COUNT(*) FROM properties WHERE property_code='PRESERVE'"))
	require.Equal(t, 1, count)
	require.NoError(t, db.Get(&count, "SELECT COUNT(*) FROM property_manager_assignments"))
}
