package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authz"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
)

// AdminRoleName is the built-in role that must always keep one active holder.
const AdminRoleName = "admin"

var (
	// ErrForbidden is returned when the caller would gain, or act on, privileges
	// beyond their own.
	ErrForbidden = errors.New("forbidden")
	// ErrLastAdmin is returned when a change would leave no active administrator.
	ErrLastAdmin = errors.New("cannot remove the last active administrator")
)

// SessionRevoker ends every session (refresh tokens included) of a user.
type SessionRevoker func(ctx context.Context, userID string) error

type Service struct {
	repo           *Repository
	revokeSessions SessionRevoker
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// SetSessionRevoker installs the function used to end a user's sessions when
// the account is deactivated, deleted or has its password changed.
func (s *Service) SetSessionRevoker(revoke SessionRevoker) {
	s.revokeSessions = revoke
}

// actorID returns the authenticated caller's user id.
func actorID(ctx context.Context) (string, error) {
	claims, err := authctx.GetClaimsFromContext(ctx)
	if err != nil || claims == nil || claims.GetUserID() == "" {
		return "", fmt.Errorf("%w: authentication required", ErrForbidden)
	}
	return claims.GetUserID(), nil
}

// ensureCanManage rejects changes to an account that holds permissions the
// caller lacks: otherwise `users.write` alone would be enough to take over an
// administrator (reset its password, change its e-mail).
func (s *Service) ensureCanManage(ctx context.Context, target *User) error {
	actor, err := actorID(ctx)
	if err != nil {
		return err
	}
	if actor == target.ID {
		return nil
	}

	lacking, err := s.repo.PermissionsUserLacks(ctx, actor, target.ID)
	if err != nil {
		return err
	}
	if len(lacking) > 0 {
		return fmt.Errorf("%w: this user holds permissions you do not have", ErrForbidden)
	}
	return nil
}

// ensureCanGrant rejects granting roles that carry permissions the caller
// lacks. Roles the user already holds are not re-checked.
func (s *Service) ensureCanGrant(ctx context.Context, currentRoles, requestedRoles []string) error {
	actor, err := actorID(ctx)
	if err != nil {
		return err
	}

	held := make(map[string]struct{}, len(currentRoles))
	for _, role := range currentRoles {
		held[role] = struct{}{}
	}
	var added []string
	for _, role := range requestedRoles {
		if _, ok := held[role]; !ok {
			added = append(added, role)
		}
	}

	lacking, err := s.repo.PermissionsRolesGrantBeyond(ctx, actor, added)
	if err != nil {
		return err
	}
	if len(lacking) > 0 {
		return fmt.Errorf("%w: you cannot grant roles with permissions you do not have", ErrForbidden)
	}
	return nil
}

// ensureNotLastAdmin rejects a change that strips the last active admin.
func (s *Service) ensureNotLastAdmin(ctx context.Context, target *User) error {
	if !target.IsActive || !hasRole(target.Roles, AdminRoleName) {
		return nil
	}
	others, err := s.repo.CountOtherActiveAdmins(ctx, target.ID)
	if err != nil {
		return err
	}
	if others == 0 {
		return ErrLastAdmin
	}
	return nil
}

func hasRole(roles []string, name string) bool {
	for _, role := range roles {
		if role == name {
			return true
		}
	}
	return false
}

// endAccess drops cached permissions and, when requested, every session.
func (s *Service) endAccess(ctx context.Context, userID string, revokeSessions bool) {
	if a := authz.Default(); a != nil {
		a.Invalidate(userID)
	}
	if revokeSessions && s.revokeSessions != nil {
		if err := s.revokeSessions(ctx, userID); err != nil {
			logger.Warn("users: failed to revoke sessions of user %s: %v", userID, err)
		}
	}
}

func (s *Service) Create(ctx context.Context, req *CreateUserRequest) (*User, error) {
	if req.Email == "" {
		return nil, errors.New("email is required")
	}
	if req.Password == "" {
		return nil, errors.New("password is required")
	}
	if req.Name == "" {
		return nil, errors.New("name is required")
	}
	if len(req.Password) < 6 {
		return nil, errors.New("password must be at least 6 characters")
	}

	user := &User{
		Email:    req.Email,
		Name:     req.Name,
		IsActive: true,
	}

	if req.Roles == nil {
		req.Roles = []string{}
	}
	if err := s.ensureCanGrant(ctx, nil, req.Roles); err != nil {
		return nil, err
	}

	if err := s.repo.Create(ctx, user, req.Password, req.Roles); err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	return user, nil
}

func (s *Service) GetByID(ctx context.Context, id string) (*User, error) {
	user, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return nil, errors.New("user not found")
	}
	return user, nil
}

