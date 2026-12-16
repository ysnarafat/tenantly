package services_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/ysnarafat/tenantly/internal/filesafety"
	"io"
	"os"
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

type attachmentTestStore struct {
	mu          sync.Mutex
	objects     map[string][]byte
	putCalls    int
	failPut     bool
	corruptRead bool
}

func newAttachmentTestStore() *attachmentTestStore {
	return &attachmentTestStore{objects: map[string][]byte{}}
}
func (s *attachmentTestStore) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.putCalls++
	if s.failPut {
		return errors.New("storage unavailable")
	}
	data, err := io.ReadAll(body)
	s.objects[key] = data
	return err
}
func (s *attachmentTestStore) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, ok := s.objects[key]
	if !ok {
		return nil, errors.New("object missing")
	}
	if s.corruptRead {
		data = []byte("corrupted")
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}
func (s *attachmentTestStore) Delete(ctx context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}

func TestSharedAttachmentLifecycle(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	org := testutil.CreateTestOrganization(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	var secondTenant int
	require.NoError(t, db.QueryRow(`INSERT INTO tenants (name,tenant_type,organization_id) VALUES ('Second','Individual',$1) RETURNING id`, org).Scan(&secondTenant))
	first, second := newAttachmentTestStore(), newAttachmentTestStore()
	registry := &filestorage.Registry{Active: "first", Stores: map[string]filestorage.Store{"first": first, "second": second}}
	repo := repositories.NewSharedAttachmentRepository(db)
	service := services.NewAttachmentService(repo, registry)
	data := []byte("%PDF-1.4\nTest document")
	a, err := service.Upload(ctx, "tenant", tenant, "agreement.pdf", data, 0)
	require.NoError(t, err)
	require.NotZero(t, a.ID)
	require.NotZero(t, a.UploadedAt)
	_, err = service.Upload(ctx, "tenant", tenant, "agreement.pdf", data, 0)
	require.ErrorIs(t, err, models.ErrAttachmentDuplicate)
	_, _, err = service.Open(ctx, "tenant", tenant, int(a.ID), org+1)
	require.Error(t, err)
	_, _, err = service.Open(ctx, "tenant", secondTenant, int(a.ID), org)
	require.Error(t, err)
	body, _, err := service.Open(ctx, "tenant", tenant, int(a.ID), org)
	require.NoError(t, err)
	downloaded, err := io.ReadAll(body)
	body.Close()
	require.NoError(t, err)
	require.Equal(t, data, downloaded)

	// A corrupt destination must leave the original file readable and its location unchanged.
	second.corruptRead = true
	require.Error(t, service.Migrate(ctx, "second"))
	var location string
	require.NoError(t, db.Get(&location, `SELECT storage_location_id FROM attachments WHERE id=$1`, a.StorageID))
	require.Equal(t, "first", location)
	second.corruptRead = false
	require.NoError(t, service.Migrate(ctx, "second"))
	require.NoError(t, service.Migrate(ctx, "second"))
	require.NoError(t, db.Get(&location, `SELECT storage_location_id FROM attachments WHERE id=$1`, a.StorageID))
	require.Equal(t, "second", location)
	body, _, err = service.Open(ctx, "tenant", tenant, int(a.ID), org)
	require.NoError(t, err)
	downloaded, err = io.ReadAll(body)
	body.Close()
	require.NoError(t, err)
	require.Equal(t, data, downloaded)

	// Sharing a file retains it until its final record relationship is removed.
	var sharedRoute int
	require.NoError(t, db.QueryRow(`INSERT INTO attachment_links (attachment_id,organization_id,entity_type,entity_id,original_filename) VALUES ($1,$2,'tenant',$3,'agreement.pdf') RETURNING id`, a.StorageID, org, secondTenant).Scan(&sharedRoute))
	require.NoError(t, service.DeleteTenantAttachment(int(a.ID)))
	var status string
	require.NoError(t, db.Get(&status, `SELECT status FROM attachments WHERE id=$1`, a.StorageID))
	require.Equal(t, "ready", status)
	require.NoError(t, service.DeleteTenantAttachment(sharedRoute))
	require.NoError(t, db.Get(&status, `SELECT status FROM attachments WHERE id=$1`, a.StorageID))
	require.Equal(t, "deleting", status)
	require.NoError(t, repo.Cleanup(ctx, func(ctx context.Context, location, key string) error {
		store, err := registry.Resolve(location)
		if err != nil {
			return err
		}
		return store.Delete(ctx, key)
	}))
	_, err = db.Exec(`UPDATE attachment_cleanup SET available_at=NOW()-INTERVAL '2 hours'`)
	require.NoError(t, err)
	require.Error(t, repo.Cleanup(ctx, func(context.Context, string, string) error { return errors.New("temporary outage") }))
	var queued int
	require.NoError(t, db.Get(&queued, `SELECT COUNT(*) FROM attachment_cleanup`))
	require.Positive(t, queued)
	_, err = db.Exec(`UPDATE attachment_cleanup SET available_at=NOW()`)
	require.NoError(t, err)
	require.NoError(t, repo.Cleanup(ctx, func(ctx context.Context, location, key string) error {
		store, err := registry.Resolve(location)
		if err != nil {
			return err
		}
		return store.Delete(ctx, key)
	}))
	require.Empty(t, first.objects)
	require.Empty(t, second.objects)

	// Failed uploads free their reserved filename so retries can succeed.
	first.failPut = true
	_, err = service.Upload(ctx, "tenant", tenant, "retry.pdf", data, 0)
	require.Error(t, err)
	first.failPut = false
	_, err = service.Upload(ctx, "tenant", tenant, "retry.pdf", data, 0)
	require.NoError(t, err)

	// Concurrent uploads cannot exceed the per-record cap.
	var wg sync.WaitGroup
	for i := range 15 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = service.Upload(ctx, "tenant", tenant, fmt.Sprintf("file-%d.pdf", i), data, 0)
		}()
	}
	wg.Wait()
	files, err := service.GetAttachmentsByTenantID(tenant)
	require.NoError(t, err)
	require.Len(t, files, 10)
	_, err = db.Exec(`DELETE FROM tenants WHERE id=$1`, tenant)
	require.NoError(t, err)
	var remaining int
	require.NoError(t, db.Get(&remaining, `SELECT COUNT(*) FROM attachment_links WHERE entity_type='tenant' AND entity_id=$1`, tenant))
	require.Zero(t, remaining)
}

