package services

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
	"golang.org/x/crypto/bcrypt"
)

var ErrOperationsPortalRequired = errors.New("platform administrators must use the Operations Portal")

type UserService struct {
	userRepo            interfaces.UserRepositoryInterface
	auditService        interfaces.AuditServiceInterface
	organizationService *OrganizationService
	userOrgRoleRepo     interfaces.UserOrganizationRoleRepositoryInterface
	passwordResetSender PasswordResetEmailSender
	jwtSecret           string
	jwtExpiration       time.Duration
}

func NewUserService(userRepo interfaces.UserRepositoryInterface, auditService interfaces.AuditServiceInterface, jwtSecret string, jwtExpiration time.Duration) *UserService {
	return &UserService{
		userRepo:      userRepo,
		auditService:  auditService,
		jwtSecret:     jwtSecret,
		jwtExpiration: jwtExpiration,
	}
}

func NewUserServiceWithOrganization(userRepo interfaces.UserRepositoryInterface, auditService interfaces.AuditServiceInterface, organizationService *OrganizationService, userOrgRoleRepo interfaces.UserOrganizationRoleRepositoryInterface, jwtSecret string, jwtExpiration time.Duration) *UserService {
	return &UserService{
		userRepo:            userRepo,
		auditService:        auditService,
		organizationService: organizationService,
		userOrgRoleRepo:     userOrgRoleRepo,
		jwtSecret:           jwtSecret,
		jwtExpiration:       jwtExpiration,
	}
}

// SetPasswordResetSender configures account recovery delivery at startup.
func (s *UserService) SetPasswordResetSender(sender PasswordResetEmailSender) {
	s.passwordResetSender = sender
}

// Password validation constants
const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
)

// ValidatePassword checks if password meets security requirements
func (s *UserService) ValidatePassword(password string) error {
	if len(password) < MinPasswordLength {
		return fmt.Errorf("password must be at least %d characters long", MinPasswordLength)
	}

	if len(password) > MaxPasswordLength {
		return fmt.Errorf("password must be no more than %d characters long", MaxPasswordLength)
	}

	// Check for at least one uppercase letter
	hasUpper := regexp.MustCompile(`[A-Z]`).MatchString(password)
	if !hasUpper {
		return fmt.Errorf("password must contain at least one uppercase letter")
	}

	// Check for at least one lowercase letter
	hasLower := regexp.MustCompile(`[a-z]`).MatchString(password)
	if !hasLower {
		return fmt.Errorf("password must contain at least one lowercase letter")
	}

	// Check for at least one digit
	hasDigit := regexp.MustCompile(`[0-9]`).MatchString(password)
	if !hasDigit {
		return fmt.Errorf("password must contain at least one digit")
	}

	// Check for at least one special character
	hasSpecial := regexp.MustCompile(`[!@#$%^&*()_+\-=\[\]{};':"\\|,.<>\/?]`).MatchString(password)
	if !hasSpecial {
		return fmt.Errorf("password must contain at least one special character")
	}

	return nil
}

// ValidateUserInput validates user input data
func (s *UserService) ValidateUserInput(req *models.CreateUserRequest) error {
	// Validate username
	if len(strings.TrimSpace(req.Username)) < 3 {
		return fmt.Errorf("username must be at least 3 characters long")
	}
	if len(req.Username) > 50 {
		return fmt.Errorf("username must be no more than 50 characters long")
	}

	// Check for valid username characters (alphanumeric and underscore only)
	validUsername := regexp.MustCompile(`^[a-zA-Z0-9_]+$`)
	if !validUsername.MatchString(req.Username) {
		return fmt.Errorf("username can only contain letters, numbers, and underscores")
	}

	// Validate email format (additional validation beyond binding)
	emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	if !emailRegex.MatchString(req.Email) {
		return fmt.Errorf("invalid email format")
	}

	// Validate role
	validRoles := map[string]bool{
		"SUPER_ADMIN":     true,
		"ORG_ADMIN":       true,
		"Admin":           true,
		"PropertyManager": true,
		"Accountant":      true,
	}
	if !validRoles[req.Role] {
		return fmt.Errorf("invalid role: must be SUPER_ADMIN, ORG_ADMIN, Admin, PropertyManager, or Accountant")
	}

	return nil
}

