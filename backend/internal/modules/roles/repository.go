package roles

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, role *Role) error {
	role.ID = uuid.New().String()
	role.CreatedAt = time.Now()
	role.UpdatedAt = time.Now()

	_, err := r.pool.Exec(ctx, `
		INSERT INTO roles (id, name, description, is_system, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, role.ID, role.Name, role.Description, role.IsSystem, role.CreatedAt, role.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to create role: %w", err)
	}

	return nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (*Role, error) {
	query := `
		SELECT id, name, description, is_system, created_at, updated_at
		FROM roles
		WHERE id = $1
	`

	role := &Role{}
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&role.ID,
		&role.Name,
		&role.Description,
		&role.IsSystem,
		&role.CreatedAt,
		&role.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get role: %w", err)
	}

	permissions, err := r.GetRolePermissions(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get role permissions: %w", err)
	}
	role.Permissions = permissions

	return role, nil
}

func (r *Repository) GetByName(ctx context.Context, name string) (*Role, error) {
	query := `
		SELECT id, name, description, is_system, created_at, updated_at
		FROM roles
		WHERE name = $1
	`

	role := &Role{}
	err := r.pool.QueryRow(ctx, query, name).Scan(
		&role.ID,
		&role.Name,
		&role.Description,
		&role.IsSystem,
		&role.CreatedAt,
		&role.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get role: %w", err)
	}

	return role, nil
}

func (r *Repository) GetAll(ctx context.Context, limit, offset int) ([]Role, int, error) {
	countQuery := `SELECT COUNT(*) FROM roles`
	var total int
	if err := r.pool.QueryRow(ctx, countQuery).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed to count roles: %w", err)
	}

	query := `
		SELECT id, name, description, is_system, created_at, updated_at
		FROM roles
		ORDER BY is_system DESC, name ASC
		LIMIT $1 OFFSET $2
	`

	rows, err := r.pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query roles: %w", err)
	}
	defer rows.Close()

	var roles []Role
	for rows.Next() {
		var role Role
		if err := rows.Scan(
			&role.ID,
			&role.Name,
			&role.Description,
			&role.IsSystem,
			&role.CreatedAt,
			&role.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("failed to scan role: %w", err)
		}

		permissions, err := r.GetRolePermissions(ctx, role.ID)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to get role permissions: %w", err)
		}
		role.Permissions = permissions

		roles = append(roles, role)
	}

	return roles, total, rows.Err()
}

func (r *Repository) Update(ctx context.Context, role *Role) error {
	role.UpdatedAt = time.Now()

	_, err := r.pool.Exec(ctx, `
		UPDATE roles
		SET name = $2, description = $3, updated_at = $4
		WHERE id = $1 AND is_system = FALSE
	`, role.ID, role.Name, role.Description, role.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to update role: %w", err)
	}

	return nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM roles WHERE id = $1 AND is_system = FALSE`, id)
	if err != nil {
		return fmt.Errorf("failed to delete role: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("role not found or is a system role")
	}

	return nil
}

func (r *Repository) GetRolePermissions(ctx context.Context, roleID string) ([]string, error) {
	query := `
		SELECT p.name
		FROM permissions p
		JOIN role_permissions rp ON p.id = rp.permission_id
		WHERE rp.role_id = $1
	`

	rows, err := r.pool.Query(ctx, query, roleID)
	if err != nil {
		return nil, fmt.Errorf("failed to query role permissions: %w", err)
	}
	defer rows.Close()

	var permissions []string
	for rows.Next() {
		var permName string
		if err := rows.Scan(&permName); err != nil {
			return nil, fmt.Errorf("failed to scan permission: %w", err)
		}
		permissions = append(permissions, permName)
	}

	return permissions, rows.Err()
}

func (r *Repository) AssignPermissions(ctx context.Context, roleID string, permissionNames []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, roleID)
	if err != nil {
		return fmt.Errorf("failed to delete existing permissions: %w", err)
	}

	for _, permName := range permissionNames {
		permID, err := r.getPermissionIDByName(ctx, tx, permName)
		if err != nil {
			return fmt.Errorf("permission '%s' not found: %w", permName, err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO role_permissions (role_id, permission_id)
			VALUES ($1, $2)
		`, roleID, permID)
		if err != nil {
			return fmt.Errorf("failed to assign permission '%s': %w", permName, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (r *Repository) RemovePermission(ctx context.Context, roleID, permName string) error {
	permID, err := r.getPermissionIDByName(ctx, nil, permName)
	if err != nil {
		return fmt.Errorf("permission '%s' not found: %w", permName, err)
	}

	_, err = r.pool.Exec(ctx, `
		DELETE FROM role_permissions WHERE role_id = $1 AND permission_id = $2
	`, roleID, permID)
	if err != nil {
		return fmt.Errorf("failed to remove permission: %w", err)
	}

	return nil
}

func (r *Repository) getPermissionIDByName(ctx context.Context, tx pgx.Tx, permName string) (string, error) {
	query := `SELECT id FROM permissions WHERE name = $1`

	if tx != nil {
		var id string
		err := tx.QueryRow(ctx, query, permName).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("permission not found: %w", err)
		}
		return id, nil
	}

	var id string
	err := r.pool.QueryRow(ctx, query, permName).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("permission not found: %w", err)
	}
	return id, nil
}
