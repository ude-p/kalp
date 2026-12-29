package build

import (
	"fmt"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/ude-p/kalp/api/v1alpha1"
	sh "github.com/ude-p/kalp/internal/shared"
)

type observation struct {
	Ready   bool
	Failed  bool
	Message string
	Images  map[string]string
}

func observe(build *v1alpha1.Build, jobs []batchv1.Job) observation {
	if len(build.Spec.Units) == 0 {
		return observation{Ready: true}
	}

	completed := map[string]struct{}{}
	for i := range jobs {
		job := &jobs[i]
		if !metav1.IsControlledBy(job, build) || job.Annotations[sh.AnnotationBuildHash] != build.Spec.BuildHash {
			continue
		}
		buildName := job.Labels[sh.LabelBuildName]
		if buildName == "" {
			continue
		}
		if failed, message := jobFailed(job); failed {
			return observation{
				Failed:  true,
				Message: fmt.Sprintf("build %q job %q failed: %s", buildName, job.Name, message),
			}
		}
		if job.Status.Succeeded > 0 {
			completed[buildName] = struct{}{}
		}
	}

	images := make(map[string]string, len(build.Spec.Units))
	for _, unit := range build.Spec.Units {
		if _, ok := completed[unit.Name]; !ok {
			return observation{Message: "build jobs are running"}
		}
		images[unit.Name] = unit.ImageRepository + ":" + build.Spec.BuildHash
	}
	return observation{Ready: true, Images: images}
}

func jobFailed(job *batchv1.Job) (bool, string) {
	for _, condition := range job.Status.Conditions {
		if condition.Status == corev1.ConditionTrue && condition.Type == batchv1.JobFailed {
			if condition.Message != "" {
				return true, condition.Message
			}
			return true, "job failed"
		}
	}
	return false, ""
}
