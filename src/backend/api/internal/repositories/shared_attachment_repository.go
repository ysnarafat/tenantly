package repositories

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"

	"github.com/jmoiron/sqlx"
	"github.com/ysnarafat/tenantly/internal/models"
)

type SharedAttachmentRepository struct{ db *sqlx.DB }

func NewSharedAttachmentRepository(db *sqlx.DB) *SharedAttachmentRepository {
	return &SharedAttachmentRepository{db: db}
}

func attachmentParent(kind string) (string, error) {
	switch kind {
	case "tenant":
		return "tenants", nil
	case "lease":
		return "leases", nil
	case "property":
		return "properties", nil
	case "building":
		return "buildings", nil
	case "unit":
		return "units", nil
	default:
		return "", fmt.Errorf("unsupported attachment entity")
	}
}

func (r *SharedAttachmentRepository) Reserve(ctx context.Context, kind string, parent int, name, contentType string, size int64, checksum, location, key string, userID int, requestKey string) (*models.Attachment, error) {
	table, err := attachmentParent(kind)
	if err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var orgID, count int
	// The parent lock serializes the count check and prevents deletion during reservation.
	if err = tx.GetContext(ctx, &orgID, `SELECT organization_id FROM `+table+` WHERE id=$1 FOR UPDATE`, parent); err != nil {
		return nil, err
	}
	if requestKey != "" {
		scope := fmt.Sprintf("attachment-upload:%d:%d:%s", orgID, userID, requestKey)
		if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, scope); err != nil {
			return nil, err
		}
		var receipt struct {
			EntityType   string `db:"entity_type"`
			EntityID     int    `db:"entity_id"`
			Filename     string `db:"filename"`
			SHA256       string `db:"sha256"`
			AttachmentID *int64 `db:"attachment_id"`
			LinkID       *int64 `db:"link_id"`
		}
		err = tx.GetContext(ctx, &receipt, `SELECT entity_type,entity_id,filename,sha256,attachment_id,link_id FROM attachment_upload_requests WHERE organization_id=$1 AND user_id=$2 AND request_key=$3`, orgID, userID, requestKey)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		if err == nil {
			if receipt.EntityType != kind || receipt.EntityID != parent || receipt.Filename != name || receipt.SHA256 != checksum {
				return nil, models.ErrAttachmentRequestConflict
			}
			if receipt.AttachmentID == nil || receipt.LinkID == nil {
				return nil, models.ErrAttachmentUploadRemoved
			}
			a, internalID, lookupErr := scanSharedAttachment(tx.QueryRowContext(ctx, sharedAttachmentSelect+` WHERE l.id=$1 AND a.status IN ('pending','ready')`, *receipt.LinkID))
			if lookupErr == sql.ErrNoRows {
				return nil, models.ErrAttachmentUploadRemoved
			}
			if lookupErr != nil {
				return nil, lookupErr
			}
			a.StorageID = internalID
			if err = tx.Commit(); err != nil {
				return nil, err
			}
			return a, nil
		}
	}
	if err = tx.GetContext(ctx, &count, `SELECT COUNT(*) FROM attachment_links WHERE organization_id=$1 AND entity_type=$2 AND entity_id=$3`, orgID, kind, parent); err != nil {
		return nil, err
	}
	if count >= 10 {
		return nil, fmt.Errorf("maximum 10 attachments allowed per record")
	}
	var duplicate bool
	if err = tx.GetContext(ctx, &duplicate, `SELECT EXISTS(SELECT 1 FROM attachment_links WHERE organization_id=$1 AND entity_type=$2 AND entity_id=$3 AND original_filename=$4)`, orgID, kind, parent, name); err != nil {
		return nil, err
	}
	if duplicate {
		return nil, models.ErrAttachmentDuplicate
	}
	var storedID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO attachments (organization_id,original_filename,content_type,file_size,sha256,storage_location_id,object_key,uploaded_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, orgID, name, contentType, size, checksum, location, key, sql.NullInt64{Int64: int64(userID), Valid: userID > 0}).Scan(&storedID); err != nil {
		return nil, err
	}
	var routeID int64
	if err = tx.QueryRowContext(ctx, `INSERT INTO attachment_links (attachment_id,organization_id,entity_type,entity_id,original_filename) VALUES ($1,$2,$3,$4,$5) RETURNING id`, storedID, orgID, kind, parent, name).Scan(&routeID); err != nil {
		return nil, err
	}
	if requestKey != "" {
		if _, err = tx.ExecContext(ctx, `INSERT INTO attachment_upload_requests (organization_id,user_id,request_key,entity_type,entity_id,filename,sha256,attachment_id,link_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, orgID, userID, requestKey, kind, parent, name, checksum, storedID, routeID); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	att := &models.Attachment{ID: routeID, StorageID: storedID, EntityType: kind, EntityID: parent, Filename: name, ContentType: contentType, FileSize: size}
	parentID := int64(parent)
	if kind == "tenant" {
		att.TenantID = &parentID
	}
	if kind == "lease" {
		att.LeaseID = &parentID
	}
	return att, nil
}

const sharedAttachmentSelect = `SELECT COALESCE(l.legacy_route_id,l.id), l.entity_type,l.entity_id,a.id,a.original_filename,a.content_type,a.file_size,a.created_at FROM attachment_links l JOIN attachments a ON a.id=l.attachment_id`

func scanSharedAttachment(row interface{ Scan(...interface{}) error }) (*models.Attachment, int64, error) {
	a := &models.Attachment{}
	var kind string
	var parent, internalID int64
	err := row.Scan(&a.ID, &kind, &parent, &internalID, &a.Filename, &a.ContentType, &a.FileSize, &a.UploadedAt)
	a.EntityType = kind
	a.EntityID = int(parent)
	if kind == "tenant" {
		a.TenantID = &parent
	}
	if kind == "lease" {
		a.LeaseID = &parent
	}
	return a, internalID, err
}
func (r *SharedAttachmentRepository) ByRoute(ctx context.Context, kind string, id int) (*models.Attachment, int64, error) {
	return scanSharedAttachment(r.db.QueryRowContext(ctx, sharedAttachmentSelect+` WHERE l.entity_type=$1 AND COALESCE(l.legacy_route_id,l.id)=$2 AND a.status='ready'`, kind, id))
}
func (r *SharedAttachmentRepository) List(ctx context.Context, kind string, parent int) ([]*models.Attachment, error) {
	rows, err := r.db.QueryContext(ctx, sharedAttachmentSelect+` WHERE l.entity_type=$1 AND l.entity_id=$2 AND a.status='ready' ORDER BY a.created_at,l.id`, kind, parent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]*models.Attachment, 0)
	for rows.Next() {
		a, _, err := scanSharedAttachment(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}
func (r *SharedAttachmentRepository) WithLocked(ctx context.Context, id int64, fn func(*models.StoredAttachment) error) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var a models.StoredAttachment
	if err = tx.GetContext(ctx, &a, `SELECT * FROM attachments WHERE id=$1 FOR UPDATE`, id); err != nil {
		return err
	}
	before := a
	if err = fn(&a); err != nil {
		return err
	}
	if reflect.DeepEqual(before, a) {
		return tx.Commit()
	}
	_, err = tx.ExecContext(ctx, `UPDATE attachments SET sha256=$2,storage_location_id=$3,object_key=$4,legacy_blob=$5,status=$6 WHERE id=$1`, a.ID, a.SHA256, a.Location, a.Key, a.LegacyBlob, a.Status)
	if err != nil {
		return err
	}
	if a.Location != nil {
		if _, err = tx.ExecContext(ctx, `DELETE FROM attachment_cleanup WHERE storage_location_id=$1 AND object_key=$2`, a.Location, a.Key); err != nil {
			return err
		}
	}
	if a.LegacyBlob == nil && a.Status == "ready" {
		if _, err = tx.ExecContext(ctx, `DELETE FROM tenant_attachments WHERE id IN (SELECT legacy_route_id FROM attachment_links WHERE attachment_id=$1 AND entity_type='tenant')`, a.ID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM lease_attachments WHERE id IN (SELECT legacy_route_id FROM attachment_links WHERE attachment_id=$1 AND entity_type='lease')`, a.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (r *SharedAttachmentRepository) Unlink(ctx context.Context, kind string, id int) error {
	// The DELETE trigger locks the file and marks an orphan for cleanup.
	result, err := r.db.ExecContext(ctx, `DELETE FROM attachment_links WHERE entity_type=$1 AND COALESCE(legacy_route_id,id)=$2`, kind, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return sql.ErrNoRows
	}
	return err
}
func (r *SharedAttachmentRepository) Cleanup(ctx context.Context, remove func(context.Context, string, string) error) error {
	// Pending entries are older than the maximum upload deadline before being reclaimed.
	_, err := r.db.ExecContext(ctx, `DELETE FROM attachments WHERE id IN (SELECT id FROM attachments WHERE status='deleting' OR (status='pending' AND created_at < NOW()-INTERVAL '1 hour') ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 100)`)
	if err != nil {
		return err
	}
	for range 100 {
		tx, err := r.db.BeginTxx(ctx, nil)
		if err != nil {
			return err
		}
		var id int64
		var location, key string
		err = tx.QueryRowContext(ctx, `SELECT id,storage_location_id,object_key FROM attachment_cleanup WHERE available_at <= NOW() ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id, &location, &key)
		if err == sql.ErrNoRows {
			tx.Rollback()
			return nil
		}
		if err != nil {
			tx.Rollback()
			return err
		}
		if err = remove(ctx, location, key); err != nil {
			// Back off this object so a failing provider cannot block other cleanup.
			if _, updateErr := tx.ExecContext(ctx, `UPDATE attachment_cleanup SET available_at=NOW()+INTERVAL '5 minutes',attempts=attempts+1 WHERE id=$1`, id); updateErr != nil {
				tx.Rollback()
				return updateErr
			}
			if commitErr := tx.Commit(); commitErr != nil {
				return commitErr
			}
			return err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM attachment_cleanup WHERE id=$1`, id); err != nil {
			tx.Rollback()
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
func (r *SharedAttachmentRepository) MigrationIDs(ctx context.Context, location string, after int64, limit int) ([]int64, error) {
	ids := []int64{}
	err := r.db.SelectContext(ctx, &ids, `SELECT id FROM attachments WHERE status='ready' AND id>$1 AND COALESCE(storage_location_id,'')<>$2 ORDER BY id LIMIT $3`, after, location, limit)
	return ids, err
}

func (r *SharedAttachmentRepository) StageObject(ctx context.Context, location, key string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO attachment_cleanup (storage_location_id,object_key) VALUES ($1,$2) ON CONFLICT (storage_location_id,object_key) DO UPDATE SET available_at=NOW()+INTERVAL '1 hour'`, location, key)
	return err
}

func (r *SharedAttachmentRepository) Abort(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM attachments WHERE id=$1 AND status='pending'`, id)
	return err
}
