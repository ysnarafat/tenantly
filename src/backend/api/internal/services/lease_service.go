package services

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
)

// LeaseService implements the LeaseServiceInterface
type LeaseService struct {
	leaseRepo       interfaces.LeaseRepositoryInterface
	tenantRepo      interfaces.TenantRepositoryInterface
	unitRepo        interfaces.UnitRepositoryInterface
	leaseChargeRepo interfaces.LeaseChargeRepositoryInterface
	attachmentRepo  interfaces.AttachmentRepositoryInterface
	auditService    interfaces.AuditServiceInterface
}

// NewLeaseService creates a new lease service
func NewLeaseService(
	leaseRepo interfaces.LeaseRepositoryInterface,
	tenantRepo interfaces.TenantRepositoryInterface,
	unitRepo interfaces.UnitRepositoryInterface,
	leaseChargeRepo interfaces.LeaseChargeRepositoryInterface,
	attachmentRepo interfaces.AttachmentRepositoryInterface,
	auditService interfaces.AuditServiceInterface,
) *LeaseService {
	return &LeaseService{
		leaseRepo:       leaseRepo,
		tenantRepo:      tenantRepo,
		unitRepo:        unitRepo,
		leaseChargeRepo: leaseChargeRepo,
		attachmentRepo:  attachmentRepo,
		auditService:    auditService,
	}
}

// CreateLease creates a new lease with validation
func (s *LeaseService) CreateLease(req *models.CreateLeaseRequest, userID int) (*models.LeaseWithDetails, error) {
	// Validate the unit and tenant belong to the caller's organization — prevents
	// creating a lease that references another organization's unit/tenant (IDOR).
	unit, err := s.unitRepo.GetByID(req.UnitID)
	if err != nil {
		return nil, fmt.Errorf("unit not found: %w", err)
	}
	if unit.OrganizationID != req.OrganizationID {
		return nil, fmt.Errorf("unit not found")
	}

	tenant, err := s.tenantRepo.GetByID(req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("tenant not found: %w", err)
	}
	if tenant.OrganizationID != req.OrganizationID {
		return nil, fmt.Errorf("tenant not found")
	}

	// Validate unit doesn't have active lease
	hasActiveLease, err := s.leaseRepo.HasActiveLeaseOnUnit(req.UnitID, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to check unit availability: %w", err)
	}
	if hasActiveLease {
		return nil, fmt.Errorf("unit already has an active lease")
	}

	// Create the lease
	lease, err := s.leaseRepo.Create(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create lease: %w", err)
	}

	// Get lease with details
	leaseDetails, err := s.leaseRepo.GetByIDWithDetails(lease.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get lease details: %w", err)
	}

	// Log audit
	if s.auditService != nil {
		_ = s.auditService.LogUserAction(userID, "create", "leases", &lease.ID, nil, leaseDetails)
	}

	return leaseDetails, nil
}

// GetLeaseByID retrieves a lease by ID, including its recurring charges
func (s *LeaseService) GetLeaseByID(id int, orgID int) (*models.LeaseWithDetails, error) {
	lease, err := s.leaseRepo.GetByIDWithDetails(id)
	if err != nil {
		return nil, fmt.Errorf("failed to get lease: %w", err)
	}

	// Verify organization ownership
	if lease.OrganizationID != orgID {
		return nil, fmt.Errorf("lease not found")
	}

	charges, err := s.leaseChargeRepo.GetByLeaseID(id)
	if err != nil {
		return nil, fmt.Errorf("failed to get lease charges: %w", err)
	}
	lease.Charges = charges

	return lease, nil
}

// AddLeaseCharge adds a recurring charge (utility, service charge, etc.) to a lease
func (s *LeaseService) AddLeaseCharge(leaseID int, req *models.CreateLeaseChargeRequest, userID, orgID int) (*models.LeaseCharge, error) {
	lease, err := s.leaseRepo.GetByID(leaseID)
	if err != nil {
		return nil, fmt.Errorf("failed to get lease: %w", err)
	}
	if lease.OrganizationID != orgID {
		return nil, fmt.Errorf("lease not found")
	}

	charge, err := s.leaseChargeRepo.Create(leaseID, req)
	if err != nil {
		return nil, fmt.Errorf("failed to add lease charge: %w", err)
	}

	if s.auditService != nil {
		_ = s.auditService.LogUserAction(userID, "create", "lease_charges", &charge.ID, nil, charge)
	}

	return charge, nil
}

