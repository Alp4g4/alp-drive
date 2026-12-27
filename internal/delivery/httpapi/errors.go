package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
	"github.com/Alp4g4/alp-drive/internal/domain/node"
)

// errorWriter turns every error into a status code, in one place for the whole API.
type errorWriter struct {
	logger *slog.Logger
}

func (e errorWriter) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errMalformed):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})

	case errors.Is(err, node.ErrInvalidName):
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: err.Error()})

	case errors.Is(err, nodeuc.ErrParentFolderNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "parent folder not found"})

	case errors.Is(err, nodeuc.ErrNodeNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "node not found"})

	case errors.Is(err, nodeuc.ErrNameAlreadyTaken):
		writeJSON(w, http.StatusConflict, errorResponse{Error: "name already taken in this folder"})

	case errors.Is(err, nodeuc.ErrFolderMovedIntoItself):
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: "a folder cannot be moved into itself"})

	case errors.Is(err, nodeuc.ErrFileTooLarge):
		writeJSON(w, http.StatusRequestEntityTooLarge, errorResponse{Error: "file too large"})

	case errors.Is(err, context.Canceled):
		// the client went away: nobody reads the response
		e.logger.Info("request canceled", "method", r.Method, "path", r.URL.Path)

	default:
		e.logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal error"})
	}
}
