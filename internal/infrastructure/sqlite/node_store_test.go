package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/pressly/goose/v3"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"

	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()

	db, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	provider, err := goose.NewProvider(goose.DialectSQLite3, db, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("migrating: %v", err)
	}

	return db
}

func newNode(name string, parentID *uuid.UUID) node.Node {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return node.Node{ID: uuid.NewV7(), Name: node.Name(name), ParentID: parentID, CreatedAt: now, UpdatedAt: now}
}

func mustCreateFolder(t *testing.T, store *NodeStore, common node.Node) node.Folder {
	t.Helper()
	folder := node.Folder{Node: common}
	if err := store.CreateFolder(context.Background(), folder); err != nil {
		t.Fatalf("CreateFolder %q: %v", common.Name, err)
	}
	return folder
}

func TestCreateFileStoresEveryColumn(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	store := NewNodeStore(db)
	parent := mustCreateFolder(t, store, newNode("Photos", nil))
	file := node.File{Node: newNode("cat.png", &parent.ID), Size: 2048, MimeType: "image/png"}

	if err := store.CreateFile(ctx, file); err != nil {
		t.Fatalf("CreateFile: %v", err)
	}

	var got struct {
		kind      string
		parentID  uuid.UUID
		size      int64
		mimeType  string
		createdAt time.Time
	}
	err := db.QueryRowContext(ctx, "SELECT kind, parent_id, size_bytes, mime_type, created_at FROM node WHERE id = ?", file.ID).
		Scan(&got.kind, &got.parentID, &got.size, &got.mimeType, &got.createdAt)
	if err != nil {
		t.Fatalf("reading row: %v", err)
	}
	if got.kind != kindFile || got.parentID != parent.ID || got.size != 2048 || got.mimeType != "image/png" {
		t.Errorf("row = %+v, want the file's values", got)
	}
	if !got.createdAt.Equal(file.CreatedAt) {
		t.Errorf("created_at = %v, want %v", got.createdAt, file.CreatedAt)
	}
}

