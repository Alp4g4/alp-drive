package node

import "errors"

var (
	ErrParentFolderNotFound = errors.New("parent folder not found")
	ErrNameAlreadyTaken     = errors.New("name already taken in this folder")
	ErrFileTooLarge         = errors.New("file too large")
)
