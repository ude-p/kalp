package build

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/ude-p/kalp/internal/artifact"
	"github.com/ude-p/kalp/internal/appconfig"
	sh "github.com/ude-p/kalp/internal/shared"
)

func (b *Manager) Reconcile(
	ctx context.Context,
	art artifact.Artifact,
	snapshot artifact.Snapshot,
	units []appconfig.BuildUnit,
) (bool, error) {
	if snapshot.BuildHash == b.app.Status.BuildHash || len(units) == 0 {
		return false, nil
	}

	app := b.app
	buildHash := snapshot.BuildHash
	buildID := sh.BuildID(buildHash)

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

	for _, unit := range units {
		targetImage := unit.ImageRepository + ":" + buildHash
		cacheImage := unit.ImageRepository + "-cache"
		sum := sha256.Sum256([]byte(app.Name + "\n" + unit.Name + "\n" + buildHash))
		jobName := "kalp-build-" + hex.EncodeToString(sum[:])[:16]

		podSpec := buildPodSpec(art.URL, art.Digest, app.Name+"-docker-config")
		if _, ok := snapshot.Files[unit.Dockerfile]; ok {
			podSpec = buildKitPodSpec(podSpec, targetImage, cacheImage, unit.Dockerfile, unit.Target)
		} else {
			podSpec = buildPacksPodSpec(podSpec, targetImage, cacheImage)
		}

		buildLabels := map[string]string{
			sh.LabelApplication: app.Name,
			sh.LabelComponent:   sh.ComponentBuild,
			sh.LabelBuildID:     buildID,
			sh.LabelBuildName:   unit.Name,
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
				continue
			}
			return false, err
		}
	}
	return false, nil
}
