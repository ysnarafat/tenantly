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
	"github.com/ysnarafat/tenantly/internal/testutil"
)

func TestRentalWorkflowThroughAPI(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	key := sha256.Sum256([]byte("core-workflow-test-key"))
	protector, err := appcrypto.NewNIDProtector(key[:], []byte("workflow-pepper"))
	require.NoError(t, err)
	cfg := &config.Config{JWTSecret: "workflow-signing-key", NIDProtector: protector}
	server := New(cfg, db)
	org := testutil.CreateTestOrganization(t, db)
	admin := testutil.CreateTestUser(t, db)
	manager := 0
	for userID, role := range map[int]string{admin: "ORG_ADMIN"} {
		_, err := db.Exec(`INSERT INTO user_organization_roles(user_id,organization_id,role) VALUES($1,$2,$3)`, userID, org, role)
		require.NoError(t, err)
	}
	role := "ORG_ADMIN"
	userID := admin
	request := func(method, path, body string, status int) map[string]any {
		t.Helper()
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": userID, "role": role, "organization_id": org, "aud": "customer", "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte(cfg.JWTSecret))
		require.NoError(t, err)
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		response := httptest.NewRecorder()
		server.router.ServeHTTP(response, req)
		require.Equal(t, status, response.Code, "%s %s: %s", method, path, response.Body.String())
		if response.Header().Get("Content-Type") == "application/pdf" {
			require.True(t, strings.HasPrefix(response.Body.String(), "%PDF-"))
			return nil
		}
		var result map[string]any
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result), response.Body.String())
		return result
	}
	managerUser := request("POST", "/users", `{"username":"workflow_manager","email":"workflow-manager@example.test","password":"ValidPass123!","first_name":"Workflow","last_name":"Manager","role":"PropertyManager"}`, http.StatusCreated)
	manager = int(managerUser["id"].(float64))
	property := request("POST", "/properties", `{"property_name":"Pilot Home","property_code":"PILOT","address":"Dhaka, Bangladesh","property_type":"Residential"}`, http.StatusCreated)
	propertyID := int(property["id"].(float64))
	building := request("POST", "/buildings", fmt.Sprintf(`{"property_id":%d,"building_name":"Main Building","building_code":"MAIN","building_type":"Residential","total_floors":2,"has_elevator":false}`, propertyID), http.StatusCreated)
	buildingID := int(building["building"].(map[string]any)["id"].(float64))
	unit := request("POST", "/units", fmt.Sprintf(`{"property_id":%d,"building_id":%d,"unit_number":"A1","unit_type":"Apartment","floor":1}`, propertyID, buildingID), http.StatusCreated)
	unitID := int(unit["id"].(float64))
	tenant := request("POST", "/tenants", `{"name":"Pilot Tenant","tenant_type":"Individual","phone_number":"01712345678","nid_number":"1234567890","address":"Dhaka"}`, http.StatusCreated)
	tenantID := int(tenant["id"].(float64))
	require.NotContains(t, tenant, "nid_number")
	today := time.Now().UTC()
	end := today.AddDate(1, 0, 0).Format("2006-01-02")
	request("POST", "/leases", fmt.Sprintf(`{"unit_id":%d,"tenant_id":%d,"lease_type":"Residential","start_date":"%s","end_date":"%s","duration_months":12,"monthly_rent":10000,"security_deposit":10000}`, unitID, tenantID, today.AddDate(0, -1, 0).Format("2006-01-02"), end), http.StatusCreated)
	// Assign the manager, then run the financial workflow using that scoped role.
	request("PUT", fmt.Sprintf("/properties/%d/managers/%d", propertyID, manager), `{}`, http.StatusOK)
	role = "PropertyManager"
	userID = manager
	run := request("POST", "/billing-runs", fmt.Sprintf(`{"building_id":%d,"month":%d,"year":%d}`, buildingID, today.Month(), today.Year()), http.StatusCreated)
	runID := int(run["id"].(float64))
	items := run["items"].([]any)
	require.Len(t, items, 1)
	itemID := int(items[0].(map[string]any)["id"].(float64))
	// Explicit zero is a valid meter reading; missing and negative amounts are not.
	itemPath := fmt.Sprintf("/billing-runs/%d/items/%d/electricity", runID, itemID)
	request("PATCH", itemPath, `{"meter_number":"M1"}`, http.StatusBadRequest)
	request("PATCH", itemPath, `{"meter_number":"M1","electricity_amount":-1}`, http.StatusBadRequest)
	request("PATCH", itemPath, `{"meter_number":"M1","electricity_amount":0}`, http.StatusOK)
	request("POST", fmt.Sprintf("/billing-runs/%d/finalize", runID), `{}`, http.StatusOK)
	// Rent generation is idempotent, even when called repeatedly for the period.
	for range 2 {
		request("POST", "/payments/generate-monthly", fmt.Sprintf(`{"month":%d,"year":%d,"building_id":%d}`, today.Month(), today.Year(), buildingID), http.StatusOK)
	}
	payments := request("GET", "/payments", "", http.StatusOK)["payments"].([]any)
	require.Len(t, payments, 1)
	payment := payments[0].(map[string]any)
	paymentID := int(payment["id"].(float64))
	require.Equal(t, float64(10000), payment["amount_due"])
	for _, amount := range []int{2500, 7500} {
		result := request("POST", fmt.Sprintf("/payments/%d/transactions", paymentID), fmt.Sprintf(`{"amount":%d,"payment_method":"cash","payment_date":"%s"}`, amount, today.Format("2006-01-02")), http.StatusCreated)
		if amount == 2500 {
			require.Equal(t, "Partial", result["status"])
			require.Equal(t, float64(2500), result["amount_paid"])
		} else {
			require.Equal(t, "Paid", result["status"])
			require.Equal(t, float64(10000), result["amount_paid"])
		}
	}
	request("GET", fmt.Sprintf("/payments/%d/receipt", paymentID), "", http.StatusOK)
	summary := request("GET", "/dashboard/summary", "", http.StatusOK)
	require.Equal(t, float64(10000), summary["total_due"])
	require.Equal(t, float64(10000), summary["total_paid"])
	require.Equal(t, float64(0), summary["total_pending"])
	ledger := request("GET", "/reports/ledger", "", http.StatusOK)
	require.Equal(t, float64(10000), ledger["total_paid"])
}
