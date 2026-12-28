package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"uuid"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

type childrenLister interface {
	Execute(ctx context.Context, input nodeuc.ListChildrenInput) (nodeuc.ChildrenPage, error)
}

type nodeDeleter interface {
	Execute(ctx context.Context, input nodeuc.DeleteNodeInput) error
}

type nodeMover interface {
	Execute(ctx context.Context, input nodeuc.MoveNodeInput) error
}

type nodeRenamer interface {
	Execute(ctx context.Context, input nodeuc.RenameNodeInput) error
}

type NodeUseCases struct {
	ChildrenLister childrenLister
	NodeDeleter    nodeDeleter
	NodeMover      nodeMover
	NodeRenamer    nodeRenamer
}

type NodeHandler struct {
	useCases NodeUseCases
	errorWriter
}

func NewNodeHandler(useCases NodeUseCases, logger *slog.Logger) *NodeHandler {
	return &NodeHandler{useCases: useCases, errorWriter: errorWriter{logger: logger}}
}

func (h *NodeHandler) List(w http.ResponseWriter, r *http.Request) {
	input, err := listNodesQuery(r.URL.Query()).toInput()
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	page, err := h.useCases.ChildrenLister.Execute(r.Context(), input)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, toNodeListResponse(page))
}

func (h *NodeHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID("id", r.PathValue("id"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	if err := h.useCases.NodeDeleter.Execute(r.Context(), nodeuc.DeleteNodeInput{ID: id}); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *NodeHandler) Move(w http.ResponseWriter, r *http.Request) {
	id, err := parseID("id", r.PathValue("id"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	var req moveNodeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeError(w, r, err)
		return
	}

	input, err := req.toInput(id)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	if err := h.useCases.NodeMover.Execute(r.Context(), input); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *NodeHandler) Rename(w http.ResponseWriter, r *http.Request) {
	id, err := parseID("id", r.PathValue("id"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	var req renameNodeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		h.writeError(w, r, err)
		return
	}

	if err := h.useCases.NodeRenamer.Execute(r.Context(), req.toInput(id)); err != nil {
		h.writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type renameNodeRequest struct {
	Name string `json:"name"`
}

func (req renameNodeRequest) toInput(id uuid.UUID) nodeuc.RenameNodeInput {
	return nodeuc.RenameNodeInput{ID: id, Name: req.Name}
}

type moveNodeRequest struct {
	ParentID *string `json:"parent_id"`
}

func (req moveNodeRequest) toInput(id uuid.UUID) (nodeuc.MoveNodeInput, error) {
	if req.ParentID == nil {
		return nodeuc.MoveNodeInput{ID: id}, nil
	}

	// not parseOptionalID: it reads "" as the root, and a move must not go there by mistake
	parentID, err := parseID("parent_id", *req.ParentID)
	if err != nil {
		return nodeuc.MoveNodeInput{}, err
	}

	return nodeuc.MoveNodeInput{ID: id, ParentID: &parentID}, nil
}

type listNodesQuery url.Values

func (q listNodesQuery) toInput() (nodeuc.ListChildrenInput, error) {
	values := url.Values(q)

	parentID, err := parseOptionalID("parent_id", findQueryParam(values, "parent_id"))
	if err != nil {
		return nodeuc.ListChildrenInput{}, err
	}

	cursor, err := parseOptionalID("cursor", findQueryParam(values, "cursor"))
	if err != nil {
		return nodeuc.ListChildrenInput{}, err
	}

	var limit int64
	if raw := values.Get("limit"); raw != "" {
		limit, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || limit <= 0 {
			return nodeuc.ListChildrenInput{}, fmt.Errorf("%w: limit must be a positive integer", errMalformed)
		}
	}

	return nodeuc.ListChildrenInput{ParentID: parentID, Cursor: cursor, Limit: limit}, nil
}

type nodeResponse struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	ParentID  *string   `json:"parent_id"`
	Size      *int64    `json:"size,omitempty"`
	MimeType  *string   `json:"mime_type,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type nodeListResponse struct {
	Items      []nodeResponse `json:"items"`
	NextCursor *string        `json:"next_cursor"`
}

func toFolderResponse(folder node.Folder) nodeResponse {
	return nodeResponse{
		ID:        folder.ID.String(),
		Kind:      "folder",
		Name:      string(folder.Name),
		ParentID:  formatOptionalID(folder.ParentID),
		CreatedAt: folder.CreatedAt,
		UpdatedAt: folder.UpdatedAt,
	}
}

func toFileResponse(file node.File) nodeResponse {
	return nodeResponse{
		ID:        file.ID.String(),
		Kind:      "file",
		Name:      string(file.Name),
		ParentID:  formatOptionalID(file.ParentID),
		Size:      &file.Size,
		MimeType:  &file.MimeType,
		CreatedAt: file.CreatedAt,
		UpdatedAt: file.UpdatedAt,
	}
}

func toNodeListResponse(page nodeuc.ChildrenPage) nodeListResponse {
	items := make([]nodeResponse, 0, len(page.Folders)+len(page.Files))
	for _, folder := range page.Folders {
		items = append(items, toFolderResponse(folder))
	}
	for _, file := range page.Files {
		items = append(items, toFileResponse(file))
	}

	return nodeListResponse{Items: items, NextCursor: formatOptionalID(page.NextCursor)}
}

func parseOptionalID(field string, raw *string) (*uuid.UUID, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}

	id, err := parseID(field, *raw)
	if err != nil {
		return nil, err
	}

	return &id, nil
}

func parseID(field, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("%w: %s must be a uuid", errMalformed, field)
	}

	return id, nil
}

func formatOptionalID(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}

	s := id.String()
	return &s
}

func findQueryParam(values url.Values, key string) *string {
	if !values.Has(key) {
		return nil
	}

	value := values.Get(key)
	return &value
}
