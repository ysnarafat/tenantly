package handlers

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
)

// LeaseHandler handles HTTP requests for lease operations
type LeaseHandler struct {
	leaseService interfaces.LeaseServiceInterface
}

// NewLeaseHandler creates a new LeaseHandler
func NewLeaseHandler(leaseService interfaces.LeaseServiceInterface) *LeaseHandler {
	return &LeaseHandler{leaseService: leaseService}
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

	lease, err := h.requestService(c).CreateLease(&req, userID)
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
	lease, err := h.requestService(c).GetLeaseByID(id, orgID)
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

	response, err := h.requestService(c).GetAllLeases(page, pageSize, orgID)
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

	lease, err := h.requestService(c).UpdateLease(id, &req, userID, orgID)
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

	if err := h.requestService(c).DeleteLease(id, userID, orgID); err != nil {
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

	if err := h.requestService(c).TerminateLease(id, userID, orgID, terminationDateStr); err != nil {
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

	lease, err := h.requestService(c).RenewLease(id, &req, userID, orgID)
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

	charge, err := h.requestService(c).AddLeaseCharge(leaseID, &req, userID, orgID)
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

	charge, err := h.requestService(c).UpdateLeaseCharge(leaseID, chargeID, &req, userID, orgID)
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

	if err := h.requestService(c).RemoveLeaseCharge(leaseID, chargeID, userID, orgID); err != nil {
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

	response, err := h.requestService(c).GetLeasesByUnit(unitID, page, pageSize, orgID)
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

	response, err := h.requestService(c).GetLeasesByTenant(tenantID, page, pageSize, orgID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "GET_LEASES_BY_TENANT_FAILED", "Failed to retrieve leases", err)
		return
	}

	c.JSON(http.StatusOK, response)
}

// GetLeasesDue handles fetching all leases with unpaid rent for current month
func (h *LeaseHandler) GetLeasesDue(c *gin.Context) {
	orgID := c.GetInt("org_id")

	leasesDue, err := h.requestService(c).GetLeasesDue(orgID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "GET_LEASES_DUE_FAILED", "Failed to retrieve due leases", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"leases": leasesDue})
}

// GetDueSummary handles fetching summary statistics for unpaid rent
func (h *LeaseHandler) GetDueSummary(c *gin.Context) {
	orgID := c.GetInt("org_id")

	summary, err := h.requestService(c).GetDueSummary(orgID)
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

	existingLease, err := h.requestService(c).GetLeaseByID(id, orgID)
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

	dataBytes, err := io.ReadAll(data)
	if err != nil {
		respondError(c, http.StatusBadRequest, "UPLOAD_ATTACHMENT_READ_FAILED", "Failed to read uploaded file", err)
		return
	}

	// Handle attachment upload
	attachment, err := h.requestService(c).UploadLeaseAttachment(id, file.Filename, dataBytes, userID, orgID)
	if err != nil {
		respondError(c, http.StatusBadRequest, "UPLOAD_ATTACHMENT_FAILED", "Failed to upload attachment", err)
		return
	}

	c.JSON(http.StatusCreated, attachment)
}

// GetLeaseAttachments lists all attachments for a lease
func (h *LeaseHandler) GetLeaseAttachments(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid lease ID"})
		return
	}

	orgID := c.GetInt("org_id")

	attachments, err := h.requestService(c).GetLeaseAttachments(id, orgID)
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

	data, fileName, contentType, err := h.requestService(c).GetLeaseAttachmentFile(id, attachmentID, orgID)
	if err != nil {
		respondError(c, http.StatusNotFound, "GET_LEASE_ATTACHMENT_FAILED", "Attachment not found", err)
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fileName))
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
	lease, err := h.requestService(c).GetLeaseByID(id, orgID)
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

	if err := h.requestService(c).DeleteLeaseAttachment(id, attachmentID, userID, orgID); err != nil {
		respondError(c, http.StatusBadRequest, "DELETE_LEASE_ATTACHMENT_FAILED", "Failed to delete attachment", err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Attachment deleted successfully"})
}

func (h *LeaseHandler) requestService(c *gin.Context) interfaces.LeaseServiceInterface {
	if scoped, ok := c.Get("leaseService"); ok {
		return scoped.(interfaces.LeaseServiceInterface)
	}
	return h.leaseService
}
