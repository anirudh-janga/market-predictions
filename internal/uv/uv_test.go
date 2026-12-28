package uv_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/uv"
)

// pack returns a Python package with one file.
func pack(t *testing.T, name, content string) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	w, err := z.Create(name)
	if err == nil {
		_, err = w.Write([]byte(content))
	}
	if err != nil || z.Close() != nil {
		t.Fatal("cannot make the package", err)
	}
	return out.Bytes()
}

func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func TestProgramIsDownloadedOnce(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	good, downloads := pack(t, "uv-1.data/scripts/uv", "the program"), 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		downloads++
		_, _ = w.Write(good)
	}))
	defer srv.Close()
	p := uv.New(srv.Client(), t.TempDir(), uv.Build{URL: srv.URL, SHA256: hash(good)})
	if !p.Available() || downloads != 0 {
		t.Errorf("available %t after %d downloads; want true after none", p.Available(), downloads)
	}
	for range 2 {
		path, err := p.Path(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		text, err := os.ReadFile(path)
		if err != nil || string(text) != "the program" {
			t.Errorf("got %q, %v", text, err)
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf("mode %v, %v; want one that only the user can run", info, err)
		}
	}
	if downloads != 1 {
		t.Errorf("downloaded %d times, want once", downloads)
	}
}

func TestWrongDownloadsAreRefused(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	other := pack(t, "uv-1.data/scripts/uvx", "another program")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gone" {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = w.Write(other)
	}))
	defer srv.Close()
	for want, build := range map[string]uv.Build{
		"not the one expected":      {URL: srv.URL, SHA256: hash([]byte("something else"))},
		"does not hold the program": {URL: srv.URL, SHA256: hash(other)},
		"404":                       {URL: srv.URL + "/gone", SHA256: hash(other)},
		"no download":               uv.Published("plan9", "mips"),
	} {
		dir := t.TempDir()
		if _, err := uv.New(srv.Client(), dir, build).Path(context.Background()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
		if left, _ := filepath.Glob(filepath.Join(dir, "*", "*")); len(left) > 0 {
			t.Errorf("%s: left %v behind", want, left)
		}
	}
}

func TestInstalledProgramIsPreferred(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	own := filepath.Join(dir, "uv")
	if err := os.WriteFile(own, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	p := uv.New(http.DefaultClient, t.TempDir(), uv.Build{})
	if got, err := p.Path(context.Background()); got != own || err != nil || !p.Available() {
		t.Errorf("got %s, %v; want %s", got, err, own)
	}
}