// UpdateLeaseCharge applies a partial update to one of a lease's recurring charges
func (s *LeaseService) UpdateLeaseCharge(leaseID, chargeID int, req *models.UpdateLeaseChargeRequest, userID, orgID int) (*models.LeaseCharge, error) {
	lease, err := s.leaseRepo.GetByID(leaseID)
	if err != nil {
		return nil, fmt.Errorf("failed to get lease: %w", err)
	}
	if lease.OrganizationID != orgID {
		return nil, fmt.Errorf("lease not found")
	}

	existing, err := s.leaseChargeRepo.GetByID(chargeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get lease charge: %w", err)
	}
	if existing.LeaseID != leaseID {
		return nil, fmt.Errorf("lease charge not found")
	}

	updated, err := s.leaseChargeRepo.Update(chargeID, req)
	if err != nil {
		return nil, fmt.Errorf("failed to update lease charge: %w", err)
	}

	if s.auditService != nil {
		_ = s.auditService.LogUserAction(userID, "update", "lease_charges", &chargeID, existing, updated)
	}

	return updated, nil
}

// RemoveLeaseCharge deletes one of a lease's recurring charges
func (s *LeaseService) RemoveLeaseCharge(leaseID, chargeID int, userID, orgID int) error {
	lease, err := s.leaseRepo.GetByID(leaseID)
	if err != nil {
		return fmt.Errorf("failed to get lease: %w", err)
	}
	if lease.OrganizationID != orgID {
		return fmt.Errorf("lease not found")
	}

	existing, err := s.leaseChargeRepo.GetByID(chargeID)
	if err != nil {
		return fmt.Errorf("failed to get lease charge: %w", err)
	}
	if existing.LeaseID != leaseID {
		return fmt.Errorf("lease charge not found")
	}

	if err := s.leaseChargeRepo.Delete(chargeID); err != nil {
		return fmt.Errorf("failed to remove lease charge: %w", err)
	}

	if s.auditService != nil {
		_ = s.auditService.LogUserAction(userID, "delete", "lease_charges", &chargeID, existing, nil)
	}

	return nil
}

// GetAllLeases retrieves all leases with pagination
func (s *LeaseService) GetAllLeases(page, pageSize, orgID int) (*models.LeaseListResponse, error) {
	leases, total, err := s.leaseRepo.GetAll(page, pageSize, orgID)
	if err != nil {
		return nil, fmt.Errorf("failed to get leases: %w", err)
	}

	totalPages := (total + pageSize - 1) / pageSize
	hasNext := page < totalPages
	hasPrev := page > 1

	response := &models.LeaseListResponse{
		Leases: leases,
		Pagination: &models.PaginationInfo{
			CurrentPage: page,
			PageSize:    pageSize,
			TotalItems:  total,
			TotalPages:  totalPages,
			HasNext:     hasNext,
			HasPrev:     hasPrev,
		},
	}

	return response, nil
}

// UpdateLease updates a lease (financials and dates only, not tenant/unit)
func (s *LeaseService) UpdateLease(id int, req *models.UpdateLeaseRequest, userID, orgID int) (*models.LeaseWithDetails, error) {
	// Get existing lease
	existingLease, err := s.leaseRepo.GetByID(id)
	if err != nil {
		return nil, fmt.Errorf("failed to get lease: %w", err)
	}

	// Verify organization ownership
	if existingLease.OrganizationID != orgID {
		return nil, fmt.Errorf("lease not found")
	}

	// Store old values for audit
	oldLease := *existingLease

	if req.EndDate != nil {
		effectiveStart := existingLease.StartDate
		if req.StartDate != nil {
			parsed, err := time.Parse("2006-01-02", *req.StartDate)
			if err != nil {
				return nil, fmt.Errorf("invalid start_date format (expected YYYY-MM-DD): %w", err)
			}
			effectiveStart = parsed
		}
		endDate, err := time.Parse("2006-01-02", *req.EndDate)
		if err != nil {
			return nil, fmt.Errorf("invalid end_date format (expected YYYY-MM-DD): %w", err)
		}
		if !endDate.After(effectiveStart) {
			return nil, fmt.Errorf("end date must be after start date")
		}

		// duration_months isn't billing-relevant (nothing derives payment
		// periods from it) — it's purely a display/renewal-default value, so
		// deriving it here keeps it roughly in sync with the real date range
		// without forcing that range onto a whole-month boundary the way
		// setting duration_months directly would. Calendar-month arithmetic
		// (not a fixed day-length average) matters here: a submit that
		// round-trips the lease's existing start/end unchanged — e.g. saving
		// an edit to some other field — must reproduce the exact existing
		// duration_months, not silently drift it down by one from averaging
		// error (a 30.44-day average undercounts an exact 6-month span by a
		// full month).
		if req.DurationMonths == nil {
			months := (endDate.Year()-effectiveStart.Year())*12 + int(endDate.Month()) - int(effectiveStart.Month())
			if endDate.Day() < effectiveStart.Day() {
				months--
			}
			if months < 1 {
				months = 1
			}
			req.DurationMonths = &months
		}
	}

	// Update lease
	updatedLease, err := s.leaseRepo.Update(id, req)
	if err != nil {
		return nil, fmt.Errorf("failed to update lease: %w", err)
	}

	// Get lease with details
	leaseDetails, err := s.leaseRepo.GetByIDWithDetails(id)
	if err != nil {
		return nil, fmt.Errorf("failed to get lease details: %w", err)
	}

	// Log audit
	if s.auditService != nil {
		_ = s.auditService.LogUserAction(userID, "update", "leases", &id, oldLease, updatedLease)
	}

	return leaseDetails, nil
}

