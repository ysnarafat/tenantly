package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/interfaces"
	"net/http"
)

// RequireCurrentMembership rejects stale role claims after membership changes.
func RequireCurrentMembership(memberships interfaces.UserOrganizationRoleRepositoryInterface, users interfaces.UserRepositoryInterface) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.GetInt("user_id")
		membership, err := memberships.GetByUserAndOrg(userID, c.GetInt("org_id"))
		if err != nil || membership == nil || membership.Role != c.GetString("role") {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Organization membership has changed; sign in again", "code": "MEMBERSHIP_CHANGED"})
			return
		}
		user, err := users.GetByID(userID)
		if err != nil || user == nil || !user.Active {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Account unavailable"})
			return
		}
		c.Next()
	}
}
