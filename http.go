// SPDX-FileCopyrightText: 2026 Kaio Cunha
// SPDX-License-Identifier: MIT-0

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

type requestIDKey struct{}

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// newMux holds the routes so tests do not need a network listener.
func newMux(ready func() bool) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { writeHealth(w, http.StatusOK, "ok\n") })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		// Extend ready with bounded dependency checks when the application needs them.
		if !ready() {
			writeHealth(w, http.StatusServiceUnavailable, "not ready\n")
			return
		}
		writeHealth(w, http.StatusOK, "ok\n")
	})
	return mux
}

func writeHealth(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body)) // A disconnected probe cannot receive another error response.
}

func newHTTPHandler(cfg Config, logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !validRequestID(id) {
			var raw [16]byte
			if _, err := rand.Read(raw[:]); err != nil {
				http.Error(w, "request identifier unavailable", http.StatusServiceUnavailable)
				return
			}
			id = hex.EncodeToString(raw[:])
		}
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id))
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		response := &responseWriter{ResponseWriter: w}
		started := time.Now()
		defer func(ctx context.Context) {
			panicked := recover()
			headersSent := response.status != 0
			panicErr, isError := panicked.(error)
			abort := isError && errors.Is(panicErr, http.ErrAbortHandler)
			if panicked != nil && !abort {
				// Panic values can contain secrets. Record the type and stack only.
				logger.ErrorContext(ctx, "request panic", "request_id", id, "panic_type", fmt.Sprintf("%T", panicked), "stack", string(debug.Stack()))
				if response.status == 0 {
					http.Error(response, "internal server error", http.StatusInternalServerError)
				}
			}
			status := response.status
			if status == 0 {
				status = http.StatusOK
			}
			pattern := r.Pattern
			if pattern == "" {
				pattern = "unmatched"
			}
			attrs := []any{"method", r.Method, "route", pattern, "status", status, "duration_ms", float64(time.Since(started).Microseconds()) / 1000, "request_id", id}
			if traceID, parentSpanID, ok := traceContext(r.Header.Get("Traceparent")); ok {
				attrs = append(attrs, "trace_id", traceID, "parent_span_id", parentSpanID)
			}
			logger.InfoContext(ctx, "request completed", attrs...)
			// A partially written response cannot safely become a 500 response.
			if abort || panicked != nil && headersSent {
				panic(http.ErrAbortHandler)
			}
		}(r.Context())
		if r.ContentLength > cfg.MaxBodyBytes {
			http.Error(response, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = http.MaxBytesReader(response, r.Body, cfg.MaxBodyBytes)
		next.ServeHTTP(response, r)
	})
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

// Unwrap preserves ResponseController support for flushing and hijacking.
func (w *responseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *responseWriter) FlushError() error {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

func validRequestID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, c := range id {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' {
			continue
		}
		return false
	}
	return true
}

// traceContext accepts W3C version 00. These identifiers belong to the caller;
// no server span is created, sampled, or exported by this dependency-free starter.
func traceContext(value string) (string, string, bool) {
	if len(value) != 55 || !strings.HasPrefix(value, "00-") || value[35] != '-' || value[52] != '-' {
		return "", "", false
	}
	for _, part := range []string{value[3:35], value[36:52], value[53:55]} {
		for _, c := range part {
			if c >= '0' && c <= '9' || c >= 'a' && c <= 'f' {
				continue
			}
			return "", "", false
		}
	}
	traceID, spanID := value[3:35], value[36:52]
	if traceID == strings.Repeat("0", 32) || spanID == strings.Repeat("0", 16) {
		return "", "", false
	}
	return traceID, spanID, true
}
