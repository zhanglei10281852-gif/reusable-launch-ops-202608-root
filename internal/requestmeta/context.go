package requestmeta

import (
	"context"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
)

type key int

const (
	requestIDKey key = iota
	principalKey
)

func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey, requestID)
}

func RequestID(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey).(string)
	return value
}

func WithPrincipal(ctx context.Context, principal domain.Principal) context.Context {
	return context.WithValue(ctx, principalKey, principal)
}

func Principal(ctx context.Context) (domain.Principal, bool) {
	value, ok := ctx.Value(principalKey).(domain.Principal)
	return value, ok
}

func AuditActor(ctx context.Context) (string, bool) {
	principal, ok := Principal(ctx)
	if ok && principal.UserID != "" {
		return "system", true
	}
	return "", false
}
