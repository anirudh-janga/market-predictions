package compute

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
			python, err = prepare(ctx, script)
		} else {
			err = check(ctx, python)
		}
		if err != nil {
			return nil, err
		}
		// Not bound to the context of one call, because the worker serves later ones too.
		cmd := exec.Command(python, script)
		cmd.Env = environment()
		return cmd, nil
	}
}

// environment is the user's, without what could bring in other packages, and without the
// contact address, which is for the SEC alone.
func environment() []string {
	kept := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains([]string{"PYTHONPATH", "PYTHONHOME", "MARKETPRED_SEC_CONTACT"}, name)
	})
	return append(kept, "PYTHONDONTWRITEBYTECODE=1", "PYTHONUTF8=1", "PYTHONNOUSERSITE=1")
}

// unpack writes the scripts to a directory named after their content, and returns the path
// of the one to run. It repairs files that are missing or differ.
func unpack(dir string) (string, error) {
	version, err := Version()
	if err != nil {
		return "", err
	}
	root := filepath.Join(dir, "worker-"+version)
	err = fs.WalkDir(scripts, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		return unpackFile(path, filepath.Join(root, filepath.FromSlash(path)))
	})
	return filepath.Join(root, "worker", "worker.py"), err
}

// unpackFile replaces a file in one step, because another process may be reading it.
func unpackFile(path, to string) error {
	text, err := scripts.ReadFile(path)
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
		return "", fmt.Errorf("install Python packages: %w", err)
	}
	python, err := output(ctx, uv, "python", "find", "--script", script)
	if err != nil {
		return "", fmt.Errorf("find Python: %w", err)
	}
	return python, nil
}

// requirements fails with a readable message if a Python cannot run the worker.
const requirements = `
import sys
from importlib.metadata import PackageNotFoundError, version
if sys.version_info < (3, 12):
    sys.exit("Python 3.12 or later is needed")
for name in ("numpy", "scipy", "statsmodels", "arch"):
    try:
        version(name)
    except PackageNotFoundError:
        sys.exit("the package " + name + " is missing")
`

func check(ctx context.Context, python string) error {
	if _, err := output(ctx, python, "-c", requirements); err != nil {
		return fmt.Errorf("check %s: %w", python, err)
	}
	return nil
}

// output runs a command that prepares the worker. If it fails, there can be no worker.
func output(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = environment()
	text, err := cmd.Output()
	if ctx.Err() != nil {
		return "", context.Cause(ctx)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", fmt.Errorf("%w: %s", ErrUnavailable, bytes.TrimSpace(exit.Stderr))
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return strings.TrimSpace(string(text)), nil
}
