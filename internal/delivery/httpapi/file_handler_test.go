package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
)

type formField struct {
	name, value string
}

func newUploadRequest(t *testing.T, fields []formField, content *formField) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, f := range fields {
		if err := writer.WriteField(f.name, f.value); err != nil {
			t.Fatal(err)
		}
	}
	if content != nil {
		part, err := writer.CreateFormFile("content", content.name)
		if err != nil {
			t.Fatal(err)
		}
		part.Write([]byte(content.value))
	}
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/files", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestUploadFilePassesStreamAndPresentsFile(t *testing.T) {
	uploader := &fakeFileUploader{file: catPicture}
	req := newUploadRequest(t,
		[]formField{{"name", "cat.png"}, {"parent_id", photosID.String()}},
		&formField{name: "IMG_001.png", value: "png bytes"},
	)

	rec := serve(fakeUseCases{fileUploader: uploader}, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", rec.Code, rec.Body)
	}
	if uploader.got.Name != "cat.png" || uploader.got.ParentID == nil || *uploader.got.ParentID != photosID {
		t.Errorf("input = %+v", uploader.got)
	}
	if uploader.gotContent != "png bytes" {
		t.Errorf("content = %q, want %q", uploader.gotContent, "png bytes")
	}

	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["kind"] != "file" || got["parent_id"] != photosID.String() || got["size"] != float64(2048) || got["mime_type"] != "image/png" {
		t.Errorf("response = %v", got)
	}
}

func TestUploadFileUsesFileNameWhenNameIsMissing(t *testing.T) {
	uploader := &fakeFileUploader{file: catPicture}

	serve(fakeUseCases{fileUploader: uploader}, newUploadRequest(t, nil, &formField{name: "IMG_001.png", value: "x"}))

	if uploader.got.Name != "IMG_001.png" || uploader.got.ParentID != nil {
		t.Errorf("input = %+v, want the file name at the root", uploader.got)
	}
}

func TestUploadFileFails(t *testing.T) {
	content := &formField{name: "a.txt", value: "x"}

	tests := []struct {
		name       string
		req        func(t *testing.T) *http.Request
		ucErr      error
		wantStatus int
		wantBody   string
	}{
		{
			name: "not multipart",
			req: func(t *testing.T) *http.Request {
				return httptest.NewRequest(http.MethodPost, "/api/files", strings.NewReader("x"))
			},
			wantStatus: http.StatusBadRequest, wantBody: "multipart/form-data",
		},
		{
			name:       "content missing",
			req:        func(t *testing.T) *http.Request { return newUploadRequest(t, []formField{{"name", "a"}}, nil) },
			wantStatus: http.StatusBadRequest, wantBody: "content part is missing",
		},
		{
			name:       "unknown field",
			req:        func(t *testing.T) *http.Request { return newUploadRequest(t, []formField{{"nom", "a"}}, content) },
			wantStatus: http.StatusBadRequest, wantBody: "unknown field",
		},
		{
			name: "field too long",
			req: func(t *testing.T) *http.Request {
				return newUploadRequest(t, []formField{{"name", strings.Repeat("a", maxFormFieldBytes+1)}}, content)
			},
			wantStatus: http.StatusBadRequest, wantBody: "too long",
		},
		{
			name: "parent not a uuid",
			req: func(t *testing.T) *http.Request {
				return newUploadRequest(t, []formField{{"parent_id", "42"}}, content)
			},
			wantStatus: http.StatusBadRequest, wantBody: "parent_id must be a uuid",
		},
		{
			name:  "file too large",
			req:   func(t *testing.T) *http.Request { return newUploadRequest(t, nil, content) },
			ucErr: fmt.Errorf("storing content: %w", nodeuc.ErrFileTooLarge), wantStatus: http.StatusRequestEntityTooLarge, wantBody: "file too large",
		},
		{
			name:  "name taken",
			req:   func(t *testing.T) *http.Request { return newUploadRequest(t, nil, content) },
			ucErr: nodeuc.ErrNameAlreadyTaken, wantStatus: http.StatusConflict, wantBody: "name already taken",
		},
		{
			name:  "unknown error",
			req:   func(t *testing.T) *http.Request { return newUploadRequest(t, nil, content) },
			ucErr: errors.New("disk full"), wantStatus: http.StatusInternalServerError, wantBody: "internal error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uploader := &fakeFileUploader{file: catPicture, err: tt.ucErr}
			rec := serve(fakeUseCases{fileUploader: uploader}, tt.req(t))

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
