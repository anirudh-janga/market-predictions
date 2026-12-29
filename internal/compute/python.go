package compute

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/unpack"
)

//go:embed worker/worker.py worker/worker.py.lock worker/marketmath/*.py
//go:embed worker/chronos_worker.py worker/chronos_worker.py.lock worker/pretrained/*.py
var scripts embed.FS

// Program is one that may have to be downloaded before it can run.
type Program interface {
	Available() bool // whether Path can be expected to work; quick
	Path(ctx context.Context) (string, error)
}

// Python returns the command of the real worker. Its scripts are written to a directory
// inside dir. The interpreter is the one given, which must have the packages. If none is
// given, uv installs the locked packages on first use.
func Python(dir, interpreter string, uv Program) Command {
	return func(ctx context.Context) (*exec.Cmd, error) {
		root, err := unpack.To(dir, "worker", scripts)
		if err != nil {
			return nil, fmt.Errorf("unpack the calculations: %w", err)
		}
		script := filepath.Join(root, "worker", "worker.py")
		python := interpreter
		if python == "" {
			python, err = prepare(ctx, uv, script)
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

// PretrainedPython returns the command of the worker for published models, for which uv installs
// the locked packages on first use. The models are downloaded into dir as well.
func PretrainedPython(dir string, uv Program) Command {
	return func(ctx context.Context) (*exec.Cmd, error) {
		root, err := unpack.To(dir, "worker", scripts)
		if err != nil {
			return nil, fmt.Errorf("unpack the calculations: %w", err)
		}
		script := filepath.Join(root, "worker", "chronos_worker.py")
		python, err := prepare(ctx, uv, script)
		if err != nil {
			return nil, err
		}
		cmd := exec.Command(python, script)
		cmd.Env = append(environment(), "HF_HOME="+filepath.Join(dir, "models"))
		return cmd, nil
	}
}

// Version identifies the scripts and the packages they are locked to.
func Version() (string, error) { return unpack.Version(scripts) }

// environment is the user's, without what could bring in other packages, and without the
// contact address, which is for the SEC alone.
func environment() []string {
	kept := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains([]string{"PYTHONPATH", "PYTHONHOME", "MARKETPRED_SEC_CONTACT"}, name)
	})
	return append(kept, "PYTHONUTF8=1", "PYTHONNOUSERSITE=1")
}

// prepare has uv install the packages and returns the interpreter that has them. The worker
// is then started without uv in between, so that stopping it stops the calculation.
func prepare(ctx context.Context, program Program, script string) (string, error) {
	uv, err := program.Path(ctx)
	if ctx.Err() != nil {
		return "", context.Cause(ctx)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w; install uv (https://docs.astral.sh/uv/), or set MARKETPRED_PYTHON to a Python that has numpy, scipy, statsmodels and arch", ErrUnavailable, err)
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
