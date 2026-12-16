package repositories

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lib/pq"
	"github.com/ysnarafat/tenantly/internal/models"
)

func targetQuery(kind string) (string, error) {
	switch kind {
	case "tenant":
		return `SELECT id,name||' (#'||id||')' AS label,organization_id FROM tenants`, nil
	case "lease":
		return `SELECT l.id,'Lease #'||l.id||' — '||t.name||' / '||u.unit_number AS label,l.organization_id FROM leases l JOIN tenants t ON t.id=l.tenant_id JOIN units u ON u.id=l.unit_id`, nil
	case "property":
		return `SELECT id,property_name||' — '||property_code AS label,organization_id FROM properties`, nil
	case "building":
		return `SELECT id,building_name||' — '||building_code AS label,organization_id FROM buildings`, nil
	case "unit":
		return `SELECT u.id,b.building_name||' / '||u.unit_number AS label,u.organization_id FROM units u JOIN buildings b ON b.id=u.building_id`, nil
	case "payment_transaction":
		return `SELECT t.id,COALESCE(NULLIF(t.receipt_number,''),'Transaction #'||t.id)||' — '||t.payment_date AS label,p.organization_id FROM payment_transactions t JOIN payments p ON p.id=t.payment_id`, nil
	default:
		return "", fmt.Errorf("unsupported attachment entity")
	}
}
func (r *SharedAttachmentRepository) ParentOrg(ctx context.Context, kind string, id int) (int, error) {
	query, err := targetQuery(kind)
	if err != nil {
		return 0, err
	}
	var org int
	err = r.db.GetContext(ctx, &org, `SELECT organization_id FROM (`+query+`) target WHERE id=$1`, id)
	return org, err
}
func (r *SharedAttachmentRepository) PaymentParent(ctx context.Context, id, paymentID, orgID int) error {
	var found bool
	err := r.db.GetContext(ctx, &found, `SELECT EXISTS(SELECT 1 FROM payment_transactions t JOIN payments p ON p.id=t.payment_id WHERE t.id=$1 AND p.id=$2 AND p.organization_id=$3)`, id, paymentID, orgID)
	if err != nil {
		return err
	}
	if !found {
		return sql.ErrNoRows
	}
	return nil
}
func (r *SharedAttachmentRepository) Targets(ctx context.Context, kind, search string, orgID int) ([]models.AttachmentTarget, error) {
	query, err := targetQuery(kind)
	if err != nil {
		return nil, err
	}
	targets := []models.AttachmentTarget{}
	err = r.db.SelectContext(ctx, &targets, `SELECT id,label FROM (`+query+`) target WHERE organization_id=$1 AND ($2='' OR label ILIKE '%'||$2||'%' OR id::text=$2) ORDER BY label,id LIMIT 50`, orgID, search)
	return targets, err
}

const expiryStatusSQL = `CASE WHEN expires_on IS NULL THEN 'none' WHEN expires_on<(NOW() AT TIME ZONE 'UTC')::date THEN 'overdue' WHEN expires_on<=(NOW() AT TIME ZONE 'UTC')::date+30 THEN 'upcoming' ELSE 'current' END`
const documentColumns = `expires_on::text AS expiry_date,` + expiryStatusSQL + ` AS expiry_status,id,original_filename,content_type,file_size,attachment_type,description,tags,uploaded_by,created_at,scanned_at`

