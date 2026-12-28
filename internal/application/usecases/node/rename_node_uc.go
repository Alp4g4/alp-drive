package node

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/application/ports/clock"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type renameNodeRepository interface {
	ExistsNode(ctx context.Context, id uuid.UUID) (bool, error)
	ExistsNodeByName(ctx context.Context, parentID *uuid.UUID, name node.Name) (bool, error)
	GetNode(ctx context.Context, id uuid.UUID) (node.Node, error)
	UpdateNode(ctx context.Context, updated node.Node) error
}

type RenameNodeUC struct {
	nodes renameNodeRepository
	clock clock.Clock
}

func NewRenameNodeUC(nodes renameNodeRepository, clk clock.Clock) *RenameNodeUC {
	return &RenameNodeUC{nodes: nodes, clock: clk}
}

type RenameNodeInput struct {
	ID   uuid.UUID
	Name string
}

func (uc *RenameNodeUC) Execute(ctx context.Context, input RenameNodeInput) error {
	name, err := node.ParseName(input.Name)
	if err != nil {
		return err
	}

	renamed, err := findNode(ctx, uc.nodes, input.ID)
	if err != nil {
		return err
	}
	if renamed.Name == name {
		return nil
	}

	taken, err := uc.nodes.ExistsNodeByName(ctx, renamed.ParentID, name)
	if err != nil {
		return fmt.Errorf("checking name availability: %w", err)
	}
	if taken {
		return ErrNameAlreadyTaken
	}

	renamed.Name = name
	renamed.UpdatedAt = uc.clock.Now()
	if err := uc.nodes.UpdateNode(ctx, renamed); err != nil {
		return fmt.Errorf("renaming node %s: %w", renamed.ID, err)
	}

	return nil
}
