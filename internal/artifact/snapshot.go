// Package artifact downloads, verifies, and validates one published source
// revision.
package artifact

import "crypto/sha256"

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
	SourceHash    string
}

type fileHash struct {
	path string
	sum  [sha256.Size]byte
}
