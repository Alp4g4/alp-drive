package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

func TestCreateFolder(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		ucErr      error
		wantStatus int
		wantBody   string
	}{
		{name: "created", body: `{"name":"Photos"}`, wantStatus: http.StatusCreated, wantBody: `"name":"Photos"`},
		{name: "malformed json", body: `{"name":`, wantStatus: http.StatusBadRequest, wantBody: "malformed request"},
		{name: "unknown field", body: `{"nom":"Photos"}`, wantStatus: http.StatusBadRequest, wantBody: "unknown field"},
		{name: "parent not a uuid", body: `{"name":"a","parent_id":"42"}`, wantStatus: http.StatusBadRequest, wantBody: "parent_id must be a uuid"},
		{name: "invalid name", body: `{"name":"a/b"}`, ucErr: node.ErrInvalidName, wantStatus: http.StatusUnprocessableEntity, wantBody: "invalid node name"},
		{name: "parent missing", body: `{"name":"a"}`, ucErr: nodeuc.ErrParentFolderNotFound, wantStatus: http.StatusNotFound, wantBody: "parent folder not found"},
		{name: "name taken", body: `{"name":"a"}`, ucErr: nodeuc.ErrNameAlreadyTaken, wantStatus: http.StatusConflict, wantBody: "name already taken"},
		{name: "unknown error", body: `{"name":"a"}`, ucErr: errors.New("disk full"), wantStatus: http.StatusInternalServerError, wantBody: "internal error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			creator := &fakeFolderCreator{folder: photos, err: tt.ucErr}
			rec := serve(fakeUseCases{folderCreator: creator}, httptest.NewRequest(http.MethodPost, "/api/folders", strings.NewReader(tt.body)))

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

func TestCreateFolderPassesInputAndPresentsFolder(t *testing.T) {
	creator := &fakeFolderCreator{folder: photos}
	body := fmt.Sprintf(`{"name":"2026","parent_id":%q}`, photosID)
	rec := serve(fakeUseCases{folderCreator: creator}, httptest.NewRequest(http.MethodPost, "/api/folders", strings.NewReader(body)))

	if creator.got.Name != "2026" || creator.got.ParentID == nil || *creator.got.ParentID != photosID {
		t.Errorf("input = %+v", creator.got)
	}

	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"id": photosID.String(), "kind": "folder", "name": "Photos", "parent_id": nil,
		"created_at": "2026-12-26T12:00:00Z", "updated_at": "2026-12-26T12:00:00Z",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("response has %d fields, want %d: %v", len(got), len(want), got)
	}
}
