package services

import (
	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/models"
	"testing"
)

func TestPropertyRoleCheckRequiresAssignmentContextForManagers(t *testing.T) {
	service := NewPropertyService(nil, nil)
	for _, role := range []string{"Admin", "ORG_ADMIN", "Accountant"} {
		require.NoError(t, service.ValidatePropertyAccess(role, 1))
	}
	require.Error(t, service.ValidatePropertyAccess("PropertyManager", 1))
	require.Error(t, service.ValidatePropertyAccess("unknown", 1))
}
func TestPaymentManagerAccessFailsClosedWithoutAssignments(t *testing.T) {
	service := &PaymentService{}
	payment := &models.PaymentWithDetails{Payment: models.Payment{OrganizationID: 1, PropertyID: 2}}
	require.False(t, service.CanUserAccessPayment(7, "PropertyManager", payment, 1))
	require.False(t, service.CanUserAccessPayment(7, "Admin", payment, 9))
	require.True(t, service.CanUserAccessPayment(7, "ORG_ADMIN", payment, 1))
}
