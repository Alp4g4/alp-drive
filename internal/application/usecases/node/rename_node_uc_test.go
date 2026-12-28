package node

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type fakeRenameRepository struct {
	nodes            map[uuid.UUID]node.Node
	takenNames       map[node.Name]bool
	checkedParentIDs []*uuid.UUID
	updates          []node.Node

	existsNodeErr, getErr, existsNameErr, updateErr error
}

func (r *fakeRenameRepository) ExistsNode(_ context.Context, id uuid.UUID) (bool, error) {
	_, exists := r.nodes[id]
	return exists, r.existsNodeErr
}

func (r *fakeRenameRepository) GetNode(_ context.Context, id uuid.UUID) (node.Node, error) {
	return r.nodes[id], r.getErr
}

func (r *fakeRenameRepository) ExistsNodeByName(_ context.Context, parentID *uuid.UUID, name node.Name) (bool, error) {
	r.checkedParentIDs = append(r.checkedParentIDs, parentID)
	return r.takenNames[name], r.existsNameErr
}

func (r *fakeRenameRepository) UpdateNode(_ context.Context, updated node.Node) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	r.updates = append(r.updates, updated)
	return nil
}

var renameNow = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

type renameFixture struct {
	uc                *RenameNodeUC
	repo              *fakeRenameRepository
	parentID, renamed uuid.UUID
}

func newRenameFixture() renameFixture {
	parent, renamed := uuid.NewV7(), uuid.NewV7()
	repo := &fakeRenameRepository{
		nodes:      map[uuid.UUID]node.Node{renamed: {ID: renamed, Name: "report.pdf", ParentID: &parent}},
		takenNames: map[node.Name]bool{},
	}
	return renameFixture{
		uc:       NewRenameNodeUC(repo, fixedClock{now: renameNow}),
		repo:     repo,
		parentID: parent, renamed: renamed,
	}
}

func TestRenameNodeSavesTheNewName(t *testing.T) {
	tests := map[string]struct {
		name string
		want node.Name
	}{
		"a new name":         {name: "summary.pdf", want: "summary.pdf"},
		"a case-only change": {name: "Report.pdf", want: "Report.pdf"},
		"surrounding spaces": {name: "  summary.pdf  ", want: "summary.pdf"},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			f := newRenameFixture()

			if err := f.uc.Execute(context.Background(), RenameNodeInput{ID: f.renamed, Name: tt.name}); err != nil {
				t.Fatalf("Execute: %v", err)
			}

			if len(f.repo.updates) != 1 {
				t.Fatalf("updates = %d, want 1", len(f.repo.updates))
			}
			got := f.repo.updates[0]
			if got.ID != f.renamed || got.Name != tt.want || !isSameParent(got.ParentID, &f.parentID) || !got.UpdatedAt.Equal(renameNow) {
				t.Errorf("updated node = %+v, want %s named %q in %s at %v", got, f.renamed, tt.want, f.parentID, renameNow)
			}
			if len(f.repo.checkedParentIDs) != 1 || !isSameParent(f.repo.checkedParentIDs[0], &f.parentID) {
				t.Errorf("name checked in %v, want the current parent %s", f.repo.checkedParentIDs, f.parentID)
			}
		})
	}
}

func TestRenameNodeToItsCurrentNameWritesNothing(t *testing.T) {
	for label, name := range map[string]string{"as is": "report.pdf", "with surrounding spaces": " report.pdf "} {
		t.Run(label, func(t *testing.T) {
			f := newRenameFixture()
			f.repo.takenNames["report.pdf"] = true

			if err := f.uc.Execute(context.Background(), RenameNodeInput{ID: f.renamed, Name: name}); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if len(f.repo.updates) != 0 {
				t.Errorf("updates = %+v, want none", f.repo.updates)
			}
		})
	}
}

func TestRenameNodeFails(t *testing.T) {
	down := errors.New("db down")
	unknown := uuid.NewV7()

	tests := map[string]struct {
		arrange func(f *renameFixture, input *RenameNodeInput)
		wantErr error
	}{
		"invalid name": {func(_ *renameFixture, in *RenameNodeInput) { in.Name = " " }, node.ErrInvalidName},
		"invalid name of an unknown node": {func(_ *renameFixture, in *RenameNodeInput) {
			in.ID, in.Name = unknown, "a/b"
		}, node.ErrInvalidName},
		"unknown node":        {func(_ *renameFixture, in *RenameNodeInput) { in.ID = unknown }, ErrNodeNotFound},
		"name taken":          {func(f *renameFixture, _ *RenameNodeInput) { f.repo.takenNames["summary.pdf"] = true }, ErrNameAlreadyTaken},
		"checking node fails": {func(f *renameFixture, _ *RenameNodeInput) { f.repo.existsNodeErr = down }, down},
		"loading node fails":  {func(f *renameFixture, _ *RenameNodeInput) { f.repo.getErr = down }, down},
		"name check fails":    {func(f *renameFixture, _ *RenameNodeInput) { f.repo.existsNameErr = down }, down},
		"saving fails":        {func(f *renameFixture, _ *RenameNodeInput) { f.repo.updateErr = down }, down},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			f := newRenameFixture()
			input := RenameNodeInput{ID: f.renamed, Name: "summary.pdf"}
			tt.arrange(&f, &input)

			err := f.uc.Execute(context.Background(), input)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.repo.updates) != 0 {
				t.Error("the node was renamed")
			}
		})
	}
}
