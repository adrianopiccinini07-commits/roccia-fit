package middleware

import (
	"context"
	"net/http"
	"os"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

type contextKey string

const (
	ContextUserIDKey contextKey = "utente_id"
	ContextRuoloKey  contextKey = "ruolo"
)

func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "Accesso Negato: Token mancante", http.StatusUnauthorized)
			return
		}

		parti := strings.Split(authHeader, " ")
		if len(parti) != 2 || parti[0] != "Bearer" {
			http.Error(w, "Accesso Negato: Formato token non valido", http.StatusUnauthorized)
			return
		}

		tokenString := parti[1]
		chiaveSegreta := os.Getenv("JWT_SECRET")

		token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, http.ErrAbortHandler
			}
			return []byte(chiaveSegreta), nil
		})

		if err != nil || !token.Valid {
			http.Error(w, "Accesso Negato: Token non valido o scaduto", http.StatusUnauthorized)
			return
		}

		if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
			userID, _ := claims["utente_id"].(string)
			ruolo, _ := claims["ruolo"].(string)

			ctx := context.WithValue(r.Context(), ContextUserIDKey, userID)
			ctx = context.WithValue(ctx, ContextRuoloKey, strings.ToUpper(ruolo))
			next.ServeHTTP(w, r.WithContext(ctx))
		} else {
			http.Error(w, "Accesso negato: Dati token illeggibili", http.StatusUnauthorized)
		}
	})
}

// GetAuthUser estrae ID e Ruolo dell'utente autenticato dal context
func GetAuthUser(r *http.Request) (string, string) {
	userID, _ := r.Context().Value(ContextUserIDKey).(string)
	ruolo, _ := r.Context().Value(ContextRuoloKey).(string)
	return userID, ruolo
}
