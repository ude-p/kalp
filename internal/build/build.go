package build

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/artifact"
	sh "github.com/ude-p/kalp/internal/shared"
)

const (
	buildWorkspacePath    = "/workspace"
	buildKitImage         = "moby/buildkit:v0.35.2-rootless"
	buildPackImage        = "buildpacksio/pack:0.41.0"
	buildpacksBuilder     = "paketobuildpacks/builder-jammy-base:0.4.709"
	buildDockerImage      = "docker:29.10.2-dind"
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

type Build struct {
	client client.Client
	scheme *runtime.Scheme
	app    *v1alpha1.Application
}

func New(
	c client.Client,
	scheme *runtime.Scheme,
	app *v1alpha1.Application,
) *Build {
	return &Build{
		client: c,
		scheme: scheme,
		app:    app,
	}
}

func (b *Build) Validate(snapshot artifact.Snapshot) error {
	if snapshot.BuildHash == b.app.Status.BuildHash {
		return nil
	}
	if snapshot.BuildHash == "" {
		return errors.New("build hash is required")
	}
	if b.app.Spec.Registry == "" {
		return errors.New("application registry is required for builds")
	}
	return nil
}

func (b *Build) Reconcile(
	ctx context.Context,
	art artifact.Artifact,
	snapshot artifact.Snapshot,
) (bool, error) {
	if snapshot.BuildHash == b.app.Status.BuildHash {
		return false, nil
	}

	app := b.app
	buildHash := snapshot.BuildHash
	hasDockerfile := snapshot.HasDockerfile

	registry := strings.TrimRight(app.Spec.Registry, "/")
	targetImage := registry + "/" + app.Name + ":" + buildHash
	cacheImage := registry + "/" + app.Name + "-cache"
	sum := sha256.Sum256([]byte(app.Name + "\n" + buildHash))
	jobName := "kalp-build-" + hex.EncodeToString(sum[:])[:16]
	buildID := sh.BuildID(buildHash)
	optional := true

	var jobs batchv1.JobList
	if err := b.client.List(ctx, &jobs, client.InNamespace(app.Namespace)); err != nil {
		return false, err
	}
	waiting := false
	for i := range jobs.Items {
		job := &jobs.Items[i]
		if !metav1.IsControlledBy(job, app) || job.Annotations[sh.AnnotationBuildHash] == "" {
			continue
		}
		if job.Status.Succeeded > 0 {
			continue
		}
		finished := false
		for _, condition := range job.Status.Conditions {
			if condition.Status == corev1.ConditionTrue &&
				(condition.Type == batchv1.JobComplete || condition.Type == batchv1.JobFailed) {
				finished = true
				break
			}
		}
		if finished {
			continue
		}
		if job.DeletionTimestamp != nil {
			waiting = true
			continue
		}
		if job.Annotations[sh.AnnotationBuildHash] == buildHash {
			waiting = true
			continue
		}

		if err := b.client.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationForeground)); err != nil {
			if !apierrors.IsNotFound(err) {
				return false, fmt.Errorf("cancel build job %q: %w", job.Name, err)
			}
			continue
		}
		waiting = true
	}
	if waiting {
		return true, nil
	}

	podSpec := corev1.PodSpec{
		RestartPolicy: corev1.RestartPolicyNever,
		InitContainers: []corev1.Container{
			{
				Name:    "download",
				Image:   buildDownloadImage,
				Command: []string{"sh", "-c", buildArtifactDownload},
				Env: []corev1.EnvVar{
					{Name: "ARTIFACT_URL", Value: art.URL},
					{Name: "ARTIFACT_DIGEST", Value: art.Digest},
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
					SecretName: app.Name + "-docker-config",
					Optional:   &optional,
					Items: []corev1.KeyToPath{
						{Key: ".dockerconfigjson", Path: "config.json"},
					},
				},
			},
		},
	}

	if hasDockerfile {
		uid := int64(1000)
		podSpec.SecurityContext = &corev1.PodSecurityContext{FSGroup: &uid}
		podSpec.Containers = []corev1.Container{
			{
				Name:    "buildkit",
				Image:   buildKitImage,
				Command: []string{"buildctl-daemonless.sh"},
				Args: []string{
					"build",
					"--frontend", "dockerfile.v0",
					"--local", "context=" + buildWorkspacePath,
					"--local", "dockerfile=" + buildWorkspacePath,
					"--import-cache", "type=registry,ref=" + cacheImage + ":buildkit",
					"--export-cache", "type=registry,ref=" + cacheImage + ":buildkit,mode=max,ignore-error=true",
					"--output", "type=image,name=" + targetImage + ",push=true",
				},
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
	} else {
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
	}

	buildLabels := map[string]string{
		sh.LabelApplication: app.Name,
		sh.LabelComponent:   sh.ComponentBuild,
		sh.LabelBuildID:     buildID,
	}
	job := &batchv1.Job{
		Name:      jobName,
		Namespace: app.Namespace,
		Labels:    buildLabels,
		Annotations: map[string]string{
			sh.AnnotationBuildHash: buildHash,
		},
		Spec: batchv1.JobSpec{
			Template: corev1.PodTemplateSpec{
				Labels: buildLabels,
				Spec:   podSpec,
			},
		},
	}
	if err := controllerutil.SetControllerReference(app, job, b.scheme); err != nil {
		return false, err
	}
	if err := b.client.Create(ctx, job); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return false, nil
		}
		return false, err
	}
	return false, nil
}

