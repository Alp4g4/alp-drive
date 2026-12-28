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

func countNodes(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRow("SELECT count(*) FROM node").Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestDeleteNodeTreeDeletesEveryLevelAndReturnsTheFileIDs(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	store := NewNodeStore(db)
	photos := mustCreateFolder(t, store, newNode("Photos", nil))
	year := mustCreateFolder(t, store, newNode("2026", &photos.ID))
	trip := mustCreateFolder(t, store, newNode("Trip", &year.ID))
	cat := mustCreateFile(t, store, newNode("cat.png", &photos.ID))
	beach := mustCreateFile(t, store, newNode("beach.png", &trip.ID))
	sibling := mustCreateFolder(t, store, newNode("Docs", nil))
	siblingFile := mustCreateFile(t, store, newNode("notes.txt", &sibling.ID))

	fileIDs, err := store.DeleteNodeTree(ctx, photos.ID)
	if err != nil {
		t.Fatalf("DeleteNodeTree: %v", err)
	}

	if len(fileIDs) != 2 || !containsID(fileIDs, cat.ID) || !containsID(fileIDs, beach.ID) {
		t.Errorf("file IDs = %v, want those of cat.png and beach.png only", fileIDs)
	}
	if got := countNodes(t, db); got != 2 {
		t.Errorf("%d nodes left, want the sibling folder and its file", got)
	}
	for _, id := range []uuid.UUID{sibling.ID, siblingFile.ID} {
		if exists, _ := store.ExistsNode(ctx, id); !exists {
			t.Errorf("node %s was deleted, want it untouched", id)
		}
	}
}

func TestDeleteNodeTreeDeletesAFileAlone(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	store := NewNodeStore(db)
	folder := mustCreateFolder(t, store, newNode("Docs", nil))
	file := mustCreateFile(t, store, newNode("a.txt", &folder.ID))

	fileIDs, err := store.DeleteNodeTree(ctx, file.ID)
	if err != nil {
		t.Fatalf("DeleteNodeTree: %v", err)
	}

	if len(fileIDs) != 1 || fileIDs[0] != file.ID {
		t.Errorf("file IDs = %v, want [%s]", fileIDs, file.ID)
	}
	if got := countNodes(t, db); got != 1 {
		t.Errorf("%d nodes left, want the parent folder", got)
	}
}

func TestDeleteNodeTreeDeletesNothingWhenAStatementFails(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	store := NewNodeStore(db)
	folder := mustCreateFolder(t, store, newNode("Docs", nil))
	mustCreateFile(t, store, newNode("a.txt", &folder.ID))
	if _, err := db.Exec(`CREATE TRIGGER block_folder_delete BEFORE DELETE ON node
		WHEN old.kind = 'folder' BEGIN SELECT RAISE(ABORT, 'blocked'); END`); err != nil {
		t.Fatal(err)
	}

	if _, err := store.DeleteNodeTree(ctx, folder.ID); err == nil {
		t.Fatal("DeleteNodeTree succeeded, want the failing statement's error")
	}

	if got := countNodes(t, db); got != 2 {
		t.Errorf("%d nodes left, want both: the transaction must roll back", got)
	}
}

func TestExistsNodeMatchesFoldersAndFiles(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	folder := mustCreateFolder(t, store, newNode("Docs", nil))
	file := mustCreateFile(t, store, newNode("a.txt", &folder.ID))

	for label, tt := range map[string]struct {
		id   uuid.UUID
		want bool
	}{"folder": {folder.ID, true}, "file": {file.ID, true}, "missing": {uuid.NewV7(), false}} {
		t.Run(label, func(t *testing.T) {
			got, err := store.ExistsNode(ctx, tt.id)
			if err != nil || got != tt.want {
				t.Errorf("ExistsNode = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}

func containsID(ids []uuid.UUID, want uuid.UUID) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func TestGetNodeReadsTheCommonColumns(t *testing.T) {
	store := NewNodeStore(newTestDB(t))
	folder := mustCreateFolder(t, store, newNode("Docs", nil))
	file := mustCreateFile(t, store, newNode("a.txt", &folder.ID))

	got, err := store.GetNode(context.Background(), file.ID)
	if err != nil {
		t.Fatalf("GetNode: %v", err)
	}

	if got.ID != file.ID || got.Name != file.Name || got.ParentID == nil || *got.ParentID != folder.ID ||
		!got.CreatedAt.Equal(file.CreatedAt) || !got.UpdatedAt.Equal(file.UpdatedAt) {
		t.Errorf("node = %+v, want %+v", got, file.Node)
	}
}

func TestIsNodeInSubtree(t *testing.T) {
	store := NewNodeStore(newTestDB(t))
	photos := mustCreateFolder(t, store, newNode("Photos", nil))
	year := mustCreateFolder(t, store, newNode("2026", &photos.ID))
	trip := mustCreateFolder(t, store, newNode("Trip", &year.ID))
	docs := mustCreateFolder(t, store, newNode("Docs", nil))

	tests := map[string]struct {
		rootID, id uuid.UUID
		want       bool
	}{
		"the node itself":  {rootID: photos.ID, id: photos.ID, want: true},
		"direct child":     {rootID: photos.ID, id: year.ID, want: true},
		"deep descendant":  {rootID: photos.ID, id: trip.ID, want: true},
		"unrelated folder": {rootID: photos.ID, id: docs.ID, want: false},
		"ancestor":         {rootID: year.ID, id: photos.ID, want: false},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			got, err := store.IsNodeInSubtree(context.Background(), tt.rootID, tt.id)
			if err != nil || got != tt.want {
				t.Errorf("IsNodeInSubtree = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}

func TestUpdateNodeMovesOnlyThatNode(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	photos := mustCreateFolder(t, store, newNode("Photos", nil))
	trip := mustCreateFolder(t, store, newNode("Trip", nil))
	beach := mustCreateFile(t, store, newNode("beach.png", &trip.ID))
	movedAt := trip.UpdatedAt.Add(time.Hour)

	for _, parentID := range []*uuid.UUID{&photos.ID, nil} {
		moved := trip.Node
		moved.ParentID, moved.UpdatedAt = parentID, movedAt
		if err := store.UpdateNode(ctx, moved); err != nil {
			t.Fatalf("UpdateNode into %v: %v", parentID, err)
		}

		got, err := store.GetNode(ctx, trip.ID)
		if err != nil {
			t.Fatal(err)
		}
		if (got.ParentID == nil) != (parentID == nil) || (parentID != nil && *got.ParentID != *parentID) {
			t.Errorf("parent = %v, want %v", got.ParentID, parentID)
		}
		if got.Name != trip.Name || !got.CreatedAt.Equal(trip.CreatedAt) || !got.UpdatedAt.Equal(movedAt) {
			t.Errorf("node = %+v, want only parent_id and updated_at changed", got)
		}

		child, err := store.GetNode(ctx, beach.ID)
		if err != nil {
			t.Fatal(err)
		}
		if *child.ParentID != trip.ID || !child.UpdatedAt.Equal(beach.UpdatedAt) {
			t.Errorf("child = %+v, want it untouched", child)
		}
	}
}

func TestUpdateNodeFailsWhenNoRowMatches(t *testing.T) {
	store := NewNodeStore(newTestDB(t))

	if err := store.UpdateNode(context.Background(), newNode("Ghost", nil)); err == nil {
		t.Error("UpdateNode succeeded, want an error")
	}
}

func TestUpdateNodeSavesTheNewName(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	renamed := mustCreateFolder(t, store, newNode("Trip", nil)).Node
	renamed.Name = "Holidays"

	if err := store.UpdateNode(ctx, renamed); err != nil {
		t.Fatalf("UpdateNode: %v", err)
	}

	got, err := store.GetNode(ctx, renamed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != renamed.Name {
		t.Errorf("name = %q, want %q", got.Name, renamed.Name)
	}
}

func TestUpdateNodeAllowsACaseOnlyRename(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	renamed := mustCreateFile(t, store, newNode("report.pdf", nil)).Node

	taken, err := store.ExistsNodeByName(ctx, nil, "Report.pdf")
	if err != nil || taken {
		t.Fatalf("ExistsNodeByName = %v, %v, want the name to be free", taken, err)
	}
	renamed.Name = "Report.pdf"
	if err := store.UpdateNode(ctx, renamed); err != nil {
		t.Fatalf("UpdateNode: %v", err)
	}

	got, err := store.GetNode(ctx, renamed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Report.pdf" {
		t.Errorf("name = %q, want Report.pdf", got.Name)
	}
}

func TestUpdateNodeRenamingAFolderLeavesItsChildUntouched(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	renamed := mustCreateFolder(t, store, newNode("Trip", nil)).Node
	child := mustCreateFile(t, store, newNode("beach.png", &renamed.ID))
	renamed.Name, renamed.UpdatedAt = "Holidays", renamed.UpdatedAt.Add(time.Hour)

	if err := store.UpdateNode(ctx, renamed); err != nil {
		t.Fatalf("UpdateNode: %v", err)
	}

	got, err := store.GetNode(ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != child.Name || *got.ParentID != renamed.ID || !got.UpdatedAt.Equal(child.UpdatedAt) {
		t.Errorf("child = %+v, want it untouched", got)
	}
}

func TestUpdateNodeRejectsATakenName(t *testing.T) {
	ctx := context.Background()
	store := NewNodeStore(newTestDB(t))
	photos := mustCreateFolder(t, store, newNode("Photos", nil))
	docs := mustCreateFolder(t, store, newNode("Docs", nil))
	mustCreateFile(t, store, newNode("cat.png", &photos.ID))
	dog := mustCreateFile(t, store, newNode("dog.png", &photos.ID))

	for label, tt := range map[string]struct {
		renamed node.Node
		name    node.Name
	}{
		"in a folder": {renamed: dog.Node, name: "cat.png"},
		"at the root": {renamed: docs.Node, name: "Photos"},
	} {
		t.Run(label, func(t *testing.T) {
			renamed := tt.renamed
			renamed.Name = tt.name

			if err := store.UpdateNode(ctx, renamed); err == nil {
				t.Error("UpdateNode succeeded, want the unique index to reject it")
			}
		})
	}
}
