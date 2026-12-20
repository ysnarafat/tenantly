package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/interfaces"
)

// RequirePropertyAssignments guards direct resources and every referenced resource
// before mutations. Collection reads use request-scoped repositories separately.
func RequirePropertyAssignments(repo interfaces.PropertyAssignmentRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") != RolePropertyManager {
			c.Next()
			return
		}
		org, ok := c.Get("organization_id")
		orgID, valid := org.(*int)
		if !ok || !valid || orgID == nil || *orgID < 1 {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Organization context required"})
			return
		}
		deny := func() {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Property assignment required", "code": "PROPERTY_ASSIGNMENT_REQUIRED"})
		}
		check := func(kind string, id int) bool {
			if id < 1 {
				return false
			}
			allowed, err := repo.CanAccessResource(c.GetInt("user_id"), *orgID, kind, id)
			return err == nil && allowed
		}
		path := strings.TrimPrefix(c.FullPath(), "/api/v1/")
		parts := strings.Split(path, "/")
		roots := map[string]string{"properties": "property_id", "buildings": "building_id", "units": "unit_id", "tenants": "tenant_id", "leases": "lease_id", "payments": "payment_id", "billing-runs": "billing_run_id"}
		if kind, resource := roots[parts[0]]; resource {
			if len(parts) > 1 && parts[1] == ":id" {
				id, err := strconv.Atoi(c.Param("id"))
				if err != nil || !check(kind, id) {
					deny()
					return
				}
			}
			if parts[0] == "properties" && len(parts) == 1 && c.Request.Method == http.MethodPost {
				deny()
				return
			}
		} else if parts[0] != "auth" && parts[0] != "users" && parts[0] != "reports" && parts[0] != "dashboard" && parts[0] != "attachments" {
			// Unrecognized modules must opt into scoped access before managers may use them.
			deny()
			return
		}
		for _, kind := range []string{"property_id", "building_id", "unit_id", "tenant_id", "lease_id", "payment_id"} {
			for _, raw := range append(c.QueryArray(kind), c.Param(kind)) {
				if raw == "" {
					continue
				}
				id, err := strconv.Atoi(raw)
				if err != nil || !check(kind, id) {
					deny()
					return
				}
			}
		}
		if c.Request.Body != nil && strings.Contains(c.GetHeader("Content-Type"), "application/json") {
			// Reuse Gin's body limit. Restore the body for the actual request handler.
			data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20))
			if err != nil {
				c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Request body too large"})
				return
			}
			c.Request.Body = io.NopCloser(bytes.NewReader(data))
			var body any
			decoder := json.NewDecoder(bytes.NewReader(data))
			decoder.UseNumber()
			if err := decoder.Decode(&body); err != nil {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON"})
				return
			}
			var validate func(any) bool
			validate = func(value any) bool {
				switch typed := value.(type) {
				case []any:
					for _, item := range typed {
						if !validate(item) {
							return false
						}
					}
				case map[string]any:
					for key, item := range typed {
						switch key {
						case "property_id", "building_id", "unit_id", "tenant_id", "lease_id", "payment_id":
							if item == nil {
								continue
							}
							number, ok := item.(json.Number)
							if !ok {
								return false
							}
							id, err := strconv.Atoi(string(number))
							if err != nil || !check(key, id) {
								return false
							}
						default:
							if !validate(item) {
								return false
							}
						}
					}
				}
				return true
			}
			if !validate(body) {
				deny()
				return
			}
		}
		c.Next()
	}
}
