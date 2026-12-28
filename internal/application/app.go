// Package application holds the application configuration read from a repository's .kalp
// directory, before it is translated into Kubernetes objects.
package application

import "maps"

// App is the content of one .kalp file.
type App struct {
	Workload  map[string]WorkloadSpec    `yaml:"workload"`
	Volume    map[string]string          `yaml:"volume,omitempty"`
	Config    map[string]ConfigValues    `yaml:"config,omitempty"`
	Overrides map[string]Environment     `yaml:"overrides,omitempty"`
}

// Bundle is the content of a repository's .kalp directory.
type Bundle struct {
	App     *App
	Secrets SecretGroups
}

// WorkloadSpec is one deployable part of the application.
type WorkloadSpec struct {
	Type     *WorkloadType     `yaml:"type,omitempty"`
	Image    *string           `yaml:"image,omitempty"`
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

func mergeWorkload(base, override WorkloadSpec) WorkloadSpec {
	merged := base

	if override.Type != nil {
		merged.Type = override.Type
	}
	if override.Image != nil {
		merged.Image = override.Image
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

// ConfigValues is a set of values rendered into a ConfigMap.
type ConfigValues map[string]string

// Route is an incoming host and port for a workload.
type Route struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}
