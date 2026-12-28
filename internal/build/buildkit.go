package build

import (
	corev1 "k8s.io/api/core/v1"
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
