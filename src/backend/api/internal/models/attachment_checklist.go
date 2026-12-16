package models

import (
	"errors"
	"time"
)

var ErrAttachmentRequirementDuplicate = errors.New("a requirement with this name already exists")
var ErrAttachmentRequirementLimit = errors.New("maximum 20 requirements allowed per record type")

type AttachmentRequirement struct {
	ID         int64  `json:"id" db:"id"`
	EntityType string `json:"entity_type" db:"entity_type"`
	Name       string `json:"name" db:"name"`
}

type AttachmentChecklistItem struct {
	AttachmentRequirement
	AttachmentID *int64     `json:"attachment_id" db:"attachment_id"`
	Filename     *string    `json:"file_name" db:"file_name"`
	ExpiryDate   *string    `json:"expiry_date" db:"expiry_date"`
	ScannedAt    *time.Time `json:"-" db:"scanned_at"`
	Status       string     `json:"status" db:"status"`
}

type AttachmentChecklist struct {
	Configured bool                       `json:"configured"`
	Complete   bool                       `json:"complete"`
	Required   int                        `json:"required"`
	Provided   int                        `json:"provided"`
	Items      []*AttachmentChecklistItem `json:"items"`
}
