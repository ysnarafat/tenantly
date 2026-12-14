package handlers

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
)

// LeaseHandler handles HTTP requests for lease operations
type LeaseHandler struct {
	leaseService     interfaces.LeaseServiceInterface
	attachmentOpener AttachmentOpener
}

// NewLeaseHandler creates a new LeaseHandler
func NewLeaseHandler(leaseService interfaces.LeaseServiceInterface, openers ...AttachmentOpener) *LeaseHandler {
	h := &LeaseHandler{leaseService: leaseService}
	if len(openers) > 0 {
		h.attachmentOpener = openers[0]
	}
	return h
}

// CreateLease handles lease creation
func (h *LeaseHandler) CreateLease(c *gin.Context) {
	var req models.CreateLeaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "CREATE_LEASE_INVALID_BODY", "Invalid request body", err)
		return
	}

	userID := c.GetInt("user_id")
	orgID := c.GetInt("org_id")
	req.OrganizationID = orgID

	lease, err := h.leaseService.CreateLease(&req, userID)
	if err != nil {
		if err.Error() == "unit already has an active lease" {
			respondError(c, http.StatusConflict, "CREATE_LEASE_CONFLICT", err.Error(), err)
			return
		}
		respondError(c, http.StatusBadRequest, "CREATE_LEASE_FAILED", "Failed to create lease", err)
		return
	}

	c.JSON(http.StatusCreated, lease)
}

// GetLeaseByID handles fetching a single lease by ID
func (h *LeaseHandler) GetLeaseByID(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease ID"})
		return
	}

	orgID := c.GetInt("org_id")
	lease, err := h.leaseService.GetLeaseByID(id, orgID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lease not found"})
		return
	}

	c.JSON(http.StatusOK, lease)
}

// GetAllLeases handles fetching all leases
func (h *LeaseHandler) GetAllLeases(c *gin.Context) {
	orgID := c.GetInt("org_id")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))

	response, err := h.leaseService.GetAllLeases(page, pageSize, orgID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "GET_ALL_LEASES_FAILED", "Failed to retrieve leases", err)
		return
	}

	c.JSON(http.StatusOK, response)
}

// UpdateLease handles lease updates
func (h *LeaseHandler) UpdateLease(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease ID"})
		return
	}

	var req models.UpdateLeaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "UPDATE_LEASE_INVALID_BODY", "Invalid request body", err)
		return
	}

	userID := c.GetInt("user_id")
	orgID := c.GetInt("org_id")

	lease, err := h.leaseService.UpdateLease(id, &req, userID, orgID)
	if err != nil {
		if err.Error() == "end date must be after start date" {
			respondError(c, http.StatusBadRequest, "UPDATE_LEASE_INVALID_DATES", err.Error(), err)
			return
		}
		respondError(c, http.StatusBadRequest, "UPDATE_LEASE_FAILED", "Failed to update lease", err)
		return
	}

	c.JSON(http.StatusOK, lease)
}

