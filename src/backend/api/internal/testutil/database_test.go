package testutil

import (
	"testing"

	"github.com/jmoiron/sqlx"
)

func TestIsolatedTestDatabaseUsesSeparateSchemas(t *testing.T) {
	firstURL := IsolatedTestDatabase(t, "tenantly_test")
	secondURL := IsolatedTestDatabase(t, "tenantly_test")
	first, err := sqlx.Connect("postgres", firstURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })
	second, err := sqlx.Connect("postgres", secondURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Close() })

	var firstSchema, secondSchema string
	if err := first.Get(&firstSchema, "SELECT current_schema()"); err != nil {
		t.Fatal(err)
	}
	if err := second.Get(&secondSchema, "SELECT current_schema()"); err != nil {
		t.Fatal(err)
	}
	if firstSchema == secondSchema || firstSchema == "public" || secondSchema == "public" {
		t.Fatalf("expected distinct non-public schemas, got %q and %q", firstSchema, secondSchema)
	}
	if _, err := first.Exec("CREATE TABLE isolation_probe (id int)"); err != nil {
		t.Fatal(err)
	}
	var exists bool
	if err := second.Get(&exists, "SELECT to_regclass('isolation_probe') IS NOT NULL"); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("table from first schema is visible in the second")
	}
}
