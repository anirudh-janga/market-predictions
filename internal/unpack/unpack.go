// Package unpack writes files that are part of the program to disk, for other programs to
// use.
package unpack

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// To writes the files to a directory inside dir, named after the name and their content,
// and returns its path. It repairs files that are missing or differ, so it can be called
// before each use.
func To(dir, name string, files fs.FS) (string, error) {
	version, err := Version(files)
	if err != nil {
		return "", err
	}
	root := filepath.Join(dir, name+"-"+version)
	err = fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		return file(files, path, filepath.Join(root, filepath.FromSlash(path)))
	})
	return root, err
}

// Version identifies the files by their names and content.
func Version(files fs.FS) (string, error) {
	hash := sha256.New()
	err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := fs.ReadFile(files, path)
		_, _ = fmt.Fprintf(hash, "%s %d\n%s", path, len(text), text) // a hash cannot fail
		return err
	})
	return fmt.Sprintf("%x", hash.Sum(nil))[:12], err
}

// file replaces a file in one step, because another process may be reading it.
func file(files fs.FS, path, to string) error {
	text, err := fs.ReadFile(files, path)
	if err != nil {
		return err
	}
	if present, err := os.ReadFile(to); err == nil && bytes.Equal(present, text) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(to), ".unpack-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }() // fails once it has been renamed
	_, err = temporary.Write(text)
	if err := errors.Join(err, temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), to)
}
