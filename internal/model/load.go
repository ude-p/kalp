package model

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// FileName is the Kalp application file inside the artifact's .kalp directory.
	FileName = "kalp.yaml"
	// SecretsFile holds encrypted secrets, decrypted later by the controller.
	SecretsFile = "secrets.enc.yaml"
	// manifestsDir holds plain Kubernetes manifests Kalp does not model.
	manifestsDir = "manifests/"
)

// SecretGroups holds the encrypted secrets, grouped by application section.
type SecretGroups map[string]map[string]string

// Load fills the bundle from the artifact files. Unknown files are rejected, so
// a misspelled filename fails instead of being silently ignored.
func (b *Bundle) Load(files map[string][]byte) error {
	b.App = nil
	b.Secrets = nil
	b.Manifests = map[string][]byte{}

	var errs []error
	found := false

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		data := files[name]
		switch {
		case name == FileName:
			found = true
			if err := b.loadApp(data); err != nil {
				errs = append(errs, err)
			}
		case name == SecretsFile:
			if err := b.loadSecrets(data); err != nil {
				errs = append(errs, err)
			}
		case strings.HasPrefix(name, manifestsDir):
			b.Manifests[strings.TrimPrefix(name, manifestsDir)] = data
		default:
			errs = append(errs, fmt.Errorf("unexpected file %q in .kalp", name))
		}
	}

	if !found {
		errs = append(errs, fmt.Errorf("%s not found", FileName))
	}

	return errors.Join(errs...)
}

func (b *Bundle) loadApp(data []byte) error {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	app := &App{}
	if err := decoder.Decode(app); err != nil {
		return fmt.Errorf("decode %s: %w", FileName, err)
	}

	if err := decoder.Decode(new(App)); !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode %s: expected a single document", FileName)
	}

	b.App = app

	return nil
}

func (b *Bundle) loadSecrets(data []byte) error {
	groups := SecretGroups{}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&groups); err != nil {
		return fmt.Errorf("decode %s: %w", SecretsFile, err)
	}
	if err := decoder.Decode(new(SecretGroups)); !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode %s: expected a single document", SecretsFile)
	}

	b.Secrets = groups

	return nil
}
