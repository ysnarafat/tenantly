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
