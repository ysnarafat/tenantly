package repositories

import (
	"fmt"
	"github.com/jmoiron/sqlx"
	"github.com/ysnarafat/tenantly/internal/models"
	"strconv"
	"strings"
)

type DocumentRepository struct{ db *sqlx.DB }

func NewDocumentRepository(db *sqlx.DB) *DocumentRepository { return &DocumentRepository{db: db} }
func documentScope(managerID, orgID int) *PropertyScope {
	if managerID == 0 {
		return nil
	}
	return &PropertyScope{UserID: managerID, OrganizationID: orgID}
}

// Explicit source queries keep legacy lease/tenant uploads visible without
// moving bytes or changing their existing entity-specific download URLs.
func documentSources(scope *PropertyScope) string {
	return `SELECT 'tenant_' || a.id::text AS id, 'tenant'::text AS entity_type, a.tenant_id AS entity_id, t.organization_id,
 a.file_name,a.content_type,a.file_size,a.uploaded_at FROM tenant_attachments a JOIN tenants t ON t.id=a.tenant_id WHERE ` + scope.tenants("t.id") + `
 UNION ALL SELECT 'lease_' || a.id::text,'lease',a.lease_id,l.organization_id,a.file_name,a.content_type,a.file_size,a.uploaded_at
 FROM lease_attachments a JOIN leases l ON l.id=a.lease_id WHERE ` + scope.units("l.unit_id") + `
 UNION ALL SELECT 'portfolio_' || a.id::text,'property',a.property_id,p.organization_id,a.file_name,a.content_type,a.file_size,a.uploaded_at
 FROM portfolio_attachments a JOIN properties p ON p.id=a.property_id WHERE ` + scope.properties("p.id") + `
 UNION ALL SELECT 'portfolio_' || a.id::text,'building',a.building_id,b.organization_id,a.file_name,a.content_type,a.file_size,a.uploaded_at
 FROM portfolio_attachments a JOIN buildings b ON b.id=a.building_id WHERE ` + scope.properties("b.property_id")
}

const documentProjection = `id,entity_type,entity_id,file_name,content_type,file_size,uploaded_at AS created_at,
 CASE WHEN content_type LIKE 'image/%' THEN 'PHOTO' ELSE 'DOCUMENT' END AS attachment_type, 'ACTIVE' AS status`

func (r *DocumentRepository) List(orgID, managerID int, entityType string, entityID int) ([]models.Document, error) {
	documents := []models.Document{}
	query := `SELECT ` + documentProjection + ` FROM (` + documentSources(documentScope(managerID, orgID)) + `) documents
 WHERE organization_id=$1 AND ($2='' OR entity_type=$2) AND ($3=0 OR entity_id=$3) ORDER BY uploaded_at DESC,id DESC`
	err := r.db.Select(&documents, query, orgID, entityType, entityID)
	return documents, err
}
func documentLocation(ref string) (table string, id int, err error) {
	prefix, raw, ok := strings.Cut(ref, "_")
	if !ok {
		return "", 0, fmt.Errorf("invalid document ID")
	}
	switch prefix {
	case "tenant":
		table = "tenant_attachments"
	case "lease":
		table = "lease_attachments"
	case "portfolio":
		table = "portfolio_attachments"
	default:
		return "", 0, fmt.Errorf("invalid document ID")
	}
	id, err = strconv.Atoi(raw)
	if err != nil || id < 1 {
		return "", 0, fmt.Errorf("invalid document ID")
	}
	return table, id, nil
}
func (r *DocumentRepository) Get(ref string, orgID, managerID int) (*models.Document, []byte, error) {
	table, id, err := documentLocation(ref)
	if err != nil {
		return nil, nil, err
	}
	var document models.Document
	query := `SELECT ` + documentProjection + ` FROM (` + documentSources(documentScope(managerID, orgID)) + `) documents WHERE organization_id=$1 AND id=$2`
	if err := r.db.Get(&document, query, orgID, ref); err != nil {
		return nil, nil, err
	}
	var data []byte
	err = r.db.Get(&data, "SELECT blob FROM "+table+" WHERE id=$1", id)
	return &document, data, err
}
func (r *DocumentRepository) Create(entityType string, entityID int, fileName, contentType string, data []byte, uploadedBy int) (string, error) {
	var id int
	var err error
	var prefix string
	switch entityType {
	case "tenant", "lease":
		prefix = entityType
		err = r.db.QueryRow("INSERT INTO "+entityType+"_attachments ("+entityType+"_id,file_name,content_type,file_size,blob) VALUES($1,$2,$3,$4,$5) RETURNING id", entityID, fileName, contentType, len(data), data).Scan(&id)
	case "property", "building":
		prefix = "portfolio"
		err = r.db.QueryRow("INSERT INTO portfolio_attachments ("+entityType+"_id,file_name,content_type,file_size,blob,uploaded_by) VALUES($1,$2,$3,$4,$5,$6) RETURNING id", entityID, fileName, contentType, len(data), data, uploadedBy).Scan(&id)
	default:
		return "", fmt.Errorf("unsupported attachment target")
	}
	return prefix + "_" + strconv.Itoa(id), err
}
func (r *DocumentRepository) Delete(ref string) error {
	table, id, err := documentLocation(ref)
	if err != nil {
		return err
	}
	_, err = r.db.Exec("DELETE FROM "+table+" WHERE id=$1", id)
	return err
}
func (r *DocumentRepository) CanAccessEntity(entityType string, entityID, orgID, managerID int) (bool, error) {
	resources := map[string]string{"property": "properties", "building": "buildings", "tenant": "tenants", "lease": "leases"}
	table, ok := resources[entityType]
	if !ok {
		return false, fmt.Errorf("unsupported attachment target")
	}
	if managerID > 0 {
		return NewPropertyAssignmentRepository(r.db).CanAccessResource(managerID, orgID, entityType+"_id", entityID)
	}
	var exists bool
	err := r.db.Get(&exists, "SELECT EXISTS(SELECT 1 FROM "+table+" WHERE id=$1 AND organization_id=$2)", entityID, orgID)
	return exists, err
}
func (r *DocumentRepository) Targets(entityType string, orgID, managerID int) ([]models.DocumentTarget, error) {
	scope := documentScope(managerID, orgID)
	var query string
	switch entityType {
	case "property":
		query = `SELECT id,property_name AS name FROM properties WHERE active=true AND ` + scope.properties("properties.id")
	case "building":
		query = `SELECT id,building_name || ' (' || building_code || ')' AS name FROM buildings WHERE active_status=true AND ` + scope.properties("buildings.property_id")
	case "tenant":
		query = `SELECT id,name FROM tenants WHERE active=true AND ` + scope.tenants("tenants.id")
	case "lease":
		query = `SELECT l.id,t.name || ' / ' || u.unit_number AS name FROM leases l JOIN tenants t ON t.id=l.tenant_id JOIN units u ON u.id=l.unit_id WHERE l.active=true AND ` + scope.units("l.unit_id")
	default:
		return nil, fmt.Errorf("unsupported attachment target")
	}
	orgColumn := "organization_id"
	if entityType == "lease" {
		orgColumn = "l.organization_id"
	}
	targets := []models.DocumentTarget{}
	err := r.db.Select(&targets, query+" AND "+orgColumn+"=$1 ORDER BY name,id", orgID)
	return targets, err
}
