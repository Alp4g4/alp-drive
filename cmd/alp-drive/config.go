package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr         string
	ShutdownTimeout  time.Duration
	DatabasePath     string
	ContentDir       string
	MaxFileSizeBytes int64
	LogLevel         slog.Level
}

func loadConfig() (Config, error) {
	cfg := Config{
		HTTPAddr:     requireEnv("HTTP_ADDR"),
		DatabasePath: requireEnv("DATABASE_PATH"),
		ContentDir:   requireEnv("CONTENT_DIR"),
	}

	var errs []error

	timeout, err := time.ParseDuration(requireEnv("SHUTDOWN_TIMEOUT"))
	if err != nil || timeout <= 0 {
		errs = append(errs, errors.New("SHUTDOWN_TIMEOUT must be a positive duration, such as 10s"))
	}
	cfg.ShutdownTimeout = timeout

	maxFileSize, err := strconv.ParseInt(requireEnv("MAX_FILE_SIZE_BYTES"), 10, 64)
	if err != nil || maxFileSize <= 0 {
		errs = append(errs, errors.New("MAX_FILE_SIZE_BYTES must be a positive integer, such as 5368709120 (5 GiB)"))
	}
	cfg.MaxFileSizeBytes = maxFileSize

	if err := cfg.LogLevel.UnmarshalText([]byte(requireEnv("LOG_LEVEL"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}

	return cfg, errors.Join(errs...)
}

func requireEnv(key string) string {
	v, ok := os.LookupEnv(key)
	if !ok {
		panic(fmt.Sprintf("missing environment variable %s", key))
	}
	return v
}
