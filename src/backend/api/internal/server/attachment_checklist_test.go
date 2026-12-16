package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/config"
	"github.com/ysnarafat/tenantly/internal/models"
	"github.com/ysnarafat/tenantly/internal/repositories"
	"github.com/ysnarafat/tenantly/internal/testutil"
)

func TestAttachmentChecklistRoutesAuthorization(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, key := range []string{"ATTACHMENT_STORAGE_ACTIVE", "ATTACHMENT_STORAGE_LOCATIONS", "ATTACHMENT_SCAN_ADDRESS"} {
		t.Setenv(key, "")
	}
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	org := testutil.CreateTestOrganization(t, db)
	otherOrg := testutil.CreateTestOrganization(t, db)
	user := testutil.CreateTestUser(t, db)
	tenant := testutil.CreateTestTenant(t, db, org)
	members := repositories.NewUserOrganizationRoleRepository(db)
	require.NoError(t, members.Upsert(user, org, "Admin"))
	cfg := &config.Config{JWTSecret: "checklist-route-test-secret", Environment: "development"}
	server := New(cfg, db)
	token := func(organization int) string {
		value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": user, "role": "Admin", "organization_id": organization, "aud": "customer", "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte(cfg.JWTSecret))
		require.NoError(t, err)
		return value
	}
	request := func(method, path, body string, organization int) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/v1/attachments"+path, bytes.NewBufferString(body))
		r.Header.Set("Authorization", "Bearer "+token(organization))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		server.router.ServeHTTP(w, r)
		return w
	}
	response := request("POST", "/requirements", `{"entity_type":"tenant","name":"Identity evidence"}`, org)
	require.Equal(t, 201, response.Code, response.Body.String())
	var requirement models.AttachmentRequirement
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &requirement))
	require.Positive(t, requirement.ID)
	require.Equal(t, 200, request("GET", fmt.Sprintf("/checklists/tenant/%d", tenant), "", org).Code)
	var fileID, routeID int64
	require.NoError(t, db.QueryRow(`INSERT INTO attachments (organization_id,original_filename,content_type,file_size,legacy_blob,status) VALUES ($1,'identity.pdf','application/pdf',8,$2,'ready') RETURNING id`, org, []byte("%PDF-1.4")).Scan(&fileID))
	require.NoError(t, db.QueryRow(`INSERT INTO attachment_links (attachment_id,organization_id,entity_type,entity_id,original_filename) VALUES ($1,$2,'tenant',$3,'identity.pdf') RETURNING id`, fileID, org, tenant).Scan(&routeID))
	path := fmt.Sprintf("/checklists/tenant/%d/%d", tenant, requirement.ID)
	body := fmt.Sprintf(`{"attachment_id":%d}`, routeID)
	require.Equal(t, 400, request("PUT", path, `{}`, org).Code, "missing file must not clear an assignment")
	require.NoError(t, members.Upsert(user, org, "PropertyManager"))
	require.Equal(t, 403, request("POST", "/requirements", `{"entity_type":"tenant","name":"Another requirement"}`, org).Code)
	require.Equal(t, 200, request("PUT", path, body, org).Code, "property managers can assign already linked files")
	require.NoError(t, members.Upsert(user, org, "Accountant"))
	require.Equal(t, 200, request("GET", fmt.Sprintf("/checklists/tenant/%d", tenant), "", org).Code)
	require.Equal(t, 403, request("PUT", path, body, org).Code, "stale Admin token must not authorize writes")
	require.Equal(t, 403, request("DELETE", path, "", org).Code)
	require.Equal(t, 403, request("GET", "/requirements?entity_type=tenant", "", otherOrg).Code)
	require.NoError(t, members.Upsert(user, otherOrg, "Admin"))
	require.Equal(t, 404, request("DELETE", fmt.Sprintf("/requirements/%d", requirement.ID), "", otherOrg).Code)
	require.Equal(t, 404, request("GET", fmt.Sprintf("/checklists/tenant/%d", tenant), "", otherOrg).Code)
	require.NoError(t, members.Upsert(user, org, "ORG_ADMIN"))
	require.Equal(t, 200, request("PUT", fmt.Sprintf("/requirements/%d", requirement.ID), `{"name":"Identity document"}`, org).Code)
	require.NoError(t, members.Delete(user, org))
	require.Equal(t, 403, request("GET", "/requirements?entity_type=tenant", "", org).Code)
}
