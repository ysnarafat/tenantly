package interfaces

import (
	"context"
	"io"

	"github.com/ysnarafat/tenantly/internal/models"
)

// SharedAttachmentRepositoryInterface persists metadata and serializes lifecycle changes.
type SharedAttachmentRepositoryInterface interface {
	Reserve(context.Context, string, int, string, string, int64, string, string, string, int, string) (*models.Attachment, error)
	ByRoute(context.Context, string, int) (*models.Attachment, int64, error)
	List(context.Context, string, int) ([]*models.Attachment, error)
	Claim(context.Context, int64, string) (*models.StoredAttachment, error)
	Stored(context.Context, int64) (*models.StoredAttachment, error)
	Release(context.Context, int64, string) error
	Complete(context.Context, *models.StoredAttachment, string) error
	ParentOrg(context.Context, string, int) (int, error)
	PaymentParent(context.Context, int, int, int) error
	PaymentID(context.Context, int, int) (int, error)
	Targets(context.Context, string, string, int) ([]models.AttachmentTarget, error)
	Documents(context.Context, int, models.DocumentFilter) ([]*models.Document, int, error)
	Document(context.Context, int64, int) (*models.Document, error)
	UpdateDocument(context.Context, int64, int, models.DocumentUpdate) error
	DeleteDocument(context.Context, int64, int) error
	Link(context.Context, int64, int, string, int) (*models.Attachment, error)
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

// AttachmentCatalogServiceInterface exposes organization-scoped document operations.
type AttachmentCatalogServiceInterface interface {
	ValidateParent(context.Context, string, int, int) error
	ValidatePaymentParent(context.Context, int, int, int) error
	PaymentID(context.Context, int, int) (int, error)
	UploadReader(context.Context, string, int, string, io.ReadSeeker, int64, int, string) (*models.Attachment, error)
	ListEntity(context.Context, string, int, int) ([]*models.Attachment, error)
	Open(context.Context, string, int, int, int) (io.ReadCloser, *models.Attachment, error)
	Unlink(context.Context, string, int, int, int, int) error
	Targets(context.Context, string, string, int) ([]models.AttachmentTarget, error)
	Documents(context.Context, int, models.DocumentFilter) ([]*models.Document, int, error)
	Document(context.Context, int64, int) (*models.Document, error)
	OpenDocument(context.Context, int64, int) (io.ReadCloser, *models.Document, error)
	UpdateDocument(context.Context, int64, int, int, models.DocumentUpdate) error
	DeleteDocument(context.Context, int64, int, int) error
	Link(context.Context, int64, string, int, int, int) (*models.Attachment, error)
}
