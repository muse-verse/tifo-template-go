// SPDX-FileCopyrightText: 2026 Kaio Cunha
// SPDX-License-Identifier: MIT-0

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestServerAppliesHTTPBounds(t *testing.T) {
	cfg := testConfig(t)
	app := newApplication(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	srv := app.server(http.NotFoundHandler())
	if srv.ReadHeaderTimeout != cfg.ReadHeaderTimeout || srv.ReadTimeout != cfg.ReadTimeout || srv.WriteTimeout != cfg.WriteTimeout || srv.IdleTimeout != cfg.IdleTimeout || srv.MaxHeaderBytes != cfg.MaxHeaderBytes {
		t.Fatalf("server bounds were not configured: %+v", srv)
	}
}

func TestGracefulShutdownDrainsActiveRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	app := newApplication(testConfig(t), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	stopping := make(chan struct{})
	app.logger = slog.New(slog.NewJSONHandler(writerFunc(func(p []byte) (int, error) {
		if strings.Contains(string(p), `"msg":"stopping"`) {
			close(stopping)
		}
		return len(p), nil
	}), nil))
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusNoContent)
		close(finished)
	})
	result := make(chan error, 1)
	go func() { result <- app.serve(ctx, listener, handler) }()
	response := make(chan error, 1)
	go func() {
		req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil)
		if reqErr != nil {
			response <- reqErr
			return
		}
		client := &http.Client{Timeout: 5 * time.Second}
		res, reqErr := client.Do(req)
		if reqErr == nil {
			reqErr = res.Body.Close()
			if res.StatusCode != http.StatusNoContent {
				reqErr = errors.New("unexpected status")
			}
		}
		response <- reqErr
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not reach the server")
	}
	cancel()
	select {
	case <-stopping:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not start shutdown")
	}
	if app.ready.Load() {
		t.Error("service remains ready while requests drain")
	}
	// The request remains active until the handler is released.
	select {
	case err := <-result:
		t.Fatalf("server stopped before draining the request: %v", err)
	default:
	}
	close(release)
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not finish")
	}
	<-finished
	if err := <-response; err != nil {
		t.Fatal(err)
	}
	if app.ready.Load() {
		t.Error("service remains ready after shutdown")
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestShutdownDeadlineForcesConnectionsClosed(t *testing.T) {
	cfg := testConfig(t)
	cfg.ShutdownTimeout = time.Nanosecond
	app := newApplication(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started, stopped := make(chan struct{}), make(chan struct{})
	handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(stopped)
	})
	result := make(chan error, 1)
	go func() { result <- app.serve(ctx, listener, handler) }()
	response := make(chan struct{})
	go func() {
		defer close(response)
		req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil)
		if reqErr != nil {
			t.Error(reqErr)
			return
		}
		client := &http.Client{Timeout: 5 * time.Second}
		res, reqErr := client.Do(req)
		if reqErr == nil {
			if err := res.Body.Close(); err != nil {
				t.Error(err)
			}
		}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not reach the server")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected a shutdown deadline error, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown deadline was ignored")
	}
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the active request context was not cancelled")
	}
	<-response
}

func TestStartupListenerFailure(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	})
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run(t.Context(), func(key string) string {
		if key == "PORT" {
			return port
		}
		if key == "LOG_FORMAT" {
			return "text"
		}
		return ""
	}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stdout.String(), "service failed") || !strings.Contains(stdout.String(), "service.version=dev") {
		t.Fatalf("listener failure was not reported: code=%d output=%s", code, stdout.String())
	}
}

func TestServeFailureIsReturned(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	app := newApplication(testConfig(t), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err := app.serve(t.Context(), listener, http.NotFoundHandler()); err == nil {
		t.Error("Serve failure was ignored")
	}
	if app.ready.Load() {
		t.Error("failed server remains ready")
	}
}

func TestInvalidStartupConfigurationReturnsFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run(t.Context(), func(name string) string {
		if name == "PORT" {
			return "private-invalid-value"
		}
		return ""
	}, &stdout, &stderr)
	if code != 1 || !bytes.Contains(stderr.Bytes(), []byte("PORT")) || bytes.Contains(stderr.Bytes(), []byte("private-invalid-value")) {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
}