func (s *UserService) CreateUser(req *models.CreateUserRequest) (*models.User, error) {
	// Validate input data
	if err := s.ValidateUserInput(req); err != nil {
		return nil, fmt.Errorf("input validation failed: %w", err)
	}

	// Validate password strength
	if err := s.ValidatePassword(req.Password); err != nil {
		return nil, fmt.Errorf("password validation failed: %w", err)
	}

	// Normalize input
	username := strings.TrimSpace(req.Username)
	email := strings.ToLower(strings.TrimSpace(req.Email))

	// Check if username already exists
	existingUser, _ := s.userRepo.GetByUsername(username)
	if existingUser != nil {
		return nil, fmt.Errorf("username '%s' already exists", username)
	}

	// Check if email already exists
	existingUserByEmail, _ := s.userRepo.GetByEmail(email)
	if existingUserByEmail != nil {
		return nil, fmt.Errorf("email '%s' already exists", email)
	}

	// Hash password with higher cost for better security
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	user := &models.User{
		Username:       username,
		Email:          email,
		PasswordHash:   string(hashedPassword),
		Role:           req.Role,
		Active:         true,
		FirstName:      req.FirstName,
		LastName:       req.LastName,
		OrganizationID: req.OrganizationID,
		Status:         "active",
	}

	if err := s.userRepo.Create(user); err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	// Log user creation
	if s.auditService != nil {
		_ = s.auditService.LogSystemAction(
			models.AuditActionCreate,
			models.TableUsers,
			&user.ID,
			nil,
			map[string]interface{}{
				"username": user.Username,
				"email":    user.Email,
				"role":     user.Role,
			},
		)
	}

	return user, nil
}

func (s *UserService) Login(req *models.LoginRequest, clientIP, userAgent string) (*models.LoginResponse, error) {
	return s.login(req, clientIP, userAgent, "customer")
}

func (s *UserService) LoginOperations(req *models.LoginRequest, clientIP, userAgent string) (*models.LoginResponse, error) {
	return s.login(req, clientIP, userAgent, "operations")
}

