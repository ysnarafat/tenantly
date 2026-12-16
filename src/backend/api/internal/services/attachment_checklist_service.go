package services

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
)

// Checklists describe paperwork supplied for a record. Assignment is explicit;
// it does not attest that a document's contents have been reviewed or approved.
type AttachmentChecklistService struct {
	repo  interfaces.AttachmentChecklistRepositoryInterface
	files interfaces.AttachmentChecklistFilesInterface
	audit interfaces.AuditServiceInterface
}

func NewAttachmentChecklistService(repo interfaces.AttachmentChecklistRepositoryInterface, files interfaces.AttachmentChecklistFilesInterface, audit interfaces.AuditServiceInterface) *AttachmentChecklistService {
	return &AttachmentChecklistService{repo: repo, files: files, audit: audit}
}
func checklistKind(kind string) error {
	if kind != "tenant" && kind != "lease" {
		return fmt.Errorf("checklists support tenants and leases")
	}
	return nil
}
func requirementName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || len([]rune(name)) < 1 || len([]rune(name)) > 100 || strings.ContainsFunc(name, unicode.IsControl) {
		return "", fmt.Errorf("requirement name must be 1 to 100 characters without control characters")
	}
	return name, nil
}
func (s *AttachmentChecklistService) log(user int, action string, id int64, details map[string]interface{}) {
	if s.audit == nil || user <= 0 {
		return
	}
	record := int(id)
	_ = s.audit.LogUserAction(user, action, "attachment_requirements", &record, nil, details)
}
func (s *AttachmentChecklistService) Requirements(ctx context.Context, org int, kind string) ([]models.AttachmentRequirement, error) {
	if err := checklistKind(kind); err != nil {
		return nil, err
	}
	return s.repo.Requirements(ctx, org, kind)
}
func (s *AttachmentChecklistService) CreateRequirement(ctx context.Context, org, user int, kind, name string) (*models.AttachmentRequirement, error) {
	if err := checklistKind(kind); err != nil {
		return nil, err
	}
	name, err := requirementName(name)
	if err != nil {
		return nil, err
	}
	d, err := s.repo.CreateRequirement(ctx, org, kind, name)
	if err == nil {
		s.log(user, "CREATE_ATTACHMENT_REQUIREMENT", d.ID, map[string]interface{}{"entity_type": kind, "name": name})
	}
	return d, err
}
func (s *AttachmentChecklistService) UpdateRequirement(ctx context.Context, id int64, org, user int, name string) error {
	name, err := requirementName(name)
	if err != nil {
		return err
	}
	if err = s.repo.UpdateRequirement(ctx, id, org, name); err != nil {
		return err
	}
	s.log(user, "UPDATE_ATTACHMENT_REQUIREMENT", id, map[string]interface{}{"name": name})
	return nil
}
func (s *AttachmentChecklistService) DeleteRequirement(ctx context.Context, id int64, org, user int) error {
	if err := s.repo.DeleteRequirement(ctx, id, org); err != nil {
		return err
	}
	s.log(user, "DELETE_ATTACHMENT_REQUIREMENT", id, nil)
	return nil
}
func (s *AttachmentChecklistService) Checklist(ctx context.Context, org int, kind string, parent int) (*models.AttachmentChecklist, error) {
	if err := checklistKind(kind); err != nil {
		return nil, err
	}
	if err := s.files.ValidateParent(ctx, kind, parent, org); err != nil {
		return nil, err
	}
	items, err := s.repo.Checklist(ctx, org, kind, parent)
	if err != nil {
		return nil, err
	}
	result := &models.AttachmentChecklist{Configured: len(items) > 0, Required: len(items), Items: items}
	for _, item := range items {
		if item.AttachmentID != nil && s.files.RequiresAttachmentScan() && item.ScannedAt == nil {
			item.Status = "needs_scan"
		}
		if item.Status == "provided" {
			result.Provided++
		}
	}
	result.Complete = result.Configured && result.Provided == result.Required
	return result, nil
}
func (s *AttachmentChecklistService) AssignRequirement(ctx context.Context, org, user int, kind string, parent int, requirement int64, routeID *int64) error {
	if err := checklistKind(kind); err != nil {
		return err
	}
	if parent <= 0 || requirement <= 0 || (routeID != nil && *routeID <= 0) {
		return fmt.Errorf("invalid checklist assignment")
	}
	if err := s.files.ValidateParent(ctx, kind, parent, org); err != nil {
		return err
	}
	if err := s.repo.AssignRequirement(ctx, org, kind, parent, requirement, routeID); err != nil {
		return err
	}
	details := map[string]interface{}{"entity_type": kind, "entity_id": parent, "attachment_id": routeID}
	s.log(user, "ASSIGN_ATTACHMENT_REQUIREMENT", requirement, details)
	return nil
}
