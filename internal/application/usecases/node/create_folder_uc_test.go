package node

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type fakeFolderRepository struct {
	folders         map[uuid.UUID]bool
	takenNames      map[node.Name]bool
	created         []node.Folder
	existsFolderErr error
	createFolderErr error
}

func (r *fakeFolderRepository) ExistsFolder(_ context.Context, id uuid.UUID) (bool, error) {
	if r.existsFolderErr != nil {
		return false, r.existsFolderErr
	}
	return r.folders[id], nil
}

func (r *fakeFolderRepository) ExistsNodeByName(_ context.Context, _ *uuid.UUID, name node.Name) (bool, error) {
	return r.takenNames[name], nil
}

func (r *fakeFolderRepository) CreateFolder(_ context.Context, folder node.Folder) error {
	if r.createFolderErr != nil {
		return r.createFolderErr
	}
	r.created = append(r.created, folder)
	return nil
}

var createFolderNow = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func newCreateFolderFixture() (*CreateFolderUC, *fakeFolderRepository) {
	folders := &fakeFolderRepository{folders: map[uuid.UUID]bool{}, takenNames: map[node.Name]bool{}}
	return NewCreateFolderUC(folders, fixedClock{now: createFolderNow}), folders
}

func TestCreateFolderAtRoot(t *testing.T) {
	uc, folders := newCreateFolderFixture()

	folder, err := uc.Execute(context.Background(), CreateFolderInput{Name: " Photos "})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if folder.Name != "Photos" {
		t.Errorf("Name = %q, want %q", folder.Name, "Photos")
	}
	if folder.ParentID != nil {
		t.Errorf("ParentID = %v, want nil", folder.ParentID)
	}
	if folder.ID == uuid.Nil() {
		t.Error("ID was not generated")
	}
	if !folder.CreatedAt.Equal(createFolderNow) || !folder.UpdatedAt.Equal(createFolderNow) {
		t.Errorf("timestamps = %v / %v, want %v", folder.CreatedAt, folder.UpdatedAt, createFolderNow)
	}
	if len(folders.created) != 1 || folders.created[0].ID != folder.ID {
		t.Error("folder was not saved")
	}
}

func TestCreateFolderInsideExistingFolder(t *testing.T) {
	uc, folders := newCreateFolderFixture()
	parentID := uuid.NewV7()
	folders.folders[parentID] = true

	folder, err := uc.Execute(context.Background(), CreateFolderInput{Name: "2026", ParentID: &parentID})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if folder.ParentID == nil || *folder.ParentID != parentID {
		t.Errorf("ParentID = %v, want %v", folder.ParentID, parentID)
	}
}

func TestCreateFolderFails(t *testing.T) {
	missingParent := uuid.NewV7()
	repositoryDown := errors.New("db down")

	tests := []struct {
		name            string
		input           CreateFolderInput
		existsFolderErr error
		createFolderErr error
		taken           node.Name
		wantErr         error
	}{
		{name: "invalid name", input: CreateFolderInput{Name: ".."}, wantErr: node.ErrInvalidName},
		{name: "parent missing", input: CreateFolderInput{Name: "a", ParentID: &missingParent}, wantErr: ErrParentFolderNotFound},
		{name: "parent check fails", input: CreateFolderInput{Name: "a", ParentID: &missingParent}, existsFolderErr: repositoryDown, wantErr: repositoryDown},
		{name: "name taken", input: CreateFolderInput{Name: "a"}, taken: "a", wantErr: ErrNameAlreadyTaken},
		{name: "saving fails", input: CreateFolderInput{Name: "a"}, createFolderErr: repositoryDown, wantErr: repositoryDown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, folders := newCreateFolderFixture()
			folders.existsFolderErr = tt.existsFolderErr
			folders.createFolderErr = tt.createFolderErr
			if tt.taken != "" {
				folders.takenNames[tt.taken] = true
			}

			_, err := uc.Execute(context.Background(), tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(folders.created) != 0 {
				t.Error("folder was saved")
			}
		})
	}
}
