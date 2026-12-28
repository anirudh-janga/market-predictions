// Package uv finds the program uv, which installs Python packages, and downloads it on a
// computer that does not have it.
package uv

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// Build is a published package that holds the program for one kind of computer. The hash is
// fixed here, so that nothing else can take its place.
type Build struct{ URL, SHA256 string }

// maxDownload is well above the size of a package, which is about 27 MB.
const maxDownload = 100 << 20

const files = "https://files.pythonhosted.org/packages/"

// published is version 0.11.32 as on https://pypi.org/project/uv, the version that the checks
// of this repository use.
var published = map[string]Build{
	"darwin/arm64":  {files + "60/43/ec2de11ef008e76a8d01c34d573c939c565694f72c0d008d200aa3a5eac3/uv-0.11.32-py3-none-macosx_11_0_arm64.whl", "2a56d1abf16337350e878b2c869b256b8448ecc4a722b98f8d41e1b3680a587b"},
	"darwin/amd64":  {files + "12/85/ef4d0f02f469cfad1d73c11bf31ac0a8f24da3c62d7f3305c50a5e51e814/uv-0.11.32-py3-none-macosx_10_12_x86_64.whl", "c82954b1bd507e767b1d996c2865ea3eb7d464a479ec0e4d60f0b8e2e07dee45"},
	"linux/arm64":   {files + "5d/61/0d6a8ee5066385fce65a5ef57939b1f63e9ff955afa07fa423c3e7e0abdb/uv-0.11.32-py3-none-manylinux_2_17_aarch64.manylinux2014_aarch64.musllinux_1_1_aarch64.whl", "125c142363d0842c8506a057da56bae182e2aa3957344f57dd9ef20ea10f06b0"},
	"linux/amd64":   {files + "02/58/0a92505cfe2b02b1c2d6ded23e83763fe98b43fbe1a4e5cbd6866da3bdf7/uv-0.11.32-py3-none-musllinux_1_1_x86_64.whl", "77f4356548ee8dc47efae154efd4e930c65570e7d4971c57bdef592f6eefb39c"},
	"windows/amd64": {files + "57/60/a645cca710448004268b7731c4dc6fc7d084a7c620fc73ecc2127cb61661/uv-0.11.32-py3-none-win_amd64.whl", "855632ee1d2a8491986efa54c562b806cd32477761889a1e13624b519d98a45e"},
}

// Published returns the build for a system and processor, named as Go does, or an empty one
// if there is none.
func Published(system, processor string) Build { return published[system+"/"+processor] }

// Program is uv on this computer.
type Program struct {
	http  *http.Client
	dir   string
	build Build
}

// New returns the program, which is downloaded to a directory inside dir if it is needed and
// not installed.
func New(h *http.Client, dir string, b Build) *Program { return &Program{h, dir, b} }

// Available says, without a download, whether Path can be expected to work.
func (p *Program) Available() bool {
	_, err := exec.LookPath("uv")
	return err == nil || p.build != Build{}
}

// Path returns where the program is: the user's own if installed, else a downloaded one.
func (p *Program) Path(ctx context.Context) (string, error) {
	if own, err := exec.LookPath("uv"); err == nil {
		return own, nil
	}
	if p.build == (Build{}) {
		return "", errors.New("uv is not installed, and there is no download for this kind of computer")
	}
	to := filepath.Join(p.dir, "uv-"+p.build.SHA256[:12], "uv.exe") // the ending matters on Windows, and nowhere else
	if _, err := os.Stat(to); err == nil {
		return to, nil
	}
	if err := p.install(ctx, to); err != nil {
		return "", fmt.Errorf("download uv: %w", err)
	}
	return to, nil
}

func (p *Program) install(ctx context.Context, to string) error {
	archive, err := p.download(ctx)
	if err != nil {
		return err
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(archive)); got != p.build.SHA256 {
		return errors.New("the file is not the one expected")
	}
	program, err := open(archive)
	if err != nil {
		return err
	}
	defer func() { _ = program.Close() }()
	return write(program, to)
}

func (p *Program) download(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.build.URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the service answered %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxDownload))
}

// open finds the program in a Python package, which is a zip file.
func open(archive []byte) (io.ReadCloser, error) {
	files, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	for _, f := range files.File {
		if strings.HasSuffix(path.Dir(f.Name), ".data/scripts") && strings.TrimSuffix(path.Base(f.Name), ".exe") == "uv" {
			return f.Open()
		}
	}
	return nil, errors.New("the package does not hold the program")
}

// write puts the program in place in one step, because another process may do the same.
func write(program io.Reader, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(to), ".uv-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }() // fails once it has been renamed
	_, err = io.Copy(temporary, program)
	if err := errors.Join(err, temporary.Chmod(0o700), temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), to)
}
