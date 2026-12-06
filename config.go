// SPDX-FileCopyrightText: 2026 Kaio Cunha
// SPDX-License-Identifier: MIT-0

package main

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// Config contains validated startup configuration.
type Config struct {
	Port              int
	LogLevel          slog.Level
	LogFormat         string
	ServiceName       string
	ShutdownTimeout   time.Duration
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	MaxHeaderBytes    int
	MaxBodyBytes      int64
}

func loadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port: 8080, LogLevel: slog.LevelInfo, LogFormat: "json", ServiceName: "service",
		ShutdownTimeout: 10 * time.Second, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 1 << 20, MaxBodyBytes: 1 << 20,
	}
	if value := getenv("PORT"); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, errors.New("PORT must be an integer between 1 and 65535")
		}
		cfg.Port = port
	}
	if value := getenv("LOG_LEVEL"); value != "" {
		switch strings.ToLower(value) {
		case "debug":
			cfg.LogLevel = slog.LevelDebug
		case "info":
			cfg.LogLevel = slog.LevelInfo
		case "warn":
			cfg.LogLevel = slog.LevelWarn
		case "error":
			cfg.LogLevel = slog.LevelError
		default:
			return Config{}, errors.New("LOG_LEVEL must be debug, info, warn, or error")
		}
	}
	if value := getenv("LOG_FORMAT"); value != "" {
		if value != "json" && value != "text" {
			return Config{}, errors.New("LOG_FORMAT must be json or text")
		}
		cfg.LogFormat = value
	}
	if value := getenv("SERVICE_NAME"); value != "" {
		cfg.ServiceName = value
	}
	for _, setting := range []struct {
		name   string
		target *time.Duration
	}{
		{"SHUTDOWN_TIMEOUT", &cfg.ShutdownTimeout},
		{"HTTP_READ_HEADER_TIMEOUT", &cfg.ReadHeaderTimeout},
		{"HTTP_READ_TIMEOUT", &cfg.ReadTimeout},
		{"HTTP_WRITE_TIMEOUT", &cfg.WriteTimeout},
		{"HTTP_IDLE_TIMEOUT", &cfg.IdleTimeout},
	} {
		if value := getenv(setting.name); value != "" {
			duration, err := time.ParseDuration(value)
			if err != nil || duration <= 0 {
				return Config{}, fmt.Errorf("%s must be a positive Go duration, such as 5s", setting.name)
			}
			*setting.target = duration
		}
	}
	if cfg.ReadHeaderTimeout > cfg.ReadTimeout {
		return Config{}, errors.New("HTTP_READ_HEADER_TIMEOUT must not exceed HTTP_READ_TIMEOUT")
	}
	if value := getenv("HTTP_MAX_HEADER_BYTES"); value != "" {
		size, err := strconv.Atoi(value)
		if err != nil || size <= 0 {
			return Config{}, errors.New("HTTP_MAX_HEADER_BYTES must be a positive integer")
		}
		cfg.MaxHeaderBytes = size
	}
	if value := getenv("HTTP_MAX_BODY_BYTES"); value != "" {
		size, err := strconv.ParseInt(value, 10, 64)
		if err != nil || size <= 0 {
			return Config{}, errors.New("HTTP_MAX_BODY_BYTES must be a positive integer")
		}
		cfg.MaxBodyBytes = size
	}
	return cfg, nil
}
