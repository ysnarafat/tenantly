package handlers

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/models"
	"github.com/ysnarafat/tenantly/internal/services"
	"io"
	"mime"
	"net/http"
	"strconv"
)

type DocumentHandler struct{ service *services.DocumentService }

func NewDocumentHandler(service *services.DocumentService) *DocumentHandler {
	return &DocumentHandler{service: service}
}
func documentManagerID(c *gin.Context) int {
	if c.GetString("role") == "PropertyManager" {
		return c.GetInt("user_id")
	}
	return 0
}
func documentError(c *gin.Context, err error) {
	if errors.Is(err, services.ErrDocumentNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Document or target not found"})
		return
	}
	if errors.Is(err, services.ErrInvalidDocument) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	respondError(c, http.StatusInternalServerError, "DOCUMENT_REQUEST_FAILED", "Unable to process document request", err)
}
func (h *DocumentHandler) List(c *gin.Context) {
	entityID := 0
	if raw := c.Query("entity_id"); raw != "" {
		var err error
		entityID, err = strconv.Atoi(raw)
		if err != nil || entityID < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid target ID"})
			return
		}
	}
	documents, err := h.service.List(c.GetInt("org_id"), documentManagerID(c), c.Query("entity_type"), entityID)
	if err != nil {
		documentError(c, err)
		return
	}
	c.JSON(http.StatusOK, documents)
}
func (h *DocumentHandler) Targets(c *gin.Context) {
	targets, err := h.service.Targets(c.Query("entity_type"), c.GetInt("org_id"), documentManagerID(c))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported document target"})
		return
	}
	c.JSON(http.StatusOK, targets)
}
func (h *DocumentHandler) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, models.MaxAttachmentFileSize+(1<<20))
	if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid upload or file exceeds 10 MB"})
		return
	}
	if c.Request.MultipartForm != nil {
		defer func() { _ = c.Request.MultipartForm.RemoveAll() }()
	}
	entityType := c.PostForm("entity_type")
	switch entityType {
	case "property", "building":
		h.PortfolioUploadUnavailable(c)
		return
	case "tenant", "lease":
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported document target"})
		return
	}
	entityID, err := strconv.Atoi(c.PostForm("entity_id"))
	if err != nil || entityID < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Document target required"})
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File required"})
		return
	}
	input, err := file.Open()
	if err != nil {
		documentError(c, err)
		return
	}
	defer func() { _ = input.Close() }()
	data, err := io.ReadAll(io.LimitReader(input, models.MaxAttachmentFileSize+1))
	if err != nil {
		documentError(c, err)
		return
	}
	document, err := h.service.Upload(entityType, entityID, c.GetInt("org_id"), documentManagerID(c), c.GetInt("user_id"), file.Filename, data)
	if err != nil {
		documentError(c, err)
		return
	}
	c.JSON(http.StatusCreated, document)
}

func (h *DocumentHandler) PortfolioUploadUnavailable(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"message": "Attachment uploads are not available yet"})
}
func (h *DocumentHandler) Get(c *gin.Context) {
	document, _, err := h.service.Get(c.Param("attachment_id"), c.GetInt("org_id"), documentManagerID(c))
	if err != nil {
		documentError(c, err)
		return
	}
	c.JSON(http.StatusOK, document)
}
func (h *DocumentHandler) Download(c *gin.Context) {
	document, data, err := h.service.Get(c.Param("attachment_id"), c.GetInt("org_id"), documentManagerID(c))
	if err != nil {
		documentError(c, err)
		return
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": document.Filename}))
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, document.ContentType, data)
}
func (h *DocumentHandler) Delete(c *gin.Context) {
	if err := h.service.Delete(c.Param("attachment_id"), c.GetInt("org_id"), documentManagerID(c), c.GetInt("user_id")); err != nil {
		documentError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Document deleted"})
}
