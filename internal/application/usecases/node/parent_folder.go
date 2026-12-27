package node

import (
	"context"
	"fmt"
	"uuid"
)

type folderChecker interface {
	ExistsFolder(ctx context.Context, id uuid.UUID) (bool, error)
}

func ensureParentFolderExists(ctx context.Context, folders folderChecker, parentID *uuid.UUID) error {
	if parentID == nil {
		return nil
	}

	exists, err := folders.ExistsFolder(ctx, *parentID)
	if err != nil {
		return fmt.Errorf("checking parent folder: %w", err)
	}
	if !exists {
		return ErrParentFolderNotFound
	}

	return nil
}
