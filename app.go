// SPDX-FileCopyrightText: 2026 Kaio Cunha
// SPDX-License-Identifier: MIT-0

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
)

type application struct {
	config Config
	logger *slog.Logger
	ready  atomic.Bool
}

func newApplication(cfg Config, logger *slog.Logger) *application {
	return &application{config: cfg, logger: logger}
}

func (app *application) server(handler http.Handler) *http.Server {
	return &http.Server{
		Handler: handler, ReadHeaderTimeout: app.config.ReadHeaderTimeout,
		ReadTimeout: app.config.ReadTimeout, WriteTimeout: app.config.WriteTimeout, IdleTimeout: app.config.IdleTimeout,
		MaxHeaderBytes: app.config.MaxHeaderBytes, ErrorLog: slog.NewLogLogger(app.logger.Handler(), slog.LevelError),
	}
}

func (app *application) run(ctx context.Context) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort("", strconv.Itoa(app.config.Port)))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	return app.serve(ctx, listener, newHTTPHandler(app.config, app.logger, newMux(app.ready.Load)))
}

// serve keeps signal cancellation separate from request contexts: active requests
// can finish during Shutdown, and forced Close cancels them if the deadline expires.
func (app *application) serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	srv := app.server(handler)
	result := make(chan error, 1)
	app.ready.Store(true)
	defer app.ready.Store(false)
	go func() { result <- srv.Serve(listener) }()
	app.logger.InfoContext(ctx, "listening", "addr", listener.Addr().String())
	select {
	case err := <-result:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		app.ready.Store(false)
	}
	app.logger.Info("stopping")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), app.config.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		closeErr := srv.Close()
		serveErr := <-result
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
		return fmt.Errorf("shutdown: %w", errors.Join(err, closeErr, serveErr))
	}
	if err := <-result; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	app.logger.Info("stopped")
	return nil
}
