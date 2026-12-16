package services_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/filestorage"
	"github.com/ysnarafat/tenantly/internal/models"
	"github.com/ysnarafat/tenantly/internal/repositories"
	"github.com/ysnarafat/tenantly/internal/services"
	"github.com/ysnarafat/tenantly/internal/testutil"
)

func TestAttachmentChecklistLifecycle(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	org := testutil.CreateTestOrganization(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	otherTenant := testutil.CreateTestTenant(t, db, org)
	files := services.NewAttachmentService(repositories.NewSharedAttachmentRepository(db), &filestorage.Registry{Active: "local", Stores: map[string]filestorage.Store{"local": newAttachmentTestStore()}})
	checklists := services.NewAttachmentChecklistService(repositories.NewAttachmentChecklistRepository(db), files, nil)
	state, err := checklists.Checklist(ctx, org, "tenant", tenant)
	require.NoError(t, err)
	require.False(t, state.Configured)
	require.False(t, state.Complete)
	require.Empty(t, state.Items)
	identity, err := checklists.CreateRequirement(ctx, org, 0, "tenant", "  Identity evidence  ")
	require.NoError(t, err)
	require.Equal(t, "Identity evidence", identity.Name)
	_, err = checklists.CreateRequirement(ctx, org, 0, "tenant", "identity EVIDENCE")
	require.ErrorIs(t, err, models.ErrAttachmentRequirementDuplicate)
	_, err = checklists.CreateRequirement(ctx, org, 0, "tenant", " ")
	require.Error(t, err)
	_, err = checklists.CreateRequirement(ctx, org, 0, "tenant", "hidden\nname")
	require.Error(t, err)
	_, err = checklists.CreateRequirement(ctx, org, 0, "property", "Proof")
	require.Error(t, err)
	leaseRequirement, err := checklists.CreateRequirement(ctx, org, 0, "lease", "Signed agreement")
	require.NoError(t, err)
	state, err = checklists.Checklist(ctx, org, "tenant", tenant)
	require.NoError(t, err)
	require.Equal(t, 1, state.Required)
	require.Equal(t, "missing", state.Items[0].Status)
	a, err := files.Upload(ctx, "tenant", tenant, "identity.pdf", []byte("%PDF-1.4 identity evidence"), 0)
	require.NoError(t, err)
	require.NoError(t, checklists.AssignRequirement(ctx, org, 0, "tenant", tenant, identity.ID, &a.ID))
	state, err = checklists.Checklist(ctx, org, "tenant", tenant)
	require.NoError(t, err)
	require.True(t, state.Complete)
	require.Equal(t, 1, state.Provided)
	require.Equal(t, a.ID, *state.Items[0].AttachmentID)
	require.Error(t, checklists.AssignRequirement(ctx, org, 0, "tenant", otherTenant, identity.ID, &a.ID), "file must belong to this record")
	require.Error(t, checklists.AssignRequirement(ctx, org, 0, "tenant", tenant, leaseRequirement.ID, &a.ID), "requirement must belong to this record type")
	linked, err := files.Link(ctx, a.StorageID, "tenant", otherTenant, 0, org)
	require.NoError(t, err)
	state, err = checklists.Checklist(ctx, org, "tenant", otherTenant)
	require.NoError(t, err)
	require.False(t, state.Complete, "linking a file must not automatically attest it meets a requirement")
	require.NoError(t, checklists.AssignRequirement(ctx, org, 0, "tenant", otherTenant, identity.ID, &linked.ID))
	require.NoError(t, checklists.UpdateRequirement(ctx, identity.ID, org, 0, "Identity document"))
	state, err = checklists.Checklist(ctx, org, "tenant", tenant)
	require.NoError(t, err)
	require.True(t, state.Complete)
	require.Equal(t, "Identity document", state.Items[0].Name)
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	require.NoError(t, files.UpdateDocument(ctx, a.StorageID, 0, org, models.DocumentUpdate{AttachmentType: "DOCUMENT", ExpiryDate: &yesterday}))
	state, err = checklists.Checklist(ctx, org, "tenant", tenant)
	require.NoError(t, err)
	require.False(t, state.Complete)
	require.Equal(t, "expired", state.Items[0].Status)
	today := time.Now().UTC().Format("2006-01-02")
	require.NoError(t, files.UpdateDocument(ctx, a.StorageID, 0, org, models.DocumentUpdate{AttachmentType: "DOCUMENT", ExpiryDate: &today}))
	files.WithScanner(&attachmentTestScanner{})
	state, err = checklists.Checklist(ctx, org, "tenant", tenant)
	require.NoError(t, err)
	require.False(t, state.Complete)
	require.Equal(t, "needs_scan", state.Items[0].Status)
	require.NoError(t, files.Migrate(ctx, "local"))
	state, err = checklists.Checklist(ctx, org, "tenant", tenant)
	require.NoError(t, err)
	require.True(t, state.Complete)
	require.NoError(t, checklists.AssignRequirement(ctx, org, 0, "tenant", tenant, identity.ID, nil))
	state, err = checklists.Checklist(ctx, org, "tenant", tenant)
	require.NoError(t, err)
	require.Equal(t, "missing", state.Items[0].Status)
	_, err = files.Document(ctx, a.StorageID, org)
	require.NoError(t, err, "clearing an assignment must preserve files")
	require.NoError(t, checklists.AssignRequirement(ctx, org, 0, "tenant", tenant, identity.ID, &a.ID))
	require.NoError(t, files.Unlink(ctx, "tenant", tenant, int(a.ID), 0, org))
	state, err = checklists.Checklist(ctx, org, "tenant", tenant)
	require.NoError(t, err)
	require.Equal(t, "missing", state.Items[0].Status)
	state, err = checklists.Checklist(ctx, org, "tenant", otherTenant)
	require.NoError(t, err)
	require.True(t, state.Complete, "other record's assignment must survive unlink")
	require.NoError(t, checklists.DeleteRequirement(ctx, identity.ID, org, 0))
	state, err = checklists.Checklist(ctx, org, "tenant", otherTenant)
	require.NoError(t, err)
	require.False(t, state.Configured)
	_, err = files.Document(ctx, a.StorageID, org)
	require.NoError(t, err, "removing a requirement must preserve its file")
}

func TestAttachmentChecklistOrganizationBoundaries(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	org := testutil.CreateTestOrganization(t, db)
	otherOrg := testutil.CreateTestOrganization(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	otherTenant := testutil.CreateTestTenant(t, db, otherOrg)
	files := services.NewAttachmentService(repositories.NewSharedAttachmentRepository(db), &filestorage.Registry{Active: "local", Stores: map[string]filestorage.Store{"local": newAttachmentTestStore()}})
	checklists := services.NewAttachmentChecklistService(repositories.NewAttachmentChecklistRepository(db), files, nil)
	requirement, err := checklists.CreateRequirement(ctx, org, 0, "tenant", "Identity")
	require.NoError(t, err)
	otherRequirement, err := checklists.CreateRequirement(ctx, otherOrg, 0, "tenant", "Identity")
	require.NoError(t, err)
	a, err := files.Upload(ctx, "tenant", otherTenant, "identity.pdf", []byte("%PDF-1.4 evidence"), 0)
	require.NoError(t, err)
	require.Error(t, checklists.AssignRequirement(ctx, org, 0, "tenant", tenant, requirement.ID, &a.ID))
	require.Error(t, checklists.AssignRequirement(ctx, otherOrg, 0, "tenant", otherTenant, requirement.ID, &a.ID))
	require.Error(t, checklists.AssignRequirement(ctx, org, 0, "tenant", otherTenant, requirement.ID, nil))
	require.Error(t, checklists.UpdateRequirement(ctx, requirement.ID, otherOrg, 0, "Renamed"))
	require.Error(t, checklists.DeleteRequirement(ctx, requirement.ID, otherOrg, 0))
	_, err = checklists.Checklist(ctx, otherOrg, "tenant", tenant)
	require.Error(t, err)
	require.NoError(t, checklists.AssignRequirement(ctx, otherOrg, 0, "tenant", otherTenant, otherRequirement.ID, &a.ID))
	// Composite foreign keys also reject a direct cross-organization assignment.
	_, err = db.Exec(`INSERT INTO attachment_requirement_assignments (requirement_id,organization_id,entity_type,entity_id,link_id) VALUES ($1,$2,'tenant',$3,$4)`, requirement.ID, org, tenant, a.ID)
	require.Error(t, err)
	require.NoError(t, files.DeleteDocument(ctx, a.StorageID, 0, otherOrg))
	state, err := checklists.Checklist(ctx, otherOrg, "tenant", otherTenant)
	require.NoError(t, err)
	require.Equal(t, "missing", state.Items[0].Status)
}

func TestAttachmentChecklistConcurrentLimit(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	org := testutil.CreateTestOrganization(t, db)
	checklists := services.NewAttachmentChecklistService(repositories.NewAttachmentChecklistRepository(db), nil, nil)
	var group sync.WaitGroup
	failures := make(chan error, 30)
	for i := range 30 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := checklists.CreateRequirement(context.Background(), org, 0, "tenant", fmt.Sprintf("Required %d", i))
			if err != nil && !errors.Is(err, models.ErrAttachmentRequirementLimit) {
				failures <- err
			}
		}()
	}
	group.Wait()
	close(failures)
	for err := range failures {
		require.NoError(t, err)
	}
	requirements, err := checklists.Requirements(context.Background(), org, "tenant")
	require.NoError(t, err)
	require.Len(t, requirements, 20)
}

