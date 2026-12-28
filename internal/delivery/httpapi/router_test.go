package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type fakeFolderCreator struct {
	got    nodeuc.CreateFolderInput
	folder node.Folder
	err    error
}

func (f *fakeFolderCreator) Execute(_ context.Context, input nodeuc.CreateFolderInput) (node.Folder, error) {
	f.got = input
	return f.folder, f.err
}

type fakeFileUploader struct {
	got        nodeuc.UploadFileInput
	gotContent string
	file       node.File
	err        error
}

func (f *fakeFileUploader) Execute(_ context.Context, input nodeuc.UploadFileInput) (node.File, error) {
	f.got = input
	if input.Content != nil {
		data, _ := io.ReadAll(input.Content)
		f.gotContent = string(data)
	}
	return f.file, f.err
}

var (
	testTime   = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	photosID   = uuid.MustParse("019b5a2c-6d41-7b3e-9a57-3f1e2d4c6b80")
	photos     = node.Folder{Node: node.Node{ID: photosID, Name: "Photos", CreatedAt: testTime, UpdatedAt: testTime}}
	catPicture = node.File{
		Node:     node.Node{ID: uuid.MustParse("019b5a2c-7000-7b3e-9a57-3f1e2d4c6b81"), Name: "cat.png", ParentID: &photosID, CreatedAt: testTime, UpdatedAt: testTime},
		Size:     2048,
		MimeType: "image/png",
	}
)

type fakeUseCases struct {
	folderCreator  *fakeFolderCreator
	fileUploader   *fakeFileUploader
	childrenLister *fakeChildrenLister
	nodeDeleter    *fakeNodeDeleter
	nodeMover      *fakeNodeMover
	nodeRenamer    *fakeNodeRenamer
}

func serve(fakes fakeUseCases, req *http.Request) *httptest.ResponseRecorder {
	logger := slog.New(slog.DiscardHandler)
	router := NewRouter(
		NewFolderHandler(fakes.folderCreator, logger),
		NewFileHandler(fakes.fileUploader, logger),
		NewNodeHandler(NodeUseCases{
			ChildrenLister: fakes.childrenLister,
			NodeDeleter:    fakes.nodeDeleter,
			NodeMover:      fakes.nodeMover,
			NodeRenamer:    fakes.nodeRenamer,
		}, logger),
	)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func assertNoLeak(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if strings.Contains(rec.Body.String(), "disk full") {
		t.Errorf("body leaks an internal detail: %s", rec.Body)
	}
}

type fakeChildrenLister struct {
	got  nodeuc.ListChildrenInput
	page nodeuc.ChildrenPage
	err  error
}

func (f *fakeChildrenLister) Execute(_ context.Context, input nodeuc.ListChildrenInput) (nodeuc.ChildrenPage, error) {
	f.got = input
	return f.page, f.err
}

type fakeNodeDeleter struct {
	got nodeuc.DeleteNodeInput
	err error
}

func (f *fakeNodeDeleter) Execute(_ context.Context, input nodeuc.DeleteNodeInput) error {
	f.got = input
	return f.err
}

type fakeNodeMover struct {
	got    nodeuc.MoveNodeInput
	called bool
	err    error
}

func (f *fakeNodeMover) Execute(_ context.Context, input nodeuc.MoveNodeInput) error {
	f.got, f.called = input, true
	return f.err
}
