package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"api-gateway/internal/config"
	"api-gateway/internal/router"
)

func main() {
	manager, err := config.NewManager()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	app, _ := manager.Snapshot()

	port := os.Getenv("PORT")
	if port == "" {
		port = app.Port
	}
	if port == "" {
		port = "8080"
	}

	slog.Info("gateway config",
		"routes", len(app.Routes),
		"default_timeout", app.DefaultTimeout,
	)

	go watchConfig(manager)

	h := router.NewWithManager(manager)

	slog.Info("listening", "addr", ":"+port)
	if err := http.ListenAndServe(":"+port, h); err != nil {
		slog.Error("server", "err", err)
		os.Exit(1)
	}
}

func watchConfig(manager *config.Manager) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		changed, err := manager.ReloadIfChanged()
		if err != nil {
			slog.Error("config reload", "err", err)
			continue
		}
		if changed {
			app, version := manager.Snapshot()
			slog.Info("config reloaded", "version", version, "routes", len(app.Routes))
		}
	}
}
