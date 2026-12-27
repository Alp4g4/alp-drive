package node

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type recordedMove struct {
	id        uuid.UUID
	parentID  *uuid.UUID
	updatedAt time.Time
}

type fakeMoveRepository struct {
	nodes      map[uuid.UUID]node.Node
	folders    map[uuid.UUID]bool
	subtree    map[uuid.UUID]bool
	takenNames map[node.Name]bool
	moves      []recordedMove

	existsNodeErr, getErr, existsFolderErr, subtreeErr, existsNameErr, moveErr error
}

func (r *fakeMoveRepository) ExistsNode(_ context.Context, id uuid.UUID) (bool, error) {
	_, exists := r.nodes[id]
	return exists, r.existsNodeErr
}

func (r *fakeMoveRepository) GetNode(_ context.Context, id uuid.UUID) (node.Node, error) {
	return r.nodes[id], r.getErr
}

func (r *fakeMoveRepository) ExistsFolder(_ context.Context, id uuid.UUID) (bool, error) {
	return r.folders[id], r.existsFolderErr
}

func (r *fakeMoveRepository) IsNodeInSubtree(_ context.Context, rootID, id uuid.UUID) (bool, error) {
	return id == rootID || r.subtree[id], r.subtreeErr
}

func (r *fakeMoveRepository) ExistsNodeByName(_ context.Context, _ *uuid.UUID, name node.Name) (bool, error) {
	return r.takenNames[name], r.existsNameErr
}

func (r *fakeMoveRepository) MoveNode(_ context.Context, id uuid.UUID, parentID *uuid.UUID, updatedAt time.Time) error {
	if r.moveErr != nil {
		return r.moveErr
	}
	r.moves = append(r.moves, recordedMove{id: id, parentID: parentID, updatedAt: updatedAt})
	return nil
}

var moveNow = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

type moveFixture struct {
	uc                                   *MoveNodeUC
	repo                                 *fakeMoveRepository
	sourceID, movedID, childID, targetID uuid.UUID
}

func newMoveFixture() moveFixture {
	source, moved, child, target := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	repo := &fakeMoveRepository{
		nodes:      map[uuid.UUID]node.Node{moved: {ID: moved, Name: "Trip", ParentID: &source}},
		folders:    map[uuid.UUID]bool{source: true, moved: true, child: true, target: true},
		subtree:    map[uuid.UUID]bool{child: true},
		takenNames: map[node.Name]bool{},
	}
	return moveFixture{
		uc:       NewMoveNodeUC(repo, fixedClock{now: moveNow}),
		repo:     repo,
		sourceID: source, movedID: moved, childID: child, targetID: target,
	}
}

func TestMoveNodeSavesTheNewParent(t *testing.T) {
	for label, toRoot := range map[string]bool{"into a folder": false, "to the root": true} {
		t.Run(label, func(t *testing.T) {
			f := newMoveFixture()
			var target *uuid.UUID
			if !toRoot {
				target = &f.targetID
			}

			if err := f.uc.Execute(context.Background(), MoveNodeInput{ID: f.movedID, ParentID: target}); err != nil {
				t.Fatalf("Execute: %v", err)
			}

			if len(f.repo.moves) != 1 {
				t.Fatalf("moves = %d, want 1", len(f.repo.moves))
			}
			move := f.repo.moves[0]
			if move.id != f.movedID || !isSameParent(move.parentID, target) || !move.updatedAt.Equal(moveNow) {
				t.Errorf("move = %+v, want node %s into %v at %v", move, f.movedID, target, moveNow)
			}
		})
	}
}

func TestMoveNodeIntoItsCurrentParentWritesNothing(t *testing.T) {
	for label, atRoot := range map[string]bool{"a folder": false, "the root": true} {
		t.Run(label, func(t *testing.T) {
			f := newMoveFixture()
			parent := &f.sourceID
			if atRoot {
				parent = nil
				f.repo.nodes[f.movedID] = node.Node{ID: f.movedID, Name: "Trip"}
			}
			f.repo.takenNames["Trip"] = true

			if err := f.uc.Execute(context.Background(), MoveNodeInput{ID: f.movedID, ParentID: parent}); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if len(f.repo.moves) != 0 {
				t.Errorf("moves = %+v, want none", f.repo.moves)
			}
		})
	}
}

func TestMoveNodeFails(t *testing.T) {
	down := errors.New("db down")
	unknown := uuid.NewV7()

	tests := map[string]struct {
		arrange func(f *moveFixture, input *MoveNodeInput)
		wantErr error
	}{
		"unknown node":          {func(_ *moveFixture, in *MoveNodeInput) { in.ID = unknown }, ErrNodeNotFound},
		"unknown target":        {func(_ *moveFixture, in *MoveNodeInput) { in.ParentID = &unknown }, ErrParentFolderNotFound},
		"into itself":           {func(f *moveFixture, in *MoveNodeInput) { in.ParentID = &f.movedID }, ErrFolderMovedIntoItself},
		"into a descendant":     {func(f *moveFixture, in *MoveNodeInput) { in.ParentID = &f.childID }, ErrFolderMovedIntoItself},
		"name taken":            {func(f *moveFixture, _ *MoveNodeInput) { f.repo.takenNames["Trip"] = true }, ErrNameAlreadyTaken},
		"checking node fails":   {func(f *moveFixture, _ *MoveNodeInput) { f.repo.existsNodeErr = down }, down},
		"loading node fails":    {func(f *moveFixture, _ *MoveNodeInput) { f.repo.getErr = down }, down},
		"checking target fails": {func(f *moveFixture, _ *MoveNodeInput) { f.repo.existsFolderErr = down }, down},
		"subtree check fails":   {func(f *moveFixture, _ *MoveNodeInput) { f.repo.subtreeErr = down }, down},
		"name check fails":      {func(f *moveFixture, _ *MoveNodeInput) { f.repo.existsNameErr = down }, down},
		"saving fails":          {func(f *moveFixture, _ *MoveNodeInput) { f.repo.moveErr = down }, down},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			f := newMoveFixture()
			input := MoveNodeInput{ID: f.movedID, ParentID: &f.targetID}
			tt.arrange(&f, &input)

			err := f.uc.Execute(context.Background(), input)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.repo.moves) != 0 {
				t.Error("the node was moved")
			}
		})
	}
}
