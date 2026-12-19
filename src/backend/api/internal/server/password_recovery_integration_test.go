package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/config"
	"github.com/ysnarafat/tenantly/internal/testutil"
	"golang.org/x/crypto/bcrypt"
)

type resetMailbox struct {
	email, token string
	deliveries   int
}

func (m *resetMailbox) SendPasswordReset(email, token string) error {
	m.email = email
	m.token = token
	m.deliveries++
	return nil
}

func TestPasswordRecoveryThroughAPI(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	userID := testutil.CreateTestUser(t, db)
	oldHash, err := bcrypt.GenerateFromPassword([]byte("OldPass123!"), bcrypt.MinCost)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE users SET username='recover-user',email='recover@example.com',password_hash=$1 WHERE id=$2", string(oldHash), userID)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE users SET organization_id=1 WHERE id=$1", userID)
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO user_organization_roles(user_id,organization_id,role) VALUES($1,1,'Admin')", userID)
	require.NoError(t, err)
	mailbox := &resetMailbox{}
	server := newWithPasswordResetSender(&config.Config{JWTSecret: "recovery-test-key", JWTExpiration: time.Hour}, db, mailbox)
	request := func(path, body, ip string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1"+path, strings.NewReader(body))
		req.RemoteAddr = ip + ":1234"
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		server.router.ServeHTTP(response, req)
		require.Equal(t, status, response.Code, response.Body.String())
		return response
	}
	neutral := request("/auth/reset-password", `{"email":"unknown@example.com"}`, "192.0.2.10", http.StatusOK).Body.String()
	known := request("/auth/reset-password", `{"email":"recover@example.com"}`, "192.0.2.11", http.StatusOK).Body.String()
	require.Equal(t, neutral, known)
	require.Equal(t, 1, mailbox.deliveries)
	require.Equal(t, "recover@example.com", mailbox.email)
	require.NotEmpty(t, mailbox.token)
	require.NotContains(t, known, mailbox.token)
	var stored string
	require.NoError(t, db.Get(&stored, "SELECT token FROM password_reset_tokens WHERE user_id=$1", userID))
	require.Equal(t, mailbox.token, stored)
	request("/auth/confirm-reset-password", fmt.Sprintf(`{"token":%q,"new_password":"weak"}`, mailbox.token), "192.0.2.11", http.StatusBadRequest)
	body := fmt.Sprintf(`{"token":%q,"new_password":"NewPass123!"}`, mailbox.token)
	request("/auth/confirm-reset-password", body, "192.0.2.11", http.StatusOK)
	request("/auth/confirm-reset-password", body, "192.0.2.11", http.StatusBadRequest)
	request("/auth/login", `{"username":"recover-user","password":"OldPass123!"}`, "192.0.2.11", http.StatusUnauthorized)
	login := request("/auth/login", `{"username":"recover-user","password":"NewPass123!"}`, "192.0.2.11", http.StatusOK)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(login.Body.Bytes(), &payload))
	require.NotEmpty(t, payload["token"])
	// The limiter is shared by request and confirm endpoints and does not leak account existence.
	for range 5 {
		request("/auth/reset-password", `{"email":"unknown@example.com"}`, "192.0.2.12", http.StatusOK)
	}
	request("/auth/confirm-reset-password", `{"token":"invalid","new_password":"ValidPass123!"}`, "192.0.2.12", http.StatusTooManyRequests)
	require.Equal(t, 1, mailbox.deliveries)
}
