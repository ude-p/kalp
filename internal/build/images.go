package build

import (
	"context"
	"fmt"
	"maps"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	sh "github.com/ude-p/kalp/internal/shared"
)

func (b *Manager) SyncImages(ctx context.Context) error {
	app := b.app
	if app.Status.BuildHash == "" {
		return nil
	}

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
		if err := b.syncImage(ctx, deployment, deployment.DeepCopy(), "deployment", deployment.Labels, &deployment.Spec.Template.Spec.Containers); err != nil {
			return err
		}
	}

	var statefulSets appsv1.StatefulSetList
	if err := b.client.List(ctx, &statefulSets, client.InNamespace(app.Namespace), selector); err != nil {
		return err
	}
	for i := range statefulSets.Items {
		statefulSet := &statefulSets.Items[i]
		if err := b.syncImage(ctx, statefulSet, statefulSet.DeepCopy(), "statefulset", statefulSet.Labels, &statefulSet.Spec.Template.Spec.Containers); err != nil {
			return err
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
		desiredImage := sh.BuildImageRepository(app.Spec.Registry, app.Name, job.Labels[sh.LabelBuildName]) + ":" + app.Status.BuildHash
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

func (b *Manager) syncImage(
	ctx context.Context,
	object client.Object,
	before client.Object,
	kind string,
	labels map[string]string,
	containers *[]corev1.Container,
) error {
	workloadName := labels[sh.LabelWorkload]
	desiredImage := sh.BuildImageRepository(b.app.Spec.Registry, b.app.Name, labels[sh.LabelBuildName]) + ":" + b.app.Status.BuildHash
	changed, found := setContainerImage(*containers, workloadName, desiredImage)
	if !found {
		return fmt.Errorf("%s %q: container %q not found", kind, object.GetName(), workloadName)
	}
	if !changed {
		return nil
	}
	if err := b.client.Patch(ctx, object, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("update %s %q image: %w", kind, object.GetName(), err)
	}
	return nil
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
