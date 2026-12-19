package services

import (
	"errors"
	"fmt"
	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
	"net/http"
	"path"
	"slices"
	"strings"
)

var ErrDocumentNotFound = errors.New("document not found")
var ErrInvalidDocument = errors.New("invalid document")

type DocumentService struct {
	repo  interfaces.DocumentRepository
	audit interfaces.AuditServiceInterface
}

func NewDocumentService(repo interfaces.DocumentRepository, audit interfaces.AuditServiceInterface) *DocumentService {
	return &DocumentService{repo: repo, audit: audit}
}
func (s *DocumentService) List(orgID, managerID int, entityType string, entityID int) ([]models.Document, error) {
	return s.repo.List(orgID, managerID, entityType, entityID)
}
func (s *DocumentService) Targets(entityType string, orgID, managerID int) ([]models.DocumentTarget, error) {
	return s.repo.Targets(entityType, orgID, managerID)
}
func (s *DocumentService) Get(id string, orgID, managerID int) (*models.Document, []byte, error) {
	document, data, err := s.repo.Get(id, orgID, managerID)
	if err != nil {
		return nil, nil, ErrDocumentNotFound
	}
	return document, data, nil
}
func (s *DocumentService) Upload(entityType string, entityID, orgID, managerID, userID int, fileName string, data []byte) (*models.Document, error) {
	allowed, err := s.repo.CanAccessEntity(entityType, entityID, orgID, managerID)
	if err != nil || !allowed {
		return nil, ErrDocumentNotFound
	}
	if len(data) == 0 || len(data) > models.MaxAttachmentFileSize {
		return nil, fmt.Errorf("%w: file must be between 1 byte and 10 MB", ErrInvalidDocument)
	}
	contentType := http.DetectContentType(data)
	if !slices.Contains(models.AllowedAttachmentContentTypes, contentType) {
		return nil, fmt.Errorf("%w: only PDF and image files are supported", ErrInvalidDocument)
	}
	fileName = path.Base(strings.ReplaceAll(fileName, "\\", "/"))
	fileName = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, fileName)
	if fileName == "" || fileName == "." || fileName == "/" || len(fileName) > 255 {
		return nil, fmt.Errorf("%w: invalid filename", ErrInvalidDocument)
	}
	id, err := s.repo.Create(entityType, entityID, fileName, contentType, data, userID)
	if err != nil {
		return nil, err
	}
	document, _, err := s.repo.Get(id, orgID, managerID)
	if err != nil {
		return nil, err
	}
	if s.audit != nil {
		_ = s.audit.LogUserAction(userID, "UPLOAD_DOCUMENT", "attachments", nil, nil, map[string]any{"document_id": id, "entity_type": entityType, "entity_id": entityID, "organization_id": orgID, "file_size": len(data)})
	}
	return document, nil
}
func (s *DocumentService) Delete(id string, orgID, managerID, userID int) error {
	if _, _, err := s.Get(id, orgID, managerID); err != nil {
		return err
	}
	if err := s.repo.Delete(id); err != nil {
		return err
	}
	if s.audit != nil {
		_ = s.audit.LogUserAction(userID, "DELETE_DOCUMENT", "attachments", nil, nil, map[string]any{"document_id": id, "organization_id": orgID})
	}
	return nil
}
