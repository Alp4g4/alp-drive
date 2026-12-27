package node

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fakeFileRepository struct {
	folders       map[uuid.UUID]bool
	takenNames    map[node.Name]bool
	created       []node.File
	createFileErr error
}

func (r *fakeFileRepository) ExistsFolder(_ context.Context, id uuid.UUID) (bool, error) {
	return r.folders[id], nil
}

func (r *fakeFileRepository) ExistsNodeByName(_ context.Context, _ *uuid.UUID, name node.Name) (bool, error) {
	return r.takenNames[name], nil
}

func (r *fakeFileRepository) CreateFile(_ context.Context, file node.File) error {
	if r.createFileErr != nil {
		return r.createFileErr
	}
	r.created = append(r.created, file)
	return nil
}

type fakeContentStore struct {
	contents  map[string]string
	stored    StoredContent
	storeErr  error
	deleteErr error
}

func (s *fakeContentStore) StoreContent(_ context.Context, key string, content io.Reader) (StoredContent, error) {
	if s.storeErr != nil {
		return StoredContent{}, s.storeErr
	}
	data, _ := io.ReadAll(content)
	s.contents[key] = string(data)
	return s.stored, nil
}

func (s *fakeContentStore) DeleteContent(_ context.Context, key string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.contents, key)
	return nil
}

func newUploadFixture() (*UploadFileUC, *fakeFileRepository, *fakeContentStore) {
	files := &fakeFileRepository{folders: map[uuid.UUID]bool{}, takenNames: map[node.Name]bool{}}
	contents := &fakeContentStore{
		contents: map[string]string{},
		stored:   StoredContent{Size: 5, MimeType: "text/plain; charset=utf-8"},
	}
	clk := fixedClock{now: time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)}
	return NewUploadFileUC(files, contents, clk), files, contents
}

func TestUploadFileCreatesFileFromStoredContent(t *testing.T) {
	uc, files, contents := newUploadFixture()
	parentID := uuid.NewV7()
	files.folders[parentID] = true

	file, err := uc.Execute(context.Background(), UploadFileInput{Name: " notes.txt ", ParentID: &parentID, Content: strings.NewReader("hello")})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if file.Name != "notes.txt" || *file.ParentID != parentID {
		t.Errorf("file placed as %q in %v", file.Name, file.ParentID)
	}
	if file.Size != 5 || file.MimeType != "text/plain; charset=utf-8" {
		t.Errorf("file content = %d bytes %q, want the stored content", file.Size, file.MimeType)
	}
	if contents.contents[file.ID.String()] != "hello" {
		t.Error("content not stored under the file ID")
	}
	if len(files.created) != 1 {
		t.Errorf("created %d files, want 1", len(files.created))
	}
}

func TestUploadFileDeletesContentWhenCreatingFileFails(t *testing.T) {
	uc, files, contents := newUploadFixture()
	files.createFileErr = errors.New("db down")

	if _, err := uc.Execute(context.Background(), UploadFileInput{Name: "a.txt", Content: strings.NewReader("hello")}); err == nil {
		t.Fatal("Execute succeeded, want an error")
	}
	if len(contents.contents) != 0 {
		t.Error("orphan content was not deleted")
	}
}

func TestUploadFileRejectsInvalidInput(t *testing.T) {
	missingParent := uuid.NewV7()

	tests := []struct {
		name     string
		input    UploadFileInput
		storeErr error
		taken    node.Name
		wantErr  error
	}{
		{name: "invalid name", input: UploadFileInput{Name: "a/b", Content: strings.NewReader("x")}, wantErr: node.ErrInvalidName},
		{name: "parent missing", input: UploadFileInput{Name: "a.txt", ParentID: &missingParent, Content: strings.NewReader("x")}, wantErr: ErrParentFolderNotFound},
		{name: "name taken", input: UploadFileInput{Name: "a.txt", Content: strings.NewReader("x")}, taken: "a.txt", wantErr: ErrNameAlreadyTaken},
		{name: "too large", input: UploadFileInput{Name: "a.txt", Content: strings.NewReader("x")}, storeErr: ErrFileTooLarge, wantErr: ErrFileTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, files, contents := newUploadFixture()
			contents.storeErr = tt.storeErr
			if tt.taken != "" {
				files.takenNames[tt.taken] = true
			}

			_, err := uc.Execute(context.Background(), tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(files.created) != 0 {
				t.Error("file was created")
			}
		})
	}
}

func TestUploadFileReportsBothErrorsWhenCleanupFails(t *testing.T) {
	uc, files, contents := newUploadFixture()
	errDatabaseDown := errors.New("db down")
	errDiskReadOnly := errors.New("disk read-only")
	files.createFileErr = errDatabaseDown
	contents.deleteErr = errDiskReadOnly

	_, err := uc.Execute(context.Background(), UploadFileInput{Name: "a.txt", Content: strings.NewReader("hello")})

	if !errors.Is(err, errDatabaseDown) {
		t.Errorf("err = %v, want it to wrap the creation error", err)
	}
	if !errors.Is(err, errDiskReadOnly) {
		t.Errorf("err = %v, want it to wrap the cleanup error", err)
	}
}
