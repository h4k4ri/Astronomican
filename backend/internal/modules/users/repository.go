package users

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, user *User, password string, roleNames []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	user.ID = uuid.New().String()
	user.CreatedAt = time.Now()
	user.UpdatedAt = time.Now()

	_, err = tx.Exec(ctx, `
		INSERT INTO users (id, email, password_hash, name, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, user.ID, user.Email, string(passwordHash), user.Name, user.IsActive, user.CreatedAt, user.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}

	for _, roleName := range roleNames {
		roleID, err := r.getRoleIDByName(ctx, tx, roleName)
		if err != nil {
			return fmt.Errorf("role '%s' not found: %w", roleName, err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO user_roles (user_id, role_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, user.ID, roleID)
		if err != nil {
			return fmt.Errorf("failed to assign role '%s': %w", roleName, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (*User, error) {
	query := `
		SELECT id, email, name, is_active, created_at, updated_at
		FROM users
		WHERE id = $1
	`

	user := &User{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.IsActive,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	roles, err := r.GetUserRoles(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get user roles: %w", err)
	}
	user.Roles = roles

	return user, nil
}

func (r *Repository) GetAll(ctx context.Context, limit, offset int) ([]User, int, error) {
	countQuery := `SELECT COUNT(*) FROM users`
	var total int
	if err := r.pool.QueryRow(ctx, countQuery).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed to count users: %w", err)
	}

	query := `
		SELECT id, email, name, is_active, created_at, updated_at
		FROM users
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`

	rows, err := r.pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query users: %w", err)
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var user User
		if err := rows.Scan(
			&user.ID,
			&user.Email,
			&user.Name,
			&user.IsActive,
			&user.CreatedAt,
			&user.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("failed to scan user: %w", err)
		}

		roles, err := r.GetUserRoles(ctx, user.ID)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to get user roles: %w", err)
		}
		user.Roles = roles

		users = append(users, user)
	}

	return users, total, rows.Err()
}

func (r *Repository) Update(ctx context.Context, user *User) error {
	user.UpdatedAt = time.Now()

	_, err := r.pool.Exec(ctx, `
		UPDATE users
		SET email = $2, name = $3, is_active = $4, updated_at = $5
		WHERE id = $1
	`, user.ID, user.Email, user.Name, user.IsActive, user.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}

	return nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}
	return nil
}

func (r *Repository) GetUserRoles(ctx context.Context, userID string) ([]string, error) {
	query := `
		SELECT r.name
		FROM roles r
		JOIN user_roles ur ON r.id = ur.role_id
		WHERE ur.user_id = $1
	`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query user roles: %w", err)
	}
	defer rows.Close()

	var roles []string
	for rows.Next() {
		var roleName string
		if err := rows.Scan(&roleName); err != nil {
			return nil, fmt.Errorf("failed to scan role: %w", err)
		}
		roles = append(roles, roleName)
	}

	return roles, rows.Err()
}

func (r *Repository) AssignRoles(ctx context.Context, userID string, roleNames []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, userID)
	if err != nil {
		return fmt.Errorf("failed to delete existing roles: %w", err)
	}

	for _, roleName := range roleNames {
		roleID, err := r.getRoleIDByName(ctx, tx, roleName)
		if err != nil {
			return fmt.Errorf("role '%s' not found: %w", roleName, err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO user_roles (user_id, role_id)
			VALUES ($1, $2)
		`, userID, roleID)
		if err != nil {
			return fmt.Errorf("failed to assign role '%s': %w", roleName, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (r *Repository) RemoveRole(ctx context.Context, userID, roleName string) error {
	roleID, err := r.getRoleIDByName(ctx, nil, roleName)
	if err != nil {
		return fmt.Errorf("role '%s' not found: %w", roleName, err)
	}

	_, err = r.pool.Exec(ctx, `
		DELETE FROM user_roles WHERE user_id = $1 AND role_id = $2
	`, userID, roleID)
	if err != nil {
		return fmt.Errorf("failed to remove role: %w", err)
	}

	return nil
}

func (r *Repository) getRoleIDByName(ctx context.Context, tx pgx.Tx, roleName string) (string, error) {
	var query string
	var args []interface{}

	if tx != nil {
		query = `SELECT id FROM roles WHERE name = $1`
		args = []interface{}{roleName}
		err := tx.QueryRow(ctx, query, args...).Scan(&roleName)
		if err != nil {
			return "", err
		}
		return roleName, nil
	}

	query = `SELECT id FROM roles WHERE name = $1`
	var roleID string
	err := r.pool.QueryRow(ctx, query, roleName).Scan(&roleID)
	if err != nil {
		return "", fmt.Errorf("role not found: %w", err)
	}
	return roleID, nil
}

// UpdatePassword replaces the user's password hash.
func (r *Repository) UpdatePassword(ctx context.Context, id, password string) error {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	_, err = r.pool.Exec(ctx, `
		UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1
	`, id, string(passwordHash))
	if err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	return nil
}

// PermissionsUserLacks returns the permissions held by targetID that actorID
// does not hold.
func (r *Repository) PermissionsUserLacks(ctx context.Context, actorID, targetID string) ([]string, error) {
	return r.queryNames(ctx, `
		SELECT DISTINCT p.name
		FROM permissions p
		JOIN role_permissions rp ON p.id = rp.permission_id
		JOIN user_roles ur ON ur.role_id = rp.role_id
		WHERE ur.user_id = $2
		EXCEPT
		SELECT p.name
		FROM permissions p
		JOIN role_permissions rp ON p.id = rp.permission_id
		JOIN user_roles ur ON ur.role_id = rp.role_id
		WHERE ur.user_id = $1
		ORDER BY 1
	`, actorID, targetID)
}

// PermissionsRolesGrantBeyond returns the permissions granted by the given
// roles that actorID does not hold.
func (r *Repository) PermissionsRolesGrantBeyond(ctx context.Context, actorID string, roleNames []string) ([]string, error) {
	if len(roleNames) == 0 {
		return nil, nil
	}
	return r.queryNames(ctx, `
		SELECT DISTINCT p.name
		FROM permissions p
		JOIN role_permissions rp ON p.id = rp.permission_id
		JOIN roles ro ON ro.id = rp.role_id
		WHERE ro.name = ANY($2)
		EXCEPT
		SELECT p.name
		FROM permissions p
		JOIN role_permissions rp ON p.id = rp.permission_id
		JOIN user_roles ur ON ur.role_id = rp.role_id
		WHERE ur.user_id = $1
		ORDER BY 1
	`, actorID, roleNames)
}

// CountOtherActiveAdmins counts active users holding the admin role, excluding
// the given user.
func (r *Repository) CountOtherActiveAdmins(ctx context.Context, excludeUserID string) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT u.id)
		FROM users u
		JOIN user_roles ur ON ur.user_id = u.id
		JOIN roles ro ON ro.id = ur.role_id
		WHERE ro.name = $2 AND u.is_active = TRUE AND u.id <> $1
	`, excludeUserID, AdminRoleName).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count admins: %w", err)
	}
	return count, nil
}

func (r *Repository) queryNames(ctx context.Context, query string, args ...interface{}) ([]string, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query permissions: %w", err)
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("failed to scan permission: %w", err)
		}
		names = append(names, name)
	}
	return names, rows.Err()
}
