// SPDX-FileCopyrightText: 2026 Kaio Cunha
// SPDX-License-Identifier: MIT-0

// Command service is the golden-path HTTP service that tifo app init generates.
// It serves /healthz and /readyz and shuts down on SIGINT or SIGTERM.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

// version is set by make build or the container build.
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Getenv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, getenv func(string) string, stdout, stderr io.Writer) int {
	cfg, err := loadConfig(getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "configuration error: %s\n", err)
		return 1
	}
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	var handler slog.Handler = slog.NewJSONHandler(stdout, opts)
	if cfg.LogFormat == "text" {
		handler = slog.NewTextHandler(stdout, opts)
	}
	logger := slog.New(handler).With("service.name", cfg.ServiceName, "service.version", version)
	if err := newApplication(cfg, logger).run(ctx); err != nil {
		logger.ErrorContext(ctx, "service failed", "error", err)
		return 1
	}
	return 0
}
