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
	queries *sqlcgen.Queries
}

func NewNodeStore(db *sql.DB) *NodeStore {
	return &NodeStore{queries: sqlcgen.New(db)}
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
		common := node.Node{
			ID:        row.ID,
			Name:      row.Name,
			ParentID:  row.ParentID,
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		}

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
