package models

import "time"

// Document references an existing tenant/lease upload or a portfolio upload.
// Namespaced IDs avoid collisions between the existing attachment tables.
type Document struct {
	ID             string    `json:"id" db:"id"`
	EntityType     string    `json:"entity_type" db:"entity_type"`
	EntityID       int       `json:"entity_id" db:"entity_id"`
	Filename       string    `json:"file_name" db:"file_name"`
	ContentType    string    `json:"content_type" db:"content_type"`
	FileSize       int64     `json:"file_size" db:"file_size"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
	AttachmentType string    `json:"attachment_type" db:"attachment_type"`
	Status         string    `json:"status" db:"status"`
}
type DocumentTarget struct {
	ID   int    `json:"id" db:"id"`
	Name string `json:"name" db:"name"`
}