func TestAttachmentChecklistLeaseAndParentDeletion(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	org := testutil.CreateTestOrganization(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	property := testutil.CreateTestProperty(t, db)
	building := testutil.CreateTestBuilding(t, db, property, org)
	unit := testutil.CreateTestUnit(t, db, building, org)
	var lease int
	require.NoError(t, db.QueryRow(`INSERT INTO leases (unit_id,tenant_id,lease_type,start_date,duration_months,monthly_rent,organization_id) VALUES ($1,$2,'Residential',CURRENT_DATE,12,10000,$3) RETURNING id`, unit, tenant, org).Scan(&lease))
	files := services.NewAttachmentService(repositories.NewSharedAttachmentRepository(db), &filestorage.Registry{Active: "local", Stores: map[string]filestorage.Store{"local": newAttachmentTestStore()}})
	checklists := services.NewAttachmentChecklistService(repositories.NewAttachmentChecklistRepository(db), files, nil)
	agreement, err := checklists.CreateRequirement(ctx, org, 0, "lease", "Signed agreement")
	require.NoError(t, err)
	appendix, err := checklists.CreateRequirement(ctx, org, 0, "lease", "Signed appendix")
	require.NoError(t, err)
	a, err := files.Upload(ctx, "lease", lease, "signed.pdf", []byte("%PDF-1.4 agreement and appendix"), 0)
	require.NoError(t, err)
	// Existing public route identifiers can differ from internal link IDs.
	const legacyRoute int64 = 1000
	_, err = db.Exec(`UPDATE attachment_links SET legacy_route_id=$1 WHERE id=$2`, legacyRoute, a.ID)
	require.NoError(t, err)
	for _, requirement := range []int64{agreement.ID, appendix.ID} {
		require.NoError(t, checklists.AssignRequirement(ctx, org, 0, "lease", lease, requirement, func() *int64 { v := legacyRoute; return &v }()))
	}
	state, err := checklists.Checklist(ctx, org, "lease", lease)
	require.NoError(t, err)
	require.True(t, state.Complete)
	require.Equal(t, 2, state.Provided)
	require.Equal(t, legacyRoute, *state.Items[0].AttachmentID)
	_, err = db.Exec(`DELETE FROM leases WHERE id=$1`, lease)
	require.NoError(t, err)
	var assignments int
	require.NoError(t, db.Get(&assignments, `SELECT COUNT(*) FROM attachment_requirement_assignments WHERE entity_type='lease' AND entity_id=$1`, lease))
	require.Zero(t, assignments)
	requirements, err := checklists.Requirements(ctx, org, "lease")
	require.NoError(t, err)
	require.Len(t, requirements, 2)
	_, err = checklists.Checklist(ctx, org, "lease", lease)
	require.Error(t, err)
}
