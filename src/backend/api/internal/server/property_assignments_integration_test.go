package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestPropertyAssignmentsThroughServer(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	key := sha256.Sum256([]byte("pilot-test-encryption"))
	protector, err := appcrypto.NewNIDProtector(key[:], []byte("pilot-test-pepper"))
	require.NoError(t, err)
	cfg := &config.Config{JWTSecret: "pilot-regression-test-secret", JWTExpiration: time.Hour, NIDProtector: protector, InvitationAppURL: "https://app.example.com"}
	server := New(cfg, db)
	orgID := testutil.CreateTestOrganization(t, db)
	otherOrg := testutil.CreateTestOrganization(t, db)
	manager := testutil.CreateTestUser(t, db)
	admin := testutil.CreateTestUser(t, db)
	accountant := testutil.CreateTestUser(t, db)
	for id, role := range map[int]string{manager: "PropertyManager", admin: "ORG_ADMIN", accountant: "Accountant"} {
		_, err := db.Exec(`INSERT INTO user_organization_roles(user_id,organization_id,role) VALUES($1,$2,$3)`, id, orgID, role)
		require.NoError(t, err)
	}
	type propertyFixture struct{ property, building, unit, tenant, lease, payment int }
	makeProperty := func(name string, org int) propertyFixture {
		var f propertyFixture
		require.NoError(t, db.QueryRow(`INSERT INTO properties(property_name,property_code,address,property_type,organization_id) VALUES($1,$1,'Address','Residential',$2) RETURNING id`, name, org).Scan(&f.property))
		f.building = testutil.CreateTestBuilding(t, db, f.property, org)
		_, err := db.Exec("UPDATE buildings SET total_floors=1 WHERE id=$1", f.building)
		require.NoError(t, err)
		f.unit = testutil.CreateTestUnit(t, db, f.building, org)
		f.tenant = testutil.CreateTestTenant(t, db, org)
		_, err = db.Exec("UPDATE tenants SET name=$1 WHERE id=$2", name, f.tenant)
		require.NoError(t, err)
		require.NoError(t, db.QueryRow(`INSERT INTO leases(unit_id,tenant_id,lease_type,start_date,end_date,duration_months,monthly_rent,security_deposit,active,organization_id)
   VALUES($1,$2,'Residential',CURRENT_DATE-30,CURRENT_DATE+300,12,1000,1000,true,$3) RETURNING id`, f.unit, f.tenant, org).Scan(&f.lease))
		require.NoError(t, db.QueryRow(`INSERT INTO payments(unit_id,tenant_id,building_id,property_id,organization_id,month,year,amount_due,amount_paid,status,due_date)
   VALUES($1,$2,$3,$4,$5,EXTRACT(MONTH FROM CURRENT_DATE)::int,EXTRACT(YEAR FROM CURRENT_DATE)::int,1000,200,'Partial',CURRENT_DATE) RETURNING id`, f.unit, f.tenant, f.building, f.property, org).Scan(&f.payment))
		return f
	}
	assigned := makeProperty("ASSIGNED_PROPERTY", orgID)
	hidden := makeProperty("HIDDEN_PROPERTY", orgID)
	foreign := makeProperty("FOREIGN_PROPERTY", otherOrg)
	// The same tenant can retain financial history in an unassigned property.
	// Reports must scope the payment and lease joins, not just the tenant row.
	_, err = db.Exec("UPDATE leases SET tenant_id=$1 WHERE id=$2", assigned.tenant, hidden.lease)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE payments SET tenant_id=$1 WHERE id=$2", assigned.tenant, hidden.payment)
	require.NoError(t, err)
	token := func(userID int, role string, org int) string {
		audience := "customer"
		if role == "SUPER_ADMIN" {
			audience = "operations"
		}
		value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": userID, "role": role, "organization_id": org, "aud": audience, "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte(cfg.JWTSecret))
		require.NoError(t, err)
		return value
	}
	request := func(method, path, body string, userID int, role string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token(userID, role, orgID))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		response := httptest.NewRecorder()
		server.router.ServeHTTP(response, req)
		return response
	}
	for _, role := range []string{"PropertyManager", "Accountant"} {
		id := manager
		if role == "Accountant" {
			id = accountant
		}
		response := request("PUT", fmt.Sprintf("/properties/%d/managers/%d", assigned.property, manager), "{}", id, role)
		require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	}
	for _, id := range []int{accountant, admin} {
		response := request("PUT", fmt.Sprintf("/properties/%d/managers/%d", assigned.property, id), "{}", admin, "ORG_ADMIN")
		require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
	}
	response := request("PUT", fmt.Sprintf("/properties/%d/managers/%d", foreign.property, manager), "{}", admin, "ORG_ADMIN")
	require.Equal(t, http.StatusBadRequest, response.Code, response.Body.String())
	response = request("PUT", fmt.Sprintf("/properties/%d/managers/%d", assigned.property, manager), "{}", admin, "ORG_ADMIN")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	response = request("GET", fmt.Sprintf("/properties/%d/managers", assigned.property), "", admin, "ORG_ADMIN")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"assigned":true`)
	_, scopeErr := repositories.NewBuildingRepository(db).WithPropertyScope(&repositories.PropertyScope{UserID: manager, OrganizationID: orgID}).Search(&models.BuildingSearchFilters{OrganizationID: &orgID, Limit: 20})
	require.NoError(t, scopeErr)
	// Prime the organization-wide cache before a scoped manager reads it.
	adminMetrics := request("GET", "/reports/dashboard-metrics", "", admin, "ORG_ADMIN")
	require.Equal(t, http.StatusOK, adminMetrics.Code)
	for _, path := range []string{"/properties", "/properties/search?q=PROPERTY", "/buildings", "/buildings/search", "/tenants", "/leases", "/leases/due", "/leases/due/summary", "/payments", "/payments/search?q=PROPERTY", "/dashboard/summary", "/reports/ledger", "/reports/collection-summary", "/reports/payment-analysis", "/reports/tenant-summary", "/reports/property-analytics", "/reports/dashboard-metrics"} {
		t.Run("scoped_"+path, func(t *testing.T) {
			response := request("GET", path, "", manager, "PropertyManager")
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			require.NotContains(t, response.Body.String(), "HIDDEN_PROPERTY")
			require.NotContains(t, response.Body.String(), "FOREIGN_PROPERTY")
			if path == "/reports/dashboard-metrics" {
				var metrics map[string]any
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &metrics))
				require.Equal(t, float64(1000), metrics["collection_summary"].(map[string]any)["total_due"])
			}
			if path == "/dashboard/summary" {
				var summary map[string]any
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &summary))
				require.Equal(t, float64(1000), summary["total_due"])
				require.Equal(t, float64(1), summary["property_count"])
				require.Equal(t, float64(1), summary["building_count"])
			}
		})
	}
	tenantReport := request("GET", "/reports/tenant-summary", "", manager, "PropertyManager")
	var report map[string]any
	require.NoError(t, json.Unmarshal(tenantReport.Body.Bytes(), &report))
	entries := report["tenants"].([]any)
	require.Len(t, entries, 1)
	require.Equal(t, float64(1000), entries[0].(map[string]any)["total_due"])
	require.Equal(t, float64(200), entries[0].(map[string]any)["total_paid"])
	for _, f := range []propertyFixture{hidden, foreign} {
		for _, resource := range []struct {
			kind string
			id   int
		}{{"properties", f.property}, {"buildings", f.building}, {"units", f.unit}, {"tenants", f.tenant}, {"leases", f.lease}, {"payments", f.payment}} {
			response := request("GET", fmt.Sprintf("/%s/%d", resource.kind, resource.id), "", manager, "PropertyManager")
			require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
		}
	}
	// A tenant's active lease elsewhere must not leak through its detail summary.
	_, err = db.Exec("UPDATE leases SET active=false WHERE id=$1", assigned.lease)
	require.NoError(t, err)
	tenantDetails := request("GET", fmt.Sprintf("/tenants/%d", assigned.tenant), "", manager, "PropertyManager")
	require.Equal(t, http.StatusOK, tenantDetails.Code)
	var detail map[string]any
	require.NoError(t, json.Unmarshal(tenantDetails.Body.Bytes(), &detail))
	require.Equal(t, float64(0), detail["active_leases"])
	// Every bulk item and referenced parent must be authorized before any write.
	response = request("POST", "/payments/bulk", fmt.Sprintf(`[{"property_id":%d},{"property_id":%d}]`, assigned.property, hidden.property), manager, "PropertyManager")
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	response = request("POST", "/units", fmt.Sprintf(`{"building_id":%d}`, hidden.building), manager, "PropertyManager")
	require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	response = request("POST", "/properties", `{}`, accountant, "Accountant")
	require.Equal(t, http.StatusForbidden, response.Code)
	response = request("POST", "/properties", `{}`, manager, "PropertyManager")
	require.Equal(t, http.StatusForbidden, response.Code)
	response = request("GET", "/properties", "", admin, "SUPER_ADMIN")
	require.Equal(t, http.StatusForbidden, response.Code)
	// Admin sees the full organization and never sees the foreign one.
	response = request("GET", "/properties", "", admin, "ORG_ADMIN")
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), "HIDDEN_PROPERTY")
	require.NotContains(t, response.Body.String(), "FOREIGN_PROPERTY")
	response = request("DELETE", fmt.Sprintf("/properties/%d/managers/%d", assigned.property, manager), "", admin, "ORG_ADMIN")
	require.Equal(t, http.StatusOK, response.Code)
	response = request("GET", fmt.Sprintf("/properties/%d", assigned.property), "", manager, "PropertyManager")
	require.Equal(t, http.StatusForbidden, response.Code)
	response = request("GET", "/dashboard/summary", "", manager, "PropertyManager")
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), `"total_due":0`)
	// Stale role claims stop working immediately after a membership change.
	_, err = db.Exec("UPDATE user_organization_roles SET role='Accountant' WHERE user_id=$1 AND organization_id=$2", manager, orgID)
	require.NoError(t, err)
	response = request("GET", "/properties", "", manager, "PropertyManager")
	require.Equal(t, http.StatusForbidden, response.Code)
	_, err = db.Exec("UPDATE user_organization_roles SET role='PropertyManager' WHERE user_id=$1 AND organization_id=$2", manager, orgID)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE users SET active=false WHERE id=$1", manager)
	require.NoError(t, err)
	response = request("GET", "/properties", "", manager, "PropertyManager")
	require.Equal(t, http.StatusForbidden, response.Code)
	// Membership and property foreign keys reject cross-organization assignments even outside the API.
	_, err = db.Exec("INSERT INTO property_manager_assignments(property_id,user_id,organization_id) VALUES($1,$2,$3)", foreign.property, manager, orgID)
	require.Error(t, err)
	// Keep this repository check explicit so a future API-only gate cannot replace persistence scoping.
	managers, err := repositories.NewPropertyAssignmentRepository(db).ListManagers(foreign.property, orgID)
	require.Error(t, err)
	require.Nil(t, managers)
}
