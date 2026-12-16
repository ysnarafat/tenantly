package handlers

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/filesafety"
	"github.com/ysnarafat/tenantly/internal/filestorage"
	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
)

type AttachmentHandler struct {
	service  interfaces.AttachmentCatalogServiceInterface
	payments interfaces.PaymentServiceInterface
	uploads  chan struct{}
}

func NewAttachmentHandler(service interfaces.AttachmentCatalogServiceInterface, payments interfaces.PaymentServiceInterface) *AttachmentHandler {
	return &AttachmentHandler{service: service, payments: payments, uploads: make(chan struct{}, 8)}
}
func attachmentError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, filestorage.ErrUnavailable):
		respondError(c, 503, "STORAGE_UNAVAILABLE", "File storage is temporarily unavailable. Please retry", err)
	case errors.Is(err, filesafety.ErrUnsafe):
		respondError(c, 422, "UNSAFE_FILE", "File failed its security scan", err)
	case errors.Is(err, filesafety.ErrUnavailable):
		respondError(c, 503, "SCAN_UNAVAILABLE", "File scanning is temporarily unavailable. Please retry", err)
	case errors.Is(err, filesafety.ErrUnscanned):
		respondError(c, 503, "SCAN_REQUIRED", "This file requires a security scan", err)
	case errors.Is(err, sql.ErrNoRows), errors.Is(err, models.ErrAttachmentNotFound):
		respondError(c, 404, "ATTACHMENT_NOT_FOUND", "Attachment or record not found", err)
	case errors.Is(err, models.ErrAttachmentRequirementDuplicate):
		respondError(c, 409, "REQUIREMENT_DUPLICATE", "A requirement with this name already exists", err)
	case errors.Is(err, models.ErrAttachmentRequirementLimit):
		respondError(c, 409, "REQUIREMENT_LIMIT", "Each record type supports up to 20 requirements", err)
	case errors.Is(err, models.ErrAttachmentDuplicate):
		respondError(c, 409, "ATTACHMENT_DUPLICATE", "This record already has an attachment with this filename", err)
	case errors.Is(err, models.ErrAttachmentRequestConflict):
		respondError(c, 409, "UPLOAD_KEY_CONFLICT", "Upload identifier belongs to a different file", err)
	case errors.Is(err, models.ErrAttachmentUploadRemoved):
		respondError(c, 410, "UPLOAD_REMOVED", "The original upload was removed", err)
	case errors.Is(err, context.DeadlineExceeded):
		respondError(c, 504, "UPLOAD_TIMEOUT", "The file operation timed out. Reload before retrying", err)
	default:
		respondError(c, 400, "ATTACHMENT_FAILED", "Unable to complete the attachment operation", err)
	}
}
func attachmentID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("attachmentId"), 10, 64)
	if err != nil || id <= 0 {
		respondError(c, 400, "INVALID_ATTACHMENT_ID", "Invalid attachment identifier", err)
		return 0, false
	}
	return id, true
}
func (h *AttachmentHandler) parent(c *gin.Context, kind, param string) (int, bool) {
	id, err := strconv.Atoi(c.Param(param))
	if err != nil || id <= 0 {
		respondError(c, 400, "INVALID_RECORD_ID", "Invalid record identifier", err)
		return 0, false
	}
	orgID := c.GetInt("org_id")
	if orgID <= 0 {
		respondError(c, 403, "ORG_REQUIRED", "Organization context required", nil)
		return 0, false
	}
	if kind == "payment_transaction" {
		paymentID, err := h.service.PaymentID(c.Request.Context(), id, orgID)
		if err != nil {
			attachmentError(c, models.ErrAttachmentNotFound)
			return 0, false
		}
		if param == "transactionId" {
			requested, parseErr := strconv.Atoi(c.Param("id"))
			if parseErr != nil || requested != paymentID {
				attachmentError(c, models.ErrAttachmentNotFound)
				return 0, false
			}
		}

		payment, err := h.payments.GetPayment(paymentID, orgID)
		if err != nil {
			attachmentError(c, models.ErrAttachmentNotFound)
			return 0, false
		}
		if !h.payments.CanUserAccessPayment(c.GetInt("user_id"), c.GetString("role"), payment, orgID) {
			respondError(c, 403, "PAYMENT_ACCESS_DENIED", "Access denied", nil)
			return 0, false
		}
	}
	if err = h.service.ValidateParent(c.Request.Context(), kind, id, orgID); err != nil {
		attachmentError(c, err)
		return 0, false
	}
	return id, true
}
func (h *AttachmentHandler) Upload(kind, param string) gin.HandlerFunc {
	return func(c *gin.Context) {
		parent, ok := h.parent(c, kind, param)
		if !ok {
			return
		}
		select {
		case h.uploads <- struct{}{}:
			defer func() { <-h.uploads }()
		default:
			respondError(c, 429, "UPLOAD_BUSY", "Too many uploads. Please retry shortly", nil)
			return
		}
		uploadCtx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Minute)
		defer cancel()
		c.Request = c.Request.WithContext(uploadCtx)
		controller := http.NewResponseController(c.Writer)
		_ = controller.SetReadDeadline(time.Now().Add(2 * time.Minute))
		defer controller.SetReadDeadline(time.Time{})
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, models.MaxAttachmentFileSize+(1<<20))
		defer func() {
			if c.Request.MultipartForm != nil {
				_ = c.Request.MultipartForm.RemoveAll()
			}
		}()
		if err := c.Request.ParseMultipartForm(64 << 10); err != nil {
			var sizeError *http.MaxBytesError
			var networkError net.Error
			switch {
			case errors.As(err, &sizeError), errors.Is(err, multipart.ErrMessageTooLarge):
				respondError(c, 413, "INVALID_UPLOAD", "Upload must contain a file of at most 10 MiB", err)
			case errors.As(err, &networkError) && networkError.Timeout(), uploadCtx.Err() != nil:
				respondError(c, 408, "UPLOAD_TIMEOUT", "Upload transfer timed out. Please retry", err)
			default:
				respondError(c, 400, "INVALID_UPLOAD", "Invalid multipart upload", err)
			}
			return
		}
		_ = controller.SetReadDeadline(time.Time{})
		header, err := c.FormFile("file")
		if err != nil {
			respondError(c, 400, "INVALID_UPLOAD", "Select a file to upload", err)
			return
		}
		if header.Size <= 0 || header.Size > models.MaxAttachmentFileSize {
			respondError(c, 413, "INVALID_UPLOAD", "Upload must contain a file of at most 10 MiB", nil)
			return
		}
		file, err := header.Open()
		if err != nil {
			respondError(c, 500, "UPLOAD_READ_FAILED", "Unable to read the upload", err)
			return
		}
		defer file.Close()
		key := c.GetHeader("Idempotency-Key")
		if len(key) > 128 {
			respondError(c, 400, "INVALID_UPLOAD_KEY", "Invalid upload identifier", nil)
			return
		}
		a, err := h.service.UploadReader(c.Request.Context(), kind, parent, header.Filename, file, header.Size, c.GetInt("user_id"), key)
		if err != nil {
			attachmentError(c, err)
			return
		}
		status := http.StatusCreated
		if a.Replayed {
			status = http.StatusOK
		}
		c.JSON(status, attachmentResponse(kind, a))
	}
}
func attachmentResponse(kind string, a *models.Attachment) interface{} {
	if kind != "payment_transaction" {
		return a
	}
	return struct {
		*models.PaymentTransactionAttachment
		UploadedAt time.Time `json:"uploaded_at"`
	}{PaymentTransactionAttachment: &models.PaymentTransactionAttachment{ID: int(a.ID), PaymentTransactionID: a.EntityID, FileName: a.Filename, ContentType: a.ContentType, FileSize: int(a.FileSize), UploadedBy: a.UploadedBy, CreatedAt: a.UploadedAt}, UploadedAt: a.UploadedAt}
}
func (h *AttachmentHandler) List(kind, param string) gin.HandlerFunc {
	return func(c *gin.Context) {
		parent, ok := h.parent(c, kind, param)
		if !ok {
			return
		}
		files, err := h.service.ListEntity(c.Request.Context(), kind, parent, c.GetInt("org_id"))
		if err != nil {
			attachmentError(c, err)
			return
		}
		result := make([]interface{}, 0, len(files))
		for _, a := range files {
			result = append(result, attachmentResponse(kind, a))
		}
		c.JSON(200, gin.H{"attachments": result})
	}
}
func (h *AttachmentHandler) Download(kind, param string) gin.HandlerFunc {
	return func(c *gin.Context) {
		parent, ok := h.parent(c, kind, param)
		if !ok {
			return
		}
		id, ok := attachmentID(c)
		if !ok {
			return
		}
		body, a, err := h.service.Open(c.Request.Context(), kind, parent, int(id), c.GetInt("org_id"))
		if err != nil {
			attachmentError(c, err)
			return
		}
		defer body.Close()
		sendAttachment(c, body, a.Filename, a.ContentType, a.FileSize)
	}
}
func sendAttachment(c *gin.Context, body io.Reader, name, contentType string, size int64) {
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "sandbox; default-src 'none'")
	c.Header("Referrer-Policy", "no-referrer")
	c.DataFromReader(200, size, contentType, body, nil)
}
func (h *AttachmentHandler) Remove(kind, param string) gin.HandlerFunc {
	return func(c *gin.Context) {
		parent, ok := h.parent(c, kind, param)
		if !ok {
			return
		}
		id, ok := attachmentID(c)
		if !ok {
			return
		}
		if err := h.service.Unlink(c.Request.Context(), kind, parent, int(id), c.GetInt("user_id"), c.GetInt("org_id")); err != nil {
			attachmentError(c, err)
			return
		}
		c.JSON(200, gin.H{"message": "Attachment removed"})
	}
}
func (h *AttachmentHandler) Documents(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	parent, _ := strconv.Atoi(c.Query("entity_id"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	filter := models.DocumentFilter{Expiry: c.Query("expiry"), Search: c.Query("search"), Type: c.Query("type"), EntityType: c.Query("entity_type"), EntityID: parent, Page: page, PageSize: limit}
	files, total, err := h.service.Documents(c.Request.Context(), c.GetInt("org_id"), filter)
	if err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(200, gin.H{"attachments": files, "total": total, "page": page, "page_size": limit})
}
func (h *AttachmentHandler) Targets(c *gin.Context) {
	targets, err := h.service.Targets(c.Request.Context(), c.Query("entity_type"), c.Query("search"), c.GetInt("org_id"))
	if err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(200, gin.H{"targets": targets})
}
func (h *AttachmentHandler) Document(c *gin.Context) {
	id, ok := attachmentID(c)
	if !ok {
		return
	}
	d, err := h.service.Document(c.Request.Context(), id, c.GetInt("org_id"))
	if err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(200, d)
}
func (h *AttachmentHandler) DownloadDocument(c *gin.Context) {
	id, ok := attachmentID(c)
	if !ok {
		return
	}
	body, d, err := h.service.OpenDocument(c.Request.Context(), id, c.GetInt("org_id"))
	if err != nil {
		attachmentError(c, err)
		return
	}
	defer body.Close()
	sendAttachment(c, body, d.Filename, d.ContentType, d.FileSize)
}
func (h *AttachmentHandler) UpdateDocument(c *gin.Context) {
	id, ok := attachmentID(c)
	if !ok {
		return
	}
	var update models.DocumentUpdate
	if err := c.ShouldBindJSON(&update); err != nil {
		respondError(c, 400, "INVALID_DOCUMENT", "Invalid document details", err)
		return
	}
	if err := h.service.UpdateDocument(c.Request.Context(), id, c.GetInt("user_id"), c.GetInt("org_id"), update); err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(200, gin.H{"message": "Document details updated"})
}
func (h *AttachmentHandler) DeleteDocument(c *gin.Context) {
	id, ok := attachmentID(c)
	if !ok {
		return
	}
	if err := h.service.DeleteDocument(c.Request.Context(), id, c.GetInt("user_id"), c.GetInt("org_id")); err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(200, gin.H{"message": "Document removed from all records"})
}
func (h *AttachmentHandler) Link(c *gin.Context) {
	id, ok := attachmentID(c)
	if !ok {
		return
	}
	var request struct {
		EntityType string `json:"entity_type" binding:"required,oneof=tenant lease property building unit payment_transaction"`
		EntityID   int    `json:"entity_id" binding:"required,gt=0"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		respondError(c, 400, "INVALID_RECORD", "Select a valid record", err)
		return
	}
	a, err := h.service.Link(c.Request.Context(), id, request.EntityType, request.EntityID, c.GetInt("user_id"), c.GetInt("org_id"))
	if err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(201, a)
}
