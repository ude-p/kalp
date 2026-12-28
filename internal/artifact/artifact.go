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
	"slices"
	"strings"
	"time"

	"github.com/fluxcd/pkg/apis/meta"
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
)

const (
	kalpDir      = ".kalp/"
	manifestsDir = "manifests/"
	maxSize      = 64 << 20
)

var artifactClient = &http.Client{Timeout: 5 * time.Minute}

// Artifact is one published source revision.
type Artifact struct {
	URL      string
	Digest   string
	Revision string
}

// Snapshot holds the files and hashes of one artifact revision.
type Snapshot struct {
	ConfigFiles   map[string][]byte
	ManifestFiles map[string][]byte
	Files         map[string]struct{}
	ConfigHash    string
	BuildHash     string
}

type fileHash struct {
	path string
	sum  [sha256.Size]byte
}

// Fetch downloads and verifies the artifact, then hashes every regular file.
func (a Artifact) Fetch(ctx context.Context) (Snapshot, error) {
	body, err := a.download(ctx)
	if err != nil {
		return Snapshot{}, err
	}

	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return Snapshot{}, fmt.Errorf("open artifact: %w", err)
	}
	defer reader.Close()

	snapshot := Snapshot{
		ConfigFiles:   map[string][]byte{},
		ManifestFiles: map[string][]byte{},
		Files:         map[string]struct{}{},
	}
	var configEntries, buildEntries []fileHash
	tarReader := tar.NewReader(reader)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			snapshot.ConfigHash = hashEntries(configEntries)
			snapshot.BuildHash = hashEntries(buildEntries)
			return snapshot, nil
		}
		if err != nil {
			return Snapshot{}, fmt.Errorf("read artifact: %w", err)
		}

		name := strings.TrimPrefix(header.Name, "./")
		if header.Typeflag != tar.TypeReg || strings.Contains(name, "..") {
			continue
		}

		configFile := strings.HasPrefix(name, kalpDir)

		var data []byte
		var sum [sha256.Size]byte
		if configFile {
			data, err = io.ReadAll(tarReader)
			if err != nil {
				return Snapshot{}, fmt.Errorf("read artifact entry %q: %w", name, err)
			}
			path := strings.TrimPrefix(name, kalpDir)
			if path == "" {
				continue
			}
			if manifestPath, ok := strings.CutPrefix(path, manifestsDir); ok {
				if manifestPath != "" {
					snapshot.ManifestFiles[manifestPath] = data
				}
				continue
			}
			sum = sha256.Sum256(data)
			configEntries = append(configEntries, fileHash{path: path, sum: sum})
			snapshot.ConfigFiles[path] = data
			continue
		}

		h := sha256.New()
		if _, err := io.Copy(h, tarReader); err != nil {
			return Snapshot{}, fmt.Errorf("read artifact entry %q: %w", name, err)
		}
		copy(sum[:], h.Sum(nil))
		snapshot.Files[name] = struct{}{}
		buildEntries = append(buildEntries, fileHash{path: name, sum: sum})
	}
}

// download retrieves and verifies the compressed artifact.
func (a Artifact) download(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("build artifact request: %w", err)
	}

	resp, err := artifactClient.Do(req)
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

	return body, nil
}

func hashEntries(entries []fileHash) string {
	slices.SortFunc(entries, func(a, b fileHash) int {
		return strings.Compare(a.path, b.path)
	})

	h := sha256.New()
	for _, entry := range entries {
		fmt.Fprintf(h, "%d:%s\n", len(entry.path), entry.path)
		h.Write(entry.sum[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func Ready(gitRepo *sourcev1.GitRepository) (Artifact, bool) {
	if gitRepo.Status.ObservedGeneration != gitRepo.Generation || gitRepo.Status.Artifact == nil {
		return Artifact{}, false
	}
	if !apimeta.IsStatusConditionTrue(gitRepo.Status.Conditions, meta.ReadyCondition) {
		return Artifact{}, false
	}
	return Artifact{
		URL:      gitRepo.Status.Artifact.URL,
		Digest:   gitRepo.Status.Artifact.Digest,
		Revision: gitRepo.Status.Artifact.Revision,
	}, true
}
