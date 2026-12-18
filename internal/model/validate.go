package model

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"

	"gopkg.in/yaml.v3"
)

// Defaults for omitted workload fields.
const (
	DefaultWorkloadType = DeploymentWorkload
	DefaultReplicas     = 1
)

// Validate checks the application, overrides, secrets, and manifests.
func (b *Bundle) Validate(environment string) error {
	if b.App == nil {
		return errors.New("application is not loaded")
	}

	errs := b.validateApp()
	errs = append(errs, b.validateOverrides()...)
	errs = append(errs, b.validateSecrets()...)
	errs = append(errs, b.validateManifests(environment)...)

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

func (b *Bundle) validateWorkload(name string, workload Workload, volumes map[string]string, configs map[string]Config) []error {
	var errs []error

	if name == "" {
		errs = append(errs, errors.New("workload name must not be empty"))
	}

	if workload.Image == nil || *workload.Image == "" {
		errs = append(errs, fmt.Errorf("workload %q: image is required", name))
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

	for _, route := range workload.Routes {
		if route.Host == "" {
			errs = append(errs, fmt.Errorf("workload %q: route host is required", name))
		}
		if _, ok := ports[route.Port]; !ok {
			errs = append(errs, fmt.Errorf("workload %q: route port %d is not defined in ports", name, route.Port))
		}
	}

	for _, secret := range workload.Secrets {
		if _, ok := b.Secrets[secret]; !ok {
			errs = append(errs, fmt.Errorf("workload %q: secret %q is not defined in %s", name, secret, secretsFile))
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

func (b *Bundle) validateConfigs(configs map[string]Config) []error {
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

func (b *Bundle) validateManifests(environment string) []error {
	var errs []error

	names := make([]string, 0, len(b.Manifests))
	for name := range b.Manifests {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		decoder := yaml.NewDecoder(bytes.NewReader(b.Manifests[name]))

		for {
			var document yaml.Node
			err := decoder.Decode(&document)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("manifests/%s: %v", name, err))
				break
			}

			node := &document
			if node.Kind == yaml.DocumentNode {
				if len(node.Content) == 0 {
					continue
				}
				node = node.Content[0]
			}
			if node.Kind == 0 || (node.Kind == yaml.ScalarNode && node.Tag == "!!null") {
				continue
			}
			if node.Kind != yaml.MappingNode {
				errs = append(errs, fmt.Errorf("manifests/%s: document is not an object", name))
				continue
			}

			var metadata *yaml.Node
			for i := 0; i+1 < len(node.Content); i += 2 {
				if node.Content[i].Value == "metadata" {
					metadata = node.Content[i+1]
					break
				}
			}
			if metadata == nil || metadata.Kind == 0 || (metadata.Kind == yaml.ScalarNode && metadata.Tag == "!!null") {
				continue
			}
			if metadata.Kind != yaml.MappingNode {
				errs = append(errs, fmt.Errorf("manifests/%s: metadata is not an object", name))
				continue
			}

			var namespace *yaml.Node
			for i := 0; i+1 < len(metadata.Content); i += 2 {
				if metadata.Content[i].Value == "namespace" {
					namespace = metadata.Content[i+1]
					break
				}
			}
			if namespace == nil || namespace.Kind == 0 || (namespace.Kind == yaml.ScalarNode && namespace.Tag == "!!null") {
				continue
			}
			if namespace.Kind != yaml.ScalarNode {
				errs = append(errs, fmt.Errorf("manifests/%s: metadata.namespace is not a string", name))
				continue
			}
			if namespace.Value != environment {
				errs = append(errs, fmt.Errorf("manifests/%s: namespace %q does not match environment %q", name, namespace.Value, environment))
			}
		}
	}

	return errs
}
