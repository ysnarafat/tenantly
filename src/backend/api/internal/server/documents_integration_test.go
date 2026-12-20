package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/config"
	appcrypto "github.com/ysnarafat/tenantly/internal/crypto"
	"github.com/ysnarafat/tenantly/internal/models"
	"github.com/ysnarafat/tenantly/internal/repositories"
	"github.com/ysnarafat/tenantly/internal/testutil"
)

func TestDocumentsUploadDownloadIsolationAndDelete(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	key := sha256.Sum256([]byte("document-pilot-tests"))
	protector, err := appcrypto.NewNIDProtector(key[:], []byte("document-test-pepper"))
	require.NoError(t, err)
	cfg := &config.Config{JWTSecret: "document-test-signing-key", NIDProtector: protector}
	server := New(cfg, db)
	admin := testutil.CreateTestUser(t, db)
	manager := testutil.CreateTestUser(t, db)
	accountant := testutil.CreateTestUser(t, db)
	foreignAdmin := testutil.CreateTestUser(t, db)
	foreignOrg := testutil.CreateTestOrganization(t, db)
	for userID, role := range map[int]string{admin: "Admin", manager: "PropertyManager", accountant: "Accountant", foreignAdmin: "Admin"} {
		org := 1
		if userID == foreignAdmin {
			org = foreignOrg
		}
		_, err := db.Exec("INSERT INTO user_organization_roles(user_id,organization_id,role) VALUES($1,$2,$3)", userID, org, role)
		require.NoError(t, err)
	}
	property := testutil.CreateTestProperty(t, db)
	building := testutil.CreateTestBuilding(t, db, property, 1)
	unit := testutil.CreateTestUnit(t, db, building, 1)
	tenant := testutil.CreateTestTenant(t, db, 1)
	var lease int
	require.NoError(t, db.QueryRow(`INSERT INTO leases(unit_id,tenant_id,lease_type,start_date,end_date,duration_months,monthly_rent,security_deposit,active,organization_id)
 VALUES($1,$2,'Residential',CURRENT_DATE-1,CURRENT_DATE+300,12,1000,1000,true,1) RETURNING id`, unit, tenant).Scan(&lease))
	assignments := repositories.NewPropertyAssignmentRepository(db)
	require.NoError(t, assignments.Assign(property, manager, 1, admin))
	auth := func(userID int) string {
		role := "Admin"
		org := 1
		if userID == manager {
			role = "PropertyManager"
		}
		if userID == accountant {
			role = "Accountant"
		}
		if userID == foreignAdmin {
			org = foreignOrg
		}
		value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": userID, "role": role, "organization_id": org, "aud": "customer", "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte(cfg.JWTSecret))
		require.NoError(t, err)
		return value
	}
	request := func(method, path string, userID int, body *bytes.Buffer, contentType string) *httptest.ResponseRecorder {
		if body == nil {
			body = &bytes.Buffer{}
		}
		req := httptest.NewRequest(method, "/api/v1"+path, body)
		req.Header.Set("Authorization", "Bearer "+auth(userID))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		response := httptest.NewRecorder()
		server.router.ServeHTTP(response, req)
		return response
	}
	upload := func(path, kind string, id, userID int, data []byte) *httptest.ResponseRecorder {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		require.NoError(t, writer.WriteField("entity_type", kind))
		require.NoError(t, writer.WriteField("entity_id", strconv.Itoa(id)))
		part, err := writer.CreateFormFile("file", map[bool]string{true: "legacy-contract.pdf", false: "contract.pdf"}[path != "/attachments"])
		require.NoError(t, err)
		_, err = part.Write(data)
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		return request("POST", path, userID, &body, writer.FormDataContentType())
	}
	pdf := []byte("%PDF-1.4\nPilot document bytes\n%%EOF")
	docs := []models.Document{}
	for _, target := range []struct {
		kind string
		id   int
	}{{"tenant", tenant}, {"lease", lease}} {
		response := upload("/attachments", target.kind, target.id, manager, pdf)
		require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
		var document models.Document
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &document))
		require.Equal(t, target.kind, document.EntityType)
		require.Equal(t, "application/pdf", document.ContentType)
		docs = append(docs, document)
		for _, reader := range []int{manager, admin, accountant} {
			response = request("GET", "/attachments/"+document.ID+"/download", reader, nil, "")
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			require.Equal(t, pdf, response.Body.Bytes())
			require.Contains(t, response.Header().Get("Content-Disposition"), "attachment;")
			require.Equal(t, "private, no-store", response.Header().Get("Cache-Control"))
		}
		response = request("GET", "/attachments/"+document.ID+"/download", foreignAdmin, nil, "")
		require.Equal(t, http.StatusNotFound, response.Code)
		response = request("DELETE", "/attachments/"+document.ID, accountant, nil, "")
		require.Equal(t, http.StatusForbidden, response.Code)
		response = request("GET", "/attachments/targets?entity_type="+target.kind, manager, nil, "")
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), fmt.Sprintf(`"id":%d`, target.id))
	}
	response := request("GET", "/attachments", manager, nil, "")
	require.Equal(t, http.StatusOK, response.Code)
	var list []models.Document
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &list))
	require.Len(t, list, 2)
	response = request("GET", "/attachments?entity_type=building&entity_id="+strconv.Itoa(building), manager, nil, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &list))
	require.Empty(t, list)
	for _, path := range []string{fmt.Sprintf("/properties/%d/attachments", property), fmt.Sprintf("/buildings/%d/attachments", building)} {
		response = request("POST", path, admin, nil, "")
		require.Equal(t, http.StatusNotImplemented, response.Code, response.Body.String())
	}
	response = upload("/attachments", "property", property, admin, pdf)
	require.Equal(t, http.StatusNotImplemented, response.Code, response.Body.String())
	response = upload("/attachments", "tenant", tenant, accountant, pdf)
	require.Equal(t, http.StatusForbidden, response.Code)
	response = upload("/attachments", "tenant", tenant, foreignAdmin, pdf)
	require.Equal(t, http.StatusNotFound, response.Code)
	for _, bad := range [][]byte{nil, []byte("<html><script>alert(1)</script></html>"), append(pdf, make([]byte, models.MaxAttachmentFileSize)...)} {
		response = upload("/attachments", "tenant", tenant, admin, bad)
		require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
	}
	// Existing entity-specific endpoints remain compatible and appear in Documents.
	response = upload(fmt.Sprintf("/tenants/%d/attachments", tenant), "tenant", tenant, admin, pdf)
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	response = request("GET", fmt.Sprintf("/tenants/%d/attachments", tenant), admin, nil, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), "contract.pdf")
	// A manager loses list and byte access immediately after removal.
	require.NoError(t, assignments.Unassign(property, manager, 1))
	response = request("GET", "/attachments", manager, nil, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "[]", response.Body.String())
	for _, document := range docs {
		response = request("GET", "/attachments/"+document.ID+"/download", manager, nil, "")
		require.Equal(t, http.StatusNotFound, response.Code)
		response = request("DELETE", "/attachments/"+document.ID, manager, nil, "")
		require.Equal(t, http.StatusNotFound, response.Code)
		response = request("DELETE", "/attachments/"+document.ID, admin, nil, "")
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		response = request("GET", "/attachments/"+document.ID, admin, nil, "")
		require.Equal(t, http.StatusNotFound, response.Code)
	}
}