// DeleteLease hard deletes a lease (only for draft/future leases)
func (s *LeaseService) DeleteLease(id int, userID, orgID int) error {
	// Get existing lease
	existingLease, err := s.leaseRepo.GetByID(id)
	if err != nil {
		return fmt.Errorf("failed to get lease: %w", err)
	}

	// Verify organization ownership
	if existingLease.OrganizationID != orgID {
		return fmt.Errorf("lease not found")
	}

	// Only allow deletion for future leases
	now := time.Now()
	if existingLease.StartDate.Before(now) && existingLease.Active {
		return fmt.Errorf("cannot delete active or past leases, use terminate instead")
	}

	// Delete lease
	if err := s.leaseRepo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete lease: %w", err)
	}

	// Log audit
	if s.auditService != nil {
		_ = s.auditService.LogUserAction(userID, "delete", "leases", &id, existingLease, nil)
	}

	return nil
}

// TerminateLease soft deletes a lease (sets active to false with termination date)
func (s *LeaseService) TerminateLease(id int, userID, orgID int, terminationDateStr string) error {
	// Get existing lease
	existingLease, err := s.leaseRepo.GetByID(id)
	if err != nil {
		return fmt.Errorf("failed to get lease: %w", err)
	}

	// Verify organization ownership
	if existingLease.OrganizationID != orgID {
		return fmt.Errorf("lease not found")
	}

	// Only active leases can be terminated
	if !existingLease.Active {
		return fmt.Errorf("lease is not active")
	}

	// Parse termination date if provided
	var terminationDate *time.Time
	if terminationDateStr != "" {
		t, err := time.Parse("2006-01-02", terminationDateStr)
		if err != nil {
			return fmt.Errorf("invalid termination date format: %w", err)
		}
		terminationDate = &t
	} else {
		now := time.Now()
		terminationDate = &now
	}

	// Termination date cannot be before lease start date
	if terminationDate.Before(existingLease.StartDate) {
		return fmt.Errorf("termination date cannot be before lease start date")
	}

	// Soft delete lease — actually persists the move-out date and reason so
	// the lease record accurately reflects when the tenancy really ended.
	if err := s.leaseRepo.SoftDelete(id, *terminationDate, models.LeaseEndReasonTerminated); err != nil {
		return fmt.Errorf("failed to terminate lease: %w", err)
	}

	// Log audit
	if s.auditService != nil {
		oldLease := *existingLease
		newLease := *existingLease
		newLease.Active = false
		newLease.EndDate = *terminationDate
		reason := models.LeaseEndReasonTerminated
		newLease.EndReason = &reason
		_ = s.auditService.LogUserAction(userID, "terminate", "leases", &id, oldLease, newLease)
	}

	return nil
}

