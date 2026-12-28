package build

import (
	corev1 "k8s.io/api/core/v1"
)

const (
	buildPackImage    = "buildpacksio/pack:0.41.0"
	buildpacksBuilder = "paketobuildpacks/builder-jammy-base:0.4.709"
	buildDockerImage  = "docker:29.10.2-dind"
)

func buildPacksPodSpec(
	podSpec corev1.PodSpec,
	targetImage string,
	cacheImage string,
) corev1.PodSpec {
	restartAlways := corev1.ContainerRestartPolicyAlways
	privileged := true
	podSpec.InitContainers = append(podSpec.InitContainers, corev1.Container{
		Name:          "docker",
		Image:         buildDockerImage,
		Env:           []corev1.EnvVar{{Name: "DOCKER_TLS_CERTDIR", Value: ""}},
		RestartPolicy: &restartAlways,
		SecurityContext: &corev1.SecurityContext{
			Privileged: &privileged,
		},
		StartupProbe: &corev1.Probe{
			Exec: &corev1.ExecAction{
				Command: []string{"docker", "-H", "tcp://127.0.0.1:2375", "info"},
			},
			PeriodSeconds:    2,
			FailureThreshold: 30,
		},
		VolumeMounts: []corev1.VolumeMount{
			{Name: "workspace", MountPath: buildWorkspacePath},
			{Name: "docker-data", MountPath: "/var/lib/docker"},
		},
	})
	podSpec.Containers = []corev1.Container{
		{
			Name:  "pack",
			Image: buildPackImage,
			Args: []string{
				"build", targetImage,
				"--path", buildWorkspacePath,
				"--builder", buildpacksBuilder,
				"--publish",
				"--trust-builder",
				"--cache-image", cacheImage + ":buildpacks",
			},
			Env: []corev1.EnvVar{
				{Name: "DOCKER_HOST", Value: "tcp://127.0.0.1:2375"},
				{Name: "HOME", Value: "/tmp"},
				{Name: "DOCKER_CONFIG", Value: "/run/secrets/docker"},
			},
			VolumeMounts: []corev1.VolumeMount{
				{Name: "workspace", MountPath: buildWorkspacePath},
				{Name: "pack-home", MountPath: "/tmp"},
				{Name: "docker-config", MountPath: "/run/secrets/docker", ReadOnly: true},
			},
		},
	}
	podSpec.Volumes = append(
		podSpec.Volumes,
		emptyDirVolume("docker-data"),
		emptyDirVolume("pack-home"),
	)
	return podSpec
}
