package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

// A name or a UUID is far below 4 KiB: the bound keeps a field from filling the memory.
const maxFormFieldBytes = 4 << 10

type fileUploader interface {
	Execute(ctx context.Context, input nodeuc.UploadFileInput) (node.File, error)
}

type FileHandler struct {
	fileUploader fileUploader
	errorWriter
}

func NewFileHandler(uploader fileUploader, logger *slog.Logger) *FileHandler {
	return &FileHandler{fileUploader: uploader, errorWriter: errorWriter{logger: logger}}
}

func (h *FileHandler) Upload(w http.ResponseWriter, r *http.Request) {
	req, err := readUploadFileRequest(r)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	input, err := req.toInput()
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	file, err := h.fileUploader.Execute(r.Context(), input)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, toFileResponse(file))
}

type uploadFileRequest struct {
	name     string
	parentID *string
	content  io.Reader
}

func (req uploadFileRequest) toInput() (nodeuc.UploadFileInput, error) {
	parentID, err := parseOptionalID("parent_id", req.parentID)
	if err != nil {
		return nodeuc.UploadFileInput{}, err
	}

	return nodeuc.UploadFileInput{Name: req.name, ParentID: parentID, Content: req.content}, nil
}

// The content part is handed over unread, so a large file is never buffered in
// memory or in a temporary file: the fields must come before it.
func readUploadFileRequest(r *http.Request) (uploadFileRequest, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return uploadFileRequest{}, fmt.Errorf("%w: a multipart/form-data body is expected", errMalformed)
	}

	var req uploadFileRequest
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return uploadFileRequest{}, fmt.Errorf("%w: the content part is missing", errMalformed)
		}
		if err != nil {
			return uploadFileRequest{}, fmt.Errorf("%w: %v", errMalformed, err)
		}

		switch part.FormName() {
		case "name":
			req.name, err = readFormField(part)
		case "parent_id":
			var parentID string
			parentID, err = readFormField(part)
			req.parentID = &parentID
		case "content":
			if req.name == "" {
				req.name = part.FileName()
			}
			req.content = part
			return req, nil
		default:
			err = fmt.Errorf("%w: unknown field %q", errMalformed, part.FormName())
		}
		if err != nil {
			return uploadFileRequest{}, err
		}
	}
}

func readFormField(part *multipart.Part) (string, error) {
	value, err := io.ReadAll(io.LimitReader(part, maxFormFieldBytes+1))
	if err != nil {
		return "", fmt.Errorf("%w: reading field %q: %v", errMalformed, part.FormName(), err)
	}
	if len(value) > maxFormFieldBytes {
		return "", fmt.Errorf("%w: field %q is too long", errMalformed, part.FormName())
	}

	return string(value), nil
}
