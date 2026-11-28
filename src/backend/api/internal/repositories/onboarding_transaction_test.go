package repositories

import (
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/ysnarafat/tenantly/internal/models"
)

func TestInvitedUserRollsBackWhenMembershipFails(t *testing.T) {
	db, mock := newSqlxMock(t)
	defer db.Close()
	orgID := 7
	user := &models.User{Username: "admin", Email: "admin@example.com", Role: "ORG_ADMIN", OrganizationID: &orgID, Active: true, Status: "active"}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT organization_id, email, role FROM user_invitations").WithArgs("token").WillReturnRows(sqlmock.NewRows([]string{"organization_id", "email", "role"}).AddRow(orgID, user.Email, user.Role))
	mock.ExpectQuery("INSERT INTO users").WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).AddRow(12, time.Now(), time.Now()))
	mock.ExpectExec("INSERT INTO user_organization_roles").WillReturnError(errors.New("membership unavailable"))
	mock.ExpectRollback()
	if err := NewUserRepository(db).CreateInvitedUser(user, "token"); err == nil {
		t.Fatal("expected membership failure")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestInvitedUserCommitsUserMembershipAndAcceptance(t *testing.T) {
	db, mock := newSqlxMock(t)
	defer db.Close()
	orgID := 7
	user := &models.User{Username: "admin", Email: "admin@example.com", Role: "ORG_ADMIN", OrganizationID: &orgID, Active: true, Status: "active"}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT organization_id, email, role FROM user_invitations").WithArgs("token").WillReturnRows(sqlmock.NewRows([]string{"organization_id", "email", "role"}).AddRow(orgID, user.Email, user.Role))
	mock.ExpectQuery("INSERT INTO users").WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).AddRow(12, time.Now(), time.Now()))
	mock.ExpectExec("INSERT INTO user_organization_roles").WithArgs(12, orgID, user.Role).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("UPDATE user_invitations SET accepted_at").WithArgs(12, "token").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := NewUserRepository(db).CreateInvitedUser(user, "token"); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOnboardingRejectsReusedKeyWithDifferentData(t *testing.T) {
	db, mock := newSqlxMock(t)
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO organization_onboarding_requests").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT request_hash, response FROM organization_onboarding_requests").WillReturnRows(sqlmock.NewRows([]string{"request_hash", "response"}).AddRow("original", []byte(`{}`)))
	mock.ExpectRollback()
	_, _, err := NewOperationsRepository(db).CreateOrganizationOnboarding(&models.CreateOrganizationOnboardingRequest{}, 1, "token", time.Now(), "key", "different")
	if !errors.Is(err, ErrOnboardingKeyConflict) {
		t.Fatalf("expected key conflict, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOnboardingReplaysCommittedResult(t *testing.T) {
	db, mock := newSqlxMock(t)
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO organization_onboarding_requests").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT request_hash, response FROM organization_onboarding_requests").WillReturnRows(sqlmock.NewRows([]string{"request_hash", "response"}).AddRow("hash", []byte(`{"organization":{"id":42},"invitation":{"id":9}}`)))
	mock.ExpectQuery("SELECT email_delivery_status, last_sent_at FROM user_invitations").WithArgs(9).WillReturnRows(sqlmock.NewRows([]string{"email_delivery_status", "last_sent_at"}).AddRow("failed", nil))
	mock.ExpectRollback()
	result, replay, err := NewOperationsRepository(db).CreateOrganizationOnboarding(&models.CreateOrganizationOnboardingRequest{}, 1, "token", time.Now(), "key", "hash")
	if err != nil || !replay || result.Organization.ID != 42 || result.Invitation.EmailDeliveryStatus != "failed" {
		t.Fatalf("unexpected replay: %#v, %v, %v", result, replay, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