func (s *UserService) login(req *models.LoginRequest, clientIP, userAgent, audience string) (*models.LoginResponse, error) {
	// Normalize username
	username := strings.TrimSpace(req.Username)

	user, err := s.userRepo.GetByUsername(username)
	if err != nil {
		return nil, fmt.Errorf("invalid credentials")
	}

	// Check if user is active
	if !user.Active {
		// Log failed login attempt for inactive user
		if s.auditService != nil {
			_ = s.auditService.LogUserAction(
				user.ID,
				models.AuditActionLogin,
				models.TableUsers,
				&user.ID,
				nil,
				map[string]interface{}{
					"username":   username,
					"success":    false,
					"reason":     "user_inactive",
					"ip_address": clientIP,
					"user_agent": userAgent,
				},
			)
		}
		return nil, fmt.Errorf("account is deactivated")
	}

	// Check password
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		// Log failed login attempt
		if s.auditService != nil {
			_ = s.auditService.LogUserAction(
				user.ID,
				models.AuditActionLogin,
				models.TableUsers,
				&user.ID,
				nil,
				map[string]interface{}{
					"username":   username,
					"success":    false,
					"reason":     "invalid_password",
					"ip_address": clientIP,
					"user_agent": userAgent,
				},
			)
		}
		return nil, fmt.Errorf("invalid credentials")
	}

	if audience == "customer" && user.Role == "SUPER_ADMIN" {
		if s.auditService != nil {
			_ = s.auditService.LogUserAction(
				user.ID,
				models.AuditActionLogin,
				models.TableUsers,
				&user.ID,
				nil,
				map[string]interface{}{
					"username":   username,
					"success":    false,
					"reason":     "operations_portal_required",
					"ip_address": clientIP,
					"user_agent": userAgent,
				},
			)
		}
		return nil, ErrOperationsPortalRequired
	}
	if audience == "operations" && user.Role != "SUPER_ADMIN" {
		return nil, fmt.Errorf("invalid credentials")
	}

	// Generate a token scoped to the app that authenticated the user.
	token, refreshToken, err := s.generateTokensForAudience(user, audience)
	if err != nil {
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}

	// Log successful login
	if s.auditService != nil {
		_ = s.auditService.LogUserAction(
			user.ID,
			models.AuditActionLogin,
			models.TableUsers,
			&user.ID,
			nil,
			map[string]interface{}{
				"username":   username,
				"success":    true,
				"audience":   audience,
				"ip_address": clientIP,
				"user_agent": userAgent,
			},
		)
	}

	// Load all organizations this user belongs to
	var userOrgs []models.UserOrganizationRole
	defaultOrgID := 0
	if audience == "customer" && s.userOrgRoleRepo != nil {
		userOrgs, err = s.userOrgRoleRepo.GetByUserID(user.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to load organization memberships")
		}
		if len(userOrgs) == 0 {
			return nil, fmt.Errorf("no active organization membership")
		}
		selected := userOrgs[0]
		for _, membership := range userOrgs {
			if user.OrganizationID != nil && membership.OrganizationID == *user.OrganizationID {
				selected = membership
				break
			}
		}
		defaultOrgID = selected.OrganizationID
		scopedUser := *user
		scopedUser.OrganizationID = &defaultOrgID
		scopedUser.Role = selected.Role
		user = &scopedUser
		token, refreshToken, err = s.generateTokensForOrg(user, defaultOrgID, selected.Role)
		if err != nil {
			return nil, err
		}
	}
	// Fallback: use the user's organization_id field if no junction entries
	if audience == "customer" && defaultOrgID == 0 && user.OrganizationID != nil {
		defaultOrgID = *user.OrganizationID
	}

	return &models.LoginResponse{
		Token:                 token,
		RefreshToken:          refreshToken,
		User:                  *user,
		Organizations:         userOrgs,
		DefaultOrganizationID: defaultOrgID,
		ExpiresAt:             time.Now().Add(s.jwtExpiration),
	}, nil
}

// SetOrganization switches the user's active organization context and returns a new token
func (s *UserService) SetOrganization(userID int, req *models.SetOrganizationRequest) (*models.SetOrganizationResponse, error) {
	if s.userOrgRoleRepo == nil {
		return nil, fmt.Errorf("multi-organization support is not configured")
	}

	orgRole, err := s.userOrgRoleRepo.GetByUserAndOrg(userID, req.OrganizationID)
	if err != nil {
		return nil, fmt.Errorf("access denied: %w", err)
	}

	user, err := s.userRepo.GetByID(userID)
	if err != nil || user == nil || !user.Active {
		return nil, fmt.Errorf("user account is unavailable")
	}

	token, refreshToken, err := s.generateTokensForOrg(user, orgRole.OrganizationID, orgRole.Role)
	if err != nil {
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}

	return &models.SetOrganizationResponse{
		Token:        token,
		RefreshToken: refreshToken,
		Organization: *orgRole,
		ExpiresAt:    time.Now().Add(s.jwtExpiration),
	}, nil
}

func (s *UserService) GetUserByID(id int) (*models.User, error) {
	return s.userRepo.GetByID(id)
}

func (s *UserService) GetAllUsers(activeOnly bool) ([]*models.User, error) {
	return s.userRepo.GetAll(activeOnly)
}

// GetUsersByOrganization retrieves all users in a specific organization
func (s *UserService) GetUsersByOrganization(orgID int, activeOnly bool) ([]*models.User, error) {
	if orgID <= 0 {
		return nil, fmt.Errorf("invalid organization ID")
	}
	return s.userRepo.GetByOrganizationID(orgID, activeOnly)
}

// GetUserByIDInOrganization retrieves a user by ID if they belong to the specified organization
func (s *UserService) GetUserByIDInOrganization(userID int, orgID int) (*models.User, error) {
	if orgID <= 0 {
		return nil, fmt.Errorf("invalid organization ID")
	}

	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return nil, err
	}

	// Verify user belongs to the organization
	if user.OrganizationID == nil || *user.OrganizationID != orgID {
		return nil, fmt.Errorf("user does not belong to this organization")
	}

	return user, nil
}

