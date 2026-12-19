package services

import (
	"database/sql"
	"errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/ysnarafat/tenantly/internal/models"
	"golang.org/x/crypto/bcrypt"
	"testing"
	"time"
)

type resetDeliverySpy struct {
	recipient, token string
	err              error
}

func (s *resetDeliverySpy) SendPasswordReset(email, token string) error {
	s.recipient = email
	s.token = token
	return s.err
}

func TestPasswordRecoveryDelivery(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		user                    *models.User
		lookupErr, errorSending error
	}{
		{name: "active account receives stored token", user: &models.User{ID: 7, Email: "user@example.com", Active: true}},
		{name: "delivery failure stays neutral", user: &models.User{ID: 7, Email: "user@example.com", Active: true}, errorSending: errors.New("SMTP unavailable")},
		{name: "unknown account stays neutral", lookupErr: sql.ErrNoRows},
		{name: "inactive account receives no email", user: &models.User{ID: 7, Email: "user@example.com", Active: false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := new(MockUserRepository)
			delivery := &resetDeliverySpy{err: tc.errorSending}
			service := NewUserService(repo, nil, "secret", time.Hour)
			service.SetPasswordResetSender(delivery)
			repo.On("GetByEmail", "user@example.com").Return(tc.user, tc.lookupErr)
			stored := ""
			if tc.user != nil && tc.user.Active {
				repo.On("CreateResetToken", mock.Anything).Run(func(args mock.Arguments) {
					token := args.Get(0).(*models.ResetPasswordToken)
					stored = token.Token
					assert.Len(t, token.Token, 43)
					assert.WithinDuration(t, time.Now().Add(time.Hour), token.ExpiresAt, time.Second)
				}).Return(nil)
			}
			assert.NoError(t, service.ResetPassword("user@example.com"))
			assert.Equal(t, stored, delivery.token)
			if stored != "" {
				assert.Equal(t, "user@example.com", delivery.recipient)
			}
			repo.AssertExpectations(t)
		})
	}
}

func TestPasswordRecoveryConfirmationUsesAtomicRedemption(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "concurrent redemption failure"}[fail], func(t *testing.T) {
			repo := new(MockUserRepository)
			service := NewUserService(repo, nil, "secret", time.Hour)
			repo.On("GetResetToken", "token").Return(&models.ResetPasswordToken{UserID: 7}, nil)
			repo.On("GetByID", 7).Return(&models.User{ID: 7, Active: true}, nil)
			var expected error
			if fail {
				expected = sql.ErrNoRows
			}
			repo.On("CompletePasswordReset", "token", mock.MatchedBy(func(hash string) bool {
				return bcrypt.CompareHashAndPassword([]byte(hash), []byte("ValidPass123!")) == nil
			})).Return(expected)
			err := service.ConfirmPasswordReset("token", "ValidPass123!")
			if fail {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			repo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
			repo.AssertExpectations(t)
		})
	}
}

func TestResetEmailLinkSafety(t *testing.T) {
	sender := NewSMTPInvitationEmailSender("", 0, "", "", "", "https://app.example.com/base/?old=secret#fragment")
	link, err := sender.applicationURL("/reset-password", "token+/ with spaces")
	assert.NoError(t, err)
	assert.Equal(t, "https://app.example.com/base/reset-password?token=token%2B%2F+with+spaces", link)
	assert.Error(t, sender.SendPasswordReset("user@example.com", ""))
	assert.Error(t, sender.SendPasswordReset("user@example.com", "token")) // Missing SMTP configuration.
	sender.appURL = "javascript:alert(1)"
	assert.Error(t, sender.SendPasswordReset("user@example.com", "token"))
}
