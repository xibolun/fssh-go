// Package version exposes build-time version metadata for the fssh CLI.
package version

import "fmt"

// Value can be overridden in release builds with:
//
//	-ldflags "-X github.com/xibolun/fssh-go/internal/version.Value=v0.1.0"
var Value = "dev"

// String returns the user-facing version without a trailing newline.
func String() string {
	return Format(Value)
}

// Format returns the stable user-facing representation of a version value.
func Format(value string) string {
	if value == "" {
		value = "dev"
	}
	return fmt.Sprintf("fssh %s", value)
}
