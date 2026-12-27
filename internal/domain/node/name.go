package node

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const maxNameBytes = 255

type Name string

func ParseName(raw string) (Name, error) {
	name := strings.TrimSpace(raw)

	switch {
	case name == "":
		return "", fmt.Errorf("%w: name is empty", ErrInvalidName)
	case name == "." || name == "..":
		return "", fmt.Errorf("%w: %q is reserved", ErrInvalidName, name)
	case len(name) > maxNameBytes:
		return "", fmt.Errorf("%w: name exceeds %d bytes", ErrInvalidName, maxNameBytes)
	case !utf8.ValidString(name):
		return "", fmt.Errorf("%w: name is not valid UTF-8", ErrInvalidName)
	case strings.ContainsAny(name, "/\x00"):
		return "", fmt.Errorf("%w: name contains '/' or a null byte", ErrInvalidName)
	}

	return Name(name), nil
}
