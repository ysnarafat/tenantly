package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/interfaces"
)

type AttachmentChecklistHandler struct {
	service interfaces.AttachmentChecklistServiceInterface
}

func NewAttachmentChecklistHandler(service interfaces.AttachmentChecklistServiceInterface) *AttachmentChecklistHandler {
	return &AttachmentChecklistHandler{service: service}
}
func requirementID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("requirementId"), 10, 64)
	if err != nil || id <= 0 {
		respondError(c, 400, "INVALID_REQUIREMENT", "Invalid checklist requirement", err)
		return 0, false
	}
	return id, true
}
func checklistRecord(c *gin.Context) (string, int, bool) {
	kind := c.Param("entityType")
	parent, err := strconv.Atoi(c.Param("entityId"))
	if (kind != "tenant" && kind != "lease") || err != nil || parent <= 0 {
		respondError(c, 400, "INVALID_RECORD", "Select a tenant or lease", err)
		return "", 0, false
	}
	return kind, parent, true
}
func (h *AttachmentChecklistHandler) Requirements(c *gin.Context) {
	items, err := h.service.Requirements(c.Request.Context(), c.GetInt("org_id"), c.Query("entity_type"))
	if err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(200, gin.H{"requirements": items})
}
func (h *AttachmentChecklistHandler) Create(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var request struct {
		EntityType string `json:"entity_type" binding:"required,oneof=tenant lease"`
		Name       string `json:"name" binding:"required,max=100"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		respondError(c, 400, "INVALID_REQUIREMENT", "Enter a requirement name of up to 100 characters", err)
		return
	}
	item, err := h.service.CreateRequirement(c.Request.Context(), c.GetInt("org_id"), c.GetInt("user_id"), request.EntityType, request.Name)
	if err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(201, item)
}
func (h *AttachmentChecklistHandler) Update(c *gin.Context) {
	id, ok := requirementID(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var request struct {
		Name string `json:"name" binding:"required,max=100"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		respondError(c, 400, "INVALID_REQUIREMENT", "Enter a requirement name of up to 100 characters", err)
		return
	}
	if err := h.service.UpdateRequirement(c.Request.Context(), id, c.GetInt("org_id"), c.GetInt("user_id"), request.Name); err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(200, gin.H{"message": "Requirement updated"})
}
func (h *AttachmentChecklistHandler) Delete(c *gin.Context) {
	id, ok := requirementID(c)
	if !ok {
		return
	}
	if err := h.service.DeleteRequirement(c.Request.Context(), id, c.GetInt("org_id"), c.GetInt("user_id")); err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(200, gin.H{"message": "Requirement removed. Files are preserved"})
}
func (h *AttachmentChecklistHandler) Checklist(c *gin.Context) {
	kind, parent, ok := checklistRecord(c)
	if !ok {
		return
	}
	result, err := h.service.Checklist(c.Request.Context(), c.GetInt("org_id"), kind, parent)
	if err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(200, result)
}
func (h *AttachmentChecklistHandler) Assign(c *gin.Context) {
	kind, parent, ok := checklistRecord(c)
	if !ok {
		return
	}
	id, ok := requirementID(c)
	if !ok {
		return
	}
	var attachmentID *int64
	if c.Request.Method != http.MethodDelete {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		var request struct {
			AttachmentID int64 `json:"attachment_id" binding:"required,gt=0"`
		}
		if err := c.ShouldBindJSON(&request); err != nil {
			respondError(c, 400, "INVALID_ATTACHMENT_ID", "Select an attached file", err)
			return
		}
		attachmentID = &request.AttachmentID
	}
	if err := h.service.AssignRequirement(c.Request.Context(), c.GetInt("org_id"), c.GetInt("user_id"), kind, parent, id, attachmentID); err != nil {
		attachmentError(c, err)
		return
	}
	c.JSON(200, gin.H{"message": "Checklist assignment updated"})
}
