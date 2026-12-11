package controller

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
	kalpDir        = ".kalp/"
	maxSize        = 64 << 20
	builderVersion = "v1"
)

var artifactClient = &http.Client{Timeout: 5 * time.Minute}

// Artifact is one published source revision.
type Artifact struct {
	URL      string
	Digest   string
	Revision string
}

// Source holds the application files and the hashes of one artifact.
type Source struct {
	Files      map[string][]byte
	Dockerfile []byte
	ConfigHash string
	BuildHash  string
}

type fileHash struct {
	path string
	sum  [sha256.Size]byte
}

// Fetch downloads and verifies the artifact, then hashes every regular file.
func (a Artifact) Fetch(ctx context.Context) (Source, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return Source{}, fmt.Errorf("build artifact request: %w", err)
	}

	resp, err := artifactClient.Do(req)
	if err != nil {
		return Source{}, fmt.Errorf("fetch artifact: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Source{}, fmt.Errorf("fetch artifact: %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSize))
	if err != nil {
		return Source{}, fmt.Errorf("read artifact: %w", err)
	}

	sum := sha256.Sum256(body)
	if hex.EncodeToString(sum[:]) != strings.TrimPrefix(a.Digest, "sha256:") {
		return Source{}, errors.New("artifact digest mismatch")
	}

	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return Source{}, fmt.Errorf("open artifact: %w", err)
	}
	defer reader.Close()

	source := Source{Files: map[string][]byte{}}
	var configEntries, buildEntries []fileHash
	tarReader := tar.NewReader(reader)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			source.ConfigHash = hashEntries(configEntries)
			source.BuildHash = hashBuildEntries(buildEntries)
			return source, nil
		}
		if err != nil {
			return Source{}, fmt.Errorf("read artifact: %w", err)
		}

		name := strings.TrimPrefix(header.Name, "./")
		if header.Typeflag != tar.TypeReg || strings.Contains(name, "..") {
			continue
		}

		configFile := strings.HasPrefix(name, kalpDir)
		dockerfile := name == "Dockerfile"

		data, sum, err := digestEntry(tarReader, configFile || dockerfile)
		if err != nil {
			return Source{}, fmt.Errorf("read artifact entry %q: %w", name, err)
		}

		if configFile {
			path := strings.TrimPrefix(name, kalpDir)
			if path == "" {
				continue
			}
			configEntries = append(configEntries, fileHash{path: path, sum: sum})
			source.Files[path] = data
			continue
		}

		buildEntries = append(buildEntries, fileHash{path: name, sum: sum})
		if dockerfile {
			source.Dockerfile = data
		}
	}
}

func digestEntry(reader io.Reader, keep bool) ([]byte, [sha256.Size]byte, error) {
	if keep {
		data, err := io.ReadAll(reader)
		return data, sha256.Sum256(data), err
	}

	h := sha256.New()
	if _, err := io.Copy(h, reader); err != nil {
		return nil, [sha256.Size]byte{}, err
	}

	var sum [sha256.Size]byte
	copy(sum[:], h.Sum(nil))
	return nil, sum, nil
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

func hashBuildEntries(entries []fileHash) string {
	h := sha256.New()
	h.Write([]byte(builderVersion))
	h.Write([]byte("\n"))
	h.Write([]byte(hashEntries(entries)))
	return hex.EncodeToString(h.Sum(nil))
}

func readyArtifact(gitRepo *sourcev1.GitRepository) (Artifact, bool) {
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
