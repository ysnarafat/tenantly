package models

import "time"

// StoredAttachment contains internal metadata. Storage references never enter API responses.
type StoredAttachment struct {
	ExpiresOn          *time.Time `db:"expires_on"`
	ScannedAt          *time.Time `db:"scanned_at"`
	Description        string     `db:"description"`
	Tags               string     `db:"tags"`
	AttachmentType     string     `db:"attachment_type"`
	OperationToken     *string    `db:"operation_token"`
	OperationExpiresAt *time.Time `db:"operation_expires_at"`
	ID                 int64      `db:"id"`
	OrganizationID     int        `db:"organization_id"`
	Filename           string     `db:"original_filename"`
	ContentType        string     `db:"content_type"`
	FileSize           int64      `db:"file_size"`
	SHA256             *string    `db:"sha256"`
	Location           *string    `db:"storage_location_id"`
	Key                *string    `db:"object_key"`
	LegacyBlob         []byte     `db:"legacy_blob"`
	Status             string     `db:"status"`
	UploadedBy         *int       `db:"uploaded_by"`
	CreatedAt          time.Time  `db:"created_at"`
	DeletedAt          *time.Time `db:"deleted_at"`
}
