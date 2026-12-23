package agents

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/anirudh-janga/market-predictions/internal/unpack"
	"github.com/anirudh-janga/market-predictions/plugin"
)

// Setup says where an agent finds the program, its data and the plugin.
type Setup struct {
	program  string
	database string
	plugin   string // directory of the unpacked plugin
	bin      string // directory that holds a link called marketpred to the program
}

// NewSetup unpacks the plugin inside dir. The plugin starts the program by the name
// marketpred, so a link of that name is made, whatever the file is called.
func NewSetup(dir, program, database string) (Setup, error) {
	unpacked, err := unpack.To(dir, "plugin", plugin.Files)
	if err != nil {
		return Setup{}, fmt.Errorf("unpack the plugin: %w", err)
	}
	bin := filepath.Join(dir, fmt.Sprintf("bin-%x", sha256.Sum256([]byte(program)))[:16])
	if err := link(program, bin); err != nil {
		return Setup{}, fmt.Errorf("link to the program: %w", err)
	}
	return Setup{program, database, unpacked, bin}, nil
}

func link(program, bin string) error {
	if err := os.MkdirAll(bin, 0o700); err != nil {
		return err
	}
	err := os.Symlink(program, filepath.Join(bin, "marketpred"))
	if errors.Is(err, os.ErrExist) {
		return nil // the directory's name depends on the program, so it is the same link
	}
	return err
}
