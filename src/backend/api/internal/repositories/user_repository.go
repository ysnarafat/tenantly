package repositories

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/ysnarafat/tenantly/internal/models"
)

type UserRepository struct {
	db *sqlx.DB
}

// CreateInvitedUser consumes the invitation and creates the user and membership atomically.
func (r *UserRepository) CreateInvitedUser(user *models.User, token string) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var orgID int
	var email, role string
	err = tx.QueryRow(`SELECT organization_id, email, role FROM user_invitations
		WHERE invitation_token = $1 AND accepted_at IS NULL AND expires_at > (NOW() AT TIME ZONE 'UTC') FOR UPDATE`, token).Scan(&orgID, &email, &role)
	if err == sql.ErrNoRows {
		return fmt.Errorf("invitation not found or already accepted or expired")
	}
	if err != nil {
		return err
	}
	if !strings.EqualFold(email, user.Email) || user.OrganizationID == nil || *user.OrganizationID != orgID || user.Role != role {
		return fmt.Errorf("invitation no longer matches registration")
	}
	err = tx.QueryRow(`INSERT INTO users (username, email, password_hash, role, active, first_name, last_name, organization_id, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id, created_at, updated_at`,
		user.Username, user.Email, user.PasswordHash, user.Role, user.Active, user.FirstName, user.LastName, user.OrganizationID, user.Status).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create invited user: %w", err)
	}
	if _, err = tx.Exec(`INSERT INTO user_organization_roles (user_id, organization_id, role) VALUES ($1,$2,$3)`, user.ID, orgID, role); err != nil {
		return fmt.Errorf("assign invited organization role: %w", err)
	}
	if _, err = tx.Exec(`UPDATE user_invitations SET accepted_at = NOW(), accepted_by_user_id = $1 WHERE invitation_token = $2`, user.ID, token); err != nil {
		return fmt.Errorf("accept invitation: %w", err)
	}
	return tx.Commit()
}

