package repositories

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"time"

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
	case "payment_transaction":
		return "payment_transactions", nil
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
	parentQuery := `SELECT organization_id FROM ` + table + ` WHERE id=$1 FOR UPDATE`
	if kind == "payment_transaction" {
		parentQuery = `SELECT p.organization_id FROM payment_transactions t JOIN payments p ON p.id=t.payment_id WHERE t.id=$1 FOR UPDATE OF t,p`
	}
	if err = tx.GetContext(ctx, &orgID, parentQuery, parent); err != nil {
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
	if err = tx.QueryRowContext(ctx, `INSERT INTO attachments (organization_id,original_filename,content_type,file_size,sha256,storage_location_id,object_key,uploaded_by,attachment_type) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,CASE WHEN $9='payment_transaction' THEN 'RECEIPT' WHEN $3::varchar LIKE 'image/%' THEN 'PHOTO' ELSE 'DOCUMENT' END) RETURNING id`, orgID, name, contentType, size, checksum, location, key, sql.NullInt64{Int64: int64(userID), Valid: userID > 0}, kind).Scan(&storedID); err != nil {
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
	if userID > 0 {
		att.UploadedBy = &userID
	}
	parentID := int64(parent)
	if kind == "tenant" {
		att.TenantID = &parentID
	}
	if kind == "lease" {
		att.LeaseID = &parentID
	}
	return att, nil
}

const sharedAttachmentSelect = `SELECT COALESCE(l.legacy_route_id,l.id), l.entity_type,l.entity_id,a.id,a.original_filename,a.content_type,a.file_size,a.created_at,a.uploaded_by FROM attachment_links l JOIN attachments a ON a.id=l.attachment_id`

func scanSharedAttachment(row interface{ Scan(...interface{}) error }) (*models.Attachment, int64, error) {
	a := &models.Attachment{}
	var kind string
	var parent, internalID int64
	err := row.Scan(&a.ID, &kind, &parent, &internalID, &a.Filename, &a.ContentType, &a.FileSize, &a.UploadedAt, &a.UploadedBy)
	a.StorageID = internalID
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

// Claim grants a bounded operation lease without retaining a database connection.
func (r *SharedAttachmentRepository) Claim(ctx context.Context, id int64, token string) (*models.StoredAttachment, error) {
	var a models.StoredAttachment
	err := r.db.GetContext(ctx, &a, `UPDATE attachments SET operation_token=$2,operation_expires_at=NOW()+INTERVAL '5 minutes' WHERE id=$1 AND status IN ('pending','ready') AND (operation_token IS NULL OR operation_expires_at<NOW()) RETURNING *`, id, token)
	if err == sql.ErrNoRows {
		current, lookupErr := r.Stored(ctx, id)
		if lookupErr != nil {
			return nil, lookupErr
		}
		if current.Status == "deleting" {
			return nil, models.ErrAttachmentUploadRemoved
		}
		return nil, models.ErrAttachmentBusy
	}
	return &a, err
}
func (r *SharedAttachmentRepository) Stored(ctx context.Context, id int64) (*models.StoredAttachment, error) {
	var a models.StoredAttachment
	err := r.db.GetContext(ctx, &a, `SELECT * FROM attachments WHERE id=$1`, id)
	return &a, err
}
func (r *SharedAttachmentRepository) Release(ctx context.Context, id int64, token string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE attachments SET operation_token=NULL,operation_expires_at=NULL WHERE id=$1 AND operation_token=$2`, id, token)
	return err
}
func (r *SharedAttachmentRepository) Complete(ctx context.Context, a *models.StoredAttachment, token string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE attachments SET sha256=$3,storage_location_id=$4,object_key=$5,legacy_blob=$6,status='ready',operation_token=NULL,operation_expires_at=NULL,scanned_at=$7 WHERE id=$1 AND operation_token=$2 AND operation_expires_at>NOW() AND status IN ('pending','ready')`, a.ID, token, a.SHA256, a.Location, a.Key, a.LegacyBlob, a.ScannedAt)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return models.ErrAttachmentUploadRemoved
	}
	if a.Location != nil {
		if _, err = tx.ExecContext(ctx, `DELETE FROM attachment_cleanup WHERE storage_location_id=$1 AND object_key=$2`, a.Location, a.Key); err != nil {
			return err
		}
	}
	if a.LegacyBlob == nil {
		for _, kind := range []string{"tenant", "lease", "payment_transaction"} {
			table := kind + "_attachments"
			if _, err = tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id IN (SELECT legacy_route_id FROM attachment_links WHERE attachment_id=$1 AND entity_type=$2)`, a.ID, kind); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
func (r *SharedAttachmentRepository) Unlink(ctx context.Context, kind string, id int) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var internalID int64
	err = tx.QueryRowContext(ctx, `SELECT a.id FROM attachments a JOIN attachment_links l ON l.attachment_id=a.id WHERE l.entity_type=$1 AND COALESCE(l.legacy_route_id,l.id)=$2 FOR UPDATE OF a`, kind, id).Scan(&internalID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM attachment_links WHERE entity_type=$1 AND COALESCE(legacy_route_id,id)=$2`, kind, id)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *SharedAttachmentRepository) Cleanup(ctx context.Context, remove func(context.Context, string, string) error) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM attachments WHERE id IN (SELECT id FROM attachments WHERE (status='deleting' OR (status='pending' AND created_at<NOW()-INTERVAL '1 hour')) AND (operation_token IS NULL OR operation_expires_at<NOW()) ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 100)`)
	if err != nil {
		return err
	}
	var failures error
	for range 100 {
		if ctx.Err() != nil {
			return errors.Join(failures, ctx.Err())
		}
		var id int64
		var location, key string
		token := rand.Text()
		// The claim commits before contacting storage. A crashed worker's job becomes
		// available again after the lease expires.
		err = r.db.QueryRowContext(ctx, `UPDATE attachment_cleanup q SET lease_token=$1,available_at=NOW()+INTERVAL '5 minutes',attempts=attempts+1 WHERE id=(SELECT c.id FROM attachment_cleanup c WHERE c.available_at<=NOW() AND NOT EXISTS (SELECT 1 FROM attachments a WHERE a.storage_location_id=c.storage_location_id AND a.object_key=c.object_key) ORDER BY c.id FOR UPDATE SKIP LOCKED LIMIT 1) RETURNING id,storage_location_id,object_key`, token).Scan(&id, &location, &key)
		if err == sql.ErrNoRows {
			return failures
		}
		if err != nil {
			return errors.Join(failures, err)
		}
		operationCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		removeErr := remove(operationCtx, location, key)
		cancel()
		// Persist the result even when the deletion exhausted its caller's deadline.
		resultCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
		if removeErr == nil {
			_, err = r.db.ExecContext(resultCtx, `DELETE FROM attachment_cleanup WHERE id=$1 AND lease_token=$2`, id, token)
		} else {
			_, err = r.db.ExecContext(resultCtx, `UPDATE attachment_cleanup SET lease_token=NULL,available_at=NOW()+INTERVAL '5 minutes' WHERE id=$1 AND lease_token=$2`, id, token)
		}
		done()
		failures = errors.Join(failures, removeErr, err)
	}
	return failures
}
func (r *SharedAttachmentRepository) MigrationIDs(ctx context.Context, location string, after int64, limit int) ([]int64, error) {
	ids := []int64{}
	err := r.db.SelectContext(ctx, &ids, `SELECT id FROM attachments WHERE status='ready' AND id>$1 AND (COALESCE(storage_location_id,'')<>$2 OR scanned_at IS NULL) ORDER BY id LIMIT $3`, after, location, limit)
	return ids, err
}

func (r *SharedAttachmentRepository) StageObject(ctx context.Context, location, key string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO attachment_cleanup (storage_location_id,object_key) VALUES ($1,$2) ON CONFLICT (storage_location_id,object_key) DO UPDATE SET available_at=NOW()+INTERVAL '1 hour'`, location, key)
	return err
}

func (r *SharedAttachmentRepository) Abort(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM attachments WHERE id=$1 AND status='pending' AND (operation_token IS NULL OR operation_expires_at<NOW())`, id)
	return err
}
