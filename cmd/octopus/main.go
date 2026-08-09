package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/egorovli/octopus/internal/collector"
	"github.com/egorovli/octopus/internal/config"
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
	if command != "run" && command != "health" && command != "export" {
		fmt.Fprintf(os.Stderr, "usage: %s [run|health|export|version]\n", os.Args[0])
		return 2
	}

	cfg, err := config.Load()
	if err != nil {
		writeError("invalid configuration", err)
		return 2
	}

	ctx := context.Background()
	database, err := store.Open(ctx, cfg.DatabasePath)
	if err != nil {
		writeError("open database", err)
		return 1
	}
	defer database.Close()

	switch command {
	case "run":
		return runCollector(cfg, database)
	case "health":
		return runHealth(ctx, cfg, database)
	case "export":
		if err := database.ExportCSV(ctx, os.Stdout); err != nil {
			writeError("export data", err)
			return 1
		}
		return 0
	default:
		return 2
	}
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

func writeError(message string, err error) {
	_ = json.NewEncoder(os.Stderr).Encode(map[string]string{
		"level":   "error",
		"message": message,
		"error":   err.Error(),
	})
}