// RenewLease starts a new lease term for the same unit/tenant, closing out
// the current one instead of mutating it — so historical rent/duration/dates
// stay accurate for audit purposes even after a renewal.
func (s *LeaseService) RenewLease(id int, req *models.RenewLeaseRequest, userID, orgID int) (*models.LeaseWithDetails, error) {
	existingLease, err := s.leaseRepo.GetByID(id)
	if err != nil {
		return nil, fmt.Errorf("failed to get lease: %w", err)
	}
	if existingLease.OrganizationID != orgID {
		return nil, fmt.Errorf("lease not found")
	}
	if !existingLease.Active {
		return nil, fmt.Errorf("only an active lease can be renewed")
	}

	newLease, err := s.leaseRepo.RenewLease(id, req)
	if err != nil {
		return nil, fmt.Errorf("failed to renew lease: %w", err)
	}

	leaseDetails, err := s.leaseRepo.GetByIDWithDetails(newLease.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get renewed lease details: %w", err)
	}

	// Log audit
	if s.auditService != nil {
		_ = s.auditService.LogUserAction(userID, "renew", "leases", &newLease.ID, existingLease, leaseDetails)
	}

	return leaseDetails, nil
}

// GetLeasesByUnit retrieves leases for a specific unit
func (s *LeaseService) GetLeasesByUnit(unitID int, page, pageSize, orgID int) (*models.LeaseListResponse, error) {
	leases, total, err := s.leaseRepo.GetByUnitID(unitID, page, pageSize, orgID)
	if err != nil {
		return nil, fmt.Errorf("failed to get unit leases: %w", err)
	}

	totalPages := (total + pageSize - 1) / pageSize
	hasNext := page < totalPages
	hasPrev := page > 1

	response := &models.LeaseListResponse{
		Leases: leases,
		Pagination: &models.PaginationInfo{
			CurrentPage: page,
			PageSize:    pageSize,
			TotalItems:  total,
			TotalPages:  totalPages,
			HasNext:     hasNext,
			HasPrev:     hasPrev,
		},
	}

	return response, nil
}

// GetLeasesByTenant retrieves leases for a specific tenant
func (s *LeaseService) GetLeasesByTenant(tenantID int, page, pageSize, orgID int) (*models.LeaseListResponse, error) {
	leases, total, err := s.leaseRepo.GetByTenantID(tenantID, page, pageSize, orgID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant leases: %w", err)
	}

	totalPages := (total + pageSize - 1) / pageSize
	hasNext := page < totalPages
	hasPrev := page > 1

	response := &models.LeaseListResponse{
		Leases: leases,
		Pagination: &models.PaginationInfo{
			CurrentPage: page,
			PageSize:    pageSize,
			TotalItems:  total,
			TotalPages:  totalPages,
			HasNext:     hasNext,
			HasPrev:     hasPrev,
		},
	}

	return response, nil
}

// GetLeasesDue retrieves all leases with unpaid rent for the current month
func (s *LeaseService) GetLeasesDue(orgID int) ([]models.LeaseDue, error) {
	leasesDue, err := s.leaseRepo.GetLeasesDueForMonth(orgID)
	if err != nil {
		return nil, fmt.Errorf("failed to get leases due: %w", err)
	}
	return leasesDue, nil
}

// GetDueSummary retrieves summary statistics for unpaid rent
func (s *LeaseService) GetDueSummary(orgID int) (*models.DueSummary, error) {
	summary, err := s.leaseRepo.GetDueSummary(orgID)
	if err != nil {
		return nil, fmt.Errorf("failed to get due summary: %w", err)
	}
	return summary, nil
}

// UploadLeaseAttachment uploads an attachment for a lease
func (s *LeaseService) UploadLeaseAttachment(leaseID int, fileName string, data []byte, userID, orgID int) (*models.Attachment, error) {
	return s.UploadLeaseAttachmentWithKey(context.Background(), leaseID, fileName, data, userID, orgID, "")
}

