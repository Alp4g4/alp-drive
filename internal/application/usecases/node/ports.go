package node

import (
	"context"
	"io"
)

type StoredContent struct {
	Size     int64
	MimeType string
}

type contentStorer interface {
	StoreContent(ctx context.Context, key string, content io.Reader) (StoredContent, error)
}

type contentDeleter interface {
	DeleteContent(ctx context.Context, key string) error
}

type contentStorerDeleter interface {
	contentStorer
	contentDeleter
}
