package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

func listNodes(lister *fakeChildrenLister, target string) *httptest.ResponseRecorder {
	return serve(fakeUseCases{childrenLister: lister}, httptest.NewRequest(http.MethodGet, target, nil))
}

func TestListNodesPassesTheQuery(t *testing.T) {
	cursor := uuid.NewV7()

	tests := map[string]struct {
		target string
		want   nodeuc.ListChildrenInput
	}{
		"root":             {target: "/api/nodes", want: nodeuc.ListChildrenInput{}},
		"folder":           {target: "/api/nodes?parent_id=" + photosID.String(), want: nodeuc.ListChildrenInput{ParentID: &photosID}},
		"cursor and limit": {target: "/api/nodes?cursor=" + cursor.String() + "&limit=20", want: nodeuc.ListChildrenInput{Cursor: &cursor, Limit: 20}},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			lister := &fakeChildrenLister{}
			rec := listNodes(lister, tt.target)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d (body: %s)", rec.Code, rec.Body)
			}
			if !isSameID(lister.got.ParentID, tt.want.ParentID) || !isSameID(lister.got.Cursor, tt.want.Cursor) || lister.got.Limit != tt.want.Limit {
				t.Errorf("input = %+v, want %+v", lister.got, tt.want)
			}
		})
	}
}

func isSameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func TestListNodesPresentsFoldersThenFiles(t *testing.T) {
	next := catPicture.ID
	lister := &fakeChildrenLister{page: nodeuc.ChildrenPage{
		Children:   nodeuc.Children{Folders: []node.Folder{photos}, Files: []node.File{catPicture}},
		NextCursor: &next,
	}}

	rec := listNodes(lister, "/api/nodes")

	var got struct {
		Items      []map[string]any `json:"items"`
		NextCursor string           `json:"next_cursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 || got.NextCursor != next.String() {
		t.Fatalf("response = %s", rec.Body)
	}

	folder, file := got.Items[0], got.Items[1]
	if folder["kind"] != "folder" || folder["name"] != "Photos" {
		t.Errorf("first item = %v, want the folder", folder)
	}
	if _, hasSize := folder["size"]; hasSize {
		t.Errorf("folder has a size: %v", folder)
	}
	if file["kind"] != "file" || file["size"] != float64(2048) || file["mime_type"] != "image/png" {
		t.Errorf("second item = %v, want the file with its size and mime type", file)
	}
}

func TestListNodesEmptyFolderIsAnEmptyList(t *testing.T) {
	rec := listNodes(&fakeChildrenLister{}, "/api/nodes")

	if body := strings.TrimSpace(rec.Body.String()); body != `{"items":[],"next_cursor":null}` {
		t.Errorf("body = %s", body)
	}
}

func TestListNodesFails(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		ucErr      error
		wantStatus int
		wantBody   string
	}{
		{name: "parent not a uuid", target: "/api/nodes?parent_id=42", wantStatus: http.StatusBadRequest, wantBody: "parent_id must be a uuid"},
		{name: "cursor not a uuid", target: "/api/nodes?cursor=42", wantStatus: http.StatusBadRequest, wantBody: "cursor must be a uuid"},
		{name: "limit not a number", target: "/api/nodes?limit=ten", wantStatus: http.StatusBadRequest, wantBody: "limit must be a positive integer"},
		{name: "limit zero", target: "/api/nodes?limit=0", wantStatus: http.StatusBadRequest, wantBody: "limit must be a positive integer"},
		{name: "parent missing", target: "/api/nodes", ucErr: nodeuc.ErrParentFolderNotFound, wantStatus: http.StatusNotFound, wantBody: "parent folder not found"},
		{name: "unknown error", target: "/api/nodes", ucErr: errors.New("disk full"), wantStatus: http.StatusInternalServerError, wantBody: "internal error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := listNodes(&fakeChildrenLister{err: tt.ucErr}, tt.target)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %s, want it to contain %q", rec.Body, tt.wantBody)
			}
			assertNoLeak(t, rec)
		})
	}
}

func deleteNode(deleter *fakeNodeDeleter, id string) *httptest.ResponseRecorder {
	return serve(fakeUseCases{nodeDeleter: deleter}, httptest.NewRequest(http.MethodDelete, "/api/nodes/"+id, nil))
}

func TestDeleteNodeAnswersNoContent(t *testing.T) {
	deleter := &fakeNodeDeleter{}

	rec := deleteNode(deleter, photosID.String())

	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Errorf("status = %d, body = %q, want 204 and no body", rec.Code, rec.Body)
	}
	if deleter.got.ID != photosID {
		t.Errorf("input ID = %s, want %s", deleter.got.ID, photosID)
	}
}

func TestDeleteNodeMapsErrors(t *testing.T) {
	tests := map[string]struct {
		id         string
		err        error
		wantStatus int
		wantBody   string
	}{
		"unknown node": {id: photosID.String(), err: nodeuc.ErrNodeNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"node not found"}`},
		"not a uuid":   {id: "photos", wantStatus: http.StatusBadRequest, wantBody: "id must be a uuid"},
		"failure":      {id: photosID.String(), err: errors.New("disk error"), wantStatus: http.StatusInternalServerError, wantBody: `{"error":"internal error"}`},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			rec := deleteNode(&fakeNodeDeleter{err: tt.err}, tt.id)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %s, want it to contain %q", rec.Body, tt.wantBody)
			}
			assertNoLeak(t, rec)
		})
	}
}

