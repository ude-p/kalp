// Package appconfig holds the application configuration read from a repository's
// .kalp directory and converts it into desired Kubernetes resources.
package appconfig

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	sh "github.com/ude-p/kalp/internal/shared"
)

const (
	// FileName is the Kalp application file inside the artifact's .kalp directory.
	FileName = "kalp.yaml"
	// SecretsFile holds encrypted secrets, decrypted later by the controller.
	SecretsFile = "secrets.enc.yaml"

	// Defaults for omitted workload fields.
	DefaultWorkloadType = DeploymentWorkload
	DefaultReplicas     = 1
	BuildImageReference = "kalp://build"
)

// SecretGroups holds the encrypted secrets, grouped by application section.
type SecretGroups map[string]map[string]string

// Plan is the desired set of generated resources for one artifact revision.
type Plan struct {
	ConfigHash    string
	ConfigVersion string
	BuildHash     string
	Resources     []*unstructured.Unstructured
}

// App is the content of one .kalp file.
type App struct {
	Workload  map[string]WorkloadSpec    `yaml:"workload"`
	Volume    map[string]string          `yaml:"volume,omitempty"`
	Config    map[string]ConfigValues    `yaml:"config,omitempty"`
	Overrides map[string]Environment     `yaml:"overrides,omitempty"`
}

func isBuiltImage(workload WorkloadSpec) bool {
	return workload.Image != nil && workload.Image.URL == BuildImageReference
}

func (a *App) BuildUnits(appName, registry string) ([]BuildUnit, error) {
	units := map[string]BuildUnit{}

	for _, workload := range a.Workload {
		if !isBuiltImage(workload) {
			continue
		}
		if registry == "" {
			return nil, errors.New("registry is required for kalp://build workloads")
		}

		dockerfile := "Dockerfile"
		target := ""
		if workload.Image.Dockerfile != "" {
			dockerfile = workload.Image.Dockerfile
		}
		if workload.Image.Target != "" {
			target = workload.Image.Target
		}
		dockerfile = strings.TrimPrefix(strings.TrimSpace(dockerfile), "./")
		if dockerfile == "" {
			dockerfile = "Dockerfile"
		}
		target = strings.TrimSpace(target)

		name := sh.BuildName(target)
		unit := BuildUnit{
			Name:            name,
			Dockerfile:      dockerfile,
			Target:          target,
			ImageRepository: sh.BuildImageRepository(registry, appName, name),
		}
		if existing, ok := units[name]; ok {
			if existing.Dockerfile != unit.Dockerfile || existing.Target != unit.Target {
				return nil, fmt.Errorf("build %q has conflicting definitions", name)
			}
			continue
		}
		units[name] = unit
	}

	names := slices.Sorted(maps.Keys(units))
	result := make([]BuildUnit, 0, len(names))
	for _, name := range names {
		result = append(result, units[name])
	}
	return result, nil
}

// Bundle is the content of a repository's .kalp directory.
type Bundle struct {
	App     *App
	Secrets SecretGroups
}

// Resolve returns the app with the selected environment override applied.
func (b *Bundle) Resolve(environment string) *App {
	if b.App == nil {
		return &App{}
	}

	resolved := &App{
		Workload: maps.Clone(b.App.Workload),
		Volume:   maps.Clone(b.App.Volume),
		Config:   maps.Clone(b.App.Config),
	}
	override, ok := b.App.Overrides[environment]
	if !ok {
		return resolved
	}

	if override.Volume != nil {
		resolved.Volume = mergeStringMap(resolved.Volume, override.Volume)
	}
	if override.Config != nil {
		resolved.Config = mergeConfig(resolved.Config, override.Config)
	}
	if len(override.Workload) > 0 && resolved.Workload == nil {
		resolved.Workload = map[string]WorkloadSpec{}
	}
	for name, workload := range override.Workload {
		if base, ok := resolved.Workload[name]; ok {
			resolved.Workload[name] = mergeWorkload(base, workload)
			continue
		}
		resolved.Workload[name] = workload
	}

	return resolved
}

