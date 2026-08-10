package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/egorovli/octopus/internal/collector"
	"github.com/egorovli/octopus/internal/config"
	"github.com/egorovli/octopus/internal/dashboard"
	"github.com/egorovli/octopus/internal/source"
	"github.com/egorovli/octopus/internal/store"
)

var version = "dev"

func main() {
	os.Exit(execute(os.Args[1:]))
}

func execute(arguments []string) int {
	command := "run"
	if len(arguments) > 0 {
		command = arguments[0]
	}
	if command == "version" {
		fmt.Fprintln(os.Stdout, version)
		return 0
	}
	if command != "run" && command != "health" && command != "export" && command != "dashboard" && command != "dashboard-health" {
		fmt.Fprintf(os.Stderr, "usage: %s [run|dashboard|health|dashboard-health|export|version]\n", os.Args[0])
		return 2
	}

	cfg, err := config.Load()
	if err != nil {
		writeError("invalid configuration", err)
		return 2
	}

	if command == "dashboard-health" {
		return runDashboardHealth(cfg)
	}

	ctx := context.Background()
	if command == "dashboard" {
		database, err := store.OpenReadOnly(ctx, cfg.DatabasePath)
		if err != nil {
			writeError("open read-only database", err)
			return 1
		}
		defer database.Close()
		return runDashboard(cfg, database)
	}

	database, err := store.Open(ctx, cfg.DatabasePath)
	if err != nil {
		writeError("open database", err)
		return 1
	}
	defer database.Close()
	if command == "run" {
		return runCollector(cfg, database)
	}
	if command == "health" {
		return runHealth(ctx, cfg, database)
	}
	if err := database.ExportCSV(ctx, os.Stdout); err != nil {
		writeError("export data", err)
		return 1
	}
	return 0
}

func runCollector(cfg config.Config, database *store.Store) int {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	client := source.NewClient(
		cfg.APIURL,
		cfg.UserAgent,
		cfg.TargetLocation,
		cfg.TargetGroup,
		&http.Client{Timeout: cfg.HTTPTimeout},
	)
	runner := &collector.Runner{
		Source:   client,
		Recorder: database,
		Logger:   logger,
		Interval: cfg.PollInterval,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	logger.Info("collector starting",
		"version", version,
		"poll_interval", cfg.PollInterval.String(),
		"http_timeout", cfg.HTTPTimeout.String(),
		"target_location", cfg.TargetLocation,
		"target_service_group", cfg.TargetGroup,
	)
	if err := runner.Run(ctx); err != nil {
		logger.Error("collector stopped", "error", err)
		return 1
	}
	logger.Info("collector stopped")
	return 0
}

func runHealth(ctx context.Context, cfg config.Config, database *store.Store) int {
	checkContext, cancel := context.WithTimeout(ctx, cfg.HTTPTimeout)
	defer cancel()
	health, err := database.CheckHealth(
		checkContext,
		time.Now(),
		cfg.PollInterval,
		cfg.HTTPTimeout,
		collector.MaximumBackoff,
	)
	if err != nil {
		writeError("unhealthy", err)
		return 1
	}
	if err := json.NewEncoder(os.Stdout).Encode(health); err != nil {
		writeError("encode health result", err)
		return 1
	}
	return 0
}

func runDashboard(cfg config.Config, database *store.Store) int {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	service, err := dashboard.NewService(database, dashboard.ServiceOptions{
		LocationName: cfg.TargetLocation,
		ServiceGroup: cfg.TargetGroup,
		PollInterval: cfg.PollInterval,
	})
	if err != nil {
		writeError("configure dashboard", err)
		return 1
	}
	handler, err := dashboard.NewHandler(service)
	if err != nil {
		writeError("configure dashboard HTTP handler", err)
		return 1
	}
	server := &http.Server{
		Addr:              cfg.DashboardAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()
	logger.Info("dashboard starting",
		"version", version,
		"listen_addr", cfg.DashboardAddr,
		"poll_interval", cfg.PollInterval.String(),
		"target_location", cfg.TargetLocation,
		"target_service_group", cfg.TargetGroup,
	)

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("dashboard stopped", "error", err)
			return 1
		}
		return 0
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			logger.Error("dashboard shutdown failed", "error", err)
			return 1
		}
		logger.Info("dashboard stopped")
		return 0
	}
}

func runDashboardHealth(cfg config.Config) int {
	_, port, err := net.SplitHostPort(cfg.DashboardAddr)
	if err != nil {
		writeError("resolve dashboard health address", err)
		return 2
	}
	url := "http://" + net.JoinHostPort("127.0.0.1", port) + "/ready"
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		writeError("create dashboard health request", err)
		return 1
	}
	response, err := (&http.Client{Timeout: cfg.HTTPTimeout}).Do(request)
	if err != nil {
		writeError("dashboard unhealthy", err)
		return 1
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode != http.StatusOK {
		writeError("dashboard unhealthy", fmt.Errorf("readiness endpoint returned %s", response.Status))
		return 1
	}
	return 0
}

func writeError(message string, err error) {
	_ = json.NewEncoder(os.Stderr).Encode(map[string]string{
		"level":   "error",
		"message": message,
		"error":   err.Error(),
	})
}