func (s *LeaseService) UploadLeaseAttachmentWithKey(ctx context.Context, leaseID int, fileName string, data []byte, userID, orgID int, requestKey string) (*models.Attachment, error) {
	// Verify lease exists and belongs to org
	lease, err := s.leaseRepo.GetByID(leaseID)
	if err != nil {
		return nil, fmt.Errorf("lease not found")
	}
	if lease.OrganizationID != orgID {
		return nil, fmt.Errorf("lease not found")
	}

	// Validate file
	if len(data) == 0 {
		return nil, fmt.Errorf("uploaded file is empty")
	}
	if len(data) > models.MaxAttachmentFileSize {
		return nil, fmt.Errorf("file exceeds the maximum allowed size of %dMB", models.MaxAttachmentFileSize/(1024*1024))
	}

	detectedType := http.DetectContentType(data)
	if !slices.Contains(models.AllowedAttachmentContentTypes, detectedType) {
		return nil, fmt.Errorf("unsupported file type %q — only images and PDF files are allowed", detectedType)
	}

	if fileName == "" {
		fileName = "attachment"
	}

	var attachment *models.Attachment
	if shared, ok := s.attachmentRepo.(interfaces.AttachmentRequestUploaderInterface); ok {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		attachment, err = shared.UploadWithKey(ctx, "lease", leaseID, fileName, data, userID, requestKey)
	} else {
		if requestKey != "" {
			return nil, fmt.Errorf("upload identifiers are unsupported by this storage implementation")
		}
		attachment, err = s.attachmentRepo.CreateLeaseAttachment(leaseID, fileName, detectedType, len(data), data)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to store attachment: %w", err)
	}

	attachmentID := int(attachment.ID)
	if !attachment.Replayed {
		_ = s.auditService.LogUserAction(userID, "UPLOAD_LEASE_ATTACHMENT", "lease_attachments", &attachmentID, nil, map[string]interface{}{
			"lease_id":     leaseID,
			"file_name":    fileName,
			"file_size":    len(data),
			"content_type": detectedType,
		})
	}

	return attachment, nil
}

// GetLeaseAttachments lists all attachments for a lease
func (s *LeaseService) GetLeaseAttachments(leaseID, orgID int) ([]*models.Attachment, error) {
	// Verify lease exists and belongs to org
	lease, err := s.leaseRepo.GetByID(leaseID)
	if err != nil {
		return nil, fmt.Errorf("lease not found")
	}
	if lease.OrganizationID != orgID {
		return nil, fmt.Errorf("lease not found")
	}

	atts, err := s.attachmentRepo.GetAttachmentsByLeaseID(leaseID)
	if err != nil {
		return nil, fmt.Errorf("failed to get lease attachments: %w", err)
	}
	return atts, nil
}

// GetLeaseAttachmentFile returns an attachment's raw bytes for download
func (s *LeaseService) GetLeaseAttachmentFile(leaseID, attachmentID, orgID int) ([]byte, string, string, error) {
	// Verify lease exists and belongs to org
	lease, err := s.leaseRepo.GetByID(leaseID)
	if err != nil {
		return nil, "", "", fmt.Errorf("lease not found")
	}
	if lease.OrganizationID != orgID {
		return nil, "", "", fmt.Errorf("lease not found")
	}

	// Get attachment to verify it belongs to this lease
	attachment, err := s.attachmentRepo.GetLeaseAttachmentByID(attachmentID)
	if err != nil {
		return nil, "", "", fmt.Errorf("failed to get attachment: %w", err)
	}
	if attachment.LeaseID == nil || *attachment.LeaseID != int64(leaseID) {
		return nil, "", "", fmt.Errorf("attachment not found")
	}

	data, fileName, contentType, err := s.attachmentRepo.GetLeaseAttachmentFile(attachmentID)
	if err != nil {
		return nil, "", "", fmt.Errorf("failed to get attachment file: %w", err)
	}
	return data, fileName, contentType, nil
}

// DeleteLeaseAttachment removes a mistakenly-uploaded attachment
func (s *LeaseService) DeleteLeaseAttachment(leaseID, attachmentID, userID, orgID int) error {
	// Verify lease exists and belongs to org
	lease, err := s.leaseRepo.GetByID(leaseID)
	if err != nil {
		return fmt.Errorf("lease not found")
	}
	if lease.OrganizationID != orgID {
		return fmt.Errorf("lease not found")
	}

	// Get attachment to verify it belongs to this lease
	attachment, err := s.attachmentRepo.GetLeaseAttachmentByID(attachmentID)
	if err != nil {
		return fmt.Errorf("failed to get attachment: %w", err)
	}
	if attachment.LeaseID == nil || *attachment.LeaseID != int64(leaseID) {
		return fmt.Errorf("attachment not found")
	}

	if err := s.attachmentRepo.DeleteLeaseAttachment(attachmentID); err != nil {
		return fmt.Errorf("failed to delete attachment: %w", err)
	}

	_ = s.auditService.LogUserAction(userID, "DELETE_LEASE_ATTACHMENT", "lease_attachments", &attachmentID, attachment, nil)

	return nil
}
