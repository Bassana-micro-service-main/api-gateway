package router

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"api-gateway/internal/config"
	"api-gateway/internal/middleware"
	"api-gateway/internal/proxy"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func rateLimitFromEnv() (float64, float64) {
	rps := 15.0
	burst := 30.0
	if v := strings.TrimSpace(os.Getenv("RATE_LIMIT_RPS")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			rps = f
		}
	}
	if v := strings.TrimSpace(os.Getenv("RATE_LIMIT_BURST")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			burst = f
		}
	}
	return rps, burst
}

func NewWithManager(manager *config.Manager) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.CORS())
	r.Use(middleware.Audit())
	rps, burst := rateLimitFromEnv()
	r.Use(middleware.RateLimit(rps, burst))

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	r.Handle("/metrics", promhttp.Handler())

	p := proxy.New(manager.Snapshot)
	r.Group(func(r chi.Router) {
		r.Use(middleware.Auth())
		r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("api-gateway"))
		})
		r.NotFound(func(w http.ResponseWriter, req *http.Request) {
			p.ServeHTTP(w, req)
		})
	})

	return r
}
