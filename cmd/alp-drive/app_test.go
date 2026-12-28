package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/Alp4g4/alp-drive/internal/infrastructure/sqlite"
)

func newTestConfig(t *testing.T) Config {
	t.Helper()
	dir := t.TempDir()
	cfg := Config{
		HTTPAddr:         "127.0.0.1:0",
		ShutdownTimeout:  time.Second,
		DatabasePath:     filepath.Join(dir, "test.db"),
		ContentDir:       filepath.Join(dir, "contents"),
		MaxFileSizeBytes: 1 << 20,
		LogLevel:         slog.LevelError,
	}
	applyMigrations(t, cfg.DatabasePath)
	return cfg
}

func applyMigrations(t *testing.T, path string) {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	provider, err := goose.NewProvider(goose.DialectSQLite3, db, os.DirFS("../../internal/infrastructure/sqlite/migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("migrating: %v", err)
	}
}

func TestAppCreatesFolderThenUploadsFileInIt(t *testing.T) {
	cfg := newTestConfig(t)
	app, err := NewApp(cfg)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	defer app.Close()
	handler := app.httpServer.Handler

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/folders", strings.NewReader(`{"name":"Photos"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/folders: status %d, body %s", rec.Code, rec.Body)
	}
	var folder struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &folder); err != nil {
		t.Fatal(err)
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	form.WriteField("parent_id", folder.ID)
	part, _ := form.CreateFormFile("content", "cat.png")
	part.Write([]byte("\x89PNG\r\n\x1a\nimage bytes"))
	form.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/files", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/files: status %d, body %s", rec.Code, rec.Body)
	}
	var file struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		ParentID string `json:"parent_id"`
		MimeType string `json:"mime_type"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &file); err != nil {
		t.Fatal(err)
	}
	if file.Name != "cat.png" || file.ParentID != folder.ID || file.MimeType != "image/png" {
		t.Errorf("file = %+v", file)
	}
	if _, err := os.Stat(filepath.Join(cfg.ContentDir, file.ID)); err != nil {
		t.Errorf("content not stored: %v", err)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/nodes?parent_id="+folder.ID, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"cat.png"`) {
		t.Errorf("GET /api/nodes: status %d, body %s, want the uploaded file", rec.Code, rec.Body)
	}

	for _, body := range []string{`{}`, `{"parent_id":"` + folder.ID + `"}`} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/nodes/"+file.ID+"/move", strings.NewReader(body)))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("POST /api/nodes/{id}/move %s: status %d, body %s", body, rec.Code, rec.Body)
		}
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/api/nodes/"+file.ID, strings.NewReader(`{"name":"dog.png"}`)))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("PATCH /api/nodes/{id}: status %d, body %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/nodes?parent_id="+folder.ID, nil))
	if !strings.Contains(rec.Body.String(), `"name":"dog.png"`) || strings.Contains(rec.Body.String(), `"name":"cat.png"`) {
		t.Errorf("GET /api/nodes: body %s, want the file under its new name only", rec.Body)
	}
	if _, err := os.Stat(filepath.Join(cfg.ContentDir, file.ID)); err != nil {
		t.Errorf("content of the renamed file not stored: %v", err)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/nodes/"+folder.ID, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /api/nodes: status %d, body %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(cfg.ContentDir, file.ID)); !os.IsNotExist(err) {
		t.Errorf("content of the deleted file still stored: %v", err)
	}
}

func TestAppRunStopsWhenContextIsCancelled(t *testing.T) {
	app, err := NewApp(newTestConfig(t))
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
