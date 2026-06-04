package middleware

import (
	"net/http"
	"os"
	"strings"
	"time"
)

func Auth() func(http.Handler) http.Handler {
	if os.Getenv("AUTH_ENFORCE") == "false" {
		return func(next http.Handler) http.Handler {
			return next
		}
	}

	verifyURL := os.Getenv("AUTH_VERIFY_URL")
	if strings.TrimSpace(verifyURL) == "" {
		verifyURL = "http://auth-service:8100/api/auth/verify"
	}

	client := &http.Client{Timeout: 5 * time.Second}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Auth service endpoints stay public; all others require bearer verification.
			if strings.HasPrefix(r.URL.Path, "/api/auth") || r.URL.Path == "/health" || r.URL.Path == "/" {
				next.ServeHTTP(w, r)
				return
			}

			authz := strings.TrimSpace(r.Header.Get("Authorization"))
			if authz == "" {
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}

			req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, verifyURL, nil)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}
			req.Header.Set("Authorization", authz)

			resp, err := client.Do(req)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