func moveNode(mover *fakeNodeMover, id, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/nodes/"+id+"/move", strings.NewReader(body))
	return serve(fakeUseCases{nodeMover: mover}, req)
}

func TestMoveNodeAnswersNoContent(t *testing.T) {
	tests := map[string]struct {
		body         string
		wantParentID *uuid.UUID
	}{
		"into a folder":     {body: `{"parent_id":"` + photosID.String() + `"}`, wantParentID: &photosID},
		"null parent":       {body: `{"parent_id":null}`},
		"without parent_id": {body: `{}`},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			mover := &fakeNodeMover{}

			rec := moveNode(mover, catPicture.ID.String(), tt.body)

			if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
				t.Errorf("status = %d, body = %q, want 204 and no body", rec.Code, rec.Body)
			}
			if mover.got.ID != catPicture.ID || !isSameID(mover.got.ParentID, tt.wantParentID) {
				t.Errorf("input = %+v, want node %s into %v", mover.got, catPicture.ID, tt.wantParentID)
			}
		})
	}
}

func TestMoveNodeRejectsAMalformedRequest(t *testing.T) {
	valid := photosID.String()
	tests := map[string]struct {
		id, body string
	}{
		"id not a uuid":       {id: "photos", body: `{}`},
		"parent not a uuid":   {id: valid, body: `{"parent_id":"photos"}`},
		"empty parent":        {id: valid, body: `{"parent_id":""}`},
		"parent not a string": {id: valid, body: `{"parent_id":42}`},
		"unknown field":       {id: valid, body: `{"parent":null}`},
		"empty body":          {id: valid, body: ""},
		"not json":            {id: valid, body: "photos"},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			mover := &fakeNodeMover{}

			rec := moveNode(mover, tt.id, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400 (body: %s)", rec.Code, rec.Body)
			}
			if mover.called {
				t.Error("the use case was called")
			}
		})
	}
}

