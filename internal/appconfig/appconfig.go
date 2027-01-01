package appconfig

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/artifact"
	"github.com/ude-p/kalp/internal/keyring"
)

// Load fills the bundle from the artifact files. Unknown files are rejected, so
// a misspelled filename fails instead of being silently ignored.
func (b *Bundle) Load(configFiles map[string][]byte) error {
	b.App = nil
	b.Secrets = nil

	var errs []error
	found := false

	names := make([]string, 0, len(configFiles))
	for name := range configFiles {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		data := configFiles[name]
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

// Validate checks the application, overrides, and secrets.
func (b *Bundle) Validate() error {
	if b.App == nil {
		return errors.New("application is not loaded")
	}

	errs := b.validateApp()
	errs = append(errs, b.validateOverrides()...)
	errs = append(errs, b.validateSecrets()...)

	return errors.Join(errs...)
}

func (b *Bundle) validateApp() []error {
	var errs []error

	if len(b.App.Workload) == 0 {
		errs = append(errs, errors.New("workload: at least one workload is required"))
	}
	errs = append(errs, b.validateVolumes(b.App.Volume)...)
	errs = append(errs, b.validateConfigs(b.App.Config)...)

	names := make([]string, 0, len(b.App.Workload))
	for name := range b.App.Workload {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		errs = append(errs, b.validateWorkload(name, b.App.Workload[name], b.App.Volume, b.App.Config)...)
	}

	return errs
}

func (b *Bundle) validateOverrides() []error {
	var errs []error

	names := make([]string, 0, len(b.App.Overrides))
	for name := range b.App.Overrides {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, environment := range names {
		if environment == "" {
			errs = append(errs, errors.New("override name must not be empty"))
		}

		override := b.App.Overrides[environment]
		for _, err := range b.validateVolumes(override.Volume) {
			errs = append(errs, fmt.Errorf("override %q: %w", environment, err))
		}
		for _, err := range b.validateConfigs(override.Config) {
			errs = append(errs, fmt.Errorf("override %q: %w", environment, err))
		}

		volumes := b.App.Volume
		if override.Volume != nil {
			volumes = mergeStringMap(b.App.Volume, override.Volume)
		}
		configs := b.App.Config
		if override.Config != nil {
			configs = mergeConfig(b.App.Config, override.Config)
		}

		workloadNames := make([]string, 0, len(override.Workload))
		for name := range override.Workload {
			workloadNames = append(workloadNames, name)
		}
		slices.Sort(workloadNames)

		for _, name := range workloadNames {
			workload := override.Workload[name]
			if base, ok := b.App.Workload[name]; ok {
				workload = mergeWorkload(base, workload)
			}

			for _, err := range b.validateWorkload(name, workload, volumes, configs) {
				errs = append(errs, fmt.Errorf("override %q: %w", environment, err))
			}
		}
	}

	return errs
}

func (b *Bundle) validateWorkload(name string, workload WorkloadSpec, volumes map[string]string, configs map[string]ConfigValues) []error {
	var errs []error

	if name == "" {
		errs = append(errs, errors.New("workload name must not be empty"))
	}

	if workload.Image == nil || workload.Image.URL == "" {
		errs = append(errs, fmt.Errorf("workload %q: image.url is required", name))
	}
	if workload.Image != nil && workload.Image.URL != BuildImageReference {
		if workload.Image.Dockerfile != "" {
			errs = append(errs, fmt.Errorf("workload %q: image.dockerfile is only allowed with %s", name, BuildImageReference))
		}
		if workload.Image.Target != "" {
			errs = append(errs, fmt.Errorf("workload %q: image.target is only allowed with %s", name, BuildImageReference))
		}
	}

	workloadType := workload.EffectiveType()

	switch workloadType {
	case DeploymentWorkload, StatefulSetWorkload, JobWorkload:
	default:
		errs = append(errs, fmt.Errorf("workload %q: unknown type %q, expected deployment, stateful or job", name, workloadType))
	}

	if workload.ReplicaCount() < 0 {
		errs = append(errs, fmt.Errorf("workload %q: replicas must not be negative", name))
	}

	ports := make(map[int]struct{}, len(workload.Ports))
	for _, port := range workload.Ports {
		ports[port] = struct{}{}
	}

	errs = append(errs, validateRoutes(name, workload.Routes, ports)...)

	for _, secret := range workload.Secrets {
		if _, ok := b.Secrets[secret]; !ok {
			errs = append(errs, fmt.Errorf("workload %q: secret %q is not defined in %s", name, secret, SecretsFile))
		}
	}

	for _, config := range workload.Config {
		if _, ok := configs[config]; !ok {
			errs = append(errs, fmt.Errorf("workload %q: config %q is not defined", name, config))
		}
	}

	for volume := range workload.Mounts {
		if _, ok := volumes[volume]; !ok {
			errs = append(errs, fmt.Errorf("workload %q: mount %q is not defined in volume", name, volume))
		}
	}

	return errs
}

func validateRoutes(workloadName string, routes []Route, ports map[int]struct{}) []error {
	var errs []error
	seenPaths := map[string]struct{}{}
	hostTLS := map[string]bool{}

	for _, route := range routes {
		if route.Host == "" {
			errs = append(errs, fmt.Errorf("workload %q: route host is required", workloadName))
		}
		if _, ok := ports[route.Port]; !ok {
			errs = append(errs, fmt.Errorf("workload %q: route port %d is not defined in ports", workloadName, route.Port))
		}
		paths := route.Paths
		if len(paths) == 0 {
			paths = []string{"/"}
		}
		for _, path := range paths {
			if path == "" || !strings.HasPrefix(path, "/") {
				errs = append(errs, fmt.Errorf("workload %q: route path %q must start with /", workloadName, path))
			}
			key := route.Host + "\x00" + path
			if _, ok := seenPaths[key]; ok {
				errs = append(errs, fmt.Errorf("workload %q: duplicate route %q path %q", workloadName, route.Host, path))
			}
			seenPaths[key] = struct{}{}
		}
		if previous, ok := hostTLS[route.Host]; ok && previous != route.TLS {
			errs = append(errs, fmt.Errorf("workload %q: route host %q has conflicting TLS settings", workloadName, route.Host))
		}
		hostTLS[route.Host] = route.TLS
		if route.TLS {
			if problems := validation.IsDNS1123Subdomain(tlsSecretName(route.Host)); len(problems) > 0 {
				errs = append(errs, fmt.Errorf("workload %q: route host %q cannot derive a valid TLS Secret name", workloadName, route.Host))
			}
		}
	}
	return errs
}

func (b *Bundle) validateVolumes(volumes map[string]string) []error {
	var errs []error

	names := make([]string, 0, len(volumes))
	for name := range volumes {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		if name == "" {
			errs = append(errs, errors.New("volume name must not be empty"))
			continue
		}
		if volumes[name] == "" {
			errs = append(errs, fmt.Errorf("volume %q: value is required", name))
		}
	}

	return errs
}

func (b *Bundle) validateConfigs(configs map[string]ConfigValues) []error {
	var errs []error

	names := make([]string, 0, len(configs))
	for name := range configs {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		if name == "" {
			errs = append(errs, errors.New("config name must not be empty"))
		}
	}

	return errs
}

func (b *Bundle) validateSecrets() []error {
	var errs []error

	names := make([]string, 0, len(b.Secrets))
	for name := range b.Secrets {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		if name == "" {
			errs = append(errs, errors.New("secret group name must not be empty"))
		}
	}

	return errs
}

type Manager struct {
	scheme *runtime.Scheme
	app    *v1alpha1.Application
	bundle *Bundle
}

type Error struct {
	Reason string
	Err    error
}

func (e *Error) Error() string {
	return e.Err.Error()
}

func (e *Error) Unwrap() error {
	return e.Err
}

func New(scheme *runtime.Scheme, app *v1alpha1.Application) *Manager {
	return &Manager{
		scheme: scheme,
		app:    app,
	}
}

func (p *Manager) Validate(snapshot artifact.Snapshot, privateKey string) error {
	configFiles := maps.Clone(snapshot.ConfigFiles)
	if encrypted, ok := configFiles[SecretsFile]; ok {
		if privateKey == "" {
			return &Error{
				Reason: "MissingKey",
				Err:    errors.New("application key secret not found"),
			}
		}
		plaintext, err := keyring.DecryptYAML(encrypted, privateKey)
		if err != nil {
			return &Error{
				Reason: "InvalidSecrets",
				Err:    err,
			}
		}
		configFiles[SecretsFile] = plaintext
	}

	bundle := &Bundle{}
	if err := bundle.Load(configFiles); err != nil {
		return &Error{
			Reason: "InvalidConfiguration",
			Err:    err,
		}
	}
	if err := bundle.Validate(); err != nil {
		return &Error{
			Reason: "InvalidConfiguration",
			Err:    err,
		}
	}
	p.bundle = bundle
	return nil
}

func (p *Manager) BuildUnits(snapshot artifact.Snapshot) ([]BuildUnit, string, error) {
	if p.bundle == nil {
		return nil, "", errors.New("application is not validated")
	}
	if snapshot.SourceHash == "" {
		return nil, "", errors.New("source hash is required")
	}
	units, err := p.bundle.Resolve(p.app.Spec.Environment).BuildUnits(
		p.app.Name,
		p.app.Spec.Registry,
	)
	if err != nil {
		return nil, "", err
	}
	if len(units) == 0 {
		return units, "", nil
	}
	if p.app.Spec.Registry == "" {
		return nil, "", errors.New("application registry is required for builds")
	}
	for i := range units {
		if _, ok := snapshot.Files[units[i].Dockerfile]; ok {
			units[i].HasDockerfile = true
			continue
		}
		if units[i].Dockerfile != "Dockerfile" {
			return nil, "", fmt.Errorf("build %q: dockerfile %q not found", units[i].Name, units[i].Dockerfile)
		}
		if units[i].Target != "" {
			return nil, "", fmt.Errorf("build %q: dockerfile %q not found for target %q", units[i].Name, units[i].Dockerfile, units[i].Target)
		}
	}

	h := sha256.New()
	fmt.Fprintf(h, "%d:%s\n", len(snapshot.SourceHash), snapshot.SourceHash)
	fmt.Fprintf(h, "%d:%s\n", len(p.app.Spec.Registry), p.app.Spec.Registry)
	for _, unit := range units {
		fmt.Fprintf(h, "%d:%s\n", len(unit.Name), unit.Name)
		fmt.Fprintf(h, "%d:%s\n", len(unit.Dockerfile), unit.Dockerfile)
		fmt.Fprintf(h, "%d:%s\n", len(unit.Target), unit.Target)
		fmt.Fprintf(h, "%d:%s\n", len(unit.ImageRepository), unit.ImageRepository)
		fmt.Fprintf(h, "%t\n", unit.HasDockerfile)
	}
	return units, hex.EncodeToString(h.Sum(nil)), nil
}

func (p *Manager) Plan(snapshot artifact.Snapshot, buildHash string) (Plan, error) {
	if p.bundle == nil {
		return Plan{}, errors.New("application is not validated")
	}

	input := applyInput{
		app:        p.app,
		model:      p.bundle.Resolve(p.app.Spec.Environment),
		secrets:    p.bundle.Secrets,
		buildHash:  buildHash,
		configHash: snapshot.ConfigHash,
	}

	configVersion := input.configHash
	if len(configVersion) > 16 {
		configVersion = configVersion[:16]
	}
	resources, err := p.renderDesired(input, configVersion)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		ConfigHash:    snapshot.ConfigHash,
		ConfigVersion: configVersion,
		BuildHash:     buildHash,
		Resources:     resources,
	}, nil
}
