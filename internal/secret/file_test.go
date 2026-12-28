package secret_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/secret"
)

func TestSecretIsKeptForTheUserAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	f := secret.NewFile(path)
	if got, err := f.Load(); got != "" || err != nil {
		t.Errorf("before any was saved: %q, %v", got, err)
	}
	for _, text := range []string{"first", "second"} {
		if err := f.Save(text); err != nil {
			t.Fatal(err)
		}
		if got, err := f.Load(); got != text || err != nil {
			t.Errorf("got %q, %v; want %q", got, err, text)
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Errorf("others can read the file: %v, %v", info, err)
	}
}
