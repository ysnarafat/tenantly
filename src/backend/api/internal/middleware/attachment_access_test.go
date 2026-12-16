package middleware

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
	"net/http"
	"net/http/httptest"
	"testing"
)

type attachmentUserRepo struct {
	interfaces.UserRepositoryInterface
	active bool
}

func (m attachmentUserRepo) GetByID(int) (*models.User, error) {
	return &models.User{ID: 1, Active: m.active}, nil
}

type attachmentOrgRepo struct {
	interfaces.OrganizationRepositoryInterface
	active bool
}

func (m attachmentOrgRepo) GetByID(int) (*models.Organization, error) {
	return &models.Organization{ID: 2, Active: m.active}, nil
}

type attachmentMemberRepo struct {
	interfaces.UserOrganizationRoleRepositoryInterface
	role    string
	revoked bool
}

func (m attachmentMemberRepo) GetByUserAndOrg(int, int) (*models.UserOrganizationRole, error) {
	if m.revoked {
		return nil, errors.New("revoked")
	}
	return &models.UserOrganizationRole{Role: m.role}, nil
}
func TestAttachmentAccessRevalidatesMembershipAndRole(t *testing.T) {
	for _, test := range []struct {
		name               string
		user, org, revoked bool
		role               string
		status             int
	}{
		{"active admin", true, true, false, "Admin", 200},
		{"disabled user", false, true, false, "Admin", 403},
		{"disabled organization", true, false, false, "Admin", 403},
		{"revoked membership", true, true, true, "Admin", 403},
		{"stale admin token now accountant", true, true, false, "Accountant", 403},
	} {
		t.Run(test.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			router := gin.New()
			router.GET("/files", func(c *gin.Context) { c.Set("user_id", 1); c.Set("org_id", 2); c.Set("role", "Admin"); c.Next() }, RequireActiveAttachmentMember(attachmentUserRepo{active: test.user}, attachmentOrgRepo{active: test.org}, attachmentMemberRepo{role: test.role, revoked: test.revoked}), RequireAdminOrPropertyManager(), func(c *gin.Context) { c.Status(200) })
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/files", nil))
			require.Equal(t, test.status, response.Code)
		})
	}
}
