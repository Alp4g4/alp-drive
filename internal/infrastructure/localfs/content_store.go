package localfs

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
)

const mimeSniffBytes = 512

type ContentStore struct {
	dir         string
	maxFileSize int64
}

func NewContentStore(dir string, maxFileSize int64) *ContentStore {
	return &ContentStore{dir: dir, maxFileSize: maxFileSize}
}

func (s *ContentStore) StoreContent(ctx context.Context, key string, content io.Reader) (nodeuc.StoredContent, error) {
	path := s.buildContentPath(key)
	file, err := os.Create(path)
	if err != nil {
		return nodeuc.StoredContent{}, fmt.Errorf("creating %s: %w", path, err)
	}

	stored, err := s.writeContent(file, content)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return nodeuc.StoredContent{}, err
	}

	return stored, nil
}

func (s *ContentStore) DeleteContent(ctx context.Context, key string) error {
	if err := os.Remove(s.buildContentPath(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing content %s: %w", key, err)
	}

	return nil
}

func (s *ContentStore) writeContent(dst io.Writer, content io.Reader) (nodeuc.StoredContent, error) {
	buffered := bufio.NewReaderSize(content, mimeSniffBytes)
	head, _ := buffered.Peek(mimeSniffBytes)
	mimeType := http.DetectContentType(head)

	size, err := io.Copy(dst, io.LimitReader(buffered, s.maxFileSize+1))
	if err != nil {
		return nodeuc.StoredContent{}, fmt.Errorf("writing content: %w", err)
	}
	if size > s.maxFileSize {
		return nodeuc.StoredContent{}, nodeuc.ErrFileTooLarge
	}

	return nodeuc.StoredContent{Size: size, MimeType: mimeType}, nil
}

func (s *ContentStore) buildContentPath(key string) string {
	return filepath.Join(s.dir, key)
}
