package server

import (
	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/database"
	"github.com/ysnarafat/tenantly/internal/middleware"
	"github.com/ysnarafat/tenantly/internal/repositories"
	"github.com/ysnarafat/tenantly/internal/services"
)

// propertyScopedServices constructs request-local services for managers. No
// mutable scope or handler state is shared between concurrent users or orgs.
func (s *Server) propertyScopedServices() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") != middleware.RolePropertyManager {
			c.Next()
			return
		}
		orgValue, _ := c.Get("organization_id")
		orgID, ok := orgValue.(*int)
		if !ok || orgID == nil {
			c.AbortWithStatus(403)
			return
		}
		scope := &repositories.PropertyScope{UserID: c.GetInt("user_id"), OrganizationID: *orgID}
		property := repositories.NewPropertyRepository(s.db).WithPropertyScope(scope)
		building := repositories.NewBuildingRepository(s.db).WithPropertyScope(scope)
		unit := repositories.NewUnitRepository(s.db).WithPropertyScope(scope)
		tenant := repositories.NewTenantRepository(s.db, s.config.NIDProtector).WithPropertyScope(scope)
		lease := repositories.NewLeaseRepository(s.db).WithPropertyScope(scope)
		payment := repositories.NewPaymentRepository(s.db).WithPropertyScope(scope)
		attachment := repositories.NewAttachmentRepository(s.db)
		audit := database.NewAuditService(s.db)
		paymentService := services.NewPaymentService(payment, repositories.NewPaymentTransactionRepository(s.db), repositories.NewPaymentTransactionAttachmentRepository(s.db), repositories.NewReceiptAccessTokenRepository(s.db), repositories.NewNotificationRepository(s.db), lease, unit, building, property, audit, repositories.NewUserRepository(s.db), s.config.PublicAppURL)
		paymentService.SetPropertyAssignments(repositories.NewPropertyAssignmentRepository(s.db))
		c.Set("propertyService", services.NewPropertyService(property, audit))
		c.Set("buildingService", services.NewBuildingService(building, property, audit, services.NewBuildingMetadataValidator()))
		c.Set("unitService", services.NewUnitService(unit, building, property, audit))
		c.Set("tenantService", services.NewTenantService(tenant, lease, attachment, audit))
		c.Set("leaseService", services.NewLeaseService(lease, tenant, unit, repositories.NewLeaseChargeRepository(s.db), attachment, audit))
		c.Set("paymentService", paymentService)
		c.Set("reportService", services.NewReportService(payment, property))
		c.Next()
	}
}
