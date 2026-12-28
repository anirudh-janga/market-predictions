// Package secret keeps a short text, such as a token, in a file that only the user can read.
package secret

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// File is where one secret is kept.
type File struct{ path string }

// NewFile returns the file at a path. It need not exist yet.
func NewFile(path string) File { return File{path} }

// Load returns the secret, or an empty text if none was saved.
func (f File) Load() (string, error) {
	text, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(text)), err
}

// Save replaces the secret in one step, so that another process never reads a part of it.
func (f File) Save(text string) error {
	temporary, err := os.CreateTemp(filepath.Dir(f.path), ".secret-") // only the user can read these
	if err != nil {
		return fmt.Errorf("keep the secret: %w", err)
	}
	defer func() { _ = os.Remove(temporary.Name()) }() // fails once it has been renamed
	_, err = temporary.WriteString(text + "\n")
	if err := errors.Join(err, temporary.Close()); err != nil {
		return fmt.Errorf("keep the secret: %w", err)
	}
	return os.Rename(temporary.Name(), f.path)
}
