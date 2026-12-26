package main

import (
	"context"
	"fmt"
	"os"
)

type UseCases struct{}

type App struct {
	cfg      Config
	useCases UseCases
	closers  []func() error
}

func NewApp(cfg Config) (*App, error) {
	useCases := UseCases{}

	return &App{cfg: cfg, useCases: useCases}, nil
}

func (a *App) Run(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (a *App) Close() {
	for i := len(a.closers) - 1; i >= 0; i-- {
		if err := a.closers[i](); err != nil {
			fmt.Fprintf(os.Stderr, "closing resource: %v\n", err)
		}
	}
}
