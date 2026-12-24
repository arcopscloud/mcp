package authctx

import (
	"context"
	"net/http"
	"strings"
)

type ctxKey int

const (
	apiKeyCtxKey ctxKey = iota
	byodbDSNCtxKey
)

// ExtractAPIKey returns the caller's API key from standard ArcOps headers.
func ExtractAPIKey(h http.Header) string {
	for _, name := range []string{"X-API-Key", "X-Sandbox-Key", "apikey"} {
		if v := strings.TrimSpace(h.Get(name)); v != "" {
			return v
		}
	}
	if auth := strings.TrimSpace(h.Get("Authorization")); strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

// WithCredentials attaches the caller's API key and optional BYODB DSN to ctx.
func WithCredentials(ctx context.Context, apiKey, byodbDSN string) context.Context {
	if apiKey != "" {
		ctx = context.WithValue(ctx, apiKeyCtxKey, apiKey)
	}
	if byodbDSN != "" {
		ctx = context.WithValue(ctx, byodbDSNCtxKey, byodbDSN)
	}
	return ctx
}

// APIKeyFromContext retrieves the caller's API key from ctx.
func APIKeyFromContext(ctx context.Context) string {
	v, _ := ctx.Value(apiKeyCtxKey).(string)
	return v
}

// BYODBDSNFromContext retrieves the optional X-BYODB-DSN header from ctx.
func BYODBDSNFromContext(ctx context.Context) string {
	v, _ := ctx.Value(byodbDSNCtxKey).(string)
	return v
}

// Middleware copies caller auth headers into the request context for MCP tool handlers.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiKey := ExtractAPIKey(r.Header)
		byodb := strings.TrimSpace(r.Header.Get("X-BYODB-DSN"))
		ctx := WithCredentials(r.Context(), apiKey, byodb)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