func NewUserRepository(db *sqlx.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Create(user *models.User) error {
	query := `
		INSERT INTO users (username, email, password_hash, role, active, first_name, last_name, organization_id, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at`

	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := tx.QueryRow(query, user.Username, user.Email, user.PasswordHash, user.Role, user.Active, user.FirstName, user.LastName, user.OrganizationID, user.Status).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt); err != nil {
		return err
	}
	if user.OrganizationID != nil && user.Role != "SUPER_ADMIN" {
		if _, err := tx.Exec(`INSERT INTO user_organization_roles(user_id,organization_id,role) VALUES($1,$2,$3)`, user.ID, *user.OrganizationID, user.Role); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetByID looks up a user by primary key regardless of active status — unlike
// GetAll/GetByOrganizationID, this is a direct lookup by an ID the caller
// already has, so it must still find deactivated users (e.g. to reactivate
// or delete them). Login enforces the active check explicitly instead.
func (r *UserRepository) GetByID(id int) (*models.User, error) {
	user := &models.User{}
	query := `
		SELECT id, username, email, password_hash, role, active, first_name, last_name, organization_id, status, created_at, updated_at
		FROM users WHERE id = $1`

	err := r.db.QueryRow(query, id).Scan(
		&user.ID, &user.Username, &user.Email, &user.PasswordHash,
		&user.Role, &user.Active, &user.FirstName, &user.LastName, &user.OrganizationID, &user.Status, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *UserRepository) GetByUsername(username string) (*models.User, error) {
	user := &models.User{}
	query := `
		SELECT id, username, email, password_hash, role, active, first_name, last_name, organization_id, status, created_at, updated_at
		FROM users WHERE username = $1`

	err := r.db.QueryRow(query, username).Scan(
		&user.ID, &user.Username, &user.Email, &user.PasswordHash,
		&user.Role, &user.Active, &user.FirstName, &user.LastName, &user.OrganizationID, &user.Status, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *UserRepository) GetByEmail(email string) (*models.User, error) {
	user := &models.User{}
	query := `
		SELECT id, username, email, password_hash, role, active, first_name, last_name, organization_id, status, created_at, updated_at
		FROM users WHERE email = $1`

	err := r.db.QueryRow(query, email).Scan(
		&user.ID, &user.Username, &user.Email, &user.PasswordHash,
		&user.Role, &user.Active, &user.FirstName, &user.LastName, &user.OrganizationID, &user.Status, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *UserRepository) GetAll(activeOnly bool) ([]*models.User, error) {
	query := `
		SELECT id, username, email, password_hash, role, active, first_name, last_name, organization_id, status, created_at, updated_at
		FROM users`
	if activeOnly {
		query += ` WHERE active = true`
	}
	query += ` ORDER BY created_at DESC`

	rows, err := r.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var users []*models.User
	for rows.Next() {
		user := &models.User{}
		err := rows.Scan(
			&user.ID, &user.Username, &user.Email, &user.PasswordHash,
			&user.Role, &user.Active, &user.FirstName, &user.LastName, &user.OrganizationID, &user.Status, &user.CreatedAt, &user.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, nil
}

func (r *UserRepository) Update(id int, updates map[string]interface{}) error {
	if len(updates) == 0 {
		return fmt.Errorf("no fields to update")
	}

	query := "UPDATE users SET updated_at = (NOW() AT TIME ZONE 'UTC')"
	args := []interface{}{}
	argIndex := 1

	for field, value := range updates {
		if field == "updated_at" {
			continue
		}
		query += fmt.Sprintf(", %s = $%d", field, argIndex)
		args = append(args, value)
		argIndex++
	}

	query += fmt.Sprintf(" WHERE id = $%d", argIndex)
	args = append(args, id)

	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(query, args...); err != nil {
		return err
	}
	// Role edits for the primary organization must update the membership that
	// authorizes requests, atomically with the user record.
	if role, ok := updates["role"].(string); ok {
		if _, err := tx.Exec(`UPDATE user_organization_roles SET role=$1, updated_at=(NOW() AT TIME ZONE 'UTC')
    WHERE user_id=$2 AND organization_id=(SELECT organization_id FROM users WHERE id=$2)`, role, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *UserRepository) Delete(id int) error {
	query := "UPDATE users SET active = false, updated_at = NOW() WHERE id = $1"
	_, err := r.db.Exec(query, id)
	return err
}

func (r *UserRepository) GetByOrganizationID(orgID int, activeOnly bool) ([]*models.User, error) {
	query := `
		SELECT id, username, email, password_hash, role, active, first_name, last_name, organization_id, status, created_at, updated_at
		FROM users WHERE organization_id = $1`
	if activeOnly {
		query += ` AND active = true`
	}
	query += ` ORDER BY created_at DESC`

	rows, err := r.db.Query(query, orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var users []*models.User
	for rows.Next() {
		user := &models.User{}
		err := rows.Scan(
			&user.ID, &user.Username, &user.Email, &user.PasswordHash,
			&user.Role, &user.Active, &user.FirstName, &user.LastName, &user.OrganizationID, &user.Status, &user.CreatedAt, &user.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, nil
}

// Password reset token methods
func (r *UserRepository) CreateResetToken(token *models.ResetPasswordToken) error {
	query := `
		INSERT INTO password_reset_tokens (user_id, token, expires_at, used)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`

	return r.db.QueryRow(query, token.UserID, token.Token, token.ExpiresAt.UTC(), token.Used).
		Scan(&token.ID, &token.CreatedAt)
}

func (r *UserRepository) GetResetToken(token string) (*models.ResetPasswordToken, error) {
	resetToken := &models.ResetPasswordToken{}
	query := `
		SELECT id, user_id, token, expires_at, used, created_at
		FROM password_reset_tokens 
		WHERE token = $1 AND used = false AND expires_at > (NOW() AT TIME ZONE 'UTC')`

	err := r.db.QueryRow(query, token).Scan(
		&resetToken.ID, &resetToken.UserID, &resetToken.Token,
		&resetToken.ExpiresAt, &resetToken.Used, &resetToken.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return resetToken, nil
}

func (r *UserRepository) MarkResetTokenUsed(tokenID int) error {
	query := "UPDATE password_reset_tokens SET used = true WHERE id = $1"
	_, err := r.db.Exec(query, tokenID)
	return err
}

func (r *UserRepository) CleanupExpiredTokens() error {
	query := "DELETE FROM password_reset_tokens WHERE expires_at < (NOW() AT TIME ZONE 'UTC') OR used = true"
	_, err := r.db.Exec(query)
	return err
}

// CompletePasswordReset serializes redemptions and rolls back consumption if the password update fails.
func (r *UserRepository) CompletePasswordReset(token, passwordHash string) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var userID int
	err = tx.QueryRow(`UPDATE password_reset_tokens SET used = true
  WHERE token = $1 AND used = false AND expires_at > (NOW() AT TIME ZONE 'UTC')
  RETURNING user_id`, token).Scan(&userID)
	if err != nil {
		return err
	}
	result, err := tx.Exec(`UPDATE users SET password_hash = $1, updated_at = (NOW() AT TIME ZONE 'UTC')
  WHERE id = $2 AND active = true`, passwordHash, userID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("user account is unavailable")
	}
	return tx.Commit()
}
