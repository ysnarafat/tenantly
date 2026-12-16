package interfaces

import (
	"context"

	"github.com/ysnarafat/tenantly/internal/models"
)

type AttachmentChecklistRepositoryInterface interface {
	Requirements(context.Context, int, string) ([]models.AttachmentRequirement, error)
	CreateRequirement(context.Context, int, string, string) (*models.AttachmentRequirement, error)
	UpdateRequirement(context.Context, int64, int, string) error
	DeleteRequirement(context.Context, int64, int) error
	Checklist(context.Context, int, string, int) ([]*models.AttachmentChecklistItem, error)
	AssignRequirement(context.Context, int, string, int, int64, *int64) error
}

type AttachmentChecklistServiceInterface interface {
	Requirements(context.Context, int, string) ([]models.AttachmentRequirement, error)
	CreateRequirement(context.Context, int, int, string, string) (*models.AttachmentRequirement, error)
	UpdateRequirement(context.Context, int64, int, int, string) error
	DeleteRequirement(context.Context, int64, int, int) error
	Checklist(context.Context, int, string, int) (*models.AttachmentChecklist, error)
	AssignRequirement(context.Context, int, int, string, int, int64, *int64) error
}

// AttachmentChecklistFilesInterface supplies record authorization and scan policy
// without exposing storage providers or file lifecycle internals.
type AttachmentChecklistFilesInterface interface {
	ValidateParent(context.Context, string, int, int) error
	RequiresAttachmentScan() bool
}
