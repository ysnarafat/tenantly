package services

import "github.com/ysnarafat/tenantly/internal/interfaces"
import "github.com/ysnarafat/tenantly/internal/models"

type PropertyAssignmentService struct {
	repo  interfaces.PropertyAssignmentRepository
	audit interfaces.AuditServiceInterface
}

func NewPropertyAssignmentService(repo interfaces.PropertyAssignmentRepository, audit interfaces.AuditServiceInterface) *PropertyAssignmentService {
	return &PropertyAssignmentService{repo: repo, audit: audit}
}
func (s *PropertyAssignmentService) List(propertyID, orgID int) ([]models.PropertyManagerAssignment, error) {
	return s.repo.ListManagers(propertyID, orgID)
}
func (s *PropertyAssignmentService) Set(propertyID, userID, orgID, actorID int, assign bool) error {
	var err error
	action := "PROPERTY_MANAGER_ASSIGNED"
	if assign {
		err = s.repo.Assign(propertyID, userID, orgID, actorID)
	} else {
		action = "PROPERTY_MANAGER_UNASSIGNED"
		err = s.repo.Unassign(propertyID, userID, orgID)
	}
	if err != nil {
		return err
	}
	if s.audit != nil {
		_ = s.audit.LogUserAction(actorID, action, "property_manager_assignments", &propertyID, nil, map[string]any{"user_id": userID, "organization_id": orgID})
	}
	return nil
}
