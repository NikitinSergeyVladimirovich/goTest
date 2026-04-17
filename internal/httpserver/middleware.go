package httpserver

import (
	"context"
	"net/http"
	"strings"

	"test-backend-NikitinSergeyVladimirovich/internal/auth"
)

func JWTAuth(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if h == "" || !strings.HasPrefix(h, "Bearer ") {
				writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing bearer token")
				return
			}
			token := strings.TrimPrefix(h, "Bearer ")
			claims, err := auth.ParseToken(secret, token)
			if err != nil {
				writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid token")
				return
			}
			ctx := context.WithValue(r.Context(), keyUserID, claims.UserID)
			ctx = context.WithValue(ctx, keyRole, claims.Role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func requireRole(w http.ResponseWriter, r *http.Request, allowed ...string) bool {
	role, _ := r.Context().Value(keyRole).(string)
	for _, a := range allowed {
		if role == a {
			return true
		}
	}
	writeErr(w, http.StatusForbidden, "FORBIDDEN", "forbidden")
	return false
}

func userID(r *http.Request) (string, bool) {
	id, ok := r.Context().Value(keyUserID).(string)
	return id, ok
}
