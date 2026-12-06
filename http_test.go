// SPDX-FileCopyrightText: 2026 Kaio Cunha
// SPDX-License-Identifier: MIT-0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	cfg, err := loadConfig(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestHealthContracts(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		ready        bool
		code         int
		body         string
	}{
		{"GET", "/healthz", false, 200, "ok\n"},
		{"GET", "/readyz", true, 200, "ok\n"},
		{"GET", "/readyz", false, 503, "not ready\n"},
		{"POST", "/healthz", true, 405, "Method Not Allowed\n"},
		{"POST", "/readyz", true, 405, "Method Not Allowed\n"},
		{"GET", "/unknown", true, 404, "404 page not found\n"},
	} {
		t.Run(tc.method+tc.path+http.StatusText(tc.code), func(t *testing.T) {
			h := newHTTPHandler(testConfig(t), slog.New(slog.NewJSONHandler(io.Discard, nil)), newMux(func() bool { return tc.ready }))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil))
			if rec.Code != tc.code || rec.Body.String() != tc.body {
				t.Fatalf("got %d %q, want %d %q", rec.Code, rec.Body.String(), tc.code, tc.body)
			}
		})
	}
}

func TestRequestLoggingAndCorrelation(t *testing.T) {
	var logs bytes.Buffer
	var id string
	key := testContextKey{}
	h := newHTTPHandler(testConfig(t), slog.New(slog.NewJSONHandler(&logs, nil)), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id = requestID(r.Context())
		if r.Context().Value(key) != "preserved" {
			t.Error("request context was replaced")
		}
		w.WriteHeader(http.StatusCreated)
	}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/secret-path?token=private-query", nil)
	req = req.WithContext(context.WithValue(req.Context(), key, "preserved"))
	req.Header.Set("Authorization", "Bearer private-auth")
	req.Header.Set("X-Request-ID", "client-id-123")
	req.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if id != "client-id-123" || rec.Header().Get("X-Request-ID") != id {
		t.Fatalf("correlation was lost: context=%q header=%q", id, rec.Header().Get("X-Request-ID"))
	}
	var entry map[string]any
	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["status"] != float64(201) || entry["request_id"] != id || entry["trace_id"] != "4bf92f3577b34da6a3ce929d0e0e4736" || entry["parent_span_id"] != "00f067aa0ba902b7" || entry["duration_ms"] == nil {
		t.Fatalf("missing request metadata: %s", logs.String())
	}
	for _, value := range []string{"private-query", "private-auth", "secret-path"} {
		if strings.Contains(logs.String(), value) {
			t.Fatalf("request data leaked: %s", logs.String())
		}
	}
}

func TestRequestIDValidation(t *testing.T) {
	for _, value := range []string{"", "invalid id", strings.Repeat("x", 129)} {
		t.Run(value, func(t *testing.T) {
			h := newHTTPHandler(testConfig(t), slog.New(slog.NewJSONHandler(io.Discard, nil)), newMux(func() bool { return true }))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)
			req.Header.Set("X-Request-ID", value)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			id := rec.Header().Get("X-Request-ID")
			if len(id) != 32 || id == value {
				t.Fatalf("expected a generated identifier, got %q", id)
			}
		})
	}
}

func TestBodySizeLimit(t *testing.T) {
	cfg := testConfig(t)
	cfg.MaxBodyBytes = 4
	h := newHTTPHandler(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.Copy(io.Discard, r.Body)
		if err != nil {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tc := range []struct {
		body    string
		chunked bool
		code    int
	}{
		{"1234", false, 204}, {"12345", false, 413}, {"12345", true, 413},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tc.body))
		if tc.chunked {
			req.ContentLength = -1
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.code {
			t.Fatalf("body length=%d chunked=%v: got %d, want %d", len(tc.body), tc.chunked, rec.Code, tc.code)
		}
	}
}

func TestPanicRecoveryDoesNotExposeSensitiveValues(t *testing.T) {
	var logs bytes.Buffer
	h := newHTTPHandler(testConfig(t), slog.New(slog.NewJSONHandler(&logs, nil)), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("private-panic-value")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if rec.Code != 500 || strings.Contains(rec.Body.String()+logs.String(), "private-panic-value") || !strings.Contains(logs.String(), "stack") {
		t.Fatalf("unsafe panic recovery: response=%d %q log=%s", rec.Code, rec.Body.String(), logs.String())
	}
}

func TestInvalidTraceparentIsNotLogged(t *testing.T) {
	for _, value := range []string{"private-value", "00-00000000000000000000000000000000-0000000000000000-01", "00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01"} {
		var logs bytes.Buffer
		h := newHTTPHandler(testConfig(t), slog.New(slog.NewJSONHandler(&logs, nil)), newMux(func() bool { return true }))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil)
		req.Header.Set("Traceparent", value)
		h.ServeHTTP(httptest.NewRecorder(), req)
		if strings.Contains(logs.String(), "trace_id") || strings.Contains(logs.String(), value) {
			t.Fatalf("invalid trace context was logged: %s", logs.String())
		}
	}
}

func TestResponseControllerFlushRecordsStatus(t *testing.T) {
	var logs bytes.Buffer
	h := newHTTPHandler(testConfig(t), slog.New(slog.NewJSONHandler(&logs, nil)), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if !rec.Flushed || !strings.Contains(logs.String(), `"status":200`) {
		t.Fatalf("flushing or status was lost: flushed=%v log=%s", rec.Flushed, logs.String())
	}
}

func TestPanicAfterHeadersAbortsTheResponse(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var logs bytes.Buffer
			h := newHTTPHandler(testConfig(t), slog.New(slog.NewJSONHandler(&logs, nil)), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				panic("private-panic-value")
			}))
			defer func() {
				got, ok := recover().(error)
				if !ok || !errors.Is(got, http.ErrAbortHandler) {
					t.Errorf("expected ErrAbortHandler after headers, got %v", got)
				}
			}()
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		})
	}
}

type testContextKey struct{}

func TestRequestLogPreservesSwitchingProtocolsStatus(t *testing.T) {
	var logs bytes.Buffer
	h := newHTTPHandler(testConfig(t), slog.New(slog.NewJSONHandler(&logs, nil)), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusSwitchingProtocols)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if !strings.Contains(logs.String(), `"status":101`) {
		t.Fatalf("the final 101 response status was lost: %s", logs.String())
	}
}