func (s *UserService) UpdateUser(id int, req *models.UpdateUserRequest) error {
	// Check if user exists
	existingUser, err := s.userRepo.GetByID(id)
	if err != nil {
		return fmt.Errorf("user not found")
	}

	updates := make(map[string]interface{})
	oldValues := make(map[string]interface{})

	// Validate and prepare username update
	if req.Username != "" {
		username := strings.TrimSpace(req.Username)

		// Validate username format
		if len(username) < 3 || len(username) > 50 {
			return fmt.Errorf("username must be between 3 and 50 characters")
		}

		validUsername := regexp.MustCompile(`^[a-zA-Z0-9_]+$`)
		if !validUsername.MatchString(username) {
			return fmt.Errorf("username can only contain letters, numbers, and underscores")
		}

		// Check if username is already taken by another user
		if username != existingUser.Username {
			existingUserByUsername, _ := s.userRepo.GetByUsername(username)
			if existingUserByUsername != nil && existingUserByUsername.ID != id {
				return fmt.Errorf("username '%s' already exists", username)
			}
			oldValues["username"] = existingUser.Username
			updates["username"] = username
		}
	}

	// Validate and prepare email update
	if req.Email != "" {
		email := strings.ToLower(strings.TrimSpace(req.Email))

		// Validate email format
		emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
		if !emailRegex.MatchString(email) {
			return fmt.Errorf("invalid email format")
		}

		// Check if email is already taken by another user
		if email != existingUser.Email {
			existingUserByEmail, _ := s.userRepo.GetByEmail(email)
			if existingUserByEmail != nil && existingUserByEmail.ID != id {
				return fmt.Errorf("email '%s' already exists", email)
			}
			oldValues["email"] = existingUser.Email
			updates["email"] = email
		}
	}

	// Validate and prepare role update
	if req.Role != "" {
		validRoles := map[string]bool{
			"Admin":           true,
			"PropertyManager": true,
			"Accountant":      true,
		}
		if !validRoles[req.Role] {
			return fmt.Errorf("invalid role: must be Admin, PropertyManager, or Accountant")
		}

		if req.Role != existingUser.Role {
			oldValues["role"] = existingUser.Role
			updates["role"] = req.Role
		}
	}

	// Prepare active status update
	if req.Active != nil {
		if *req.Active != existingUser.Active {
			oldValues["active"] = existingUser.Active
			updates["active"] = *req.Active
		}
	}

	// If no changes, return success
	if len(updates) == 0 {
		return nil
	}

	// Perform update
	if err := s.userRepo.Update(id, updates); err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}

	// Log user update
	if s.auditService != nil {
		_ = s.auditService.LogSystemAction(
			models.AuditActionUpdate,
			models.TableUsers,
			&id,
			oldValues,
			updates,
		)
	}

	return nil
}

// UpdateUserInOrganization updates a user only if they belong to orgID, preventing
// cross-organization mutation (IDOR) by non-SUPER_ADMIN callers.
func (s *UserService) UpdateUserInOrganization(id int, req *models.UpdateUserRequest, orgID int) error {
	if _, err := s.GetUserByIDInOrganization(id, orgID); err != nil {
		return fmt.Errorf("user not found")
	}
	return s.UpdateUser(id, req)
}

// DeleteUserInOrganization deletes a user only if they belong to orgID, preventing
// cross-organization mutation (IDOR) by non-SUPER_ADMIN callers.
func (s *UserService) DeleteUserInOrganization(id int, orgID int) error {
	if _, err := s.GetUserByIDInOrganization(id, orgID); err != nil {
		return fmt.Errorf("user not found")
	}
	return s.DeleteUser(id)
}

