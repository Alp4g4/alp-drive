package node

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type fakeChildrenRepository struct {
	folders  map[uuid.UUID]bool
	children Children
	gotQuery ChildrenQuery
	listErr  error
}

func (r *fakeChildrenRepository) ExistsFolder(_ context.Context, id uuid.UUID) (bool, error) {
	return r.folders[id], nil
}

func (r *fakeChildrenRepository) ListChildren(_ context.Context, query ChildrenQuery) (Children, error) {
	r.gotQuery = query
	return r.children, r.listErr
}

func newChildren(folders, files int) Children {
	var c Children
	for i := range folders {
		c.Folders = append(c.Folders, node.Folder{Node: node.Node{ID: uuid.NewV7(), Name: node.Name(fmt.Sprintf("folder-%d", i))}})
	}
	for i := range files {
		c.Files = append(c.Files, node.File{Node: node.Node{ID: uuid.NewV7(), Name: node.Name(fmt.Sprintf("file-%d", i))}})
	}
	return c
}

func TestListChildrenBoundsTheLimit(t *testing.T) {
	tests := map[string]struct {
		limit     int64
		wantAsked int64
	}{
		"default when missing":  {limit: 0, wantAsked: defaultChildrenLimit + 1},
		"default when negative": {limit: -5, wantAsked: defaultChildrenLimit + 1},
		"kept when in range":    {limit: 20, wantAsked: 21},
		"capped at the maximum": {limit: 50_000, wantAsked: maxChildrenLimit + 1},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			repo := &fakeChildrenRepository{}
			if _, err := NewListChildrenUC(repo).Execute(context.Background(), ListChildrenInput{Limit: tt.limit}); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if repo.gotQuery.Limit != tt.wantAsked {
				t.Errorf("asked %d nodes, want %d", repo.gotQuery.Limit, tt.wantAsked)
			}
		})
	}
}

func TestListChildrenPassesParentAndCursor(t *testing.T) {
	parentID, cursor := uuid.NewV7(), uuid.NewV7()
	repo := &fakeChildrenRepository{folders: map[uuid.UUID]bool{parentID: true}}

	if _, err := NewListChildrenUC(repo).Execute(context.Background(), ListChildrenInput{ParentID: &parentID, Cursor: &cursor}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if *repo.gotQuery.ParentID != parentID || *repo.gotQuery.AfterID != cursor {
		t.Errorf("query = %+v", repo.gotQuery)
	}
}

func TestListChildrenLastPageHasNoCursor(t *testing.T) {
	repo := &fakeChildrenRepository{children: newChildren(2, 3)}

	page, err := NewListChildrenUC(repo).Execute(context.Background(), ListChildrenInput{Limit: 5})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(page.Folders) != 2 || len(page.Files) != 3 || page.NextCursor != nil {
		t.Errorf("page = %d folders, %d files, cursor %v; want 2, 3, none", len(page.Folders), len(page.Files), page.NextCursor)
	}
}

func TestListChildrenFullPageEndsOnTheLastNodeKept(t *testing.T) {
	tests := map[string]struct {
		children    Children
		limit       int64
		wantFolders int
		wantFiles   int
		lastID      func(Children) uuid.UUID
	}{
		"extra node is a file": {
			children: newChildren(2, 3), limit: 4, wantFolders: 2, wantFiles: 2,
			lastID: func(c Children) uuid.UUID { return c.Files[1].ID },
		},
		"extra node is a folder": {
			children: newChildren(3, 0), limit: 2, wantFolders: 2, wantFiles: 0,
			lastID: func(c Children) uuid.UUID { return c.Folders[1].ID },
		},
		"page ends on the last folder": {
			children: newChildren(2, 1), limit: 2, wantFolders: 2, wantFiles: 0,
			lastID: func(c Children) uuid.UUID { return c.Folders[1].ID },
		},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			repo := &fakeChildrenRepository{children: tt.children}

			page, err := NewListChildrenUC(repo).Execute(context.Background(), ListChildrenInput{Limit: tt.limit})
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if len(page.Folders) != tt.wantFolders || len(page.Files) != tt.wantFiles {
				t.Errorf("page = %d folders, %d files; want %d, %d", len(page.Folders), len(page.Files), tt.wantFolders, tt.wantFiles)
			}
			if page.NextCursor == nil || *page.NextCursor != tt.lastID(tt.children) {
				t.Errorf("cursor = %v, want the last node kept", page.NextCursor)
			}
		})
	}
}

func TestListChildrenFails(t *testing.T) {
	missingParent := uuid.NewV7()
	errDatabaseDown := errors.New("db down")

	if _, err := NewListChildrenUC(&fakeChildrenRepository{}).Execute(context.Background(), ListChildrenInput{ParentID: &missingParent}); !errors.Is(err, ErrParentFolderNotFound) {
		t.Errorf("missing parent: err = %v, want ErrParentFolderNotFound", err)
	}
	if _, err := NewListChildrenUC(&fakeChildrenRepository{listErr: errDatabaseDown}).Execute(context.Background(), ListChildrenInput{}); !errors.Is(err, errDatabaseDown) {
		t.Errorf("listing fails: err = %v, want the repository error", err)
	}
}
