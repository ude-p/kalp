package shared

import (
	"fmt"
	"net/url"
	"strings"
)

func NormalizeRepository(rawURL string) (string, error) {
	value := strings.TrimSpace(rawURL)

	if rest, ok := strings.CutPrefix(value, "git@"); ok {
		host, path, ok := strings.Cut(rest, ":")
		if !ok {
			return "", fmt.Errorf("invalid repository URL %q", rawURL)
		}
		value = "https://" + host + "/" + path
	}

	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		parsed, err = url.Parse("https://" + value)
	}
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid repository URL %q", rawURL)
	}

	host := strings.ToLower(parsed.Host)
	path := strings.TrimSuffix(strings.TrimSuffix(parsed.Path, "/"), ".git")
	if host == "github.com" || host == "gitlab.com" || host == "bitbucket.org" {
		path = strings.ToLower(path)
	}

	return "https://" + host + path, nil
}