// DeleteLease handles lease deletion
func (h *LeaseHandler) DeleteLease(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease ID"})
		return
	}

	userID := c.GetInt("user_id")
	orgID := c.GetInt("org_id")

	if err := h.leaseService.DeleteLease(id, userID, orgID); err != nil {
		respondError(c, http.StatusBadRequest, "DELETE_LEASE_FAILED", "Failed to delete lease", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Lease deleted successfully"})
}

// TerminateLease handles lease termination (soft delete with termination date)
func (h *LeaseHandler) TerminateLease(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease ID"})
		return
	}

	userID := c.GetInt("user_id")
	orgID := c.GetInt("org_id")

	// Check for termination_date in query params or body
	terminationDateStr := c.Query("termination_date")
	if terminationDateStr == "" {
		var req struct {
			TerminationDate string `json:"termination_date" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err == nil {
			terminationDateStr = req.TerminationDate
		} else {
			// Default to current date if not provided
			terminationDateStr = "" // Let service handle it
		}
	}

	if err := h.leaseService.TerminateLease(id, userID, orgID, terminationDateStr); err != nil {
		if err.Error() == "lease is not active" {
			respondError(c, http.StatusConflict, "TERMINATE_LEASE_INACTIVE", err.Error(), err)
			return
		}
		if err.Error() == "termination date cannot be before lease start date" {
			respondError(c, http.StatusBadRequest, "TERMINATE_LEASE_INVALID_DATE", err.Error(), err)
			return
		}
		respondError(c, http.StatusBadRequest, "TERMINATE_LEASE_FAILED", "Failed to terminate lease", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Lease terminated successfully"})
}

// RenewLease handles starting a new lease term for a unit/tenant, closing out
// the lease being renewed rather than mutating it in place.
func (h *LeaseHandler) RenewLease(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease ID"})
		return
	}

	var req models.RenewLeaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "RENEW_LEASE_INVALID_BODY", "Invalid request body", err)
		return
	}

	userID := c.GetInt("user_id")
	orgID := c.GetInt("org_id")

	lease, err := h.leaseService.RenewLease(id, &req, userID, orgID)
	if err != nil {
		if err.Error() == "only an active lease can be renewed" {
			respondError(c, http.StatusConflict, "RENEW_LEASE_INACTIVE", err.Error(), err)
			return
		}
		respondError(c, http.StatusBadRequest, "RENEW_LEASE_FAILED", "Failed to renew lease", err)
		return
	}

	c.JSON(http.StatusCreated, lease)
}

// AddLeaseCharge handles adding a recurring charge (utility, service charge,
// etc.) to a lease.
func (h *LeaseHandler) AddLeaseCharge(c *gin.Context) {
	leaseID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease ID"})
		return
	}

	var req models.CreateLeaseChargeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "ADD_LEASE_CHARGE_INVALID_BODY", "Invalid request body", err)
		return
	}

	userID := c.GetInt("user_id")
	orgID := c.GetInt("org_id")

	charge, err := h.leaseService.AddLeaseCharge(leaseID, &req, userID, orgID)
	if err != nil {
		respondError(c, http.StatusBadRequest, "ADD_LEASE_CHARGE_FAILED", "Failed to add lease charge", err)
		return
	}

	c.JSON(http.StatusCreated, charge)
}

// UpdateLeaseCharge handles updating one of a lease's recurring charges.
func (h *LeaseHandler) UpdateLeaseCharge(c *gin.Context) {
	leaseID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease ID"})
		return
	}
	chargeID, err := strconv.Atoi(c.Param("chargeId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease charge ID"})
		return
	}

	var req models.UpdateLeaseChargeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "UPDATE_LEASE_CHARGE_INVALID_BODY", "Invalid request body", err)
		return
	}

	userID := c.GetInt("user_id")
	orgID := c.GetInt("org_id")

	charge, err := h.leaseService.UpdateLeaseCharge(leaseID, chargeID, &req, userID, orgID)
	if err != nil {
		respondError(c, http.StatusBadRequest, "UPDATE_LEASE_CHARGE_FAILED", "Failed to update lease charge", err)
		return
	}

	c.JSON(http.StatusOK, charge)
}

// DeleteLeaseCharge handles removing one of a lease's recurring charges.
func (h *LeaseHandler) DeleteLeaseCharge(c *gin.Context) {
	leaseID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease ID"})
		return
	}
	chargeID, err := strconv.Atoi(c.Param("chargeId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease charge ID"})
		return
	}

	userID := c.GetInt("user_id")
	orgID := c.GetInt("org_id")

	if err := h.leaseService.RemoveLeaseCharge(leaseID, chargeID, userID, orgID); err != nil {
		respondError(c, http.StatusBadRequest, "DELETE_LEASE_CHARGE_FAILED", "Failed to remove lease charge", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Lease charge removed successfully"})
}

// GetLeasesByUnit handles fetching leases by unit ID
func (h *LeaseHandler) GetLeasesByUnit(c *gin.Context) {
	unitID, err := strconv.Atoi(c.Param("unit_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid unit ID"})
		return
	}

	orgID := c.GetInt("org_id")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))

	response, err := h.leaseService.GetLeasesByUnit(unitID, page, pageSize, orgID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "GET_LEASES_BY_UNIT_FAILED", "Failed to retrieve leases", err)
		return
	}

	c.JSON(http.StatusOK, response)
}

// GetLeasesByTenant handles fetching leases by tenant ID
func (h *LeaseHandler) GetLeasesByTenant(c *gin.Context) {
	tenantID, err := strconv.Atoi(c.Param("tenant_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid tenant ID"})
		return
	}

	orgID := c.GetInt("org_id")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))

	response, err := h.leaseService.GetLeasesByTenant(tenantID, page, pageSize, orgID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "GET_LEASES_BY_TENANT_FAILED", "Failed to retrieve leases", err)
		return
	}

	c.JSON(http.StatusOK, response)
}

// GetLeasesDue handles fetching all leases with unpaid rent for current month
func (h *LeaseHandler) GetLeasesDue(c *gin.Context) {
	orgID := c.GetInt("org_id")

	leasesDue, err := h.leaseService.GetLeasesDue(orgID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "GET_LEASES_DUE_FAILED", "Failed to retrieve due leases", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"leases": leasesDue})
}

// GetDueSummary handles fetching summary statistics for unpaid rent
func (h *LeaseHandler) GetDueSummary(c *gin.Context) {
	orgID := c.GetInt("org_id")

	summary, err := h.leaseService.GetDueSummary(orgID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "GET_DUE_SUMMARY_FAILED", "Failed to retrieve due summary", err)
		return
	}

	c.JSON(http.StatusOK, summary)
}

// UploadLeaseAttachment handles POST /leases/:id/attachments
func (h *LeaseHandler) UploadLeaseAttachment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lease ID"})
		return
	}

	userID := c.GetInt("user_id")
	userRole := c.GetString("role")
	orgID := c.GetInt("org_id")

	existingLease, err := h.leaseService.GetLeaseByID(id, orgID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lease not found"})
		return
	}
	if existingLease.OrganizationID != orgID {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lease not found"})
		return
	}

	if userRole == "Accountant" {
		c.JSON(http.StatusForbidden, gin.H{"error": "accountants have read-only access to leases"})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, models.MaxAttachmentFileSize+1024*1024)
	defer func() {
		if c.Request.MultipartForm != nil {
			_ = c.Request.MultipartForm.RemoveAll()
		}
	}()
	file, err := c.FormFile("file")
	if err != nil {
		respondError(c, http.StatusBadRequest, "UPLOAD_ATTACHMENT_INVALID_BODY", "No file provided", err)
		return
	}

	// Open and read file data
	data, err := file.Open()
	if err != nil {
		respondError(c, http.StatusInternalServerError, "UPLOAD_ATTACHMENT_READ_FAILED", "Failed to open uploaded file", err)
		return
	}
	defer func() { _ = data.Close() }()

	dataBytes, err := io.ReadAll(io.LimitReader(data, models.MaxAttachmentFileSize+1))
	if err != nil {
		respondError(c, http.StatusBadRequest, "UPLOAD_ATTACHMENT_READ_FAILED", "Failed to read uploaded file", err)
		return
	}

	// Handle attachment upload
	requestKey := c.GetHeader("Idempotency-Key")
	if len(requestKey) > 128 {
		respondError(c, http.StatusBadRequest, "INVALID_UPLOAD_KEY", "Upload identifier is too long", nil)
		return
	}
	var attachment *models.Attachment
	if uploader, ok := h.leaseService.(interface {
		UploadLeaseAttachmentWithKey(context.Context, int, string, []byte, int, int, string) (*models.Attachment, error)
	}); ok {
		attachment, err = uploader.UploadLeaseAttachmentWithKey(c.Request.Context(), id, file.Filename, dataBytes, userID, orgID, requestKey)
	} else {
		attachment, err = h.leaseService.UploadLeaseAttachment(id, file.Filename, dataBytes, userID, orgID)
	}
	if err != nil {
		if errors.Is(err, models.ErrAttachmentRequestConflict) {
			respondError(c, http.StatusConflict, "UPLOAD_KEY_CONFLICT", "This upload identifier belongs to a different file", err)
			return
		}
		if errors.Is(err, models.ErrAttachmentUploadRemoved) {
			respondError(c, http.StatusGone, "UPLOAD_REMOVED", "The original upload was removed. Reload the attachment list", err)
			return
		}
		if errors.Is(err, models.ErrAttachmentDuplicate) {
			respondError(c, http.StatusConflict, "ATTACHMENT_DUPLICATE", "An attachment with this filename already exists", err)
			return
		}
		respondError(c, http.StatusBadRequest, "UPLOAD_ATTACHMENT_FAILED", "Failed to upload attachment", err)
		return
	}

	status := http.StatusCreated
	if attachment.Replayed {
		status = http.StatusOK
	}
	c.JSON(status, attachment)
}

// GetLeaseAttachments lists all attachments for a lease
func (h *LeaseHandler) GetLeaseAttachments(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease ID"})
		return
	}

	orgID := c.GetInt("org_id")

	attachments, err := h.leaseService.GetLeaseAttachments(id, orgID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "GET_LEASE_ATTACHMENTS_FAILED", "Failed to get lease attachments", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"attachments": attachments})
}

// GetLeaseAttachmentFile returns an attachment's raw bytes for download
func (h *LeaseHandler) GetLeaseAttachmentFile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lease ID"})
		return
	}

	attachmentID, err := strconv.Atoi(c.Param("attachmentId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid attachment ID"})
		return
	}

	orgID := c.GetInt("org_id")

	if h.attachmentOpener != nil {
		streamAttachment(c, h.attachmentOpener, "lease", id, attachmentID)
		return
	}

	data, fileName, contentType, err := h.leaseService.GetLeaseAttachmentFile(id, attachmentID, orgID)
	if err != nil {
		respondError(c, http.StatusNotFound, "GET_LEASE_ATTACHMENT_FAILED", "Attachment not found", err)
		return
	}

	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName}))
	c.Data(http.StatusOK, contentType, data)
}

// DeleteLeaseAttachment removes a mistakenly-uploaded attachment
func (h *LeaseHandler) DeleteLeaseAttachment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid lease ID"})
		return
	}

	attachmentID, err := strconv.Atoi(c.Param("attachmentId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid attachment ID"})
		return
	}

	orgID := c.GetInt("org_id")

	userID := c.GetInt("user_id")
	userRole := c.GetString("role")

	// Verify lease exists and belongs to org
	lease, err := h.leaseService.GetLeaseByID(id, orgID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lease not found"})
		return
	}
	if lease.OrganizationID != orgID {
		c.JSON(http.StatusNotFound, gin.H{"error": "Lease not found"})
		return
	}

	if userRole == "Accountant" {
		c.JSON(http.StatusForbidden, gin.H{"error": "accountants have read-only access to leases"})
		return
	}

	if err := h.leaseService.DeleteLeaseAttachment(id, attachmentID, userID, orgID); err != nil {
		respondError(c, http.StatusBadRequest, "DELETE_LEASE_ATTACHMENT_FAILED", "Failed to delete attachment", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Attachment deleted successfully"})
}
