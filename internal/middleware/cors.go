package middleware

import "net/http"

// CORS middleware (dev friendly).
// The frontend (http://localhost:3000) calls the gateway (http://localhost:8080),
// so we must allow preflight OPTIONS + custom headers.
func CORS() func(http.Handler) http.Handler {
	allowedHeaders := "Authorization, Content-Type, X-Branch-Id, X-Meublezone-Scope, X-Permissions, X-Roles, X-Requested-With"
	allowedMethods := "GET, POST, PATCH, PUT, DELETE, OPTIONS"

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", allowedMethods)
			w.Header().Set("Access-Control-Allow-Headers", allowedHeaders)
			w.Header().Set("Access-Control-Max-Age", "600")

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

