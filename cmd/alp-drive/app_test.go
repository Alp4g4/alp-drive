package main

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

func TestAppRunStopsWhenContextIsCancelled(t *testing.T) {
	app, err := NewApp(Config{LogLevel: slog.LevelError})
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	defer app.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after the context was cancelled")
	}
}
