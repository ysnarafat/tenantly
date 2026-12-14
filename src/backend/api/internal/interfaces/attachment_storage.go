package interfaces

import (
	"context"
	"github.com/ysnarafat/tenantly/internal/models"
)

// SharedAttachmentRepositoryInterface persists metadata and serializes lifecycle changes.
type SharedAttachmentRepositoryInterface interface {
	Reserve(context.Context, string, int, string, string, int64, string, string, string, int, string) (*models.Attachment, error)
	ByRoute(context.Context, string, int) (*models.Attachment, int64, error)
	List(context.Context, string, int) ([]*models.Attachment, error)
	WithLocked(context.Context, int64, func(*models.StoredAttachment) error) error
	Unlink(context.Context, string, int) error
	Cleanup(context.Context, func(context.Context, string, string) error) error
	Abort(context.Context, int64) error
	StageObject(context.Context, string, string) error
	MigrationIDs(context.Context, string, int64, int) ([]int64, error)
}

// AttachmentRequestUploaderInterface supports safe retries of a specific upload.
type AttachmentRequestUploaderInterface interface {
	UploadWithKey(context.Context, string, int, string, []byte, int, string) (*models.Attachment, error)
}