// AdminResetPassword lets an admin set a new password for another user
// directly — unlike ChangePassword, it has no current-password check; the
// caller's admin role (verified by the handler before this is reached) is
// the authorization, covering cases like the user forgetting their password
// with no working self-service email reset.
func (s *UserService) AdminResetPassword(id int, newPassword string) error {
	user, err := s.userRepo.GetByID(id)
	if err != nil {
		return fmt.Errorf("user not found")
	}

	if err := s.ValidatePassword(newPassword); err != nil {
		return fmt.Errorf("new password validation failed: %w", err)
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), 12)
	if err != nil {
		return fmt.Errorf("failed to hash new password: %w", err)
	}

	updates := map[string]interface{}{
		"password_hash": string(hashedPassword),
		"updated_at":    time.Now(),
	}
	if err := s.userRepo.Update(id, updates); err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}

	if s.auditService != nil {
		_ = s.auditService.LogUserAction(
			id,
			"ADMIN_PASSWORD_RESET",
			models.TableUsers,
			&id,
			nil,
			map[string]interface{}{
				"username": user.Username,
			},
		)
	}

	return nil
}

// AdminResetPasswordInOrganization resets a user's password only if they
// belong to orgID, preventing cross-organization mutation (IDOR) by
// non-SUPER_ADMIN callers — mirrors UpdateUserInOrganization.
func (s *UserService) AdminResetPasswordInOrganization(id int, newPassword string, orgID int) error {
	if _, err := s.GetUserByIDInOrganization(id, orgID); err != nil {
		return fmt.Errorf("user not found")
	}
	return s.AdminResetPassword(id, newPassword)
}

func (s *UserService) DeleteUser(id int) error {
	// Check if user exists
	existingUser, err := s.userRepo.GetByID(id)
	if err != nil {
		return fmt.Errorf("user not found")
	}

	// Perform soft delete
	if err := s.userRepo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}

	// Log user deletion
	if s.auditService != nil {
		_ = s.auditService.LogSystemAction(
			models.AuditActionDelete,
			models.TableUsers,
			&id,
			map[string]interface{}{
				"username": existingUser.Username,
				"email":    existingUser.Email,
				"role":     existingUser.Role,
			},
			map[string]interface{}{
				"active": false,
			},
		)
	}

	return nil
}

// generateTokens creates both access and refresh tokens
func (s *UserService) generateTokens(user *models.User) (string, string, error) {
	return s.generateTokensForAudience(user, "customer")
}

func (s *UserService) generateTokensForAudience(user *models.User, audience string) (string, string, error) {
	// Generate access token
	accessClaims := jwt.MapClaims{
		"user_id":  user.ID,
		"username": user.Username,
		"role":     user.Role,
		"aud":      audience,
		"type":     "access",
		"iat":      time.Now().Unix(),
		"exp":      time.Now().Add(s.jwtExpiration).Unix(),
	}

	// Include organization_id if user belongs to an organization
	if user.OrganizationID != nil {
		accessClaims["organization_id"] = *user.OrganizationID
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessTokenString, err := accessToken.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return "", "", fmt.Errorf("failed to sign access token: %w", err)
	}

	// Generate refresh token (longer expiration)
	refreshClaims := jwt.MapClaims{
		"user_id":  user.ID,
		"username": user.Username,
		"aud":      audience,
		"type":     "refresh",
		"iat":      time.Now().Unix(),
		"exp":      time.Now().Add(7 * 24 * time.Hour).Unix(), // 7 days
	}

	if user.OrganizationID != nil {
		refreshClaims["organization_id"] = *user.OrganizationID
	}
	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshTokenString, err := refreshToken.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return "", "", fmt.Errorf("failed to sign refresh token: %w", err)
	}

	return accessTokenString, refreshTokenString, nil
}

// generateTokensForOrg creates tokens with an explicit organization_id and role override
func (s *UserService) generateTokensForOrg(user *models.User, orgID int, role string) (string, string, error) {
	accessClaims := jwt.MapClaims{
		"user_id":         user.ID,
		"username":        user.Username,
		"role":            role,
		"organization_id": orgID,
		"aud":             "customer",
		"type":            "access",
		"iat":             time.Now().Unix(),
		"exp":             time.Now().Add(s.jwtExpiration).Unix(),
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessTokenString, err := accessToken.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return "", "", fmt.Errorf("failed to sign access token: %w", err)
	}

	refreshClaims := jwt.MapClaims{
		"organization_id": orgID,
		"user_id":         user.ID,
		"username":        user.Username,
		"aud":             "customer",
		"type":            "refresh",
		"iat":             time.Now().Unix(),
		"exp":             time.Now().Add(7 * 24 * time.Hour).Unix(),
	}

	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshTokenString, err := refreshToken.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return "", "", fmt.Errorf("failed to sign refresh token: %w", err)
	}

	return accessTokenString, refreshTokenString, nil
}

