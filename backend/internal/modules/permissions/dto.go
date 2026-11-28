package permissions

import "time"

type Permission struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Resource  string    `json:"resource"`
	Action    string    `json:"action"`
	CreatedAt time.Time `json:"created_at"`
}

type PermissionsResponse struct {
	Permissions []Permission `json:"permissions"`
	Total       int          `json:"total"`
}
