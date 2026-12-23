package unpack_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/anirudh-janga/market-predictions/internal/unpack"
)

func TestDamagedFilesAreRepaired(t *testing.T) {
	files := fstest.MapFS{"a.txt": {Data: []byte("a")}, "sub/b.txt": {Data: []byte("b")}}
	dir := t.TempDir()
	root, err := unpack.To(dir, "sample", files)
	if err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(root, "a.txt"), filepath.Join(root, "sub", "b.txt")
	if err := errors.Join(os.Remove(a), os.WriteFile(b, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	again, err := unpack.To(dir, "sample", files)
	if err != nil || again != root {
		t.Fatalf("again: %s, %v; want %s", again, err, root)
	}
	for path, want := range map[string]string{a: "a", b: "b"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s holds %q, %v", path, got, err)
		}
	}
	files["a.txt"] = &fstest.MapFile{Data: []byte("new")}
	if other, err := unpack.To(dir, "sample", files); err != nil || other == root {
		t.Errorf("other content went to the same place: %s, %v", other, err)
	}
}
