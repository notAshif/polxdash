package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

type ClaimHandler struct {
	UserID        string `json:"user_id"`
	WalletAddress string `json:"wallet_address"`
	Username      string `json:"username"`
	jwt.RegisteredClaims
}

type contextkey string

const ContextUserKey contextkey = "user"

func (h *AuthHandler) JWTMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "Missing Authorization header.", http.StatusUnauthorized)
			return
		}

		prefix := "Bearer "

		if !strings.HasPrefix(authHeader, prefix) {
			http.Error(w, "Missing Bearer Token.", http.StatusUnauthorized)
			return
		}

		tokenString := strings.TrimPrefix(authHeader, prefix)
		claim := &ClaimHandler{}

		token, err := jwt.ParseWithClaims(
			tokenString,
			claim,
			func(t *jwt.Token) (any, error) {
				return h.jwtSecret, nil
			},
		)

		if err != nil || !token.Valid {
			http.Error(w, "Invalid token.", http.StatusUnauthorized)
			return
		}

		ctx := context.WithValue(r.Context(), ContextUserKey, claim)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
