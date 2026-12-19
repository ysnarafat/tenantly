package repositories

import (
	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/testutil"
	"os"
	"testing"
)

func TestPropertyAssignmentsAndAttachmentsMigrationsRoundTrip(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	for _, file := range []string{"000010_portfolio_attachments.down.sql", "000009_property_assignments.down.sql", "000009_property_assignments.up.sql", "000010_portfolio_attachments.up.sql"} {
		script, err := os.ReadFile("../../migrations/" + file)
		require.NoError(t, err)
		_, err = db.Exec(string(script))
		require.NoError(t, err, file)
	}
	var count int
	require.NoError(t, db.Get(&count, `SELECT COUNT(*) FROM property_manager_assignments`))
	require.Zero(t, count)
	require.NoError(t, db.Get(&count, `SELECT COUNT(*) FROM portfolio_attachments`))
	require.Zero(t, count)
}
