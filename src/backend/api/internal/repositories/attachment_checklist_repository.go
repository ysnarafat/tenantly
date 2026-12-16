package repositories

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/ysnarafat/tenantly/internal/models"
)

type AttachmentChecklistRepository struct{ db *sqlx.DB }

func NewAttachmentChecklistRepository(db *sqlx.DB) *AttachmentChecklistRepository {
	return &AttachmentChecklistRepository{db: db}
}
func requirementError(err error) error {
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23505" {
		return models.ErrAttachmentRequirementDuplicate
	}
	return err
}
func (r *AttachmentChecklistRepository) Requirements(ctx context.Context, org int, kind string) ([]models.AttachmentRequirement, error) {
	rows := []models.AttachmentRequirement{}
	err := r.db.SelectContext(ctx, &rows, `SELECT id,entity_type,name FROM attachment_requirements WHERE organization_id=$1 AND entity_type=$2 ORDER BY id`, org, kind)
	return rows, err
}
func (r *AttachmentChecklistRepository) CreateRequirement(ctx context.Context, org int, kind, name string) (*models.AttachmentRequirement, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var found, count int
	if err = tx.GetContext(ctx, &found, `SELECT id FROM organizations WHERE id=$1 FOR UPDATE`, org); err != nil {
		return nil, err
	}
	if err = tx.GetContext(ctx, &count, `SELECT COUNT(*) FROM attachment_requirements WHERE organization_id=$1 AND entity_type=$2`, org, kind); err != nil {
		return nil, err
	}
	if count >= 20 {
		return nil, models.ErrAttachmentRequirementLimit
	}
	d := &models.AttachmentRequirement{EntityType: kind, Name: name}
	if err = tx.QueryRowContext(ctx, `INSERT INTO attachment_requirements (organization_id,entity_type,name) VALUES ($1,$2,$3) RETURNING id`, org, kind, name).Scan(&d.ID); err != nil {
		return nil, requirementError(err)
	}
	return d, tx.Commit()
}
func (r *AttachmentChecklistRepository) UpdateRequirement(ctx context.Context, id int64, org int, name string) error {
	result, err := r.db.ExecContext(ctx, `UPDATE attachment_requirements SET name=$3 WHERE id=$1 AND organization_id=$2`, id, org, name)
	if err != nil {
		return requirementError(err)
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return sql.ErrNoRows
	}
	return err
}
func (r *AttachmentChecklistRepository) DeleteRequirement(ctx context.Context, id int64, org int) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM attachment_requirements WHERE id=$1 AND organization_id=$2`, id, org)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return sql.ErrNoRows
	}
	return err
}
func (r *AttachmentChecklistRepository) Checklist(ctx context.Context, org int, kind string, parent int) ([]*models.AttachmentChecklistItem, error) {
	items := []*models.AttachmentChecklistItem{}
	err := r.db.SelectContext(ctx, &items, `SELECT r.id,r.entity_type,r.name,
 CASE WHEN a.id IS NOT NULL THEN COALESCE(l.legacy_route_id,l.id) END AS attachment_id,
 a.original_filename AS file_name,a.expires_on::text AS expiry_date,a.scanned_at,
 CASE WHEN a.id IS NULL THEN 'missing' WHEN a.expires_on<(NOW() AT TIME ZONE 'UTC')::date THEN 'expired' ELSE 'provided' END AS status
 FROM attachment_requirements r
 LEFT JOIN attachment_requirement_assignments m ON m.requirement_id=r.id AND m.organization_id=r.organization_id AND m.entity_id=$3
 LEFT JOIN attachment_links l ON l.id=m.link_id AND l.organization_id=r.organization_id
 LEFT JOIN attachments a ON a.id=l.attachment_id AND a.organization_id=r.organization_id AND a.status='ready'
 WHERE r.organization_id=$1 AND r.entity_type=$2 ORDER BY r.id`, org, kind, parent)
	return items, err
}
func (r *AttachmentChecklistRepository) AssignRequirement(ctx context.Context, org int, kind string, parent int, requirement int64, routeID *int64) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var found int64
	if err = tx.GetContext(ctx, &found, `SELECT id FROM attachment_requirements WHERE id=$1 AND organization_id=$2 AND entity_type=$3 FOR KEY SHARE`, requirement, org, kind); err != nil {
		return err
	}
	if routeID == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM attachment_requirement_assignments WHERE requirement_id=$1 AND organization_id=$2 AND entity_type=$3 AND entity_id=$4`, requirement, org, kind, parent)
	} else {
		var link int64
		if err = tx.GetContext(ctx, &link, `SELECT l.id FROM attachment_links l JOIN attachments a ON a.id=l.attachment_id AND a.organization_id=l.organization_id WHERE l.organization_id=$1 AND l.entity_type=$2 AND l.entity_id=$3 AND COALESCE(l.legacy_route_id,l.id)=$4 AND a.status='ready' FOR KEY SHARE OF l,a`, org, kind, parent, *routeID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO attachment_requirement_assignments (requirement_id,organization_id,entity_type,entity_id,link_id) VALUES ($1,$2,$3,$4,$5) ON CONFLICT (requirement_id,entity_id) DO UPDATE SET link_id=EXCLUDED.link_id`, requirement, org, kind, parent, link)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