func TestSharedAttachmentLegacyMigration(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	checklistDown, err := os.ReadFile("../../migrations/000013_attachment_checklists.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(checklistDown))
	require.NoError(t, err)
	expiryDown, err := os.ReadFile("../../migrations/000012_attachment_expiry.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(expiryDown))
	require.NoError(t, err)
	catalogDown, err := os.ReadFile("../../migrations/000011_attachment_catalog.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(catalogDown))
	require.NoError(t, err)
	requestsDown, err := os.ReadFile("../../migrations/000010_attachment_upload_requests.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(requestsDown))
	require.NoError(t, err)
	down, err := os.ReadFile("../../migrations/000009_shared_attachments.down.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(down))
	require.NoError(t, err)
	org := testutil.CreateTestOrganization(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	property := testutil.CreateTestProperty(t, db)
	building := testutil.CreateTestBuilding(t, db, property, org)
	unit := testutil.CreateTestUnit(t, db, building, org)
	var lease int
	require.NoError(t, db.QueryRow(`INSERT INTO leases (unit_id,tenant_id,lease_type,start_date,duration_months,monthly_rent,organization_id) VALUES ($1,$2,'Residential',CURRENT_DATE,12,10000,$3) RETURNING id`, unit, tenant, org).Scan(&lease))
	data := []byte("%PDF-1.4 legacy")
	for _, kind := range []string{"tenant", "lease"} {
		parent := tenant
		if kind == "lease" {
			parent = lease
		}
		_, err = db.Exec(`INSERT INTO `+kind+`_attachments (id,`+kind+`_id,file_name,content_type,file_size,blob) VALUES (100,$1,'legacy.pdf','application/pdf',$2,$3)`, parent, len(data), data)
		require.NoError(t, err)
	}
	up, err := os.ReadFile("../../migrations/000009_shared_attachments.up.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(up))
	require.NoError(t, err)
	requestsUp, err := os.ReadFile("../../migrations/000010_attachment_upload_requests.up.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(requestsUp))
	require.NoError(t, err)

	var payment, transaction int
	require.NoError(t, db.QueryRow(`INSERT INTO payments (unit_id,tenant_id,building_id,property_id,month,year,amount_due,organization_id) VALUES ($1,$2,$3,$4,1,2026,10000,$5) RETURNING id`, unit, tenant, building, property, org).Scan(&payment))
	require.NoError(t, db.QueryRow(`INSERT INTO payment_transactions (payment_id,amount,payment_date) VALUES ($1,100,CURRENT_DATE) RETURNING id`, payment).Scan(&transaction))
	_, err = db.Exec(`INSERT INTO payment_transaction_attachments (id,payment_transaction_id,file_name,content_type,file_size,file_data) VALUES (100,$1,'legacy.pdf','application/pdf',$2,$3)`, transaction, len(data), data)
	require.NoError(t, err)
	catalogUp, err := os.ReadFile("../../migrations/000011_attachment_catalog.up.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(catalogUp))
	require.NoError(t, err)
	expiryUp, err := os.ReadFile("../../migrations/000012_attachment_expiry.up.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(expiryUp))
	require.NoError(t, err)
	checklistUp, err := os.ReadFile("../../migrations/000013_attachment_checklists.up.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(checklistUp))
	require.NoError(t, err)
	store := newAttachmentTestStore()
	service := services.NewAttachmentService(repositories.NewSharedAttachmentRepository(db), &filestorage.Registry{Active: "target", Stores: map[string]filestorage.Store{"target": store}})
	ctx := context.Background()
	for _, kind := range []string{"tenant", "lease", "payment_transaction"} {
		parent := tenant
		if kind == "lease" {
			parent = lease
		}
		if kind == "payment_transaction" {
			parent = transaction
		}
		body, _, err := service.Open(ctx, kind, parent, 100, org)
		require.NoError(t, err)
		actual, err := io.ReadAll(body)
		body.Close()
		require.NoError(t, err)
		require.Equal(t, data, actual)
	}
	require.NoError(t, service.Migrate(ctx, "target"))
	for _, kind := range []string{"tenant", "lease", "payment_transaction"} {
		parent := tenant
		if kind == "lease" {
			parent = lease
		}
		if kind == "payment_transaction" {
			parent = transaction
		}
		body, _, err := service.Open(ctx, kind, parent, 100, org)
		require.NoError(t, err)
		actual, err := io.ReadAll(body)
		body.Close()
		require.NoError(t, err)
		require.Equal(t, data, actual)
		var count int
		require.NoError(t, db.Get(&count, `SELECT COUNT(*) FROM `+kind+`_attachments`))
		require.Zero(t, count)
		a, err := service.Upload(ctx, kind, parent, "new.pdf", data, 0)
		require.NoError(t, err)
		require.Greater(t, a.ID, int64(100))
	}
	// Rollback refuses to lose object-backed uploads.
	_, err = db.Exec(string(down))
	require.Error(t, err)
}

func TestSharedAttachmentIdempotentUploads(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	org := testutil.CreateTestOrganization(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	user := testutil.CreateTestUser(t, db)
	store := newAttachmentTestStore()
	repo := repositories.NewSharedAttachmentRepository(db)
	service := services.NewAttachmentService(repo, &filestorage.Registry{Active: "local", Stores: map[string]filestorage.Store{"local": store}})
	data := []byte("%PDF-1.4 receipt")
	original, err := service.UploadWithKey(ctx, "tenant", tenant, "agreement.pdf", data, user, "request-one")
	require.NoError(t, err)
	replay, err := service.UploadWithKey(ctx, "tenant", tenant, "agreement.pdf", data, user, "request-one")
	require.NoError(t, err)
	require.Equal(t, original.ID, replay.ID)
	require.True(t, replay.Replayed)
	require.Equal(t, 1, store.putCalls)
	_, err = service.UploadWithKey(ctx, "tenant", tenant, "different.pdf", data, user, "request-one")
	require.ErrorIs(t, err, models.ErrAttachmentRequestConflict)
	_, err = service.UploadWithKey(ctx, "tenant", tenant, "agreement.pdf", []byte("%PDF-1.4 changed content"), user, "request-one")
	require.ErrorIs(t, err, models.ErrAttachmentRequestConflict)
	var wg sync.WaitGroup
	ids := make(chan int64, 5)
	failures := make(chan error, 5)
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a, err := service.UploadWithKey(ctx, "tenant", tenant, "concurrent.pdf", data, user, "request-two")
			if err != nil {
				failures <- err
				return
			}
			ids <- a.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(failures)
	for err := range failures {
		require.NoError(t, err)
	}
	var sharedID int64
	for id := range ids {
		if sharedID == 0 {
			sharedID = id
		}
		require.Equal(t, sharedID, id)
	}
	require.Equal(t, 2, store.putCalls)
	// A removed link must stay removed when an old request arrives again.
	require.NoError(t, service.DeleteTenantAttachment(int(original.ID)))
	_, err = service.UploadWithKey(ctx, "tenant", tenant, "agreement.pdf", data, user, "request-one")
	require.ErrorIs(t, err, models.ErrAttachmentUploadRemoved)
	require.NoError(t, repo.Cleanup(ctx, func(context.Context, string, string) error { return nil }))
	_, err = service.UploadWithKey(ctx, "tenant", tenant, "agreement.pdf", data, user, "request-one")
	require.ErrorIs(t, err, models.ErrAttachmentUploadRemoved)
	// Storage failure clears the pending receipt and permits the same request to retry.
	store.failPut = true
	_, err = service.UploadWithKey(ctx, "tenant", tenant, "retry.pdf", data, user, "request-three")
	require.Error(t, err)
	store.failPut = false
	_, err = service.UploadWithKey(ctx, "tenant", tenant, "retry.pdf", data, user, "request-three")
	require.NoError(t, err)
	// Request keys are scoped to both organization and uploader.
	otherUser := testutil.CreateTestUser(t, db)
	_, err = service.UploadWithKey(ctx, "tenant", tenant, "other-user.pdf", data, otherUser, "request-two")
	require.NoError(t, err)
	otherOrg := testutil.CreateTestOrganization(t, db)
	otherTenant := testutil.CreateTestTenant(t, db, otherOrg)
	_, err = service.UploadWithKey(ctx, "tenant", otherTenant, "agreement.pdf", data, user, "request-one")
	require.NoError(t, err)
}

func TestSharedAttachmentCatalog(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	ctx := context.Background()
	org := testutil.CreateTestOrganization(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	property := testutil.CreateTestProperty(t, db)
	_, err := db.Exec(`UPDATE properties SET organization_id=$1 WHERE id=$2`, org, property)
	require.NoError(t, err)
	building := testutil.CreateTestBuilding(t, db, property, org)
	unit := testutil.CreateTestUnit(t, db, building, org)
	var lease, payment, transaction int
	require.NoError(t, db.QueryRow(`INSERT INTO leases (unit_id,tenant_id,lease_type,start_date,duration_months,monthly_rent,organization_id) VALUES ($1,$2,'Residential',CURRENT_DATE,12,10000,$3) RETURNING id`, unit, tenant, org).Scan(&lease))
	require.NoError(t, db.QueryRow(`INSERT INTO payments (unit_id,tenant_id,building_id,property_id,month,year,amount_due,organization_id) VALUES ($1,$2,$3,$4,1,2026,10000,$5) RETURNING id`, unit, tenant, building, property, org).Scan(&payment))
	require.NoError(t, db.QueryRow(`INSERT INTO payment_transactions (payment_id,amount,payment_date) VALUES ($1,100,CURRENT_DATE) RETURNING id`, payment).Scan(&transaction))
	store := newAttachmentTestStore()
	service := services.NewAttachmentService(repositories.NewSharedAttachmentRepository(db), &filestorage.Registry{Active: "local", Stores: map[string]filestorage.Store{"local": store}})
	data := []byte("%PDF-1.4 shared document")
	original, err := service.Upload(ctx, "tenant", tenant, "shared.pdf", data, 0)
	require.NoError(t, err)
	parents := map[string]int{"tenant": tenant, "lease": lease, "property": property, "building": building, "unit": unit, "payment_transaction": transaction}
	for kind, parent := range parents {
		targets, err := service.Targets(ctx, kind, "", org)
		require.NoError(t, err)
		require.NotEmpty(t, targets)
		if kind == "tenant" {
			continue
		}
		linked, err := service.Link(ctx, original.StorageID, kind, parent, 0, org)
		require.NoError(t, err)
		body, _, err := service.Open(ctx, kind, parent, int(linked.ID), org)
		require.NoError(t, err)
		actual, err := io.ReadAll(body)
		body.Close()
		require.NoError(t, err)
		require.Equal(t, data, actual)
	}
	require.Equal(t, 1, store.putCalls, "linking must not duplicate object bytes")
	require.NoError(t, service.UpdateDocument(ctx, original.StorageID, 0, org, models.DocumentUpdate{AttachmentType: "CONTRACT", Description: "Signed agreement", Tags: "verified"}))
	docs, total, err := service.Documents(ctx, org, models.DocumentFilter{Search: "verified", Type: "CONTRACT"})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, docs, 1)
	require.Len(t, docs[0].Links, 6)
	otherOrg := testutil.CreateTestOrganization(t, db)
	otherTenant := testutil.CreateTestTenant(t, db, otherOrg)
	_, err = service.Document(ctx, original.StorageID, otherOrg)
	require.Error(t, err)
	_, _, err = service.OpenDocument(ctx, original.StorageID, otherOrg)
	require.Error(t, err)
	_, err = service.Link(ctx, original.StorageID, "tenant", otherTenant, 0, otherOrg)
	require.Error(t, err)
	_, err = service.Link(ctx, original.StorageID, "tenant", otherTenant, 0, org)
	require.Error(t, err)
	require.Error(t, service.UpdateDocument(ctx, original.StorageID, 0, otherOrg, models.DocumentUpdate{AttachmentType: "OTHER"}))
	require.Error(t, service.DeleteDocument(ctx, original.StorageID, 0, otherOrg))
	require.NoError(t, service.Unlink(ctx, "tenant", tenant, int(original.ID), 0, org))
	doc, err := service.Document(ctx, original.StorageID, org)
	require.NoError(t, err)
	require.Len(t, doc.Links, 5)
	_, err = db.Exec(`DELETE FROM payments WHERE id=$1`, payment)
	require.NoError(t, err)
	doc, err = service.Document(ctx, original.StorageID, org)
	require.NoError(t, err)
	require.Len(t, doc.Links, 4)
	require.NoError(t, service.DeleteDocument(ctx, original.StorageID, 0, org))
	_, err = service.Document(ctx, original.StorageID, org)
	require.Error(t, err)
}

type attachmentTestScanner struct{ err error }

func (s *attachmentTestScanner) Scan(context.Context, io.Reader) error { return s.err }

type connectionProbeStore struct {
	*attachmentTestStore
	probe func(context.Context) error
}

func (s *connectionProbeStore) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	if err := s.probe(ctx); err != nil {
		return err
	}
	return s.attachmentTestStore.Put(ctx, key, body, size, contentType)
}
func TestSharedAttachmentScanningAndConnectionRelease(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	db.SetMaxOpenConns(1)
	org := testutil.CreateTestOrganization(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	store := &connectionProbeStore{attachmentTestStore: newAttachmentTestStore(), probe: func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		var one int
		return db.GetContext(ctx, &one, `SELECT 1`)
	}}
	service := services.NewAttachmentService(repositories.NewSharedAttachmentRepository(db), &filestorage.Registry{Active: "local", Stores: map[string]filestorage.Store{"local": store}})
	ctx := context.Background()
	data := []byte("%PDF-1.4 test")
	original, err := service.Upload(ctx, "tenant", tenant, "old.pdf", data, 0)
	require.NoError(t, err)
	scanner := &attachmentTestScanner{err: filesafety.ErrUnsafe}
	service.WithScanner(scanner)
	_, _, err = service.Open(ctx, "tenant", tenant, int(original.ID), org)
	require.ErrorIs(t, err, filesafety.ErrUnscanned)
	_, err = service.Upload(ctx, "tenant", tenant, "blocked.pdf", data, 0)
	require.ErrorIs(t, err, filesafety.ErrUnsafe)
	require.Equal(t, 1, store.putCalls)
	scanner.err = filesafety.ErrUnavailable
	_, err = service.Upload(ctx, "tenant", tenant, "unavailable.pdf", data, 0)
	require.ErrorIs(t, err, filesafety.ErrUnavailable)
	require.Equal(t, 1, store.putCalls)
	scanner.err = nil
	require.NoError(t, service.Migrate(ctx, "local"))
	body, _, err := service.Open(ctx, "tenant", tenant, int(original.ID), org)
	require.NoError(t, err)
	body.Close()
	_, err = service.Upload(ctx, "tenant", tenant, "blocked.pdf", data, 0)
	require.NoError(t, err)
	_, err = service.Upload(ctx, "tenant", tenant, "document.html", data, 0)
	require.Error(t, err)
	_, err = service.Upload(ctx, "tenant", tenant, "document.pdf", []byte("<html>unsafe</html>"), 0)
	require.Error(t, err)
}

func TestSharedAttachmentExpiry(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	org := testutil.CreateTestOrganization(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	service := services.NewAttachmentService(repositories.NewSharedAttachmentRepository(db), &filestorage.Registry{Active: "local", Stores: map[string]filestorage.Store{"local": newAttachmentTestStore()}})
	ctx := context.Background()
	for _, test := range []struct {
		name   string
		offset int
		status string
	}{{"yesterday", -1, "overdue"}, {"today", 0, "upcoming"}, {"boundary", 30, "upcoming"}, {"later", 31, "current"}} {
		a, err := service.Upload(ctx, "tenant", tenant, test.name+".pdf", []byte("%PDF-1.4 expiry"), 0)
		require.NoError(t, err)
		date := time.Now().UTC().AddDate(0, 0, test.offset).Format("2006-01-02")
		require.NoError(t, service.UpdateDocument(ctx, a.StorageID, 0, org, models.DocumentUpdate{AttachmentType: "DOCUMENT", ExpiryDate: &date}))
		d, err := service.Document(ctx, a.StorageID, org)
		require.NoError(t, err)
		require.Equal(t, date, *d.ExpiryDate)
		require.Equal(t, test.status, d.ExpiryStatus)
	}
	_, count, err := service.Documents(ctx, org, models.DocumentFilter{Expiry: "upcoming"})
	require.NoError(t, err)
	require.Equal(t, 2, count)
	_, count, err = service.Documents(ctx, org, models.DocumentFilter{Expiry: "overdue"})
	require.NoError(t, err)
	require.Equal(t, 1, count)
	_, count, err = service.Documents(ctx, org+1, models.DocumentFilter{Expiry: "overdue"})
	require.NoError(t, err)
	require.Zero(t, count)
	docs, _, err := service.Documents(ctx, org, models.DocumentFilter{Expiry: "overdue"})
	require.NoError(t, err)
	invalid := "2026-02-30"
	require.Error(t, service.UpdateDocument(ctx, docs[0].ID, 0, org, models.DocumentUpdate{AttachmentType: "DOCUMENT", ExpiryDate: &invalid}))
	require.NoError(t, service.UpdateDocument(ctx, docs[0].ID, 0, org, models.DocumentUpdate{AttachmentType: "DOCUMENT"}))
	_, count, err = service.Documents(ctx, org, models.DocumentFilter{Expiry: "overdue"})
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestSharedAttachmentCleanupDeadlineBackoff(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	db.SetMaxOpenConns(1)
	repo := repositories.NewSharedAttachmentRepository(db)
	require.NoError(t, repo.StageObject(context.Background(), "local", "interrupted-upload"))
	_, err := db.Exec(`UPDATE attachment_cleanup SET available_at=NOW()-INTERVAL '1 minute'`)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	err = repo.Cleanup(ctx, func(ctx context.Context, location, key string) error {
		var one int
		if err := db.GetContext(ctx, &one, `SELECT 1`); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	var backedOff bool
	require.NoError(t, db.Get(&backedOff, `SELECT attempts=1 AND available_at>NOW() AND lease_token IS NULL FROM attachment_cleanup WHERE object_key='interrupted-upload'`))
	require.True(t, backedOff)
	require.NoError(t, repo.Cleanup(context.Background(), func(context.Context, string, string) error {
		t.Error("backoff must prevent immediate retry")
		return nil
	}))
}
