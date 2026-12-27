package localfs

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
)

func TestStoreContentWritesAndMeasuresContent(t *testing.T) {
	store := NewContentStore(t.TempDir(), 1<<20)
	data := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte("x"), 2000)...)

	stored, err := store.StoreContent(context.Background(), "k", bytes.NewReader(data))
	if err != nil {
		t.Fatalf("StoreContent: %v", err)
	}

	if stored.Size != int64(len(data)) {
		t.Errorf("Size = %d, want %d", stored.Size, len(data))
	}
	if stored.MimeType != "image/png" {
		t.Errorf("MimeType = %q, want image/png", stored.MimeType)
	}
	written, _ := os.ReadFile(store.buildContentPath("k"))
	if !bytes.Equal(written, data) {
		t.Error("written content differs from input")
	}
}

func TestStoreContentAcceptsExactlyMaxSize(t *testing.T) {
	store := NewContentStore(t.TempDir(), 10)

	stored, err := store.StoreContent(context.Background(), "k", strings.NewReader("0123456789"))
	if err != nil {
		t.Fatalf("StoreContent: %v", err)
	}
	if stored.Size != 10 {
		t.Errorf("Size = %d, want 10", stored.Size)
	}
}

func TestStoreContentRejectsTooLargeContentAndRemovesIt(t *testing.T) {
	store := NewContentStore(t.TempDir(), 10)

	_, err := store.StoreContent(context.Background(), "k", strings.NewReader("0123456789A"))
	if !errors.Is(err, nodeuc.ErrFileTooLarge) {
		t.Fatalf("err = %v, want ErrFileTooLarge", err)
	}
	if _, err := os.Stat(store.buildContentPath("k")); !errors.Is(err, os.ErrNotExist) {
		t.Error("too large content was left on disk")
	}
}

func TestDeleteContentIgnoresMissingContent(t *testing.T) {
	store := NewContentStore(t.TempDir(), 10)

	if err := store.DeleteContent(context.Background(), "missing"); err != nil {
		t.Fatalf("DeleteContent: %v", err)
	}
}

type brokenReader struct {
	sent bool
}

func (r *brokenReader) Read(p []byte) (int, error) {
	if r.sent {
		return 0, errConnectionLost
	}
	r.sent = true
	return copy(p, "partial content"), nil
}

var errConnectionLost = errors.New("connection lost")

func TestStoreContentRemovesPartialContentWhenReadingFails(t *testing.T) {
	store := NewContentStore(t.TempDir(), 1<<20)

	_, err := store.StoreContent(context.Background(), "k", &brokenReader{})
	if !errors.Is(err, errConnectionLost) {
		t.Fatalf("err = %v, want errConnectionLost", err)
	}
	if _, err := os.Stat(store.buildContentPath("k")); !errors.Is(err, os.ErrNotExist) {
		t.Error("partial content was left on disk")
	}
}

func TestStoreContentFailsWhenDirectoryIsMissing(t *testing.T) {
	store := NewContentStore(filepath.Join(t.TempDir(), "missing"), 1<<20)

	if _, err := store.StoreContent(context.Background(), "k", strings.NewReader("x")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want os.ErrNotExist", err)
	}
}

func TestStoreContentAcceptsEmptyContent(t *testing.T) {
	store := NewContentStore(t.TempDir(), 1<<20)

	stored, err := store.StoreContent(context.Background(), "k", strings.NewReader(""))
	if err != nil {
		t.Fatalf("StoreContent: %v", err)
	}
	if stored.Size != 0 || stored.MimeType != "text/plain; charset=utf-8" {
		t.Errorf("stored = %+v, want 0 bytes of text/plain", stored)
	}
}
