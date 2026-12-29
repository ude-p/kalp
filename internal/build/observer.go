package build

import (
	"context"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sh "github.com/ude-p/kalp/internal/shared"
)

func (b *Manager) Observe(ctx context.Context) (bool, error) {
	app := b.app
	var jobs batchv1.JobList
	if err := b.client.List(ctx, &jobs, client.InNamespace(app.Namespace)); err != nil {
		return false, err
	}

	if len(app.Status.BuildNames) == 0 {
		var latestHash string
		var latestTime metav1.Time
		for i := range jobs.Items {
			job := &jobs.Items[i]
			if !metav1.IsControlledBy(job, app) {
				continue
			}
			buildHash := job.Annotations[sh.AnnotationBuildHash]
			if buildHash == "" {
				continue
			}
			if latestHash == "" || job.CreationTimestamp.After(latestTime.Time) {
				latestHash = buildHash
				latestTime = job.CreationTimestamp
			}
		}
		if latestHash == "" {
			return false, nil
		}
		for i := range jobs.Items {
			job := &jobs.Items[i]
			if metav1.IsControlledBy(job, app) &&
				job.Annotations[sh.AnnotationBuildHash] == latestHash &&
				job.Status.Succeeded == 0 {
				return false, nil
			}
		}
		if app.Status.BuildHash == latestHash {
			return false, nil
		}
		app.Status.BuildHash = latestHash
		return true, nil
	}

	completed := map[string]map[string]struct{}{}
	newest := map[string]metav1.Time{}
	for i := range jobs.Items {
		job := &jobs.Items[i]
		if !metav1.IsControlledBy(job, app) || job.Status.Succeeded == 0 {
			continue
		}
		buildHash := job.Annotations[sh.AnnotationBuildHash]
		buildName := job.Labels[sh.LabelBuildName]
		if buildHash == "" || buildName == "" {
			continue
		}
		if completed[buildHash] == nil {
			completed[buildHash] = map[string]struct{}{}
		}
		completed[buildHash][buildName] = struct{}{}
		if job.CreationTimestamp.After(newest[buildHash].Time) {
			newest[buildHash] = job.CreationTimestamp
		}
	}

	var selectedHash string
	var selectedTime metav1.Time
	for buildHash, names := range completed {
		allSucceeded := true
		for _, buildName := range app.Status.BuildNames {
			if _, ok := names[buildName]; !ok {
				allSucceeded = false
				break
			}
		}
		if !allSucceeded {
			continue
		}
		if selectedHash == "" || newest[buildHash].After(selectedTime.Time) {
			selectedHash = buildHash
			selectedTime = newest[buildHash]
		}
	}
	if selectedHash == "" || app.Status.BuildHash == selectedHash {
		return false, nil
	}
	app.Status.BuildHash = selectedHash
	return true, nil
}
