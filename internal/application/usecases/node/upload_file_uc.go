package node

import (
	"context"
	"errors"
	"fmt"
	"io"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/application/ports/clock"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type uploadFileRepository interface {
	folderChecker
	ExistsNodeByName(ctx context.Context, parentID *uuid.UUID, name node.Name) (bool, error)
	CreateFile(ctx context.Context, file node.File) error
}

type UploadFileUC struct {
	files    uploadFileRepository
	contents contentStorerDeleter
	clock    clock.Clock
}

func NewUploadFileUC(files uploadFileRepository, contents contentStorerDeleter, clk clock.Clock) *UploadFileUC {
	return &UploadFileUC{files: files, contents: contents, clock: clk}
}

type UploadFileInput struct {
	Name     string
	ParentID *uuid.UUID
	Content  io.Reader
}

func (uc *UploadFileUC) Execute(ctx context.Context, input UploadFileInput) (node.File, error) {
	zero := node.File{}

	name, err := node.ParseName(input.Name)
	if err != nil {
		return zero, err
	}

	if err := ensureParentFolderExists(ctx, uc.files, input.ParentID); err != nil {
		return zero, err
	}

	taken, err := uc.files.ExistsNodeByName(ctx, input.ParentID, name)
	if err != nil {
		return zero, fmt.Errorf("checking name availability: %w", err)
	}
	if taken {
		return zero, ErrNameAlreadyTaken
	}

	id := uuid.NewV7()
	stored, err := uc.contents.StoreContent(ctx, id.String(), input.Content)
	if err != nil {
		return zero, fmt.Errorf("storing content: %w", err)
	}

	now := uc.clock.Now()
	file := node.File{
		ID:        id,
		Name:      name,
		ParentID:  input.ParentID,
		CreatedAt: now,
		UpdatedAt: now,
		Size:      stored.Size,
		MimeType:  stored.MimeType,
	}

	if err := uc.files.CreateFile(ctx, file); err != nil {
		createErr := fmt.Errorf("creating file: %w", err)
		if deleteErr := uc.contents.DeleteContent(ctx, id.String()); deleteErr != nil {
			return zero, errors.Join(createErr, fmt.Errorf("deleting orphan content: %w", deleteErr))
		}
		return zero, createErr
	}

	return file, nil
}
