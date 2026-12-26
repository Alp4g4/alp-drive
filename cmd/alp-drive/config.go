package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
)

type Config struct {
	LogLevel slog.Level
}

func loadConfig() (Config, error) {
	var cfg Config
	var errs []error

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
