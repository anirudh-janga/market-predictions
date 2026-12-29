package french

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// DefaultURL is where the library publishes its files.
const DefaultURL = "https://mba.tuck.dartmouth.edu/pages/faculty/ken.french/ftp"

// The largest file is about 4 MB zipped and 21 MB unzipped. The limits stop a corrupt or
// hostile archive from filling memory.
const (
	maxZipped   = 16 << 20
	maxUnzipped = 64 << 20
)

// Client downloads files from the library.
type Client struct {
	http *http.Client
	url  string
}

// NewClient returns a client for the library at url.
func NewClient(h *http.Client, url string) *Client {
	return &Client{h, strings.TrimSuffix(url, "/")}
}

// Fetch downloads and reads one dataset.
func (c *Client) Fetch(ctx context.Context, d Dataset) (Observations, error) {
	zipped, err := c.download(ctx, fmt.Sprintf("%s/%s_CSV.zip", c.url, d.file))
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", d.file, err)
	}
	text, err := unzip(zipped)
	if err != nil {
		return nil, fmt.Errorf("unzip %s: %w", d.file, err)
	}
	out, err := d.parse(strings.Split(text, "\n"))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", d.file, err)
	}
	return out, nil
}

func (c *Client) download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server answered %s", resp.Status)
	}
	return readAtMost(resp.Body, maxZipped)
}

// unzip returns the only file in the archive.
func unzip(b []byte) (string, error) {
	r, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", err
	}
	if len(r.File) != 1 {
		return "", fmt.Errorf("expected one file in the archive, found %d", len(r.File))
	}
	f, err := r.File[0].Open()
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	text, err := readAtMost(f, maxUnzipped)
	return string(text), err
}

func readAtMost(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("larger than the limit of %d bytes", limit)
	}
	return b, nil
}