func (r *SharedAttachmentRepository) documentLinks(ctx context.Context, documents []*models.Document, orgID int) error {
	if len(documents) == 0 {
		return nil
	}
	ids := make([]int64, len(documents))
	byID := make(map[int64]*models.Document, len(documents))
	for i, d := range documents {
		ids[i] = d.ID
		byID[d.ID] = d
		d.Links = []models.AttachmentLink{}
	}
	rows, err := r.db.QueryContext(ctx, `SELECT l.attachment_id,COALESCE(l.legacy_route_id,l.id),l.entity_type,l.entity_id,COALESCE(
 CASE l.entity_type WHEN 'tenant' THEN t.name WHEN 'property' THEN p.property_name WHEN 'building' THEN b.building_name WHEN 'unit' THEN u.unit_number WHEN 'lease' THEN 'Lease #'||l.entity_id WHEN 'payment_transaction' THEN 'Transaction #'||l.entity_id END,l.entity_type||' #'||l.entity_id)
 FROM attachment_links l
 LEFT JOIN tenants t ON l.entity_type='tenant' AND t.id=l.entity_id AND t.organization_id=l.organization_id
 LEFT JOIN properties p ON l.entity_type='property' AND p.id=l.entity_id AND p.organization_id=l.organization_id
 LEFT JOIN buildings b ON l.entity_type='building' AND b.id=l.entity_id AND b.organization_id=l.organization_id
 LEFT JOIN units u ON l.entity_type='unit' AND u.id=l.entity_id AND u.organization_id=l.organization_id
 WHERE l.organization_id=$1 AND l.attachment_id=ANY($2) ORDER BY l.id`, orgID, pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var link models.AttachmentLink
		if err = rows.Scan(&id, &link.ID, &link.EntityType, &link.EntityID, &link.Label); err != nil {
			return err
		}
		byID[id].Links = append(byID[id].Links, link)
	}
	return rows.Err()
}
func (r *SharedAttachmentRepository) Documents(ctx context.Context, orgID int, filter models.DocumentFilter) ([]*models.Document, int, error) {
	where := ` WHERE organization_id=$1 AND status='ready' AND ($2='' OR original_filename ILIKE '%'||$2||'%' OR description ILIKE '%'||$2||'%' OR tags ILIKE '%'||$2||'%') AND ($3='' OR attachment_type=$3) AND ($4='' OR EXISTS(SELECT 1 FROM attachment_links l WHERE l.attachment_id=attachments.id AND l.entity_type=$4 AND ($5=0 OR l.entity_id=$5)))`
	where += ` AND ($6='' OR ` + expiryStatusSQL + `=$6)`
	args := []interface{}{orgID, filter.Search, filter.Type, filter.EntityType, filter.EntityID, filter.Expiry}
	var total int
	if err := r.db.GetContext(ctx, &total, `SELECT COUNT(*) FROM attachments`+where, args...); err != nil {
		return nil, 0, err
	}
	documents := []*models.Document{}
	args = append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)
	if err := r.db.SelectContext(ctx, &documents, `SELECT `+documentColumns+` FROM attachments`+where+` ORDER BY created_at DESC,id DESC LIMIT $7 OFFSET $8`, args...); err != nil {
		return nil, 0, err
	}
	err := r.documentLinks(ctx, documents, orgID)
	return documents, total, err
}
func (r *SharedAttachmentRepository) Document(ctx context.Context, id int64, orgID int) (*models.Document, error) {
	var d models.Document
	err := r.db.GetContext(ctx, &d, `SELECT `+documentColumns+` FROM attachments WHERE id=$1 AND organization_id=$2 AND status='ready'`, id, orgID)
	if err != nil {
		return nil, err
	}
	err = r.documentLinks(ctx, []*models.Document{&d}, orgID)
	return &d, err
}
func (r *SharedAttachmentRepository) UpdateDocument(ctx context.Context, id int64, orgID int, update models.DocumentUpdate) error {
	result, err := r.db.ExecContext(ctx, `UPDATE attachments SET attachment_type=$3,description=$4,tags=$5,expires_on=$6::date WHERE id=$1 AND organization_id=$2 AND status='ready'`, id, orgID, update.AttachmentType, update.Description, update.Tags, update.ExpiryDate)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return sql.ErrNoRows
	}
	return err
}
func (r *SharedAttachmentRepository) DeleteDocument(ctx context.Context, id int64, orgID int) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var found int64
	if err = tx.GetContext(ctx, &found, `SELECT id FROM attachments WHERE id=$1 AND organization_id=$2 AND status='ready' FOR UPDATE`, id, orgID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM attachment_links WHERE attachment_id=$1`, id); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *SharedAttachmentRepository) Link(ctx context.Context, id int64, orgID int, kind string, parent int) (*models.Attachment, error) {
	table, err := attachmentParent(kind)
	if err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var owner int
	query := `SELECT organization_id FROM ` + table + ` WHERE id=$1 FOR UPDATE`
	if kind == "payment_transaction" {
		query = `SELECT p.organization_id FROM payment_transactions t JOIN payments p ON p.id=t.payment_id WHERE t.id=$1 FOR UPDATE OF t,p`
	}
	if err = tx.GetContext(ctx, &owner, query, parent); err != nil {
		return nil, err
	}
	if owner != orgID {
		return nil, sql.ErrNoRows
	}
	var name string
	if err = tx.GetContext(ctx, &name, `SELECT original_filename FROM attachments WHERE id=$1 AND organization_id=$2 AND status='ready' FOR UPDATE`, id, orgID); err != nil {
		return nil, err
	}
	var existing int
	if err = tx.GetContext(ctx, &existing, `SELECT COUNT(*) FROM attachment_links WHERE attachment_id=$1 AND entity_type=$2 AND entity_id=$3`, id, kind, parent); err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, models.ErrAttachmentDuplicate
	}
	var count int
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
	var routeID int
	if err = tx.QueryRowContext(ctx, `INSERT INTO attachment_links (attachment_id,organization_id,entity_type,entity_id,original_filename) VALUES ($1,$2,$3,$4,$5) RETURNING id`, id, orgID, kind, parent, name).Scan(&routeID); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	a, _, err := r.ByRoute(ctx, kind, routeID)
	return a, err
}

func (r *SharedAttachmentRepository) PaymentID(ctx context.Context, id, orgID int) (int, error) {
	var paymentID int
	err := r.db.GetContext(ctx, &paymentID, `SELECT p.id FROM payment_transactions t JOIN payments p ON p.id=t.payment_id WHERE t.id=$1 AND p.organization_id=$2`, id, orgID)
	return paymentID, err
}
