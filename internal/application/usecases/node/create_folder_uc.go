package node

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/application/ports/clock"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type createFolderRepository interface {
	folderChecker
	ExistsNodeByName(ctx context.Context, parentID *uuid.UUID, name node.Name) (bool, error)
	CreateFolder(ctx context.Context, folder node.Folder) error
}

type CreateFolderUC struct {
	folders createFolderRepository
	clock   clock.Clock
}

func NewCreateFolderUC(folders createFolderRepository, clk clock.Clock) *CreateFolderUC {
	return &CreateFolderUC{folders: folders, clock: clk}
}

type CreateFolderInput struct {
	Name     string
	ParentID *uuid.UUID
}

func (uc *CreateFolderUC) Execute(ctx context.Context, input CreateFolderInput) (node.Folder, error) {
	zero := node.Folder{}

	name, err := node.ParseName(input.Name)
	if err != nil {
		return zero, err
	}

	if err := ensureParentFolderExists(ctx, uc.folders, input.ParentID); err != nil {
		return zero, err
	}

	taken, err := uc.folders.ExistsNodeByName(ctx, input.ParentID, name)
	if err != nil {
		return zero, fmt.Errorf("checking name availability: %w", err)
	}
	if taken {
		return zero, ErrNameAlreadyTaken
	}

	now := uc.clock.Now()
	folder := node.Folder{
		ID:        uuid.NewV7(),
		Name:      name,
		ParentID:  input.ParentID,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := uc.folders.CreateFolder(ctx, folder); err != nil {
		return zero, fmt.Errorf("creating folder: %w", err)
	}

	return folder, nil
}
