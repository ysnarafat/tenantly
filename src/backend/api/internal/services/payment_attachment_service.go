package services

import (
	"context"

	"github.com/ysnarafat/tenantly/internal/models"
)

// PaymentAttachmentService retains the payment API representation while using
// the same storage lifecycle as every other attached document.
type PaymentAttachmentService struct{ files *AttachmentService }

func NewPaymentAttachmentService(files *AttachmentService) *PaymentAttachmentService {
	return &PaymentAttachmentService{files: files}
}
func PaymentAttachment(a *models.Attachment) *models.PaymentTransactionAttachment {
	return &models.PaymentTransactionAttachment{ID: int(a.ID), PaymentTransactionID: a.EntityID, FileName: a.Filename, ContentType: a.ContentType, FileSize: int(a.FileSize), UploadedBy: a.UploadedBy, CreatedAt: a.UploadedAt}
}
func (s *PaymentAttachmentService) Create(transactionID int, name, contentType string, size int, data []byte, userID *int) (*models.PaymentTransactionAttachment, error) {
	actor := 0
	if userID != nil {
		actor = *userID
	}
	a, err := s.files.Upload(context.Background(), "payment_transaction", transactionID, name, data, actor)
	if err != nil {
		return nil, err
	}
	return PaymentAttachment(a), nil
}
func (s *PaymentAttachmentService) GetByID(id int) (*models.PaymentTransactionAttachment, error) {
	a, _, err := s.files.repo.ByRoute(context.Background(), "payment_transaction", id)
	if err != nil {
		return nil, err
	}
	return PaymentAttachment(a), nil
}
func (s *PaymentAttachmentService) GetByTransactionID(id int) ([]*models.PaymentTransactionAttachment, error) {
	files, err := s.files.repo.List(context.Background(), "payment_transaction", id)
	if err != nil {
		return nil, err
	}
	result := make([]*models.PaymentTransactionAttachment, 0, len(files))
	for _, a := range files {
		result = append(result, PaymentAttachment(a))
	}
	return result, nil
}
func (s *PaymentAttachmentService) GetFileData(id int) ([]byte, string, string, error) {
	return s.files.file("payment_transaction", id)
}
func (s *PaymentAttachmentService) Delete(id int) error {
	return s.files.repo.Unlink(context.Background(), "payment_transaction", id)
}
