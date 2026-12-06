// SPDX-FileCopyrightText: 2026 Kaio Cunha
// SPDX-License-Identifier: MIT-0

package main

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestConfigDefaults(t *testing.T) {
	cfg, err := loadConfig(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 8080 || cfg.LogLevel != slog.LevelInfo || cfg.LogFormat != "json" || cfg.ServiceName != "service" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.ShutdownTimeout != 10*time.Second || cfg.ReadHeaderTimeout != 5*time.Second || cfg.ReadTimeout != 15*time.Second || cfg.WriteTimeout != 30*time.Second || cfg.IdleTimeout != time.Minute {
		t.Fatalf("unexpected timeout defaults: %+v", cfg)
	}
	if cfg.MaxHeaderBytes != 1<<20 || cfg.MaxBodyBytes != 1<<20 {
		t.Fatalf("unexpected size defaults: %+v", cfg)
	}
}

func TestConfigOverrides(t *testing.T) {
	env := map[string]string{
		"PORT": "9090", "LOG_LEVEL": "debug", "LOG_FORMAT": "text", "SERVICE_NAME": "example",
		"SHUTDOWN_TIMEOUT": "3s", "HTTP_READ_HEADER_TIMEOUT": "2s", "HTTP_READ_TIMEOUT": "4s",
		"HTTP_WRITE_TIMEOUT": "6s", "HTTP_IDLE_TIMEOUT": "8s", "HTTP_MAX_HEADER_BYTES": "4096", "HTTP_MAX_BODY_BYTES": "1024",
	}
	cfg, err := loadConfig(func(key string) string { return env[key] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9090 || cfg.LogLevel != slog.LevelDebug || cfg.LogFormat != "text" || cfg.ServiceName != "example" || cfg.ShutdownTimeout != 3*time.Second || cfg.ReadHeaderTimeout != 2*time.Second || cfg.ReadTimeout != 4*time.Second || cfg.WriteTimeout != 6*time.Second || cfg.IdleTimeout != 8*time.Second || cfg.MaxHeaderBytes != 4096 || cfg.MaxBodyBytes != 1024 {
		t.Fatalf("overrides were not applied: %+v", cfg)
	}
}

func TestConfigInvalidValuesDoNotRevealTheirContents(t *testing.T) {
	for _, key := range []string{"PORT", "LOG_LEVEL", "LOG_FORMAT", "SHUTDOWN_TIMEOUT", "HTTP_READ_HEADER_TIMEOUT", "HTTP_READ_TIMEOUT", "HTTP_WRITE_TIMEOUT", "HTTP_IDLE_TIMEOUT", "HTTP_MAX_HEADER_BYTES", "HTTP_MAX_BODY_BYTES"} {
		t.Run(key, func(t *testing.T) {
			const secret = "private-invalid-value"
			_, err := loadConfig(func(name string) string {
				if name == key {
					return secret
				}
				return ""
			})
			if err == nil || !strings.Contains(err.Error(), key) || strings.Contains(err.Error(), secret) {
				t.Fatalf("expected a safe error naming %s, got %v", key, err)
			}
		})
	}
}

func TestConfigBoundaries(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		valid      bool
	}{
		{"PORT", "1", true},
		{"PORT", "65535", true},
		{"PORT", "0", false},
		{"PORT", "65536", false},
		{"HTTP_MAX_BODY_BYTES", "1", true},
		{"HTTP_MAX_BODY_BYTES", "0", false},
		{"HTTP_MAX_BODY_BYTES", "-1", false},
		{"HTTP_MAX_HEADER_BYTES", "0", false},
		{"HTTP_MAX_HEADER_BYTES", "999999999999999999999", false},
		{"SHUTDOWN_TIMEOUT", "1ms", true},
		{"SHUTDOWN_TIMEOUT", "0s", false},
		{"HTTP_IDLE_TIMEOUT", "-1s", false},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			_, err := loadConfig(func(key string) string {
				if key == tc.key {
					return tc.value
				}
				return ""
			})
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, err=%v", tc.valid, err)
			}
		})
	}
}

func TestConfigRejectsHeaderTimeoutLongerThanReadTimeout(t *testing.T) {
	_, err := loadConfig(func(key string) string {
		if key == "HTTP_READ_TIMEOUT" {
			return "1s"
		}
		return ""
	})
	if err == nil || !strings.Contains(err.Error(), "HTTP_READ_HEADER_TIMEOUT") {
		t.Fatalf("expected incompatible timeout error, got %v", err)
	}
}
