package repositories

import (
	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/models"
	"github.com/ysnarafat/tenantly/internal/testutil"
	"sync"
	"testing"
	"time"
)

func TestPasswordResetAtomicRedemption(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	repo := NewUserRepository(db)
	userID := testutil.CreateTestUser(t, db)
	token := &models.ResetPasswordToken{UserID: userID, Token: "one-time-secret", ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, repo.CreateResetToken(token))
	// Two requests with the same valid token may race; exactly one may commit.
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, hash := range []string{"hash-a", "hash-b"} {
		wg.Add(1)
		go func(hash string) { defer wg.Done(); results <- repo.CompletePasswordReset(token.Token, hash) }(hash)
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	require.Equal(t, 1, success)
	var stored string
	require.NoError(t, db.Get(&stored, "SELECT password_hash FROM users WHERE id=$1", userID))
	require.Contains(t, []string{"hash-a", "hash-b"}, stored)
	require.Error(t, repo.CompletePasswordReset(token.Token, "reused"))
	for _, tc := range []struct {
		name    string
		expires time.Time
		active  bool
	}{
		{"expired", time.Now().Add(-time.Hour), true}, {"inactive", time.Now().Add(time.Hour), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := db.Exec("UPDATE users SET active=$1 WHERE id=$2", tc.active, userID)
			require.NoError(t, err)
			reset := &models.ResetPasswordToken{UserID: userID, Token: tc.name, ExpiresAt: tc.expires}
			require.NoError(t, repo.CreateResetToken(reset))
			require.Error(t, repo.CompletePasswordReset(reset.Token, "should-not-change"))
			var used bool
			require.NoError(t, db.Get(&used, "SELECT used FROM password_reset_tokens WHERE id=$1", reset.ID))
			require.False(t, used)
			var current string
			require.NoError(t, db.Get(&current, "SELECT password_hash FROM users WHERE id=$1", userID))
			require.Equal(t, stored, current)
		})
	}
}

func TestPasswordResetCleanupUsesUTC(t *testing.T) {
	db, cleanup := testutil.SetupTestDB(t)
	defer cleanup()
	// Changing the PostgreSQL session timezone must not delete an unexpired UTC token.
	db.SetMaxOpenConns(1)
	_, err := db.Exec("SET TIME ZONE 'Asia/Dhaka'")
	require.NoError(t, err)
	repo := NewUserRepository(db)
	userID := testutil.CreateTestUser(t, db)
	for _, token := range []*models.ResetPasswordToken{
		{UserID: userID, Token: "valid", ExpiresAt: time.Now().Add(time.Hour)},
		{UserID: userID, Token: "expired", ExpiresAt: time.Now().Add(-time.Hour)},
		{UserID: userID, Token: "used", ExpiresAt: time.Now().Add(time.Hour), Used: true},
	} {
		require.NoError(t, repo.CreateResetToken(token))
	}
	require.NoError(t, repo.CleanupExpiredTokens())
	var tokens []string
	require.NoError(t, db.Select(&tokens, "SELECT token FROM password_reset_tokens WHERE user_id=$1", userID))
	require.Equal(t, []string{"valid"}, tokens)
}
