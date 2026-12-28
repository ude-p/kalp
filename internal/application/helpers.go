package application

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/ude-p/kalp/api/v1alpha1"
	sh "github.com/ude-p/kalp/internal/shared"
)

const (
	longhornStorageClass = "longhorn"
	buildImageReference  = "kalp://build"
)

func workloadResourceName(appName, workloadName string) string {
	return appName + "-" + workloadName
}

func workloadLabels(appName, workloadName, configVersion string) (map[string]string, map[string]string) {
	podLabels := map[string]string{
		sh.LabelApplication: appName,
		sh.LabelWorkload:    workloadName,
	}
	metadataLabels := configLabels(appName, configVersion)
	metadataLabels[sh.LabelWorkload] = workloadName
	return podLabels, metadataLabels
}

func isBuiltImage(workload WorkloadSpec) bool {
	return workload.Image != nil && workload.Image.URL == buildImageReference
}

type podTemplateInput struct {
	app          *v1alpha1.Application
	workloadName string
	workload     WorkloadSpec
	buildHash    string
}

func (w *Workload) podTemplate(input podTemplateInput) (corev1.PodTemplateSpec, error) {
	app := input.app
	workload := input.workload
	buildHash := input.buildHash
	prefix := app.Name + "-"
	podLabels := map[string]string{
		sh.LabelApplication: app.Name,
		sh.LabelWorkload:    input.workloadName,
		sh.LabelComponent:   sh.ComponentWorkload,
	}

	var resources corev1.ResourceRequirements
	for _, field := range []struct {
		name  corev1.ResourceName
		value *string
	}{
		{name: corev1.ResourceCPU, value: workload.CPU},
		{name: corev1.ResourceMemory, value: workload.Memory},
	} {
		if field.value == nil {
			continue
		}
		quantity, err := resource.ParseQuantity(*field.value)
		if err != nil {
			return corev1.PodTemplateSpec{}, fmt.Errorf("workload %q: invalid %s %q: %w", input.workloadName, field.name, *field.value, err)
		}
		if resources.Requests == nil {
			resources.Requests = corev1.ResourceList{}
		}
		if resources.Limits == nil {
			resources.Limits = corev1.ResourceList{}
		}
		resources.Requests[field.name] = quantity
		resources.Limits[field.name] = quantity
	}

	env := make([]corev1.EnvVar, 0, len(workload.Env))
	for _, name := range slices.Sorted(maps.Keys(workload.Env)) {
		env = append(env, corev1.EnvVar{Name: name, Value: workload.Env[name]})
	}

	envFrom := make([]corev1.EnvFromSource, 0, len(workload.Config)+len(workload.Secrets))
	for _, name := range workload.Config {
		envFrom = append(envFrom, corev1.EnvFromSource{
			ConfigMapRef: &corev1.ConfigMapEnvSource{
				Name: prefix + name,
			},
		})
	}
	for _, name := range workload.Secrets {
		envFrom = append(envFrom, corev1.EnvFromSource{
			SecretRef: &corev1.SecretEnvSource{
				Name: prefix + name,
			},
		})
	}

	containerPorts := make([]corev1.ContainerPort, 0, len(workload.Ports))
	for _, port := range workload.Ports {
		containerPorts = append(containerPorts, corev1.ContainerPort{
			ContainerPort: int32(port),
			Protocol:      corev1.ProtocolTCP,
		})
	}

	volumeMounts := make([]corev1.VolumeMount, 0, len(workload.Mounts))
	volumes := make([]corev1.Volume, 0, len(workload.Mounts))
	for _, name := range slices.Sorted(maps.Keys(workload.Mounts)) {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      name,
			MountPath: workload.Mounts[name],
		})
		if workload.EffectiveType() == StatefulSetWorkload {
			continue
		}
		volumes = append(volumes, corev1.Volume{
			Name: name,
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
				ClaimName: prefix + name,
			},
		})
	}

	image := workload.Image.URL
	if isBuiltImage(workload) {
		image = strings.TrimRight(app.Spec.Registry, "/") + "/" + app.Name + ":" + buildHash
	}

	return corev1.PodTemplateSpec{
		Labels: maps.Clone(podLabels),
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:         input.workloadName,
					Image:        image,
					Command:      workload.Command,
					Args:         workload.Args,
					Ports:        containerPorts,
					Env:          env,
					EnvFrom:      envFrom,
					Resources:    resources,
					VolumeMounts: volumeMounts,
				},
			},
			Volumes:       volumes,
			RestartPolicy: corev1.RestartPolicyAlways,
		},
	}, nil
}

func configLabels(appName, configVersion string) map[string]string {
	return map[string]string{
		sh.LabelApplication: appName,
		sh.LabelManagedBy:   sh.ManagedByConfig,
		sh.LabelConfigHash:  configVersion,
	}
}
