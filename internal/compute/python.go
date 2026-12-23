package compute

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed worker/worker.py worker/worker.py.lock worker/marketmath/*.py
var scripts embed.FS

// Python returns the command of the real worker. Its scripts are written to a directory
// inside dir. The interpreter is the one given, which must have the packages. If none is
// given, uv installs the locked packages on first use.
func Python(dir, interpreter string) Command {
	return func(ctx context.Context) (*exec.Cmd, error) {
		script, err := unpack(dir)
		if err != nil {
			return nil, fmt.Errorf("unpack the calculations: %w", err)
		}
		python := interpreter
		if python == "" {
			if python, err = prepare(ctx, script); err != nil {
				return nil, err
			}
		}
		// Not bound to the context of one call, because the worker serves later ones too.
		cmd := exec.Command(python, script)
		cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1", "PYTHONUTF8=1")
		return cmd, nil
	}
}

// unpack writes the scripts to a directory named after their content, and returns the path
// of the one to run.
func unpack(dir string) (string, error) {
	version, err := Version()
	if err != nil {
		return "", err
	}
	root := filepath.Join(dir, "worker-"+version)
	script := filepath.Join(root, "worker", "worker.py")
	if _, err := os.Stat(root); err == nil {
		return script, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// Another process may unpack at the same time, so the directory appears complete or not at all.
	temporary, err := os.MkdirTemp(dir, "unpack-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(temporary) }()
	if err := os.CopyFS(temporary, scripts); err != nil {
		return "", err
	}
	if err := os.Rename(temporary, root); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	return script, nil
}

// Version identifies the scripts and the packages they are locked to.
func Version() (string, error) {
	hash := sha256.New()
	err := fs.WalkDir(scripts, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := scripts.ReadFile(path)
		_, _ = fmt.Fprintf(hash, "%s %d\n%s", path, len(text), text) // a hash cannot fail
		return err
	})
	return fmt.Sprintf("%x", hash.Sum(nil))[:12], err
}

// prepare has uv install the packages and returns the interpreter that has them. The worker
// is then started without uv in between, so that stopping it stops the calculation.
func prepare(ctx context.Context, script string) (string, error) {
	uv, err := exec.LookPath("uv")
	if err != nil {
		return "", fmt.Errorf("%w: install uv (https://docs.astral.sh/uv/), or set MARKETPRED_PYTHON to a Python that has numpy, scipy, statsmodels and arch", ErrUnavailable)
	}
	if _, err := output(ctx, uv, "sync", "--quiet", "--locked", "--script", script); err != nil {
		return "", fmt.Errorf("%w: install Python packages: %w", ErrUnavailable, err)
	}
	python, err := output(ctx, uv, "python", "find", "--script", script)
	if err != nil {
		return "", fmt.Errorf("%w: find Python: %w", ErrUnavailable, err)
	}
	return python, nil
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	text, err := exec.CommandContext(ctx, name, args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", fmt.Errorf("%w: %s", err, bytes.TrimSpace(exit.Stderr))
	}
	return strings.TrimSpace(string(text)), err
}

// decodeStrictly refuses fields that the Go side does not know.
func decodeStrictly(raw []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(out)
}
