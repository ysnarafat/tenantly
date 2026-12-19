package models

type PropertyManagerAssignment struct {
	UserID   int    `json:"user_id" db:"user_id"`
	Username string `json:"username" db:"username"`
	Email    string `json:"email" db:"email"`
	Assigned bool   `json:"assigned" db:"assigned"`
}