func TestMoveNodeMapsErrors(t *testing.T) {
	tests := map[string]struct {
		err        error
		wantStatus int
		wantBody   string
	}{
		"unknown node":   {err: nodeuc.ErrNodeNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"node not found"}`},
		"unknown target": {err: nodeuc.ErrParentFolderNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"parent folder not found"}`},
		"name taken":     {err: nodeuc.ErrNameAlreadyTaken, wantStatus: http.StatusConflict, wantBody: `{"error":"name already taken in this folder"}`},
		"into itself":    {err: nodeuc.ErrFolderMovedIntoItself, wantStatus: http.StatusUnprocessableEntity, wantBody: `{"error":"a folder cannot be moved into itself"}`},
		"failure":        {err: errors.New("disk full"), wantStatus: http.StatusInternalServerError, wantBody: `{"error":"internal error"}`},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			rec := moveNode(&fakeNodeMover{err: tt.err}, photosID.String(), `{}`)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %s, want it to contain %q", rec.Body, tt.wantBody)
			}
			assertNoLeak(t, rec)
		})
	}
}

type fakeNodeRenamer struct {
	got    nodeuc.RenameNodeInput
	called bool
	err    error
}

func (f *fakeNodeRenamer) Execute(_ context.Context, input nodeuc.RenameNodeInput) error {
	f.got, f.called = input, true
	return f.err
}

func renameNode(renamer *fakeNodeRenamer, id, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPatch, "/api/nodes/"+id, strings.NewReader(body))
	return serve(fakeUseCases{nodeRenamer: renamer}, req)
}

func TestRenameNodeAnswersNoContent(t *testing.T) {
	tests := map[string]struct {
		body     string
		wantName string
	}{
		"a name":       {body: `{"name":"dog.png"}`, wantName: "dog.png"},
		"null name":    {body: `{"name":null}`},
		"without name": {body: `{}`},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			renamer := &fakeNodeRenamer{}

			rec := renameNode(renamer, catPicture.ID.String(), tt.body)

			if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
				t.Errorf("status = %d, body = %q, want 204 and no body", rec.Code, rec.Body)
			}
			want := nodeuc.RenameNodeInput{ID: catPicture.ID, Name: tt.wantName}
			if renamer.got != want {
				t.Errorf("input = %+v, want %+v", renamer.got, want)
			}
		})
	}
}

func TestRenameNodeRejectsAMalformedRequest(t *testing.T) {
	valid := photosID.String()
	tests := map[string]struct {
		id, body string
	}{
		"id not a uuid":     {id: "photos", body: `{"name":"a"}`},
		"name not a string": {id: valid, body: `{"name":42}`},
		"parent_id":         {id: valid, body: `{"name":"a","parent_id":null}`},
		"unknown field":     {id: valid, body: `{"title":"a"}`},
		"empty body":        {id: valid, body: ""},
		"not json":          {id: valid, body: "photos"},
		"two objects":       {id: valid, body: `{"name":"a"}{}`},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			renamer := &fakeNodeRenamer{}

			rec := renameNode(renamer, tt.id, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400 (body: %s)", rec.Code, rec.Body)
			}
			if renamer.called {
				t.Error("the use case was called")
			}
		})
	}
}

func TestRenameNodeMapsErrors(t *testing.T) {
	tests := map[string]struct {
		err        error
		wantStatus int
		wantBody   string
	}{
		"invalid name": {err: node.ErrInvalidName, wantStatus: http.StatusUnprocessableEntity, wantBody: `{"error":"` + node.ErrInvalidName.Error() + `"}`},
		"unknown node": {err: nodeuc.ErrNodeNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"node not found"}`},
		"name taken":   {err: nodeuc.ErrNameAlreadyTaken, wantStatus: http.StatusConflict, wantBody: `{"error":"name already taken in this folder"}`},
		"failure":      {err: errors.New("disk full"), wantStatus: http.StatusInternalServerError, wantBody: `{"error":"internal error"}`},
	}

	for label, tt := range tests {
		t.Run(label, func(t *testing.T) {
			rec := renameNode(&fakeNodeRenamer{err: tt.err}, photosID.String(), `{"name":"a"}`)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %s, want it to contain %q", rec.Body, tt.wantBody)
			}
			assertNoLeak(t, rec)
		})
	}
}
