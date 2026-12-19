package repositories

import (
	"fmt"
	"github.com/jmoiron/sqlx"
	"github.com/ysnarafat/tenantly/internal/models"
)

type PropertyAssignmentRepository struct{ db *sqlx.DB }

func NewPropertyAssignmentRepository(db *sqlx.DB) *PropertyAssignmentRepository {
	return &PropertyAssignmentRepository{db: db}
}

// PropertyScope belongs to a single request. Predicates recheck active membership
// and current assignments, including revocations; IDs are trusted server integers.
type PropertyScope struct{ UserID, OrganizationID int }

func (s *PropertyScope) properties(column string) string {
	if s == nil {
		return "TRUE"
	}
	return fmt.Sprintf(`%s IN (SELECT a.property_id FROM property_manager_assignments a
  JOIN user_organization_roles m ON m.user_id = a.user_id AND m.organization_id = a.organization_id
  JOIN users manager ON manager.id = a.user_id
  WHERE a.user_id = %d AND a.organization_id = %d AND m.role = 'PropertyManager' AND manager.active = true)`, column, s.UserID, s.OrganizationID)
}
func (s *PropertyScope) units(column string) string {
	if s == nil {
		return "TRUE"
	}
	return column + " IN (SELECT scoped_unit.id FROM units scoped_unit WHERE " + s.properties("scoped_unit.property_id") + ")"
}
func (s *PropertyScope) tenants(column string) string {
	if s == nil {
		return "TRUE"
	}
	// Draft tenants are visible only to their creator until linked to a lease.
	return fmt.Sprintf(`(%s IN (SELECT scoped_lease.tenant_id FROM leases scoped_lease WHERE %s)
  OR %s IN (SELECT draft.id FROM tenants draft WHERE draft.created_by = %d AND draft.organization_id = %d
   AND NOT EXISTS (SELECT 1 FROM leases linked WHERE linked.tenant_id = draft.id)))`, column, s.units("scoped_lease.unit_id"), column, s.UserID, s.OrganizationID)
}
func (r *PropertyAssignmentRepository) ListManagers(propertyID, orgID int) ([]models.PropertyManagerAssignment, error) {
	var exists bool
	if err := r.db.Get(&exists, `SELECT EXISTS(SELECT 1 FROM properties WHERE id = $1 AND organization_id = $2)`, propertyID, orgID); err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("property not found")
	}
	managers := []models.PropertyManagerAssignment{}
	err := r.db.Select(&managers, `SELECT u.id AS user_id, u.username, u.email, (a.user_id IS NOT NULL) AS assigned
  FROM user_organization_roles m JOIN users u ON u.id = m.user_id
  LEFT JOIN property_manager_assignments a ON a.user_id = u.id AND a.organization_id = m.organization_id AND a.property_id = $1
  WHERE m.organization_id = $2 AND m.role = 'PropertyManager' AND u.active = true ORDER BY u.username, u.id`, propertyID, orgID)
	return managers, err
}
func (r *PropertyAssignmentRepository) Assign(propertyID, userID, orgID, assignedBy int) error {
	result, err := r.db.Exec(`INSERT INTO property_manager_assignments(property_id,user_id,organization_id,assigned_by)
  SELECT p.id, u.id, m.organization_id, $4 FROM properties p
  JOIN user_organization_roles m ON m.organization_id = p.organization_id
  JOIN users u ON u.id = m.user_id
  WHERE p.id = $1 AND u.id = $2 AND p.organization_id = $3 AND p.active = true AND u.active = true AND m.role = 'PropertyManager'
  ON CONFLICT (property_id,user_id) DO UPDATE SET assigned_by = EXCLUDED.assigned_by`, propertyID, userID, orgID, assignedBy)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("property or active property manager not found in organization")
	}
	return nil
}
func (r *PropertyAssignmentRepository) Unassign(propertyID, userID, orgID int) error {
	_, err := r.db.Exec(`DELETE FROM property_manager_assignments WHERE property_id = $1 AND user_id = $2 AND organization_id = $3`, propertyID, userID, orgID)
	return err
}
func (r *PropertyAssignmentRepository) CanAccessResource(userID, orgID int, resource string, resourceID int) (bool, error) {
	scope := &PropertyScope{UserID: userID, OrganizationID: orgID}
	var predicate, table string
	switch resource {
	case "property_id":
		table = "properties"
		predicate = scope.properties("resource.id")
	case "building_id":
		table = "buildings"
		predicate = scope.properties("resource.property_id")
	case "unit_id":
		table = "units"
		predicate = scope.properties("resource.property_id")
	case "lease_id":
		table = "leases"
		predicate = scope.units("resource.unit_id")
	case "payment_id":
		table = "payments"
		predicate = scope.properties("resource.property_id")
	case "tenant_id":
		table = "tenants"
		predicate = scope.tenants("resource.id")
	case "billing_run_id":
		table = "electricity_bill_runs"
		predicate = "resource.building_id IN (SELECT scoped_building.id FROM buildings scoped_building WHERE " + scope.properties("scoped_building.property_id") + ")"
	default:
		return false, fmt.Errorf("unsupported resource")
	}
	var allowed bool
	err := r.db.Get(&allowed, "SELECT EXISTS(SELECT 1 FROM "+table+" resource WHERE resource.id = $1 AND resource.organization_id = $2 AND "+predicate+")", resourceID, orgID)
	return allowed, err
}

func (s *PropertyScope) andProperties(column string) string {
	if s == nil {
		return ""
	}
	return " AND " + s.properties(column)
}
func (s *PropertyScope) andUnits(column string) string {
	if s == nil {
		return ""
	}
	return " AND " + s.units(column)
}
func (s *PropertyScope) andTenants(column string) string {
	if s == nil {
		return ""
	}
	return " AND " + s.tenants(column)
}
