package router

import (
	"net/http"

	"api-gateway/internal/config"
	"api-gateway/internal/middleware"
	"api-gateway/internal/proxy"

	"github.com/go-chi/chi/v5"
)

func NewWithManager(manager *config.Manager) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RateLimit(15, 30))
	r.Use(middleware.Auth())

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("api-gateway"))
	})

	p := proxy.New(manager.Snapshot)
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		p.ServeHTTP(w, req)
	})

	return r
}