func TestExistsFolderOnlyMatchesFolders(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	folder := mustCreateFolder(t, store, newNode("Docs", nil))
	file := node.File{Node: newNode("notes.txt", nil), Size: 1, MimeType: "text/plain"}
	if err := store.CreateFile(ctx, file); err != nil {
		t.Fatal(err)
	}

	tests := map[string]struct {
		id   uuid.UUID
		want bool
	}{
		"folder":  {id: folder.ID, want: true},
		"file":    {id: file.ID, want: false},
		"missing": {id: uuid.NewV7(), want: false},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			got, err := store.ExistsFolder(ctx, tt.id)
			if err != nil {
				t.Fatalf("ExistsFolder: %v", err)
			}
			if got != tt.want {
				t.Errorf("ExistsFolder = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExistsNodeByName(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	photos := mustCreateFolder(t, store, newNode("Photos", nil))
	docs := mustCreateFolder(t, store, newNode("Docs", nil))
	if err := store.CreateFile(ctx, node.File{Node: newNode("cat.png", &photos.ID), Size: 1, MimeType: "image/png"}); err != nil {
		t.Fatal(err)
	}

	tests := map[string]struct {
		parentID *uuid.UUID
		name     node.Name
		want     bool
	}{
		"folder at the root":          {parentID: nil, name: "Photos", want: true},
		"unknown name at the root":    {parentID: nil, name: "Music", want: false},
		"file in a folder":            {parentID: &photos.ID, name: "cat.png", want: true},
		"same name in another folder": {parentID: &docs.ID, name: "cat.png", want: false},
		"child name at the root":      {parentID: nil, name: "cat.png", want: false},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			got, err := store.ExistsNodeByName(ctx, tt.parentID, tt.name)
			if err != nil {
				t.Fatalf("ExistsNodeByName: %v", err)
			}
			if got != tt.want {
				t.Errorf("ExistsNodeByName = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDatabaseRejectsWhatTheUseCasesCheck(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	photos := mustCreateFolder(t, store, newNode("Photos", nil))
	mustCreateFolder(t, store, newNode("2026", &photos.ID))
	missing := uuid.NewV7()

	invalid := map[string]func() error{
		"duplicate name at the root": func() error {
			return store.CreateFolder(ctx, node.Folder{Node: newNode("Photos", nil)})
		},
		"duplicate name in a folder": func() error {
			return store.CreateFile(ctx, node.File{Node: newNode("2026", &photos.ID), Size: 1, MimeType: "text/plain"})
		},
		"missing parent": func() error {
			return store.CreateFolder(ctx, node.Folder{Node: newNode("a", &missing)})
		},
	}

	for label, create := range invalid {
		t.Run(label, func(t *testing.T) {
			if err := create(); err == nil {
				t.Error("insert succeeded, want the database to reject it")
			}
		})
	}
}

func mustCreateFile(t *testing.T, store *NodeStore, common node.Node) node.File {
	t.Helper()
	file := node.File{Node: common, Size: 3, MimeType: "text/plain"}
	if err := store.CreateFile(context.Background(), file); err != nil {
		t.Fatalf("CreateFile %q: %v", common.Name, err)
	}
	return file
}

func collectChildNames(children nodeuc.Children) []string {
	var names []string
	for _, f := range children.Folders {
		names = append(names, "folder:"+string(f.Name))
	}
	for _, f := range children.Files {
		names = append(names, "file:"+string(f.Name))
	}
	return names
}

func TestListChildrenPutsFoldersFirstThenSortsByName(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	photos := mustCreateFolder(t, store, newNode("Photos", nil))
	mustCreateFile(t, store, newNode("b.txt", nil))
	mustCreateFolder(t, store, newNode("Docs", nil))
	mustCreateFile(t, store, newNode("a.txt", nil))
	mustCreateFile(t, store, newNode("inside.txt", &photos.ID))

	children, err := store.ListChildren(ctx, nodeuc.ChildrenQuery{Limit: 10})
	if err != nil {
		t.Fatalf("ListChildren: %v", err)
	}

	got := strings.Join(collectChildNames(children), ", ")
	want := "folder:Docs, folder:Photos, file:a.txt, file:b.txt"
	if got != want {
		t.Errorf("root = %s, want %s", got, want)
	}
	if children.Files[0].Size != 3 || children.Files[0].MimeType != "text/plain" {
		t.Errorf("file = %+v, want its size and mime type", children.Files[0])
	}
}

func TestListChildrenOfAFolder(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	photos := mustCreateFolder(t, store, newNode("Photos", nil))
	mustCreateFolder(t, store, newNode("Elsewhere", nil))
	mustCreateFile(t, store, newNode("cat.png", &photos.ID))

	children, err := store.ListChildren(ctx, nodeuc.ChildrenQuery{ParentID: &photos.ID, Limit: 10})
	if err != nil {
		t.Fatalf("ListChildren: %v", err)
	}
	if got := strings.Join(collectChildNames(children), ", "); got != "file:cat.png" {
		t.Errorf("children = %s, want file:cat.png", got)
	}
}

func TestListChildrenPagesThroughEveryNodeOnce(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	for _, name := range []string{"c", "a", "b"} {
		mustCreateFolder(t, store, newNode("dir-"+name, nil))
		mustCreateFile(t, store, newNode("file-"+name, nil))
	}

	var pages []string
	var after *uuid.UUID
	for range 10 {
		children, err := store.ListChildren(ctx, nodeuc.ChildrenQuery{AfterID: after, Limit: 2})
		if err != nil {
			t.Fatalf("ListChildren: %v", err)
		}
		names := collectChildNames(children)
		if len(names) == 0 {
			break
		}
		pages = append(pages, strings.Join(names, " "))
		if len(children.Files) > 0 {
			after = &children.Files[len(children.Files)-1].ID
		} else {
			after = &children.Folders[len(children.Folders)-1].ID
		}
	}

	got := strings.Join(pages, " | ")
	want := "folder:dir-a folder:dir-b | folder:dir-c file:file-a | file:file-b file:file-c"
	if got != want {
		t.Errorf("pages = %s\nwant    %s", got, want)
	}
}