// RefreshToken generates a new access token from a valid refresh token
func (s *UserService) RefreshToken(refreshTokenString string) (*models.LoginResponse, error) {
	token, err := jwt.Parse(refreshTokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.jwtSecret), nil
	})

	if err != nil || !token.Valid {
		return nil, fmt.Errorf("invalid refresh token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("invalid token claims")
	}

	// Verify token type
	tokenType, ok := claims["type"].(string)
	if !ok || tokenType != "refresh" {
		return nil, fmt.Errorf("invalid token type")
	}

	// Get user ID
	userID, ok := claims["user_id"].(float64)
	if !ok {
		return nil, fmt.Errorf("invalid user ID in token")
	}

	// Get user from database
	user, err := s.userRepo.GetByID(int(userID))
	if err != nil {
		return nil, fmt.Errorf("user not found")
	}

	if !user.Active {
		return nil, fmt.Errorf("user account is deactivated")
	}
	audience, _ := claims["aud"].(string)
	if (audience != "" && audience != "customer") || user.Role == "SUPER_ADMIN" {
		return nil, fmt.Errorf("invalid refresh token audience")
	}

	// Preserve the selected organization and re-read its current role. A
	// refresh must never silently switch organizations or resurrect a removed role.
	if s.userOrgRoleRepo != nil {
		orgID := 0
		if selected, ok := claims["organization_id"].(float64); ok {
			orgID = int(selected)
		} else if user.OrganizationID != nil {
			orgID = *user.OrganizationID
		}
		if orgID < 1 {
			return nil, fmt.Errorf("organization selection required")
		}
		membership, err := s.userOrgRoleRepo.GetByUserAndOrg(user.ID, orgID)
		if err != nil || membership == nil {
			return nil, fmt.Errorf("organization membership is unavailable")
		}
		scopedUser := *user
		scopedUser.OrganizationID = &orgID
		scopedUser.Role = membership.Role
		user = &scopedUser
	}
	// Generate new tokens using the revalidated organization context.
	accessToken, newRefreshToken, err := s.generateTokensForAudience(user, "customer")
	if err != nil {
		return nil, fmt.Errorf("failed to generate new tokens: %w", err)
	}

	// Log token refresh
	if s.auditService != nil {
		_ = s.auditService.LogUserAction(
			user.ID,
			"TOKEN_REFRESH",
			models.TableUsers,
			&user.ID,
			nil,
			map[string]interface{}{
				"username": user.Username,
			},
		)
	}

	return &models.LoginResponse{
		Token:        accessToken,
		RefreshToken: newRefreshToken,
		User:         *user,
		ExpiresAt:    time.Now().Add(s.jwtExpiration),
	}, nil
}

// Logout logs out a user and optionally invalidates tokens
func (s *UserService) Logout(userID int, clientIP, userAgent string) error {
	// Log logout
	if s.auditService != nil {
		_ = s.auditService.LogUserAction(
			userID,
			models.AuditActionLogout,
			models.TableUsers,
			&userID,
			nil,
			map[string]interface{}{
				"ip_address": clientIP,
				"user_agent": userAgent,
			},
		)
	}

	// In a production system, you might want to maintain a blacklist of tokens
	// or store active sessions in Redis/database for proper token invalidation
	return nil
}

