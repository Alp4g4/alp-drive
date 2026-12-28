package node

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type nodeFinder interface {
	ExistsNode(ctx context.Context, id uuid.UUID) (bool, error)
	GetNode(ctx context.Context, id uuid.UUID) (node.Node, error)
}

func findNode(ctx context.Context, nodes nodeFinder, id uuid.UUID) (node.Node, error) {
	zero := node.Node{}

	exists, err := nodes.ExistsNode(ctx, id)
	if err != nil {
		return zero, fmt.Errorf("checking node %s: %w", id, err)
	}
	if !exists {
		return zero, ErrNodeNotFound
	}

	found, err := nodes.GetNode(ctx, id)
	if err != nil {
		return zero, fmt.Errorf("loading node %s: %w", id, err)
	}

	return found, nil
}
