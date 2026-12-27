package node

import (
	"errors"
	"strings"
	"testing"
)

func TestParseNameTrimsSpaces(t *testing.T) {
	name, err := ParseName("  report.pdf ")
	if err != nil {
		t.Fatalf("ParseName: %v", err)
	}
	if name != "report.pdf" {
		t.Errorf("name = %q, want %q", name, "report.pdf")
	}
}

func TestParseNameRejectsInvalidNames(t *testing.T) {
	invalid := map[string]string{
		"empty":        "",
		"only spaces":  "   ",
		"dot":          ".",
		"dot dot":      "..",
		"slash":        "a/b",
		"null byte":    "a\x00b",
		"invalid utf8": "\xff",
		"too long":     strings.Repeat("a", maxNameBytes+1),
	}

	for label, raw := range invalid {
		t.Run(label, func(t *testing.T) {
			if _, err := ParseName(raw); !errors.Is(err, ErrInvalidName) {
				t.Errorf("err = %v, want ErrInvalidName", err)
			}
		})
	}
}
