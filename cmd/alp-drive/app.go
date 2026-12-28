package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	nodeuc "github.com/Alp4g4/alp-drive/internal/application/usecases/node"
	"github.com/Alp4g4/alp-drive/internal/delivery/httpapi"
	"github.com/Alp4g4/alp-drive/internal/infrastructure/localfs"
	"github.com/Alp4g4/alp-drive/internal/infrastructure/sqlite"
	"github.com/Alp4g4/alp-drive/internal/infrastructure/system"
)

type UseCases struct {
	CreateFolder *nodeuc.CreateFolderUC
	UploadFile   *nodeuc.UploadFileUC
	ListChildren *nodeuc.ListChildrenUC
	DeleteNode   *nodeuc.DeleteNodeUC
	MoveNode     *nodeuc.MoveNodeUC
	RenameNode   *nodeuc.RenameNodeUC
}

type App struct {
	cfg        Config
	useCases   UseCases
	httpServer *http.Server
	closers    []func() error
}

func NewApp(cfg Config) (*App, error) {
	if err := os.MkdirAll(cfg.ContentDir, 0o750); err != nil {
		return nil, fmt.Errorf("creating content directory %s: %w", cfg.ContentDir, err)
	}

	db, err := sqlite.Open(context.Background(), cfg.DatabasePath)
	if err != nil {
		return nil, err
	}

	nodes := sqlite.NewNodeStore(db)
	contents := localfs.NewContentStore(cfg.ContentDir, cfg.MaxFileSizeBytes)
	clk := system.NewClock()

	useCases := UseCases{
		CreateFolder: nodeuc.NewCreateFolderUC(nodes, clk),
		UploadFile:   nodeuc.NewUploadFileUC(nodes, contents, clk),
		ListChildren: nodeuc.NewListChildrenUC(nodes),
		DeleteNode:   nodeuc.NewDeleteNodeUC(nodes, contents),
		MoveNode:     nodeuc.NewMoveNodeUC(nodes, clk),
		RenameNode:   nodeuc.NewRenameNodeUC(nodes, clk),
	}

	logger := newLogger(cfg)
	folders := httpapi.NewFolderHandler(useCases.CreateFolder, logger)
	files := httpapi.NewFileHandler(useCases.UploadFile, logger)
	children := httpapi.NewNodeHandler(httpapi.NodeUseCases{
		ChildrenLister: useCases.ListChildren,
		NodeDeleter:    useCases.DeleteNode,
		NodeMover:      useCases.MoveNode,
		NodeRenamer:    useCases.RenameNode,
	}, logger)
	server := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: httpapi.NewRouter(folders, files, children),
		// no ReadTimeout: it would cut the upload of a large file on a slow connection
		ReadHeaderTimeout: 5 * time.Second,
	}

	return &App{cfg: cfg, useCases: useCases, httpServer: server, closers: []func() error{db.Close}}, nil
}

func (a *App) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", a.cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", a.cfg.HTTPAddr, err)
	}
	fmt.Fprintf(os.Stderr, "listening on %s\n", listener.Addr())

	serveErr := make(chan error, 1)
	go func() { serveErr <- a.httpServer.Serve(listener) }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serving http: %w", err)
	case <-ctx.Done():
	}

	return a.shutdownServer(serveErr)
}

// Shutdown gets a fresh context: ctx is already cancelled, and passing it
// would cut the requests in progress at once.
func (a *App) shutdownServer(serveErr <-chan error) error {
	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.ShutdownTimeout)
	defer cancel()

	if err := a.httpServer.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutting down http server: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serving http: %w", err)
	}
	return nil
}

func (a *App) Close() {
	for i := len(a.closers) - 1; i >= 0; i-- {
		if err := a.closers[i](); err != nil {
			fmt.Fprintf(os.Stderr, "closing resource: %v\n", err)
		}
	}
}

func newLogger(cfg Config) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
}
