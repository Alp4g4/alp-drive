package httpapi

import "net/http"

func NewRouter(folders *FolderHandler, files *FileHandler, nodes *NodeHandler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/folders", folders.Create)
	mux.HandleFunc("POST /api/files", files.Upload)
	mux.HandleFunc("GET /api/nodes", nodes.List)
	mux.HandleFunc("PATCH /api/nodes/{id}", nodes.Rename)
	mux.HandleFunc("DELETE /api/nodes/{id}", nodes.Delete)
	mux.HandleFunc("POST /api/nodes/{id}/move", nodes.Move)
	return mux
}