// ChangePassword allows users to change their password
func (s *UserService) ChangePassword(userID int, currentPassword, newPassword string) error {
	user, err := s.userRepo.GetByID(userID)
	if err != nil {
		return fmt.Errorf("user not found")
	}

	// Verify current password
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword)); err != nil {
		return fmt.Errorf("current password is incorrect")
	}

	// Validate new password
	if err := s.ValidatePassword(newPassword); err != nil {
		return fmt.Errorf("new password validation failed: %w", err)
	}

	// Hash new password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), 12)
	if err != nil {
		return fmt.Errorf("failed to hash new password: %w", err)
	}

	// Update password
	updates := map[string]interface{}{
		"password_hash": string(hashedPassword),
		"updated_at":    time.Now(),
	}

	if err := s.userRepo.Update(userID, updates); err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}

	// Log password change
	if s.auditService != nil {
		_ = s.auditService.LogUserAction(
			userID,
			"PASSWORD_CHANGE",
			models.TableUsers,
			&userID,
			nil,
			map[string]interface{}{
				"username": user.Username,
			},
		)
	}

	return nil
}

// ResetPassword generates a secure password reset token
func (s *UserService) ResetPassword(email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	user, err := s.userRepo.GetByEmail(email)
	if err != nil {
		// Don't reveal if email exists or not for security
		// Still log the attempt for security monitoring
		if s.auditService != nil {
			_ = s.auditService.LogSystemAction(
				"PASSWORD_RESET_REQUEST",
				models.TableUsers,
				nil,
				nil,
				map[string]interface{}{
					"email":   email,
					"success": false,
					"reason":  "email_not_found",
				},
			)
		}
		return nil
	}

	if user == nil || !user.Active {
		// Don't reveal if user is inactive
		return nil
	}

	// Generate secure reset token
	resetToken, err := s.generateSecureToken()
	if err != nil {
		return fmt.Errorf("failed to generate reset token: %w", err)
	}

	// Create reset token record
	tokenRecord := &models.ResetPasswordToken{
		UserID:    user.ID,
		Token:     resetToken,
		ExpiresAt: time.Now().Add(1 * time.Hour), // 1 hour expiration
		Used:      false,
	}

	if err := s.userRepo.CreateResetToken(tokenRecord); err != nil {
		return fmt.Errorf("failed to store reset token: %w", err)
	}

	// Log password reset request
	if s.auditService != nil {
		_ = s.auditService.LogUserAction(
			user.ID,
			"PASSWORD_RESET_REQUEST",
			models.TableUsers,
			&user.ID,
			nil,
			map[string]interface{}{
				"email":    email,
				"success":  true,
				"token_id": tokenRecord.ID,
			},
		)
	}

	// Preserve the neutral response even when delivery fails. Never log the token or recipient.
	if s.passwordResetSender == nil {
		log.Print("password reset email delivery is not configured")
	} else if err := s.passwordResetSender.SendPasswordReset(user.Email, resetToken); err != nil {
		log.Print("password reset email delivery failed; check SMTP configuration and availability")
	}

	return nil
}

// ConfirmPasswordReset validates reset token and updates password
func (s *UserService) ConfirmPasswordReset(token, newPassword string) error {
	// Validate new password
	if err := s.ValidatePassword(newPassword); err != nil {
		return fmt.Errorf("password validation failed: %w", err)
	}

	// Get and validate reset token
	resetToken, err := s.userRepo.GetResetToken(token)
	if err != nil {
		return fmt.Errorf("invalid or expired reset token")
	}

	// Get user
	user, err := s.userRepo.GetByID(resetToken.UserID)
	if err != nil {
		return fmt.Errorf("user not found")
	}

	if !user.Active {
		return fmt.Errorf("user account is deactivated")
	}

	// Hash new password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), 12)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	// Consume the token and update the password in one transaction. Concurrent
	// submissions, expired tokens and token reuse must never change the password.
	if err := s.userRepo.CompletePasswordReset(token, string(hashedPassword)); err != nil {
		return fmt.Errorf("invalid or expired reset token")
	}

	// Log successful password reset
	if s.auditService != nil {
		_ = s.auditService.LogUserAction(
			user.ID,
			"PASSWORD_RESET_COMPLETED",
			models.TableUsers,
			&user.ID,
			nil,
			map[string]interface{}{
				"username": user.Username,
				"token_id": resetToken.ID,
			},
		)
	}

	return nil
}

