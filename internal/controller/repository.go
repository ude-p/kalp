package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
)

// repositoryName derives the GitRepository name from a repository URL and
// branch, so that the same repository always maps to the same object.
func repositoryName(rawURL, branch string) (string, error) {
	s := strings.TrimSpace(rawURL)

	// git@github.com:owner/repo is the same repository as
	// https://github.com/owner/repo.
	if rest, ok := strings.CutPrefix(s, "git@"); ok {
		host, path, ok := strings.Cut(rest, ":")
		if !ok {
			return "", fmt.Errorf("invalid repository URL %q", rawURL)
		}
		s = "https://" + host + "/" + path
	}

	parsed, err := url.Parse(s)
	if err != nil || parsed.Host == "" {
		parsed, err = url.Parse("https://" + s)
	}
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid repository URL %q", rawURL)
	}

	host := strings.ToLower(parsed.Host)
	path := strings.TrimSuffix(strings.TrimSuffix(parsed.Path, "/"), ".git")
	if host == "github.com" || host == "gitlab.com" || host == "bitbucket.org" {
		path = strings.ToLower(path)
	}

	sum := sha256.Sum256([]byte("https://" + host + path + "\n" + strings.TrimSpace(branch)))
	return "kalp-" + hex.EncodeToString(sum[:])[:10], nil
}
