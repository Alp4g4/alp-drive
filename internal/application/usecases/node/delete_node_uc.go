package node

import (
	"context"
	"errors"
	"fmt"
	"uuid"
)

type deleteNodeRepository interface {
	ExistsNode(ctx context.Context, id uuid.UUID) (bool, error)
	DeleteNodeTree(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error)
}

type DeleteNodeUC struct {
	nodes    deleteNodeRepository
	contents contentDeleter
}

func NewDeleteNodeUC(nodes deleteNodeRepository, contents contentDeleter) *DeleteNodeUC {
	return &DeleteNodeUC{nodes: nodes, contents: contents}
}

type DeleteNodeInput struct {
	ID uuid.UUID
}

// Execute deletes the rows first and the contents after: a crash in between leaves
// invisible orphan contents, where the reverse would leave listed files without content.
func (uc *DeleteNodeUC) Execute(ctx context.Context, input DeleteNodeInput) error {
	exists, err := uc.nodes.ExistsNode(ctx, input.ID)
	if err != nil {
		return fmt.Errorf("checking node %s: %w", input.ID, err)
	}
	if !exists {
		return ErrNodeNotFound
	}

	fileIDs, err := uc.nodes.DeleteNodeTree(ctx, input.ID)
	if err != nil {
		return fmt.Errorf("deleting node %s: %w", input.ID, err)
	}

	return uc.deleteContents(ctx, fileIDs)
}

func (uc *DeleteNodeUC) deleteContents(ctx context.Context, fileIDs []uuid.UUID) error {
	var failures []error
	for _, id := range fileIDs {
		if err := uc.contents.DeleteContent(ctx, id.String()); err != nil {
			failures = append(failures, fmt.Errorf("deleting content of file %s: %w", id, err))
		}
	}

	return errors.Join(failures...)
}
