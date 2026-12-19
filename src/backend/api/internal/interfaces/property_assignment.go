package interfaces

import "github.com/ysnarafat/tenantly/internal/models"

type PropertyAssignmentRepository interface {
	ListManagers(propertyID, orgID int) ([]models.PropertyManagerAssignment, error)
	Assign(propertyID, userID, orgID, assignedBy int) error
	Unassign(propertyID, userID, orgID int) error
	CanAccessResource(userID, orgID int, resource string, resourceID int) (bool, error)
}
