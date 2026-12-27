package node

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/application/ports/clock"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type moveNodeRepository interface {
	folderChecker
	ExistsNode(ctx context.Context, id uuid.UUID) (bool, error)
	ExistsNodeByName(ctx context.Context, parentID *uuid.UUID, name node.Name) (bool, error)
	GetNode(ctx context.Context, id uuid.UUID) (node.Node, error)
	IsNodeInSubtree(ctx context.Context, rootID, id uuid.UUID) (bool, error)
	MoveNode(ctx context.Context, id uuid.UUID, parentID *uuid.UUID, updatedAt time.Time) error
}

type MoveNodeUC struct {
	nodes moveNodeRepository
	clock clock.Clock
}

func NewMoveNodeUC(nodes moveNodeRepository, clk clock.Clock) *MoveNodeUC {
	return &MoveNodeUC{nodes: nodes, clock: clk}
}

type MoveNodeInput struct {
	ID       uuid.UUID
	ParentID *uuid.UUID
}

func (uc *MoveNodeUC) Execute(ctx context.Context, input MoveNodeInput) error {
	moved, err := uc.findNode(ctx, input.ID)
	if err != nil {
		return err
	}
	if isSameParent(moved.ParentID, input.ParentID) {
		return nil
	}

	if err := uc.ensureFolderAcceptsNode(ctx, input.ParentID, moved); err != nil {
		return err
	}

	if err := uc.nodes.MoveNode(ctx, moved.ID, input.ParentID, uc.clock.Now()); err != nil {
		return fmt.Errorf("moving node %s: %w", moved.ID, err)
	}

	return nil
}

func (uc *MoveNodeUC) findNode(ctx context.Context, id uuid.UUID) (node.Node, error) {
	zero := node.Node{}

	exists, err := uc.nodes.ExistsNode(ctx, id)
	if err != nil {
		return zero, fmt.Errorf("checking node %s: %w", id, err)
	}
	if !exists {
		return zero, ErrNodeNotFound
	}

	found, err := uc.nodes.GetNode(ctx, id)
	if err != nil {
		return zero, fmt.Errorf("loading node %s: %w", id, err)
	}

	return found, nil
}

func (uc *MoveNodeUC) ensureFolderAcceptsNode(ctx context.Context, folderID *uuid.UUID, moved node.Node) error {
	if err := ensureParentFolderExists(ctx, uc.nodes, folderID); err != nil {
		return err
	}

	if err := uc.ensureFolderIsOutsideNode(ctx, folderID, moved.ID); err != nil {
		return err
	}

	taken, err := uc.nodes.ExistsNodeByName(ctx, folderID, moved.Name)
	if err != nil {
		return fmt.Errorf("checking name availability: %w", err)
	}
	if taken {
		return ErrNameAlreadyTaken
	}

	return nil
}

func (uc *MoveNodeUC) ensureFolderIsOutsideNode(ctx context.Context, folderID *uuid.UUID, nodeID uuid.UUID) error {
	if folderID == nil {
		return nil
	}

	inside, err := uc.nodes.IsNodeInSubtree(ctx, nodeID, *folderID)
	if err != nil {
		return fmt.Errorf("checking subtree of node %s: %w", nodeID, err)
	}
	if inside {
		return ErrFolderMovedIntoItself
	}

	return nil
}

func isSameParent(current, target *uuid.UUID) bool {
	if current == nil || target == nil {
		return current == target
	}

	return *current == *target
}
