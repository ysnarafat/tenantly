package repositories

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/ysnarafat/tenantly/internal/models"
	"github.com/ysnarafat/tenantly/internal/testutil"
)

// Each run gets its own schema so concurrent test packages cannot drop its data.
func onboardingPostgresDB(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn, err := testutil.EnsureTestDatabase("tenantly_test")
	if err != nil {
		if os.Getenv("CI") != "" || os.Getenv("TEST_DATABASE_URL") != "" {
			t.Fatalf("prepare PostgreSQL test database: %v", err)
		}
		t.Skipf("PostgreSQL test database unavailable: %v", err)
	}
	admin, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		if os.Getenv("CI") != "" || os.Getenv("TEST_DATABASE_URL") != "" {
			t.Fatalf("connect to PostgreSQL test database: %v", err)
		}
		t.Skipf("PostgreSQL test database unavailable: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	schema := "onboarding_test_" + hex.EncodeToString(suffix[:])
	if _, err := admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	schemaDSN := parsed.String()
	m, err := migrate.New("file://../../migrations", schemaDSN)
	if err != nil {
		t.Fatalf("initialize migrations: %v", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		_, _ = m.Close()
		t.Fatalf("apply migrations: %v", err)
	}
	_, _ = m.Close()
	db, err := sqlx.Connect("postgres", schemaDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestUpdateSubscriptionReturnsSnapshot(t *testing.T) {
	db := onboardingPostgresDB(t)
	repo := NewOperationsRepository(db)
	var orgID, staffID int
	if err := db.Get(&orgID, `SELECT id FROM organizations ORDER BY id LIMIT 1`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&staffID, `SELECT id FROM users WHERE username = 'superadmin'`); err != nil {
		t.Fatal(err)
	}
	subscription, err := repo.UpdateSubscription(orgID, &models.UpdateSubscriptionRequest{
		PlanCode: "basic", Status: "active",
	}, staffID)
	if err != nil {
		t.Fatal(err)
	}
	if subscription.PlanCode != "basic" || subscription.Status != "active" || subscription.Currency != "BDT" {
		t.Fatalf("unexpected subscription snapshot: %+v", subscription)
	}
}

func TestOnboardingAndInvitationPostgres(t *testing.T) {
	db := onboardingPostgresDB(t)
	ops := NewOperationsRepository(db)
	users := NewUserRepository(db)
	invitations := NewUserInvitationRepository(db)
	var staffID int
	if err := db.Get(&staffID, `SELECT id FROM users WHERE username = 'superadmin'`); err != nil {
		t.Fatal(err)
	}

	newOnboarding := func(slug, token string, expiry time.Time) *models.OrganizationOnboardingResponse {
		t.Helper()
		req := &models.CreateOrganizationOnboardingRequest{Name: slug, Slug: slug, PlanCode: "basic", AdminEmail: slug + "@example.com"}
		result, err := ops.CreateOrganizationOnboarding(req, staffID, token, expiry)
		if err != nil {
			t.Fatalf("create onboarding: %v", err)
		}
		return result
	}

	t.Run("invitation lookups map pending and accepted records", func(t *testing.T) {
		result := newOnboarding("lookup", "lookup-token", time.Now().Add(time.Hour))
		byID, err := invitations.GetByID(result.Invitation.ID)
		if err != nil || byID.Email != "lookup@example.com" || byID.AcceptedAt != nil {
			t.Fatalf("lookup by id: %+v, %v", byID, err)
		}
		byToken, err := invitations.GetByToken("lookup-token")
		if err != nil || byToken.ID != result.Invitation.ID {
			t.Fatalf("lookup by token: %+v, %v", byToken, err)
		}
		byEmail, err := invitations.GetByEmailAndOrg("lookup@example.com", result.Organization.ID)
		if err != nil || byEmail.ID != result.Invitation.ID {
			t.Fatalf("lookup by email: %+v, %v", byEmail, err)
		}
		pending, err := invitations.GetPendingByOrganization(result.Organization.ID)
		if err != nil || len(pending) != 1 || pending[0].ID != result.Invitation.ID {
			t.Fatalf("pending invitations: %+v, %v", pending, err)
		}
		orgID := result.Organization.ID
		user := &models.User{Username: "lookup", Email: "lookup@example.com", PasswordHash: "hash", Role: "ORG_ADMIN", Active: true, OrganizationID: &orgID, Status: "active"}
		if err := users.CreateInvitedUser(user, "lookup-token"); err != nil {
			t.Fatal(err)
		}
		all, err := invitations.GetByOrganization(orgID)
		if err != nil || len(all) != 1 || all[0].AcceptedAt == nil || all[0].AcceptedByUserID == nil || *all[0].AcceptedByUserID != user.ID {
			t.Fatalf("accepted invitations: %+v, %v", all, err)
		}
		pending, err = invitations.GetPendingByOrganization(orgID)
		if err != nil || len(pending) != 0 {
			t.Fatalf("pending after acceptance: %+v, %v", pending, err)
		}
	})

	t.Run("duplicate organization slug returns a conflict", func(t *testing.T) {
		newOnboarding("duplicate-slug", "original-token", time.Now().Add(time.Hour))
		req := &models.CreateOrganizationOnboardingRequest{Name: "Duplicate", Slug: "duplicate-slug", PlanCode: "basic", AdminEmail: "duplicate-slug@example.com"}
		_, err := ops.CreateOrganizationOnboarding(req, staffID, "retry-token", time.Now().Add(time.Hour))
		if !errors.Is(err, ErrOrganizationSlugUsed) {
			t.Fatalf("expected duplicate slug conflict, got %v", err)
		}
	})

	t.Run("activation commits once under concurrency", func(t *testing.T) {
		result := newOnboarding("activation", "activation-token", time.Now().Add(time.Hour))
		start := make(chan struct{})
		outcomes := make(chan error, 2)
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(n int) {
				defer wg.Done()
				<-start
				orgID := result.Organization.ID
				user := &models.User{Username: fmt.Sprintf("activation-%d", n), Email: "activation@example.com", PasswordHash: "hash", Role: "ORG_ADMIN", Active: true, OrganizationID: &orgID, Status: "active"}
				outcomes <- users.CreateInvitedUser(user, "activation-token")
			}(i)
		}
		close(start)
		wg.Wait()
		close(outcomes)
		success := 0
		for err := range outcomes {
			if err == nil {
				success++
			}
		}
		if success != 1 {
			t.Fatalf("expected one activation, got %d", success)
		}
		var userCount, membershipCount, acceptedCount int
		if err := db.Get(&userCount, `SELECT count(*) FROM users WHERE email = $1`, "activation@example.com"); err != nil {
			t.Fatal(err)
		}
		if err := db.Get(&membershipCount, `SELECT count(*) FROM user_organization_roles WHERE organization_id = $1 AND role = 'ORG_ADMIN'`, result.Organization.ID); err != nil {
			t.Fatal(err)
		}
		if err := db.Get(&acceptedCount, `SELECT count(*) FROM user_invitations WHERE id = $1 AND accepted_at IS NOT NULL AND accepted_by_user_id IS NOT NULL`, result.Invitation.ID); err != nil {
			t.Fatal(err)
		}
		if userCount != 1 || membershipCount != 1 || acceptedCount != 1 {
			t.Fatalf("users=%d memberships=%d accepted=%d", userCount, membershipCount, acceptedCount)
		}
	})

	t.Run("resend rotates the token", func(t *testing.T) {
		result := newOnboarding("resend", "old-token", time.Now().Add(time.Hour))
		if err := ops.UpdateOrganizationInvitationDeliveryStatus(result.Invitation.ID, "failed"); err != nil {
			t.Fatal(err)
		}
		if _, err := ops.PrepareOrganizationInvitationResend(result.Invitation.ID, "new-token", time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		orgID := result.Organization.ID
		user := &models.User{Username: "resend", Email: "resend@example.com", PasswordHash: "hash", Role: "ORG_ADMIN", Active: true, OrganizationID: &orgID, Status: "active"}
		if err := users.CreateInvitedUser(user, "old-token"); err == nil {
			t.Fatal("old invitation token remained valid")
		}
		if err := users.CreateInvitedUser(user, "new-token"); err != nil {
			t.Fatalf("activate with replacement token: %v", err)
		}
	})

	t.Run("failed invitation insert rolls back organization", func(t *testing.T) {
		newOnboarding("token-owner", "duplicate-token", time.Now().Add(time.Hour))
		req := &models.CreateOrganizationOnboardingRequest{Name: "Failed", Slug: "failed", PlanCode: "basic", AdminEmail: "failed@example.com"}
		if _, err := ops.CreateOrganizationOnboarding(req, staffID, "duplicate-token", time.Now().Add(time.Hour)); err == nil {
			t.Fatal("expected duplicate token failure")
		}
		var orgCount int
		if err := db.Get(&orgCount, `SELECT count(*) FROM organizations WHERE slug = 'failed'`); err != nil {
			t.Fatal(err)
		}
		if orgCount != 0 {
			t.Fatalf("organizations=%d", orgCount)
		}
	})

	t.Run("expired and revoked invitations cannot create users", func(t *testing.T) {
		for _, tc := range []struct {
			slug   string
			expiry time.Time
			revoke bool
		}{{"expired", time.Now().Add(-time.Hour), false}, {"revoked", time.Now().Add(time.Hour), true}} {
			result := newOnboarding(tc.slug, tc.slug+"-token", tc.expiry)
			if tc.revoke {
				if err := ops.RevokeOrganizationInvitation(result.Invitation.ID); err != nil {
					t.Fatal(err)
				}
			}
			orgID := result.Organization.ID
			user := &models.User{Username: tc.slug, Email: tc.slug + "@example.com", PasswordHash: "hash", Role: "ORG_ADMIN", Active: true, OrganizationID: &orgID, Status: "active"}
			if err := users.CreateInvitedUser(user, tc.slug+"-token"); err == nil {
				t.Fatalf("%s invitation unexpectedly accepted", tc.slug)
			}
			var count int
			if err := db.Get(&count, `SELECT count(*) FROM users WHERE email = $1`, user.Email); err != nil || count != 0 {
				t.Fatalf("%s users=%d err=%v", tc.slug, count, err)
			}
		}
	})

	t.Run("membership failure rolls back user and invitation", func(t *testing.T) {
		result := newOnboarding("rollback", "rollback-token", time.Now().Add(time.Hour))
		_, err := db.Exec(`CREATE FUNCTION reject_test_membership() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test membership failure'; END $$; CREATE TRIGGER reject_test_membership BEFORE INSERT ON user_organization_roles FOR EACH ROW EXECUTE FUNCTION reject_test_membership()`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			_, _ = db.Exec(`DROP TRIGGER reject_test_membership ON user_organization_roles; DROP FUNCTION reject_test_membership()`)
		}()
		orgID := result.Organization.ID
		user := &models.User{Username: "rollback", Email: "rollback@example.com", PasswordHash: "hash", Role: "ORG_ADMIN", Active: true, OrganizationID: &orgID, Status: "active"}
		if err := users.CreateInvitedUser(user, "rollback-token"); err == nil {
			t.Fatal("expected membership failure")
		}
		var userCount, acceptedCount int
		if err := db.Get(&userCount, `SELECT count(*) FROM users WHERE email = $1`, user.Email); err != nil {
			t.Fatal(err)
		}
		if err := db.Get(&acceptedCount, `SELECT count(*) FROM user_invitations WHERE id = $1 AND accepted_at IS NOT NULL`, result.Invitation.ID); err != nil {
			t.Fatal(err)
		}
		if userCount != 0 || acceptedCount != 0 {
			t.Fatalf("users=%d accepted=%d", userCount, acceptedCount)
		}
	})
}
