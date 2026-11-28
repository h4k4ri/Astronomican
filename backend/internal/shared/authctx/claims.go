package authctx

import (
	"context"
	"errors"
)

var ErrClaimsNotFound = errors.New("claims not found in context")

type contextKey string

const claimsContextKey contextKey = "claims"

type Claims interface {
	GetUserID() string
}

func SetClaimsInContext(ctx context.Context, claims Claims) context.Context {
	return context.WithValue(ctx, claimsContextKey, claims)
}

func GetClaimsFromContext(ctx context.Context) (Claims, error) {
	claims, ok := ctx.Value(claimsContextKey).(Claims)
	if !ok {
		return nil, ErrClaimsNotFound
	}
	return claims, nil
}
