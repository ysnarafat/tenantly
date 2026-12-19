package services

import (
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/models"
	"github.com/ysnarafat/tenantly/internal/repositories"
	"github.com/ysnarafat/tenantly/internal/testutil"
	"golang.org/x/crypto/bcrypt"
	"testing"
	"time"
)

func TestOrganizationContextAndRoleSurviveSessionRefresh(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	userID := testutil.CreateTestUser(t, db)
	primary := testutil.CreateTestOrganization(t, db)
	selected := testutil.CreateTestOrganization(t, db)
	hash, err := bcrypt.GenerateFromPassword([]byte("SessionPass123!"), bcrypt.MinCost)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE users SET username='session-user',organization_id=$1,password_hash=$2 WHERE id=$3", primary, string(hash), userID)
	require.NoError(t, err)
	users := repositories.NewUserRepository(db)
	memberships := repositories.NewUserOrganizationRoleRepository(db)
	require.NoError(t, memberships.Upsert(userID, primary, "Admin"))
	require.NoError(t, memberships.Upsert(userID, selected, "PropertyManager"))
	service := NewUserServiceWithOrganization(users, nil, nil, memberships, "session-secret", time.Hour)
	login, err := service.Login(&models.LoginRequest{Username: "session-user", Password: "SessionPass123!"}, "127.0.0.1", "test")
	require.NoError(t, err)
	require.Equal(t, primary, login.DefaultOrganizationID)
	require.Equal(t, primary, *login.User.OrganizationID)
	require.Equal(t, "Admin", login.User.Role)
	switched, err := service.SetOrganization(userID, &models.SetOrganizationRequest{OrganizationID: selected})
	require.NoError(t, err)
	refreshed, err := service.RefreshToken(switched.RefreshToken)
	require.NoError(t, err)
	require.Equal(t, selected, *refreshed.User.OrganizationID)
	require.Equal(t, "PropertyManager", refreshed.User.Role)
	token, err := jwt.Parse(refreshed.Token, func(*jwt.Token) (any, error) { return []byte("session-secret"), nil })
	require.NoError(t, err)
	claims := token.Claims.(jwt.MapClaims)
	require.Equal(t, float64(selected), claims["organization_id"])
	require.Equal(t, "PropertyManager", claims["role"])
	require.NoError(t, memberships.Upsert(userID, selected, "Accountant"))
	refreshed, err = service.RefreshToken(refreshed.RefreshToken)
	require.NoError(t, err)
	require.Equal(t, "Accountant", refreshed.User.Role)
	require.NoError(t, memberships.Delete(userID, selected))
	_, err = service.RefreshToken(refreshed.RefreshToken)
	require.Error(t, err)
	// Updating the primary role keeps users and membership authorization in sync;
	// callers' updated_at values must not cause duplicate column assignments.
	require.NoError(t, users.Update(userID, map[string]any{"role": "Accountant", "updated_at": time.Now()}))
	membership, err := memberships.GetByUserAndOrg(userID, primary)
	require.NoError(t, err)
	require.Equal(t, "Accountant", membership.Role)
	// A failing membership update must roll back the user change, too.
	require.Error(t, users.Update(userID, map[string]any{"role": "invalid-role"}))
	user, err := users.GetByID(userID)
	require.NoError(t, err)
	require.Equal(t, "Accountant", user.Role)
	login, err = service.Login(&models.LoginRequest{Username: "session-user", Password: "SessionPass123!"}, "127.0.0.1", "test")
	require.NoError(t, err)
	require.Equal(t, "Accountant", login.User.Role)
}
