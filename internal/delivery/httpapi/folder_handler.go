package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type folderCreator interface {
	Execute(ctx context.Context, input nodeuc.CreateFolderInput) (node.Folder, error)
}

type FolderHandler struct {
	folderCreator folderCreator
	errorWriter
}

func NewFolderHandler(creator folderCreator, logger *slog.Logger) *FolderHandler {
	return &FolderHandler{folderCreator: creator, errorWriter: errorWriter{logger: logger}}
}

func (h *FolderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createFolderRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeError(w, r, err)
		return
	}

	input, err := req.toInput()
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	folder, err := h.folderCreator.Execute(r.Context(), input)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, toFolderResponse(folder))
}

type createFolderRequest struct {
	Name     string  `json:"name"`
	ParentID *string `json:"parent_id"`
}

func (req createFolderRequest) toInput() (nodeuc.CreateFolderInput, error) {
	parentID, err := parseOptionalID("parent_id", req.ParentID)
	if err != nil {
		return nodeuc.CreateFolderInput{}, err
	}

	return nodeuc.CreateFolderInput{Name: req.Name, ParentID: parentID}, nil
}