func (s *Service) GetAll(ctx context.Context, limit, offset int) ([]User, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	return s.repo.GetAll(ctx, limit, offset)
}

func (s *Service) Update(ctx context.Context, id string, req *UpdateUserRequest) (*User, error) {
	user, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return nil, errors.New("user not found")
	}

	if err := s.ensureCanManage(ctx, user); err != nil {
		return nil, err
	}
	if req.Password != "" && len(req.Password) < 6 {
		return nil, errors.New("password must be at least 6 characters")
	}

	deactivating := req.IsActive != nil && !*req.IsActive && user.IsActive
	rolesChanging := req.Roles != nil
	if rolesChanging {
		if err := s.ensureCanGrant(ctx, user.Roles, req.Roles); err != nil {
			return nil, err
		}
	}
	if deactivating || (rolesChanging && !hasRole(req.Roles, AdminRoleName)) {
		if err := s.ensureNotLastAdmin(ctx, user); err != nil {
			return nil, err
		}
	}

	if req.Email != "" {
		user.Email = req.Email
	}
	if req.Name != "" {
		user.Name = req.Name
	}
	if req.IsActive != nil {
		user.IsActive = *req.IsActive
	}

	if err := s.repo.Update(ctx, user); err != nil {
		return nil, fmt.Errorf("failed to update user: %w", err)
	}

	if req.Password != "" {
		if err := s.repo.UpdatePassword(ctx, id, req.Password); err != nil {
			return nil, err
		}
	}

	if rolesChanging {
		if err := s.repo.AssignRoles(ctx, id, req.Roles); err != nil {
			return nil, fmt.Errorf("failed to assign roles: %w", err)
		}
		user.Roles = req.Roles
	}

	// A deactivated account or a changed password must not keep live sessions.
	s.endAccess(ctx, id, deactivating || req.Password != "")

	return user, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	user, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return errors.New("user not found")
	}

	if err := s.ensureCanManage(ctx, user); err != nil {
		return err
	}
	if err := s.ensureNotLastAdmin(ctx, user); err != nil {
		return err
	}

	// Revoke before deleting: the session rows reference the user.
	s.endAccess(ctx, id, true)

	return s.repo.Delete(ctx, id)
}

func (s *Service) AssignRoles(ctx context.Context, userID string, req *AssignRolesRequest) error {
	if len(req.Roles) == 0 {
		return errors.New("at least one role is required")
	}

	user, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return errors.New("user not found")
	}

	if err := s.ensureCanManage(ctx, user); err != nil {
		return err
	}
	if err := s.ensureCanGrant(ctx, user.Roles, req.Roles); err != nil {
		return err
	}
	if !hasRole(req.Roles, AdminRoleName) {
		if err := s.ensureNotLastAdmin(ctx, user); err != nil {
			return err
		}
	}

	if err := s.repo.AssignRoles(ctx, userID, req.Roles); err != nil {
		return err
	}
	s.endAccess(ctx, userID, false)
	return nil
}

func (s *Service) RemoveRole(ctx context.Context, userID, roleName string) error {
	user, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to get user: %w", err)
	}
	if user == nil {
		return errors.New("user not found")
	}

	if err := s.ensureCanManage(ctx, user); err != nil {
		return err
	}
	if roleName == AdminRoleName {
		if err := s.ensureNotLastAdmin(ctx, user); err != nil {
			return err
		}
	}

	if err := s.repo.RemoveRole(ctx, userID, roleName); err != nil {
		return err
	}
	s.endAccess(ctx, userID, false)
	return nil
}
