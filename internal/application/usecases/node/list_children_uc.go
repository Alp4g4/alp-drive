package node

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

const (
	defaultChildrenLimit = 100
	maxChildrenLimit     = 1000
)

type ChildrenQuery struct {
	ParentID *uuid.UUID
	AfterID  *uuid.UUID
	Limit    int64
}

type Children struct {
	Folders []node.Folder
	Files   []node.File
}

type listChildrenRepository interface {
	folderChecker
	ListChildren(ctx context.Context, query ChildrenQuery) (Children, error)
}

type ListChildrenUC struct {
	nodes listChildrenRepository
}

func NewListChildrenUC(nodes listChildrenRepository) *ListChildrenUC {
	return &ListChildrenUC{nodes: nodes}
}

type ListChildrenInput struct {
	ParentID *uuid.UUID
	Cursor   *uuid.UUID
	Limit    int64
}

type ChildrenPage struct {
	Children
	NextCursor *uuid.UUID
}

func (uc *ListChildrenUC) Execute(ctx context.Context, input ListChildrenInput) (ChildrenPage, error) {
	zero := ChildrenPage{}

	if err := ensureParentFolderExists(ctx, uc.nodes, input.ParentID); err != nil {
		return zero, err
	}

	limit := clampChildrenLimit(input.Limit)
	children, err := uc.nodes.ListChildren(ctx, ChildrenQuery{
		ParentID: input.ParentID,
		AfterID:  input.Cursor,
		Limit:    limit + 1,
	})
	if err != nil {
		return zero, fmt.Errorf("listing children: %w", err)
	}

	return paginateChildren(children, limit), nil
}

func clampChildrenLimit(limit int64) int64 {
	switch {
	case limit <= 0:
		return defaultChildrenLimit
	case limit > maxChildrenLimit:
		return maxChildrenLimit
	default:
		return limit
	}
}

// One node more than the limit was asked for: when it came back, there is a
// next page, and it starts after the last node kept.
func paginateChildren(children Children, limit int64) ChildrenPage {
	if int64(len(children.Folders)+len(children.Files)) <= limit {
		return ChildrenPage{Children: children}
	}

	if len(children.Files) > 0 {
		children.Files = children.Files[:len(children.Files)-1]
	} else {
		children.Folders = children.Folders[:len(children.Folders)-1]
	}

	return ChildrenPage{Children: children, NextCursor: findLastID(children)}
}

func findLastID(children Children) *uuid.UUID {
	if len(children.Files) > 0 {
		return &children.Files[len(children.Files)-1].ID
	}
	if len(children.Folders) > 0 {
		return &children.Folders[len(children.Folders)-1].ID
	}
	return nil
}
