package models

import (
	"errors"
	"time"
)

// Attachment represents a document attachment uploaded by users
type Attachment struct {
	UploadedBy  *int      `json:"uploaded_by,omitempty"`
	Replayed    bool      `json:"-"`
	EntityType  string    `json:"entity_type,omitempty"`
	EntityID    int       `json:"entity_id,omitempty"`
	StorageID   int64     `json:"-"`
	ID          int64     `json:"id"`
	TenantID    *int64    `json:"tenant_id,omitempty"` // Nullable - either TenantID or LeaseID will be set
	LeaseID     *int64    `json:"lease_id,omitempty"`  // Nullable - either TenantID or LeaseID will be set
	Filename    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	FileSize    int64     `json:"file_size"`
	Blob        []byte    `json:"-"` // Binary data, not serialized to JSON
	UploadedAt  time.Time `json:"uploaded_at"`
}

// Constants for attachment validation
const (
	MaxAttachmentFileSize = 10 * 1024 * 1024 // 10 MB
)

// AllowedAttachmentContentTypes contains the MIME types that are allowed for uploads
var AllowedAttachmentContentTypes = []string{
	"image/jpeg",
	"image/png",
	"image/gif",
	"image/webp",
	"application/pdf",
}

var ErrAttachmentDuplicate = errors.New("an attachment with this filename already exists")

var ErrAttachmentRequestConflict = errors.New("upload identifier was already used for another file")
var ErrAttachmentUploadRemoved = errors.New("the original upload was removed")

var ErrAttachmentBusy = errors.New("attachment operation is already in progress")
var ErrAttachmentNotFound = errors.New("attachment not found")