// WorkloadSpec is one deployable part of the application.
type WorkloadSpec struct {
	Type     *WorkloadType     `yaml:"type,omitempty"`
	Image    *ImageSpec        `yaml:"image,omitempty"`
	Replicas *int              `yaml:"replicas,omitempty"`
	CPU      *string           `yaml:"cpu,omitempty"`
	Memory   *string           `yaml:"memory,omitempty"`
	Ports    []int             `yaml:"ports,omitempty"`
	Env      map[string]string `yaml:"env,omitempty"`
	Config   []string          `yaml:"config,omitempty"`
	Command  []string          `yaml:"command,omitempty"`
	Args     []string          `yaml:"args,omitempty"`
	Mounts   map[string]string `yaml:"mounts,omitempty"`
	Secrets  []string          `yaml:"secrets,omitempty"`
	Routes   []Route           `yaml:"routes,omitempty"`
}

// ReplicaCount returns the requested replicas or the default.
func (w WorkloadSpec) ReplicaCount() int {
	if w.Replicas == nil {
		return DefaultReplicas
	}
	return *w.Replicas
}

// EffectiveType returns the workload type or the default.
func (w WorkloadSpec) EffectiveType() WorkloadType {
	if w.Type != nil && *w.Type != "" {
		return *w.Type
	}
	return DefaultWorkloadType
}

func mergeWorkload(base, override WorkloadSpec) WorkloadSpec {
	merged := base

	if override.Type != nil {
		merged.Type = override.Type
	}
	if override.Image != nil {
		image := *override.Image
		merged.Image = &image
	}
	if override.Replicas != nil {
		merged.Replicas = override.Replicas
	}
	if override.CPU != nil {
		merged.CPU = override.CPU
	}
	if override.Memory != nil {
		merged.Memory = override.Memory
	}
	if override.Ports != nil {
		merged.Ports = override.Ports
	}
	if override.Env != nil {
		merged.Env = mergeStringMap(base.Env, override.Env)
	}
	if override.Config != nil {
		merged.Config = override.Config
	}
	if override.Command != nil {
		merged.Command = override.Command
	}
	if override.Args != nil {
		merged.Args = override.Args
	}
	if override.Mounts != nil {
		merged.Mounts = mergeStringMap(base.Mounts, override.Mounts)
	}
	if override.Secrets != nil {
		merged.Secrets = override.Secrets
	}
	if override.Routes != nil {
		merged.Routes = override.Routes
	}
	return merged
}

type ImageSpec struct {
	URL        string `yaml:"url"`
	Dockerfile string `yaml:"dockerfile,omitempty"`
	Target     string `yaml:"target,omitempty"`
}

type BuildUnit struct {
	Name            string
	Dockerfile      string
	Target          string
	ImageRepository string
	HasDockerfile   bool
}

// WorkloadType is the Kubernetes object a workload runs as.
type WorkloadType string

const (
	DeploymentWorkload  WorkloadType = "deployment"
	StatefulSetWorkload WorkloadType = "stateful"
	JobWorkload         WorkloadType = "job"
)

// Environment is the part of an App an override replaces.
type Environment struct {
	Workload map[string]WorkloadSpec `yaml:"workload,omitempty"`
	Volume   map[string]string       `yaml:"volume,omitempty"`
	Config   map[string]ConfigValues `yaml:"config,omitempty"`
}

// ConfigValues is a set of values rendered into a ConfigMap.
type ConfigValues map[string]string

func mergeStringMap(base, override map[string]string) map[string]string {
	merged := make(map[string]string, len(base)+len(override))
	maps.Copy(merged, base)
	maps.Copy(merged, override)
	return merged
}

func mergeConfig(base, override map[string]ConfigValues) map[string]ConfigValues {
	merged := make(map[string]ConfigValues, len(base)+len(override))
	maps.Copy(merged, base)
	for name, config := range override {
		if baseConfig, ok := merged[name]; ok {
			merged[name] = mergeStringMap(baseConfig, config)
		} else {
			merged[name] = config
		}
	}
	return merged
}

// Route is an incoming host, port, and optional paths for a workload.
type Route struct {
	Host  string   `yaml:"host"`
	Port  int      `yaml:"port"`
	Paths []string `yaml:"paths,omitempty"`
	TLS   bool     `yaml:"tls,omitempty"`
}
