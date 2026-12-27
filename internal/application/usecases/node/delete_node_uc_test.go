package node

import (
	"context"
	"errors"
	"testing"
	"uuid"
)

type fakeDeleteRepository struct {
	existing  map[uuid.UUID]bool
	fileIDs   []uuid.UUID
	deleted   []uuid.UUID
	deleteErr error
}

func (r *fakeDeleteRepository) ExistsNode(_ context.Context, id uuid.UUID) (bool, error) {
	return r.existing[id], nil
}

func (r *fakeDeleteRepository) DeleteNodeTree(_ context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	if r.deleteErr != nil {
		return nil, r.deleteErr
	}
	r.deleted = append(r.deleted, id)
	return r.fileIDs, nil
}

func newDeleteFixture(fileIDs ...uuid.UUID) (*DeleteNodeUC, *fakeDeleteRepository, *fakeContentStore, uuid.UUID) {
	id := uuid.NewV7()
	repo := &fakeDeleteRepository{existing: map[uuid.UUID]bool{id: true}, fileIDs: fileIDs}
	contents := &fakeContentStore{contents: map[string]string{}}
	for _, fileID := range fileIDs {
		contents.contents[fileID.String()] = "data"
	}
	return NewDeleteNodeUC(repo, contents), repo, contents, id
}

func TestDeleteNodeDeletesTheRowsThenTheContentOfEveryFile(t *testing.T) {
	first, second := uuid.NewV7(), uuid.NewV7()
	uc, repo, contents, id := newDeleteFixture(first, second)

	if err := uc.Execute(context.Background(), DeleteNodeInput{ID: id}); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if len(repo.deleted) != 1 || repo.deleted[0] != id {
		t.Errorf("deleted trees = %v, want [%s]", repo.deleted, id)
	}
	if len(contents.contents) != 0 {
		t.Errorf("contents left = %v, want none", contents.contents)
	}
}

func TestDeleteNodeWithoutContentSucceeds(t *testing.T) {
	uc, repo, _, id := newDeleteFixture()

	if err := uc.Execute(context.Background(), DeleteNodeInput{ID: id}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(repo.deleted) != 1 {
		t.Errorf("deleted trees = %d, want 1", len(repo.deleted))
	}
}

func TestDeleteNodeRejectsAnUnknownID(t *testing.T) {
	uc, repo, _, _ := newDeleteFixture()

	err := uc.Execute(context.Background(), DeleteNodeInput{ID: uuid.NewV7()})

	if !errors.Is(err, ErrNodeNotFound) {
		t.Errorf("err = %v, want ErrNodeNotFound", err)
	}
	if len(repo.deleted) != 0 {
		t.Error("a tree was deleted")
	}
}

func TestDeleteNodeKeepsTheContentWhenDeletingTheRowsFails(t *testing.T) {
	file := uuid.NewV7()
	uc, repo, contents, id := newDeleteFixture(file)
	repo.deleteErr = errors.New("db down")

	err := uc.Execute(context.Background(), DeleteNodeInput{ID: id})

	if !errors.Is(err, repo.deleteErr) {
		t.Errorf("err = %v, want the repository error", err)
	}
	if _, kept := contents.contents[file.String()]; !kept {
		t.Error("content was deleted although the rows were not")
	}
}

type failingContentDeleter struct {
	failFor map[string]bool
	deleted []string
}

func (d *failingContentDeleter) DeleteContent(_ context.Context, key string) error {
	if d.failFor[key] {
		return errors.New("disk error")
	}
	d.deleted = append(d.deleted, key)
	return nil
}

func TestDeleteNodeDeletesTheOtherContentsWhenOneFails(t *testing.T) {
	first, second, third := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	id := uuid.NewV7()
	repo := &fakeDeleteRepository{existing: map[uuid.UUID]bool{id: true}, fileIDs: []uuid.UUID{first, second, third}}
	contents := &failingContentDeleter{failFor: map[string]bool{first.String(): true}}

	err := NewDeleteNodeUC(repo, contents).Execute(context.Background(), DeleteNodeInput{ID: id})

	if err == nil {
		t.Fatal("Execute succeeded, want the content error")
	}
	if len(contents.deleted) != 2 {
		t.Errorf("deleted contents = %v, want the 2 that did not fail", contents.deleted)
	}
	if len(repo.deleted) != 1 {
		t.Error("the rows must stay deleted")
	}
}