// generateSecureToken creates a cryptographically secure random token
func (s *UserService) generateSecureToken() (string, error) {
	// Generate 32 random bytes
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}

	// Encode as base64 URL-safe string
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

// RegisterWithInvitation registers a new user using an invitation token
func (s *UserService) RegisterWithInvitation(req *models.RegisterWithInvitationRequest) (*models.LoginResponse, error) {
	if s.organizationService == nil {
		return nil, fmt.Errorf("organization service is not configured")
	}
	if s.userOrgRoleRepo == nil {
		return nil, fmt.Errorf("organization membership repository is not configured")
	}

	// Validate the invitation token
	invitation, err := s.organizationService.ValidateInvitationToken(req.InvitationToken)
	if err != nil {
		return nil, fmt.Errorf("invalid invitation: %w", err)
	}

	// Validate password strength
	if err := s.ValidatePassword(req.Password); err != nil {
		return nil, fmt.Errorf("password validation failed: %w", err)
	}

	// Normalize email
	email := strings.ToLower(strings.TrimSpace(req.Email))

	// Verify email matches invitation email
	if email != strings.ToLower(invitation.Email) {
		return nil, fmt.Errorf("email does not match invitation email")
	}

	// Check if email already exists
	existingUser, _ := s.userRepo.GetByEmail(email)
	if existingUser != nil {
		return nil, fmt.Errorf("email '%s' already exists", email)
	}

	// Generate username if not provided
	username := strings.TrimSpace(req.Username)
	if username == "" {
		// Generate username from email (take part before @)
		username = strings.Split(email, "@")[0]
		// Check if generated username is valid and unique
		if len(username) < 3 {
			username = email[:min(len(email), 50)]
		}

		// Ensure uniqueness
		counter := 1
		originalUsername := username
		for {
			existing, _ := s.userRepo.GetByUsername(username)
			if existing == nil {
				break
			}
			username = fmt.Sprintf("%s%d", originalUsername, counter)
			counter++
			if counter > 100 {
				return nil, fmt.Errorf("failed to generate unique username")
			}
		}
	} else {
		// Validate provided username
		if err := s.ValidateUserInput(&models.CreateUserRequest{
			Username: username,
			Email:    email,
			Password: req.Password,
			Role:     invitation.Role,
		}); err != nil {
			return nil, fmt.Errorf("username validation failed: %w", err)
		}

		// Check if username already exists
		existingUserByUsername, _ := s.userRepo.GetByUsername(username)
		if existingUserByUsername != nil {
			return nil, fmt.Errorf("username '%s' already exists", username)
		}
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	// Create user
	user := &models.User{
		Username:       username,
		Email:          email,
		PasswordHash:   string(hashedPassword),
		Role:           invitation.Role,
		FirstName:      req.FirstName,
		LastName:       req.LastName,
		OrganizationID: &invitation.OrganizationID,
		Status:         "active",
		Active:         true,
	}

	atomicRepo, ok := s.userRepo.(interface {
		CreateInvitedUser(*models.User, string) error
	})
	if !ok {
		return nil, fmt.Errorf("transactional invitation registration is not configured")
	}
	if err := atomicRepo.CreateInvitedUser(user, req.InvitationToken); err != nil {
		return nil, fmt.Errorf("failed to register invited user: %w", err)
	}
	organizations, err := s.userOrgRoleRepo.GetByUserID(user.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to load invited organization membership: %w", err)
	}

	// Generate tokens
	token, refreshToken, err := s.generateTokens(user)
	if err != nil {
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}

	// Log user creation
	if s.auditService != nil {
		_ = s.auditService.LogSystemAction(
			models.AuditActionCreate,
			models.TableUsers,
			&user.ID,
			nil,
			map[string]interface{}{
				"username":        user.Username,
				"email":           user.Email,
				"role":            user.Role,
				"organization_id": user.OrganizationID,
			},
		)
	}

	return &models.LoginResponse{
		Token:                 token,
		RefreshToken:          refreshToken,
		User:                  *user,
		Organizations:         organizations,
		DefaultOrganizationID: invitation.OrganizationID,
		ExpiresAt:             time.Now().Add(s.jwtExpiration),
	}, nil
}

// min returns the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
