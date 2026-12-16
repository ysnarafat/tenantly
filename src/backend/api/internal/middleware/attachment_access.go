package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/interfaces"
)

// RequireActiveAttachmentMember revalidates membership and role for file access,
// so disabling a user or revoking membership takes effect before token expiry.
func RequireActiveAttachmentMember(users interfaces.UserRepositoryInterface, organizations interfaces.OrganizationRepositoryInterface, members interfaces.UserOrganizationRoleRepositoryInterface) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := users.GetByID(c.GetInt("user_id"))
		if err != nil || user == nil || !user.Active {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "File access denied", "code": "ATTACHMENT_ACCESS_DENIED"})
			return
		}
		org, err := organizations.GetByID(c.GetInt("org_id"))
		if err != nil || org == nil || !org.Active {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "File access denied", "code": "ATTACHMENT_ACCESS_DENIED"})
			return
		}
		membership, err := members.GetByUserAndOrg(user.ID, org.ID)
		if err != nil || membership == nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "File access denied", "code": "ATTACHMENT_ACCESS_DENIED"})
			return
		}
		c.Set("role", membership.Role)
		c.Next()
	}
}
