package build

import (
	"crypto/sha256"
	"encoding/hex"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/ude-p/kalp/api/v1alpha1"
	sh "github.com/ude-p/kalp/internal/shared"
)

func newBuildJob(build *v1alpha1.Build, appName string, unit v1alpha1.BuildUnit) *batchv1.Job {
	buildHash := build.Spec.BuildHash
	targetImage := unit.ImageRepository + ":" + buildHash
	cacheImage := unit.ImageRepository + "-cache"
	sum := sha256.Sum256([]byte(appName + "\n" + unit.Name + "\n" + buildHash))
	jobName := "kalp-build-" + hex.EncodeToString(sum[:])[:16]

	podSpec := buildPodSpec(build.Spec.Artifact.URL, build.Spec.Artifact.Digest, appName+"-docker-config")
	if unit.HasDockerfile {
		podSpec = buildKitPodSpec(podSpec, targetImage, cacheImage, unit.Dockerfile, unit.Target)
	} else {
		podSpec = buildPacksPodSpec(podSpec, targetImage, cacheImage)
	}

	labels := map[string]string{
		sh.LabelApplication: appName,
		sh.LabelComponent:   sh.ComponentBuild,
		sh.LabelBuildID:     sh.BuildID(buildHash),
		sh.LabelBuildName:   unit.Name,
	}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      jobName,
			Namespace: build.Namespace,
			Labels:    labels,
			Annotations: map[string]string{
				sh.AnnotationBuildHash: buildHash,
			},
		},
		Spec: batchv1.JobSpec{
			Template: corev1.PodTemplateSpec{
				Labels: labels,
				Spec:   podSpec,
			},
		},
	}
}
