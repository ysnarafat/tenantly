package interfaces

import "github.com/ysnarafat/tenantly/internal/models"

type DocumentRepository interface {
	List(orgID, managerID int, entityType string, entityID int) ([]models.Document, error)
	Get(id string, orgID, managerID int) (*models.Document, []byte, error)
	Create(entityType string, entityID int, fileName, contentType string, data []byte, uploadedBy int) (string, error)
	Delete(id string) error
	CanAccessEntity(entityType string, entityID, orgID, managerID int) (bool, error)
	Targets(entityType string, orgID, managerID int) ([]models.DocumentTarget, error)
}