func (b *Build) Observe(ctx context.Context) (bool, error) {
	app := b.app
	var jobs batchv1.JobList
	if err := b.client.List(ctx, &jobs, client.InNamespace(app.Namespace)); err != nil {
		return false, err
	}

	var latest *batchv1.Job
	for i := range jobs.Items {
		job := &jobs.Items[i]
		if !metav1.IsControlledBy(job, app) || job.Status.Succeeded == 0 {
			continue
		}
		if job.Annotations[sh.AnnotationBuildHash] == "" {
			continue
		}
		if latest == nil || job.CreationTimestamp.After(latest.CreationTimestamp.Time) {
			latest = job
		}
	}
	if latest == nil {
		return false, nil
	}

	buildHash := latest.Annotations[sh.AnnotationBuildHash]
	if app.Status.BuildHash == buildHash {
		return false, nil
	}
	app.Status.BuildHash = buildHash
	return true, nil
}

func (b *Build) SyncImages(ctx context.Context) error {
	app := b.app
	if app.Status.BuildHash == "" {
		return nil
	}

	desiredImage := strings.TrimRight(app.Spec.Registry, "/") + "/" + app.Name + ":" + app.Status.BuildHash
	selector := client.MatchingLabels{
		sh.LabelApplication: app.Name,
		sh.LabelManagedBy:   sh.ManagedByConfig,
		sh.LabelBuildImage:  "true",
	}

	var deployments appsv1.DeploymentList
	if err := b.client.List(ctx, &deployments, client.InNamespace(app.Namespace), selector); err != nil {
		return err
	}
	for i := range deployments.Items {
		deployment := &deployments.Items[i]
		before := deployment.DeepCopy()
		workloadName := deployment.Labels[sh.LabelWorkload]
		changed, found := setContainerImage(deployment.Spec.Template.Spec.Containers, workloadName, desiredImage)
		if !found {
			return fmt.Errorf("deployment %q: container %q not found", deployment.Name, workloadName)
		}
		if !changed {
			continue
		}
		if err := b.client.Patch(ctx, deployment, client.MergeFrom(before)); err != nil {
			return fmt.Errorf("update deployment %q image: %w", deployment.Name, err)
		}
	}

	var statefulSets appsv1.StatefulSetList
	if err := b.client.List(ctx, &statefulSets, client.InNamespace(app.Namespace), selector); err != nil {
		return err
	}
	for i := range statefulSets.Items {
		statefulSet := &statefulSets.Items[i]
		before := statefulSet.DeepCopy()
		workloadName := statefulSet.Labels[sh.LabelWorkload]
		changed, found := setContainerImage(statefulSet.Spec.Template.Spec.Containers, workloadName, desiredImage)
		if !found {
			return fmt.Errorf("statefulset %q: container %q not found", statefulSet.Name, workloadName)
		}
		if !changed {
			continue
		}
		if err := b.client.Patch(ctx, statefulSet, client.MergeFrom(before)); err != nil {
			return fmt.Errorf("update statefulset %q image: %w", statefulSet.Name, err)
		}
	}

	desiredBuildID := sh.BuildID(app.Status.BuildHash)
	var jobs batchv1.JobList
	if err := b.client.List(ctx, &jobs, client.InNamespace(app.Namespace), selector); err != nil {
		return err
	}
	for i := range jobs.Items {
		job := &jobs.Items[i]
		if job.DeletionTimestamp != nil || job.Labels[sh.LabelBuildID] == desiredBuildID {
			continue
		}

		workloadName := job.Labels[sh.LabelWorkload]
		configVersion := job.Labels[sh.LabelConfigHash]
		if workloadName == "" || configVersion == "" {
			return fmt.Errorf("job %q is missing workload or config hash labels", job.Name)
		}

		newJob := &batchv1.Job{}
		newJob.Name = sh.WorkloadJobName(app.Name, workloadName, configVersion, desiredBuildID)
		newJob.Namespace = app.Namespace
		newJob.Labels = maps.Clone(job.Labels)
		newJob.Labels[sh.LabelBuildID] = desiredBuildID
		newJob.Spec.Template = *job.Spec.Template.DeepCopy()
		if newJob.Spec.Template.Labels == nil {
			newJob.Spec.Template.Labels = map[string]string{}
		}
		newJob.Spec.Template.Labels[sh.LabelBuildID] = desiredBuildID
		if job.Spec.Parallelism != nil {
			newJob.Spec.Parallelism = new(int32(*job.Spec.Parallelism))
		}
		if job.Spec.Completions != nil {
			newJob.Spec.Completions = new(int32(*job.Spec.Completions))
		}

		_, found := setContainerImage(newJob.Spec.Template.Spec.Containers, workloadName, desiredImage)
		if !found {
			return fmt.Errorf("job %q: container %q not found", job.Name, workloadName)
		}

		if err := controllerutil.SetControllerReference(app, newJob, b.scheme); err != nil {
			return err
		}
		if err := b.client.Create(ctx, newJob); err != nil && !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create job %q: %w", newJob.Name, err)
		}
		if err := b.client.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationForeground)); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("delete old job %q: %w", job.Name, err)
		}
	}

	return nil
}

func emptyDirVolume(name string) corev1.Volume {
	return corev1.Volume{
		Name:     name,
		EmptyDir: &corev1.EmptyDirVolumeSource{},
	}
}

func setContainerImage(containers []corev1.Container, name, image string) (bool, bool) {
	for i := range containers {
		if containers[i].Name != name {
			continue
		}
		if containers[i].Image == image {
			return false, true
		}
		containers[i].Image = image
		return true, true
	}
	return false, false
}
