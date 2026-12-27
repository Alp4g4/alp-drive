package node

import "errors"

var (
	ErrParentFolderNotFound = errors.New("parent folder not found")
	ErrNameAlreadyTaken     = errors.New("name already taken in this folder")
	ErrNodeNotFound         = errors.New("node not found")
	ErrFileTooLarge         = errors.New("file too large")
)
