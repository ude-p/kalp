package build

import (
	corev1 "k8s.io/api/core/v1"
)

const (
	buildWorkspacePath    = "/workspace"
	buildDownloadImage    = "alpine:3.25"
	buildArtifactDownload = `set -eu
		wget -q -O /tmp/artifact.tar.gz "$ARTIFACT_URL"
		actual=$(sha256sum /tmp/artifact.tar.gz | cut -d' ' -f1)
		expected=${ARTIFACT_DIGEST#sha256:}
		if [ "$actual" != "$expected" ]; then
			echo "artifact digest mismatch" >&2
			exit 1
		fi
		tar -xzf /tmp/artifact.tar.gz -C /workspace
	`
)

const buildKitImage = "moby/buildkit:v0.35.2-rootless"

func buildKitPodSpec(
	podSpec corev1.PodSpec,
	targetImage string,
	cacheImage string,
	dockerfile string,
	target string,
) corev1.PodSpec {
	uid := int64(1000)
	args := []string{
		"build",
		"--frontend", "dockerfile.v0",
		"--local", "context=" + buildWorkspacePath,
		"--local", "dockerfile=" + buildWorkspacePath,
		"--import-cache", "type=registry,ref=" + cacheImage + ":buildkit",
		"--export-cache", "type=registry,ref=" + cacheImage + ":buildkit,mode=max,ignore-error=true",
		"--output", "type=image,name=" + targetImage + ",push=true",
	}
	if dockerfile != "Dockerfile" {
		args = append(args, "--opt", "filename="+dockerfile)
	}
	if target != "" {
		args = append(args, "--opt", "target="+target)
	}

	podSpec.SecurityContext = &corev1.PodSecurityContext{FSGroup: &uid}
	podSpec.Containers = []corev1.Container{
		{
			Name:    "buildkit",
			Image:   buildKitImage,
			Command: []string{"buildctl-daemonless.sh"},
			Args:    args,
			Env: []corev1.EnvVar{
				{Name: "BUILDKITD_FLAGS", Value: "--oci-worker-no-process-sandbox"},
				{Name: "DOCKER_CONFIG", Value: "/run/secrets/docker"},
			},
			SecurityContext: &corev1.SecurityContext{
				SeccompProfile:  &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeUnconfined},
				AppArmorProfile: &corev1.AppArmorProfile{Type: corev1.AppArmorProfileTypeUnconfined},
				RunAsUser:       &uid,
				RunAsGroup:      &uid,
			},
			VolumeMounts: []corev1.VolumeMount{
				{Name: "workspace", MountPath: buildWorkspacePath, ReadOnly: true},
				{Name: "buildkitd", MountPath: "/home/user/.local/share/buildkit"},
				{Name: "docker-config", MountPath: "/run/secrets/docker", ReadOnly: true},
			},
		},
	}
	podSpec.Volumes = append(podSpec.Volumes, emptyDirVolume("buildkitd"))
	return podSpec
}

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

func buildPodSpec(artifactURL, artifactDigest, dockerConfigSecret string) corev1.PodSpec {
	optional := true
	return corev1.PodSpec{
		RestartPolicy: corev1.RestartPolicyNever,
		InitContainers: []corev1.Container{
			{
				Name:    "download",
				Image:   buildDownloadImage,
				Command: []string{"sh", "-c", buildArtifactDownload},
				Env: []corev1.EnvVar{
					{Name: "ARTIFACT_URL", Value: artifactURL},
					{Name: "ARTIFACT_DIGEST", Value: artifactDigest},
				},
				VolumeMounts: []corev1.VolumeMount{
					{Name: "workspace", MountPath: buildWorkspacePath},
				},
			},
		},
		Volumes: []corev1.Volume{
			emptyDirVolume("workspace"),
			{
				Name: "docker-config",
				Secret: &corev1.SecretVolumeSource{
					SecretName: dockerConfigSecret,
					Optional:   &optional,
					Items: []corev1.KeyToPath{
						{Key: ".dockerconfigjson", Path: "config.json"},
					},
				},
			},
		},
	}
}

func emptyDirVolume(name string) corev1.Volume {
	return corev1.Volume{
		Name:     name,
		EmptyDir: &corev1.EmptyDirVolumeSource{},
	}
}
