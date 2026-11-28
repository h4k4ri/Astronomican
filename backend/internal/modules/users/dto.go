package users

import "time"

type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	IsActive  bool      `json:"is_active"`
	Roles     []string  `json:"roles,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateUserRequest struct {
	Email    string   `json:"email" validate:"required,email"`
	Password string   `json:"password" validate:"required,min=6"`
	Name     string   `json:"name" validate:"required,min=1"`
	Roles    []string `json:"roles,omitempty"`
}

type UpdateUserRequest struct {
	Email string `json:"email" validate:"omitempty,email"`
	Name  string `json:"name" validate:"omitempty,min=1"`
	// Password, when set, replaces the user's password and ends their sessions.
	Password string   `json:"password,omitempty" validate:"omitempty,min=6"`
	IsActive *bool    `json:"is_active,omitempty"`
	Roles    []string `json:"roles,omitempty"`
}

type AssignRolesRequest struct {
	Roles []string `json:"roles" validate:"required"`
}

type UsersResponse struct {
	Users []User `json:"users"`
	Total int    `json:"total"`
}
