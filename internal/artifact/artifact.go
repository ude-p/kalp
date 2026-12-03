// Package artifact downloads and unpacks Flux source artifacts.
package artifact

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	kalpDir = ".kalp/"
	maxSize = 64 << 20
)

var client = &http.Client{Timeout: 30 * time.Second}

// Artifact is one published source revision.
type Artifact struct {
	URL      string
	Digest   string
	Revision string
}

// Fetch downloads the artifact, verifies its digest and returns the files
// under .kalp, keyed by their path inside that directory.
func (a Artifact) Fetch(ctx context.Context) (map[string][]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("build artifact request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch artifact: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch artifact: %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSize))
	if err != nil {
		return nil, fmt.Errorf("read artifact: %w", err)
	}

	sum := sha256.Sum256(body)
	if hex.EncodeToString(sum[:]) != strings.TrimPrefix(a.Digest, "sha256:") {
		return nil, errors.New("artifact digest mismatch")
	}

	return unpack(body)
}

func unpack(body []byte) (map[string][]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("open artifact: %w", err)
	}
	defer reader.Close()

	files := map[string][]byte{}
	tarReader := tar.NewReader(reader)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read artifact: %w", err)
		}

		name := header.Name
		if header.Typeflag != tar.TypeReg || !strings.HasPrefix(name, kalpDir) || strings.Contains(name, "..") {
			continue
		}

		data, err := io.ReadAll(tarReader)
		if err != nil {
			return nil, fmt.Errorf("read artifact entry %q: %w", name, err)
		}
		files[strings.TrimPrefix(name, kalpDir)] = data
	}
}
