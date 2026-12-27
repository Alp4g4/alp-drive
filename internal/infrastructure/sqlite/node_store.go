package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"uuid"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
	"github.com/Alp4g4/alp-drive/internal/infrastructure/sqlite/sqlcgen"
)

const (
	kindFolder = "folder"
	kindFile   = "file"
)

type NodeStore struct {
	db      *sql.DB
	queries *sqlcgen.Queries
}

func NewNodeStore(db *sql.DB) *NodeStore {
	return &NodeStore{db: db, queries: sqlcgen.New(db)}
}

func (s *NodeStore) ExistsFolder(ctx context.Context, id uuid.UUID) (bool, error) {
	exists, err := s.queries.ExistsNodeOfKind(ctx, sqlcgen.ExistsNodeOfKindParams{ID: id, Kind: kindFolder})
	if err != nil {
		return false, fmt.Errorf("checking folder %s: %w", id, err)
	}

	return exists, nil
}

func (s *NodeStore) ExistsNodeByName(ctx context.Context, parentID *uuid.UUID, name node.Name) (bool, error) {
	exists, err := s.queries.ExistsNodeByParentAndName(ctx, sqlcgen.ExistsNodeByParentAndNameParams{ParentID: parentID, Name: name})
	if err != nil {
		return false, fmt.Errorf("checking node name %q: %w", name, err)
	}

	return exists, nil
}

func (s *NodeStore) CreateFolder(ctx context.Context, folder node.Folder) error {
	err := s.queries.CreateNode(ctx, sqlcgen.CreateNodeParams{
		ID:        folder.ID,
		Kind:      kindFolder,
		Name:      folder.Name,
		ParentID:  folder.ParentID,
		CreatedAt: folder.CreatedAt,
		UpdatedAt: folder.UpdatedAt,
	})
	if err != nil {
		return fmt.Errorf("inserting folder %s: %w", folder.ID, err)
	}

	return nil
}

func (s *NodeStore) CreateFile(ctx context.Context, file node.File) error {
	err := s.queries.CreateNode(ctx, sqlcgen.CreateNodeParams{
		ID:        file.ID,
		Kind:      kindFile,
		Name:      file.Name,
		ParentID:  file.ParentID,
		SizeBytes: &file.Size,
		MimeType:  &file.MimeType,
		CreatedAt: file.CreatedAt,
		UpdatedAt: file.UpdatedAt,
	})
	if err != nil {
		return fmt.Errorf("inserting file %s: %w", file.ID, err)
	}

	return nil
}

func (s *NodeStore) ListChildren(ctx context.Context, query nodeuc.ChildrenQuery) (nodeuc.Children, error) {
	rows, err := s.listNodes(ctx, query)
	if err != nil {
		return nodeuc.Children{}, fmt.Errorf("selecting children of %v: %w", query.ParentID, err)
	}

	return toChildren(rows)
}

func (s *NodeStore) listNodes(ctx context.Context, query nodeuc.ChildrenQuery) ([]sqlcgen.Node, error) {
	if query.AfterID == nil {
		return s.queries.ListNodesByParent(ctx, sqlcgen.ListNodesByParentParams{
			ParentID:   query.ParentID,
			LimitCount: query.Limit,
		})
	}

	return s.queries.ListNodesByParentAfter(ctx, sqlcgen.ListNodesByParentAfterParams{
		ParentID:   query.ParentID,
		AfterID:    *query.AfterID,
		LimitCount: query.Limit,
	})
}

func toChildren(rows []sqlcgen.Node) (nodeuc.Children, error) {
	var children nodeuc.Children
	for _, row := range rows {
		common := toNode(row)

		switch row.Kind {
		case kindFolder:
			children.Folders = append(children.Folders, node.Folder{Node: common})
		case kindFile:
			if row.SizeBytes == nil || row.MimeType == nil {
				return nodeuc.Children{}, fmt.Errorf("file %s has no size or mime type", row.ID)
			}
			children.Files = append(children.Files, node.File{Node: common, Size: *row.SizeBytes, MimeType: *row.MimeType})
		default:
			return nodeuc.Children{}, fmt.Errorf("node %s has an unknown kind %q", row.ID, row.Kind)
		}
	}

	return children, nil
}

func toNode(row sqlcgen.Node) node.Node {
	return node.Node{
		ID:        row.ID,
		Name:      row.Name,
		ParentID:  row.ParentID,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func (s *NodeStore) GetNode(ctx context.Context, id uuid.UUID) (node.Node, error) {
	row, err := s.queries.GetNode(ctx, id)
	if err != nil {
		return node.Node{}, fmt.Errorf("selecting node %s: %w", id, err)
	}

	return toNode(row), nil
}

func (s *NodeStore) IsNodeInSubtree(ctx context.Context, rootID, id uuid.UUID) (bool, error) {
	inside, err := s.queries.IsNodeInSubtree(ctx, sqlcgen.IsNodeInSubtreeParams{RootID: rootID, ID: id})
	if err != nil {
		return false, fmt.Errorf("searching node %s under node %s: %w", id, rootID, err)
	}

	return inside, nil
}

func (s *NodeStore) UpdateNode(ctx context.Context, updated node.Node) error {
	rowCount, err := s.queries.UpdateNode(ctx, sqlcgen.UpdateNodeParams{
		ID:        updated.ID,
		Name:      updated.Name,
		ParentID:  updated.ParentID,
		UpdatedAt: updated.UpdatedAt,
	})
	if err != nil {
		return fmt.Errorf("updating node %s: %w", updated.ID, err)
	}
	if rowCount == 0 {
		return fmt.Errorf("updating node %s: no row updated", updated.ID)
	}

	return nil
}

func (s *NodeStore) ExistsNode(ctx context.Context, id uuid.UUID) (bool, error) {
	exists, err := s.queries.ExistsNode(ctx, id)
	if err != nil {
		return false, fmt.Errorf("checking node %s: %w", id, err)
	}

	return exists, nil
}

func (s *NodeStore) DeleteNodeTree(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("beginning deletion of node %s: %w", id, err)
	}
	defer tx.Rollback()

	queries := s.queries.WithTx(tx)
	subtree, err := queries.ListSubtree(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("selecting subtree of node %s: %w", id, err)
	}

	var fileIDs []uuid.UUID
	for _, row := range subtree {
		nodeID, err := uuid.Parse(row.ID)
		if err != nil {
			return nil, fmt.Errorf("node %q has an invalid id: %w", row.ID, err)
		}
		if err := queries.DeleteNode(ctx, nodeID); err != nil {
			return nil, fmt.Errorf("deleting node %s: %w", nodeID, err)
		}
		if row.Kind == kindFile {
			fileIDs = append(fileIDs, nodeID)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing deletion of node %s: %w", id, err)
	}

	return fileIDs, nil
}
