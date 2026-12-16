package models

import "time"

type AttachmentLink struct {
	ID         int64  `json:"id"`
	EntityType string `json:"entity_type"`
	EntityID   int    `json:"entity_id"`
	Label      string `json:"label"`
}
type Document struct {
	ExpiryDate     *string          `json:"expiry_date" db:"expiry_date"`
	ExpiryStatus   string           `json:"expiry_status" db:"expiry_status"`
	ScannedAt      *time.Time       `json:"scanned_at,omitempty" db:"scanned_at"`
	ID             int64            `json:"id" db:"id"`
	Filename       string           `json:"file_name" db:"original_filename"`
	ContentType    string           `json:"content_type" db:"content_type"`
	FileSize       int64            `json:"file_size" db:"file_size"`
	AttachmentType string           `json:"attachment_type" db:"attachment_type"`
	Description    string           `json:"description" db:"description"`
	Tags           string           `json:"tags" db:"tags"`
	UploadedBy     *int             `json:"uploaded_by,omitempty" db:"uploaded_by"`
	UploadedAt     time.Time        `json:"uploaded_at" db:"created_at"`
	Links          []AttachmentLink `json:"links"`
}
type DocumentFilter struct {
	Expiry     string
	Search     string
	Type       string
	EntityType string
	EntityID   int
	Page       int
	PageSize   int
}
type DocumentUpdate struct {
	ExpiryDate     *string `json:"expiry_date" binding:"omitempty,datetime=2006-01-02"`
	AttachmentType string  `json:"attachment_type" binding:"required,oneof=CONTRACT RECEIPT INVOICE PHOTO DOCUMENT OTHER"`
	Description    string  `json:"description" binding:"max=2000"`
	Tags           string  `json:"tags" binding:"max=1000"`
}
type AttachmentTarget struct {
	ID    int    `json:"id" db:"id"`
	Label string `json:"label" db:"label"`
}
